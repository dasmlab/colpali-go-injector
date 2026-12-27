# 0.0.4 review

This is the lab record for 0.0.4 on 2026-12-26. Each feature has the test that was run and the result. The Open RAG collection stayed at 26,401 points. Database `colpali` stayed at 142,869 chunks. The 0.0.3-B hit files were not rewritten. Nothing in this record says the injector beat Docs2DB.

## Decisions

**Live stores stay separate.** Search, the watcher, and the lab-notes replay use Qdrant collection `live` and Postgres database `colpali_live`. Mixing lab questions into the 1,000-paper Open RAG index would change those ranks.

**Shared directories use `:z`.** The gateway writes the inbox and the watcher reads it. A private `:Z` label locks a directory to one container. The first during-clip drop failed with `mkdir /data/pages: permission denied` for that reason. The shared inbox and the live work directory now use `:z`.

**Search lives on the gateway.** One loopback URL, `127.0.0.1:8000`, still proxies ColPali, and now also serves `/search`, `/drop`, and the drop page. A second search port would split the page from the tool it calls. The gateway talks to ColPali at `http://colpali-api:8000` so a search does not call itself.

**The gateway runs as `0:0`.** It has to write the inbox. The previous gateway user `1001:0` could not.

**Media frames get OCR before Whisper returns.** After each frame is in Qdrant, Docling reads that frame and Granite embeds the words. ColPali and Granite still take turns. The during query can then hit the picture while the transcript is still running. The after query is where the spoken words have to land.

**The longer clip is 120 seconds.** The labeled moment is second 50, page 6 under the ten-second budget. A twenty-minute file would spend the 32-frame cap and make the during wait longer without changing the gate.

**The drop page is last and stays on loopback.** It writes the inbox and posts to `/search`. It does not embed. The Kubernetes manifests stay unapplied.

## 1. Frame budget

Unit test: `internal/render/ffmpeg_test.go`. A file of 3 seconds or 8 seconds stays at 1 fps and cap 8. A file of 8.1 seconds or 400 seconds uses `1/10:round=up`, cap 32, interval 10000 ms.

Lab clip: `lab-clip.mp4` still embedded 3 frames, and the second ingest skipped 3.

## 2. Live lab stores

Lab-notes was ingested into `live` and `colpali_live`. Bench scored 1.000 on visual, text, dense, and fused. Open RAG `pages` stayed at 26,401.

## 3. Inbox watcher

`watch.service` is the user service. Dropping `gpu-quota.pdf` with no ingest command printed:

```text
INBOX ingest document=gpu-quota.pdf
INGEST COMPLETE document=gpu-quota.pdf pages=5 embedded=5 skipped=0 chunks=6 seconds=6.7 pages_per_second=0.74
```

The file moved to `inbox/done`. Unit tests in `cmd/injector/watch_test.go` accept PDF, MP4, and PNG names, and skip hidden files and `.log` sidecars.

Delete: after `badge-slide.pdf` had been ingested, removing `inbox/done/badge-slide.pdf` printed `INBOX delete document=badge-slide.pdf`. Live points went from 25 to 20. The live chunk table then held only `gpu-quota.pdf`, `lab-notes.pdf`, and `live-clip.mp4`.

## 4. Live upsert

One-file ingest writes each page hash as soon as the Qdrant upsert succeeds. A video frame logs `LIVE UPSERT` and then `LIVE TEXT`. The during query below ran after page 6 landed and before `INGEST COMPLETE`.

## 5. Search

`bench` on the live lab-notes questions, then the same three questions through CLI `search`, gateway `POST /search`, and MCP `tools/call` `search`:

| Question | bench fused | CLI fused | Gateway fused | MCP fused |
| --- | --- | --- | --- | --- |
| OpenShift GPU infrastructure | lab-notes.pdf#1 | lab-notes.pdf#1 | lab-notes.pdf#1 | lab-notes.pdf#1 |
| Qdrant MaxSim visual retrieval | lab-notes.pdf#2 | lab-notes.pdf#2 | lab-notes.pdf#2 | lab-notes.pdf#2 |
| PostgreSQL pgvector text chunks | lab-notes.pdf#3 | lab-notes.pdf#3 | lab-notes.pdf#3 | lab-notes.pdf#3 |

Each search row includes the chunk snippet. Unit tests cover MCP `initialize` and `tools/list`, and copying a frame timestamp onto a fused hit.

Live lab-notes latency on this small index, p50 / p95: visual 58 / 89 ms, text 1 / 4 ms, dense 9 / 43 ms, fused 68 / 136 ms. The Open RAG fused p50 of about 12 seconds stays the published full-set number.

## 6. Before, during, and after

Question: `Where is the amber relay token?` The words are drawn and spoken at 50 seconds on `live-clip.mp4`. Page 6 is that sample. Timestamp 50000 ms.

| When | Visual | Text | Dense | Fused |
| --- | --- | --- | --- | --- |
| Before the watcher saw the file | lab-notes.pdf#3 | none | gpu-quota.pdf#2 | gpu-quota.pdf#2 |
| During, after page 6 landed, ingest still running | live-clip.mp4#6 | none | gpu-quota.pdf#2 | gpu-quota.pdf#2 |
| After `INGEST COMPLETE` | live-clip.mp4#6 | live-clip.mp4#6 | live-clip.mp4#6 | live-clip.mp4#6 |

The during gate is rank 1 on dense or on visual. Visual was already `live-clip.mp4#6` at 50000 ms while ingest was still running. Dense moved from a miss to a hit after the transcript was attached. The during snippet on page 6 was still empty, because the during query ran after the visual upsert and the OCR of that frame had not yet been read back. Fused during still followed the dense miss. After ingest, the snippet was `amber relay token`.

The watcher sampled one frame every 10 seconds and stored 12 frames. Ingest took 143.4 seconds.

## 7. Lab-notes replay

After the watcher had ingested `gpu-quota.pdf` and `live-clip.mp4`, lab-notes bench on the live stores was still 1.000 on visual, text, dense, and fused.

## 8. Drop page

`GET http://127.0.0.1:8000/` returns the drop-and-ask page. `POST /drop` with `badge-slide.pdf` returned `dropped badge-slide.pdf`. The watcher finished that file in 16 seconds. `POST /search` for `Which rollout state is marked green?` returned `badge-slide.pdf` page 3.

## Unit tests

```text
ok  colpali-injector/cmd/injector
ok  colpali-injector/internal/mcp
ok  colpali-injector/internal/render
ok  colpali-injector/internal/search
```

## What this run learned

- A query during ingest returned the labeled frame on the visual list before the process exited. The first labeled frame landed 27 seconds after the drop.
- The visual list named the spoken moment before Whisper finished. The Granite list moved from a miss to a hit after the transcript was attached.
- Search and ingest shared the one ColPali process. The during query waited its turn and still returned.
- Twelve frames at one every ten seconds were enough to find the labeled moment in a two-minute clip. Page 5 kept a partial transcript fragment, and page 6 still ranked first after ingest.
- A private `:Z` mount broke the shared inbox. `:z` is the label that lets the gateway and the watcher share it.
- Search latency on the live lab index is tens of milliseconds, not the Open RAG full-set seconds.
- CLI search, gateway search, MCP search, and bench named the same lab-notes page.
- The loopback page can drop a PDF and ask a question without a shell. It only writes the inbox and calls gateway search.
