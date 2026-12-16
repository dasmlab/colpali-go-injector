#!/bin/bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="localhost/granite-embed:0.1"
CACHE_DIR="${HOME}/.cache/granite"
CONTAINER="granite"
HEALTH_URL="http://127.0.0.1:8088/health"
EMBED_URL="http://127.0.0.1:8088/v1/embed"

podman network exists colpali || podman network create colpali

mkdir -p "$CACHE_DIR"

podman build -t "$IMAGE" "${ROOT}/services/granite"

# Dedicated Granite cache. :Z is required while SELinux is enforcing.
# No GPU device and no --userns=host.
podman run -d --replace --pull=never \
    --name "$CONTAINER" \
    --network colpali \
    --publish 127.0.0.1:8088:8080 \
    --env HF_HOME=/models \
    --volume "${CACHE_DIR}:/models:Z" \
    "$IMAGE"

ready=0
for _ in $(seq 1 360); do
    if curl -fsS "$HEALTH_URL" >/dev/null 2>&1; then
        ready=1
        break
    fi
    running="$(podman inspect -f '{{.State.Running}}' "$CONTAINER" 2>/dev/null || echo false)"
    if [[ "$running" != "true" ]]; then
        echo "granite exited before ${HEALTH_URL} was ready" >&2
        podman logs "$CONTAINER" >&2 || true
        exit 1
    fi
    sleep 5
done

if [[ "$ready" -ne 1 ]]; then
    echo "granite did not become ready at ${HEALTH_URL}" >&2
    podman logs "$CONTAINER" >&2 || true
    exit 1
fi

health="$(curl -fsS "$HEALTH_URL")"
printf '%s\n' "$health"

body="$(curl -fsS -X POST "$EMBED_URL" \
    -H 'Content-Type: application/json' \
    -d '{"text":"Granite embeds this short sentence."}')"

python3 -c '
import json, math, sys
data = json.loads(sys.stdin.read())
embedding = data["embedding"]
if data.get("dimensions") != 384 or len(embedding) != 384:
    raise SystemExit(
        "expected 384 dimensions, got dimensions=%s len=%s"
        % (data.get("dimensions"), len(embedding))
    )
if not all(isinstance(value, (int, float)) and math.isfinite(float(value)) for value in embedding):
    raise SystemExit("embedding contains a non-finite value")
print(len(embedding))
' <<<"$body"

echo "GRANITE EMBEDDINGS READY"
