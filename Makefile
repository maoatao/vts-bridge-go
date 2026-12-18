SHELL := /bin/bash
VERSION ?= 1.1.1
GO ?= go

.PHONY: test race run build windows macapp clean

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

run:
	$(GO) run -tags production .

build:
	$(GO) build -trimpath -tags production \
		-ldflags="-s -w -X main.version=$(VERSION)" -o VTubeStudioBridge .

windows:
	VERSION=$(VERSION) ./scripts/build-windows.sh

macapp:
	./scripts/build-macos-app.sh
	open "dist/macos/VTube Studio Bridge.app"

clean:
	rm -rf dist VTubeStudioBridge
