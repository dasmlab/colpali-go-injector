#!/usr/bin/env python3
"""Score Open RAG hit files with the injector's score command.

Document score collapses pages of one paper to a single hit (highest score
kept) and uses a synthetic page so the existing {document, page} metrics
apply. Page score uses crosswalk.jsonl and omits questions with no page.
The original hit files are only read.

Defaults score Stage A. Optional argv selects the full set:
  score.py [questions.jsonl] [injector.jsonl] [docs2db.jsonl]
"""

import sys
from pathlib import Path

# select.py in this directory shadows the stdlib module selectors needs.
_here = str(Path(__file__).resolve().parent)
sys.path = [entry for entry in sys.path if not entry or str(Path(entry).resolve()) != _here]

import json
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[3]
QUESTIONS = ROOT / "benchmarks/fixtures/open-rag/stage-a-questions.jsonl"
CROSSWALK = ROOT / "benchmarks/fixtures/open-rag/crosswalk.jsonl"
INJECTOR = ROOT / "benchmarks/results/open-rag-injector.jsonl"
DOCS2DB = ROOT / "benchmarks/results/open-rag-docs2db.jsonl"
IMAGE = "localhost/colpali-injector:0.1"
SOURCES = ("text", "text-image", "text-table", "text-table-image")
MODES = ("visual", "text", "dense", "fused", "docs2db")


def load_jsonl(path):
    rows = []
    with path.open() as handle:
        for line in handle:
            line = line.strip()
            if line:
                rows.append(json.loads(line))
    return rows


def collapse(hits):
    best = {}
    order = []
    for hit in hits:
        document = hit["document"]
        score = hit["score"]
        if document not in best:
            order.append(document)
            best[document] = score
        elif score > best[document]:
            best[document] = score
    ranked = sorted(order, key=lambda document: best[document], reverse=True)
    return [
        {"document": document, "page": 1, "score": best[document]}
        for document in ranked
    ]


def write_jsonl(path, rows):
    with path.open("w") as handle:
        for row in rows:
            handle.write(json.dumps(row, separators=(",", ":")) + "\n")


def go_score(directory):
    result = subprocess.run(
        [
            "podman",
            "run",
            "--rm",
            "--user",
            "0:0",
            "-e",
            "QUESTIONS=/in/questions.jsonl",
            "-e",
            "HITS=/in/hits.jsonl",
            "-v",
            f"{directory}:/in:Z",
            IMAGE,
            "score",
        ],
        check=False,
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        sys.stderr.write(result.stderr)
        sys.stderr.write(result.stdout)
        raise SystemExit(f"score command failed ({result.returncode})")
    for line in result.stdout.splitlines():
        parts = line.split()
        if len(parts) == 4 and parts[0] == "docs2db":
            return tuple(float(part) for part in parts[1:])
    raise SystemExit("score command printed no summary")


def main():
    questions_path = Path(sys.argv[1]) if len(sys.argv) > 1 else QUESTIONS
    injector_path = Path(sys.argv[2]) if len(sys.argv) > 2 else INJECTOR
    docs2db_path = Path(sys.argv[3]) if len(sys.argv) > 3 else DOCS2DB
    questions = load_jsonl(questions_path)
    pages = {}
    for row in load_jsonl(CROSSWALK):
        if "document" not in row or "section" not in row:
            continue
        pages[(row["document"], row["section"])] = list(row.get("pages") or [])

    by_mode = {mode: {} for mode in ("visual", "text", "dense", "fused")}
    for row in load_jsonl(injector_path):
        by_mode[row["mode"]][row["id"]] = row["hits"]
    docs2db = {row["id"]: row["hits"] for row in load_jsonl(docs2db_path)}

    dropped = {source: [] for source in SOURCES}
    kept = {source: [] for source in SOURCES}
    for question in questions:
        found = pages.get((question["document"], question["section"])) or []
        if found:
            kept[question["source"]].append((question, found))
        else:
            dropped[question["source"]].append(question["id"])
    missing = [
        question["id"]
        for question in questions
        if any(question["id"] not in by_mode[mode] for mode in by_mode)
        or question["id"] not in docs2db
    ]
    if missing:
        raise SystemExit(f"{len(missing)} questions have no hit line")

    groups = [("all", questions)]
    for source in SOURCES:
        groups.append(
            (source, [question for question in questions if question["source"] == source])
        )

    print(
        "dropped "
        + " ".join(f"{source}={len(dropped[source])}" for source in SOURCES)
        + f" total={sum(len(dropped[source]) for source in SOURCES)}"
    )
    for source in SOURCES:
        print(f"page_n {source} {len(kept[source])}")

    with tempfile.TemporaryDirectory(prefix="open-rag-score-") as temporary:
        directory = Path(temporary)
        for level in ("document", "page"):
            for label, subset in groups:
                if level == "page" and label != "all":
                    subset = [question for question, _pages in kept[label]]
                elif level == "page":
                    subset = [
                        question
                        for source in SOURCES
                        for question, _pages in kept[source]
                    ]
                if not subset:
                    print(f"{level} {label} empty")
                    continue
                page_of = {
                    question["id"]: found
                    for source in SOURCES
                    for question, found in kept[source]
                }
                question_rows = []
                for question in subset:
                    if level == "document":
                        relevant = [{"document": question["document"], "page": 1}]
                    else:
                        relevant = [
                            {"document": question["document"], "page": page}
                            for page in page_of[question["id"]]
                        ]
                    question_rows.append(
                        {
                            "id": question["id"],
                            "text": question["text"],
                            "relevant_pages": relevant,
                        }
                    )
                write_jsonl(directory / "questions.jsonl", question_rows)
                for mode in MODES:
                    hit_rows = []
                    for question in subset:
                        if mode == "docs2db":
                            hits = docs2db[question["id"]]
                        else:
                            hits = by_mode[mode][question["id"]]
                        if level == "document":
                            hits = collapse(hits)
                        hit_rows.append({"id": question["id"], "hits": hits})
                    write_jsonl(directory / "hits.jsonl", hit_rows)
                    recall, mrr, ndcg = go_score(directory)
                    print(
                        f"{level} {label} {mode} n={len(subset)} "
                        f"recall={recall:.3f} mrr={mrr:.3f} ndcg={ndcg:.3f}"
                    )


if __name__ == "__main__":
    main()
