# Playbooks / roles

12 playbooks, 4 local roles. Inventory group `raspberry` = all four Linux nodes (old name).

| Playbook | Purpose |
| --- | --- |
| `nomad.yaml` | Nomad/Consul + CNI provisioning |
| `docker.yaml` | Docker install |
| `tailscale.yaml` | Tailnet join, exact IP, package pin |
| `acl.yaml` | ACL/config reconcile (no packages); imports control-plane-consumers |
| `scheduler.yaml` | memory-oversubscription flag via CAS |
| `application-config.yaml` | main host-backed delivery; imports dns-config, control-plane-consumers, strata-inference |
| `dns-config.yaml` | CoreDNS source → Ho/Ampere |
| `control-plane-consumers.yaml` | scoped Traefik/Alloy credentials |
| `strata-inference.yaml` | model/cache/unit delivery |
| `marimo.yaml` | Hub storage dirs/perms (no notebook content) |
| `rekkserver-performance.yaml` | GPU/memlock/stock baseline |
| `check-nomad-config.yaml` | read-only volume drift (`just config-drift`) |

Roles: `nomad` (agents/config/templates), `cni` (plugins), `cluster_acl` (policy+tokens), `set_tailscale_ip` (API IP fix).

Consolidations: CNI wrapper dropped (`nomad.yaml --tags cni`), search placement → `cloud_storage` tag, control-plane/application-secrets/workbench helpers dropped. Dashboard copy list carries CSS v8 + v9. Strata targets pinned M (ELF SHA checked before start; only legacy IQ owner stopped, never re-enabled).

```sh
just secret-exec ansible-playbook -i inventory.yaml playbooks/nomad.yaml -u rekk --tags cni
just secret-exec ansible-playbook -i inventory.yaml playbooks/application-config.yaml -u rekk --tags cloud_storage
just secret-exec ansible-playbook -i inventory.yaml playbooks/application-config.yaml -u rekk --tags search_backend --limit ampere1
```

Dir prep restores no data and registers no volumes. Preserve registered volume IDs. Roles use `playbook_dir` paths; no reshuffle.

## Provisioning guarantees

- Tailscale: unique identity + exact IPv4; match = no-op; missing/ambiguous device fails before POST; controller-side, no redirects, `no_log`.
- Packages: records timer state, stops competitors, APT-lock install, restores only previously active timers; handlers flush, no unconditional reload.
- CNI: version/arch marker + binary presence checked; checksum URL, verify before marker, cleanup on failure; match skips download/restart, config still reconciled.
- Performance worker `--check`: 0 compliant, 2 drift, other aborts; drift/changed unit reapplies; check mode skips probe.
- Roles pinned in `requirements.yml`; no auto upgrade.

```sh
just check
python3 -B scripts/check-provisioning.py
python3 -B scripts/rekkserver-performance.py --self-check
```

Fixture runner executes real conditionals, never real modules (HTTP/APT/CNI/systemd simulated). Not proof of a host rollout.

## Host content

Notebook/Studio content + backups authoritative on hosts/Hub. Repo has no seed/copy/refresh path. Integration checks use isolated synthetic fixtures, never user notebooks.

Green syntax ≠ fresh-host provisioning or idempotence. Verify with fixtures before authorized live apply.
