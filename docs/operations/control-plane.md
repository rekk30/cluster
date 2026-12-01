# Control plane / access

Ampere `100.100.1.52`: sole Nomad+Consul voter and client. Ho, rekkserver, macbook16: clients (macbook16 optional, Linux). Pins: Nomad `2.0.7-1`, Consul `2.1.0-1`, Tailscale `1.104.4`.

APIs: Nomad `http://100.100.1.52:4646`, Consul `http://100.100.1.52:8500`. Tailnet-bound, both ACLs on, Consul default-deny, no native TLS. One voter: any outage stops control-plane ops.

Consul 2.0.4 upgraded 2026-10-30 — idle pooled RPC streams closed at `rpc_handshake_timeout`, causing `server cannot decode request` spam, client `EOF`, dropped writes, HTTP 500s, failing Nomad token derivation. Pre-upgrade snapshot `consul-20261030-before-2.1.0.snap.age` on Ho/ampere1 `/root`.

## CLI/ACL

Admin aliases live in SOPS, loaded in memory. Separate human/agent/observer/workload creds.

```sh
just secret-exec nomad operator raft list-peers
just secret-exec just acl-sync
just secret-exec just acl-sync ho,ampere1,rekkserver,macbook16
```

`cluster_acl` reuses server-side tokens; ambiguous descriptions fail instead of replacing permissions. Observer read-job can expose legacy embedded secrets. Root on a worker reads its agent tokens — ACL ≠ root isolation.

New node: add inventory address/roles/metadata/volumes; establish SSH/sudo/Tailscale; then authorized:

```sh
just secret-exec ansible-playbook -i inventory.yaml playbooks/nomad.yaml -u rekk --limit NEW_NODE
just secret-exec ansible-playbook -i inventory.yaml playbooks/acl.yaml -u rekk --limit NEW_NODE -e cluster_configure_agents=true
```

Preserve agent identities/state. Revocation leaves catalog entries; retirement explicit. Workload JWT: `nomad-workloads`, separate service/task identities, reachable Ampere JWKS.

## Host volumes

`nomad_volumes` is not hot-reloaded: restart validates every declared `host_volume` and fails closed, taking the node down. Edit inventory → re-render → drift check:

```sh
just secret-exec ansible-playbook -i inventory.yaml playbooks/nomad.yaml -u rekk --limit NODE
just config-drift
```

2026-11-14 rekkserver outage cause: stale `nomad.hcl` still declared removed `metamcp_*`/`olmo_data` volumes; a glibc unattended-upgrade restart then failed closed until re-rendered.

## Tailnet

Policy `policies/tailscale.hujson.age` (age-encrypted, tailnet IPs only, with embedded network/SSH tests). Nothing applies it automatically; admin console is authority. Decrypt with `age -d -i ~/.config/sops/age/age.key policies/tailscale.hujson.age` when pasting.

| Identity | Access |
| --- | --- |
| `tag:admin` | laptops; full network + permitted SSH |
| `tag:cluster` | four hosts + recovery identity; group traffic/SSH |
| `tag:ssh` | rp42/offline Pis; incoming admin SSH |
| phone | cluster web + Ho/Ampere DNS |

rp42 cannot initiate tailnet traffic; work route `10.247.9.0/24` independent. Ho→admin TCP 3100 exception retired with OpenChamber. Nomad/Consul management routes enforce actual-source allowlist from `config/traefik/dynamic/traefik-dynamic.yaml`; spoofed forwarding headers do not grant access.

```sh
tailscale ssh rekk@ho
tailscale ssh rekk@ampere1
tailscale ssh rekk@rekkserver
tailscale ssh rekk@macbook16
tailscale ssh rekk@rp42
```

Policy change: fresh backup + out-of-band admin access first, additive recovery grants, timed rollback, verify SSH from both admin devices before narrowing. Independent Ho SSH uses the provider-console public IP (`ssh rekk@<ho-public-ip>`); it is not stored in the repo. Ansible reaches every host over its tailnet IP, so a brand-new host needs `-e ansible_host=<public-or-LAN-ip>` until Tailscale is up. Recovery helper `~/.local/state/cluster/backups/2026-10-02-tailscale-ipv4/operation.py` reads a literal token from `.zshrc` (now absent) — adapt credentials before reuse. No logout/forced reauth during upgrades.
