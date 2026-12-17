#!/usr/bin/env bash
# Build the browser web client bundle for the active Orca server version and point
# ~/.orca-hub/web/current at it. /opt/orca-server/out/web is a stable symlink to
# current, so the running server picks up the new files on the next page reload.
#
# SECURITY: files come from the official Orca desktop package for the exact
# server version; verify the GitHub release asset digest before extracting.
set -euo pipefail

version="${1:-}"
profile_dir="${ORCA_USER_DATA_PATH:-${HOME}/.orca}"
base_dir="${ORCA_HUB_BASE:-${HOME}/.orca-hub}"
web_root="${ORCA_HUB_WEB_DIR:-${base_dir}/web}"
server_root="${ORCA_HUB_SERVER_ROOT:-/opt/orca-server}"

if [ -z "${version}" ]; then
  version="$(python3 - "${profile_dir}/.orca-remote/orcad-active.json" "${server_root}/VERSION" <<'PY'
import json
import pathlib
import sys

record_path = pathlib.Path(sys.argv[1])
version_path = pathlib.Path(sys.argv[2])
version = ""
try:
    record = json.loads(record_path.read_text())
    if isinstance(record, dict):
        value = record.get("activeAppVersion")
        if isinstance(value, str) and value.strip():
            version = value.strip()
except OSError:
    pass
if not version:
    try:
        for line in version_path.read_text().splitlines():
            parts = line.split()
            if len(parts) >= 2 and parts[0] == "orca":
                version = parts[1].strip()
                break
    except OSError:
        pass
print(version)
PY
)"
fi
[ -n "${version}" ] || { echo "orca-webclient-sync: no active Orca version found" >&2; exit 1; }
case "${version}" in
  *[!0-9.]*) echo "orca-webclient-sync: invalid Orca version: ${version}" >&2; exit 1 ;;
esac

current_link="${web_root}/current"
version_dir="${web_root}/${version}"
complete_marker="${web_root}/.${version}.complete"

mkdir -p "${web_root}"
if [ -f "${version_dir}/web-index.html" ] && [ -f "${complete_marker}" ]; then
  if [ -L "${current_link}" ] && [ "$(readlink "${current_link}")" = "${version}" ]; then
    exit 0
  fi
  ln -sfn "${version}" "${web_root}/.current.tmp"
  mv -T -f "${web_root}/.current.tmp" "${current_link}"
  echo "orca-webclient-sync: web client switched to ${version}"
  exit 0
fi

tmp_dir="$(mktemp -d "${base_dir}/tmp-webclient.XXXXXX")"
cleanup() { rm -rf "${tmp_dir}"; }
trap cleanup EXIT

release_api="https://api.github.com/repos/stablyai/orca/releases/tags/v${version}"
curl -fsSL --retry 3 --retry-delay 2 --max-time 30 \
  -H 'Accept: application/vnd.github+json' \
  -H 'User-Agent: orca-hub-webclient-sync' \
  "${release_api}" -o "${tmp_dir}/release.json"

read -r asset_url asset_digest < <(python3 - "${tmp_dir}/release.json" "${version}" <<'PY'
import json
import sys

release_path, version = sys.argv[1], sys.argv[2]
expected_name = f"orca-ide_{version}_amd64.deb"
data = json.load(open(release_path))
for asset in data.get("assets", []):
    if asset.get("name") == expected_name:
        print(asset.get("browser_download_url", ""), asset.get("digest", ""))
        break
PY
)
[ -n "${asset_url}" ] && [ -n "${asset_digest}" ] || {
  echo "orca-webclient-sync: no verified ${version} desktop package asset found" >&2
  exit 1
}
case "${asset_digest}" in
  sha256:*) expected_sha="${asset_digest#sha256:}" ;;
  *) echo "orca-webclient-sync: unexpected asset digest format" >&2; exit 1 ;;
esac

curl -fsSL --retry 3 --retry-delay 2 --max-time 300 -o "${tmp_dir}/orca.deb" "${asset_url}"
actual_sha="$(sha256sum "${tmp_dir}/orca.deb" | awk '{print $1}')"
[ "${actual_sha}" = "${expected_sha}" ] || {
  echo "orca-webclient-sync: desktop package checksum mismatch" >&2
  exit 1
}

dpkg-deb -x "${tmp_dir}/orca.deb" "${tmp_dir}/pkg"
renderer_dir="$(find "${tmp_dir}/pkg" -type f -name web-index.html -path '*/out/renderer/*' -printf '%h\n' | head -n 1)"
[ -n "${renderer_dir}" ] && [ -f "${renderer_dir}/.orca-web-client-files.json" ] || {
  echo "orca-webclient-sync: desktop package has no browser client bundle" >&2
  exit 1
}

stage_dir="${web_root}/.${version}.stage.$$"
rm -rf "${stage_dir}"
mkdir -p "${stage_dir}"
python3 - "${renderer_dir}" "${stage_dir}" <<'PY'
import json
import pathlib
import shutil
import sys

source = pathlib.Path(sys.argv[1])
target = pathlib.Path(sys.argv[2])
files = json.loads((source / ".orca-web-client-files.json").read_text())
if not isinstance(files, list) or "web-index.html" not in files:
    raise SystemExit("invalid web client manifest")
for relative in files:
    if not isinstance(relative, str):
        raise SystemExit("invalid web client manifest entry")
    if relative != "web-index.html" and not relative.startswith(
        ("assets/", "cmaps/", "standard_fonts/", "wasm/")
    ):
        raise SystemExit(f"unexpected web client file: {relative}")
    src = source / relative
    if not src.is_file():
        raise SystemExit(f"missing web client file: {relative}")
    dst = target / relative
    dst.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(src, dst)
PY
[ -f "${stage_dir}/web-index.html" ] || { echo "orca-webclient-sync: staged bundle has no web-index.html" >&2; exit 1; }

rm -rf "${version_dir}"
mv "${stage_dir}" "${version_dir}"
: >"${complete_marker}"
ln -sfn "${version}" "${web_root}/.current.tmp"
mv -T -f "${web_root}/.current.tmp" "${current_link}"
echo "orca-webclient-sync: web client ready for ${version}"
