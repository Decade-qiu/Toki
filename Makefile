export SDKROOT ?= $(shell xcrun --sdk macosx --show-sdk-path)
export MACOSX_DEPLOYMENT_TARGET ?= 13.0

.PHONY: app build test run scan rebuild fmt test-native

# cgo is required: the scan cache is SQLite and the menu bar is Cocoa.
build:
	bash scripts/build_native.sh

app:
	bash scripts/build_app.sh

test:
	cd proxy && swift test --scratch-path ../bin/swift-tests
	go test ./...
	cd ui/assets && node --test app.test.mjs legacy.test.mjs

run:
	./bin/decade

scan:
	./bin/decade scan

# Discards stored history and rewrites it from this scan alone. Use after a
# parser or price-table fix; see docs/DATA_FORMAT.md.
rebuild:
	./bin/decade rebuild

fmt:
	gofmt -w $$(find . -name '*.go')

# Requires a logged-in desktop session. Build the Swift object before linking.
test-native: build
	bash scripts/check_menubar.sh
	bash scripts/check_gemini.sh
