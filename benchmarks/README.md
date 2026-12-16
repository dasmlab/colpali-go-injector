# Benchmarks

`fixtures/lab-notes.pdf` is a three-page PDF with extractable text. Page 1 is Red Hat OpenShift GPU infrastructure, page 2 is Qdrant MaxSim visual retrieval, and page 3 is PostgreSQL pgvector text chunks. Each page has its own heading and sentence.

`fixtures/questions.jsonl` has one JSON object per line: `id`, `text`, and `relevant_pages`. Each relevant page is `{document, page}` with a 1-based page and `document` set to `lab-notes.pdf`.

`bash build-injector.sh bench` scores four modes against the same best-first hit list: `text` (Postgres English full-text), `visual` (Qdrant MaxSim), `dense` (Granite 30M on CPU, 384-d cosine), and `fused` (reciprocal rank fusion, k=60, of those three). A hit is relevant when its document and page match a relevant page. The scorer is `benchmarks/score`.

Docs2DB writes `benchmarks/results/docs2db.jsonl` through [docs2db/README.md](docs2db/README.md). One JSON object per question:

```json
{"id":"q1","hits":[{"document":"lab-notes.pdf","page":1,"score":0.0}]}
```

`bash benchmarks/docs2db/run.sh` runs Docs2DB. The Granite step in that run is CPU.
