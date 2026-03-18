PREFIX ?= /usr/local
DESTDIR ?=
BINDIR ?= $(DESTDIR)$(PREFIX)/bin
VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || printf 'unknown')
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)

.PHONY: build test fmt install dist

build:
	mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/dml ./cmd/dml

test:
	go test ./...

fmt:
	go fmt ./...

install: build
	install -Dm755 bin/dml $(BINDIR)/dml

dist:
	./scripts/build-release.sh $(VERSION)
