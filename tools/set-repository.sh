#!/bin/sh
# The file REPOSITORY says where this repository lives on GitHub. Everything that has to spell the
# address out (README, templates, SECURITY.md) follows it.
#
#     sh tools/set-repository.sh <account>/<name>   writes the new place everywhere
#     sh tools/set-repository.sh --check            fails when a file names another place
set -eu
cd "$(dirname -- "$0")/.."
now=$(cat REPOSITORY)
files='README.md SECURITY.md CONTRIBUTING.md .github/ISSUE_TEMPLATE/config.yml'
# The only other repositories that these files may name: Streamline with its family, and the format of the specs.
others='datahearth/streamline
streamline-hq/streamline-player
streamline-hq/streamline-player-ext
streamline-hq/streamline-opds-ext
streamline-hq/streamline-subsonic-ext
fission-ai/openspec'
# What stands between the host and the repository in the address of a badge.
badges='v/release|go-mod/go-version|license'
case ${1:?a repository or --check} in
--check)
	bad=0
	for f in $files; do
		# Every address counts, whatever its name is: a check for known names misses an unknown one.
		# A badge of a kind that is not listed above keeps its kind here, and so is reported.
		found=$({
			grep -oE 'github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+' "$f" | sed 's#^github\.com/##; s#\.git$##'
			grep -oE 'img\.shields\.io/github/[A-Za-z0-9_./-]+' "$f" | sed -E "s#^img\.shields\.io/github/(($badges)/)?##"
		} | sort -u)
		echo "$found" | grep -qxF "$now" || { echo "$f does not name $now"; bad=1; }
		wrong=$(echo "$found" | grep -vxF "$now" | grep -vixF "$others" || true)
		[ -z "$wrong" ] || { echo "$f names another repository:" "$wrong"; bad=1; }
	done
	exit $bad
	;;
*/*)
	echo "$1" | grep -qE '^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$' || { echo "not a repository: $1"; exit 1; }
	old=${now#*/} new=${1#*/}
	for f in $files; do
		# The name as the text of a link, the address, the badges, and the bare name where it is the title,
		# the head of a table or a folder.
		sed -E "s#\[$old\]\((https://github\.com/)$now\)#[$new](\1$1)#g; s#github\.com/$now#github.com/$1#g; s#(img\.shields\.io/github/($badges)/)$now#\1$1#g; s#^(\# |\| |cd )$old( \||\$)#\1$new\2#" "$f" >"$f.new" && cat "$f.new" >"$f" && rm "$f.new"
	done
	echo "$1" >REPOSITORY
	;;
*) echo "not a repository: $1"; exit 1 ;;
esac
