#!/usr/bin/env bash
# Native integration check; briefly creates a test menu bar item, then quits.
# Requires a logged-in macOS desktop session.
set -euo pipefail
export SDKROOT="${SDKROOT:-$(xcrun --sdk macosx --show-sdk-path)}"

project_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
test_dir="$(mktemp -d "${TMPDIR:-/tmp}/decade-menubar-test.XXXXXX")"
trap 'rm -rf "${test_dir}"' EXIT

# Give the helper its own Cocoa app identity instead of letting macOS attribute
# a bare test executable to the terminal or app that ran this script.
test_contents="${test_dir}/DecadeMenubarSmoke.app/Contents"
mkdir -p "${test_contents}/MacOS"
test_plist="${test_contents}/Info.plist"
cp "${project_dir}/packaging/Info.plist" "${test_plist}"
/usr/bin/plutil -replace CFBundleIdentifier -string io.github.decade-app.menubar-smoke "${test_plist}"
/usr/bin/plutil -replace CFBundleExecutable -string DecadeMenubarSmoke "${test_plist}"
/usr/bin/plutil -replace CFBundleName -string 'Decade Menubar Smoke Test' "${test_plist}"
/usr/bin/plutil -replace CFBundleDisplayName -string 'Decade Menubar Smoke Test' "${test_plist}"

xcrun clang -fobjc-arc -fmodules -fmodules-cache-path="${test_dir}/modules" -framework Cocoa \
  "-Wl,-sectcreate,__TEXT,__info_plist,${test_plist}" \
  "${project_dir}/internal/platform/macos/testdata/statusitem_smoke.m" \
  -o "${test_contents}/MacOS/DecadeMenubarSmoke"
"${test_contents}/MacOS/DecadeMenubarSmoke" "${project_dir}/ui/assets/toki-template.png"

# The replacement process is launched by Launch Services after the first exits.
for ((i=0; i<100; i++)); do
  if [[ -s "${test_dir}/restarted" ]]; then
    echo "native menu restart passed"
    exit 0
  fi
  sleep 0.1
done
echo "menu restart did not reopen the test bundle" >&2
exit 1
