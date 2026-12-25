#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
src=bin/TokiDerived/Build/Products/Release/Toki.app
dest=dist
app="$dest/Toki.app"
mkdir -p "$dest"
verify() {
    codesign --verify --deep --strict "$1"
    local bin
    for bin in "$1/Contents/MacOS/Toki" "$1/Contents/Helpers/TokiCollector"; do
        xcrun lipo "$bin" -verify_arch arm64 x86_64
        codesign --verify --strict "$bin"
        if otool -L "$bin" | grep -F 'WebKit.framework'; then
            echo "Unexpected WebKit dependency" >&2
            return 1
        fi
    done
}
verify "$src"
if pgrep -f -x "$PWD/$app/Contents/MacOS/Toki( .*)?" >/dev/null; then
    echo "Quit the running native build before replacing it." >&2
    exit 1
fi
stage="$(mktemp -d "$dest/.build-XXXXXX")"
ditto "$src" "$stage/Toki.app"
verify "$stage/Toki.app"
if [[ -e "$app" ]]; then
    previous="$(mktemp -d bin/previous-native-XXXXXX)"
    mv "$app" "$previous/Toki.app"
fi
mv "$stage/Toki.app" "$app"
rmdir "$stage"
echo "$app"
if [[ "${1:-}" == release ]]; then
    version="$(plutil -extract CFBundleShortVersionString raw -o - "$app/Contents/Info.plist")"
    zip="$dest/Toki-$version-universal.zip"
    ditto -c -k --keepParent "$app" "$zip"
    if [[ -n "${NOTARY_PROFILE:-}" ]]; then
        xcrun notarytool submit "$zip" --keychain-profile "$NOTARY_PROFILE" --wait
        xcrun stapler staple "$app"
        xcrun stapler validate "$app"
        ditto -c -k --keepParent "$app" "$zip"
    fi
    shasum -a 256 "$zip" > "$zip.sha256"
    cat "$zip.sha256"
    bash scripts/package_dmg.sh "$app"
fi
