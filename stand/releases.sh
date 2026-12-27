#!/bin/sh
# Runs stand/test.py against released versions of Streamline as well as the newest source.
# People run releases, and the source is ahead of them: a field or an address that only the
# source has passes every test there and fails for everybody else.
#
#     sh stand/releases.sh <streamline checkout> [<tag or commit> ...]
#
# Without tags: the oldest version that is supported, the newest release, and what is checked out.
# Servers are built once per commit and kept in STAND_BUILDS (default: a folder in the system's
# temporary directory). STAND_ONLY="replace playback" runs only those scenarios. The other
# settings are those of test.py.
set -eu
oldest=v4.2.0
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
checkout=${1:?the Streamline checkout}
shift
[ $# -gt 0 ] || set -- "$oldest" "$(git -C "$checkout" tag -l 'v[0-9]*' --sort=-v:refname | grep -v -- - | head -n 1)" HEAD
builds=${STAND_BUILDS:-${TMPDIR:-/tmp}/streamline-stand}
bad= done=
for ref; do
	commit=$(git -C "$checkout" rev-parse --verify "$ref^{commit}")
	case $done in *"$commit"*) continue ;; esac
	done="$done $commit"
	server=$builds/$commit
	[ -x "$server" ] || python3 -I "$here/build-server.py" "$checkout" "$server" "$commit"
	echo "=== Streamline $ref ($commit)"
	# shellcheck disable=SC2086
	STAND_SERVER=$server python3 -I "$here/test.py" ${STAND_ONLY:-} || bad="$bad $ref"
done
[ -z "$bad" ] || { echo "FAILED against:$bad"; exit 1; }
echo "passed against: $*"
