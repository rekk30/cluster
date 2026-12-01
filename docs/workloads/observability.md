# Observability

Ampere: Grafana/Loki/Mimir. Every client: Alloy system job. rekkserver: AMD/DCGM exporters + Strata observer (external process, reserved by `jobs/ai/strata-reservation.hcl`). Ho RustFS = object storage + registry.

| Consumer | Authority |
| --- | --- |
| Alloy | `config/observability/alloy/alloy.river` |
| Grafana | `config/observability/grafana/{provisioning,dashboards}/` |
| Loki/Mimir | `config/observability/{loki,mimir}/` |
| GPU exporters | `jobs/observability/{amd-gpu-exporter,nvidia-gpu-exporter}.hcl` |

HCL `file()` resolves from repo root; edit → plan/deploy owning job. Secret env Variables from SOPS; YAML/sys.env refs stay source, no plaintext defaults.

State `/var/lib/cluster/{grafana,loki,mimir,alloy}`; RustFS `/var/lib/cluster/rustfs/data`, logs `/var/log/cluster/rustfs`. Buckets: `loki`, `mimir-blocks`, `mimir-ruler`, `mimir-alertmanager`, `grafana-backups`, `docker-registry` (keep Mimir separate). Retention: Loki 14 d, Mimir 60 d.

Recovery order: DNS + RustFS before Loki/Mimir; then fresh Alloy scrapes. Grafana DB/dashboards, rules, Alertmanager, Alloy positions need state backup.

## Strata dashboard

[LLM / GPU Operations](https://grafana.private.2kb.zip/d/gzv5cw), UID `gzv5cw`. Source `config/observability/grafana/dashboards/llm-gpu-operations.json`, provider `.../provisioning/dashboards/strata.yml`. Edit source; UI writes disabled for it.

Observer reads `strata-gyro-m-abliterated.service` cgroup, requires loaded raw model `qwen3.8-flash-next-gyro-m-abliterated`; no prompt/completion/key labels. Alloy discovers Consul `strata-observer` at 1 s. Instance label `strata-iq3-xxs` is a compatibility target name, not IQ ownership; native endpoint series keep historical continuity. Bad/wrong backend sets `strata_inference_metrics_up=0` and omits counters. Only scoped observer/proxy/Grafana jobs reconciled; Alloy config unchanged.

```promql
strata_service_up
strata_service_memory_current_bytes / 1024 / 1024 / 1024
100 * rate(strata_service_cpu_usage_seconds_total[1m])
strata_inference_metrics_up{job="strata"}
```

CPU % is per single CPU. Memory-current includes file+shmem (overlapping — don't sum). Nomad allocation usage = observer only. Filter unsupported DCGM sentinels.

## Checks

```sh
python3 -B scripts/strata-observer.py --self-check
python3 ~/projects/llm-experiments/tools/check-strata-monitoring.py
just recovery-check
```

Monitoring check queries live metrics, generates no inference. Missing restart/OOM counters ≠ zero events. Size from utilisation history, not partial counters.

Alloy cAdvisor needs `cgroupns=host` for Docker tasks; `/`-only series with `up=1` ≠ task coverage. raw_exec RSS ≠ task memory. LiteLLM/SearXNG scrape via Nomad discovery; LiteLLM `/metrics/` authenticated, redirects off.

Loki selectors `{job="nomad-alloc", task="TASK"}` / `{job="systemd-journal"}`; labels cluster/node/provider/arch/task/alloc_id/stream. Keep cardinality low; use live node names, not inventory aliases.
