#!/usr/bin/env bash
# Run the same checks locally and in GitHub Actions without rewriting files.
set -euo pipefail
cd "$(dirname "$0")/.."

unformatted=$(gofmt -l .)
if [[ -n $unformatted ]]; then
  printf 'Run gofmt on these files:\n%s\n' "$unformatted" >&2
  exit 1
fi

go mod tidy -diff

find internal pkg -type f -name '*_test.go' -print0 | while IFS= read -r -d '' test; do
  source=${test%_test.go}.go
  if [[ ! -f $source ]]; then
    printf '%s has no matching production file %s\n' "$test" "$source" >&2
    exit 1
  fi
done

module=$(go list -m)
go list -f '{{range .Imports}}{{$.ImportPath}} {{.}}{{"\n"}}{{end}}' ./internal/... |
  while read -r package dependency; do
    if [[ $dependency == "$module"/pkg/* ]]; then
      printf '%s imports %s; pass this dependency into the internal package instead\n' "$package" "$dependency" >&2
      exit 1
    fi
  done

go fix -diff ./...
go vet ./...
go test ./...
