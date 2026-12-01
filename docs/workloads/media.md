# PostgreSQL / media

| Service | Authority | State |
| --- | --- | --- |
| PostgreSQL Ho | `config/postgres/`, `jobs/data/postgres.hcl` | `/var/lib/cluster/postgres` |
| Plex rekkserver | web UI (below), `jobs/media/plex.hcl` | `/var/lib/cluster/plex` + library |
| qBittorrent rekkserver | web UI (below), `jobs/media/qbittorrent-gluetun.hcl` | `/var/lib/cluster/qbittorrent`, torrents |
| Filebrowser rekkserver | `config/filebrowser/settings.json`, qBittorrent task | `/srv/cluster/media/torrents/complete/filebrowser.db` |

## PostgreSQL

HCL embeds server/HBA/ident into `/local/postgres`; startup args override file defaults. Preserve `postgresql.auto.conf`, roles/passwords/data. Loopback trust + remote SCRAM reproduced as existing policy. Locale `en_US.utf8`, Stockholm TZ. Config copy initializes/restores nothing.

## Plex prefs (UI)

Change in UI, then update this table. Never hand-edit `Preferences.xml` (holds identity + token).

| Setting | Value |
| --- | --- |
| IPv6 / network type | dualstack (LAN + Tailnet) |
| Transcode temp dir | `/transcode` (maps to incomplete volume, keeps `/config` clean) |
| DLNA | off |
| Manual public port | off, 32400; access via Traefik/Tailnet |
| Publish to plex.tv | on |
| LAN networks | `100.64.0.0/10,192.168.0.0/16` (direct play, no relay) |
| Secure connections | required |
| Preferred interface | eth0 (host networking) |
| Auto library scan / partial scan | on / on |

## qBittorrent prefs (UI)

Change in UI, then update here. Never hand-edit `qBittorrent.conf` (holds WebUI credentials, verifier, sessions).

| Setting | Value |
| --- | --- |
| Incoming / SSL port | 25516 / 12616 (VPN must forward 25516) |
| Queueing | off (all active) |
| Excluded filenames | empty |
| Auto-delete `.torrent` | never (allows recheck) |
| Locale | en |
| WebUI address/port | `0.0.0.0` / 8080 (must match job + Traefik) |
| Auth subnet whitelist | on; tailnet, LAN, localhost, Ho |
| Max auth failures / ban | 100 / 1 min |
| File logging | on, 65 KB, 1 day, `/config/qBittorrent/logs` |
| RSS repacks / smart filter | on / episode regex |

Libraries, users, torrents, categories, RSS, watch history live in app DBs — not these tables.

Filebrowser: active `/local/filebrowser/settings.json`, DB `/srv/filebrowser.db` under the media mount. Empty declared `/database` ≠ restored DB; don't relocate casually. Existing auth/user state kept despite `noauth` quick-setup option.

Plex advertises LAN `192.168.1.55`; GTX 1650 shared with GPU notebooks. No active Gluetun sidecar.
