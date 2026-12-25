export SDKROOT ?= $(shell xcrun --sdk macosx --show-sdk-path)
export MACOSX_DEPLOYMENT_TARGET ?= 13.0

NATIVE_BUILD = xcodebuild -project Toki.xcodeproj -scheme Toki -derivedDataPath bin/TokiDerived
NATIVE_PRODUCTS = bin/TokiDerived/Build/Products
PREVIEW_CONTENTS = $(CURDIR)/$(NATIVE_PRODUCTS)/Debug/Toki Preview.app/Contents
DEBUG_BUILD = $(NATIVE_BUILD) -configuration Debug -destination 'platform=macOS,arch=$(shell uname -m)'
SIGN_IDENTITY ?= -
# Apple swift-format bundled with the Xcode toolchain; CI pins the same Xcode
# (see .github/workflows/ci.yml) so formatter output stays identical.
SWIFT_FORMAT ?= xcrun swift-format
SWIFT_SOURCES = App Tests \
	Packages/TokiKit/Package.swift Packages/TokiKit/Sources Packages/TokiKit/Tests \
	Packages/TokiProxy/Package.swift Packages/TokiProxy/Sources Packages/TokiProxy/Tests Packages/TokiProxy/IntegrationTests
.PHONY: build app native-app dmg run release scan rebuild collector test native-test xcode-test smoke native-smoke test-native fmt go-fmt swift-fmt swift-lint l10n-check lint

build:
	$(NATIVE_BUILD) -configuration Release -destination 'generic/platform=macOS' CODE_SIGN_IDENTITY="$(SIGN_IDENTITY)" build

app native-app release: build
	SIGN_IDENTITY="$(SIGN_IDENTITY)" bash scripts/package_native.sh $@
	bash scripts/check_collector.sh "$(CURDIR)/dist/Toki.app/Contents/Helpers/TokiCollector"

dmg: app
	SIGN_IDENTITY="$(SIGN_IDENTITY)" bash scripts/package_dmg.sh dist/Toki.app

run:
	@test -d dist/Toki.app || $(MAKE) app
	open dist/Toki.app

collector:
	CGO_ENABLED=1 go build -trimpath -o bin/TokiCollector ./cmd/toki-collector

scan: collector
	./bin/TokiCollector scan

# Explicitly destructive. See docs/ARCHITECTURE.md before running.
rebuild: collector
	./bin/TokiCollector rebuild

test: native-test
	go test ./...

native-test:
	swift test --package-path Packages/TokiProxy --scratch-path "$(CURDIR)/bin/swift-tests"
	swift test --package-path Packages/TokiKit --scratch-path "$(CURDIR)/bin/TokiPackage"

xcode-test:
	$(DEBUG_BUILD) test

smoke test-native native-smoke:
	$(DEBUG_BUILD) build
	mkdir -p bin/native-preview
	TOKI_SAMPLE=1 TOKI_RENDER_DIR="$(CURDIR)/bin/native-preview" "$(PREVIEW_CONTENTS)/MacOS/Toki Preview" --smoke
	bash scripts/check_collector.sh "$(PREVIEW_CONTENTS)/Helpers/TokiCollector" "$(PREVIEW_CONTENTS)/MacOS/Toki Preview"

fmt: go-fmt swift-fmt

go-fmt:
	gofmt -w $$(find cmd internal -name '*.go')

swift-fmt:
	$(SWIFT_FORMAT) format --in-place --recursive --parallel --configuration .swift-format $(SWIFT_SOURCES)

# --strict turns every formatting/rule warning into a failing exit status.
swift-lint:
	$(SWIFT_FORMAT) lint --strict --recursive --parallel --configuration .swift-format $(SWIFT_SOURCES)

l10n-check:
	python3 scripts/check_l10n.py

lint: swift-lint l10n-check
	@unformatted="$$(gofmt -l cmd internal)"; if [ -n "$$unformatted" ]; then echo "Unformatted Go files:"; echo "$$unformatted"; exit 1; fi
