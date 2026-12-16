#!/bin/bash
set -euo pipefail

cd "$HOME/colpali-injector"

CACHE_DIR="$HOME/.cache/colpali"
IMAGE="localhost/colpali:0.1"

mkdir -p services/colpali "$CACHE_DIR"

if [ ! -w "$CACHE_DIR" ]; then
    echo "ERROR: Model cache is not writable: $CACHE_DIR"
    exit 1
fi

# Sources live in services/colpali. This script builds and runs them.

echo "=== Building ColPali container ==="

podman build -t "$IMAGE" services/colpali

echo "=== Running ColPali inference test ==="

podman run --rm --pull=never --userns=host --user 0:0 --device nvidia.com/gpu=all --security-opt=label=disable -v "$CACHE_DIR:/models" "$IMAGE"
