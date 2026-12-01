# OpenCode

Native user `opencode.service` per host, unit in `config/opencode/README.md`; loopback 4096. OpenChamber retired; no Nomad job or Tailscale route owns it.

No automated delivery. Config, plugins, skills, agents, commands live on hosts. `config/opencode/README.md` is the manual restore description: `opencode.json`/`tui.json` content, `{env:...}` names → SOPS fields per host, unit + drop-in, verify step.

| Input | Where |
| --- | --- |
| Restore description | `config/opencode/README.md` |
| Agent rules | `config/opencode/AGENTS.md` (copy to host) |
| Bespoke plugins | `config/opencode/strata-*.js`, `tui-plugins/` (copies only) |
| Plugin/skill sources | upstream repos |
| Credentials | SOPS → host `~/.config/opencode/service.env` (0600) |

Versions not pinned in repo. `service.env` holds that host's `LITELLM_API_KEY`, `MCP_SEARCH_AUTHORIZATION`, optional `OPENAI_API_KEY`. SOPS fields use `OPENCODE_` names; read via `just secret-exec`.

Preserve `~/.local/share/opencode` (sessions, auth, settings) and host-authored `AGENTS.md`/`skills/`. Project `.opencode/` is ignored tooling.

Removed Nov 2026: `playbooks/opencode.yaml`, `config/opencode-provision/`, golden JSON copies — replaced by manual restore.
