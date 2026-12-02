.PHONY: dev build test release release-dry hooks

dev:
	wails dev

build:
	wails build -platform windows/amd64

test:
	go test ./...
	node --test frontend/core.test.cjs

# Version aus Conventional Commits, Tag, Push, Freigabe, Warten auf das Release
release:
	go run ./cmd/release

release-dry:
	go run ./cmd/release -dry

# prüft Commit-Nachrichten auf das Conventional-Commit-Format
hooks:
	git config core.hooksPath .githooks
