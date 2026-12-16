#!/bin/bash
set -euo pipefail

podman network exists colpali || podman network create colpali

mkdir -p "$HOME/.local/share/colpali-injector/qdrant"

primary_image="docker.io/qdrant/qdrant:v1.20.4-unprivileged"
fallback_image="docker.io/qdrant/qdrant:v1.20.4"

if podman pull "$primary_image"; then
    image="$primary_image"
else
    echo "Pull failed for ${primary_image}; using ${fallback_image}" >&2
    podman pull "$fallback_image"
    image="$fallback_image"
fi

# Unprivileged Qdrant runs as uid 1000, the same as this rootless user.
# keep-id gives that uid the storage directory. SELinux is enforcing here, so
# label=disable is required for the bind mount to be writable.
podman run -d --replace \
    --name qdrant \
    --network colpali \
    --userns=keep-id \
    --security-opt label=disable \
    -p 127.0.0.1:6333:6333 \
    -p 127.0.0.1:6334:6334 \
    -v "$HOME/.local/share/colpali-injector/qdrant:/qdrant/storage" \
    "$image"

ready=0
for _ in $(seq 1 60); do
    if curl -fsS http://127.0.0.1:6333/readyz >/dev/null; then
        ready=1
        break
    fi
    if [[ "$(podman inspect -f '{{.State.Running}}' qdrant 2>/dev/null || echo false)" != "true" ]]; then
        break
    fi
    sleep 1
done
if [[ "$ready" -ne 1 ]]; then
    echo "Qdrant did not become ready at http://127.0.0.1:6333/readyz" >&2
    podman logs qdrant >&2 || true
    exit 1
fi

# Payload fields:
#   document_id  keyword
#   page         integer
#   sha256       keyword
#   model        keyword
collection_status=$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:6333/collections/pages)
if [[ "$collection_status" == "404" ]]; then
    curl -fsS -o /dev/null -X PUT 'http://127.0.0.1:6333/collections/pages?wait=true' \
        -H 'Content-Type: application/json' \
        --data-binary @- <<'EOF'
{
  "vectors": {
    "size": 128,
    "distance": "Cosine",
    "multivector_config": {
      "comparator": "max_sim"
    }
  }
}
EOF
elif [[ "$collection_status" != "200" ]]; then
    echo "Unexpected HTTP ${collection_status} checking collection pages" >&2
    exit 1
fi

ensure_index() {
    local field="$1"
    local schema="$2"
    local resp http body
    body=$(printf '{"field_name":"%s","field_schema":"%s"}' "$field" "$schema")
    resp=$(curl -sS -w '\n%{http_code}' -X PUT \
        'http://127.0.0.1:6333/collections/pages/index?wait=true' \
        -H 'Content-Type: application/json' \
        -d "$body")
    http=$(printf '%s\n' "$resp" | tail -n 1)
    body=$(printf '%s\n' "$resp" | sed '$d')
    if [[ "$http" == "200" ]]; then
        return 0
    fi
    if [[ "$http" == "400" || "$http" == "409" ]] && printf '%s' "$body" | grep -q 'already'; then
        return 0
    fi
    echo "Failed to create payload index ${field} (HTTP ${http}): ${body}" >&2
    exit 1
}

ensure_index document_id keyword
ensure_index page integer
ensure_index sha256 keyword
ensure_index model keyword

echo "QDRANT PAGES COLLECTION READY"
curl -fsS http://127.0.0.1:6333/collections/pages \
    | jq '{name: "pages", vectors: .result.config.params.vectors, payload_schema: .result.payload_schema}'
