#!/bin/bash
# One-off Granite GPU trial. Does not replace the CPU container "granite".
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="localhost/granite-embed:0.1-cuda"
CACHE_DIR="${HOME}/.cache/granite"
CONTAINER="granite-gpu"
HEALTH_URL="http://127.0.0.1:8087/health"
EMBED_URL="http://127.0.0.1:8087/v1/embed"
CPU_EMBED_URL="http://127.0.0.1:8088/v1/embed"
COLPALI_HEALTH="http://127.0.0.1:8000/health"
SENTENCE="Granite embeds this short sentence."
# 5.5 GiB. Leave headroom on the 6 GiB card for a ColPali page embed.
MEMORY_CAP_MIB=5632

podman network exists colpali || podman network create colpali

if ! podman inspect granite >/dev/null 2>&1; then
    echo "CPU container granite is not running" >&2
    exit 1
fi

echo "MEMORY BEFORE"
nvidia-smi --query-gpu=memory.used,memory.total --format=csv,noheader

podman build -f "${ROOT}/services/granite/Containerfile.cuda" -t "$IMAGE" "${ROOT}/services/granite"

podman rm -f "$CONTAINER" >/dev/null 2>&1 || true
podman run -d --pull=never \
    --name "$CONTAINER" \
    --network colpali \
    --publish 127.0.0.1:8087:8080 \
    --userns=host --user 0:0 \
    --device nvidia.com/gpu=all \
    --security-opt=label=disable \
    --env HF_HOME=/models \
    --volume "${CACHE_DIR}:/models" \
    "$IMAGE"

cleanup() {
    podman rm -f "$CONTAINER" >/dev/null 2>&1 || true
}
trap cleanup EXIT

ready=0
for _ in $(seq 1 360); do
    if curl -fsS "$HEALTH_URL" >/dev/null 2>&1; then
        ready=1
        break
    fi
    running="$(podman inspect -f '{{.State.Running}}' "$CONTAINER" 2>/dev/null || echo false)"
    if [[ "$running" != "true" ]]; then
        echo "granite-gpu exited before ${HEALTH_URL} was ready" >&2
        podman logs "$CONTAINER" >&2 || true
        exit 1
    fi
    sleep 5
done

if [[ "$ready" -ne 1 ]]; then
    echo "granite-gpu did not become ready at ${HEALTH_URL}" >&2
    podman logs "$CONTAINER" >&2 || true
    exit 1
fi

echo "HEALTH"
curl -fsS "$HEALTH_URL"
echo
echo "MEMORY AFTER"
memory_after="$(nvidia-smi --query-gpu=memory.used --format=csv,noheader,nounits | tr -d '[:space:]')"
nvidia-smi --query-gpu=memory.used,memory.total --format=csv,noheader
echo "memory_used_mib=${memory_after}"

gpu_body="$(curl -fsS -X POST "$EMBED_URL" \
    -H 'Content-Type: application/json' \
    -d "{\"text\":\"${SENTENCE}\"}")"
cpu_body="$(curl -fsS -X POST "$CPU_EMBED_URL" \
    -H 'Content-Type: application/json' \
    -d "{\"text\":\"${SENTENCE}\"}")"

cosine="$(python3 -c '
import json, math, sys
gpu, cpu = map(json.loads, sys.stdin.read().splitlines())
a, b = gpu["embedding"], cpu["embedding"]
if len(a) != 384 or len(b) != 384:
    raise SystemExit("expected 384-d vectors")
if not all(math.isfinite(float(v)) for v in a + b):
    raise SystemExit("non-finite value")
dot = sum(x * y for x, y in zip(a, b))
na = math.sqrt(sum(x * x for x in a))
nb = math.sqrt(sum(y * y for y in b))
print(f"{dot / (na * nb):.6f}")
' <<<"${gpu_body}"$'\n'"${cpu_body}")"
echo "cosine=${cosine}"

echo "COLPALI HEALTH"
curl -fsS "$COLPALI_HEALTH"
echo
query_code="$(curl -sS -o /tmp/colpali-query-experiment.json -w '%{http_code}' \
    -X POST http://127.0.0.1:8000/v1/embed/query \
    -H 'Content-Type: application/json' \
    -d '{"text":"where is the qdrant collection"}')"
echo "colpali_query_http=${query_code}"
python3 -c '
import json
data = json.load(open("/tmp/colpali-query-experiment.json"))
vectors = data["embeddings"]
print("colpali_query_shape", len(vectors), len(vectors[0]) if vectors else 0)
'

COSINE="$cosine" MEMORY_MIB="$memory_after" MEMORY_CAP_MIB="$MEMORY_CAP_MIB" QUERY_CODE="$query_code" \
python3 -c '
import os, sys
cosine = float(os.environ["COSINE"])
memory = int(os.environ["MEMORY_MIB"])
cap = int(os.environ["MEMORY_CAP_MIB"])
query = os.environ["QUERY_CODE"]
if query != "200":
    print("KEEP CPU: ColPali query failed")
    sys.exit(2)
if memory >= cap:
    print(f"KEEP CPU: memory {memory} MiB is at or above {cap}")
    sys.exit(2)
if cosine < 0.99:
    print(f"KEEP CPU: cosine {cosine:.6f} is below 0.99")
    sys.exit(2)
print(f"ADOPT GPU: cosine {cosine:.6f} memory {memory} MiB")
'
