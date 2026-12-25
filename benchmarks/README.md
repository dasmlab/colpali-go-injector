# Benchmarks

`fixtures/lab-notes.pdf` is a three-page PDF with extractable text. Page 1 is Red Hat OpenShift GPU infrastructure, page 2 is Qdrant MaxSim visual retrieval, and page 3 is PostgreSQL pgvector text chunks. Each page has its own heading and sentence.

`fixtures/questions.jsonl` has one JSON object per line: `id`, `text`, and `relevant_pages`. Each relevant page is `{document, page}` with a 1-based page and `document` set to `lab-notes.pdf`.

`bash build-injector.sh bench` scores four modes against the same best-first hit list: `text` (Postgres English full-text), `visual` (Qdrant MaxSim), `dense` (Granite 30M on GPU, 384-d cosine), and `fused` (reciprocal rank fusion, k=60, of those three). A hit is relevant when its document and page match a relevant page. The scorer is `benchmarks/score`.

Docs2DB writes `benchmarks/results/docs2db.jsonl` through [docs2db/README.md](docs2db/README.md). One JSON object per question:

```json
{"id":"q1","hits":[{"document":"lab-notes.pdf","page":1,"score":0.0}]}
```

`corpus-v1/` is a separate 30-page set. It is not mixed into the three-question average. `bash build-injector.sh bench` with `QUESTIONS=/fixtures/corpus-v1/questions.jsonl` and `RESULTS=/results/injector.jsonl` writes one JSON line per mode. `bash benchmarks/docs2db/run.sh benchmarks/fixtures/corpus-v1` writes `results/docs2db-corpus.jsonl`. Score that file with `HITS=/results/docs2db-corpus.jsonl QUESTIONS=/fixtures/corpus-v1/questions.jsonl bash build-injector.sh score`.

`bash benchmarks/docs2db/run.sh` runs Docs2DB on the three-page fixture. The Granite step in that run is CPU. The bench prints query latency as p50 and p95 milliseconds. `pages_per_second` on an ingest line is embedded pages divided by wall time. Skipped pages are not in that rate.

Open RAG is a third set. `python3 benchmarks/fixtures/open-rag/score.py` scores the Stage A files `results/open-rag-injector.jsonl` and `results/open-rag-docs2db.jsonl`. The full set uses the same adapter: `python3 benchmarks/fixtures/open-rag/score.py benchmarks/fixtures/open-rag/questions.jsonl benchmarks/results/open-rag-full-injector.jsonl benchmarks/results/open-rag-full-docs2db.jsonl`. The document score collapses pages of one paper. The page score uses `fixtures/open-rag/crosswalk.jsonl` and drops questions that have no page. `ingest-dir` is the directory sweep that filled the full index.
