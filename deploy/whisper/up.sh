#!/bin/bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="localhost/whisper:0.1"
CACHE_DIR="${HOME}/.cache/whisper"
CONTAINER="whisper"
HEALTH_URL="http://127.0.0.1:8090/health"

podman network exists colpali || podman network create colpali
mkdir -p "$CACHE_DIR"

podman build -t "$IMAGE" "${ROOT}/services/whisper"

# CPU only. The model cache is separate from ColPali and Granite.
podman run -d --replace --pull=never \
    --name "$CONTAINER" \
    --network colpali \
    --publish 127.0.0.1:8090:8080 \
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
        echo "whisper exited before ${HEALTH_URL} was ready" >&2
        podman logs "$CONTAINER" >&2 || true
        exit 1
    fi
    sleep 5
done

if [[ "$ready" -ne 1 ]]; then
    echo "whisper did not become ready at ${HEALTH_URL}" >&2
    podman logs "$CONTAINER" >&2 || true
    exit 1
fi

health="$(curl -fsS "$HEALTH_URL")"
printf '%s\n' "$health"
HEALTH="$health" python3 -c '
import json, os
health = json.loads(os.environ["HEALTH"])
if health.get("status") != "ready" or health.get("device") != "cpu":
    raise SystemExit("whisper health is not ready on cpu: %s" % health)
'

echo "WHISPER READY"
