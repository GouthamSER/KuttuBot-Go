#!/usr/bin/env bash
# Finds the newest gotd/td that compiles with the pinned gotgproto, then pins it in go.mod.
# Run once locally (needs internet), then commit go.mod + go.sum.
set -u
GP=${GP:-v1.0.0-beta22}
go get github.com/celestix/gotgproto@"$GP" || exit 1
vers=$(go list -m -versions github.com/gotd/td | tr ' ' '\n' | grep '^v0\.' | sort -t. -k2,2nr -k3,3nr | head -${MAX:-40})
for v in $vers; do
  echo "== try gotd/td $v"
  go get github.com/gotd/td@"$v" >/dev/null 2>&1 || continue
  if go build github.com/celestix/gotgproto/... >/dev/null 2>&1; then
    echo "OK: gotd/td $v works with gotgproto $GP"
    go mod tidy && exit 0
  fi
done
echo "no working gotd/td found in the last ${MAX:-40} versions"; exit 1
