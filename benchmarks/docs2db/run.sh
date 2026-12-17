#!/bin/bash
# Run upstream Docs2DB and docs2db-api on benchmarks/fixtures/lab-notes.pdf.
# Postgres is a private rootless container. It never publishes 5432, 6333, or 8000.
# Embeddings stay on CPU. This script does not attach an NVIDIA device and does not
# set HF_HUB_OFFLINE.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PDF="$ROOT/benchmarks/fixtures/lab-notes.pdf"
QUESTIONS="$ROOT/benchmarks/fixtures/questions.jsonl"
RESULTS="$ROOT/benchmarks/results/docs2db.jsonl"
CORPUS=""
if [ -n "${1:-}" ]; then
    if [ -d "$1" ]; then
        CORPUS="$(cd "$1" && pwd)"
        QUESTIONS="${2:-$CORPUS/questions.jsonl}"
        PDF=""
        DOCUMENT=""
        RESULTS="$ROOT/benchmarks/results/docs2db-corpus.jsonl"
    else
        PDF="$1"
        DOCUMENT="$(basename "$PDF")"
        QUESTIONS="${2:-$QUESTIONS}"
        RESULTS="${3:-$RESULTS}"
    fi
fi
# Directory mode writes the corpus-v1 file unless this is set. Stage A uses it
# so that run does not replace benchmarks/results/docs2db-corpus.jsonl.
if [ -n "${DOCS2DB_RESULTS:-}" ]; then
    RESULTS="$DOCS2DB_RESULTS"
fi
CACHE="${DOCS2DB_CACHE:-$HOME/.cache}"
SRC="${DOCS2DB_SRC:-$CACHE/docs2db}"
API="${DOCS2DB_API_SRC:-$CACHE/docs2db-api}"
WORK="${DOCS2DB_WORK:-$CACHE/docs2db-bench}"
CONTAINER="docs2db-bench-db"
PROJECT="docs2db-bench"
DB_USER="docs2db"
DB_PASSWORD="docs2db"
DB_NAME="ragdb"
if [ -z "$CORPUS" ] && [ -z "${DOCUMENT:-}" ]; then
    DOCUMENT="lab-notes.pdf"
fi

export PATH="$HOME/.local/bin:$PATH"

blocker() {
    echo "BLOCKER: $*" >&2
    exit 1
}

port_open() {
    python3 - "$1" <<'PY'
import socket, sys
port = int(sys.argv[1])
sock = socket.socket()
sock.settimeout(0.2)
try:
    raise SystemExit(0 if sock.connect_ex(("127.0.0.1", port)) == 0 else 1)
finally:
    sock.close()
PY
}

pick_port() {
    local candidate
    for candidate in 55432 55433 55434 55435; do
        case "$candidate" in
            5432|6333|8000) continue ;;
        esac
        if ! port_open "$candidate"; then
            echo "$candidate"
            return 0
        fi
    done
    return 1
}

cleanup() {
    local status=$?
    if [ -n "${COMPOSE_FILE:-}" ] && [ -f "$COMPOSE_FILE" ]; then
        podman compose -f "$COMPOSE_FILE" --profile prod down --volumes >/dev/null 2>&1 || true
    fi
    if podman container exists "$CONTAINER" >/dev/null 2>&1; then
        podman rm -f "$CONTAINER" >/dev/null 2>&1 || true
    fi
    if [ "$status" -ne 0 ]; then
        echo "Docs2DB bench database removed after failure (exit $status)." >&2
    fi
}

if [ -n "$CORPUS" ]; then
    if ! compgen -G "$CORPUS/*.pdf" >/dev/null || [ ! -f "$QUESTIONS" ]; then
        blocker "corpus directory needs PDFs and questions.jsonl"
    fi
elif [ ! -f "$PDF" ] || [ ! -f "$QUESTIONS" ]; then
    blocker "fixture PDF or questions.jsonl is missing"
fi
if ! command -v podman >/dev/null 2>&1; then
    blocker "podman is not installed"
fi
if [ "$(podman info --format '{{.Host.Security.Rootless}}' 2>/dev/null || true)" != "true" ]; then
    blocker "podman is not rootless; Docs2DB's database container is not started"
fi
if ! command -v uv >/dev/null 2>&1; then
    blocker "uv is not on PATH. Install it as the user (https://docs.astral.sh/uv/) and re-run. Root is not required."
fi
if ! command -v podman-compose >/dev/null 2>&1; then
    echo "Installing podman-compose into the user tool directory..."
    uv tool install podman-compose
fi
if ! podman compose version >/dev/null 2>&1; then
    blocker "podman compose has no provider. docs2db db-start cannot create its database."
fi

# Ingest and chunk stay on CPU. The docs2db venv installs the CPU torch wheel,
# so the embed step cannot move to the GPU by unsetting this variable.
# The injector's Granite service is the GPU path.
export CUDA_VISIBLE_DEVICES=""
unset NVIDIA_VISIBLE_DEVICES || true
# Leave model downloads enabled. Never export HF_HUB_OFFLINE.
unset HF_HUB_OFFLINE || true
# The injector's DATABASE_URL points at colpali-pg on 5432. Docs2DB must not inherit it.
unset DATABASE_URL || true
unset DOCS2DB_DB_URL || true

if [ ! -d "$SRC/.git" ]; then
    git clone --depth 1 https://github.com/rhel-lightspeed/docs2db.git "$SRC"
fi
if [ ! -d "$API/.git" ]; then
    git clone --depth 1 https://github.com/rhel-lightspeed/docs2db-api.git "$API"
fi
if [ ! -x "$SRC/.venv/bin/docs2db" ]; then
    (cd "$SRC" && uv sync --no-dev)
fi
if [ ! -x "$API/.venv/bin/python" ]; then
    (cd "$API" && uv sync --no-dev)
fi

PORT="$(pick_port)" || blocker "no free host port outside 5432, 6333, and 8000"
case "$PORT" in
    5432|6333|8000) blocker "refusing to publish Docs2DB on port $PORT" ;;
esac

mkdir -p "$WORK/sources" "$ROOT/benchmarks/results"
# A resumed run keeps source.json files already written. docs2db ingest skips
# those papers. A fresh run clears the work directory first.
if [ -z "${DOCS2DB_RESUME:-}" ]; then
    rm -rf "$WORK/sources/"* "$WORK/docs2db_content"
    if [ -n "$CORPUS" ]; then
        cp "$CORPUS"/*.pdf "$WORK/sources/"
    else
        cp "$PDF" "$WORK/sources/$DOCUMENT"
    fi
fi
COMPOSE_FILE="$WORK/postgres-compose.yml"
cat >"$COMPOSE_FILE" <<EOF
name: ${PROJECT}

services:
  db:
    container_name: ${CONTAINER}
    profiles: ["prod"]
    image: docker.io/pgvector/pgvector:pg17
    restart: "no"
    environment:
      POSTGRES_USER: ${DB_USER}
      POSTGRES_PASSWORD: ${DB_PASSWORD}
      POSTGRES_DB: ${DB_NAME}
    ports:
      - 127.0.0.1:${PORT}:5432
    volumes:
      - pgdata:/var/lib/postgresql/data

volumes:
  pgdata:
EOF

export POSTGRES_HOST="127.0.0.1"
export POSTGRES_PORT="$PORT"
export POSTGRES_DB="$DB_NAME"
export POSTGRES_USER="$DB_USER"
export POSTGRES_PASSWORD="$DB_PASSWORD"
export DOCS2DB_DB_HOST="127.0.0.1"
export DOCS2DB_DB_PORT="$PORT"
export DOCS2DB_DB_DATABASE="$DB_NAME"
export DOCS2DB_DB_USER="$DB_USER"
export DOCS2DB_DB_PASSWORD="$DB_PASSWORD"

trap cleanup EXIT

echo "Starting Docs2DB Postgres on 127.0.0.1:${PORT} (container port 5432 only)."
(
    cd "$WORK"
    "$SRC/.venv/bin/docs2db" db-start
)

published="$(podman port "$CONTAINER" 2>/dev/null || true)"
echo "$published"
# The container's own 5432/tcp is expected. Reject a host bind of the lab ports.
# The pattern starts with "-", so pass "--" or grep treats it as an option.
if printf '%s\n' "$published" | grep -Eq -- '-> (127\.0\.0\.1|0\.0\.0\.0|\[::\]):(5432|6333|8000)$'; then
    blocker "Docs2DB published a lab port. The container is removed on exit."
fi
if ! printf '%s\n' "$published" | grep -q -- ":${PORT}$"; then
    blocker "Docs2DB did not publish 127.0.0.1:${PORT}. Output: ${published}"
fi

ready=0
for _ in $(seq 1 30); do
    if podman exec "$CONTAINER" pg_isready -U "$DB_USER" -d "$DB_NAME" >/dev/null 2>&1; then
        ready=1
        break
    fi
    sleep 1
done
if [ "$ready" -ne 1 ]; then
    blocker "Docs2DB Postgres did not become ready on port ${PORT}"
fi

DOCS2DB="$SRC/.venv/bin/docs2db"
(
    cd "$WORK"
    echo "Ingesting sources under ${WORK}/sources"
    ingest_started=$(date +%s)
    "$DOCS2DB" ingest "$WORK/sources"
    # This fixture uses one font size, so Docling labels the body sentence on
    # each page as a section header. HybridChunker then emits no chunks.
    echo "Relabeling body lines that Docling marked as section headers."
    "$SRC/.venv/bin/python" - "$WORK/docs2db_content" <<'PY'
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
changed = 0
for path in root.glob("**/source.json"):
    data = json.loads(path.read_text())
    for item in data.get("texts", []):
        if item.get("label") == "section_header" and len(item.get("text", "")) > 40:
            item["label"] = "text"
            item.pop("level", None)
            changed += 1
    path.write_text(json.dumps(data, indent=2) + "\n")
if changed == 0:
    print(f"no section headers to relabel under {root}")
else:
    print(f"relabeled {changed} body lines")
PY
    echo "Chunking without an LLM (--skip-context). Ollama is not part of this run."
    "$DOCS2DB" chunk --skip-context
    chunk_count="$(python3 - <<'PY'
import json
from pathlib import Path
total = 0
for path in Path("docs2db_content").rglob("chunks.json"):
    total += int(json.loads(path.read_text()).get("metadata", {}).get("chunk_count", 0))
print(total)
PY
)"
    if [ "$chunk_count" -eq 0 ]; then
        blocker "Docling stored every line of ${DOCUMENT} as a section_header (pages 1-3, six lines). Docs2DB's HybridChunker keeps headings as context and emits a chunk only when body text follows, and always_emit_headings is not available on the docs2db chunk command. Embed has no vectors, load has nothing to insert, and docs2db-api has no rows to search. No ${RESULTS} was written."
    fi
    echo "Embedding on CPU. The docs2db venv torch wheel has no CUDA. The injector Granite service is the GPU embedder."
    # This Granite checkpoint emits bfloat16. numpy() rejects that dtype.
    "$SRC/.venv/bin/python" - "$SRC/src/docs2db/embeddings.py" <<'PY'
import sys
from pathlib import Path
path = Path(sys.argv[1])
text = path.read_text()
old = "result = embeddings.cpu().numpy().tolist()"
new = "result = embeddings.float().cpu().numpy().tolist()"
if old in text:
    path.write_text(text.replace(old, new, 1))
    print("patched granite embed dtype")
elif new in text:
    print("granite embed dtype already patched")
else:
    raise SystemExit("docs2db embeddings.py no longer has the bfloat16 numpy line")
PY
    "$DOCS2DB" embed --workers 1
    echo "Loading into the private database."
    "$DOCS2DB" load --host 127.0.0.1 --port "$PORT" --db "$DB_NAME" --user "$DB_USER" --password "$DB_PASSWORD"
    echo "Docs2DB ingest seconds $(( $(date +%s) - ingest_started ))"
)

echo "Asking the fixture questions through docs2db-api."
"$API/.venv/bin/python" - "$QUESTIONS" "$RESULTS" "$DOCUMENT" <<'PY'
import asyncio
import json
import sys
from pathlib import Path

from docs2db_api.rag.engine import RAGConfig, UniversalRAGEngine

questions_path, results_path, document_name = sys.argv[1:]


def pdf_name(value):
    if isinstance(value, str) and value.lower().endswith(".pdf"):
        return Path(value).name
    if isinstance(value, dict):
        for child in value.values():
            found = pdf_name(child)
            if found:
                return found
    elif isinstance(value, list):
        for child in value:
            found = pdf_name(child)
            if found:
                return found
    return ""


def pages_of(value):
    found = []
    if isinstance(value, dict):
        page_no = value.get("page_no")
        if isinstance(page_no, int) and page_no >= 1:
            found.append(page_no)
        for child in value.values():
            found.extend(pages_of(child))
    elif isinstance(value, list):
        for child in value:
            found.extend(pages_of(child))
    return found


async def ask(engine, question):
    result = await engine.search_documents(question)
    best = {}
    for doc in result.documents:
        pages = pages_of(doc.get("metadata") or {})
        if not pages:
            preview = json.dumps(doc.get("metadata") or {}, default=str)[:500]
            raise SystemExit(
                f"docs2db-api hit has no 1-based page_no in chunk metadata: {preview}"
            )
        score = float(doc["similarity_score"])
        name = pdf_name(doc) or document_name
        if not name:
            raise SystemExit("docs2db-api hit has no pdf name")
        for page in set(pages):
            key = (name, page)
            previous = best.get(key)
            if previous is None or score > previous:
                best[key] = score
    hits = [
        {"document": name, "page": page, "score": score}
        for (name, page), score in sorted(best.items(), key=lambda item: item[1], reverse=True)
    ]
    return hits


async def collect(questions, rerank):
    # Upstream's 0.7 cutoff is applied to cosine similarity before fusion and
    # can drop every page of this three-page fixture. 0.0 keeps that filter
    # from discarding candidates. Rank order is still docs2db-api hybrid search.
    # Refinement needs an OpenAI-compatible LLM (Ollama on port 11434). That
    # service is not running, so refinement stays off.
    config = RAGConfig(
        similarity_threshold=0.0,
        max_chunks=10,
        enable_question_refinement=False,
        enable_reranking=rerank,
    )
    lines = []
    async with UniversalRAGEngine(config) as engine:
        for question in questions:
            hits = await ask(engine, question["text"])
            lines.append(json.dumps({"id": question["id"], "hits": hits}, separators=(",", ":")))
    return lines


async def main():
    questions = []
    for line in Path(questions_path).read_text().splitlines():
        if line.strip():
            questions.append(json.loads(line))
    try:
        lines = await collect(questions, True)
    except Exception as exc:
        print(
            f"Cross-encoder reranking did not start ({exc}). Asking again without it.",
            file=sys.stderr,
        )
        lines = await collect(questions, False)
    Path(results_path).write_text("\n".join(lines) + "\n")
    print(f"Wrote {results_path}")


asyncio.run(main())
PY

echo "Wrote ${RESULTS}"
echo "Stopping the Docs2DB database."
