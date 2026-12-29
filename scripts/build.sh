#!/bin/bash
# Builds a single platform via Docker and extracts the binaries. macOS builds natively, on a Mac:
# the menu bar icon needs Apple's SDK.
# Usage: scripts/build.sh <platform> <version>
# Platforms: linuxamd64 | linuxarm64 | windows | macos

set -e

PLATFORM=$1
VERSION=$2

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

if [ -z "$PLATFORM" ]; then
    echo -e "${RED}Usage: $0 <platform> <version>${NC}" >&2
    exit 1
fi

case "$PLATFORM" in
    linuxamd64)
        DOCKERFILE=docker/Dockerfile.build.amd64
        BUILD_DIR=build/linux-amd64
        DOCKER_IMAGE=aad-build-amd64
        CONTAINER=aad-temp-amd64
        ;;
    linuxarm64)
        DOCKERFILE=docker/Dockerfile.build.arm64
        BUILD_DIR=build/linux-arm64
        DOCKER_IMAGE=aad-build-arm64
        CONTAINER=aad-temp-arm64
        ;;
    windows)
        DOCKERFILE=docker/Dockerfile.build.windows
        BUILD_DIR=build/windows-amd64
        DOCKER_IMAGE=aad-build-windows
        CONTAINER=aad-temp-windows
        ;;
    macos)
        BUILD_DIR=build/macos-universal
        ;;
    *)
        echo -e "${RED}Unknown platform: $PLATFORM${NC}" >&2
        echo -e "${YELLOW}Valid platforms: linuxamd64 linuxarm64 windows macos${NC}" >&2
        exit 1
        ;;
esac

if [ "$PLATFORM" = "macos" ]; then
    if [ "$(uname -s)" != "Darwin" ]; then
        echo -e "${RED}Error: the macOS build only runs on macOS${NC}" >&2
        exit 1
    fi
elif ! command -v docker >/dev/null 2>&1; then
    echo -e "${RED}Error: Docker is not installed or not in PATH${NC}" >&2
    exit 1
fi

mkdir -p "$BUILD_DIR"

# The Dockerfiles embed src/internal/frontend/dist; CI builds it in its own step.
if [ -z "$CI" ] && [ -z "$GITHUB_ACTIONS" ]; then
    echo -e "${YELLOW}Building frontend...${NC}"
    (cd src/internal/frontend && bun install --frozen-lockfile && bun run build)
fi

_has_buildx() {
    docker buildx version >/dev/null 2>&1
}

_build_with_buildx() {
    echo -e "${YELLOW}Using docker buildx...${NC}"
    local extra_flags=()
    [ "$PLATFORM" = "linuxarm64" ] && extra_flags+=(--platform linux/arm64)
    docker buildx build \
        "${extra_flags[@]}" \
        --load \
        -f "$DOCKERFILE" \
        --build-arg VERSION="$VERSION" \
        -t "$DOCKER_IMAGE" \
        . || exit 1
}

_build_classic() {
    echo -e "${YELLOW}Using docker build (faster for local builds)...${NC}"
    docker build -f "$DOCKERFILE" --build-arg VERSION="$VERSION" -t "$DOCKER_IMAGE" .
}

_extract_binaries() {
    echo -e "${YELLOW}Extracting binaries...${NC}"
    docker rm -f "$CONTAINER" 2>/dev/null || true
    docker create --name "$CONTAINER" "$DOCKER_IMAGE"
    docker cp "$CONTAINER":/output/. "$BUILD_DIR"/
    docker rm "$CONTAINER"
}

_generate_checksums() {
    cd "$BUILD_DIR"
    if [ "$PLATFORM" = "windows" ]; then
        sha256sum autoanimedownloader-daemon.exe > autoanimedownloader-daemon.exe.sha256 2>/dev/null || true
        sha256sum autoanimedownloader.exe > autoanimedownloader.exe.sha256 2>/dev/null || true
    else
        sha256sum autoanimedownloader-daemon > autoanimedownloader-daemon.sha256 2>/dev/null || true
        sha256sum autoanimedownloader > autoanimedownloader.sha256 2>/dev/null || true
    fi
    cd - > /dev/null
}

# One universal binary (Apple Silicon + Intel), so there is a single download.
_build_macos() {
    # The oldest macOS that Go 1.27 supports; without it, clang targets the build machine's version.
    export MACOSX_DEPLOYMENT_TARGET=13.0
    local ldflags="-w -s -X AutoAnimeDownloader/src/internal/version.Version=$VERSION"
    local tmp binary package arch
    tmp=$(mktemp -d)
    for binary in autoanimedownloader-daemon:daemon autoanimedownloader:cli; do
        package=${binary#*:}
        binary=${binary%%:*}
        for arch in arm64:arm64 amd64:x86_64; do
            echo -e "${YELLOW}Building $binary (${arch%%:*})...${NC}"
            CGO_ENABLED=1 GOOS=darwin GOARCH=${arch%%:*} CC="clang -arch ${arch#*:}" \
                go build -trimpath -ldflags="$ldflags" -o "$tmp/$binary-${arch%%:*}" "./src/cmd/$package"
        done
        lipo -create -output "$BUILD_DIR/$binary" "$tmp/$binary-arm64" "$tmp/$binary-amd64"
        # Apple Silicon refuses unsigned code. Ad hoc: no Apple developer account involved.
        codesign --force --sign - "$BUILD_DIR/$binary"
    done
    rm -rf "$tmp"
}

if [ "$PLATFORM" = "macos" ]; then
    _build_macos
    _generate_checksums
    echo -e "${GREEN}✓ $PLATFORM build complete: $BUILD_DIR${NC}"
    exit 0
fi

# CI/CD always uses buildx; ARM64 requires it; everything else prefers classic locally
if [ -n "$CI" ] || [ -n "$GITHUB_ACTIONS" ]; then
    if _has_buildx; then
        echo -e "${YELLOW}CI/CD detected — using buildx...${NC}"
        _build_with_buildx
    else
        _build_classic
    fi
elif [ "$PLATFORM" = "linuxarm64" ]; then
    if _has_buildx; then
        _build_with_buildx
    else
        echo -e "${RED}Error: docker buildx is required for ARM64 builds${NC}" >&2
        echo -e "${YELLOW}Install the plugin via your package manager (Arch: pacman -S docker-buildx qemu-user-static qemu-user-static-binfmt)${NC}" >&2
        exit 1
    fi
else
    _build_classic
fi

_extract_binaries
_generate_checksums

echo -e "${GREEN}✓ $PLATFORM build complete: $BUILD_DIR${NC}"
