# Lab checkpoint

Checkpoint date: 2026-12-16. This is the history behind the public README: what passed on the lab VM, the runtime pins, and what is still open. The goal and the start path are in [README.md](../README.md). The design is in [INJECTOR-PLAN.md](../INJECTOR-PLAN.md).

## What passed

| Area | State |
| --- | --- |
| RHEL 10 guest, NVIDIA driver, rootless Podman, NVIDIA CDI | Passed |
| ColPali image inference (`localhost/colpali:0.1`) | Passed. `COLPALI INFERENCE PASSED`, shape `[1, 1030, 128]` |
| API and Gin gateway | Passed. `ALL COLPALI API TESTS PASSED`. Gin on `127.0.0.1:8000`, worker at `http://colpali-api:8000` |
| Float32 embedding body through Gin | Passed. Query 10240 bytes, page 527360 bytes, matched the JSON vectors |
| Go injector | Passed. `COLPALI INJECTOR CONNECTED` |
| PDF ingest of `lab-notes.pdf` | Passed. Second run skipped all 3 pages |
| Motion JPEG `lab-clip.mjpeg` | Passed. 3 frames, 1030 vectors each. Re-ingest after H.264 still skipped 3 |
| H.264 `lab-clip.mp4` | Passed. 3 frames embedded, second run skipped 3. Sample 2 holds the on-frame words and "Open the door" |
| Qdrant `pages`, MaxSim, 128-d | Passed, status green |
| Postgres full-text and Granite 384-d | Passed. Six chunk rows carry a vector. Granite adopted the GPU on 2026-12-16 |
| Hybrid bench | Passed. Visual, text, dense, and fused are each Recall@5 1.000, MRR 1.000, nDCG@5 1.000 |
| Docs2DB on the same three questions | Passed as a CPU run. Hit file `benchmarks/results/docs2db.jsonl`. Relevant page is rank 1 on each question |
| Quadlet | Installed for user dasm. Injector unit is not enabled. Postgres volumes use `:Z` |
| Kubernetes | Written under `deploy/k8s/`. Not applied |
| corpus-v1 | 30 synthetic pages, 20 questions. Visual recall@5 1.000. Docs2DB recall@5 0.950. See README |

The GPU is an NVIDIA GeForce RTX 3060 Laptop GPU with 6 GiB. The 4-bit model allocated about 2.2 GiB. Run one ColPali process at a time.

Query embeddings through Gin are 20 vectors of dimension 128. A page image is 1030 vectors of dimension 128. `Accept: application/octet-stream` returns little-endian float32. A request without that header still returns JSON.

## Tree

```text
colpali-injector/
├── INJECTOR-PLAN.md
├── REQUIREMENTS.md
├── docs/LAB.md
├── build-colpali.sh
├── build-colpali-service.sh
├── build-injector.sh
├── deploy/Containerfile          # Go 1.27.5; injector and gateway targets
├── deploy/qdrant/up.sh
├── deploy/postgres/up.sh
├── deploy/granite/up.sh
├── deploy/quadlet/
├── deploy/k8s/
├── cmd/injector/                 # connect, ingest, bench
├── cmd/gateway/
├── internal/                     # colpali, granite, render, qdrant, pgstore, retrieve
├── benchmarks/                   # fixture, scorer, Docs2DB runner, results
├── services/colpali/             # Python GPU worker
├── services/granite/             # Granite 30M embedder, CUDA image
├── services/docling/             # Docling 2.157.0 chunks, CPU
└── services/whisper/             # faster-whisper base.en, CPU
```

Go compiles only inside `deploy/Containerfile`. Python sources live in `services/colpali/` and are not rewritten by the build scripts.

## Validated runtime

| Setting | Value |
| --- | --- |
| Inference image | `localhost/colpali:0.1` from `registry.access.redhat.com/ubi9/python-312` |
| API image | `localhost/colpali-api:0.1` (FastAPI 0.168.1, Uvicorn 0.58.0, one worker) |
| PyTorch / torchvision | 2.8.0+cu128 / 0.23.0 |
| Transformers / accelerate / bitsandbytes | 4.57.3 / 1.11.0 / 0.48.2 |
| Model | `vidore/colpali-v1.3-hf` |
| Quantization | 4-bit NF4, double quantization, compute dtype `float16` |
| Load dtype / device | `torch.float16`, `device_map={"": 0}` |
| Attention | `eager` |
| Processor | `ColPaliProcessor.from_pretrained(MODEL_ID)` |
| Cache | host `$HOME/.cache/colpali` mounted at `/models` (`HF_HOME=/models`) |
| Container user | rootless Podman, `--userns=host --user 0:0` on the GPU worker |
| GPU device | `--device nvidia.com/gpu=all --security-opt=label=disable` |
| Listen address | Gin on `127.0.0.1:8000`. Worker is `http://colpali-api:8000` on the bridge |
| Go images | Gateway on UBI 9 micro. Injector on UBI 9 minimal with `poppler-utils`. Go 1.27.5, Gin 1.12.0 |
| Qdrant | `docker.io/qdrant/qdrant:v1.20.4-unprivileged`, collection `pages`, cosine, `max_sim` |
| Postgres | `docker.io/pgvector/pgvector:pg16`, database `colpali` |
| Granite | `localhost/granite-embed:0.1` from `Containerfile.cuda`, `ibm-granite/granite-embedding-30m-english`, GPU `cuda:0`, port `127.0.0.1:8088` |

## Granite device trial

2026-12-16. The CPU container stayed up. A second container, `granite-gpu`, published `127.0.0.1:8087` and used the ColPali GPU flags. Memory was 2702 MiB before it started and 2948 MiB after, out of 6144. One sentence embedded on both devices had cosine similarity 1.000000. ColPali health stayed ready and a query returned 21 vectors of dimension 128. The cap was 5632 MiB. GPU was adopted. `deploy/granite/up.sh` now starts that CUDA image as `granite`. Docs2DB's own virtualenv remains the CPU torch wheel, so its embed step stays on CPU.

Hub access stays enabled. `HF_HUB_OFFLINE=1` loaded the cached weights and then exited in `ColPaliProcessor.from_pretrained`, because Transformers 4.57.3 still calls the Hugging Face model metadata API. SELinux stays enforcing. The label disable applies only to the GPU container.

## Target shape

```text
Knowledge sources (PDF / DOCX / PPTX / HTML / web / Git)
                        |
          Go injector / CLI and job workers
                /                         \
       Text pipeline                 Visual pipeline
  Docling + contextual chunks     Render each page to image
  Granite dense embeddings        ColPali multivectors
           |                             |
    PostgreSQL / pgvector             Qdrant (MaxSim)
                \                         /
     Source artifacts + provenance in S3/MinIO
                        |
     Unified Go retrieval API, hybrid ranking, citations
                        |
                   MCP / REST
```

The lab path that is running renders each PDF page to an image, embeds it with ColPali, stores the multivector in Qdrant, stores Docling chunks and a Granite vector in Postgres, and fuses the lists with reciprocal rank fusion. H.264 is sampled with ffmpeg. Docling reads the frame. A CPU transcript is attached by timestamp. Audio is not its own embedding. MinIO, a retrieval HTTP API, and applying the Kubernetes manifests are still open.

## Still open

The five plans in [PLANS.md](../PLANS.md) are in place on this VM: Granite on the GPU, Docling chunks, H.264 with OCR plus a CPU transcript, Quadlet installed for the user, and the 30-page corpus next to Docs2DB. An audio embedding model, MinIO, a retrieval HTTP API, and applying the Kubernetes manifests stay behind that release.
