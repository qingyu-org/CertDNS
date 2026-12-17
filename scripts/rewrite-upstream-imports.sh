#!/usr/bin/env bash
# Rewrite upstream Certimate module imports to this fork's module path.
# Run after `git rebase upstream/main` so newly added upstream files build.
set -euo pipefail

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

from="github.com/certimate-go/certimate"
to="qingyu-certdns"

files="$(git grep -l "$from" -- '*.go' || true)"
if [[ -z "$files" ]]; then
  echo "no upstream imports to rewrite"
  exit 0
fi

while IFS= read -r file; do
  sed -i 's#github\.com/certimate-go/certimate#qingyu-certdns#g' "$file"
done <<< "$files"

# go.mod module path is maintained manually; make sure it stays renamed.
sed -i '1s#^module github.com/certimate-go/certimate$#module qingyu-certdns#' go.mod

echo "rewrote upstream imports to ${to}"
