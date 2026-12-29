#!/bin/sh
# changed.sh BASE: print text if the commit HEAD differs from BASE in nothing
# but prose and the look of the page, and all otherwise. check.yml picks the
# checks by it.
set -eu
[ $# -eq 1 ] || {
	echo 'E22: usage: changed.sh BASE' >&2
	exit 22
}
files=$(git diff --name-only --no-renames "$1" HEAD --)
if [ -z "$files" ] || printf '%s\n' "$files" | grep -qvE '^([^"]*\.md|site/[^/"]*\.(html|css))$'; then
	echo all
else
	echo text
fi
