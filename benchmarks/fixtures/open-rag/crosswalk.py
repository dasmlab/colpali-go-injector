#!/usr/bin/env python3
"""Align each labeled Open RAG section to Docling pages.

A section index is not a page number. Overlap is the larger of two
ratios on 8-word shingles: how much of the section sits on the page,
and how much of the page sits in the section. Table markdown counts.
Image bytes do not. A page is kept when the overlap is at least 0.50,
or at least 0.25 and within 0.15 of that section's best page, with at
least 4 shingles in common. Sections that never clear the floor stay
in the document score and drop out of the page score.

Reads the corpus cache at $HOME/.cache/open-rag/corpus and the chunks
in colpali-pg. Writes crosswalk.jsonl beside this script.
"""

import sys
from pathlib import Path

# This directory holds select.py, which would shadow the stdlib module.
_here = str(Path(__file__).resolve().parent)
sys.path = [entry for entry in sys.path if not entry or str(Path(entry).resolve()) != _here]

import csv
import io
import json
import re
import subprocess
from collections import defaultdict

TOKEN = re.compile(r"[a-z0-9]+")
SHINGLE = 8
MIN_SHARED = 4
HIGH = 0.50
FLOOR = 0.25
NEAR_BEST = 0.15
OUT = Path(__file__).resolve().parent / "crosswalk.jsonl"
QUESTIONS = Path(__file__).resolve().parent / "stage-a-questions.jsonl"
CORPUS = Path.home() / ".cache" / "open-rag" / "corpus"

CHECKED = [
    {
        "document": "2408.07618v3.pdf",
        "section": 5,
        "saw": "Pages 9 and 10 open with the tissue-geometry heading. Page 8 is the previous section and stays out.",
    },
    {
        "document": "2409.13333v2.pdf",
        "section": 8,
        "saw": "Page 17 opens with the lifting-stage sentences in the section.",
    },
    {
        "document": "2409.13333v2.pdf",
        "section": 6,
        "saw": "Pages 13 and 15 carry the data-pattern section. The page between them stays under the floor.",
    },
    {
        "document": "2403.04768v3.pdf",
        "section": 3,
        "saw": "Page 3 opens the proof. The next page continues it, but Docling kept almost none of the formulas, so that page stays out.",
    },
    {
        "document": "2402.03637v2.pdf",
        "section": 21,
        "saw": "Page 90 carries the E8 appendix heading and clears the floor. The page before it does not.",
    },
]


def tokens(text):
    return TOKEN.findall(text.lower())


def shingles(words):
    if not words:
        return set()
    if len(words) < SHINGLE:
        return {tuple(words)}
    return {tuple(words[i:i + SHINGLE]) for i in range(len(words) - SHINGLE + 1)}


def section_text(section):
    parts = [section.get("text") or ""]
    tables = section.get("tables") or {}
    if isinstance(tables, dict):
        for value in tables.values():
            if isinstance(value, str) and not value.startswith("data:image"):
                parts.append(value)
    return "\n".join(parts)


def page_shingles():
    raw = subprocess.check_output(
        [
            "podman", "exec", "colpali-pg", "psql", "-U", "colpali", "-d", "colpali",
            "-c",
            "\\copy (SELECT document_id, page, ordinal, text_content FROM chunks ORDER BY document_id, page, ordinal) TO STDOUT WITH (FORMAT csv)",
        ],
        text=True,
    )
    grouped = defaultdict(list)
    for doc, page, ordinal, text in csv.reader(io.StringIO(raw)):
        grouped[(doc, int(page))].append((int(ordinal), text))
    found = {}
    for key, chunks in grouped.items():
        text = "\n".join(body for _, body in sorted(chunks))
        found[key] = shingles(tokens(text))
    return found


def keep(scores):
    if not scores:
        return []
    best = scores[0][0]
    pages = [
        page for score, page in scores
        if score >= HIGH or (score >= FLOOR and score >= best - NEAR_BEST)
    ]
    return sorted(pages)


def main():
    questions_path = Path(sys.argv[1]) if len(sys.argv) > 1 else QUESTIONS
    out_path = Path(sys.argv[2]) if len(sys.argv) > 2 else OUT
    questions = [json.loads(line) for line in questions_path.read_text().splitlines() if line.strip()]
    needed = defaultdict(set)
    for question in questions:
        needed[question["document"][:-4]].add(int(question["section"]))
    pages = page_shingles()
    rows = []
    kept_for = {}
    for doc in sorted(needed):
        data = json.loads((CORPUS / f"{doc}.json").read_text())
        by_id = {int(section["section_id"]): section for section in data["sections"]}
        doc_name = f"{doc}.pdf"
        for sid in sorted(needed[doc]):
            words = shingles(tokens(section_text(by_id[sid])))
            scores = []
            for (name, page), page_words in pages.items():
                if name != doc_name or not words or not page_words:
                    continue
                shared = len(words & page_words)
                if shared < MIN_SHARED:
                    continue
                overlap = max(shared / len(words), shared / len(page_words))
                scores.append((overlap, page))
            scores.sort(reverse=True)
            chosen = keep(scores)
            kept_for[(doc_name, sid)] = chosen
            overlap = {str(page): round(score, 4) for score, page in scores if page in chosen}
            rows.append({
                "document": doc_name,
                "section": sid,
                "pages": chosen,
                "overlap": overlap,
            })
    missing = sum(1 for question in questions if not kept_for[(question["document"], int(question["section"]))])
    header = {
        "record": "threshold",
        "shingle_tokens": SHINGLE,
        "min_shared_shingles": MIN_SHARED,
        "overlap": "max(section_on_page, page_in_section)",
        "high": HIGH,
        "floor": FLOOR,
        "near_best": NEAR_BEST,
        "questions": len(questions),
        "questions_without_page": missing,
        "checked": CHECKED,
    }
    lines = [json.dumps(header, ensure_ascii=True)]
    lines.extend(json.dumps(row, ensure_ascii=True, sort_keys=True) for row in rows)
    out_path.write_text("\n".join(lines) + "\n")
    print(f"wrote {out_path} sections {len(rows)} questions_without_page {missing}")


if __name__ == "__main__":
    main()
