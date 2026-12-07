#!/usr/bin/env bash
# Pins gotgproto + the exact gotd/td it was built against (beta22 -> td v0.132.0), then go mod tidy.
# Used by the GitHub Action and the Dockerfile when go.sum is missing.
set -eu
GP=${GP:-v1.0.0-beta22}
TD=${TD:-v0.132.0}
go get github.com/celestix/gotgproto@"$GP" github.com/gotd/td@"$TD"
go mod tidy
go list -m github.com/gotd/td
