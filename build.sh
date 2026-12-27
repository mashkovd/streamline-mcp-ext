#!/bin/sh
# Builds mcp.wasm next to this script, or at the path given.
#
# The same source gives the same bytes on every machine and in every folder: the Go version is
# the one in guest/go.mod, and neither paths nor git's state get into the file.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
out=${1:-"$here/mcp.wasm"}
case $out in /*) ;; *) out=$PWD/$out ;; esac
cd "$here/guest"
GOTOOLCHAIN=${GOTOOLCHAIN:-go$(sed -n 's/^go //p' go.mod)}
export GOTOOLCHAIN GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 GOFLAGS= GOWASM= GOEXPERIMENT= GOWORK=off
go build -mod=readonly -trimpath -buildvcs=false -buildmode=c-shared -ldflags='-s -w' -o "$out" .
ls -l "$out"
