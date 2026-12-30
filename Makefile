.DEFAULT_GOAL := build

GO ?= go
OUT ?= dist

.PHONY: help build windows linux macos release clean test

help:
	@echo make build   - Build for the current OS and architecture
	@echo make windows - Build Windows amd64 and arm64
	@echo make linux   - Build Linux amd64 and arm64
	@echo make macos   - Build macOS amd64 and arm64
	@echo make release - Build all six platform binaries
	@echo make test    - Run isolated password-manager and Telnet tests
	@echo make clean   - Remove generated binaries from OUT
	@echo Options: GO=go OUT=dist

build:
	$(GO) run ./scripts/build -out "$(OUT)" -target native

windows linux macos:
	$(GO) run ./scripts/build -out "$(OUT)" -target $@

release:
	$(GO) run ./scripts/build -out "$(OUT)" -target all

clean:
	$(GO) run ./scripts/build -out "$(OUT)" -clean

test:
	$(GO) test -mod=readonly ./utils/ftp -run "TestPersist|TestChangePasswd" -count=1 -timeout=60s
	cd utils/password-manager && $(GO) test -mod=readonly ./... -count=1 -timeout=150s
	$(GO) test -vet=off -mod=readonly ./cmd -run TestKC521BDefaultWebBinding -count=1 -timeout=90s
