# Publishing the results

The site page copies the tables from this repo. It does not invent a score. It does not say that one system retrieves better than the other.

The public repo is [dasmlab/colpali-go-injector](https://github.com/dasmlab/colpali-go-injector). The numbers that are safe to publish today are in [README.md](../README.md). The runs that are still in progress are in [PLANS.md](../PLANS.md).

## On the page now

Three checks, kept apart. Use the README wording and the README numbers.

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

## Leave a place for 0.0.3

Open RAG Bench is running and has no table yet. Do not publish a score for it until [README.md](../README.md) has one.

When that table arrives, give it its own block. It is not mixed into the corpus above. The set is [vectara/open_ragbench](https://huggingface.co/datasets/vectara/open_ragbench): 1,000 arXiv papers and 3,045 questions. A label is a paper and a section, not a page, so the published table has two scores, paper and page, and it says how many questions the page score dropped. Columns stay visual, text, dense, and fused, plus Docs2DB. Split the rows by how the question was written: text, figure, table, or both. Name the devices: injector Granite on the GPU, Docs2DB Granite on CPU. Say whether the run is Stage A (40 golden papers and 40 hard negatives) or the full 1,000 papers. The plan is the "0.0.3" section of [PLANS.md](../PLANS.md).

## Leave 0.0.4 as a plan

0.0.4 is a folder you drop media into, searchable while ingest is still going, and a `search` tool a client loads beside the MCP server for RHEL. It is not running. The page can mention it as next work. It cannot show a result for it. The plan is the "0.0.4" section of [PLANS.md](../PLANS.md).
