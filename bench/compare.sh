#!/bin/sh
# compare.sh: time two commits of reglex in turns. doc/bench.md describes it.
set -eu
. "${0%/*}/lib.sh"

usage() {
	cat <<'EOF'
Usage:
  compare.sh [--rounds=N] [--collector-off] [--lang=NAME]... [--busy=PCT]
             [--cpus=LIST] [--] OLD NEW CORPUS OUT
  compare.sh -h | --help
  compare.sh -V | --version

Times the commits OLD and NEW of reglex in turns with bench/run.sh, which
describes the options, CORPUS and OUT, and prints the cycles and the time of
NEW over those of OLD per language. An OLD from before BenchmarkCorpus has its generated
Go timed alone.

Options:
  --rounds=N       Time everything N times [default: 4].
  --collector-off  Time each round also with Go's garbage collector off.
  --lang=NAME      Time this language, by chroma's name; repeat for more.
  --busy=PCT       Refuse to time when more than PCT percent of all CPU time
                   is busy [default: 1].
  --cpus=LIST      Run on these CPUs, eg 0-7.
  -h --help        Show this screen.
  -V --version     Show the commit of reglex this script belongs to.
EOF
}

main() {
	local n=$# old='' new='' corpus='' out=''
	# Move the flags behind the operands, which then come first.
	while [ "$n" -gt 0 ]; do
		case $1 in
		-h | --help)
			usage
			exit 0
			;;
		-V | --version)
			version
			exit 0
			;;
		--collector-off | --rounds=* | --lang=* | --busy=* | --cpus=*) set -- "$@" "$1" ;;
		--rounds | --lang | --busy | --cpus)
			[ "$n" -ge 2 ] || usage_error "missing value: $1"
			set -- "$@" "$1=$2"
			shift
			n=$((n - 1))
			;;
		--)
			shift
			n=$((n - 1))
			break
			;;
		-?*) usage_error "unknown flag: $1" ;;
		*) break ;;
		esac
		shift
		n=$((n - 1))
	done
	[ "$n" -eq 4 ] || usage_error "want OLD, NEW, CORPUS and OUT"
	need python3
	old=$1 new=$2 corpus=$3 out=$4
	shift 4
	"$repo/bench/run.sh" "$@" --rev="$new" --base="$old" -- "$corpus" "$out"
	python3 -I "$repo/bench/table.py" <"$out/record.txt"
}

main "$@"
