# Deployment

Run from repo root: HCL `file()` resolves against cwd. Host copies are runtime; never edit them as authority. Job map: [../jobs.md](../jobs.md).

`just` visible: check, status, recovery-check, config-drift, config-apply, plan, deploy. Hidden but callable: `secret-exec`, `secrets-check/sync`, `job-status`, `logs`, `validate`, `acl-sync`. Hidden = navigation, not authorization.

```sh
just secrets-check
just secrets-sync
just config-apply
just secret-exec just validate jobs/search/metamcp.hcl
just secret-exec just plan jobs/search/metamcp.hcl
just secret-exec just deploy jobs/search/metamcp.hcl
just recovery-check
```

`secrets-sync`, `config-apply`, `deploy` mutate live. Plan/log output may leak rendered credentials — inspect privately. Vars file: `just plan JOB.hcl FILE.nomadvars.hcl` / same for deploy.

## Source → delivery

| Source | Delivery |
| --- | --- |
| `inventory.yaml`, roles/templates, `policies/` | node provisioning/ACL playbooks; scheduler via `playbooks/scheduler.yaml` |
| `config/coredns/` | `dns-config.yaml` → Ho + Ampere |
| `config/traefik/static.yaml` | scoped ACL render by `control-plane-consumers.yaml` |
| `config/traefik/dynamic/` | `application-config` copy; Traefik file reload |
| `config/dashboard/`, Trending source, Tinyauth wallpaper | `application-config` explicit copy list; restart changed consumers |
| `config/strata/` + cache helper | `strata-inference.yaml`; changed input restarts model |
| `services/search/mcp/` | `application-config` tag `search_backend`; local vet/test, rebuild + version check, then restart |
| Cloud data/cache dirs | `application-config` tag `cloud_storage`; prepare only, no migration |
| `config/search/`, `config/observability/`, Postgres/Filebrowser/Obsidian inputs | owning HCL embeds at submission |
| Plex/qBittorrent prefs | web UI; values in [../workloads/media.md](../workloads/media.md) |
| `services/marimo/kernel.Dockerfile` + `MARIMO_DIR` | kernel recipe in repo, Hub image upstream, ops/build code external |

New host file must join the explicit copy list. No blanket mirror/delete. `services-v9.css` imports `services-v8.css`; both needed on host.

## Checks

```sh
just check
```

Local parse ≠ runtime/driver readiness. Stateful plans need current capacity, image arch, storage, writer review. Databases/vaults/sessions are backup inputs, not config exports.

Gate installs nothing: install pinned Galaxy roles first. Credentials stripped; failures print summary only, never rendered jobs. Live checks/deploys are explicit separate commands.
