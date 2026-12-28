#!/bin/sh
# Tells whether only texts changed since a commit, so that CI can leave out the long tests.
#
#     sh tools/only-texts.sh <commit>
#
# Prints "true" or "false", and on stderr the reason. A file counts as text only if it is listed here,
# so a new kind of file is tested until somebody adds it. What the build or the stand reads does not belong here.
set -eu
cd "$(dirname -- "$0")/.."
base=$(git rev-parse --verify --end-of-options "${1:?the commit to compare with}^{commit}")
guide=docs/wiki/MCP.md
# The stand starts Streamline with the examples of the guide (GUIDE in stand/test.py), so these are code.
# shellcheck disable=SC2016
examples() { git show "$1:$guide" | sed -n '/```yaml$/,/```/p'; }
# With --no-renames a file that moves counts at both places.
changed=$(git diff --name-only --no-renames "$base" HEAD)
[ -n "$changed" ] || { echo "nothing changed" >&2; echo false; exit; }
code=$(echo "$changed" | while IFS= read -r f; do
	case $f in
	"$guide")
		old=$(examples "$base") && new=$(examples HEAD) && [ "$old" = "$new" ] || echo "$f (its examples)"
		;;
	README.md | CHANGELOG.md | CONTRIBUTING.md | SECURITY.md) ;;
	docs/*.md | docs/pictures/*.webp | openspec/*.md) ;;
	.github/ISSUE_TEMPLATE/*.yml | .github/pull_request_template.md) ;;
	*) echo "$f" ;;
	esac
done)
if [ -n "$code" ]; then
	echo "more than texts:" >&2
	echo "$code" >&2
	echo false
else
	echo "only texts:" >&2
	echo "$changed" >&2
	echo true
fi
