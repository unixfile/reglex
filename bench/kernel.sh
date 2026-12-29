#!/bin/sh
# kernel.sh: write the Linux kernel as coloured HTML with chroma and with
# reglex-ludicrous, and record the times. doc/ludicrous.md describes it.
set -eu
. "${0%/*}/lib.sh"

usage() {
	cat <<'USAGE'
Usage:
  kernel.sh [--check] [--rounds=N] [--source=NAME] [--module=DIR]
            [--reglex=DIR] [--] WORK OUT
  kernel.sh -h | --help
  kernel.sh -V | --version

Writes every file of a source tree as HTML in memory, on all processors, with
chroma and with reglex-ludicrous in turn, and writes the times to the new file
OUT. It times each engine with the files in the page cache and without. The
source is fetched into the directory WORK, where it is missing, and checked
against its sum. The machine should do nothing else.

Options:
  --check        Compare the HTML of the two engines for every file, and time
                 nothing. It exits 5 when a file differs.
  --rounds=N     Time everything N times [default: 5].
  --source=NAME  linux, llvm or go [default: linux].
  --module=DIR   Take reglex-ludicrous from DIR, not the published one.
  --reglex=DIR   Take reglex from DIR, not the published one.
  -h --help      Show this screen.
  -V --version   Show the commit of reglex this script belongs to.
USAGE
}

# fetch NAME: set dir to the source NAME in the current directory, and fetch
# it if it is not there.
fetch() {
	local url='' sum='' file=''
	case $1 in
	linux)
		dir=linux-7.4
		url=https://cdn.kernel.org/pub/linux/kernel/v7.x/linux-7.4.tar.xz
		sum=59e4a4492710120c2bbbb4308a230137d40e5c3addfda656ef443153f02c5db6
		;;
	llvm)
		dir=llvm-project-21.1.0.src
		url=https://github.com/llvm/llvm-project/releases/download/llvmorg-21.1.0/llvm-project-21.1.0.src.tar.xz
		sum=1672e3efb4c2affd62dbbe12ea898b28a451416c7d95c1bd0190c26cbe878825
		;;
	go)
		dir=go-1.27.1
		url=https://go.dev/dl/go1.27.1.src.tar.gz
		sum=4e408abae126d916b6164627193f2c54f0e3ca1312d693b86db45f862ab238b1
		;;
	*) usage_error "not linux, llvm or go: $1" ;;
	esac
	field source "$url"
	field source_sha256 "$sum"
	[ ! -d "$dir" ] || return 0
	file=${url##*/}
	curl -sSfL -o "$file" "$url"
	printf '%s  %s\n' "$sum" "$file" | sha256sum --quiet -c
	mkdir -p "$dir.part"
	tar -xf "$file" -C "$dir.part" --strip-components=1
	mv -- "$dir.part" "$dir"
}

# round CACHE ENGINE: time ENGINE once into the record.
round() {
	step="time $2, $1"
	[ "$1" = warm ] || ./kernel drop "$dir"
	./kernel "$2" "$dir" | sed "s/^/$1 /" >>"$record"
}

# medians: add the median, the least and the most of each kind of round.
medians() {
	sed -nE 's/^(warm|cold) (reglex|chroma): ([0-9.]+) s, .*/\1_\2 \3/p' "$record" |
		LC_ALL=C sort -k1,1 -k2,2n | awk '
			$1 != k { show(); k = $1; n = 0 }
			{ v[++n] = $2 }
			function show() { if (n) printf "median_%s: %s s, %s to %s\n", k, v[int((n + 1) / 2)], v[1], v[n] }
			END { show() }' >"$record.medians"
	cat -- "$record.medians" >>"$record"
	rm -- "$record.medians"
}

main() {
	local args="$*" check='' rounds=5 source=linux module='' reglex='' work='' i=1 e=''
	while [ $# -gt 0 ]; do
		case $1 in
		-h | --help)
			usage
			exit 0
			;;
		-V | --version)
			version
			exit 0
			;;
		--check) check=yes ;;
		--rounds=*) rounds=${1#*=} ;;
		--source=*) source=${1#*=} ;;
		--module=*) module=$(absolute "${1#*=}") ;;
		--reglex=*) reglex=$(absolute "${1#*=}") ;;
		--rounds | --source | --module | --reglex)
			[ $# -ge 2 ] || usage_error "missing value: $1"
			e="$1=$2"
			shift 2
			set -- "$e" "$@"
			continue
			;;
		--)
			shift
			break
			;;
		-?*) usage_error "unknown flag: $1" ;;
		*) break ;;
		esac
		shift
	done
	[ $# -eq 2 ] || usage_error "want WORK and OUT"
	case $rounds in '' | *[!0-9]* | 0) usage_error "not a number of rounds: $rounds" ;; esac
	case $source in linux | llvm | go) ;; *) usage_error "not linux, llvm or go: $source" ;; esac
	[ ! -e "$2" ] || error 17 "$2 exists"
	need go git curl tar xz sha256sum awk
	work=$(absolute "$1")
	record=$(absolute "$2")
	mkdir -p -- "$work/program"
	cp -- "$repo/bench/kernel/go.mod" "$repo/bench/kernel/kernel.go" "$work/program/"
	cd -- "$work/program"
	rm -f -- go.sum
	[ -z "$module" ] || go mod edit -replace="github.com/unixfile/reglex-ludicrous=$module"
	[ -z "$reglex" ] || go mod edit -replace="github.com/unixfile/reglex=$reglex"
	step='build the program'
	on_exit
	go mod tidy 2>/dev/null || error 5 'go mod tidy fails'
	begin kernel "$(git -C "$repo" rev-parse HEAD)" . "bench/kernel.sh $args"
	field module "$(go list -m -f '{{if .Replace}}a directory{{else}}{{.Version}}{{end}}' github.com/unixfile/reglex-ludicrous)"
	field images_sha256 "$(cd -- "$(go list -m -f '{{.Dir}}' github.com/unixfile/reglex-ludicrous)" && LC_ALL=C sha256sum -- */image | sha256sum | cut -d' ' -f1)"
	CGO_ENABLED=0 go build -o ../kernel .
	cd ..
	step="fetch $source"
	fetch "$source"
	if [ -n "$check" ]; then
		step='compare'
		./kernel -check reglex "$dir" >>"$record"
	else
		while [ "$i" -le "$rounds" ]; do
			for e in reglex chroma; do
				find "$dir" -type f -exec cat {} + >/dev/null
				round warm "$e"
				round cold "$e"
			done
			i=$((i + 1))
		done
		medians
	fi
	step=
}

main "$@"
