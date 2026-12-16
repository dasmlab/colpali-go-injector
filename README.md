# ColPali Injector

## Goal

Build a ColPali injector in Go and use it to compare visual page retrieval with [Red Hat Docs2DB](https://github.com/rhel-lightspeed/docs2db).

ColPali (`vidore/colpali-v1.3-hf`) stays in a Python process on the GPU. The Go injector renders pages, calls that process, stores multivectors in Qdrant, stores page text in Postgres, and fuses the rankings. Docs2DB remains the upstream text pipeline. Both sides answer the same fixture and the same questions.

The design, container diagram, and phase gates are in [INJECTOR-PLAN.md](INJECTOR-PLAN.md).

## Start here

A machine that can run this needs:

- Rootless Podman
- An NVIDIA GPU published to containers as `nvidia.com/gpu=all`
- netavark 2 and aardvark-dns 2, so Podman 6 can create a bridge
- No Go toolchain on the host. `deploy/Containerfile` compiles the injector and the gateway

Package versions, the GPU flags, the cache path, and the netavark update are in [REQUIREMENTS.md](REQUIREMENTS.md).

From a checkout of this repo, with those checks already done:

```bash
bash build-colpali.sh
bash build-colpali-service.sh
bash deploy/qdrant/up.sh
bash deploy/postgres/up.sh
bash deploy/granite/up.sh
bash build-injector.sh ingest /fixtures/lab-notes.pdf
bash build-injector.sh bench
```

Stop `colpali-api` before `build-colpali.sh`. One ColPali process at a time. The service script replaces that process, publishes Gin on `127.0.0.1:8000`, and checks the injector. Qdrant, Postgres, and Granite stay up across that rebuild.

Done looks like `COLPALI INFERENCE PASSED`, `ALL COLPALI API TESTS PASSED`, `COLPALI INJECTOR CONNECTED`, `QDRANT PAGES COLLECTION READY`, `PGVECTOR CHUNKS READY`, `GRANITE EMBEDDINGS READY`, `INGEST COMPLETE`, and `BENCHMARK SCORED`.

`bash build-injector.sh` with no arguments is the connect check. A second ingest of an unchanged PDF skips the GPU work. Docs2DB on the same fixture is `bash benchmarks/docs2db/run.sh`.

## Basic results

Fixture: `benchmarks/fixtures/lab-notes.pdf`, three pages, three questions, scored 2026-12-16. One relevant page per question. A hit counts when the document and the page match.

| Run | What it ranks | Device | Recall@5 | MRR | nDCG@5 |
| --- | --- | --- | --- | --- | --- |
| Injector visual | ColPali multivectors, Qdrant MaxSim | GPU, RTX 3060, 4-bit | 1.000 | 1.000 | 1.000 |
| Injector text | Postgres English full-text | CPU | 1.000 | 1.000 | 1.000 |
| Injector dense | Granite embedding 30M, 384-d cosine | CPU | 1.000 | 1.000 | 1.000 |
| Injector fused | Reciprocal rank fusion, k=60, of those three lists | GPU and CPU | 1.000 | 1.000 | 1.000 |
| Docs2DB | Docling chunks, Granite 30M, pgvector hybrid search, cross-encoder rerank | CPU | 1.000 | 1.000 | 1.000 |

Every run put the labeled page first. On a three-page fixture where each question uses words from one page, that is a wiring check. It is the number these systems produced here. It is not a claim that one of them retrieves better on a real corpus.

Granite ran on CPU in the injector and in the Docs2DB run. Those rows show that the 384-d path can name the right page. They are a sanity check. They are not a fair speed or quality comparison with the ColPali path, which uses the GPU. Docs2DB also skipped contextual chunks, because Ollama was not running, and the runner relabeled body lines that Docling had marked as headings. The hit file is `benchmarks/results/docs2db.jsonl`. How that run was made is in [benchmarks/docs2db/README.md](benchmarks/docs2db/README.md). The fixture and the scorer are in [benchmarks/README.md](benchmarks/README.md).

## Where the rest lives

| Doc | What it is |
| --- | --- |
| [INJECTOR-PLAN.md](INJECTOR-PLAN.md) | Injector design, diagrams, locked choices, phase gates |
| [REQUIREMENTS.md](REQUIREMENTS.md) | Host packages, GPU flags, image versions, reproduce steps |
| [docs/LAB.md](docs/LAB.md) | Lab checkpoint, runtime pins, and what was measured on the way here |
| [deploy/quadlet/README.md](deploy/quadlet/README.md) | Quadlet units. Written, not installed |
| [deploy/k8s/README.md](deploy/k8s/README.md) | Kubernetes manifests. Written, not applied |
