# Penpot + MCP

Penpot 2.18.5 on macbook16, `https://penpot.2kb.zip`, PocketID OIDC only. Jobs `jobs/design/{penpot,penpot-mcp}.hcl`. State: Postgres `penpot` DB on Ho, RustFS bucket `penpot`, `redis-macbook16` cache only.

| Piece | Where | Notes |
| --- | --- | --- |
| frontend 8080 | macbook16, host 8083/tailscale | Traefik `Host(penpot.2kb.zip)`; consul tag is 8083 |
| backend 6060 | macbook16 bridge | Postgres + Redis + S3 + OIDC |
| exporter 6061 | macbook16 bridge | Chromium render (PNG/SVG/PDF) |
| MCP 4401/4402 | macbook16 tailscale | private Traefik host `penpot-mcp.private.2kb.zip`: `/mcp/stream` (rewrite `/mcp`) + `/mcp/ws` |
| redis | macbook16 | 3 GB maxmemory, no persistence |
| objects | Ho RustFS | bucket `penpot`, `http://100.100.1.51:9000`, path-style |

Frontend nginx proxies `/api` + ws to `PENPOT_BACKEND_URI`; browser talks only to `penpot.2kb.zip`. `disconnect { lost_after = "1h" }` covers reboots/flaps. Lid: AC stays online, battery powers off (`config/hosts/macbook16/90-lid.conf`), suspend masked.

## Auth

Provider name `oidc` (`POST /api/auth/oidc?provider=oidc`); `generic` rejected.

```
disable-registration enable-oidc-registration disable-login-with-password
disable-email-verification enable-log-invitation-tokens enable-access-tokens
disable-onboarding disable-google-fonts-provider enable-mcp
```

`enable-mcp` required — without it the toolbar hides the MCP control.

- PocketID client callback `https://penpot.2kb.zip/api/auth/oidc/callback`, unrestricted groups; users auto-provisioned on first passkey login.
- No SMTP: team invites come from the token in backend stdout (`just logs <alloc> backend stdout`).
- Two credentials per user: **MCP key** (Integrations → MCP Server, shown once, expires) and **access token** (profile, headless RPC).

## MCP

Server `services/penpot-mcp` (repo tag 2.18.5; npm lags at 2.17.0).

- Connect: workspace toolbar "MCP" → "Connect" (not the File menu). The UI advertises the public host; replace it with the private host below.
- Client `https://penpot-mcp.private.2kb.zip/mcp/stream?userToken=<key>`; plugin `wss://penpot-mcp.private.2kb.zip/mcp/ws?userToken=<same>`. Both are tailnet-only; a remote browser must run Tailscale.
- `--multi-user`: one connection per token, no filesystem tools. Acts on the focused page of the connected tab; nothing works without a tab.
- One server serves all accounts.
- Traefik `config/traefik/dynamic/penpot.yaml` (file provider, priority 200). Frontend route `penpot-http` → `http://100.96.114.116:8083`; MCP routers bind only `websecure-private` on `penpot-mcp.private.2kb.zip` so `userToken` never crosses the public entrypoint. Job registers with Nomad provider because Consul token derivation was failing cluster-wide. Revisit when Consul is stable.
- Not fronted by MetaMCP: Penpot authenticates each MCP client with its own `userToken`; MetaMCP would need one shared upstream token, collapsing user identity, and cannot carry the browser plugin WebSocket. Private routing keeps per-user tokens intact.
- Export: PNG/SVG only; PDF via UI or local conversion.

## Agent wiring

Host `opencode.json` may add a `penpot` MCP entry `{env:MCP_PENPOT_URL}`; none configured. Value (URL+userToken) belongs in host `~/.config/opencode/service.env` (0600), see `config/opencode/README.md`. Headless work uses the access token against the RPC API.

## Backup/upgrade

- Bucket `penpot` = assets only; pages/boards live in Postgres. Bucket loss costs assets, not designs.
- Restore: recreate role/db, recreate bucket, deploy redis-macbook16 → penpot → penpot-mcp.
- Upgrade: resolve `penpotapp/{frontend,backend,exporter}:<ver>` digests (amd64) → build `services/penpot-mcp` from matching tag, push, pin digest → deploy penpot (migrations on start) → penpot-mcp. MCP keys survive; keep frontend/backend/MCP on one tag.

## Limits

Multi-user MCP is upstream-experimental, single instance. Penpot stores design files, not documents. Public login page by design (no Tinyauth in front). `PENPOT_SECRET_KEY` must never change after first start.
