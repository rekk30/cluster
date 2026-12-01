# Search stack

`jobs/search/` from repo root. SearXNG/Firecrawl/FlashRank/MetaMCP on Ampere; PostgreSQL/RabbitMQ Ho; Redis Ampere. No critical dependency on optional macbook16.

| Service | Endpoint |
| --- | --- |
| SearXNG | `https://searxng.private.2kb.zip`, Ampere 18083 |
| Firecrawl | `https://firecrawl.private.2kb.zip` |
| FlashRank CPU | `https://rerank.private.2kb.zip`, Ampere 18084 |
| MetaMCP | `https://mcp.2kb.zip/search`, Ampere 12008 |
| Redis | `100.100.1.52:6379`, metrics 9121 |
| RabbitMQ | `100.100.1.51:5673`, metrics 15692 |
| PostgreSQL | `100.100.1.51:5432` |

Firecrawl needs all three stores (PG durable, Redis cache/rate, RabbitMQ NUQ workers). One API+workers harness; a second identical worker duplicates API/ports. CPU reranker avoids GTX contention.

## Sources/delivery

- `config/search/{searxng/settings.yml.tmpl,metamcp/metamcp.env.tmpl}`: embedded by owning HCL with scoped secrets. Host SearXNG file / old MetaMCP `.env` are not authority.
- `services/search/mcp/` (Go: `cmd/search-mcp`, `internal/{config,content,sources,upstream,research,tools}`): shipped to Ampere `/etc/cluster/metamcp/mcp-servers/search/`, built there by pinned Go image. No `node_modules`.
- `services/search/reranker/`: active CPU image build context.
- `config/traefik/dynamic/metamcp.yaml`: Ho route; API key guards `/search`, Tinyauth the UI. Gateway identity separate from MetaMCP UI identity.
- MetaMCP namespaces/credentials/bootstrap rows in Postgres = app state. Worker stdio command `/opt/mcp-servers/search/search-mcp` (no args) is app state, switched from Node `server.cjs` on 2026-11-13, verified live. Node source/lockfile/`node_modules` removed from repo and host.

```sh
just secret-exec ansible-playbook -i inventory.yaml playbooks/application-config.yaml -u rekk --tags search_backend --limit ampere1
just secret-exec just validate jobs/search/firecrawl.hcl
just secret-exec just plan jobs/search/firecrawl.hcl
```

Volumes: static host volumes in `inventory.yaml`.

## Tool flow

`search_web` (engine order) → select authoritative URLs → scrape → split Markdown → FlashRank passage rank → Voyage rerank-3. `rerank_documents` reranks chosen chunks, not engine URLs.

- `research_daily`: 2–4 variants + preferred domains.
- `research_deep`: up to 12 searches; check gaps/contradictions first.
- `research_sources`: 1–5 given URLs.
- Citations cover returned evidence only. Voyage outage → identified FlashRank fallback.

## Timeouts/troubleshooting

Tool deadline **50 s**, HTTP **20 s**, native Firecrawl scrape **15 s**; remaining budget shrinks each stage. Errors `SEARCH_DEADLINE_EXCEEDED` / `SEARCH_UPSTREAM_ERROR` name the stage (`url|search|scrape|passages|flashrank-reranker|voyage-reranker`).

Firecrawl HTTP `/` liveness: 5 s timeout, 15 s interval, 3 failures after 60 s grace → task restart. TCP health ≠ scrape health.

Drill order: Go build/vet/test → gateway/worker → saved worker env + stdio command → SearXNG/search, Firecrawl scrape, FlashRank → authenticated six-tool call. Voyage key must be in the saved worker env, not just gateway PID1. Cached failed OpenCode connection needs reconnect.

```sh
go -C services/search/mcp vet ./... && go -C services/search/mcp test ./...
go -C services/search/mcp build -o /tmp/search-mcp ./cmd/search-mcp && /tmp/search-mcp -version
curl -fsS https://rerank.private.2kb.zip/health
```

Metrics: `up{job=~"searxng|flashrank|redis-metrics|rabbitmq-metrics"}`, `redis_up`, `flashrank_rerank_requests_total`, `flashrank_rerank_seconds`, `searxng_engines_request_count_total`. Firecrawl has no verified Prometheus endpoint.
