# Docs2DB fixture run

This directory runs upstream [Docs2DB](https://github.com/rhel-lightspeed/docs2db) and [docs2db-api](https://github.com/rhel-lightspeed/docs2db-api) on `benchmarks/fixtures/lab-notes.pdf` and the three questions in `benchmarks/fixtures/questions.jsonl`. It does not reimplement either project.

```bash
bash benchmarks/docs2db/run.sh
bash benchmarks/docs2db/run.sh benchmarks/fixtures/corpus-v1
```

No argument scores `lab-notes.pdf` and writes `benchmarks/results/docs2db.jsonl`. A directory of PDFs is scored with that directory's `questions.jsonl` and writes `benchmarks/results/docs2db-corpus.jsonl`. `DOCS2DB_RESULTS` names a different hit file, which is how the Open RAG runs keep `docs2db-corpus.jsonl` in place. A fresh run deletes `docs2db_content` under the work directory first, so an older PDF is not loaded again. `DOCS2DB_RESUME=1` keeps `source.json` files that already exist and does not copy PDFs again.

The script writes `benchmarks/results/docs2db.jsonl` for the three-page fixture. One JSON object per question, best hit first:

```json
{"id":"q1","hits":[{"document":"lab-notes.pdf","page":1,"score":0.0}]}
```

`document` is `lab-notes.pdf`. `page` is the 1-based Docling `page_no` stored on the chunk. `score` is the docs2db-api hybrid score (the cross-encoder score when reranking is on).

## What the script runs

Clones, if needed, live under `$HOME/.cache/docs2db` and `$HOME/.cache/docs2db-api`, not in this repo. `uv sync --no-dev` uses each repo's CPU PyTorch index. `CUDA_VISIBLE_DEVICES` is set empty so this runner's Docling and Granite stay on CPU. The injector's Granite service is a separate GPU container. The script does not pass an NVIDIA device to Podman and does not set `HF_HUB_OFFLINE`.

Docs2DB's own `postgres-compose.yml` publishes `127.0.0.1:5432`, which this lab already uses for `colpali-pg`. The script writes a private compose file under `$HOME/.cache/docs2db-bench` and starts `docs2db-bench-db` on `127.0.0.1:55432` (or the next free port in that range). It never publishes 5432, 6333, or 8000, and it removes that container on the way out, including after a failure. `DATABASE_URL` is unset so a shell value for `colpali-pg` is not reused.

Steps, from the upstream CLIs:

1. `docs2db db-start`
2. `docs2db ingest` on a copy of `lab-notes.pdf`
3. Relabel body sentences that Docling marked as section headers. This fixture uses one font size, and HybridChunker emits no chunks when every line is a header. The PDF bytes are unchanged.
4. `docs2db chunk --skip-context` (contextual chunks need Ollama or WatsonX; neither is running here)
5. `docs2db embed --workers 1` with the default Granite 30M model. The local clone casts the bfloat16 CLS vector to float32 before `numpy()`, which this checkpoint otherwise rejects.
6. `docs2db load` into the private database
7. `docs2db-api`'s `UniversalRAGEngine` for the three questions

Question refinement stays off for the same reason as `--skip-context`: it calls an OpenAI-compatible LLM on port 11434. Hybrid search still runs. The engine's default cosine cutoff of 0.7 is applied before fusion and can drop every page of this fixture, so the query uses `similarity_threshold=0.0`. Rank order is still the upstream hybrid search. Reranking stays on unless the cross-encoder cannot be loaded; the script then asks again without it and says so.

Podman must be rootless. `uv` and a `podman compose` provider must be available. The script installs `podman-compose` into the user tool directory when that provider is missing. It does not use root.

## Scoring

`benchmarks/score` is the Go scorer (`RecallAtK`, `MRR`, `NDCGAtK`). A hit is relevant when `document` and `page` match a `relevant_pages` entry. The injector bench averages recall@5, MRR, and nDCG@5 over the questions.

`localhost/colpali-injector:0.1` does not read `benchmarks/results/docs2db.jsonl`. Its `bench` command scores the injector's own text, visual, and fused lists. This script does not rebuild that image and does not compile Go on the host.

When a later injector binary loads this file, mount the benchmarks read-only and do not pass a GPU:

```bash
podman run --rm --network none \
  -v "$PWD/benchmarks:/benchmarks:ro,Z" \
  localhost/colpali-injector:0.1 bench
```

Today that `bench` command still ignores `/benchmarks/results/docs2db.jsonl`. It will print Docs2DB numbers only after the binary feeds that file and `/benchmarks/fixtures/questions.jsonl` to `benchmarks/score`. The hit list above is the list those functions take: best-first, relevance by `document` and `page`, then recall@5, MRR, and nDCG@5.
