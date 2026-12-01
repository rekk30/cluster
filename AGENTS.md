# Cluster agent guide

## Authority

- `jobs/`: all active definitions, grouped by workload. Map: `docs/jobs.md`.
- `inventory.yaml`: node roles, package pins, metadata, static host volumes.
- `playbooks/roles/nomad/templates/`: effective agent config.
- `config/`: authoritative runtime configuration/assets, including dashboard/search/observability/Traefik. Edit here; node copies are delivered runtime.
- `services/`: application code and complete build contexts, including Marimo/search/F1/Obsidian image recipes.
- `secrets/cluster.env`: SOPS authority; `secrets/bindings.json`: scoped runtime delivery.
- `scripts/`: operational code/checks. `templates/`: examples only.
- Read touched files and all consumers before edits. Notebook/Studio content authoritative on hosts/Hub storage; no repo seeding, source refresh or overwrites. Preserve host content and unrelated user changes.
- Archive/remove only with explicit request. Git initialization/commit/push need explicit authorization.

## Topology

| Host | IP | Role |
| --- | --- | --- |
| Ho | `100.100.1.51` | amd64 cloud client; ingress, auth, PostgreSQL, RustFS, Obsidian, RabbitMQ |
| Ampere (`ampere1`) | `100.100.1.52` | arm64 cloud server/client; search, Redis, monitoring |
| rekkserver | `100.100.2.2` | amd64 bare-metal Ubuntu; GPU, media, Strata, Marimo |
| macbook16 | `100.96.114.116` | Linux amd64 optional client; keep critical state elsewhere |

Nomad API `http://100.100.1.52:4646`; Consul `http://100.100.1.52:8500`, Tailnet only. Ampere sole voter; no HA. Nomad 2.0.7 / Consul 2.0.4 configured. Actual inventory/live state override old receipts.

Host roots: `/etc/cluster`, `/var/lib/cluster`, `/var/log/cluster`, `/var/cache/cluster`, `/srv/cluster`. Preserve remaining `/opt/nomad`, Docker-volume and native PostgreSQL/Redis compatibility links until consumers reviewed.

## Runtime constraints

- Live Strata authority (upgraded/independently verified October16,12:33UTC): user `strata-gyro-m-abliterated.service`, not Nomad. Main owns immutable installation/activation. IQ owner and retired IQ boot setup are inactive/disabled; preserve their artifacts, never restore startup. `jobs/ai/strata-reservation.hcl` read-only observer reserves 48 GiB/40000 MHz and port 18089. Allocation usage measures observer; model metrics: `strata_service_*`.
- AMD model: one slot, 262144 context, CPU vision; backward-compatible LiteLLM alias `strata-iq3-xxs`, raw backend `qwen3.8-flash-next-gyro-m-abliterated`. Collector instance `strata-iq3-xxs` is a compatibility target label, not IQ ownership; keep Alloy unchanged, validate actual M service/backend. Cache: 960 PRO `/var/lib/cluster/strata-cache`, GLOBAL 400 GiB/10 GiB reserve, M namespace `conversations/gyro-m-live-20261016`; old `gyro-m-live` preserved for rollback. All retained fixtures count, no foreign collection. Full-identity helper holds inherited global writer flock; config env `STRATA_CACHE_ENGINE` must name actual ELF, not wrapper. No P2P modules needed.
- Strata engine/frontend source lives outside repo: `~/projects/local-llm/Strata`. Preserve patches/builds. Never start competing AMD benchmark/model blindly.
- October16 M uses real owned `ExecStartPre` dynamic RAM admission: mandatory nonmodel reserve+2GiB, full measured ceiling (45GiB admission floor/59GiB safety upper bound), actual cgroup verification before frontend starts; initial unit Max1G fails closed. Retain High40G/swap0; High is not a hard40G cap. Four real-admission lifetimes passed102functional/250k/restart/cancel/corruption checks. HigherHigh44/48 mostly retained file cache, no proven gain; do not deploy them or remove guards. Never start old trials over managed M.
- October15 checklist audit closed safety-limited: four paired FP16 PP comparisons, fifth pair/other GPU screens blocked by nonmodel headroom. Exact accepted M restored22:27UTC, independently verified; no new flags deployed. Owned audit cache payloads removed,294GiB live quota restored. Evidence `benchmarks/gyro-m-opt-20261014/audit-20261015`; report `~/projects/llm-experiments/docs/strata-performance-audit-20261015.md`. No active audit lease or automatic successor; future tests require fresh managed-M quiescence/admission.
- October16 campaign closed/promoted original arithmetic: stable ELF `1e7f78fc…c1d7b` (v0.1.44.1+43required compatibility files); isolated frontend `Strata/engine/gyro-m-release-20261016`, dirty production source preserved. Both MMQ variants/FP16/tail skipping failed quality; keep off. Whole-release plain7/14 unchanged, broader14/25→22/25; known failures remain. Direct/proxy/250k/vision/tools/streaming and98monitoring queries passed;31min13s/897managed samples zero swap-out/OOM/reset/Plex failure. Host `benchmarks/gyro-m-upgrade-20261016`; report `~/projects/llm-experiments/docs/strata-upgrade-optimization-20261016.md`. Exact old M rollback `accepted-rollback-before-promotion/`; old live cache preserved.58receipt-proven payloads removed/287.26GiB reclaimed; live allowance288GiB. No active campaign lease/reporter/benchmark successor. Future tests require fresh authorization/quiescence/SESSION→measurement admission; never run old campaign scripts over managed M.
- Marimo: owner-only `notebook.private.2kb.zip`; public `*.notebook.2kb.zip`. Editors/publications share 6 GiB/two-container/one-GPU admission. GTX 1650 also used by Plex. GPU notebook image remains local; preserve or rebuild before host recovery.
- Integration checks use only owned temporary project/notebook/publication fixtures; never borrow user notebook IDs, titles or public exports.
- Scheduler headroom tight; reservations are not physical RAM. Inspect current plans, host memory and external kernels before new workloads.
- rekkserver bare metal, LAN `192.168.1.55`; old Proxmox/VM erased. Recovery boot entry/disk retained. No `qm`/VM recovery commands.

## Commands

```sh
just status
just job-status glance
just logs ALLOC TASK stderr
just secret-exec just validate jobs/dashboard/glance.hcl
just secret-exec just plan jobs/dashboard/glance.hcl
just check
just recovery-check
just config-drift
```

After separately authorized live work: `just deploy JOB.hcl`, `just config-apply`, `just secrets-sync`, `just acl-sync [LIMIT]`. No confirmation flag; authorization is separate.

## Guards

- No secret values, full Variable dumps, raw secret plans or credential-bearing logs in tool output/history. No secrets in CLI args. Use `just secret-exec`; Ansible secret tasks keep `no_log`, diff disabled, no persistent facts.
- Admin credentials stay controller-side. Host private projections and app-managed OAuth/session state keep separate lifecycle. Certificates/SSH private keys stay outside ordinary config.
- Validate changed jobs; review volume/writer replacement before deployment. No bulk HCL glob deployment.
- Ansible syntax checks local; check mode can have side effects. Local cleanup never authorizes restarts, job purge, credential rotation, policy change or state migration.
- `just check` credential-free local gate; no live health or decryption. Install pinned Galaxy/search dependencies explicitly first. Provisioning fixtures never execute host modules.
- Snapshot/encrypt before control-plane migration/upgrades; preserve identities. Never bootstrap competing server or overwrite newer accepted state to make readiness pass.
- Topic runbooks: `docs/README.md`; recovery: `docs/operations/recovery.md`.
