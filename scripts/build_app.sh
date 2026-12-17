#!/usr/bin/env bash
# Builds Toki.app. The log parsers are linked into the binary, so the bundle
# ships a single executable and no helper tools.
set -euo pipefail

project_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
app_dir="${DECADE_DIST_DIR:-${project_dir}/dist}/Toki.app"
contents_dir="${app_dir}/Contents"
macos_dir="${contents_dir}/MacOS"
resources_dir="${contents_dir}/Resources"

mkdir -p "${macos_dir}" "${resources_dir}"
bash "$project_dir/scripts/build_native.sh" "$macos_dir/Toki"
chmod 0755 "${macos_dir}/Toki"
install -m 0644 "${project_dir}/packaging/Info.plist" "${contents_dir}/Info.plist"

install -m 0644 "${project_dir}/packaging/Toki.icns" "${resources_dir}/Toki.icns"

codesign --force --sign - "${app_dir}"
codesign --verify --deep --strict "${app_dir}"

echo "${app_dir}"
