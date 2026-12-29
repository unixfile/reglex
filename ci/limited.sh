#!/bin/sh
# limited.sh: run a build that cannot take all of the computer's memory.
#
# Usage:
#   limited.sh [--memory=SIZE] COMMAND [ARGUMENT...]
#   limited.sh -h | --help
#
# Example:
#   ci/limited.sh --memory=8G go build ./lexers/...
#
# Options:
#   --memory=SIZE  What COMMAND and all it starts may take together, eg 8G.
#                  By default half of the memory that is available.
#   -h --help      Show this screen.
#
# go gets -p with as many compilers as fit, at 2.6 GB for the largest lexer.
# GOMEMLIMIT=1GiB keeps each at that; without it the largest takes 3.6 GB.
# A command that takes more than SIZE all the same is killed. It takes systemd.
set -eu

each=2600000000 # bytes, with GOMEMLIMIT=1GiB

usage() {
	sed -n '2,/^set -eu/{/^set/d;s/^# \{0,1\}//p;}' "$0"
}

error() {
	local code="$1"
	shift
	printf 'E%s: %s\n' "$code" "$*" >&2
	[ "$code" != 22 ] || usage >&2
	exit "$code"
}

main() {
	local memory='' bytes='' jobs='' cpus=''
	while [ $# -gt 0 ]; do
		case $1 in
		-h | --help)
			usage
			exit 0
			;;
		--memory=*) memory=${1#*=} ;;
		--memory)
			[ $# -ge 2 ] || error 22 "missing value: $1"
			memory=$2
			shift
			;;
		--)
			shift
			break
			;;
		-*) error 22 "unknown flag: $1" ;;
		*) break ;;
		esac
		shift
	done
	[ $# -gt 0 ] || error 22 'which command?'
	if [ -n "$memory" ]; then
		bytes=$(numfmt --from=iec -- "$memory" 2>/dev/null) || error 22 "not a size: $memory"
	else
		bytes=$(awk '$1 == "MemAvailable:" { printf "%.0f", $2 * 512 }' /proc/meminfo)
	fi
	jobs=$((bytes / each))
	[ "$jobs" -ge 1 ] || error 12 "$((bytes / 1000000)) MB is too little: the largest lexer takes $((each / 1000000)) MB to compile"
	cpus=$(nproc)
	[ "$jobs" -le "$cpus" ] || jobs=$cpus
	command -v systemd-run >/dev/null || error 2 'systemd-run: not found'
	printf 'limit %s MB, %s Go compilers at once\n' "$((bytes / 1000000))" "$jobs" >&2
	GOMEMLIMIT=1GiB GOFLAGS="${GOFLAGS:+$GOFLAGS }-p=$jobs" exec systemd-run --user --scope --quiet \
		-p "MemoryMax=$bytes" -p MemorySwapMax=0 -- "$@"
}

main "$@"
