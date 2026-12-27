# 0.0.4

0.0.4 is the live index. Drop a PDF, a still, or a video into a folder, and the injector indexes it without a manual ingest command. A question asked while that ingest is still running can already see a page or a frame that has landed. The model weights do not change. The published Open RAG tables from 0.0.3-B stay the measurement. These notes do not say one system retrieves better.

## What you can do

Drop a file into `$HOME/.local/share/colpali-injector/inbox`, or open `http://127.0.0.1:8000/` and drop it on the page. The watcher indexes it into Qdrant collection `live` and Postgres database `colpali_live`. The Open RAG collection `pages` and database `colpali` stay in place.

Ask a question on that same page, with `search` on the command line, with `POST /search` on the gateway, or with the MCP tool `search` on `colpali-mcp`. A client can load `colpali-mcp` beside the unmodified RHEL server `linux-mcp-server`. Each hit is a document, a page, a timestamp when the hit is a video frame, the chunk text, a score, and a mode. The tool does not write a paragraph.

A file of eight seconds or less still samples one frame a second, at most eight. A longer file samples one frame every ten seconds, at most 32. That 32-frame cap is the GPU budget on this card. A longer file is a coarser scan. Docs2DB is not run on the video.

## What the lab measured

Lab-notes on the live stores is still Recall@5 1.000, MRR 1.000, and nDCG@5 1.000 on visual, text, dense, and fused. CLI search, gateway search, MCP search, and `bench` named the same page for each of the three lab-notes questions.

One two-minute clip carries the words `amber relay token` drawn and spoken at 50 seconds. That moment is page 6, timestamp 50000 ms. The question was `Where is the amber relay token?`

| When | Visual | Text | Dense | Fused |
| --- | --- | --- | --- | --- |
| Before the watcher saw the file | lab-notes.pdf#3 | none | gpu-quota.pdf#2 | gpu-quota.pdf#2 |
| During, after page 6 landed, ingest still running | live-clip.mp4#6 | none | gpu-quota.pdf#2 | gpu-quota.pdf#2 |
| After ingest finished | live-clip.mp4#6 | live-clip.mp4#6 | live-clip.mp4#6 | live-clip.mp4#6 |

The during gate is rank 1 on dense or on visual. Visual already named the labeled frame while ingest was still running. Granite moved from a miss to a hit after the transcript was attached. The watcher stored 12 frames, one every ten seconds. That ingest took 143.4 seconds.

Search latency on this small live index, p50 / p95: visual 58 / 89 ms, text 1 / 4 ms, dense 9 / 43 ms, fused 68 / 136 ms. The Open RAG fused p50 of about 12 seconds stays the published full-set number.

The Open RAG collection stayed at 26,401 points. The 0.0.3 and 0.0.3-b tags stay where they are.

## How to read more

The lab record, including the choices behind the live stores, the shared inbox label, and the drop page, is [REVIEW-0.0.4.md](REVIEW-0.0.4.md). The plan is the 0.0.4 section of [PLANS.md](../PLANS.md). The published tables stay in the [README](../README.md).
