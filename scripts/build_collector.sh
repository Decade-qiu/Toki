#!/bin/bash
# Xcode provides the destination, signing identity and requested CPU slices.
set -euo pipefail
cd "$SRCROOT"
export PATH="$PATH:/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin"
export SDKROOT="$(xcrun --sdk macosx --show-sdk-path)"
export CGO_ENABLED=1 GOOS=darwin
out="$TARGET_BUILD_DIR/$CONTENTS_FOLDER_PATH/Helpers/TokiCollector"
mkdir -p "$(dirname "$out")"
slices=()
for arch in $ARCHS; do
    case "$arch" in
        arm64) export GOARCH=arm64 ;;
        x86_64) export GOARCH=amd64 ;;
        *) echo "error: unsupported collector architecture $arch" >&2; exit 1 ;;
    esac
    export CC="$(xcrun -f clang) -arch $arch"
    slice="$TARGET_TEMP_DIR/TokiCollector-$arch"
    go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$slice" ./cmd/toki-collector
    slices+=("$slice")
done
xcrun lipo -create "${slices[@]}" -output "$out"
chmod 755 "$out"
identity="${EXPANDED_CODE_SIGN_IDENTITY:--}"
options=(--options runtime)
if [[ "$identity" != "-" ]]; then options+=(--timestamp); fi
codesign --force --sign "$identity" "${options[@]}" "$out"
