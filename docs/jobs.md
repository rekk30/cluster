# Active jobs

38 repo definitions, all live `running`, namespace `default`. One file per ID; no deploy-all contract. Table is parsed by `just check` — keep the `| id | \`path.hcl\` |` shape.

| ID | Source |
| --- | --- |
| alloy-system | `jobs/observability/alloy-system.hcl` |
| amd-gpu-exporter | `jobs/observability/amd-gpu-exporter.hcl` |
| auth | `jobs/edge/auth.hcl` |
| chartdb | `jobs/data/chartdb.hcl` |
| coredns | `jobs/edge/coredns.hcl` |
| dbx | `jobs/data/dbx.hcl` |
| docker-registry | `jobs/data/docker-registry.hcl` |
| edge-services | `jobs/edge/edge-services.hcl` |
| f1 | `jobs/dashboard/f1.hcl` |
| firecrawl | `jobs/search/firecrawl.hcl` |
| flashrank | `jobs/search/flashrank.hcl` |
| github-trending | `jobs/dashboard/github-trending.hcl` |
| glance | `jobs/dashboard/glance.hcl` |
| grafana | `jobs/observability/grafana.hcl` |
| litellm | `jobs/ai/litellm.hcl` |
| loki | `jobs/observability/loki.hcl` |
| marimo-hub | `jobs/notebooks/marimo-hub.hcl` |
| metamcp | `jobs/search/metamcp.hcl` |
| mimir | `jobs/observability/mimir.hcl` |
| notesx | `jobs/knowledge/notesx.hcl` |
| nvidia-gpu-exporter | `jobs/observability/nvidia-gpu-exporter.hcl` |
| obsidian-mcp | `jobs/knowledge/obsidian-mcp.hcl` |
| obsidian-vault | `jobs/knowledge/obsidian-vault.hcl` |
| open-webui | `jobs/ai/open-webui.hcl` |
| orca-hub | `jobs/ai/orca-hub.hcl` |
| penpot | `jobs/design/penpot.hcl` |
| penpot-mcp | `jobs/design/penpot-mcp.hcl` |
| plex | `jobs/media/plex.hcl` |
| postgres | `jobs/data/postgres.hcl` |
| qbittorrent | `jobs/media/qbittorrent-gluetun.hcl` |
| rabbitmq | `jobs/data/rabbitmq.hcl` |
| redis-ampere | `jobs/data/redis-ampere.hcl` |
| redis-macbook16 | `jobs/data/redis-macbook16.hcl` |
| rick-tts | `jobs/ai/rick-tts.hcl` |
| rustfs | `jobs/data/rustfs.hcl` |
| searxng | `jobs/search/searxng.hcl` |
| strata-reservation | `jobs/ai/strata-reservation.hcl` |
| tutor | `jobs/knowledge/tutor.hcl` |

Notes:
- Native Strata + OpenCode run outside Nomad; `alloy-system` spans clients, CoreDNS spans Ho/Ampere.
- Live-only drift: `notebook-reports` runs in Nomad with no repo definition (Marimo-owned).
- Run Nomad from repo root (`file()` resolves against cwd). Moving a job file changes no deployed spec.
- Archived IDs: `hermes`, `hermes-webui`, `cliproxyapi`, `jupyterlab`, `nginx`, `node-exporter`, `olmo`, `qwen-models`, `flashrank-benchmark`, `jina-reranker-hip`, `legal-pages`.
