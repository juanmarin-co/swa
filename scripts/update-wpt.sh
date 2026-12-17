#!/usr/bin/env bash
# Copy only the upstream files used by SWA, without running WPT tooling.
set -euo pipefail
cd "$(dirname "$0")/.."

dest=test/testdata/wpt
revision=${1:-$(<test/testdata/wpt-revision)}
[[ $revision =~ ^[0-9a-f]{40}$ ]] || { echo 'Expected a full WPT commit SHA' >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q "$tmp"
git -C "$tmp" remote add origin https://github.com/web-platform-tests/wpt.git
git -C "$tmp" fetch -q --depth=1 --filter=blob:none origin "$revision"
mkdir "$tmp/files"
git -C "$tmp" --work-tree="$tmp/files" -c core.autocrlf=false checkout -q FETCH_HEAD -- \
  LICENSE.md resources/testharness.js \
  'webidl/ecmascript-binding/es-exceptions/DOMException-*.any.js'
rm -rf "$dest"
mv "$tmp/files" "$dest"
printf '%s\n' "$revision" > test/testdata/wpt-revision
