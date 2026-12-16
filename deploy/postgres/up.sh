#!/bin/bash
# Local lab pgvector database. Leaves colpali-api and colpali-gateway alone.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INIT_SQL="${ROOT}/init.sql"
MIGRATE_SQL="${ROOT}/migrate.sql"
DATA_DIR="${HOME}/.local/share/colpali-injector/postgres"
STAGE_DIR="${HOME}/.local/share/colpali-injector/postgres-init"
STAGE_SQL="${STAGE_DIR}/init.sql"
CONTAINER="colpali-pg"
NETWORK="colpali"
HOST_PORT="127.0.0.1:5432"

mkdir -p "$DATA_DIR" "$STAGE_DIR"
cp "$INIT_SQL" "$STAGE_SQL"

if ! podman network exists "$NETWORK"; then
    echo "ERROR: podman network ${NETWORK} does not exist" >&2
    exit 1
fi

choose_image() {
    local candidate
    local -a candidates=(
        "docker.io/pgvector/pgvector:pg16"
        "pgvector/pgvector:pg17"
        "docker.io/pgvector/pgvector:pg17"
    )
    for candidate in "${candidates[@]}"; do
        if podman image exists "$candidate"; then
            echo "$candidate"
            return 0
        fi
        echo "pulling ${candidate}" >&2
        if podman pull "$candidate" >/dev/null; then
            echo "$candidate"
            return 0
        fi
        echo "pull failed for ${candidate}" >&2
    done
    return 1
}

IMAGE="$(choose_image)"

# PGDATA is mode 0700 and owned by the container user, so the host user
# cannot stat it. Look through the rootless user namespace instead.
data_initialized() {
    podman unshare test -s "${DATA_DIR}/PG_VERSION"
}

volume_had_data=0
if data_initialized; then
    volume_had_data=1
fi

RUN_ERR=""

start_pg() {
    local zflag="${1:-}"
    local data_mount="${DATA_DIR}:/var/lib/postgresql/data"
    local init_mount="${STAGE_SQL}:/docker-entrypoint-initdb.d/init.sql:ro"
    local errfile

    if [[ "$zflag" == "Z" ]]; then
        data_mount="${data_mount}:Z"
        init_mount="${STAGE_SQL}:/docker-entrypoint-initdb.d/init.sql:ro,Z"
    fi

    podman rm -f "$CONTAINER" >/dev/null 2>&1 || true
    errfile="$(mktemp)"
    RUN_ERR=""
    if ! podman run -d \
        --name "$CONTAINER" \
        --network "$NETWORK" \
        --publish "${HOST_PORT}:5432" \
        --env POSTGRES_USER=colpali \
        --env POSTGRES_PASSWORD=colpali \
        --env POSTGRES_DB=colpali \
        --volume "$data_mount" \
        --volume "$init_mount" \
        "$IMAGE" >/dev/null 2>"$errfile"; then
        RUN_ERR="$(cat "$errfile")"
        rm -f "$errfile"
        echo "$RUN_ERR" >&2
        return 1
    fi
    rm -f "$errfile"
    wait_for_server
}

wait_for_server() {
    local i status
    # The entrypoint's temporary init server has no TCP listener.
    # Wait until 127.0.0.1 accepts connections, then run the requested check.
    for i in $(seq 1 90); do
        if podman exec "$CONTAINER" pg_isready -h 127.0.0.1 -U colpali >/dev/null 2>&1; then
            podman exec "$CONTAINER" pg_isready -U colpali
            return 0
        fi
        status="$(podman inspect --format '{{.State.Status}}' "$CONTAINER" 2>/dev/null || echo missing)"
        case "$status" in
            running|created) sleep 1 ;;
            *) return 1 ;;
        esac
    done
    return 1
}

access_blocked() {
    local blob=""
    if podman container exists "$CONTAINER"; then
        blob="$(podman logs "$CONTAINER" 2>&1 || true)"
    fi
    blob="${blob}"$'\n'"${RUN_ERR:-}"
    grep -Eqi 'permission denied|selinux' <<<"$blob"
}

apply_init() {
    podman exec -i -e PGPASSWORD=colpali "$CONTAINER" \
        psql -h 127.0.0.1 -U colpali -d colpali -v ON_ERROR_STOP=1 \
        < "$INIT_SQL"
}

apply_migrate() {
    podman exec -i -e PGPASSWORD=colpali "$CONTAINER" \
        psql -h 127.0.0.1 -U colpali -d colpali -v ON_ERROR_STOP=1 \
        < "$MIGRATE_SQL"
}

schema_ready() {
    local ok
    ok="$(podman exec -e PGPASSWORD=colpali "$CONTAINER" \
        psql -h 127.0.0.1 -U colpali -d colpali -tA -v ON_ERROR_STOP=1 -c \
        "SELECT (EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public' AND tablename = 'documents')
             AND EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public' AND tablename = 'chunks'))::text;")"
    [[ "$ok" == "true" ]]
}

# An existing cluster is already container-owned. On an enforcing host the
# unlabeled mount is denied, so remount it with :Z instead of failing first.
zflag=""
if [[ "$volume_had_data" -eq 1 && "$(getenforce 2>/dev/null || true)" == "Enforcing" ]]; then
    zflag="Z"
fi

if ! start_pg "$zflag"; then
    if [[ "$zflag" != "Z" && "$(getenforce 2>/dev/null || true)" == "Enforcing" ]] && access_blocked; then
        echo "SELinux blocked the data mount; retrying with :Z" >&2
        if ! data_initialized; then
            podman unshare find "$DATA_DIR" -mindepth 1 -delete
        fi
        if ! start_pg "Z"; then
            podman logs "$CONTAINER" >&2 || true
            exit 1
        fi
    else
        podman logs "$CONTAINER" >&2 || true
        exit 1
    fi
fi

# docker-entrypoint-initdb.d runs only on an empty data directory.
# Re-apply when this volume already existed, and if the tables are still absent.
if [[ "$volume_had_data" -eq 1 ]] || ! schema_ready; then
    apply_init
fi

if ! schema_ready; then
    echo "ERROR: documents and chunks tables are missing" >&2
    exit 1
fi

apply_migrate

echo "$IMAGE"
echo "$HOST_PORT"
echo "PGVECTOR CHUNKS READY"
