# Orca hub

`orca-hub` is our always-on Orca server, running on Ho (`srv765031`, `100.100.1.51`) as `rekk` under Nomad `raw_exec`. It holds sessions, terminals, projects and pairings for paired desktops, Orca Mobile and Orca Web. Keep shared projects here when agent work should survive rekkserver downtime.

Keep the `control-plane-admins` allowlist on both Traefik routers (`config/traefik/dynamic/orca.yaml`). Pairing links grant a shell on Ho; never paste them into tickets, logs or chat.

## Layout

- `jobs/ai/orca-hub.hcl`: job definition.
- `scripts/orca-hub.sh`, `scripts/orca-pairpage.mjs`, `scripts/orca-webclient-sync.sh`: wrapper, `/pair` pages and browser bundle sync.
- `/opt/orca-server`: base server tarball. `out/web` points to `~/.orca-hub/web/current`.
- `/home/rekk/.orca`: live profile with runtime ID, pairings, sessions, terminals and projects. Supervisor update slots live in `.orca-remote` under it.
- `orca.private.2kb.zip`: `/pair*` goes to port `6769`, everything else to `6768`.

## Pairing and web

Open `https://orca.private.2kb.zip/pair` from an allowlisted admin address. The runtime offer works for another desktop or Orca Web; both are single-use. Orca Mobile has its own QR/link offer. Reloading reuses the current unused offer; the generate buttons rotate it. Orca Web is at the site root.

`/pair/manage` shows server/update status and paired devices. Revoke disconnects that device immediately.

## Limits and updates

Each terminal is capped by a systemd user scope at 4G RAM and no swap (`ORCA_TERMINAL_MEMORY_MAX`, `ORCA_TERMINAL_MEMORY_SWAP_MAX`). This is per terminal, not total. Change caps by redeploying or restarting the allocation; check `~/.orca/logs` for skipped limits. Keep heavy work on rekkserver when Ho is tight.

Paired desktops update the server from Settings -> Remote Orca Servers. The supervisor stages and verifies a new slot, rolls back on failed startup, and keeps pairings, sessions and terminals; clients reconnect without re-pairing. The job also syncs the browser bundle to the active version, so just reload Orca Web after an update.

To upgrade the base install manually, stop the allocation, replace `/opt/orca-server` with a newer official tarball and redeploy. A newer base beats the active slot; an older or equal one is ignored. Keep `/home/rekk/.orca` and the `/opt/orca-server/out/web` symlink.

## Commands

Controller:

```sh
just secret-exec just validate jobs/ai/orca-hub.hcl
just secret-exec just plan jobs/ai/orca-hub.hcl
just deploy jobs/ai/orca-hub.hcl
just secret-exec just job-status orca-hub
just secret-exec just logs ALLOC orcad stderr
```

On Ho as `rekk`:

```sh
~/.orca/cli/bin/orca pair devices --environment local
~/.orca/cli/bin/orca pair revoke <device-id> --environment local
~/.orca/cli/bin/orca status --json
~/.orca/cli/bin/orca account list
~/.orca/cli/bin/orca auth status
```

Health check: `curl http://100.100.1.51:6769/health`.

## Recovery

- Supervisor won't start? Check allocation log first. It keeps the old slot and refuses unproven candidates.
- Don't delete old slot directories in `~/.orca/.orca-remote` while one may still be active.
- If `/opt/orca-server/out/web` points nowhere, run `~/.orca-hub/orca-webclient-sync` as `rekk` (or let the job's sync loop fix it), then reload Orca Web.
- Before migrating or repairing the data dir, snapshot `/home/rekk/.orca` (mode `0700`) and record runtime ID and paired devices without printing tokens.
