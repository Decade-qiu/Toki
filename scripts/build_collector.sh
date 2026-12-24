#!/bin/bash
# Xcode provides the destination, signing identity and requested CPU slices.
set -euo pipefail
cd "$SRCROOT"
export PATH="$PATH:/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin"
export SDKROOT="$(xcrun --sdk macosx --show-sdk-path)"
export CGO_ENABLED=1 GOOS=darwin
out="$TARGET_BUILD_DIR/$CONTENTS_FOLDER_PATH/Helpers/TokiCollector"
identity="${EXPANDED_CODE_SIGN_IDENTITY:--}"
mkdir -p "$(dirname "$out")" "$TARGET_TEMP_DIR"

# Compute an incremental fingerprint covering all non-test Go sources, module
# files, this build script, target architectures, deployment target, signing
# identity, SDK path, and Go toolchain version. Set TOKI_FORCE_COLLECTOR_BUILD=1
# to bypass the cache and force a rebuild.
normalized_archs="$(printf '%s\n' $ARCHS | LC_ALL=C sort | tr '\n' ' ')"
go_version="$(go version)"
source_hash="$(
    {
        find cmd internal -type f ! -name '*_test.go' ! -name '.DS_Store' -print0
        for extra in go.mod go.sum scripts/build_collector.sh; do
            if [[ -f "$extra" ]]; then
                printf '%s\0' "$extra"
            fi
        done
    } | LC_ALL=C sort -z | xargs -0 stat -f '%N %z %m' | shasum -a 256 | awk '{print $1}'
)"
stamp_file="$TARGET_TEMP_DIR/TokiCollector.buildstamp"
expected_stamp="$(printf 'archs=%s\nidentity=%s\nsdk=%s\ntarget=%s\ngo=%s\nsrc=%s' \
    "$normalized_archs" "$identity" "$SDKROOT" "${MACOSX_DEPLOYMENT_TARGET:-}" "$go_version" "$source_hash")"

if [[ "${TOKI_FORCE_COLLECTOR_BUILD:-0}" != "1" ]] \
    && [[ -x "$out" ]] \
    && [[ -f "$stamp_file" ]] \
    && [[ "$(cat "$stamp_file")" == "$expected_stamp" ]] \
    && xcrun lipo "$out" -verify_arch $ARCHS >/dev/null 2>&1 \
    && codesign --verify --strict "$out" >/dev/null 2>&1; then
    echo "TokiCollector is up to date; skipping Go rebuild."
    exit 0
fi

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
options=(--options runtime)
if [[ "$identity" != "-" ]]; then options+=(--timestamp); fi
codesign --force --sign "$identity" "${options[@]}" "$out"
printf '%s\n' "$expected_stamp" > "$stamp_file"
