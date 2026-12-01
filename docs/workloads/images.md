# Images / Obsidian trust

Digest in the owning HCL controls retrieval; tag is descriptive. Verify arch at that digest. Registry Ho `100.100.1.51:5000` / `registry.private.2kb.zip`, data in RustFS bucket `docker-registry`. Empty registry volume ≠ image backup. Recovery needs DNS/S3/registry or verified cached images.

| Image | Source |
| --- | --- |
| F1 ARM64 | `services/f1/Dockerfile` (upstream base + calendar-offset patch) |
| Obsidian headless amd64 | `services/obsidian-headless/Dockerfile` (`obsidian-headless@0.0.13`) |
| FlashRank CPU | `services/search/reranker/` |
| Marimo | `MARIMO_DIR/*.Dockerfile`; GPU image local-only |
| Go Obsidian MCP | pinned registry image; source outside repo |
| Rick TTS | pinned image; `~/projects/telegram-tts` candidate source |

Preserved F1/headless images published without rebuild. Immutable retrieval ≠ byte-identical rebuild; headless Node/APT ancestry not fully recoverable.

## Reviewed bases

| Recipe | Base digest | Metadata |
| --- | --- | --- |
| F1 | `skyallinott/f1_api@sha256:a8022d2369767e52f817bb947d4b5fa1fb962d0f12546c6856ff572906ec48d6` | arm64, Python 3.11.15 |
| Obsidian headless | `node:22-bookworm-slim@sha256:c3de60bf2f9dd0ac6370e6117950ff62d6e339527e7472301c9c78a017978392` | amd64, Node 22.23.3 |
| CPU reranker | `python:3.11-slim@sha256:e88e9763f943ec1834f992a4b51e0f24500486803e8bc534e5767af9ea65f6ce` | amd64/arm64, Python 3.11.17 |

Pins govern future builds only; transitive APT/npm/Python drift possible; running job images unchanged. Marimo Hub pinned upstream; kernel recipe `services/marimo/kernel.Dockerfile` in repo.

```sh
python3 -B scripts/publish-local-images.py --self-test
python3 scripts/publish-local-images.py f1
python3 scripts/publish-local-images.py headless
```

Publish mutates the registry, not Nomad. Rebuild opt-in: immutable base + new tag, native platform; script refuses unexpected COPY/ADD context. New digest needs behaviour checks + reviewed deploy.

```sh
python3 scripts/publish-local-images.py f1 --build --source-root "$PWD" \
  --base skyallinott/f1_api@sha256:a8022d2369767e52f817bb947d4b5fa1fb962d0f12546c6856ff572906ec48d6 \
  --tag reviewed-rebuild
```

## Obsidian

`jobs/knowledge/obsidian-vault.hcl` embeds `config/obsidian/{gitconfig,known_hosts}`. Git uses `ssh -F /dev/null`, managed host trust, the existing private key for push, and SSH commit signing with the private key path (`gpg.format=ssh`). The key must be unencrypted, or available without a passphrase prompt inside the container; the matching public key must be registered on GitHub for verified commits. Restore Ho `~/.ssh/id_ed25519` privately, 0600, readable by UID 1001; never in repo.

Mirror `/srv/cluster/obsidian/vaults/Main` (`mirror-remote`, origin `git@github.com:rekk30/obsidian.git`, branch `main`). MCP vault `/var/lib/cluster/obsidian-mcp/vault` (bidirectional). Preserve auth/sync DBs, Git metadata, content. Scoped Variables hold credentials; stale captured settings don't override live sessions.

`just recovery-check` verifies Markdown agreement, Git HEAD, read-only MCP discovery — not attachments, cold pull, propagation or desktop state.
