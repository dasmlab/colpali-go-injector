#!/bin/bash
set -euo pipefail

cd "$HOME/colpali-injector"

IMAGE=localhost/colpali-injector:0.1
NETWORK=colpali
COLPALI_URL="${COLPALI_URL:-http://colpali-gateway:8000}"
WORK_DIR="${WORK_DIR:-${HOME}/.local/share/colpali-injector/work}"

podman network exists "$NETWORK" || podman network create "$NETWORK"
mkdir -p "$WORK_DIR"

if [ "$(podman inspect --format '{{.State.Status}}' colpali-api 2>/dev/null || true)" != "running" ]; then
    echo "ERROR: colpali-api is not running"
    exit 1
fi

echo "=== Building injector image ==="

podman build -f deploy/Containerfile --target injector -t "$IMAGE" .

echo "=== Running injector ${*:-connect} ==="

podman run --rm --network "$NETWORK" --user 0:0 \
    -e COLPALI_URL="$COLPALI_URL" \
    -e QDRANT_URL="${QDRANT_URL:-http://qdrant:6333}" \
    -e QDRANT_COLLECTION="${QDRANT_COLLECTION:-pages}" \
    -e DATABASE_URL="${DATABASE_URL:-postgres://colpali:colpali@colpali-pg:5432/colpali?sslmode=disable}" \
    -e GRANITE_URL="${GRANITE_URL:-http://granite:8080}" \
    -e DOCLING_URL="${DOCLING_URL:-http://docling:8080}" \
    -e WHISPER_URL="${WHISPER_URL:-http://whisper:8080}" \
    -e DATA_DIR=/data \
    -e QUESTIONS="${QUESTIONS:-/fixtures/questions.jsonl}" \
    -e RESULTS="${RESULTS:-}" \
    -e HITS="${HITS:-}" \
    -v "$PWD/benchmarks/fixtures:/fixtures:ro,Z" \
    -v "$PWD/benchmarks/results:/results:Z" \
    -v "$WORK_DIR:/data:Z" \
    "$IMAGE" "$@"
