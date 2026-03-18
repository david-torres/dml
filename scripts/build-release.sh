#!/usr/bin/env sh

set -eu

VERSION="${1:-dev}"
OUTPUT_DIR="${OUTPUT_DIR:-dist}"
PROJECT_NAME="dml"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || printf 'unknown')}"
BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}"

mkdir -p "${OUTPUT_DIR}"
rm -rf "${OUTPUT_DIR:?}/${PROJECT_NAME}_${VERSION}"_linux_*

build_archive() {
	arch="$1"
	stage="${OUTPUT_DIR}/${PROJECT_NAME}_${VERSION}_linux_${arch}"
	archive="${stage}.tar.gz"

	mkdir -p "${stage}"
	GOOS=linux GOARCH="${arch}" go build -trimpath -ldflags "${LDFLAGS}" -o "${stage}/dml" ./cmd/dml
	cp README.md "${stage}/README.md"
	cp LICENSE "${stage}/LICENSE"

	tar -C "${OUTPUT_DIR}" -czf "${archive}" "$(basename "${stage}")"
	sha256sum "${archive}" > "${archive}.sha256"
}

build_archive amd64
build_archive arm64
