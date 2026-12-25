#!/bin/sh
# run.sh: time chroma, the generated Go and the C on files of real projects
# and record it. doc/bench.md describes it.
set -eu
. "${0%/*}/lib.sh"

langs='Bash C C# C++ CSS Docker Go HTML Java JavaScript JSON Kotlin Lua Makefile markdown MySQL Nix PHP Python Ruby Rust TOML TypeScript XML YAML'

# out is the directory of the run and round the next one to time.
out=
round=1

usage() {
	cat <<'EOF'
Usage:
  run.sh [--rounds=N] [--rev=REV] [--base=REV] [--collector-off]
         [--lang=NAME]... [--busy=PCT] [--cpus=LIST] [--resume]
         [--] CORPUS OUT
  run.sh -h | --help
  run.sh -V | --version

Times chroma, the generated Go, its spans and the C of a commit of reglex
on the files of published projects, and writes the result to the new
directory OUT: record.txt, which says what ran, on what and each round's
times, and build.log. It fetches the projects into CORPUS, 7.5 GB, where
they are missing, and fails if a file it times is not the one summed in
testdata/corpus/SUMS. bench/table.py makes tables of the record.

A run that a signal stops, or that finds the machine busy, keeps the rounds
it finished and its build in OUT, for --resume.

Options:
  --rounds=N       Time everything N times [default: 4].
  --rev=REV        Time the commit REV [default: HEAD].
  --base=REV       Time the commit REV too, in turns with the other.
  --collector-off  Time each round also with Go's garbage collector off.
  --lang=NAME      Time this language, by chroma's name; repeat for more. By
                   default 25 common ones.
  --busy=PCT       Refuse to time when more than PCT percent of all CPU time
                   is busy [default: 1].
  --cpus=LIST      Run on these CPUs, eg 0-7. By default the performance
                   cores where the CPU has two kinds, else all.
  --resume         Go on with the run in OUT that stopped, from its first
                   missing round. Give the other options as before.
  -h --help        Show this screen.
  -V --version     Show the commit of reglex this script belongs to.
EOF
}

# busy: print the percent of all CPU time not spent idle over 5 s.
busy() {
	local a='' b=''
	a=$(head -n 1 /proc/stat)
	sleep 5
	b=$(head -n 1 /proc/stat)
	printf '%s\n%s\n' "$a" "$b" | awk '{
		t = 0
		for (i = 2; i <= 9; i++) t += $i
		idle = $5 + $6
		if (NR == 1) { t0 = t; i0 = idle } else printf "%.2f\n", 100 * (1 - (idle - i0) / (t - t0))
	}'
}

# require_idle MAX: stop when more than MAX percent is busy.
require_idle() {
	local b=''
	b=$(busy)
	if awk -v b="$b" -v m="$1" 'BEGIN { exit !(b > m) }'; then
		error 16 "the machine is $b% busy, more than $1%"
	fi
}

# build TREE LOG: build TREE's test binary TREE/all.test with its lexers.
build() {
	write_lexers "$1" "$2"
	(cd "$1" && go test -tags 'gen c' -c -o all.test .) >>"$2" 2>&1
}

# build_base TREE NEW LOG: build the older TREE to time the files NEW does.
# One without BenchmarkCorpus gets a benchmark of its generated Go alone.
build_base() {
	local tree="$1" new="$2" log="$3" f=
	mkdir -p "$tree/testdata/corpus"
	cp -- "$new/testdata/corpus/SOURCES" "$new/testdata/corpus/SUMS" "$tree/testdata/corpus/"
	if [ -e "$tree/corpusbench_test.go" ]; then
		build "$tree" "$log"
		return
	fi
	(cd "$tree" && mkdir -p lexers && REGLEX_GO=$tree/lexers go test -count=1 -run '^TestWriteGo$' .) >>"$log" 2>&1
	for f in corpus_test.go corpussums_test.go record_test.go; do
		cp -- "$new/$f" "$tree/$f"
	done
	cp -- "$repo/bench/old_corpusbench_test.go.txt" "$tree/corpusbench_test.go"
	(cd "$tree" && go test -tags gen -c -o all.test .) >>"$log" 2>&1
}

# bench TREE CORPUS CPUS PATTERN: run TREE's benchmark once into the record.
bench() {
	local tree="$1" corpus="$2" cpus="$3" pattern="$4"
	set --
	[ -z "$cpus" ] || set -- taskset -c "$cpus"
	(cd "$tree" && REGLEX_CORPUS=$corpus "$@" ./all.test \
		-test.run '^$' -test.bench "$pattern" -test.count 1 -test.timeout 0) >>"$record" 2>&1
}

# stopped: on exit, keep a run that a signal or a busy machine stopped after
# its build, and end the record otherwise.
stopped() {
	local status=$?
	case $status in
	16 | 130 | 143)
		if [ -e "$out/build/ready" ]; then
			rm -f -- "$out/round.txt"
			errmsg "$status" "stopped: $step; --resume goes on with it"
			return
		fi
		;;
	esac
	if [ -e "$out/round.txt" ]; then
		cat -- "$out/round.txt" >>"$out/record.txt"
		rm -- "$out/round.txt"
	fi
	record=$out/record.txt
	finish
}

# go_on REV BASE ARGS: check that the run in OUT stopped and had the same
# options, and set started and round from its record.
go_on() {
	local rev="$1" base="$2" args="$3" old=''
	[ -e "$out/build/ready" ] || error 2 "no stopped run in $out"
	old=$(sed -n 's/^command: //p' "$record")
	[ "$old" = "$(printf '%s' "bench/run.sh $args" | sed "s|$HOME|~|g")" ] || error 22 "the run in $out was: $old"
	[ "$(sed -n 's/^commit: //p' "$record")" = "$rev" ] || error 22 "the run in $out timed another commit than $rev"
	[ "$(sed -n 's/^base: //p' "$record")" = "$base" ] || error 22 "the run in $out had another base than ${base:-none}"
	# shellcheck disable=SC2034 # finish in lib.sh reads it
	started=$(date -d "$(sed -n 's/^date: //p' "$record")" +%s)
	round=$(sed -n 's/^round: //p' "$record" | tail -n 1)
	round=$((${round:-0} + 1))
}

main() {
	local resume='' whole='' arg='' rounds=4 rev=HEAD base='' off='' names='' max=1 cpus='' corpus='' args=''
	local tree='' pattern='' limit='' gogc='' side='' f=/sys/devices/cpu_core/cpus
	[ ! -r "$f" ] || cpus=$(cat "$f")
	for arg in "$@"; do
		[ "$arg" = --resume ] || args="$args${args:+ }$arg"
	done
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
		--collector-off) off=off ;;
		--resume) resume=yes ;;
		--rounds=* | --rev=* | --base=* | --lang=* | --busy=* | --cpus=*)
			f=${1#*=}
			case $1 in
			--rounds=*) rounds=$f ;;
			--rev=*) rev=$f ;;
			--base=*) base=$f ;;
			--lang=*) names="$names$f
" ;;
			--busy=*) max=$f ;;
			--cpus=*) cpus=$f ;;
			esac
			;;
		--rounds | --rev | --base | --lang | --busy | --cpus)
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
	need go git "${CC:-cc}" ar tar awk
	[ -z "$cpus" ] || need taskset
	corpus=$(absolute "$1")
	out=$(absolute "$2")
	if [ -z "$resume" ] && [ -e "$out" ]; then
		error 17 "$2 exists"
	fi
	rev=$(commit "$rev")
	[ -z "$base" ] || base=$(commit "$base")
	[ -n "$names" ] || names=$(printf '%s\n' "$langs" | tr ' ' '\n')
	pattern="Corpus/lang=($(printf '%s\n' "$names" | grep . | sed 's/[].[*+?()|^$\\{}]/\\&/g' | paste -sd'|'))\$"
	tree=$out/build/new
	whole=$out/record.txt
	record=$whole
	if [ -n "$resume" ]; then
		go_on "$rev" "$base" "$args"
		require_idle "$max"
		trap stopped EXIT
		trap 'exit 130' INT
		trap 'exit 143' TERM
		field resumed "$(date -u +%FT%TZ)"
	else
		require_idle "$max"
		mkdir -p -- "$out"
		step="export $rev"
		on_exit
		trap stopped EXIT
		export_rev "$rev" "$tree"
		begin benchmark "$rev" "$tree" "bench/run.sh $args"
		[ -z "$base" ] || field base "$base"
		field cpus "${cpus:-all}"
		field rounds "$rounds"
		field busy_max "$max%"
		step="fetch the corpus"
		"$tree/testdata/corpus/fetch.sh" "$corpus"
		step="build $rev"
		build "$tree" "$out/build.log"
		if [ -n "$base" ]; then
			step="build $base"
			export_rev "$base" "$out/build/base"
			build_base "$out/build/base" "$tree" "$out/build.log"
		fi
		: >"$out/build/ready"
	fi
	# With the collector off a limit keeps the memory from running out.
	limit=$(awk '/^MemTotal:/ { printf "%dMiB", $2 * 0.6 / 1024 }' /proc/meminfo)
	while [ "$round" -le "$rounds" ]; do
		# The record gets a round only when it is whole.
		record=$out/round.txt
		: >"$record"
		for gogc in on $off; do
			step="find the machine idle in round $round"
			require_idle "$max"
			for side in ${base:+base} new; do
				step="time $side in round $round"
				field round "$round"
				field build "$side"
				field collector "$gogc"
				if [ "$gogc" = off ]; then
					field memory_limit "$limit"
					(
						export GOGC=off GOMEMLIMIT="$limit"
						bench "$out/build/$side" "$corpus" "$cpus" "$pattern"
					)
				else
					bench "$out/build/$side" "$corpus" "$cpus" "$pattern"
				fi
			done
		done
		cat -- "$record" >>"$whole"
		rm -- "$record"
		record=$whole
		round=$((round + 1))
	done
	rm -rf -- "${out:?}/build"
	step=
}

main "$@"
