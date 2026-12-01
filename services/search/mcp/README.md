# search-mcp

MCP stdio server for the private search stack: SearXNG, Firecrawl, FlashRank and
Voyage rerank-3.

## Layout

| Path | Responsibility |
| --- | --- |
| `cmd/search-mcp/` | flags, wiring, stdio transport |
| `internal/config/` | every tunable and the environment defaults |
| `internal/content/` | URL normalization, Markdown → passages |
| `internal/sources/` | authority ranking, dedupe, per-source balance and caps |
| `internal/upstream/` | the only package that makes network calls: client, URL guard, SearXNG, Firecrawl, both rerankers |
| `internal/research/` | the pipeline shared by the research tools |
| `internal/tools/` | input schemas and thin handlers |

Invariants worth keeping:

- Tool results and errors keep their JSON shape (`passages`, `counts`,
  `errors[]`, `{error, stage, message}`); prompts depend on it.
- One tool call has one 50s deadline; every upstream request is clamped to the
  remaining budget and cancellable.
- Errors never include a response body. Logs go to stderr only, because stdout
  carries the protocol.

## Checks

```sh
go vet ./...
go test ./...
go build -o /tmp/search-mcp ./cmd/search-mcp && /tmp/search-mcp -version
```

Tests never reach the network: HTTP clients are exercised with `httptest`, the
pipeline with fakes, and the tools end-to-end over the SDK's in-memory
transport.
