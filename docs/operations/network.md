# DNS / routing / sync

## CoreDNS

`jobs/edge/coredns.hcl`: two allocations, Ho `100.100.1.51` + Ampere `100.100.1.52`; UDP/TCP 53 on Tailscale, metrics 9153. Source `config/coredns/` → `/etc/cluster/coredns` (dir 0755, files 0644).

- `private.2kb.zip`: local authoritative zone
- `consul`: `127.0.0.1:8600`, cache 30s
- public root: `1.1.1.1`, `9.9.9.9`, cache 30s
- split DNS: both resolver IPs for both private suffixes

Zone edit: bump SOA serial, then authorized `dns-config` run. Corefile reload vs zone polling differ; verify answers. No manual host-mode DNS container.

```sh
for server in 100.100.1.51 100.100.1.52; do
  dig @"$server" private.2kb.zip SOA +time=2 +tries=1
  dig @"$server" private.2kb.zip SOA +tcp +time=2 +tries=1
  dig @"$server" nomad.service.consul A +time=2 +tries=1
  dig @"$server" example.com A +time=2 +tries=1
done
```

Need `NOERROR` + matching SOA + expected answers; `dig` exit 0 alone means nothing. Client failover needs temporary client-local block/cache clear — direct queries don't prove it. Two DNS nodes ≠ redundant Consul.

## Traefik / Glance

Sources: `config/traefik/static.yaml`, `config/traefik/dynamic/{traefik-dynamic,metamcp,penpot,orca,itsaplan}.yaml`. Static renders to `/etc/cluster/traefik/traefik-static.yaml` with scoped ACL tokens; never copy raw source over runtime. Public `web`/`websecure` entrypoints bind the Ho public IP, injected from SOPS `HO_PUBLIC_IP` (repo holds `203.0.113.10` placeholders); private entrypoints stay on `100.100.1.51`. Rendering requires `just secret-exec` and asserts the address is an IPv4. Dynamic reloads via file provider.

502 drill: registered address/port → cross-node reachability → listener/mapping → proxy. Bridge services/checks use `address_mode=host`; don't advertise unroutable IPv6/link-local. DNS failure ≠ auth failure ≠ backend failure.

Glance root `config/dashboard/dynacat.yml`; keep pages/widgets, Trending script, icons, `services.js`, CSS v9 + imported v8. Explicit copy list owns delivery; runtime `/etc/cluster/glance`.

ACME state `/var/lib/cluster/traefik/acme*.json` + keys are separate restore inputs. No outdated manual ACME replay over managed renewal.

## Syncthing
TODO try Mutagen
Native user service, `~/remote`, folder `remote`, Send & Receive, direct tailnet peers, relays/discovery off. Ho keeps ten versions in `.stversions`.

| Host | Path | Service |
| --- | --- | --- |
| Controller Mac | `~/remote` | Homebrew |
| Ho | `~/remote` | `syncthing@rekk.service` |

- No third replica: rekkserver has no Syncthing unit and needs none (plain files, install later if ever).
- `.stignore` is per host — distribute manually; Ho's copy lacks the Mac's `.git`/`node_modules`/build exclusions.
- Ho also has a local 64 MB `.git` in `~/remote` (manual `Sync …` commits), separate from `.stversions`.
- Exclude Git metadata/deps/build/cache. Conflict copies on concurrent edits; recover from `.stversions`.

```sh
ssh rekk@100.100.1.51 'systemctl status syncthing@rekk.service'
ssh -L 8384:127.0.0.1:8384 rekk@100.100.1.51
```

GUI `127.0.0.1:8384`, tunnel it. Unix modes sync; ownership does not.
