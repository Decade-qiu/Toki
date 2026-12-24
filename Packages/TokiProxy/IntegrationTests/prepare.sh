#!/bin/bash
# From the repository root, after make native-test. No extension changes.
set -eu
src="$PWD/Packages/TokiProxy/IntegrationTests"
objects="$PWD/bin/swift-tests/debug"
out="$PWD/bin/live-proxy"
mkdir -p "$out"
cd "$out"
for name in TokiProbeA TokiProbeB TokiProbeOther; do
    base="$name.app/Contents"
    mkdir -p "$base/MacOS"
    id="org.toki.proxytest.$name"
    cat > "$base/Info.plist" <<PLIST
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>$id</string>
<key>CFBundleExecutable</key><string>$name</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
</dict></plist>
PLIST
    xcrun --sdk macosx clang "$src/Client.c" -o "$base/MacOS/$name"
    if [[ "$name" == TokiProbeA ]]; then
        mkdir -p "$base/Helpers"
        xcrun --sdk macosx clang "$src/Client.c" -o "$base/Helpers/TokiProbeHelper"
        codesign -fs - -i org.toki.proxytest.embedded "$base/Helpers/TokiProbeHelper"
    fi
    codesign -fs - "$name.app"
done
swiftc -parse-as-library -target "$(uname -m)-apple-macosx13.0" -sdk "$(xcrun --sdk macosx --show-sdk-path)" \
    -module-cache-path "$out/modules" -I "$objects/Modules" "$objects"/TokiProxy.build/*.swift.o "$src/Runner.swift" -o runner
