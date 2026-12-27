#!/bin/bash
set -euo pipefail

cd "$HOME/colpali-injector"

CACHE_DIR="$HOME/.cache/colpali"
BASE_IMAGE="localhost/colpali:0.1"
IMAGE="localhost/colpali-api:0.1"
CONTAINER="colpali-api"
GATEWAY_IMAGE="localhost/colpali-gateway:0.1"
GATEWAY_CONTAINER="colpali-gateway"
NETWORK="colpali"
PORT=8000

mkdir -p services/colpali "$CACHE_DIR"

if ! podman image exists "$BASE_IMAGE"; then
    echo "ERROR: Validated ColPali base image is missing"
    exit 1
fi

if [ ! -w "$CACHE_DIR" ]; then
    echo "ERROR: Model cache is not writable"
    exit 1
fi

# Sources live in services/colpali. This script builds, starts, and tests them.

echo "=== Building ColPali API container ==="

podman build --pull=never -t "$IMAGE" -f services/colpali/Containerfile.service services/colpali

echo "=== Starting ColPali API service ==="

podman network exists "$NETWORK" || podman network create "$NETWORK"

podman run -d --replace --name "$CONTAINER" --network "$NETWORK" --pull=never --userns=host --user 0:0 --device nvidia.com/gpu=all --security-opt=label=disable -v "$CACHE_DIR:/models" "$IMAGE"

echo "=== Waiting for model initialization ==="

READY=0

for attempt in $(seq 1 90); do
    if [ "$(podman inspect --format "{{.State.Status}}" "$CONTAINER")" != "running" ]; then podman logs "$CONTAINER"; exit 1; fi
    if podman exec "$CONTAINER" python -c 'import urllib.request; urllib.request.urlopen("http://127.0.0.1:8000/health", timeout=2).read()' >/dev/null 2>&1; then
        READY=1
        break
    fi
    sleep 2
done

if [ "$READY" -ne 1 ]; then
    echo "ERROR: ColPali API failed to become ready"
    podman logs "$CONTAINER"
    exit 1
fi

echo "=== Building Gin gateway ==="

podman build -f deploy/Containerfile --target gateway -t "$GATEWAY_IMAGE" .

echo "=== Starting Gin gateway ==="

mkdir -p "$HOME/.local/share/colpali-injector/inbox"
podman run -d --replace --name "$GATEWAY_CONTAINER" --network "$NETWORK" --user 0:0 \
    -e COLPALI_UPSTREAM="http://${CONTAINER}:8000" \
    -e COLPALI_URL="http://${CONTAINER}:8000" \
    -e QDRANT_URL=http://qdrant:6333 \
    -e QDRANT_COLLECTION="${QDRANT_COLLECTION:-live}" \
    -e DATABASE_URL="${DATABASE_URL:-postgres://colpali:colpali@colpali-pg:5432/colpali_live?sslmode=disable}" \
    -e GRANITE_URL=http://granite:8080 \
    -e INBOX_DIR=/inbox \
    -v "$HOME/.local/share/colpali-injector/inbox:/inbox:z" \
    -p "127.0.0.1:$PORT:8000" "$GATEWAY_IMAGE"

READY=0

for attempt in $(seq 1 30); do
    if [ "$(podman inspect --format "{{.State.Status}}" "$GATEWAY_CONTAINER")" != "running" ]; then podman logs "$GATEWAY_CONTAINER"; exit 1; fi
    if curl -fsS --max-time 2 "http://127.0.0.1:$PORT/health" > /dev/null 2>&1; then
        READY=1
        break
    fi
    sleep 1
done

if [ "$READY" -ne 1 ]; then
    echo "ERROR: Gin gateway failed to become ready"
    podman logs "$GATEWAY_CONTAINER"
    exit 1
fi

echo "=== Health check ==="

curl -fsS "http://127.0.0.1:$PORT/health"
echo

echo "=== Testing query and image endpoints through the gateway ==="

podman run --rm -i --network "$NETWORK" --entrypoint python "$IMAGE" - <<'EOF'
import io
import json
import struct
import urllib.request

from PIL import Image, ImageDraw

BASE_URL = "http://colpali-gateway:8000"


def request(endpoint, data, content_type):
    req = urllib.request.Request(
        BASE_URL + endpoint,
        data=data,
        headers={"Content-Type": content_type},
        method="POST",
    )

    with urllib.request.urlopen(req, timeout=120) as response:
        result = json.load(response)

    assert result["dimensions"] == 128
    assert result["vectors"] > 0
    assert len(result["embeddings"]) == result["vectors"]
    assert all(len(vector) == 128 for vector in result["embeddings"])
    return result


def request_float32(endpoint, data, content_type, expected):
    req = urllib.request.Request(
        BASE_URL + endpoint,
        data=data,
        headers={
            "Content-Type": content_type,
            "Accept": "application/octet-stream",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=120) as response:
        assert response.headers["Content-Type"].startswith("application/octet-stream")
        vectors = int(response.headers["X-Vectors"])
        dimensions = int(response.headers["X-Dimensions"])
        body = response.read()
    assert vectors == expected["vectors"]
    assert dimensions == 128
    assert len(body) == vectors * dimensions * 4
    values = struct.unpack("<" + "f" * (vectors * dimensions), body)
    for index, raw in enumerate(values):
        row, column = divmod(index, dimensions)
        assert abs(raw - expected["embeddings"][row][column]) < 1e-5
    print(
        "float32",
        endpoint,
        "bytes",
        len(body),
        "vectors",
        vectors,
    )


query = json.dumps({"text": "Red Hat OpenShift GPU infrastructure"}).encode()
query_json = request("/v1/embed/query", query, "application/json")
request_float32("/v1/embed/query", query, "application/json", query_json)
query_json.pop("embeddings")
print(json.dumps(query_json, indent=2))

image = Image.new("RGB", (768, 1024), "white")
draw = ImageDraw.Draw(image)
draw.text((50, 100), "Red Hat OpenShift", fill="black")

buffer = io.BytesIO()
image.save(buffer, format="PNG")

image_json = request(
    "/v1/embed/image",
    buffer.getvalue(),
    "application/octet-stream",
)
request_float32(
    "/v1/embed/image",
    buffer.getvalue(),
    "application/octet-stream",
    image_json,
)
image_json.pop("embeddings")
print(json.dumps(image_json, indent=2))

print("ALL COLPALI API TESTS PASSED")
EOF

echo "=== Injector container through the gateway ==="

COLPALI_URL="http://${GATEWAY_CONTAINER}:8000" bash build-injector.sh

echo "=== Deployment complete ==="
echo "API:    http://127.0.0.1:$PORT"
echo "Swagger: http://127.0.0.1:$PORT/docs"
echo "Health:  http://127.0.0.1:$PORT/health"
