#!/bin/sh
# Builds mcp.wasm twice, in two folders and with two build caches, and fails unless both files are
# the same. The result goes to the root of the repository, with its checksum beside it.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
for at in one "two/a longer path"; do
	mkdir -p "$tmp/$at"
	cp -R "$here/build.sh" "$here/guest" "$tmp/$at/"
	GOCACHE="$tmp/cache-${at%%/*}" sh "$tmp/$at/build.sh" >/dev/null
done
cmp "$tmp/one/mcp.wasm" "$tmp/two/a longer path/mcp.wasm"
cp "$tmp/one/mcp.wasm" "$here/mcp.wasm"
cd "$here"
shasum -a 256 mcp.wasm | tee mcp.wasm.sha256
