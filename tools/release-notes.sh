#!/bin/sh
# Checks that everything is ready for a release and prints its notes.
#
#     sh tools/release-notes.sh vX.Y.Z <account>/<name>
#
# It needs mcp.wasm and mcp.wasm.sha256 of this version in the root of the repository.
set -eu
cd "$(dirname -- "$0")/.."
tag=${1:?the tag} repository=${2:?the repository}
fail() { echo "release: $*" >&2; exit 1; }
echo "$tag" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' || fail "$tag is not vX.Y.Z"
version=${tag#v}
[ "$(cat REPOSITORY)" = "$repository" ] || fail "REPOSITORY says $(cat REPOSITORY), this is $repository: run tools/set-repository.sh"
sh tools/set-repository.sh --check >&2 || fail "a file names another repository"
grep -qxF "	version = \"$version\"" guest/mcp.go || fail "guest/mcp.go does not declare version $version"
shasum -a 256 --check mcp.wasm.sha256 >&2 || fail "mcp.wasm does not match mcp.wasm.sha256"
section=$(awk -v head="## [$version]" 'index($0, head) == 1 {on = 1; next} on && (/^## \[/ || /^\[[^]]+\]: /) {exit} on' CHANGELOG.md)
[ -n "$(printf %s "$section" | tr -d '[:space:]')" ] || fail "CHANGELOG.md has no section for $version"
grep -qxE "## \[$version\] - [0-9]{4}-[0-9]{2}-[0-9]{2}" CHANGELOG.md || fail "the section for $version in CHANGELOG.md has no date"
sum=$(cut -d' ' -f1 mcp.wasm.sha256)
cat <<NOTES
$section

---

Needs Streamline 4.2.0 or newer. SHA-256 of \`mcp.wasm\`: \`$sum\`

Under \`extensions\` in Streamline's configuration file:

\`\`\`yaml
  - name: mcp
    source: https://github.com/$repository/releases/download/$tag/mcp.wasm
    sha256: $sum
    enabled: true
    hosts: ["127.0.0.1:8080"]              # Streamline's own port
    settings: {api: "127.0.0.1:8080"}      # the same
\`\`\`

When you update, replace \`source\` and \`sha256\` only, and restart Streamline. The
[quick start](https://github.com/$repository/blob/$tag/README.md#quick-start) has the rest.
NOTES
