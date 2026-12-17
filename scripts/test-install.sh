#!/bin/sh
# Run from the checkout root. Keep the toolchain cache, isolate all user settings.
set -eu
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export HOME="$root/test home" CODEX_HOME="$root/codex home"
mkdir -p "$HOME" "$CODEX_HOME"
export PATH="$(dirname "$(command -v codex)"):/usr/bin:/bin"
sh install.sh
exe="$HOME/.drone-mcp/bin/drone-mcp"
skill="$CODEX_HOME/skills/drone/SKILL.md"
test -x "$exe"
cmp "$skill" skills/drone/SKILL.md
printf 'test-only' | "$exe" configure https://example.invalid
cp "$HOME/.drone-mcp/config.yaml" "$root/config.before"
printf 'old skill' > "$skill"
sh install.sh
cmp "$HOME/.drone-mcp/config.yaml" "$root/config.before"
cmp "$skill" skills/drone/SKILL.md
(cd "$root" && codex mcp get drone && "$exe" </dev/null)
codex mcp remove drone
codex mcp add drone -- other-drone
if sh install.sh; then exit 1; fi
codex mcp get drone | grep -F 'other-drone'
echo 'Install checks passed'
