# ColPali Injector

A Go injector for [ColPali](https://huggingface.co/vidore/colpali-v1.3-hf) page retrieval, scored next to [Red Hat Docs2DB](https://github.com/rhel-lightspeed/docs2db).

ColPali stays in one Python process on the GPU. The injector renders a page, asks that process for a multivector, and stores it in Qdrant. Docling splits the page into text chunks. Granite embeds those chunks in Postgres. A question gets three ranked lists — the picture, English full-text, and the Granite vector — and reciprocal rank fusion (k=60) merges them. Docs2DB is the upstream text pipeline, run unchanged on the same PDFs. Video and audio stay on the injector side.

0.0.2 adds Docling chunks, Granite on the GPU beside ColPali, sampled H.264 with a CPU transcript, a user Quadlet install, and a 30-page comparison next to the original three-page check. 0.0.4 adds the live folder, search while ingest is still going, and a drop-and-ask page on `127.0.0.1:8000`.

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

`bash build-injector.sh` with no arguments only checks the connection. A second ingest of an unchanged file skips the GPU work. `pages_per_second` counts embedded pages, not skips. `ingest-dir` takes a directory of PDFs and overlaps Docling on one paper with ColPali on the next.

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

**Open RAG Bench, full set.** 2026-12-24. Four hundred golden arXiv papers and six hundred hard-negative papers, 1,000 PDFs in the index. Three thousand forty-five questions cite the golden papers. A label is a paper and a section. `text-image` asks about a figure, `text-table` about a table, and `text-table-image` about both. Injector dense is Granite 30M on the GPU. Docs2DB is Granite 30M on CPU. Each stored list is the first 10 hits. Each cell is Recall@5 / MRR / nDCG@5. The Stage A hit files stay at `benchmarks/results/open-rag-injector.jsonl` and `benchmarks/results/open-rag-docs2db.jsonl`.

Document score. A hit counts when the paper matches. Pages of one paper collapse to one hit at the highest score. All 3,045 questions are in this table. The 600 hard negatives are in the index.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 3045 | 0.980 / 0.949 / 0.956 | 0.285 / 0.283 / 0.284 | 0.852 / 0.761 / 0.781 | 0.987 / 0.957 / 0.964 | 0.989 / 0.966 / 0.972 |
| text | 1914 | 0.978 / 0.946 / 0.954 | 0.366 / 0.363 / 0.363 | 0.865 / 0.776 / 0.796 | 0.990 / 0.959 / 0.966 | 0.987 / 0.968 / 0.973 |
| text-image | 763 | 0.980 / 0.945 / 0.953 | 0.165 / 0.163 / 0.164 | 0.813 / 0.720 / 0.740 | 0.976 / 0.950 / 0.956 | 0.995 / 0.960 / 0.969 |
| text-table | 148 | 0.986 / 0.984 / 0.984 | 0.101 / 0.101 / 0.101 | 0.872 / 0.800 / 0.815 | 0.993 / 0.976 / 0.980 | 0.993 / 0.983 / 0.986 |
| text-table-image | 220 | 0.986 / 0.969 / 0.973 | 0.127 / 0.127 / 0.127 | 0.859 / 0.751 / 0.776 | 0.991 / 0.958 / 0.966 | 0.982 / 0.956 / 0.963 |

Page score. A hit counts when the paper and the crosswalk page both match. The crosswalk is `benchmarks/fixtures/open-rag/crosswalk.jsonl`. One hundred seventy-five questions have no page: 134 `text`, 30 `text-image`, 7 `text-table`, and 4 `text-table-image`. They remain in the document table. This table has 2,870 questions.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 2870 | 0.727 / 0.638 / 0.624 | 0.202 / 0.209 / 0.198 | 0.608 / 0.528 / 0.517 | 0.776 / 0.698 / 0.681 | 0.816 / 0.719 / 0.719 |
| text | 1780 | 0.789 / 0.683 / 0.682 | 0.290 / 0.293 / 0.282 | 0.675 / 0.576 / 0.575 | 0.849 / 0.750 / 0.749 | 0.877 / 0.784 / 0.790 |
| text-image | 733 | 0.608 / 0.545 / 0.513 | 0.063 / 0.076 / 0.064 | 0.499 / 0.445 / 0.416 | 0.653 / 0.610 / 0.567 | 0.722 / 0.616 / 0.607 |
| text-table | 141 | 0.727 / 0.632 / 0.622 | 0.059 / 0.071 / 0.061 | 0.530 / 0.477 / 0.461 | 0.741 / 0.661 / 0.645 | 0.799 / 0.647 / 0.661 |
| text-table-image | 216 | 0.618 / 0.580 / 0.525 | 0.047 / 0.058 / 0.048 | 0.475 / 0.454 / 0.411 | 0.619 / 0.595 / 0.538 | 0.638 / 0.576 / 0.544 |

Injector query latency on this index, p50 / p95: visual 5251 ms / 6812 ms, text 6210 ms / 6606 ms, dense 306 ms / 351 ms, fused 11747 ms / 13459 ms.

The resumed Stage B sweep embedded 11,193 pages in 90,286 seconds, 0.124 pages per second. Skipped pages are not in that rate. Stage A landed at 0.1 to 0.3 pages per second. Twenty papers kept their visual pages and failed the text pass. The Docs2DB resume skipped the 1,000 conversions already stored, chunked them in 192 seconds, and embedded them on CPU in 17,440 seconds. The run from that resume through load took 17,731 seconds. Hit files: `benchmarks/results/open-rag-full-injector.jsonl` and `benchmarks/results/open-rag-full-docs2db.jsonl`.

**Media.** `lab-clip.mp4` is three H.264 frames. A file of eight seconds or less still samples one frame a second, at most eight. A longer file samples one frame every ten seconds, at most 32. That 32-frame cap is the GPU budget on this card. A longer file is a coarser scan. Docling reads the words on the frame. Whisper `base.en` on CPU attaches each phrase to the frame it was spoken over. There is no separate audio embedding and no caption model. Docs2DB is not run on the clip. The model weights are unchanged.

| Question | First hit |
| --- | --- |
| On the frame: "Qdrant MaxSim frame" | `lab-clip.mp4` sample 2, all four injector lists |
| Spoken: "open the door" | `lab-clip.mp4` sample 2 on text, dense, and fused |

The spoken question is not a visual question. The visual list did not put sample 2 first for it.

**Live folder, 0.0.4.** Drop a PDF, a still, or a video into `$HOME/.local/share/colpali-injector/inbox`, or open `http://127.0.0.1:8000/` and drop it on the page. The watcher indexes it into Qdrant collection `live` and Postgres database `colpali_live`. The Open RAG collection `pages` stays in place. A question asked while a video is still ingesting can already see a frame that has landed. `search` on the command line, on the gateway, and on `colpali-mcp` returns the same lab-notes top hit as `bench`. The review record is [docs/REVIEW-0.0.4.md](docs/REVIEW-0.0.4.md).

Goose can load the unmodified RHEL server beside this one:

```yaml
extensions:
  linux-mcp-server:
    cmd: linux-mcp-server
  colpali-mcp:
    cmd: /home/dasm/colpali-injector/colpali-mcp
```

`linux-mcp-server` is not patched. `colpali-mcp` has one tool, `search`.

## Where to read more

| Doc | What it is |
| --- | --- |
| [INJECTOR-PLAN.md](INJECTOR-PLAN.md) | Design, diagrams, and the choices that are locked |
| [PLANS.md](PLANS.md) | 0.0.2 as shipped, then the 0.0.3 Stage A table, the 0.0.3-B full set, and the 0.0.4 live folder |
| [docs/RESULTS.md](docs/RESULTS.md) | What the results page may publish, and what is still unfinished |
| [docs/SPEED.md](docs/SPEED.md) | Why ingest is slow, and the later changes that would speed it up |
| [REQUIREMENTS.md](REQUIREMENTS.md) | Host packages, GPU flags, image versions |
| [docs/LAB.md](docs/LAB.md) | What this VM measured, and what is still open |
| [docs/RELEASE-0.0.4.md](docs/RELEASE-0.0.4.md) | 0.0.4 release note |
| [docs/REVIEW-0.0.4.md](docs/REVIEW-0.0.4.md) | 0.0.4 feature tests, results, and the choices behind them |
| [benchmarks/README.md](benchmarks/README.md) | Fixtures, the scorer, and how to repeat a run |
| [deploy/quadlet/README.md](deploy/quadlet/README.md) | User Quadlet units. Installed on this lab |
| [deploy/k8s/README.md](deploy/k8s/README.md) | Kubernetes manifests. Written, not applied |
