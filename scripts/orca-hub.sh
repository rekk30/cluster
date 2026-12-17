#!/bin/sh
# Runs the official Linux Orca server from /opt/orca-server under its supervisor
# so paired clients can update it without editing the Nomad job. Also runs the
# pairing/admin page and keeps the browser client bundle aligned with the active
# server version.
#
# SECURITY: the pairing page hands out a credential that grants a shell on this
# host as this user. Traefik restricts it to the control-plane-admins allowlist.
set -eu

export HOME="${HOME:-/home/rekk}"
export ORCA_USER_DATA_PATH="${ORCA_USER_DATA_PATH:-${HOME}/.orca}"
export PATH="/opt/orca-server/bin:${HOME}/.orca/cli/bin:${HOME}/.local/bin:/usr/local/bin:/usr/bin:/bin:${PATH:-}"

server_root=/opt/orca-server
[ -x "${server_root}/bin/orca-ide" ] || { echo "orca-hub: missing ${server_root}/bin/orca-ide" >&2; exit 1; }

node=$(ls -dt "${server_root}"/runtimes/node-*/bin/node 2>/dev/null | head -n 1)
[ -n "${node}" ] && [ -x "${node}" ] || { echo "orca-hub: no orca node runtime found under ${server_root}" >&2; exit 1; }

# Preserve the profile path the old hub and CLI used.
mkdir -p "${HOME}/.config"
ln -sfn "${HOME}/.orca" "${HOME}/.config/orca"

if [ ! -f "${server_root}/out/web/web-index.html" ]; then
  echo "orca-hub: no browser client bundle at ${server_root}/out/web; serving desktop pairing only" >&2
fi

cleanup() {
  trap - TERM INT
  [ -n "${supervisor:-}" ] && kill "${supervisor}" 2>/dev/null || true
  [ -n "${pairpage:-}" ] && kill "${pairpage}" 2>/dev/null || true
  [ -n "${sync_loop:-}" ] && kill "${sync_loop}" 2>/dev/null || true
}
trap cleanup TERM INT

(
  while :; do
    "${NOMAD_TASK_DIR}/orca-webclient-sync" || echo "orca-hub: web client sync failed; retrying" >&2
    sleep 60
  done
) &
sync_loop=$!

"${node}" "${NOMAD_TASK_DIR}/orca-pairpage.mjs" \
  --cli "${HOME}/.orca/cli/bin/orca" \
  --fallback-cli "${server_root}/bin/orca-ide" \
  --bind "${ORCA_PAIRPAGE_BIND:-100.100.1.51}" --port "${ORCA_PAIRPAGE_PORT:-6769}" \
  --address "${ORCA_PAIRPAGE_ADDRESS:-https://orca.private.2kb.zip}" &
pairpage=$!

"${server_root}/bin/orca-ide" serve "$@" &
supervisor=$!
wait "${supervisor}"
status=$?
cleanup
exit "${status}"
