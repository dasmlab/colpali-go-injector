# Publishing the results

The site page copies the tables from this repo. It does not invent a score. It does not say that one system retrieves better than the other.

The public repo is [dasmlab/colpali-go-injector](https://github.com/dasmlab/colpali-go-injector). The numbers that are safe to publish today are in [README.md](../README.md). The runs that are still in progress are in [PLANS.md](../PLANS.md).

## On the page now

Four checks, kept apart. Use the README wording and the README numbers.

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

**Open RAG Bench, Stage A.** Its own block. The set is [vectara/open_ragbench](https://huggingface.co/datasets/vectara/open_ragbench). This run is Stage A: 40 golden papers, 40 hard negatives, 302 questions, scored 2026-12-17. A label is a paper and a section. The full 1,000 papers are not in this index. Injector dense is Granite 30M on the GPU. Docs2DB is Granite 30M on CPU. Each cell is Recall@5 / MRR / nDCG@5. Copy the README numbers.

Document score. A hit counts when the paper matches, after pages of one paper collapse to the highest score. All 302 questions. The 40 hard negatives are in the index.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 302 | 0.990 / 0.985 / 0.986 | 0.255 / 0.255 / 0.255 | 0.967 / 0.929 / 0.937 | 1.000 / 0.990 / 0.993 | 0.997 / 0.997 / 0.997 |
| text | 186 | 0.984 / 0.978 / 0.980 | 0.355 / 0.355 / 0.355 | 0.968 / 0.924 / 0.934 | 1.000 / 0.987 / 0.990 | 0.995 / 0.995 / 0.995 |
| text-image | 75 | 1.000 / 0.991 / 0.993 | 0.067 / 0.067 / 0.067 | 0.947 / 0.903 / 0.911 | 1.000 / 0.993 / 0.995 | 1.000 / 1.000 / 1.000 |
| text-table | 15 | 1.000 / 1.000 / 1.000 | 0.067 / 0.067 / 0.067 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 |
| text-table-image | 26 | 1.000 / 1.000 / 1.000 | 0.192 / 0.192 / 0.192 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 | 1.000 / 1.000 / 1.000 |

Page score. A hit counts when the paper and the crosswalk page both match. Nine questions have no page. All nine are `text`. They remain in the document table. This table has 293 questions.

| Source | Questions | Visual | Text | Dense | Fused | Docs2DB |
| --- | --- | --- | --- | --- | --- | --- |
| all | 293 | 0.772 / 0.676 / 0.668 | 0.176 / 0.181 / 0.169 | 0.725 / 0.622 / 0.614 | 0.821 / 0.734 / 0.723 | 0.830 / 0.703 / 0.716 |
| text | 177 | 0.840 / 0.718 / 0.730 | 0.262 / 0.266 / 0.251 | 0.822 / 0.670 / 0.689 | 0.906 / 0.795 / 0.806 | 0.908 / 0.768 / 0.794 |
| text-image | 75 | 0.663 / 0.579 / 0.554 | 0.036 / 0.033 / 0.032 | 0.584 / 0.545 / 0.502 | 0.694 / 0.615 / 0.589 | 0.716 / 0.610 / 0.606 |
| text-table | 15 | 0.833 / 0.742 / 0.747 | 0.067 / 0.067 / 0.067 | 0.600 / 0.526 / 0.526 | 0.900 / 0.712 / 0.746 | 0.867 / 0.583 / 0.647 |
| text-table-image | 26 | 0.582 / 0.632 / 0.523 | 0.064 / 0.096 / 0.067 | 0.544 / 0.576 / 0.476 | 0.566 / 0.678 / 0.528 | 0.603 / 0.601 / 0.539 |

Injector query latency on this index, p50 / p95: visual 926 ms / 1157 ms, text 1107 ms / 1212 ms, dense 52 ms / 62 ms, fused 2092 ms / 2366 ms. The Docs2DB run that wrote the hit file took 6238 seconds from the resumed conversion through load. Embedding the 80 papers on CPU took 4086 seconds. Loading them took 26 seconds.

## Leave 0.0.4 as a plan

0.0.4 is a folder you drop media into, searchable while ingest is still going, and a `search` tool a client loads beside the MCP server for RHEL. It is not running. The page can mention it as next work. It cannot show a result for it. The plan is the "0.0.4" section of [PLANS.md](../PLANS.md).

## The speed explanation

[docs/SPEED.md](SPEED.md) can go on the page as an explanation, not as a score. It says why ingest is the slow part, why the free half of the 6 GiB card does not make a single call faster, and the four changes that would. Those changes are not in the running ingest. Do not present them as a finished speedup.
