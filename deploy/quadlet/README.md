# Quadlet templates

These files are templates for a rootless Podman user:

`~/.config/containers/systemd/`

This directory is not that path. Do not copy these units into place, and do not run `systemctl --user daemon-reload`, as part of the task that added them. A later install would generate user services wanted by `default.target`. The generated `podman run` lines pass `--replace`, so starting them replaces a container of the same name.

`%h` in the volume paths is the systemd user-home specifier. It expands only for a user manager. Install these as user units, not as `/etc/containers/systemd` system units.

## Units

| File | Container | Role |
| --- | --- | --- |
| `colpali.network` | network `colpali` | Bridge. `NetworkName=colpali` avoids Quadlet's `systemd-` prefix. |
| `colpali-api.container` | `colpali-api` | GPU worker. No host port. |
| `colpali-gateway.container` | `colpali-gateway` | Gin. Publishes `127.0.0.1:8000`. |
| `qdrant.container` | `qdrant` | Publishes `127.0.0.1:6333` and `127.0.0.1:6334`. |
| `colpali-pg.container` | `colpali-pg` | pgvector. Publishes `127.0.0.1:5432`. |
| `injector.container` | `colpali-injector` | Manual one-shot. Not installed at login. |

The four services and the network have `[Install]`. `injector.container` does not.

## Flags copied from the scripts

`colpali-api` matches `build-colpali-service.sh`: `UserNS=host`, `User=0:0`, `AddDevice=nvidia.com/gpu=all`, `SecurityLabelDisable=true`, `Pull=never`, and `%h/.cache/colpali` at `/models`. It does not use `UserNS=keep-id`. `HF_HUB_OFFLINE` is not set.

`colpali-gateway` matches that script: `COLPALI_UPSTREAM=http://colpali-api:8000`, publish `127.0.0.1:8000:8000`, network `colpali`, no GPU and no user-namespace override.

`qdrant` matches `deploy/qdrant/up.sh`: image `docker.io/qdrant/qdrant:v1.20.4-unprivileged`, `UserNS=keep-id`, `SecurityLabelDisable=true`, and `%h/.local/share/colpali-injector/qdrant` at `/qdrant/storage`. The unit does not create collection `pages`. `up.sh` does that after start (128 dimensions, cosine, multivector comparator `max_sim`, then payload indexes on `document_id`, `page`, `sha256`, and `model`). The script's fallback image `docker.io/qdrant/qdrant:v1.20.4` is not used here.

`colpali-pg` matches the first `podman run` in `deploy/postgres/up.sh`. Lab only: user, database, and password are `colpali`. The data directory is `%h/.local/share/colpali-injector/postgres`. The init file is the staged copy `up.sh` writes at `%h/.local/share/colpali-injector/postgres-init/init.sql`, mounted read-only at `/docker-entrypoint-initdb.d/init.sql`. That entrypoint directory runs only when the data directory is empty. When the volume already has a cluster, `up.sh` applies `deploy/postgres/init.sql` with `psql`. This unit does not. If SELinux denies the unlabeled mounts, `up.sh` retries both volumes with `:Z`. `Volume=` can express `:Z`. It is left off so the unit matches the first run. Add `:Z` to both `Volume` lines only for that retry.

Quadlet's own default is `--cgroups=split`. `podman run` without `--cgroups` uses `enabled` (`containers.conf`). Each container sets `CgroupsMode=enabled` for that reason.

## Injector

`injector.container` is manual. It is `Type=oneshot` and `Restart=no`, with no `[Install]` section, so copying the file does not start it at login. The default `Exec=connect` matches `build-injector.sh` with no arguments. The other commands are `ingest` and `bench`. Change `Exec` before starting, then run:

```
systemctl --user start injector.service
```

`RemainAfterExit=no` returns the service to inactive when the container exits, so a later start runs it again. Do not `systemctl --user enable` it. The job uses `User=0:0` so it can write `/data`. It does not take the GPU and does not set `UserNS=host`. Fixture and work mounts use the same `:Z` suffixes as `build-injector.sh`.

## Generator flags with no off switch

A dry run of Podman 6.1.4's generator (`/usr/libexec/podman/quadlet -dryrun`) shows flags the scripts do not pass. No Quadlet key drops them:

- `--rm` on every unit. `build-injector.sh` already passes `--rm`. The long-running `podman run` lines do not.
- `--sdnotify=conmon` on the four long-running units (`Type=notify`). The oneshot injector does not get it.
- `--ignore` on `podman network create`. The scripts use `podman network exists` and create the bridge only when it is missing.

The generator also adds `--replace` and `-d` for the long-running units. Those match `build-colpali-service.sh` and `deploy/qdrant/up.sh`. `deploy/postgres/up.sh` removes the container with `podman rm -f` and then starts it without `--replace`.
