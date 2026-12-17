# Penpot + MCP

Penpot 2.20.0 on macbook16, `https://penpot.2kb.zip`, PocketID OIDC only. Jobs `jobs/design/{penpot,penpot-mcp}.hcl`. State: Postgres `penpot` DB on Ho, RustFS bucket `penpot`, `redis-macbook16` cache only.

| Piece | Where | Notes |
| --- | --- | --- |
| frontend 8080 | macbook16, host 8083/tailscale | Traefik `Host(penpot.2kb.zip)`; consul tag is 8083 |
| backend 6060 | macbook16 bridge | Postgres + Redis + S3 + OIDC |
| exporter 6061 | macbook16 bridge | Chromium render (PNG/SVG/PDF) |
| MCP 4401/4402 | macbook16 tailscale | `https://penpot.2kb.zip/mcp/stream` and `/mcp/ws` (public, mirrors the UI URL) + private Traefik host `penpot-mcp.private.2kb.zip` |
| redis | macbook16 | 3 GB maxmemory, no persistence |
| objects | Ho RustFS | bucket `penpot`, `http://100.100.1.51:9000`, path-style |

Frontend nginx proxies `/api` + ws to `PENPOT_BACKEND_URI`; browser talks only to `penpot.2kb.zip`. `disconnect { lost_after = "1h" }` covers reboots/flaps. Lid: AC stays online, battery powers off (`config/hosts/macbook16/90-lid.conf`), suspend masked.

## Auth

Provider name `oidc` (`POST /api/auth/oidc?provider=oidc`); `generic` rejected.

```
disable-registration enable-oidc-registration disable-login-with-password
disable-email-verification enable-log-invitation-tokens enable-access-tokens
disable-onboarding disable-google-fonts-provider enable-mcp disable-admin-console
```

`enable-mcp` required — without it the toolbar hides the MCP control. `disable-admin-console`
keeps the 2.19+ admin-console service out of the stack; drop the flag only together with the
`penpot-admin-console` task and `PENPOT_ADMIN_CONSOLE_URI`.

- PocketID client callback `https://penpot.2kb.zip/api/auth/oidc/callback`, unrestricted groups; users auto-provisioned on first passkey login.
- No SMTP: team invites come from the token in backend stdout (`just logs <alloc> backend stdout`).
- Two credentials per user: **MCP key** (Integrations → MCP Server, shown once, expires) and **access token** (profile, headless RPC).

## MCP

Server `penpotapp/mcp:2.20.0` (official image, multi-user by default; the `services/penpot-mcp` build context is only needed when a release has no official image).

- Connect: workspace toolbar or dashboard "MCP" → "Connect". The UI advertises the public host, so the URL it shows works as-is (`https://penpot.2kb.zip/mcp/stream?userToken=<key>`).
- Client `https://penpot.2kb.zip/mcp/stream?userToken=<key>` (public) or `https://penpot-mcp.private.2kb.zip/mcp/stream?userToken=<key>` (tailnet); plugin `wss://penpot.2kb.zip/mcp/ws?userToken=<same>` or the `.private` host. Both paths hit the same server; no client needs Tailscale.
- HTTP clients may send `Authorization: Bearer <key>` instead of `?userToken=`. `PENPOT_MCP_AUTH_URI` (OAuth sign-in) is unset.
- Multi-user mode: one connection per token, no filesystem tools, one server for all accounts. Several open files/tabs per user are supported; each session has an ID shown in the MCP menu (`Copy session ID`).
- Traefik `config/traefik/dynamic/penpot.yaml` (file provider, priority 200). Frontend route `penpot-http` → `http://100.96.114.116:8083`; MCP path routers exist on both `websecure` (host `penpot.2kb.zip`) and `websecure-private` (host `penpot-mcp.private.2kb.zip`). Frontend 2.20 also proxies `/mcp/*` to `PENPOT_MCP_URI`/`PENPOT_MCP_URI_WS`. The `userToken` query parameter is kept out of `/var/log/traefik/access.log` by `accessLog.fields.queryParameters.defaultMode: drop` (needs Traefik ≥3.6.18). Job registers with Nomad provider because Consul token derivation was failing cluster-wide. Revisit when Consul is stable.
- Not fronted by MetaMCP: Penpot authenticates each MCP client with its own `userToken`; MetaMCP would need one shared upstream token, collapsing user identity, and cannot carry the browser plugin WebSocket. Path routing keeps per-user tokens intact.
- Export: PNG/SVG only; PDF via UI or local conversion.

## Agent wiring

Host `opencode.json` may add a `penpot` MCP entry `{env:MCP_PENPOT_URL}`; none configured. Value (URL+userToken) belongs in host `~/.config/opencode/service.env` (0600), see `config/opencode/README.md`. Headless work uses the access token against the RPC API.

## Backup/upgrade

- Bucket `penpot` = assets only; pages/boards live in Postgres. Bucket loss costs assets, not designs.
- Restore: recreate role/db, recreate bucket, deploy redis-macbook16 → penpot → penpot-mcp.
- Upgrade: back up the `penpot` DB first (`nomad alloc exec -task postgres <alloc> pg_dump -U "$POSTGRES_USER" -d penpot -Fc`); 2.19+ migrate file data and 2.20 has no schema rollback. Then resolve `penpotapp/{frontend,backend,exporter,mcp}:<ver>` digests (amd64) → pin digest (build `services/penpot-mcp` only if no official `mcp` tag) → deploy penpot (migrations on start) → penpot-mcp. Keep frontend/backend/MCP on one tag. Penpot 2.19+ enables the admin console by default; keep `disable-admin-console` unless the console task is deployed.

## Limits

Multi-user MCP is upstream-experimental, single instance. Penpot stores design files, not documents. Public login page by design (no Tinyauth in front). `PENPOT_SECRET_KEY` must never change after first start.
