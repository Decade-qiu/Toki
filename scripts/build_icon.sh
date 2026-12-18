#!/usr/bin/env bash
# Regenerate the checked-in app and panel icons from the 1024px master.
set -euo pipefail
project_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
iconset="${project_dir}/bin/Toki.iconset"
mkdir -p "$iconset"
for size in 16 32 128 256 512; do
  for scale in 1 2; do
    px=$((size * scale))
    suffix=""
    if [[ $scale == 2 ]]; then suffix="@2x"; fi
    sips -z "$px" "$px" "$project_dir/packaging/Toki.png" --out "$iconset/icon_${size}x${size}${suffix}.png" >/dev/null
  done
done
iconutil -c icns "$iconset" -o "$project_dir/packaging/Toki.icns"
install -m 0644 "$iconset/icon_128x128.png" "$project_dir/App/Resources/toki.png"
