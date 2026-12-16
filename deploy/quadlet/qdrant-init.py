#!/usr/bin/env python3
"""Create collection pages if it is missing. Safe to run again."""

import json
import time
import urllib.error
import urllib.request

BASE = "http://qdrant:6333"


def call(method, path, body=None):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(BASE + path, data=data, method=method)
    if data is not None:
        request.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read()


status, payload = 0, b""
for attempt in range(30):
    try:
        status, payload = call("GET", "/collections/pages")
        break
    except urllib.error.URLError:
        if attempt == 29:
            raise
        time.sleep(1)
if status == 404:
    code, payload = call(
        "PUT",
        "/collections/pages?wait=true",
        {
            "vectors": {
                "size": 128,
                "distance": "Cosine",
                "multivector_config": {"comparator": "max_sim"},
            }
        },
    )
    if code >= 300:
        raise SystemExit(f"create collection failed: {code} {payload!r}")
elif status != 200:
    raise SystemExit(f"collection check failed: {status} {payload!r}")

for field, schema in (
    ("document_id", "keyword"),
    ("page", "integer"),
    ("sha256", "keyword"),
    ("model", "keyword"),
):
    code, payload = call(
        "PUT",
        "/collections/pages/index?wait=true",
        {"field_name": field, "field_schema": schema},
    )
    if code in (200, 409):
        continue
    if code == 400 and b"already" in payload:
        continue
    raise SystemExit(f"index {field} failed: {code} {payload!r}")

print("QDRANT PAGES COLLECTION READY")
