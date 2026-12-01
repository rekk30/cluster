# Recovery

Repair existing state first. Never bootstrap a competing cluster, blindly restore old `/etc`, reset app identity, or overwrite newer writes to satisfy readiness.

## Read-only gate

```sh
python3 -B scripts/check-cluster-recovery.py --self-check
just recovery-check
```

Checks: leaders/identities, ready clients/groups, Consul health, UDP/TCP DNS, registry metadata+blob, PostgreSQL read-only SQL, broker identity/alarms, Obsidian modes/hash/Git HEAD/MCP discovery, monitoring freshness. Exit 1 = failure. Warm readiness ≠ cold pull, attachment sync, backup restore or reboot proof.

## Dependency order

1. Admin access, Tailscale, Ampere disks; Consul then Nomad with existing state. One voter/leader each.
2. Ho agents/volumes, CoreDNS, ingress, RustFS, registry. Verify DNS/S3 + pinned pulls; keep bootstrap caches for registry outage.
3. PostgreSQL Ho, RabbitMQ Ho, Redis Ampere. Keep broker cookie/node `rabbit@790e7e8d639c`; never substitute an empty broker.
4. Dependent apps/vaults. Check sync modes, note agreement, Git origin/HEAD before destructive probes.
5. Monitoring, then rekkserver media/GPU/notebooks. macbook16 last; full checker needs all four nodes.

Nomad reschedules persisted jobs itself; this order is for operator gates, not job startup.

## Ampere outage

Inspect Oracle instance/disk/Tailscale/systemd. Preserve `/var/lib/cluster/{nomad,consul}`. Replacement: isolate old server, compatible binaries/config, decrypt approved snapshots into restricted storage, restore per system with auth. Older ACL snapshots can resurrect revoked tokens. IP change needs joins/API/JWKS/DNS/consumer updates. Verify clients, single voters, workload identities, allocations.

Controller snapshots `~/.local/state/cluster/backups/`: `2026-10-03-upgrade/`, `2026-10-04-storage/`, `2026-09-29-control-plane/`, ACL/Tailnet dirs. One-time captures, not scheduled. Never downgrade server DB after newer writes.

## rekkserver

Bare-metal Ubuntu 26.04.1, LAN `192.168.1.55`, tailnet `100.100.2.2`. Main 980 PRO 2TB (UEFI `0001`); independent recovery Ubuntu on 960 PRO (UEFI `0000`), identity `100.100.2.1` only when booted. 960 PRO also holds the Strata cache partition — do not format.

Ryzen 5800X, 64 GiB RAM, RX 6800 XT 16 GiB, GTX 1650 4 GiB. VRAM not pooled; physical/BIOS changes need local access. Performance policy: `playbooks/rekkserver-performance.yaml`. Native source/SDK `~/projects/local-llm/`; weights/toolchains not fully covered.

Capture archive + receipts (~52 GiB payload / ~15.83 GiB encrypted) and boot tooling must stay available off the failed node. Restore Linux metadata on Linux; case-insensitive unpack is not authoritative.

`/opt/nomad`, Docker volume `_data`, native PostgreSQL/Redis aliases are compatibility paths — inspect before removing.

## Application state

- Filebrowser DB: `/srv/cluster/media/torrents/complete/filebrowser.db` (not the empty declared volume).
- Obsidian: mirror `/srv/cluster/obsidian/vaults/Main`, MCP vault `/var/lib/cluster/obsidian-mcp/vault`; preserve sync/auth/Git state + separate SSH key.
- Marimo: `python3 "$MARIMO_DIR/ops.py" backup` captures Hub storage; GPU kernel image is local-only — preserve/rebuild before recovery.
- Media DBs, torrent resume/content, RustFS buckets, broker queues, OpenCode sessions, certificates: encrypted consistent backups. Config copy restores none of them.
- Placement/broker changes move together; old snapshots cannot replace newer accepted writes.

Long-context Strata checks: see [../workloads/strata.md](../workloads/strata.md).
