# Quadlet templates

These files are the rootless user units. `bash deploy/quadlet/install.sh` copies them to `~/.config/containers/systemd/` and enables the long-running services. The generated `podman run` lines pass `--replace`, so a start replaces a container of the same name.

`%h` in the volume paths is the systemd user-home specifier. It expands only for a user manager. Install these as user units, not as `/etc/containers/systemd` system units.

## Units

| File | Container | Role |
| --- | --- | --- |
| `colpali.network` | network `colpali` | Bridge. `NetworkName=colpali` avoids Quadlet's `systemd-` prefix. |
| `colpali-api.container` | `colpali-api` | GPU worker. No host port. |
| `colpali-gateway.container` | `colpali-gateway` | Gin. Publishes `127.0.0.1:8000`. |
| `qdrant.container` | `qdrant` | Publishes `127.0.0.1:6333` and `127.0.0.1:6334`. |
| `colpali-pg.container` | `colpali-pg` | pgvector. Publishes `127.0.0.1:5432`. |
| `granite.container` | `granite` | GPU Granite. Publishes `127.0.0.1:8088`. |
| `docling.container` | `docling` | CPU chunks. Publishes `127.0.0.1:8089`. |
| `whisper.container` | `whisper` | CPU transcript. Publishes `127.0.0.1:8090`. |
| `qdrant-init.container` | `qdrant-init` | Oneshot. Creates collection `pages` at `http://qdrant:6333`. |
| `injector.container` | `colpali-injector` | Manual one-shot. Not enabled. |

The long-running services, the network, and `qdrant-init` have `[Install]`. The generator adds those units to `default.target`. `injector.container` does not, so it stays manual. `systemctl --user enable` rejects the generated units as transient. `bash deploy/quadlet/install.sh` copies the files, reloads the user manager, and starts the installed set.

## Flags copied from the scripts

`colpali-api` matches `build-colpali-service.sh`: `UserNS=host`, `User=0:0`, `AddDevice=nvidia.com/gpu=all`, `SecurityLabelDisable=true`, `Pull=never`, and `%h/.cache/colpali` at `/models`. It does not use `UserNS=keep-id`. `HF_HUB_OFFLINE` is not set.

`colpali-gateway` matches that script: `COLPALI_UPSTREAM=http://colpali-api:8000`, publish `127.0.0.1:8000:8000`, network `colpali`, no GPU and no user-namespace override.

`qdrant` matches `deploy/qdrant/up.sh`: image `docker.io/qdrant/qdrant:v1.20.4-unprivileged`, `UserNS=keep-id`, `SecurityLabelDisable=true`, and `%h/.local/share/colpali-injector/qdrant` at `/qdrant/storage`. The unit does not create collection `pages`. `up.sh` does that after start (128 dimensions, cosine, multivector comparator `max_sim`, then payload indexes on `document_id`, `page`, `sha256`, and `model`). The script's fallback image `docker.io/qdrant/qdrant:v1.20.4` is not used here.

`colpali-pg` matches the first `podman run` in `deploy/postgres/up.sh`. Lab only: user, database, and password are `colpali`. The data directory is `%h/.local/share/colpali-injector/postgres`. The init file is the staged copy `up.sh` writes at `%h/.local/share/colpali-injector/postgres-init/init.sql`, mounted read-only at `/docker-entrypoint-initdb.d/init.sql`. That entrypoint directory runs only when the data directory is empty. When the volume already has a cluster, `up.sh` applies `deploy/postgres/init.sql` with `psql`. This unit does not. Both volumes use `:Z`. Without it, SELinux enforcing denied `chmod` on the data directory and the unit exited.

Quadlet's own default is `--cgroups=split`. `podman run` without `--cgroups` uses `enabled` (`containers.conf`). Each container sets `CgroupsMode=enabled` for that reason.

## Injector

`injector.container` is manual. It is `Type=oneshot` and `Restart=no`, with no `[Install]` section, so copying the file does not start it at login. The default `Exec=connect` matches `build-injector.sh` with no arguments. The other commands are `ingest`, `ingest-dir`, and `bench`. Change `Exec` before starting, then run:

```
systemctl --user start injector.service
```

`RemainAfterExit=no` returns the service to inactive when the container exits, so a later start runs it again. Do not `systemctl --user enable` it. The job uses `User=0:0` so it can write `/data`. It does not take the GPU and does not set `UserNS=host`. Fixture and work mounts use the same `:Z` suffixes as `build-injector.sh`.

## Generator flags with no off switch

A dry run of Podman 6.1.4's generator (`/usr/libexec/podman/quadlet -dryrun`) shows flags the scripts do not pass. No Quadlet key drops them:

- `--rm` on every unit. `build-injector.sh` already passes `--rm`. The long-running `podman run` lines do not.
- `--sdnotify=conmon` on the long-running units (`Type=notify`): api, gateway, qdrant, postgres, granite, docling, and whisper. The oneshot injector and qdrant-init do not get it.
- `--ignore` on `podman network create`. The scripts use `podman network exists` and create the bridge only when it is missing.

The generator also adds `--replace` and `-d` for the long-running units. Those match `build-colpali-service.sh` and `deploy/qdrant/up.sh`. `deploy/postgres/up.sh` removes the container with `podman rm -f` and then starts it without `--replace`.
