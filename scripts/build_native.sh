#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
out="${1:-bin/decade}"
mkdir -p "$(dirname "$out")" bin/native
export SDKROOT="${SDKROOT:-$(xcrun --sdk macosx --show-sdk-path)}"
export MACOSX_DEPLOYMENT_TARGET=13.0
arch="$(uname -m)"
swift_lib="$(xcrun swiftc -print-target-info | /usr/bin/plutil -extract paths.runtimeLibraryPaths.0 raw -o - -- -)"
xcrun swiftc -parse-as-library -whole-module-optimization -O -emit-object \
  -target "${arch}-apple-macosx13.0" -sdk "$SDKROOT" \
  -module-name DecadeGemini proxy/Sources/DecadeGemini/*.swift -o bin/native/DecadeGemini.o
swift_hash="$(/usr/bin/shasum -a 256 bin/native/DecadeGemini.o | cut -c1-16)"
# Pass the Swift object to the final host link only, not to cgo's test links.
CGO_ENABLED=1 go build -trimpath \
  -ldflags "-buildid=${swift_hash} -linkmode=external '-extldflags=-Wl,-sectcreate,__TEXT,__info_plist,$PWD/packaging/Info.plist $PWD/bin/native/DecadeGemini.o -L$swift_lib -L/usr/lib/swift -Wl,-rpath,/usr/lib/swift'" \
  -o "$out" ./cmd/decade

