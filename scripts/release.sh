#!/bin/sh
# Build on a trusted maintainer machine. No network or Go needed on the target.
set -eu
mkdir -p dist
for platform in ${*:-darwin-arm64 darwin-amd64 linux-amd64 linux-arm64 windows-amd64 windows-arm64}; do
  case "$platform" in
    darwin-arm64|darwin-amd64|linux-amd64|linux-arm64) bin=drone-mcp ;;
    windows-amd64|windows-arm64) bin=drone-mcp.exe ;;
    *) echo "Unsupported platform: $platform" >&2; exit 1 ;;
  esac
  name="drone-mcp-$platform"
  mkdir -p "dist/$name"
  CGO_ENABLED=0 GOOS="${platform%-*}" GOARCH="${platform#*-}" go build -trimpath -buildvcs=false -ldflags='-s -w' -o "dist/$name/$bin" .
  cp AGENTS.md README.md THIRD_PARTY_NOTICES.txt "dist/$name/"
  (
    cd dist
    if [ "$bin" = drone-mcp.exe ]; then
      archive="$name.zip"
      zip -q -FS "$archive" "$name/AGENTS.md" "$name/README.md" "$name/THIRD_PARTY_NOTICES.txt" "$name/$bin"
    else
      archive="$name.tar.gz"
      COPYFILE_DISABLE=1 tar -czf "$archive" "$name/AGENTS.md" "$name/README.md" "$name/THIRD_PARTY_NOTICES.txt" "$name/$bin"
    fi
    shasum -a 256 "$archive" > "$archive.sha256"
  )
done
