#!/bin/bash
set -euo pipefail
export SDKROOT="${SDKROOT:-$(xcrun --sdk macosx --show-sdk-path)}"
cd "$(dirname "$0")/.."
test -f bin/native/DecadeGemini.o || { echo "Run make app first."; exit 1; }
lib=$(xcrun swiftc -print-target-info | /usr/bin/plutil -extract paths.runtimeLibraryPaths.0 raw -o - -- -)
xcrun clang -fobjc-arc -fmodules -mmacosx-version-min=13.0 -framework Cocoa -framework WebKit -framework Carbon \
  internal/platform/macos/testdata/gemini_smoke.m bin/native/DecadeGemini.o \
  -L"$lib" -L/usr/lib/swift -Wl,-rpath,/usr/lib/swift -o bin/native/ProxySmoke
env -u DECADE_GEMINI_START bin/native/ProxySmoke

