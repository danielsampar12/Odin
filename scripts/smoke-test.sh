#!/usr/bin/env bash
# First-run smoke test: builds odin, then runs the user-facing flow in an empty HOME with a PATH that
# has no Ollama or OpenCode, the way a new user's machine looks before installing them.
# Usage: scripts/smoke-test.sh (needs Go and git; honours TMPDIR)
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd "$repo" && go build -o "$work/bin/odin" ./cmd/odin)

export HOME="$work/home" PATH="$work/bin:/usr/bin:/bin:/usr/sbin:/sbin"
mkdir -p "$HOME"

fail() { echo "FAIL: $*" >&2; exit 1; }
run() { out=$(odin "$@" 2>&1) || fail "odin $* exited non-zero: $out"; }
expect_failure() { if out=$(odin "$@" 2>&1); then fail "odin $* should have failed: $out"; fi; }
contains() { grep -qF -- "$1" <<<"$out" || fail "output is missing '$1': $out"; }

run version
contains "odin v"
run doctor
contains "Odin doctor"
contains "Run \`odin setup --dry-run\` to see how to install what is missing"
(cd "$HOME" && ! odin init >/dev/null 2>&1) || fail "init should refuse the home directory"
run setup --dry-run
contains "No changes were made"
[ ! -e "$HOME/.odin" ] || fail "setup --dry-run wrote $HOME/.odin"
run model recommend
contains "Recommended coding model:"
run companion list
contains "* baldur"
contains "tyr"
run companion show tyr
contains '"edit": "deny"'
expect_failure companion show freya

project="$work/project"
mkdir -p "$project" && cd "$project" && git init -q
run init
contains "Created"
contains "Add this line to .gitignore: .odin/generated/"
files=(.odin/config.toml .odin/rules.md)
for f in "${files[@]}"; do [ -f "$f" ] || fail "init did not create $f"; done
[ ! -e AGENTS.md ] || fail "init created AGENTS.md without --agents-md"
grep -q 'provider = "none"' .odin/config.toml || fail "memory should default to none"
! grep -q '^\[model\]' .odin/config.toml || fail "the project config should not hold the machine-specific model"
before=$(cat "${files[@]}" | cksum)
run init
contains "already exists"
[ "$before" = "$(cat "${files[@]}" | cksum)" ] || fail "a second init changed project files"
run init --agents-md
[ -f AGENTS.md ] || fail "init --agents-md did not create AGENTS.md"

run opencode generate
contains "Created"
grep -q '".odin/rules.md"' .odin/generated/opencode.jsonc || fail "generated config does not load .odin/rules.md"
grep -qE '"model": "ollama/.+-ctx(16|32|64)k"' .odin/generated/opencode.jsonc || fail "generated config does not use a context model"
grep -q '"default_agent": "baldur"' .odin/generated/opencode.jsonc || fail "generated config does not start on the default companion"
run opencode generate
contains "Kept existing"
run opencode status
contains "(up to date)"
echo '.odin/generated/' > .gitignore
run opencode generate
! grep -qF ".gitignore:" <<<"$out" || fail "generate still suggests a .gitignore line that is already there"

for args in "start" "start --exec"; do
  expect_failure $args
  contains "OpenCode is not installed"
  contains "cannot launch OpenCode"
done
# OpenCode 2.x has the same command name but would not pick up Odin's config, so no command may accept it.
printf '#!/bin/sh\necho 2.7.0\n' > "$work/bin/opencode" && chmod +x "$work/bin/opencode"
for args in "doctor" "setup --dry-run"; do
  run $args
  contains '"2.7.0", but Odin needs OpenCode 1.x'
done
for args in "start" "start --exec"; do
  expect_failure $args
  contains '"2.7.0", but Odin needs OpenCode 1.x'
done
printf '#!/bin/sh\necho 1.19.4\n' > "$work/bin/opencode"
run setup --dry-run
contains "OpenCode is already installed"
rm "$work/bin/opencode"

generated=.odin/generated/opencode.jsonc
sed 's/"output": /"output": 1/' $generated > edited && mv edited $generated # BSD and GNU sed disagree on -i
run opencode status
contains "(edited by hand)"
expect_failure opencode generate
contains "refusing to overwrite"
run opencode generate --force
echo '{}' > .odin/generated/opencode.jsonc
expect_failure opencode generate
contains "refusing to overwrite"

printf '[model\n' > .odin/config.toml
expect_failure opencode generate
contains ".odin/config.toml"

echo "smoke test passed"
