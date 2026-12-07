#!/usr/bin/env bash
# Finds the newest gotd/td that compiles with gotgproto, pins it in go.mod, runs go mod tidy.
# Used by the GitHub Action and the Dockerfile when go.sum is missing.
set -u
GP=${GP:-v1.0.0-beta22}
go get github.com/celestix/gotgproto@"$GP" || exit 1
vers=$(go list -m -versions github.com/gotd/td | tr ' ' '\n' | grep '^v0\.' | sort -t. -k2,2nr -k3,3nr | head -"${MAX:-60}")
for v in $vers; do
  echo "== try gotd/td $v"
  go get github.com/gotd/td@"$v" >/dev/null 2>&1 || continue
  if go build github.com/celestix/gotgproto/... >/dev/null 2>&1; then
    echo "OK: gotd/td $v works with gotgproto $GP"
    go mod tidy && exit 0
  fi
done
echo "no working gotd/td found"; exit 1
