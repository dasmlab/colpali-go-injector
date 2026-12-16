# Requirements

What has to be true on a machine before `build-colpali.sh` and `build-colpali-service.sh` can reproduce this project. Versions below are the ones verified on the lab VM on 2026-12-16.

Host commands are `podman build` and `podman run`. Go is compiled inside `deploy/Containerfile`. Do not install a Go toolchain on the host for this project.

## Host

| Item | Verified value |
| --- | --- |
| OS | Red Hat Enterprise Linux 10.2 (`/etc/redhat-release`: Coughlan), x86_64 |
| User | Unprivileged user. All Podman commands are rootless. |
| GPU | NVIDIA GeForce RTX 3060 Laptop GPU, 6144 MiB |
| NVIDIA driver | `nvidia-driver-cuda-620.70.10-1.el10`, open kernel module `kmod-nvidia-open-dkms-620.70.10-1.el10`. `nvidia-smi` reports 620.70.10. |
| Container toolkit | `nvidia-container-toolkit-1.20.3-1` |
| SELinux | Enforcing. The GPU container passes `--security-opt=label=disable`. SELinux stays on for the rest of the system. |

The GPU container and the smoke test both need the whole 6 GiB. Run one ColPali process at a time.

## Packages

Podman 6 calls `netavark create` when it builds a bridge. Netavark 1.17 does not have that subcommand, so `podman network create` exits 125 and container DNS never starts. This VM had that skew: `podman-6.1.4-4.el10_3` with `netavark-1.17.2-1.el10` and `aardvark-dns-1.17.1-1.el10_2`.

AppStream already has the matching pair. Install both. They share a major.minor and each carries epoch 4, which is what lets them replace the epoch 2 packages:

```bash
sudo dnf update -y netavark aardvark-dns
rpm -q podman netavark aardvark-dns
/usr/libexec/podman/netavark version
```

Verified after that update:

| Package | Version |
| --- | --- |
| podman | 6.1.4-4.el10_3 |
| netavark | 2.1.0-1.el10 (epoch 4) |
| aardvark-dns | 2.1.0-1.el10 (epoch 4) |
| containers-common | 5.8-2.el10 |
| buildah | 1.43.1-7.el10_2 |

`netavark version` prints `"version": "2.1.0"`. The advisory that shipped this netavark is [RHBA-2026:97302](https://access.redhat.com/errata/RHBA-2026:97302). Aardvark-dns 2.1.0 is [RHBA-2026:97316](https://access.redhat.com/errata/RHBA-2026:97316).

Check that a bridge and container DNS work:

```bash
podman network create colpali
podman network ls
```

`colpali` is the network the service script uses. `podman network create` is enough to prove netavark 2 is the binary at `/usr/libexec/podman/netavark`.

## Rootless Podman storage

The packaged `/usr/share/containers/storage.conf` points `graphroot` and `runroot` at root-owned directories. Rootless Podman 6 treats those as overrides and then fails to create its runtime directory. The user-level copy is the fix. Do not change the system file and do not run Podman with sudo.

```bash
mkdir -p ~/.config/containers
sed -e "s|^graphroot = .*|graphroot = \"$HOME/.local/share/containers/storage\"|" \
    -e "s|^runroot = .*|runroot = \"$XDG_RUNTIME_DIR/containers\"|" \
    /usr/share/containers/storage.conf > ~/.config/containers/storage.conf
```

## GPU device

NVIDIA Container Toolkit CDI is already configured on this VM. The device the containers use is `nvidia.com/gpu=all`. Confirm it before the first GPU run:

```bash
nvidia-smi -L
nvidia-ctk cdi list
```

The worker and the smoke test add:

```text
--device nvidia.com/gpu=all --security-opt=label=disable --userns=host --user 0:0
```

`--userns=host --user 0:0` is rootless Podman. The process is root only inside the user namespace, which maps to the unprivileged host user. That is what makes `$HOME/.cache/colpali` writable at `/models`. `--userns=keep-id` fails on this cache.

## Model cache

```text
host:      $HOME/.cache/colpali
container: /models
HF_HOME:   /models
```

Hub access stays enabled. `HF_HUB_OFFLINE=1` loads the cached weights and then exits in `ColPaliProcessor.from_pretrained`, because Transformers 4.57.3 still asks the Hugging Face model API for metadata.

## Images this repo builds

| Image | Role | Built by |
| --- | --- | --- |
| `localhost/colpali:0.1` | CUDA smoke test | `build-colpali.sh` |
| `localhost/colpali-api:0.1` | Python GPU worker | `build-colpali-service.sh` |
| `localhost/colpali-gateway:0.1` | Gin reverse proxy, published on `127.0.0.1:8000` | `deploy/Containerfile` target `gateway` |
| `localhost/colpali-injector:0.1` | Connect, PDF ingest, and the fixture benchmark | `deploy/Containerfile` target `injector` |
| `docker.io/qdrant/qdrant:v1.20.4-unprivileged` | MaxSim page store, collection `pages` | `deploy/qdrant/up.sh` |
| `docker.io/pgvector/pgvector:pg16` | Documents and text chunks | `deploy/postgres/up.sh` |

Python worker, from the Containerfiles:

| Piece | Version |
| --- | --- |
| Base | `registry.access.redhat.com/ubi9/python-312` |
| torch / torchvision | 2.8.0+cu128 / 0.23.0 |
| transformers / accelerate / bitsandbytes | 4.57.3 / 1.11.0 / 0.48.2 |
| FastAPI / Uvicorn | 0.168.1 / 0.58.0, one worker |
| Model | `vidore/colpali-v1.3-hf` |
| Quantization | 4-bit NF4, double quantization, compute `float16` |
| Attention | `eager` |
| Processor | `ColPaliProcessor.from_pretrained(MODEL_ID)` with no `use_fast` argument |

Go images, from `deploy/Containerfile`:

| Piece | Version |
| --- | --- |
| Build stage | `docker.io/library/golang:1.27.5` |
| Module | `go 1.27.5` in `go.mod` |
| JSON | `encoding/json/v2` |
| HTTP front | `github.com/gin-gonic/gin v1.12.0` |
| Gateway runtime | `registry.access.redhat.com/ubi9/ubi-micro`, user `1001:0`, `CGO_ENABLED=0` |
| Injector runtime | `registry.access.redhat.com/ubi9/ubi-minimal` plus `poppler-utils`, user `1001:0`. Ingest runs `--user 0:0` so the data volume is writable |
| Postgres client | `github.com/jackc/pgx/v5` v5.13.0, resolved by `go mod tidy` in the image |

Python sources live in `services/colpali/`. The build scripts compile and run those files. Go sources live under `cmd/` and `internal/`.

## Network

After netavark 2.1.0, the containers share a rootless bridge named `colpali`.

| Container | Address |
| --- | --- |
| `colpali-api` | `http://colpali-api:8000` on the bridge only. No host port. |
| `colpali-gateway` | Bridge DNS, and `127.0.0.1:8000` on the host. `COLPALI_UPSTREAM=http://colpali-api:8000`. |
| `qdrant` | `http://qdrant:6333` on the bridge, and `127.0.0.1:6333` plus `127.0.0.1:6334` on the host. Storage `$HOME/.local/share/colpali-injector/qdrant`. |
| `colpali-pg` | `postgres://colpali:colpali@colpali-pg:5432/colpali` on the bridge, and `127.0.0.1:5432` on the host. Storage `$HOME/.local/share/colpali-injector/postgres`. |
| injector | `COLPALI_URL=http://colpali-gateway:8000`. Work dir `$HOME/.local/share/colpali-injector/work` mounted at `/data`. Fixtures mounted at `/fixtures`. |

The host port is loopback so the API is not on the machine's other interfaces. A Kubernetes service name replaces `COLPALI_URL` and `COLPALI_UPSTREAM` later. The binaries read those variables and do not hard-code the lab bridge.

## Reproduce

From `/home/dasm/colpali-injector`, with the package, storage, CDI, and cache checks above already done:

```bash
bash build-colpali.sh
bash build-colpali-service.sh
bash deploy/qdrant/up.sh
bash deploy/postgres/up.sh
bash build-injector.sh ingest /fixtures/lab-notes.pdf
bash build-injector.sh bench
```

Stop `colpali-api` before the smoke test. The service script replaces it, builds the gateway, runs the query and image checks through Gin, then runs the injector connect check. Qdrant and Postgres stay up across that rebuild. Ingest and bench expect the gateway, Qdrant, and Postgres to already be running.

Success strings:

- `COLPALI INFERENCE PASSED`
- `ALL COLPALI API TESTS PASSED`
- `COLPALI INJECTOR CONNECTED`
- `QDRANT PAGES COLLECTION READY`
- `PGVECTOR CHUNKS READY`
- `INGEST COMPLETE`
- `BENCHMARK SCORED`

Health from the host:

```bash
curl -fsS http://127.0.0.1:8000/health
```
