#!/bin/sh
set -eu
cd "$(dirname "$0")"
case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo '仅内置 macOS 和 Linux 安装包' >&2; exit 1 ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  amd64|x86_64) arch=amd64 ;;
  *) echo '仅内置 arm64 和 amd64 安装包' >&2; exit 1 ;;
esac
name="drone-mcp-$os-$arch"
version=$(cat VERSION)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if [ -f "dist/$name.tar.gz" ]; then
  cd dist
else
  base="https://github.com/kenSevLeb/drone-codex-mcp/releases/download/$version"
  cd "$tmp"
  for file in "$name.tar.gz" "$name.tar.gz.sha256"; do
    curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 -o "$file" "$base/$file"
  done
fi
if command -v sha256sum >/dev/null; then
  sha256sum -c "$name.tar.gz.sha256"
else
  shasum -a 256 -c "$name.tar.gz.sha256"
fi
tar -xzf "$name.tar.gz" -C "$tmp" "$name/drone-mcp"
"$tmp/$name/drone-mcp" install
