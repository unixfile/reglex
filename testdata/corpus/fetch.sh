#!/bin/sh
# fetch.sh DIR: fetch each project of SOURCES at its commit into
# DIR/OWNER_NAME, for TestCorpus. A project already there is left alone.
set -eu

fetch() {
	local repo="$1" commit="$2" to="$3"
	local tmp="$to.part"
	mkdir -p -- "$tmp"
	# GitHub answers 429 to so many downloads in a row, for some minutes.
	curl -fsSL --retry 20 --retry-delay 30 -o "$tmp.tar.gz" -- "https://codeload.github.com/$repo/tar.gz/$commit"
	tar -xzf "$tmp.tar.gz" -C "$tmp" --strip-components=1
	rm -- "$tmp.tar.gz"
	mv -- "$tmp" "$to"
	printf '%s\n' "$repo"
}

if [ $# -ne 1 ]; then
	echo "usage: fetch.sh DIR" >&2
	exit 1
fi
dir=$1
mkdir -p -- "$dir"
while read -r repo commit _; do
	case $repo in '#' | '') continue ;; esac
	to=$dir/$(printf '%s' "$repo" | tr / _)
	[ -e "$to" ] || fetch "$repo" "$commit" "$to"
done <"${0%/*}/SOURCES"
