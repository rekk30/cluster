# Marimo

Private `https://notebook.private.2kb.zip`, Tinyauth admin whitelist only. Job `jobs/notebooks/marimo-hub.hcl` on rekkserver, pinned upstream `marimohub` image. No publishing, no public notebook URLs. Platform code outside repo: `~/projects/marimo-cluster/` (`MARIMO_DIR`); repo keeps `playbooks/marimo.yaml` + image recipe. Notebook/Studio content authoritative on hosts/Hub.

## Use

Open notebook → run cells → stop session. Closed tab keeps process until 12 h idle retirement; 12 h max lifetime. Model downloads explicit. No seeding, no source copy, no dependency-header refresh.

Per-notebook Docker/uv env; PEP 723/`pyproject.toml` owns deps. CUDA Torch needs a named uv index; Liquid torchvision uses a pinned wheel URL. Persist source/data/locks/Studio views; never long-lived credentials.

Managed sidebar uses Strata via scoped LiteLLM key (1 concurrent, 10 RPM). Session token 4 h; restart when expired. Lens appears after an import cell.

## Resources/images

- Analysis 2 cores/2 GiB; model 4 cores/6 GiB (from `MARIMOHUB_COMPUTE_PROFILES`). Old global 6 GiB/two-container admission wrapper retired with the custom image — only per-container profiles apply.
- GTX 1650 4 GiB on demand, shared with Plex. NVIDIA image chosen explicitly; no VRAM partitioning.
- External kernels aren't Nomad usage — check physical RAM + scheduler ledger before scaling.
- GPU image local-only on rekkserver (registry layer exceeded RustFS task limit). Preserve/rebuild before recovery.
- Hub image pinned by digest in HCL; kernel recipe `services/marimo/kernel.Dockerfile`; images built by external `ops.py`.

## Ops/checks

`ops.py`/checks live in `MARIMO_DIR`; `ops.py` reads secrets via `CLUSTER_REPO` (default `~/projects/cluster-old`).

```sh
just check
python3 "$MARIMO_DIR/ops.py" backup
python3 -B ~/projects/marimo-cluster/docker-wrapper.py --self-check
python3 -B ~/projects/marimo-cluster/checks/check-fixtures.py
```

Inside the kernel image run `python ~/projects/marimo-cluster/checks/check-image.py` as notebook user with `UV_PROJECT_ENVIRONMENT` set (verifies venv ownership, Chromium, PDF export). `test-image.py` covers failure paths offline.

## State/upgrades

| Path | Purpose |
| --- | --- |
| rekkserver `/var/lib/cluster/marimo-hub/storage` | Hub catalog/workspaces |
| rekkserver `/var/lib/cluster/marimo-hub/cache` | uv/HF caches |
| controller `~/.local/state/cluster/backups/marimo/` | encrypted Hub backups |

Legacy `publisher/`, Ho `/srv/cluster/notebook-reports/`, `pub-SLUG.yml` routes unused; preserve until explicitly retired.

Backup with editors stopped; restore same filesystem root with Hub stopped, never two replicas.

Upgrade: backup → pin new `marimohub` digest → local checks/plan → authorized deploy → live check. Kernel: rebuild `analysis`/`gpu`, pin digests, deploy.

Ports: nginx 18100 (Ho) → Hub 18101. Publisher 18102, public gateway 18103, receiver 18104 retired.
