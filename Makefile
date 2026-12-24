.PHONY: app build setup runtime extension run run-voice update service-install service-remove service-status web-check harness-check check fmt test vet help

VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
GO_TEST_PARALLELISM ?= 2
WEB_TEST_CONCURRENCY ?= 2
export VERSION COMMIT BUILD_DATE

build: setup runtime extension
	@node --check web/main.mjs

setup: app-host/node_modules/.package-lock.json web/node_modules/.package-lock.json

app-host/node_modules/.package-lock.json: app-host/package.json app-host/package-lock.json
	npm ci --prefix app-host
	@touch $@

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	npm ci --prefix web
	@touch $@

runtime:
	node scripts/build-runtime.mjs

# The browser extension's own copy of the noid.
extension: setup
	node web/build.mjs extension

run: build
	node web/main.mjs

# A Mac app to double-click, in dist/ (docs/MAC-APP.md).
app: build
	node scripts/build-app.mjs

# Fast-forward this checkout, rebuild, and restart the background service.
update:
	node scripts/update.mjs

# Keep Bag of Noids running in the background while you are signed in.
service-install: build
	node web/service.mjs install

service-remove:
	node web/service.mjs remove

service-status:
	node web/service.mjs status

ifeq ($(shell uname -s),Darwin)
NOTIFICATION_APP := runtime/NoidsNotifications.app
NOTIFICATION_EXECUTABLE := $(NOTIFICATION_APP)/Contents/MacOS/noids-notifications
build: $(NOTIFICATION_EXECUTABLE)

$(NOTIFICATION_EXECUTABLE): native/notifications/main.swift native/notifications/Info.plist
	@mkdir -p "$(dir $@)"
	@cp native/notifications/Info.plist "$(dir $@)../Info.plist"
	xcrun swiftc -O -target "$$(uname -m)-apple-macosx13.0" native/notifications/main.swift -o "$@"
	@codesign --force --sign - "$(NOTIFICATION_APP)"

VOICE_APP := runtime/NoidsVoice.app
VOICE_EXECUTABLE := $(VOICE_APP)/Contents/MacOS/noids-voice-popup

$(VOICE_EXECUTABLE): native/voice-popup/main.swift native/voice-popup/Info.plist
	@mkdir -p "$(dir $@)"
	@cp native/voice-popup/Info.plist "$(dir $@)../Info.plist"
	xcrun swiftc -O -target "$$(uname -m)-apple-macosx13.0" native/voice-popup/main.swift -o "$@"
	@codesign --force --sign - "$(VOICE_APP)"

# On-device transcription through macOS 26's SpeechAnalyzer. An older SDK
# cannot build it; Noids then simply does not offer Apple on-device dictation.
APPLE_SPEECH_EXECUTABLE := runtime/noids-apple-speech
build: $(APPLE_SPEECH_EXECUTABLE)

$(APPLE_SPEECH_EXECUTABLE): native/apple-speech/main.swift
	@mkdir -p "$(dir $@)"
	@xcrun swiftc -O -parse-as-library -target "$$(uname -m)-apple-macosx26.0" native/apple-speech/main.swift -o "$@" \
		&& codesign --force --sign - "$@" \
		|| printf '%s\n' 'Skipped Apple on-device transcription: it needs the macOS 26 SDK.'

# On-device Parakeet through FluidAudio, pinned in native/parakeet/Package.resolved.
# Apple silicon only; elsewhere Noids simply does not offer Parakeet.
PARAKEET_EXECUTABLE := runtime/noids-parakeet
ifeq ($(shell uname -m),arm64)
build: $(PARAKEET_EXECUTABLE)
endif

$(PARAKEET_EXECUTABLE): native/parakeet/Package.swift native/parakeet/Package.resolved native/parakeet/Sources/noids-parakeet/main.swift
	@mkdir -p "$(dir $@)"
	@swift build -c release --package-path native/parakeet \
		&& cp native/parakeet/.build/release/noids-parakeet "$@" \
		&& codesign --force --sign - "$@" \
		|| printf '%s\n' 'Skipped Parakeet: its Swift package did not build.'

run-voice: build $(VOICE_EXECUTABLE)
	node web/main.mjs --voice-popup
else
run-voice:
	@printf '%s\n' 'The global voice popup currently requires macOS. Browser voice is available via make run.'
	@exit 1
endif

web-check: build
	node --test --test-concurrency=$(WEB_TEST_CONCURRENCY) web/tests/*.test.mjs

harness-check: build
	GOGC=$${GOGC:-30} GOMEMLIMIT=$${GOMEMLIMIT:-512MiB} go test -race -p 1 ./internal/agent ./internal/orchestrator ./internal/actionlog ./internal/workapp ./internal/workrun ./internal/mcp ./internal/sandbox ./internal/terminal ./internal/memorysynthesis ./internal/model/openai ./internal/model/providerhttp
	node --test --test-concurrency=$(WEB_TEST_CONCURRENCY) web/tests/harness-recovery.test.mjs web/tests/work-journeys.test.mjs web/tests/steering.test.mjs web/tests/continuity.test.mjs web/tests/review-queue-server.test.mjs web/tests/filesystem-access.test.mjs web/tests/memory-synthesis.test.mjs

check: build test vet
	node --test --test-concurrency=$(WEB_TEST_CONCURRENCY) web/tests/*.test.mjs
	BAG_OF_NOIDS_INDEPENDENCE_BINARY="$(CURDIR)/runtime/bag-of-noids-runtime$(if $(filter Windows_NT,$(OS)),.exe,)" npm test --prefix app-host
	node --test scripts/google-oauth-build.test.mjs
	node --test --test-concurrency=$(WEB_TEST_CONCURRENCY) scripts/assistant-eval/*.test.mjs

fmt:
	gofmt -w cmd internal

test:
	go test -p $(GO_TEST_PARALLELISM) ./...

vet:
	go vet -p $(GO_TEST_PARALLELISM) ./...

help:
	@printf '%s\n' \
	  'make run       Start the local browser app' \
	  'make run-voice Start the local app and global voice shortcut on macOS' \
	  'make build     Build the Go backend runtime and prepare browser dependencies' \
	  'make web-check Test the browser gateway with the Go runtime' \
	  'make harness-check Run harness race tests and gateway recovery scenarios' \
	  'make check     Build, test and vet the backend, host and browser app'
