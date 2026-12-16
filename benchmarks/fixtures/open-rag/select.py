#!/usr/bin/env python3
"""Pick the Stage A slice of vectara/open_ragbench and write our question file.

Labels stay paper + section. This script does not invent a page number.
"""

import json
from collections import defaultdict
from pathlib import Path

CACHE = Path.home() / ".cache" / "open-rag"
OUT = Path(__file__).resolve().parent
REVISION = "63f6b052ff83508b08e242db42263ee708815c26"
SOURCES = ("text", "text-image", "text-table", "text-table-image")
GOLDEN_N = 40
NEGATIVE_N = 40


def main():
    queries = json.loads((CACHE / "queries.json").read_text())
    qrels = json.loads((CACHE / "qrels.json").read_text())
    urls = json.loads((CACHE / "pdf_urls.json").read_text())

    by_doc = defaultdict(list)
    for qid, rel in qrels.items():
        by_doc[rel["doc_id"]].append(qid)

    golden = sorted(by_doc)
    picked = []

    def source_count(doc, source):
        return sum(1 for qid in by_doc[doc] if queries[qid]["source"] == source)

    for source in SOURCES:
        ranked = sorted(golden, key=lambda doc: (-source_count(doc, source), doc))
        for doc in ranked:
            if doc not in picked and source_count(doc, source) > 0:
                picked.append(doc)
                break
    for doc in golden:
        if len(picked) >= GOLDEN_N:
            break
        if doc not in picked:
            picked.append(doc)
    picked = picked[:GOLDEN_N]

    negatives = [doc for doc in sorted(urls) if doc not in by_doc][:NEGATIVE_N]
    papers = picked + negatives

    lines = []
    for doc in picked:
        for qid in sorted(by_doc[doc], key=lambda item: item):
            question = queries[qid]
            rel = qrels[qid]
            lines.append(json.dumps({
                "id": qid,
                "text": question["query"],
                "type": question["type"],
                "source": question["source"],
                "document": f"{rel['doc_id']}.pdf",
                "section": rel["section_id"],
            }, ensure_ascii=True))

    (OUT / "PIN").write_text(
        "\n".join([
            "dataset=vectara/open_ragbench",
            f"revision={REVISION}",
            "path=pdf/arxiv",
            f"stage=A",
            f"golden={len(picked)}",
            f"hard_negatives={len(negatives)}",
            f"questions={len(lines)}",
            "",
        ])
    )
    (OUT / "stage-a-papers.txt").write_text("".join(f"{doc}\n" for doc in papers))
    (OUT / "stage-a-questions.jsonl").write_text("\n".join(lines) + "\n")
    counts = defaultdict(int)
    for line in lines:
        counts[json.loads(line)["source"]] += 1
    print(f"golden {len(picked)} negatives {len(negatives)} questions {len(lines)}")
    for source in SOURCES:
        print(f"  {source} {counts[source]}")


if __name__ == "__main__":
    main()
