#!/bin/bash
# Download the Open RAG PDFs that are not already on the 300 GB disk.
# A partial file is renamed only after it starts with %PDF, so a dropped
# connection retries that paper instead of keeping a short file.
set -u
PDFS="${OPEN_RAG_PDFS:-/mnt/open-rag/pdfs}"
URLS="${OPEN_RAG_URLS:-$HOME/.cache/open-rag/pdf_urls.json}"
mkdir -p "$PDFS"
python3 - "$URLS" "$PDFS" <<'PY' | while read -r id url; do
import json, sys
from pathlib import Path
urls = json.loads(Path(sys.argv[1]).read_text())
pdfs = Path(sys.argv[2])
missing = []
for paper, url in sorted(urls.items()):
    dest = pdfs / f"{paper}.pdf"
    if dest.is_file() and dest.stat().st_size > 0:
        continue
    missing.append((paper, url))
print(f"missing {len(missing)}", file=sys.stderr, flush=True)
for paper, url in missing:
    print(f"{paper}\t{url}")
PY
    dest="$PDFS/$id.pdf"
    tmp="$dest.partial"
    if curl -fsSL --retry 5 --retry-all-errors --retry-delay 2 \
        -A "colpali-injector" -o "$tmp" "$url"; then
        if head -c 5 "$tmp" | grep -q '%PDF'; then
            mv "$tmp" "$dest"
            echo "got $id"
        else
            rm -f "$tmp"
            echo "FAIL $id not a pdf"
        fi
    else
        rm -f "$tmp"
        echo "FAIL $id curl"
    fi
    sleep 1
done
echo "DOWNLOAD PASS DONE $(find "$PDFS" -name '*.pdf' | wc -l)"
