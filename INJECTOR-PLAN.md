# Go injector plan

Checkpoint: 2026-12-16. This is the injector design: containers, wire format, stores, and the phase gates.

The Go injector runs only from a Containerfile, talks to the ColPali GPU worker through the Gin front, and ingests a PDF as page images plus text. That path is up, including Qdrant, Postgres, a GPU Granite arm, a motion-JPEG sample, and a Docs2DB hit file on the same three questions. Still open: Docling as a service in this repo, H.264, latency on a larger corpus, and applying the Quadlet units and Kubernetes manifests.

## What works

| Phase | Work | Gate | State |
| --- | --- | --- | --- |
| 0 | Injector image, Go 1.27.5 inside the Containerfile, calls `http://colpali-gateway:8000` on the `colpali` bridge | Health plus a finite 128-d query. No `go build` on the host | Passed. `COLPALI INJECTOR CONNECTED` |
| 1 | Gin publishes `127.0.0.1:8000` and proxies to `http://colpali-api:8000` | `ALL COLPALI API TESTS PASSED`, then the injector still embeds through Gin | Passed |
| 2 | Python build scripts stop rewriting sources | The Gin sanity test stays green after the scripts only build and run the files in the tree | Passed. Sources stay in `services/colpali/` |
| 3 | Little-endian float32 embedding body, forwarded unchanged by Gin. JSON stays for the sanity script | Binary vectors match the JSON vectors for the same input | Passed. Query 10240 bytes, page 527360 bytes, matched JSON through Gin |
| 4 | Poppler in the injector image. Hash each page, resume from a manifest, embed one page at a time | A second ingest of an unchanged file skips every page | Passed. `INGEST COMPLETE`, then `embedded=0 skipped=3` |
| 5 | Qdrant on the same network. Upsert 128-d multivectors with `max_sim` | On a labeled mini-corpus, the expected page is rank 1 | Passed on `lab-notes.pdf`. Qdrant REST, collection `pages`, 3 points |
| 6 | Text arm with the same document and page ids | Text hits cite a document id and a page | Partial. Full-text and Granite 384-d both cite document and page. Docling is the Docs2DB ingest path, not a service in this repo |
| 7 | Text, visual, and reciprocal rank fusion on the same questions | Three comparable result lists | Partial. `bench` prints them. They are not HTTP routes yet |
| 8 | Recall@K, nDCG@K, MRR, latency, pages/sec, repeat-ingest, then Docs2DB on the same corpus | Numbers for all three modes before any comparison claim | Partial. Fixture Recall@5, MRR, and nDCG@5 are 1.000 for visual, text, dense, and fused. Docs2DB hit file is `benchmarks/results/docs2db.jsonl` and its top page matches on all three questions. No latency percentiles and no pages/sec |
| 9 | Kubernetes manifests. ColPali replica 1 with a GPU. Injector, Gin, and Qdrant on CPU | Manifests match the Podman network | Written in `deploy/quadlet/` and `deploy/k8s/`. Not installed and not applied |
| 10 | Media past a PDF page | A short video contributes frames the existing image route can embed. Audio has its own model and its own store | Motion JPEG passed. `lab-clip.mjpeg` embedded 3 frames, 1030 vectors each. UBI 9 has no ffmpeg, so H.264 is still open. Audio is still a separate model |

## Containers that are running

```mermaid
flowchart TD
  pdf["lab-notes.pdf"]
  injector["Injector image\nconnect, ingest, bench"]
  poppler["Poppler\nPNG plus page text"]
  gin["Gin\n127.0.0.1:8000"]
  gpu["Python ColPali\ncolpali-api:8000"]
  qdrant["Qdrant pages\nMaxSim, 128-d"]
  pg["Postgres chunks\nEnglish full-text"]
  score["RRF k=60\nbenchmarks/score"]

  pdf --> injector
  injector --> poppler
  poppler -->|"POST /v1/embed/image"| gin
  gin --> gpu
  injector --> qdrant
  injector --> pg
  qdrant --> score
  pg --> score
```

Each fixture page is a PNG. ColPali returned 1030 vectors of dimension 128 for every page. The text arm stores the words Poppler extracted from that same page. The bench line `visual=lab-notes.pdf#1` is the image ranking. The line `text=lab-notes.pdf#1` is full-text. Fusion uses both lists.

The fixture pages are simple typeset sentences, so both arms can win. A diagram, a slide, or a scan is the case the image arm is for: the words may be weak and the page picture is what ColPali ranks.

## Target shape

```mermaid
flowchart TD
  sources["PDFs, office files, video frames"]
  injector["Injector image"]
  gin["Gin front"]
  docling["Docling + Granite"]
  qdrant["Qdrant MaxSim"]
  colpali["Python GPU"]
  postgres["pgvector"]
  hybrid["Hybrid RRF"]
  serve["REST and MCP"]

  sources --> injector
  injector --> gin
  injector --> docling
  injector --> qdrant
  gin --> colpali
  docling --> postgres
  qdrant --> hybrid
  postgres --> hybrid
  hybrid --> serve
```

The first hop is injector to Gin to the Python GPU worker. That hop is the path in use now. Docling, MinIO, MCP, and applying the Kubernetes manifests are still open.

## HTTP front

Gin is the published API. It sits on `net/http`, so the gateway is a normal reverse proxy with HTTP/2 in front of the Python worker. A ColPali query is on the order of 50 ms once the model is warm, and a cold page embed is a few hundred milliseconds, so the router is not the budget.

Fiber is faster on a hello-world because it replaces `net/http` with fasthttp. It has no HTTP/2. Gorilla/mux was archived in 2022. GoMLX and Hugot do not run `vidore/colpali-v1.3-hf`. The Python worker keeps the validated 4-bit load, eager attention, and the 6 GiB GPU. The Go library that talks to vectors is the Qdrant REST client in `internal/qdrant`.

## Locked choices

- Go 1.27.5 is pinned in `deploy/Containerfile` (`GOTOOLCHAIN=local`). The host commands stay `podman build` and `podman run`.
- JSON embed routes stay so `build-colpali-service.sh` keeps its current bodies.
- One ColPali process. The worker uses `--device nvidia.com/gpu=all --security-opt=label=disable --userns=host --user 0:0`. The injector does not take the GPU. Ingest runs `--user 0:0` so it can write `/data`.
- GPU calls stay serial. The manifest under `$HOME/.local/share/colpali-injector/work` is the repeat-ingest gate.
- Qdrant is `v1.20.4-unprivileged` on the `colpali` bridge. Collection `pages`, size 128, cosine, `multivector_config.comparator=max_sim`. The live client uses REST on port 6333. gRPC 6334 is published and unused.
- Postgres is `pgvector/pgvector:pg16`. `chunks.embedding` is `vector(384)` and is null. Ranking today is `ts_rank` on English full-text. Granite fills that column later. Do not invent 384-d vectors.
- Page images and the manifest are on a local directory. That directory becomes a PVC of the same layout. MinIO waits until a second node needs the bytes.
- Docs2DB is an external run. Its hit file, when it exists, is `benchmarks/results/docs2db.jsonl` and uses the same `{document, page}` shape. This repo does not reimplement Docs2DB.

## Images

| Image | Role |
| --- | --- |
| `localhost/colpali-injector:0.1` | UBI 9 minimal, `poppler-utils`, user `1001:0`. Commands: `connect`, `ingest <pdf>`, `bench`. Environment: `COLPALI_URL`, `QDRANT_URL`, `DATABASE_URL`, `DATA_DIR`, `QUESTIONS`. |
| `localhost/colpali-gateway:0.1` | Gin on UBI 9 micro. Publishes `127.0.0.1:8000`. `COLPALI_UPSTREAM=http://colpali-api:8000`. |
| `localhost/colpali-api:0.1` | Python GPU worker. Unpublished except bridge DNS. |
| `docker.io/qdrant/qdrant:v1.20.4-unprivileged` | MaxSim store. |
| `docker.io/pgvector/pgvector:pg16` | Documents and text chunks. |

## Audio and video

ColPali embeds a page image and a text query. It does not embed a waveform or a video container.

What already counts as media is the page picture: Poppler writes a PNG, and that PNG is the body of `POST /v1/embed/image`. The three fixture pages are images of text, which is why the result can look like a text-only test. The visual column in the bench output is the ColPali ranking of those images.

Video fits the model we have by sampling frames and sending each frame through that same image route, stored like a page (`document`, frame number, sha256). Audio does not. A transcript can join the text arm. An audio embedding needs another model and another collection, beside ColPali, and it has to share document and time identity so fusion can still cite one hit.

`lab-clip.mjpeg` and `lab-clip.mp4` both take that image route. The MP4 path samples frames with a pinned static ffmpeg, reads each frame with Docling, and joins a CPU transcript to that sample. An audio embedding collection stays out of 0.0.2.

## Execution

Six leftovers, three tracks. Tracks stay in their own directories until a join step wires them.

```mermaid
flowchart LR
  subgraph wire ["Track A, running path"]
    sources["Python files stay in the tree"]
    raw["float32 body through Gin"]
    video["Video frames on the image route"]
    sources --> raw --> video
  end
  subgraph text ["Track B, CPU text"]
    granite["Granite 30M, 384-d"]
    docling["Docling"]
    docs2db["Docs2DB on the same 3 questions"]
    granite --> docling
    granite --> docs2db
  end
  subgraph ship ["Track C, ship the containers"]
    quadlet["Quadlet units"]
    k8s["Kubernetes manifests"]
    quadlet --> k8s
  end
```

| Track | Owns | Leaves alone | Done when |
| --- | --- | --- | --- |
| A | `build-colpali.sh`, `build-colpali-service.sh`, `services/colpali/`, `internal/colpali/`, then `internal/render/` and the injector for video frames | Qdrant, Postgres, Granite, manifests | JSON sanity test still passes. A raw float32 body through Gin matches that JSON. A short video stores one point per sampled frame. |
| B | `services/granite/`, `deploy/granite/`, then `services/docling/`, `deploy/docling/`, `benchmarks/docs2db/` | The ColPali GPU process and Track A files | Granite fills `chunks.embedding`. Docling reads a PDF into the same document and page ids. Docs2DB writes `benchmarks/results/docs2db.jsonl` and the scorer prints its numbers. |
| C | `deploy/quadlet/`, `deploy/k8s/` | Running containers. Do not apply the manifests on this VM. | Units and manifests match the Podman flags already in the up scripts. |

Order inside Track A: stop the heredoc rewrite, then the float32 body, then video frames. Gin is already a reverse proxy, so the raw body needs no gateway parse step. The client sends `Accept: application/octet-stream`. The worker returns little-endian float32 and puts the shape in `X-Vectors` and `X-Dimensions`. A missing Accept header still returns JSON.

Order inside Track B: Granite on CPU, model `ibm-granite/granite-embedding-30m-english`, no GPU flags, its own cache at `$HOME/.cache/granite`. Docling comes after that client can write a 384-d vector. Docs2DB is the upstream project, run on `lab-notes.pdf` and the three questions, and it does not replace this injector.

Track C writes files only. Applying Quadlet or Kubernetes waits until Track A and the Granite service have settled, because those change the injector image and add a container.
