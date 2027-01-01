#!/bin/bash
# Build release binaries for all platforms
# Usage: ./scripts/build-release.sh

set -e

echo "🚀 Building quartz-go releases..."

# Create output directory
mkdir -p releases

# Define platforms to build
PLATFORMS=(
    "linux:amd64"
    "linux:arm64"
    "darwin:amd64"
    "darwin:arm64"
    "windows:amd64"
)

# Build each platform
for PLATFORM in "${PLATFORMS[@]}"; do
    IFS=':' read -r GOOS GOARCH <<< "$PLATFORM"
    
    BINARY_NAME="quartz-go_${GOOS}_${GOARCH}"
    if [ "$GOOS" = "windows" ]; then
        BINARY_NAME="${BINARY_NAME}.exe"
    fi
    
    echo "Building for ${GOOS}/${GOARCH}..."
    
    CGO_ENABLED=1 \
    GOOS=$GOOS GOARCH=$GOARCH \
    go build -o "releases/${BINARY_NAME}" -ldflags="-s -w" ./cmd/qg
    
    # Verify the binary
    file "releases/${BINARY_NAME}"
done

echo ""
echo "✅ All builds completed!"
echo ""
echo "Release files:"
ls -lh releases/

echo ""
echo "📦 To create a release archive:"
echo "   tar -czf quartz-go-$(git describe --tags).tar.gz releases/"
echo "   sha256sum quartz-go-*.tar.gz > checksums.txt"

echo ""
echo "🎯 Next steps:"
echo "   1. Tag your version: git tag v1.0.0 && git push origin v1.0.0"
echo "   2. Push to trigger GitHub Actions release workflow"
echo "   3. Or use the released binaries from releases/ folder"
