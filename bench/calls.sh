#!/bin/sh
# calls.sh: time one call of each way to use reglex, on the files that run.sh
# times. doc/bench.md describes it.
set -eu
. "${0%/*}/lib.sh"

langs='bash c c# c++ css docker go html java javascript json kotlin lua makefile markdown mysql nix php python ruby rust toml typescript xml yaml'
sides='chroma ludicrous ludicrous-spans js chroma-html ludicrous-html python-html ruby-html'

usage() {
	cat <<'EOF'
Usage:
  calls.sh [--rounds=N] [--busy=PCT] [--cpus=LIST] [--] CORPUS OUT
  calls.sh -h | --help
  calls.sh -V | --version

Times chroma, reglex-ludicrous, and the JavaScript, the Python package and the
Ruby gem of this commit on 25 languages, on one thread, and writes the times
to the new directory OUT, as record.txt. Python and Ruby give HTML, so chroma
and reglex-ludicrous are timed on that too. The files are those of run.sh, in
CORPUS, which it fetches where they are missing.

Options:
  --rounds=N   Time everything N times [default: 3].
  --busy=PCT   Refuse to time when more than PCT percent of all CPU time is
               busy [default: 1].
  --cpus=LIST  Run on these CPUs, eg 0-7. By default the performance cores
               where the CPU has two kinds, else all.
  -h --help    Show this screen.
  -V --version  Show the commit of reglex this script belongs to.
EOF
}

# build: write the texts and the lexers of the commit in tree, and build all
# that is timed, in the directory build.
build() {
	local tree="$1" build="$2" corpus="$3"
	(cd "$tree" && REGLEX_CORPUS=$corpus REGLEX_TEXTS=$build/texts REGLEX_TEXTS_BYTES=1000000 \
		go test -count=1 -run '^TestWriteTexts$' .)
	(cd "$tree" && go build -o "$build/reglex" .)
	mkdir "$build/calls"
	cp -- "$repo/bench/calls/go.mod" "$repo/bench/calls/calls.go" "$build/calls/"
	(cd "$build/calls" && go mod tidy && CGO_ENABLED=0 go build -o "$build/go" .)
	# shellcheck disable=SC2086 # one word for each lexer
	for side in js python ruby; do
		"$build/reglex" "$side" "$build/$side" $langs </dev/null
	done
	(
		cd "$build/python"
		python3 -c 'import backend, sys; backend.build_wheel(sys.argv[1])' "$build"
		python3 -m zipfile -e "$build"/reglex-*.whl "$build/package"
	)
	(
		cd "$build/ruby"
		gem build -q reglex.gemspec
		# fiddle comes with Ruby, and --local does not see it.
		gem install -q --local --ignore-dependencies --no-document --install-dir "$build/gems" ./reglex-*.gem
	)
}

# call SIDE LANGUAGE: time SIDE once.
call() {
	local d="$out/build" texts="$out/build/texts/$2"
	case $1 in
	js) node "$repo/bench/calls/calls.mjs" "$d/js" "$2" "$texts" 1.5 0.4 ;;
	python-html) python3 -I "$repo/bench/calls/calls.py" "$d/package" "$2" "$texts" 0.2 0.3 ;;
	ruby-html) GEM_PATH=$d/gems:$(gem env path) ruby "$repo/bench/calls/calls.rb" "$2" "$texts" 0.2 0.3 ;;
	*) "$d/go" "$1" "$2" "$texts" 0.2 0.3 ;;
	esac
}

main() {
	local args="$*" rounds=3 max=1 cpus='' corpus='' i=1 side='' lang='' line='' f=/sys/devices/cpu_core/cpus
	[ ! -r "$f" ] || cpus=$(cat "$f")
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
		--rounds=*) rounds=${1#*=} ;;
		--busy=*) max=${1#*=} ;;
		--cpus=*) cpus=${1#*=} ;;
		--rounds | --busy | --cpus)
			[ $# -ge 2 ] || usage_error "missing value: $1"
			f="$1=$2"
			shift 2
			set -- "$f" "$@"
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
	[ $# -eq 2 ] || usage_error "want CORPUS and OUT"
	case $rounds in '' | *[!0-9]* | 0) usage_error "not a number of rounds: $rounds" ;; esac
	case $max in '' | *[!0-9.]*) usage_error "not a percentage: $max" ;; esac
	corpus=$(absolute "$1")
	out=$(absolute "$2")
	[ ! -e "$out" ] || error 17 "$2 exists"
	need go git "${CC:-cc}" make tar awk node python3 ruby gem
	[ -z "$cpus" ] || need taskset
	mkdir -p -- "$out/build"
	record=$out/record.txt
	step='export HEAD'
	on_exit
	export_rev "$(commit HEAD)" "$out/build/tree"
	begin calls "$(commit HEAD)" "$out/build/tree" "bench/calls.sh $args"
	field node "$(node --version)"
	field python "$(python3 --version)"
	field ruby "$(ruby --version)"
	field cpus "${cpus:-all}"
	field rounds "$rounds"
	field busy_max "$max%"
	step='fetch the corpus'
	"$out/build/tree/testdata/corpus/fetch.sh" "$corpus"
	step=build
	build "$out/build/tree" "$out/build" "$corpus" >"$out/build.log" 2>&1
	field ludicrous "$(cd "$out/build/calls" && go list -m -f '{{.Version}}' github.com/unixfile/reglex-ludicrous)"
	[ -z "$cpus" ] || taskset -cp "$cpus" $$ >/dev/null
	while [ "$i" -le "$rounds" ]; do
		step="find the machine idle in round $i"
		require_idle "$max"
		for lang in $langs; do
			for side in $sides; do
				step="time $side on $lang in round $i"
				line=$(call "$side" "$lang")
				printf 'round %s %s %s: %s\n' "$i" "$lang" "$side" "$line" >>"$record"
			done
		done
		i=$((i + 1))
	done
	step='the medians'
	python3 -I "$repo/bench/calls/medians.py" "$rounds" <"$record" >"$out/medians"
	cat -- "$out/medians" >>"$record"
	rm -r -- "${out:?}/medians" "${out:?}/build"
	step=
}

out=
main "$@"
