# Kubernetes manifests

These files describe the same lab containers as the Podman scripts. Do not `kubectl apply` them from the task that added them, and do not apply them on this VM until the image set has settled.

The namespace is `colpali`. In-namespace DNS uses the same hostnames as the `colpali` bridge: `colpali-api:8000`, `colpali-gateway:8000`, `qdrant:6333`, and `colpali-pg:5432`.

| File | Kind | Image |
| --- | --- | --- |
| `namespace.yaml` | Namespace | |
| `colpali-api.yaml` | Deployment, replicas 1, plus ClusterIP Service `colpali-api` port 8000 | `localhost/colpali-api:0.1` |
| `colpali-gateway.yaml` | Deployment plus ClusterIP Service `colpali-gateway` port 8000 | `localhost/colpali-gateway:0.1` |
| `qdrant.yaml` | Deployment plus ClusterIP Service `qdrant` ports 6333 and 6334 | `docker.io/qdrant/qdrant:v1.20.4-unprivileged` |
| `postgres.yaml` | Secret, ConfigMap, Deployment `colpali-pg`, ClusterIP Service port 5432 | `docker.io/pgvector/pgvector:pg16` |
| `granite.yaml` | Deployment plus ClusterIP Service `granite` port 8080 | `localhost/granite-embed:0.1` |
| `docling.yaml` | Deployment plus ClusterIP Service `docling` port 8080 | `localhost/docling:0.1` |
| `whisper.yaml` | Deployment plus ClusterIP Service `whisper` port 8080 | `localhost/whisper:0.1` |
| `injector-job.yaml` | Job, not a Deployment | `localhost/colpali-injector:0.1` |
| `pvc.example.yaml` | Commented PVCs only | |

`localhost/` images are local Podman images. Their `imagePullPolicy` is `Never`. A cluster has to load them onto the node first. This directory does not load them. Qdrant and pgvector use `IfNotPresent`.

## What matches the running containers

The GPU worker requests `nvidia.com/gpu: 1` and stays at one replica. `granite.yaml` requests the same exclusive device. On a one-GPU node those two pods cannot both be scheduled. Podman shares one card by passing `--device nvidia.com/gpu=all` to ColPali and to Granite. Docling and Whisper request no GPU. The pod runs as uid 0, matching `--user 0:0`. It publishes no host port. The Service is ClusterIP. `HF_HUB_OFFLINE` is not set. The model cache mounts at `/models` from an `emptyDir`. The Podman cache is `$HOME/.cache/colpali`. `pvc.example.yaml` has a commented `colpali-models` claim.

The gateway sets `COLPALI_UPSTREAM=http://colpali-api:8000` and requests no GPU. Podman publishes `127.0.0.1:8000`. The Service is ClusterIP on port 8000 and does not bind that host address.

Qdrant keeps the unprivileged image, ports 6333 (REST) and 6334 (gRPC), and storage at `/qdrant/storage`. The pod user and `fsGroup` are 1000, the image uid, which is the cluster stand-in for `--userns=keep-id`. These manifests do not create collection `pages`. `deploy/qdrant/up.sh` does that after the process is ready (128 dimensions, cosine, multivector comparator `max_sim`, then payload indexes on `document_id`, `page`, `sha256`, and `model`).

Postgres uses the lab Secret `colpali-pg`, marked `colpali.lab/credential: lab-only`. User, database, and password are `colpali`. The init ConfigMap is the text of `deploy/postgres/init.sql`, mounted read-only at `/docker-entrypoint-initdb.d/init.sql`. The entrypoint runs that file only on an empty data directory. `up.sh` re-applies the SQL with `psql` when the volume already has a cluster. This manifest does not. Data is an `emptyDir`. The Podman directory is `$HOME/.local/share/colpali-injector/postgres`.

The injector is a Job with `restartPolicy: Never` and `backoffLimit: 0`. The default args are `connect`. Replace them with `ingest` and a PDF path, or with `bench`, before a run. It is not a Deployment and it does not request a GPU. It runs as uid 0 so it can write `/data`. `COLPALI_URL` is `http://colpali-gateway:8000`. `DATABASE_URL` comes from the lab Secret. The fixture and work volumes are `emptyDir` placeholders. Podman bind-mounts `benchmarks/fixtures` at `/fixtures` and `$HOME/.local/share/colpali-injector/work` at `/data`. The empty fixture volume does not contain `lab-notes.pdf` or `questions.jsonl`.

## Podman flags these manifests do not carry

Rootless `--userns=host` maps container uid 0 to the unprivileged host user. `runAsUser: 0` is container uid 0 in the cluster user namespace. The manifests do not set `hostUsers`.

`--security-opt label=disable` on the GPU worker and on Qdrant has no field here. The namespace is `baseline`, not privileged.

`--userns=keep-id` is the Qdrant `runAsUser` / `fsGroup` of 1000, not a user-namespace mode.

The SELinux `:Z` volume suffixes in the injector script and in the Postgres SELinux retry are Podman mount options. They are not in these manifests.

Readiness probes stand in for the wait loops in the shell scripts. They do not create the Qdrant collection and they do not re-apply the Postgres SQL.
