# OpenCode host config — manual restore description

Nothing here is deployed automatically. There is no playbook, no manifest, no version pin and no
recovery tool. Recreate a host's `~/.config/opencode/` by hand from this description.

## Files a host needs

| Path (under `~/.config/opencode/`) | Source |
| --- | --- |
| `opencode.json` | write it from the reference below |
| `tui.json` | optional, reference below |
| `AGENTS.md` | this repo (`config/opencode/AGENTS.md`) |
| `strata-*.js` (4) | this repo; only active if listed in `opencode.json` `plugin` |
| `tui-plugins/*` | this repo (`config/opencode/tui-plugins/`) |
| `plugins/caveman/*`, `plugins/rtk.ts` | caveman plugin upstream repo; `rtk.ts` needs `rtk ≥ 0.23.0` in PATH |
| `skills/`, `agents/`, `commands/` | caveman/upstream repos |
| `service.env` | 0600, values from SOPS (names below) |
| `~/.config/systemd/user/opencode.service` | write it from the unit below |
| `~/.config/systemd/user/opencode.service.d/10-service-env.conf` | `EnvironmentFile=%h/.config/opencode/service.env` |

## opencode.json

```json
{
  "$schema": "https://opencode.ai/config.json",
  "provider": {
    "openai": {
      "options": {"apiKey": "{env:OPENAI_API_KEY}"}
    },
    "litellm": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "LiteLLM",
      "options": {
        "baseURL": "https://litellm.private.2kb.zip/v1",
        "apiKey": "{env:LITELLM_API_KEY}"
      },
      "models": {
        "strata-iq3-xxs": {
          "name": "Qwen3.8 Flash Next Gyro-M Abliterated",
          "tool_call": true,
          "limit": {"context": 262144, "output": 16384},
          "modalities": {"input": ["text", "image"], "output": ["text"]},
          "reasoning": true,
          "interleaved": {"field": "reasoning_content"},
          "options": {"reasoningEffort": "xhigh", "reasoning_budget_tokens": 8192, "max_tokens": 16384},
          "variants": {
            "off": {"reasoningEffort": "none"},
            "low": {"reasoningEffort": "low"},
            "medium": {"reasoningEffort": "medium"},
            "high": {"reasoningEffort": "high"},
            "xhigh": {"reasoningEffort": "xhigh"}
          }
        },
      }
    }
  },
  "mcp": {
    "search-mcp": {
      "type": "remote",
      "url": "https://mcp.2kb.zip/search",
      "enabled": true,
      "headers": {"Authorization": "{env:MCP_SEARCH_AUTHORIZATION}"}
    },
    "obsidian-mcp": {
      "type": "remote",
      "url": "http://100.100.1.51:3102/mcp",
      "enabled": true
    }
  },
  "plugin": ["./plugins/caveman/plugin.js", "@dietrichgebert/ponytail@4.9.0"],
  "lsp": true,
  "default_agent": "build"
}
```

Model ids must match what LiteLLM serves (`jobs/ai/litellm.hcl`): `strata-iq3-xxs`, plus embeddings/rerankers if wanted.
`ponytail` is an npm plugin OpenCode installs itself. `plugin` paths are relative to
`~/.config/opencode/`; a missing local plugin costs that feature, not startup.

## tui.json

```json
{
  "$schema": "https://opencode.ai/tui.json",
  "theme": "lucent-orgn",
  "scroll_acceleration": {"enabled": false},
  "scroll_speed": 3,
  "plugin": ["./tui-plugins/kitty-status.ts", "./tui-plugins/pi-footer.tsx"]
}
```

## Secrets

`service.env` holds exactly these names, mode 0600, values from SOPS (`secrets/cluster.env`):

| Env name | SOPS field |
| --- | --- |
| `LITELLM_API_KEY` | `OPENCODE_<HOST>_PROVIDER_LITELLM_APIKEY` |
| `MCP_SEARCH_AUTHORIZATION` | `OPENCODE_<HOST>_MCP_SEARCH_AUTHORIZATION` |
| `OPENAI_API_KEY` | optional, controller alias |

`<HOST>` is `HO`, `AMPERE1`, `REKKSERVER` or `MACBOOK16`. Read the value with
`just secret-exec`, never from a plaintext file:

```sh
just secret-exec bash -c 'printf "%s\n" "$OPENCODE_HO_MCP_SEARCH_AUTHORIZATION"'
```

## opencode.service

`%h` is your home directory (systemd user-unit specifier), so the unit works for any user.

```ini
[Unit]
Description=OpenCode server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
Environment=HOME=%h
Environment=OPENCODE_CONFIG_DIR=%h/.config/opencode
Environment=PATH=%h/.local/node/bin:%h/.npm-global/bin:%h/.opencode/bin:/usr/local/bin:/usr/bin:/bin
ExecStart=%h/.opencode/bin/opencode serve --hostname 127.0.0.1 --port 4096
Restart=always
RestartSec=3

[Install]
WantedBy=default.target
```

Drop-in `10-service-env.conf`:

```ini
[Service]
EnvironmentFile=%h/.config/opencode/service.env
```

## Restore steps

1. `mkdir -p ~/.config/opencode/{plugins/caveman,tui-plugins,skills,agents,commands}`
2. Write `opencode.json`, `tui.json`, `AGENTS.md`, copy the repo plugins, fetch upstream plugins/skills.
3. Write `service.env` (0600) with the two/three names above.
4. Write the unit below, add the drop-in, `systemctl --user daemon-reload`.
5. `systemctl --user enable --now opencode.service` (needs `loginctl enable-linger rekk` for boot start).
6. Check: `curl -s http://127.0.0.1:4096/global/health` and `opencode --version`.

Node/OpenCode versions are not pinned anywhere now; use the distribution the host already runs
(`~/.local/node`, `~/.opencode/bin/opencode`).
