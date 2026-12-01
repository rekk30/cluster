# Strata

Deployment authority only. Campaign reports, harnesses, patches: `~/projects/llm-experiments/` (`docs/`, `tools/`, `patches/`).

## Status

M (`strata-gyro-m-abliterated`) active/enabled, config + ELF unchanged since October16. IQ owner and IQ boot setup inactive/disabled — preserve artifacts, never re-enable.

| Date | Outcome |
| --- | --- |
| Oct 27 | upstream 0.2.7 evaluated, not promoted; MTP kept (DFlash slower on gfx1030); production restored |
| Oct 28 | DeepSeek-V4.1-Flash-1017 via Project Maya on gfx1030, experimental `maya-ds4.service:8099`, not enabled at boot, not a replacement |
| Oct 29 | Qwen tuning closed: batch slots, prefill changes, kv-grow, 1M promotion rejected; 262144 stays |
| Oct 20/21 | context campaign partial: 1M works but scoring 1/5 cold retrieval, 35 % decode cost; 262144 kept |
| Oct 16 | v0.1.44.1 + 43 compat files promoted after 102 lifecycle/250k checks; MMQ/FP16/tail-skip stay off |
| Oct 16 | IQ3_S speed/RAM trials slower than M; no promotion |

Rejected levers (keep off): batch slots, `--batch-mtp`, `--kv-grow`, tail skipping, `DENSE_MMQ`/FP16 variants, expert pruning, DSpark drafting.

## Interfaces

| Interface | Value |
| --- | --- |
| Native | `http://100.100.2.2:18089/v1`, authenticated tailnet |
| Raw model | `qwen3.8-flash-next-gyro-m-abliterated` (old IQ name = compat alias) |
| LiteLLM | `https://litellm.private.2kb.zip/v1`, alias `strata-iq3-xxs` |
| Log | `/var/log/cluster/strata/gyro-m-abliterated.engine.log` |

## Runtime/source

Authority: `config/strata/strata-gyro-m-abliterated.json`, matching unit + wrapper, `scripts/strata_cache_launch.py`, `playbooks/strata-inference.yaml`, `jobs/ai/litellm.hcl`.

- One slot, 262144 context incl output, int8 KV/32768 resident, 7 pool workers, expert cache auto/24 tasks, PCIe 0.4, prefill 16384, MTP4/floor 0.5, 6 checkpoints every 16384 fresh tokens, CPU vision 8 threads/2048 image tokens.
- GDN opt-ins: `STRATA_GDN_HEAD=1`, `STRATA_GDN_PP=2`, `STRATA_GDN_NOY=1`, buffered reader, `STRATA_SH_STREAM=1`.
- Thinking default 8192; output allowance 16384; proxy timeout 1800 s, no retries. Cap 0 = uncapped, not disabled. Sampling `.6/.95/20`, caller may override.
- Unit: CPUAffinity 0–7, `MemoryHigh=40G`, swap 0, `LimitCORE=0`, private UMask, GPU 0, unlimited memlock.
- `scripts/strata_memory_admission.py` = owned `ExecStartPre`: nonmodel reserve +2 GiB, host-safe ceiling, 45 GiB admission floor / 59 GiB upper bound. Unit starts `MemoryMax=1G` fail-closed; helper sets + verifies real bytes before frontend. Admission recomputes per start (Oct16: 55.73 GiB), not a fixed cap. Receipt `/run/user/1000/strata-gyro-m-abliterated.service.memory-admission.json`. High = early reclaim, not hard 40 GiB.
- Never change global VM/swap/cache-drop policy for this.

Pins checked before managed start (never installed/rebuilt): ELF `15599e0156c7c143eb2229249cfef18c0e193d372797c9c371795dae34dcd2e9`, frontend `0b4e05027dccaf315311f516991821a35f7311cb0b9ba3d97e89061c9d1292a1` (`gyro-m-release-20261026/serve/server.py`), cache helper `d90ffa667109bbcc6b9eccc66d5f2b4b0f748c74cefa04fdd6b4440dd06c8625`.

- Actual ELF `Strata/engine/strata-gyro-m-abliterated-cache`; config `exe` names its `-launch` wrapper; helper/provenance in `Strata/engine/gyro-m-cache/`.
- `STRATA_CACHE_ENGINE` must name the real ELF (frontend probes it for tail capability); a wrapper breaks reasoning layout.
- Deployed frontend `gyro-m-release-20261026`; engine cwd `gyro-m-release-20261016`. Dirty source `~/projects/local-llm/Strata` preserved.

```sh
ssh rekk@100.100.2.2 'systemctl --user status strata-gyro-m-abliterated.service'
just secret-exec ansible-playbook -i inventory.yaml playbooks/strata-inference.yaml -u rekk
```

Never start a competing AMD model/benchmark before checking process, queue, port ownership. Port 18084 = Ampere FlashRank.

## Persistent cache

960 PRO ext4 UUID `7de4bbed-9126-4fdb-8ad3-e902717bc51a` → `/var/lib/cluster/strata-cache` (unit name has `\x2d`). Live namespace `conversations/gyro-m-live-20261016`, identity `56ed3cf59578962f1d7a3b4828c8e539`; old `gyro-m-live` kept for rollback, never force-compatible.

- GLOBAL 400 GiB physical budget / 10 GiB reserve; live allowance 288 GiB. No foreign collection, formatting, P2P modules.
- Inherited global writer flock for engine lifetime; helper counts physical blocks/hardlinks, refuses links/nested mounts/over-budget roots/exhausted reserve before engine start.
- Stores inference state, not text: longest exact prefix reused, immutable segments, checksummed manifests, atomic commit, single-process lock. Partial restore aborts inference; restart rebuilds index, other changes may force prefill.
- Identity SHA-256 covers model/tokenizer/template/draft/engine/ROCm/frontend/vision/profile + numeric params; secrets and `STRATA_CACHE_*` excluded. File stamps avoid rehashing.
- Launcher verifies SSD UUID (no system-disk fallback). `STRATA_CACHE_BUFFERED_READ=1` opts into buffered reads. Native SAVE/RESTORE stays refused until full-identity/global-admission binding.

## OpenCode plugins

Sources in `config/opencode/` (manual install; not delivered). Restart OpenCode after changes.

- `strata-cache.js`: skill-location stabilization, bounded verified prefix hints; title/utility prompts keep main hints.
- `strata-stable-reminders.js`: keeps exact Plan/Build reminders, drops only adjacent identical continuation duplicate.
- `strata-date-context.js`: current date after correct user turn; deterministic history dates.
- `strata-deferred-title.js`: waits session idle; reasoning off for title only.
- `jobs/ai/litellm.hcl` callback + `~/projects/llm-experiments/tools/strata_date_backend_patch.py`: single-line date-system messages keep chronology/role.

Prompt-layout change may rebuild the prefix once.

## Checks

```sh
python3 -B scripts/strata-observer.py --self-check
```

No committed tests for helpers/unit/pins; `just check` only runs the observer self-check. Pins verified live at deploy.

Inference checks (need workload budget):

```sh
just secret-exec python3 ~/projects/llm-experiments/tools/check-strata-interactive.py --proxy --output /tmp/strata-proxy-check
just secret-exec python3 ~/projects/llm-experiments/tools/check-strata-interactive.py --direct --long --output /tmp/strata-direct-check
```

Vision fixture `~/projects/llm-experiments/tools/fixtures/strata-vision-boot.png`; checker requests `response_format={"type":"json_object"}` and validates exact values. Long check needs retained `benchmarks/overnight-iq3-xxs-2026-10-05/tools/strata_overnight.py` on the host.

`jobs/ai/strata-reservation.hcl` reserves 48 GiB/40000 MHz/18089 without starting the model. Allocation usage measures the observer; real metrics `strata_service_*`, `strata_inference_metrics_up`. See [monitoring](observability.md).

## Rollback

Snapshot host `benchmarks/gyro-m-upgrade-20261016/accepted-rollback-before-promotion/`: old M ELF/config/unit/wrapper/cache helper + hashes/modes/properties. M-only rollback requires hardware/measurement exclusion: stop managed M, restore files + source consumers, clear admission-generated runtime overrides, reload, verify old ELF/cache identity/High40/Max56/swap0. Keep both namespaces; never force identity compatibility. Credentials unchanged; do not re-enable IQ or overwrite user source. Main owns rollback. Crash tests do not qualify power loss/reboot or full-400 GiB fill.
