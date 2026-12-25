#!/usr/bin/env bash
# Package a verified Toki.app bundle into a drag-to-Applications UDZO DMG.
set -euo pipefail
cd "$(dirname "$0")/.."

app="${1:-dist/Toki.app}"
if [[ ! -d "$app" || ! -f "$app/Contents/Info.plist" ]]; then
    echo "App bundle not found: $app" >&2
    exit 1
fi

version="$(plutil -extract CFBundleShortVersionString raw -o - "$app/Contents/Info.plist")"
dmg="${DMG_OUT:-dist/Toki-$version-universal.dmg}"
vol_name="${DMG_VOLUME_NAME:-Toki}"
dest="$(dirname "$dmg")"
mkdir -p "$dest"

stage=""
rw_dmg=""
tmp_dmg=""
device=""
mount_dir=""

detach_volume() {
    local target="$1"
    local attempt
    for attempt in 1 2 3 4 5; do
        if hdiutil detach "$target" -quiet >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    hdiutil detach "$target" -force -quiet >/dev/null 2>&1 || true
}

cleanup() {
    if [[ -n "$device" ]]; then
        detach_volume "$device"
        device=""
    elif [[ -n "$mount_dir" && -d "$mount_dir" ]]; then
        detach_volume "$mount_dir"
        mount_dir=""
    fi
    if [[ -n "$stage" && -d "$stage" ]]; then
        rm -rf "$stage"
    fi
    if [[ -n "$rw_dmg" && -e "$rw_dmg" ]]; then
        rm -f "$rw_dmg"
    fi
    if [[ -n "$tmp_dmg" && -e "$tmp_dmg" ]]; then
        rm -f "$tmp_dmg"
    fi
}
trap cleanup EXIT

stage="$(mktemp -d "$dest/.dmg-stage-XXXXXX")"
rw_dmg="$(mktemp "$dest/.dmg-rw-XXXXXX")"
mv "$rw_dmg" "$rw_dmg.dmg"
rw_dmg="$rw_dmg.dmg"
rm -f "$rw_dmg"

ditto "$app" "$stage/Toki.app"
ln -s /Applications "$stage/Applications"

bg_rel=""
if [[ -f packaging/dmg-background.png ]]; then
    mkdir -p "$stage/.background"
    bg_1x="$stage/.bg-1x.png"
    bg_tiff="$stage/.background/background.tiff"
    sips -z 380 600 -s dpiWidth 72 -s dpiHeight 72 packaging/dmg-background.png --out "$bg_1x" >/dev/null
    tiffutil -cathidpicheck "$bg_1x" packaging/dmg-background.png -out "$bg_tiff" >/dev/null
    rm -f "$bg_1x"
    bg_rel=".background/background.tiff"
fi

size_kb="$(du -sk "$stage" | awk '{print $1}')"
size_mb="$(( (size_kb / 1024) + 48 ))"

hdiutil create \
    -srcfolder "$stage" \
    -volname "$vol_name" \
    -fs HFS+ \
    -fsargs "-c c=64,a=16,e=16" \
    -format UDRW \
    -size "${size_mb}m" \
    "$rw_dmg" >/dev/null

attach_plist="$(hdiutil attach -readwrite -noverify -noautoopen -plist "$rw_dmg")"
IFS=$'\t' read -r device mount_dir < <(
    python3 -c '
import plistlib, sys
data = plistlib.loads(sys.stdin.buffer.read())
entities = data.get("system-entities", [])
disk = ""
mount = ""
for ent in entities:
    if not disk and ent.get("dev-entry"):
        disk = ent["dev-entry"]
    if ent.get("mount-point"):
        mount = ent["mount-point"]
        if not disk and ent.get("dev-entry"):
            disk = ent["dev-entry"]
print(f"{disk}\t{mount}")
' <<< "$attach_plist"
)

if [[ -z "$device" || -z "$mount_dir" || ! -d "$mount_dir" ]]; then
    echo "Failed to mount temporary DMG image." >&2
    exit 1
fi

# Customize Finder window layout when running in an interactive desktop session.
# Headless / CI sessions fall back cleanly to the plain drag-and-drop DMG layout.
if [[ -z "${CI:-}" && "${DMG_SKIP_FINDER:-0}" != "1" ]]; then
    bg_posix=""
    if [[ -n "$bg_rel" ]]; then
        bg_posix="$mount_dir/$bg_rel"
    fi
    if ! osascript - "$mount_dir" "$bg_posix" <<'APPLESCRIPT'
on run argv
    set mountPath to item 1 of argv
    set bgPath to item 2 of argv
    set mountAlias to (POSIX file mountPath) as alias

    tell application "Finder"
        open mountAlias
        set w to container window of mountAlias
        set current view of w to icon view
        set toolbar visible of w to false
        set statusbar visible of w to false
        -- Content area 600x380 pt plus ~28 pt window titlebar.
        set bounds of w to {200, 120, 800, 528}
        set opts to the icon view options of w
        set arrangement of opts to not arranged
        set icon size of opts to 112
        set text size of opts to 13
        if bgPath is not "" then
            set background picture of opts to (POSIX file bgPath) as alias
        end if
        set position of item "Toki.app" of w to {165, 200}
        set position of item "Applications" of w to {435, 200}
        close w
        open mountAlias
        update mountAlias without registering applications
        delay 1
        close container window of mountAlias
    end tell
end run
APPLESCRIPT
    then
        echo "Warning: skipped Finder layout customization (headless session or Automation permission unavailable)." >&2
    fi
fi

# Apply the custom volume icon after Finder finishes writing .DS_Store so
# Finder cannot clear the custom-icon attribute during window updates.
if [[ -f packaging/Toki.icns ]]; then
    cp packaging/Toki.icns "$mount_dir/.VolumeIcon.icns"
    if command -v SetFile >/dev/null 2>&1; then
        SetFile -a C "$mount_dir" || true
    elif xcrun --find SetFile >/dev/null 2>&1; then
        xcrun SetFile -a C "$mount_dir" || true
    fi
fi

rm -rf "$mount_dir/.fseventsd" 2>/dev/null || true
sync
sleep 1

detach_volume "$device"
device=""
mount_dir=""

tmp_dmg="$(mktemp "$dest/.dmg-out-XXXXXX")"
mv "$tmp_dmg" "$tmp_dmg.dmg"
tmp_dmg="$tmp_dmg.dmg"
rm -f "$tmp_dmg"

hdiutil convert "$rw_dmg" -format UDZO -imagekey zlib-level=9 -o "$tmp_dmg" >/dev/null
hdiutil verify "$tmp_dmg" >/dev/null
mv -f "$tmp_dmg" "$dmg"
tmp_dmg=""

if [[ -n "${SIGN_IDENTITY:-}" && "${SIGN_IDENTITY}" != "-" ]]; then
    codesign --force --sign "$SIGN_IDENTITY" --timestamp "$dmg"
    codesign --verify --verbose=2 "$dmg"
fi

if [[ -n "${NOTARY_PROFILE:-}" ]]; then
    xcrun notarytool submit "$dmg" --keychain-profile "$NOTARY_PROFILE" --wait
    xcrun stapler staple "$dmg"
    xcrun stapler validate "$dmg"
fi

shasum -a 256 "$dmg" > "$dmg.sha256"
echo "$dmg"
cat "$dmg.sha256"
