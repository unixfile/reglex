#!/bin/sh
# fetch.sh DIR: fetch each project of SOURCES at its commit into
# DIR/OWNER_NAME, for TestCorpus. A project already there is left alone.
# It fetches with git, which checks the files against the commit; GitHub
# refuses some of the larger archives at times.
set -eu

fetch() {
	local repo="$1" commit="$2" to="$3"
	local tmp="$to.part"
	mkdir -p -- "$tmp"
	git init -q --bare "$tmp.git"
	git -C "$tmp.git" fetch -q --depth 1 "https://github.com/$repo" "$commit"
	git -C "$tmp.git" archive --format=tar -o "$tmp.tar" "$commit"
	tar -xf "$tmp.tar" -C "$tmp"
	rm -- "$tmp.tar"
	rm -rf -- "${tmp:?}.git"
	mv -- "$tmp" "$to"
	printf '%s\n' "$repo"
}

if [ $# -ne 1 ]; then
	echo "usage: fetch.sh DIR" >&2
	exit 1
fi
mkdir -p -- "$1"
dir=$(cd -- "$1" && pwd)
pids=
while read -r repo commit _; do
	case $repo in '#' | '') continue ;; esac
	to=$dir/$(printf '%s' "$repo" | tr / _)
	[ ! -e "$to" ] || continue
	# Four at a time: wait for the oldest before the next.
	# shellcheck disable=SC2086 # a list of process ids
	set -- $pids
	if [ $# -eq 4 ]; then
		wait "$1"
		shift
	fi
	fetch "$repo" "$commit" "$to" &
	pids="$* $!"
done <"${0%/*}/SOURCES"
for pid in $pids; do
	wait "$pid"
done
