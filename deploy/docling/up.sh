#!/bin/bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="localhost/docling:0.1"
CACHE_DIR="${HOME}/.cache/docling"
CONTAINER="docling"
HEALTH_URL="http://127.0.0.1:8089/health"
CHUNK_URL="http://127.0.0.1:8089/v1/chunk"
FIXTURE="${ROOT}/benchmarks/fixtures/lab-notes.pdf"

podman network exists colpali || podman network create colpali

mkdir -p "$CACHE_DIR"

podman build -t "$IMAGE" "${ROOT}/services/docling"

# CPU only. Dedicated cache so Docling weights stay out of the ColPali cache.
podman run -d --replace --pull=never \
    --name "$CONTAINER" \
    --network colpali \
    --publish 127.0.0.1:8089:8080 \
    --env HF_HOME=/models \
    --env CUDA_VISIBLE_DEVICES="" \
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
        echo "docling exited before ${HEALTH_URL} was ready" >&2
        podman logs "$CONTAINER" >&2 || true
        exit 1
    fi
    sleep 5
done

if [[ "$ready" -ne 1 ]]; then
    echo "docling did not become ready at ${HEALTH_URL}" >&2
    podman logs "$CONTAINER" >&2 || true
    exit 1
fi

health="$(curl -fsS "$HEALTH_URL")"
printf '%s\n' "$health"

if [[ ! -f "$FIXTURE" ]]; then
    echo "missing fixture ${FIXTURE}" >&2
    exit 1
fi

body="$(curl -fsS -X POST "$CHUNK_URL" \
    -H "X-Filename: $(basename "$FIXTURE")" \
    -H 'Content-Type: application/pdf' \
    --data-binary @"$FIXTURE")"

python3 -c '
import json, sys
data = json.loads(sys.stdin.read())
pages = {chunk["page"] for chunk in data["chunks"] if chunk.get("text")}
missing = [page for page in (1, 2, 3) if page not in pages]
if missing:
    raise SystemExit("lab-notes.pdf missing chunks on pages %s" % missing)
print("chunks", len(data["chunks"]), "pages", sorted(pages))
' <<<"$body"

echo "DOCLING CHUNKS READY"
