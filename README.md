# ColPali Injector

A Go injector for [ColPali](https://huggingface.co/vidore/colpali-v1.3-hf) page retrieval, scored next to [Red Hat Docs2DB](https://github.com/rhel-lightspeed/docs2db).

ColPali stays in one Python process on the GPU. The injector renders a page, asks that process for a multivector, and stores it in Qdrant. Docling splits the page into text chunks. Granite embeds those chunks in Postgres. A question gets three ranked lists — the picture, English full-text, and the Granite vector — and reciprocal rank fusion (k=60) merges them. Docs2DB is the upstream text pipeline, run unchanged on the same PDFs. Video and audio stay on the injector side.

0.0.2 adds Docling chunks, Granite on the GPU beside ColPali, sampled H.264 with a CPU transcript, a user Quadlet install, and a 30-page comparison next to the original three-page check.

## Run it

Rootless Podman, an NVIDIA GPU published as `nvidia.com/gpu=all`, and netavark 2. The host does not need Go. Versions and the GPU flags are in [REQUIREMENTS.md](REQUIREMENTS.md).

```bash
bash build-colpali.sh
bash build-colpali-service.sh
bash deploy/qdrant/up.sh
bash deploy/postgres/up.sh
bash deploy/granite/up.sh
bash deploy/docling/up.sh
bash deploy/whisper/up.sh
bash build-injector.sh ingest /fixtures/lab-notes.pdf
bash build-injector.sh bench
```

Stop `colpali-api` before `build-colpali.sh`. One ColPali process. The scripts print `COLPALI INFERENCE PASSED`, `ALL COLPALI API TESTS PASSED`, `QDRANT PAGES COLLECTION READY`, `PGVECTOR CHUNKS READY`, `GRANITE EMBEDDINGS READY`, `DOCLING CHUNKS READY`, `WHISPER READY`, `INGEST COMPLETE`, and `BENCHMARK SCORED`.

`bash build-injector.sh` with no arguments only checks the connection. A second ingest of an unchanged file skips the GPU work. `pages_per_second` counts embedded pages, not skips.

When those images exist, `bash deploy/quadlet/install.sh` starts them under the user service manager. The injector is not started that way. Kubernetes files under `deploy/k8s/` are not applied. On a one-GPU node, ColPali and Granite cannot both hold `nvidia.com/gpu: 1`. Podman shares the card with `nvidia.com/gpu=all`.

## What the numbers are

Four checks, kept apart. None of them says one system retrieves better in general.

**Wiring check.** `lab-notes.pdf`, three pages, three questions, 2026-12-16. Each question uses words from one page. A hit counts when the document and the page match.

| Run | What it ranks | Device | Recall@5 | MRR | nDCG@5 |
| --- | --- | --- | --- | --- | --- |
| Injector visual | ColPali multivectors, Qdrant MaxSim | GPU, RTX 3060, 4-bit | 1.000 | 1.000 | 1.000 |
| Injector text | Postgres English full-text | CPU | 1.000 | 1.000 | 1.000 |
| Injector dense | Granite embedding 30M, 384-d | GPU, beside ColPali | 1.000 | 1.000 | 1.000 |
| Injector fused | Reciprocal rank fusion, k=60 | GPU and CPU | 1.000 | 1.000 | 1.000 |
| Docs2DB | Docling, Granite 30M, pgvector, rerank | CPU | 1.000 | 1.000 | 1.000 |

Every labeled page was first. That shows the pipes connect.

**Corpus.** `benchmarks/fixtures/corpus-v1/` is synthetic: six PDFs, 30 pages, 20 questions. Twelve questions ask about a sentence. Eight ask about a mark on a figure (a tall bar, a large slice, a red row, a red link, a star, a dashed path, an outline, a green badge). `lab-notes.pdf` is not in this average. Docs2DB does not see the video clip.

| Run | Recall@5 | MRR | nDCG@5 | Query p50 / p95 |
| --- | --- | --- | --- | --- |
| Injector visual | 1.000 | 0.967 | 0.975 | 50 ms / 52 ms |
| Injector text | 0.350 | 0.350 | 0.350 | 1 ms / 1 ms |
| Injector dense | 0.900 | 0.882 | 0.882 | 7 ms / 7 ms |
| Injector fused | 1.000 | 0.900 | 0.925 | 57 ms / 60 ms |
| Docs2DB | 0.950 | 0.892 | 0.907 | — |

Full-text keeps a page only when the English query matches. Several questions use different words than the page, so that list is empty and text recall is 0.350. The dense list still names the page for most of those. Visual recall is 1.000. The starred-switch question was not the first visual hit, which is the 0.967 MRR. Fusion recall is 1.000. On a few figure questions the other lists pulled a different page into first place.

Docs2DB is the same six PDFs through the CPU text pipeline. Recall is 0.950. The tallest-bar question was not in its top 5. The red-row question ranked a sentence that names the hosts ahead of the figure. Its ingest took 48 seconds. The injector embedded the prose PDFs at about 0.7 pages/sec and the figure PDFs at about 0.2 pages/sec on this machine. Hit files: `benchmarks/results/injector.jsonl` and `benchmarks/results/docs2db-corpus.jsonl`.

Granite in the injector is on the GPU. Docs2DB embeds with the CPU torch wheel in its own virtualenv, skips contextual chunks, and relabels body lines Docling marked as headings. The three-page wiring file is still `benchmarks/results/docs2db.jsonl`.

**Open RAG Bench, Stage A.** 2026-12-17. Forty golden arXiv papers and forty hard-negative papers, 80 PDFs in the index. Three hundred two questions cite the golden papers. A label is a paper and a section. `text-image` asks about a figure, `text-table` about a table, and `text-table-image` about both. Injector dense is Granite 30M on the GPU. Docs2DB is Granite 30M on CPU. Each stored list is the first 10 hits. Each cell is Recall@5 / MRR / nDCG@5.

Document score. A hit counts when the paper matches. Pages of one paper collapse to one hit at the highest score. All 302 questions are in this table. The 40 hard negatives are in the index.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 302 | 0.990 / 0.985 / 0.986 | 0.255 / 0.255 / 0.255 | 0.967 / 0.929 / 0.937 | 1.000 / 0.990 / 0.993 | 0.997 / 0.997 / 0.997 |
| text | 186 | 0.984 / 0.978 / 0.980 | 0.355 / 0.355 / 0.355 | 0.968 / 0.924 / 0.934 | 1.000 / 0.987 / 0.990 | 0.995 / 0.995 / 0.995 |
| text-image | 75 | 1.000 / 0.991 / 0.993 | 0.067 / 0.067 / 0.067 | 0.947 / 0.903 / 0.911 | 1.000 / 0.993 / 0.995 | 1.000 / 1.000 / 1.000 |
| text-table | 15 | 1.000 / 1.000 / 1.000 | 0.067 / 0.067 / 0.067 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 |
| text-table-image | 26 | 1.000 / 1.000 / 1.000 | 0.192 / 0.192 / 0.192 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 |

Page score. A hit counts when the paper and the crosswalk page both match. The crosswalk is `benchmarks/fixtures/open-rag/crosswalk.jsonl`. Nine questions have no page. All nine are `text`. They remain in the document table. This table has 293 questions.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 293 | 0.772 / 0.676 / 0.668 | 0.176 / 0.181 / 0.169 | 0.725 / 0.622 / 0.614 | 0.821 / 0.734 / 0.723 | 0.830 / 0.703 / 0.716 |
| text | 177 | 0.840 / 0.718 / 0.730 | 0.262 / 0.266 / 0.251 | 0.822 / 0.670 / 0.689 | 0.906 / 0.795 / 0.806 | 0.908 / 0.768 / 0.794 |
| text-image | 75 | 0.663 / 0.579 / 0.554 | 0.036 / 0.033 / 0.032 | 0.584 / 0.545 / 0.502 | 0.694 / 0.615 / 0.589 | 0.716 / 0.610 / 0.606 |
| text-table | 15 | 0.833 / 0.742 / 0.747 | 0.067 / 0.067 / 0.067 | 0.600 / 0.526 / 0.526 | 0.900 / 0.712 / 0.746 | 0.867 / 0.583 / 0.647 |
| text-table-image | 26 | 0.582 / 0.632 / 0.523 | 0.064 / 0.096 / 0.067 | 0.544 / 0.576 / 0.476 | 0.566 / 0.678 / 0.528 | 0.603 / 0.601 / 0.539 |

Injector query latency on this index, p50 / p95: visual 926 ms / 1157 ms, text 1107 ms / 1212 ms, dense 52 ms / 62 ms, fused 2092 ms / 2366 ms.

The Docs2DB run that wrote the hit file took 6238 seconds from the resumed conversion through load. Embedding the 80 papers on CPU took 4086 seconds. Loading them took 26 seconds. Hit files: `benchmarks/results/open-rag-injector.jsonl` and `benchmarks/results/open-rag-docs2db.jsonl`. The other 920 papers in the full set are not in this index.

**Media.** `lab-clip.mp4` is three H.264 frames. The injector samples one frame a second, at most eight, and embeds each frame. Docling reads the words on the frame. Whisper `base.en` on CPU attaches each phrase to the frame it was spoken over. There is no separate audio embedding and no caption model. Docs2DB is not run on the clip.

| Question | First hit |
| --- | --- |
| On the frame: "Qdrant MaxSim frame" | `lab-clip.mp4` sample 2, all four injector lists |
| Spoken: "open the door" | `lab-clip.mp4` sample 2 on text, dense, and fused |

The spoken question is not a visual question. The visual list did not put sample 2 first for it.

## Where to read more

| Doc | What it is |
| --- | --- |
| [INJECTOR-PLAN.md](INJECTOR-PLAN.md) | Design, diagrams, and the choices that are locked |
| [PLANS.md](PLANS.md) | 0.0.2 as shipped, then the 0.0.3 corpus comparison and the 0.0.4 live folder |
| [docs/RESULTS.md](docs/RESULTS.md) | What the results page may publish, and what is still unfinished |
| [docs/SPEED.md](docs/SPEED.md) | Why ingest is slow, and the later changes that would speed it up |
| [REQUIREMENTS.md](REQUIREMENTS.md) | Host packages, GPU flags, image versions |
| [docs/LAB.md](docs/LAB.md) | What this VM measured, and what is still open |
| [benchmarks/README.md](benchmarks/README.md) | Fixtures, the scorer, and how to repeat a run |
| [deploy/quadlet/README.md](deploy/quadlet/README.md) | User Quadlet units. Installed on this lab |
| [deploy/k8s/README.md](deploy/k8s/README.md) | Kubernetes manifests. Written, not applied |
