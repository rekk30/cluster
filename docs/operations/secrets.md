# Secrets

Authority: SOPS/age `secrets/cluster.env`. Bindings: `secrets/bindings.json`. Helper: `scripts/cluster_secrets.py`. Identity: `~/.config/sops/age/age.key` or `SOPS_AGE_KEY_FILE`; keep an independent private copy.

```sh
python3 -B scripts/cluster_secrets.py self-check
just secrets-check
just secret-exec COMMAND ARGS
just secrets-sync
```

`sync` defaults read-only; `--apply`/recipe mutates scoped Variables. `exec` decrypts into process memory, exports source names + binding aliases; no plaintext `.env` loading.

## Naming/delivery

- Uppercase, single underscores, service prefix; `TG` = Telegram.
- Admin: `NOMAD_ADMIN_TOKEN`, `CONSUL_ADMIN_TOKEN`. Legacy fields may keep `LEGACY_`/`HOST_`/`EXPERIMENT_`/`_DECLARED`; equal values do not merge bindings.
- Rename = source + bindings together; runtime names stay stable. Gate covers parser, scoped aliases, CAS merge.
- Job secrets: exact `nomad/jobs/JOB` paths → private `secrets/*`. Default workload identity reads no other job's variables.
- OpenCode: host `~/.config/opencode/service.env` (0600, hand-managed) holds that host's provider key + MCP bearer; user-unit drop-in loads it.
- Strata: `LITELLM_QWEN_CHAT_API_KEY` → `/etc/cluster/strata/api.env`.
- Traefik usersFile `/secrets/basic_auth.users`: preserve `$` hashes, no Compose escaping.
- MetaMCP alloc env template is authority; host `.env` is not.

Never put secrets in argv, URLs, screenshots, plans, commits, stdout. Ansible secret tasks: `no_log`, diff off, no fact cache. App-private projections are not source exports.

## Lifecycle

Static keys → encrypted authority. Mutable OAuth/refresh tokens, Plex identity, qBittorrent verifier, DB users/sessions → encrypted application-state backup. Verifier ≠ password; bootstrap password ≠ current DB state.

Certificates/SSH keys restored separately; public age recipients/host keys safe in source. Retiring a job ≠ authorization to rotate or delete secrets.

`just check` verifies ciphertext markers + field names without decrypting; token-pattern scan is a hint, not proof. `just secrets-check` decrypts in memory (explicit controller op).

Source-name recovery: `~/.local/state/cluster/secret-recovery/source-rename-20261005T074623Z/old-source-bindings-map.json.age`. Restore source + bindings together.

## Commit guard

Install the local hooks once per clone, then add private terms to the local
config only:

```sh
just hooks
git config --add privacy.forbidden 'YOUR_PERSONAL_EMAIL'
git config --add privacy.forbidden 'YOUR_REAL_NAME'
```

The pre-commit hook runs gitleaks on the staged diff, blocks those local terms,
verifies `secrets/cluster.env` stays ciphertext, and lists staged images for
review. The pre-push hook scans commit history. Both are bypassable with
`--no-verify`, so they are convenience only. CI and GitHub branch protection
are the enforcement: enable secret scanning + push protection and require the
gitleaks check on `main`.
