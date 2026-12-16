#!/bin/bash
# Install user Quadlet units. Does not enable the manual injector.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DEST="${HOME}/.config/containers/systemd"
mkdir -p "$DEST"

shopt -s nullglob
units=("$ROOT"/deploy/quadlet/*.container "$ROOT"/deploy/quadlet/*.network)
cp "${units[@]}" "$DEST/"

if command -v loginctl >/dev/null 2>&1; then
    loginctl enable-linger "${USER}" || echo "linger was not enabled; reboot may not start the user services" >&2
fi

systemctl --user daemon-reload
# Generated Quadlet units are already wanted by default.target.
# systemctl enable rejects them as transient. start is the install step.
systemctl --user start \
    colpali-api.service \
    colpali-gateway.service \
    qdrant.service \
    colpali-pg.service \
    granite.service \
    docling.service \
    whisper.service \
    qdrant-init.service
echo "QUADLET INSTALLED"
