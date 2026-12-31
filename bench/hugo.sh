#!/bin/sh
# hugo.sh: build Hugo with chroma's lexers and with reglex-compact, build two
# sites with both, compare every page and record the times. doc/bench.md
# describes it.
set -eu
. "${0%/*}/lib.sh"

hugo=0.174.0
hugo_sum=9f1c0147d830f005344edffde773c983598157ab1c7864865449f4eb9f67f5d9

usage() {
	cat <<'USAGE'
Usage:
  hugo.sh [--check] [--rounds=N] [--module=DIR] [--reglex=DIR] [--] WORK OUT
  hugo.sh -h | --help
  hugo.sh -V | --version

Fetches the source of Hugo into the directory WORK, where it is missing, and
builds it as it is and with reglex-compact, a change of one import in three
files. It runs Hugo's own tests of highlighting on the second. Both then build
two sites in turn: Hugo's documentation, and one with a page for each source
file of Hugo and each sample of chroma. The new file OUT gets the times, the
sizes of the programs and how many files of the sites differ. It exits 5 when
a file differs that Hugo writes the same each time.

It needs Go, Node 22 or later with npm, Python 3, curl and a C++ compiler.
The machine should do nothing else.

Options:
  --check       Compare the sites, and time nothing.
  --rounds=N    Build each site N times with each Hugo [default: 5].
  --module=DIR  Take reglex-compact from DIR, not the published one.
  --reglex=DIR  Take reglex from DIR, not the published one.
  -h --help     Show this screen.
  -V --version  Show the commit of reglex this script belongs to.
USAGE
}

# fetch: put Hugo's source in source, and its documentation in docs with what
# npm brings.
fetch() {
	local file="hugo-$hugo.tar.gz"
	if [ ! -d source ]; then
		curl -sSfL -o "$file" "https://github.com/gohugoio/hugo/archive/refs/tags/v$hugo.tar.gz"
		printf '%s  %s\n' "$hugo_sum" "$file" | sha256sum --quiet -c
		mkdir -p source.part
		tar -xf "$file" -C source.part --strip-components=1
		mv -- source.part source
	fi
	if [ ! -d docs ]; then
		cp -r -- source/docs docs.part
		(cd docs.part && npm install --ignore-scripts --no-audit --no-fund) >npm.log 2>&1 ||
			error 5 'npm install fails, see npm.log'
		mv -- docs.part docs
	fi
}

# build TREE OUT: build the Hugo of TREE as releases of it are built.
build() {
	(cd "$1" && CGO_ENABLED=1 go build -mod=mod -trimpath -tags extended -ldflags '-s -w' -o "../$2" .)
}

# change MODULE REGLEX: write the source with reglex-compact into changed.
change() {
	local module="$1" reglex="$2" path=github.com/unixfile/reglex-compact files=''
	rm -rf -- changed
	cp -r -- source changed
	files=$(cd changed && grep -rl --include='*.go' '"github.com/alecthomas/chroma/v3/lexers"' .)
	(
		cd changed
		# shellcheck disable=SC2086 # the names have no blanks
		sed -i "s|\"github.com/alecthomas/chroma/v3/lexers\"|\"$path\"|" $files
		if [ -n "$module" ]; then
			go mod edit -require="$path@v0.0.0" -replace="$path=$module"
		else
			go get "$path@latest"
		fi
		[ -z "$reglex" ] || go mod edit -replace="github.com/unixfile/reglex=$reglex"
	) >change.log 2>&1 || error 5 'the change of the import fails, see change.log'
	field files_changed "$(printf '%s\n' "$files" | wc -l)"
}

# site NAME ENGINE OUT: build the site NAME with the Hugo of ENGINE into OUT,
# and print the ms it took.
site() {
	local dir="$PWD" start=''
	rm -rf -- "${3:?}"
	start=$(date +%s%N)
	(cd "$1" && "$dir/hugo-$2" --environment development --cacheDir "$dir/cache" \
		--destination "$dir/$3") >"$3.log" 2>&1 || error 5 "Hugo with $2 does not build $1, see $3.log"
	echo $((($(date +%s%N) - start) / 1000000))
}

# differing A B: print the files that differ between the directories A and B,
# or are in one of them only, as paths below them.
differing() {
	(cd -- "$1" && find . -type f -exec sha256sum {} +) | LC_ALL=C sort >"$1.sums"
	(cd -- "$2" && find . -type f -exec sha256sum {} +) | LC_ALL=C sort >"$2.sums"
	LC_ALL=C comm -3 "$1.sums" "$2.sums" | sed -E 's/^\t?[0-9a-f]{64}  //' | LC_ALL=C sort -u
}

# compare NAME: record how the files of the site NAME differ. A file that
# differs between two builds with chroma's lexers counts apart.
compare() {
	local n=''
	site "$1" chroma "$1-again" >/dev/null
	differing "$1-chroma" "$1-again" >"$1.vary"
	differing "$1-chroma" "$1-reglex" >"$1.both"
	LC_ALL=C comm -13 "$1.vary" "$1.both" >"$1.differ"
	n=$(wc -l <"$1.differ")
	field "$1_files" "$(wc -l <"$1-chroma.sums")"
	field "$1_vary_with_chroma" "$(wc -l <"$1.vary")"
	field "$1_differ" "$n"
	[ "$n" -eq 0 ] || failed=yes
}

# medians: add the median, the least and the most ms of each site and engine.
medians() {
	sed -nE 's/^round [0-9]+, (docs|code) (reglex|chroma): ([0-9]+) ms$/\1_\2 \3/p' "$record" |
		LC_ALL=C sort -k1,1 -k2,2n | awk '
			$1 != k { show(); k = $1; n = 0 }
			{ v[++n] = $2 }
			function show() { if (n) printf "median_%s: %s ms, %s to %s\n", k, v[int((n + 1) / 2)], v[1], v[n] }
			END { show() }' >"$record.medians"
	cat -- "$record.medians" >>"$record"
	rm -- "$record.medians"
}

main() {
	local args="$*" check='' rounds=5 module='' reglex='' i=1 e='' s='' samples=''
	failed=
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
		--module=*) module=$(absolute "${1#*=}") ;;
		--reglex=*) reglex=$(absolute "${1#*=}") ;;
		--rounds | --module | --reglex)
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
	[ ! -e "$2" ] || error 17 "$2 exists"
	need go git curl tar sha256sum awk comm npm node python3 "${CXX:-c++}"
	mkdir -p -- "$1"
	record=$(absolute "$2")
	cd -- "$1"
	step='fetch Hugo'
	on_exit
	fetch
	begin hugo "$(git -C "$repo" rev-parse HEAD)" source "bench/hugo.sh $args"
	field hugo "v$hugo"
	step='build Hugo'
	change "$module" "$reglex"
	build source hugo-chroma
	build changed hugo-reglex
	field reglex_compact "$(cd changed && go list -mod=mod -m -f '{{if .Replace}}a directory{{else}}{{.Version}}{{end}}' github.com/unixfile/reglex-compact)"
	field bytes_chroma "$(wc -c <hugo-chroma)"
	field bytes_reglex "$(wc -c <hugo-reglex)"
	step="run Hugo's own tests"
	(cd changed && CGO_ENABLED=1 go test -mod=mod -count=1 -tags extended ./markup/... ./tpl/transform/...) >tests.log 2>&1 ||
		error 5 "Hugo's own tests fail, see tests.log"
	field hugo_tests ok
	step='write the site of code'
	if [ ! -d code ]; then
		samples=$(cd source && go list -m -f '{{.Dir}}' github.com/alecthomas/chroma/v3)/lexers/testdata
		rm -rf -- code.part
		python3 -I "$repo/bench/hugo/site.py" code.part source "$samples" >code.txt
		mv -- code.part code
	fi
	field code "$(cat code.txt)"
	for s in docs code; do
		step="compare $s"
		# The first build of each fills the cache that both use.
		for e in chroma reglex; do site "$s" "$e" "$s-$e" >/dev/null; done
		compare "$s"
	done
	while [ -z "$check" ] && [ "$i" -le "$rounds" ]; do
		for s in docs code; do
			for e in chroma reglex; do
				step="time $s, $e"
				printf 'round %s, %s %s: %s ms\n' "$i" "$s" "$e" "$(site "$s" "$e" "$s-$e")" >>"$record"
			done
		done
		i=$((i + 1))
	done
	[ -n "$check" ] || medians
	if [ -n "$failed" ]; then
		step='files differ, see docs.differ and code.differ'
		exit 5
	fi
	step=
}

main "$@"
