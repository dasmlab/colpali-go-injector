# Publishing the results

The site page copies the tables from this repo. It does not invent a score. It does not say that one system retrieves better than the other.

The public repo is [dasmlab/colpali-go-injector](https://github.com/dasmlab/colpali-go-injector). The numbers that are safe to publish today are in [README.md](../README.md). The next plan is in [PLANS.md](../PLANS.md).

## On the page now

Five checks, kept apart. Use the README wording and the README numbers. The 0.0.4 live folder is its own block.

**Wiring check.** `lab-notes.pdf`, three pages, three questions. Visual, text, dense, and fused, plus Docs2DB, are each Recall@5 1.000, MRR 1.000, nDCG@5 1.000. Every labeled page was first. That shows the pipes connect. Dense is Granite 30M on the GPU. Docs2DB's Granite run is on CPU.

**Corpus.** `benchmarks/fixtures/corpus-v1/`, six synthetic PDFs, 30 pages, 20 questions. This average does not include `lab-notes.pdf` and does not include the video.

| Run | Recall@5 | MRR | nDCG@5 | Query p50 / p95 |
| --- | --- | --- | --- | --- |
| Injector visual | 1.000 | 0.967 | 0.975 | 50 ms / 52 ms |
| Injector text | 0.350 | 0.350 | 0.350 | 1 ms / 1 ms |
| Injector dense | 0.900 | 0.882 | 0.882 | 7 ms / 7 ms |
| Injector fused | 1.000 | 0.900 | 0.925 | 57 ms / 60 ms |
| Docs2DB | 0.950 | 0.892 | 0.907 | — |

Full-text keeps a page only when the English query matches, which is why text recall is 0.350. The dense list still names most of those pages. Visual recall is 1.000. Docs2DB recall is 0.950. Its ingest of the six PDFs took 48 seconds. The injector embedded the prose PDFs at about 0.7 pages/sec and the figure PDFs at about 0.2 pages/sec.

**Media.** `lab-clip.mp4`, three sampled H.264 frames. Docling reads the frame. A CPU transcript attaches the spoken words. There is no Docs2DB column on this block.

| Question | First hit |
| --- | --- |
| On the frame: "Qdrant MaxSim frame" | `lab-clip.mp4` sample 2, all four injector lists |
| Spoken: "open the door" | `lab-clip.mp4` sample 2 on text, dense, and fused |

The spoken question is not a visual question. The visual list did not put sample 2 first for it.

**Open RAG Bench, full set.** Its own block. The set is [vectara/open_ragbench](https://huggingface.co/datasets/vectara/open_ragbench). This run is the full set: 400 golden papers, 600 hard negatives, 3,045 questions, scored 2026-12-24. A label is a paper and a section. Injector dense is Granite 30M on the GPU. Docs2DB is Granite 30M on CPU. Each cell is Recall@5 / MRR / nDCG@5. Copy the README numbers. The Stage A hit files stay where they are.

Document score. A hit counts when the paper matches, after pages of one paper collapse to the highest score. All 3,045 questions. The 600 hard negatives are in the index.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 3045 | 0.980 / 0.949 / 0.956 | 0.285 / 0.283 / 0.284 | 0.852 / 0.761 / 0.781 | 0.987 / 0.957 / 0.964 | 0.989 / 0.966 / 0.972 |
| text | 1914 | 0.978 / 0.946 / 0.954 | 0.366 / 0.363 / 0.363 | 0.865 / 0.776 / 0.796 | 0.990 / 0.959 / 0.966 | 0.987 / 0.968 / 0.973 |
| text-image | 763 | 0.980 / 0.945 / 0.953 | 0.165 / 0.163 / 0.164 | 0.813 / 0.720 / 0.740 | 0.976 / 0.950 / 0.956 | 0.995 / 0.960 / 0.969 |
| text-table | 148 | 0.986 / 0.984 / 0.984 | 0.101 / 0.101 / 0.101 | 0.872 / 0.800 / 0.815 | 0.993 / 0.976 / 0.980 | 0.993 / 0.983 / 0.986 |
| text-table-image | 220 | 0.986 / 0.969 / 0.973 | 0.127 / 0.127 / 0.127 | 0.859 / 0.751 / 0.776 | 0.991 / 0.958 / 0.966 | 0.982 / 0.956 / 0.963 |

Page score. A hit counts when the paper and the crosswalk page both match. One hundred seventy-five questions have no page. They remain in the document table. This table has 2,870 questions.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 2870 | 0.727 / 0.638 / 0.624 | 0.202 / 0.209 / 0.198 | 0.608 / 0.528 / 0.517 | 0.776 / 0.698 / 0.681 | 0.816 / 0.719 / 0.719 |
| text | 1780 | 0.789 / 0.683 / 0.682 | 0.290 / 0.293 / 0.282 | 0.675 / 0.576 / 0.575 | 0.849 / 0.750 / 0.749 | 0.877 / 0.784 / 0.790 |
| text-image | 733 | 0.608 / 0.545 / 0.513 | 0.063 / 0.076 / 0.064 | 0.499 / 0.445 / 0.416 | 0.653 / 0.610 / 0.567 | 0.722 / 0.616 / 0.607 |
| text-table | 141 | 0.727 / 0.632 / 0.622 | 0.059 / 0.071 / 0.061 | 0.530 / 0.477 / 0.461 | 0.741 / 0.661 / 0.645 | 0.799 / 0.647 / 0.661 |
| text-table-image | 216 | 0.618 / 0.580 / 0.525 | 0.047 / 0.058 / 0.048 | 0.475 / 0.454 / 0.411 | 0.619 / 0.595 / 0.538 | 0.638 / 0.576 / 0.544 |

Injector query latency on this index, p50 / p95: visual 5251 ms / 6812 ms, text 6210 ms / 6606 ms, dense 306 ms / 351 ms, fused 11747 ms / 13459 ms. The resumed Stage B sweep embedded 11,193 pages in 90,286 seconds, 0.124 pages per second. Stage A landed at 0.1 to 0.3 pages per second. The Docs2DB resume through load took 17,731 seconds. Embedding the 1,000 papers on CPU took 17,440 seconds.

## Live folder, 0.0.4

Its own block. 0.0.4 is a folder you drop media into, searchable while ingest is still going, and a `search` tool a client loads beside the unmodified MCP server for RHEL. The live stores are Qdrant collection `live` and Postgres database `colpali_live`. Lab-notes on those stores is still 1.000. The during-ingest table and the release note are in [RELEASE-0.0.4.md](RELEASE-0.0.4.md). The Open RAG tables above stay the published measurement. Do not put the live-clip rows into the Docs2DB table.

## The speed explanation

[docs/SPEED.md](SPEED.md) can go on the page as an explanation, not as a score. It says why ingest is the slow part, why the free half of the 6 GiB card does not make a single call faster, and the four changes that would. Those changes are not in the running ingest. Do not present them as a finished speedup.
