#!/bin/sh
# check.sh: compare the lexers of a commit with chroma's and record the
# counts. doc/checks.md describes it.
set -eu
. "${0%/*}/lib.sh"

# out is the directory of the run.
out=

usage() {
	cat <<'EOF'
Usage:
  check.sh [--rev=REV] [--resume] [--] CORPUS OUT
  check.sh -h | --help
  check.sh -V | --version

Runs reglex's tests on the instructions, the generated Go, the C and the
JavaScript of a commit, and compares each with chroma on the files of
published projects, up to 40 and up to 600 of a language, and on texts made
from the transitions of the automata. It needs node. It writes the result to the new
directory OUT: record.txt, which says what ran, on what and the counts, and
the log of each run. A text on which a lexer differs from chroma is kept
whole in OUT/LOG.record.texts. It fetches the projects into CORPUS, 7.5 GB,
where they are missing, and fails if a file it reads is not the one summed
in testdata/corpus/SUMS. bench/table.py makes a table of the record.

A run that a signal stops keeps its build and the runs of the tests that
passed in OUT, for --resume.

Options:
  --rev=REV     Check the commit REV [default: HEAD].
  --resume      Go on with the run in OUT that stopped, with the tests that
                did not pass yet. Give the other options as before.
  -h --help     Show this screen.
  -V --version  Show the commit of reglex this script belongs to.
EOF
}

# tests SIDE TAGS RUN LOG ARG...: run go test in the current directory and
# record its counts in LOG.record. It fails if a test does. LOG.passed marks
# a run that passed, which is not run again.
tests() {
	local side="$1" tags="$2" run="$3" log="$4" status=0
	shift 4
	[ ! -e "$log.passed" ] || return 0
	printf 'side: %s\nrun: %s\n' "$side" "$run" >"$log.record"
	REGLEX_RECORD=$log.record go test -tags "$tags" -count=1 -v -timeout 7200s "$@" . >"$log" 2>&1 || status=1
	{
		printf 'tests.passed: %s\n' "$(grep -c '^--- PASS' "$log" || true)"
		printf 'tests.failed: %s\n' "$(names FAIL "$log")"
		printf 'tests.skipped: %s\n' "$(names SKIP "$log")"
	} >>"$log.record"
	[ "$status" -ne 0 ] || : >"$log.passed"
	return "$status"
}

# side SIDE TAGS CORPUS OUT: run the suite, TestCorpus and TestEdges on a side.
side() {
	local side="$1" tags="$2" corpus="$3" out="$4" n='' status=0
	tests "$side" "$tags" suite "$out/$side.log" &
	wait $! || status=1
	for n in 40 600; do
		REGLEX_CORPUS=$corpus REGLEX_CORPUS_FILES=$n \
			tests "$side" "$tags" "corpus, $n files" "$out/$side-corpus-$n.log" -run '^TestCorpus$' &
		wait $! || status=1
	done
	REGLEX_EDGES=1 tests "$side" "$tags" edges "$out/$side-edges.log" -run '^TestEdges$' &
	wait $! || status=1
	return "$status"
}

# write_js TREE LOG: write every lexer of TREE as JavaScript into it.
write_js() {
	local tree="$1" log="$2" xml=''
	xml=$(cd "$tree" && go list -m -f '{{.Dir}}' github.com/alecthomas/chroma/v3)/lexers/embedded
	(cd "$tree" && go build -o reglex . && ./reglex js jslexers "$xml"/*.xml) >>"$log" 2>&1
}

# names RESULT LOG: print the tests that ended in RESULT, on one line.
names() {
	awk -v r="$1:" '$1 == "---" && $2 == r && /^---/ { printf "%s%s", s, $3; s = " " }' "$2"
}

# stopped: on exit, keep a run that a signal stopped after its build, and
# end the record otherwise.
stopped() {
	local status=$?
	case $status in
	130 | 143)
		if [ -e "$out/build/ready" ]; then
			errmsg "$status" "stopped: $step; --resume goes on with it"
			return
		fi
		;;
	esac
	finish "$status"
}

main() {
	local rev=HEAD corpus='' resume='' arg='' args='' tree='' failed='' vm='' go='' c='' js='' small='' f='' n=''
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
		--resume) resume=yes ;;
		--rev=*) rev=${1#*=} ;;
		--rev)
			[ $# -ge 2 ] || usage_error "missing value: $1"
			rev=$2
			shift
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
	need go git node "${CC:-cc}" ar tar awk flock
	corpus=$(absolute "$1")
	out=$(absolute "$2")
	if [ -z "$resume" ] && [ -e "$out" ]; then
		error 17 "$2 exists"
	fi
	[ -z "$resume" ] || require_stopped "$out"
	rev=$(commit "$rev")

	tree=$out/build/new
	record=$out/record.txt
	[ -z "$resume" ] || go_on "$rev" "bench/check.sh $args"
	mkdir -p -- "$out/build"
	# Tests that outlive a stopped run hold the lock and write to OUT.
	exec 9>"$out/build/lock"
	flock -n 9 || error 114 "a run still works in $out"
	on_exit
	trap stopped EXIT
	if [ -n "$resume" ]; then
		field resumed "$(date -u +%FT%TZ)"
	else
		step="export $rev"
		export_rev "$rev" "$tree"
		begin checks "$rev" "$tree" "bench/check.sh $args"
		step="fetch the corpus"
		"$tree/testdata/corpus/fetch.sh" "$corpus"
		step="build $rev"
		write_lexers "$tree" "$out/build.log"
		write_js "$tree" "$out/build.log"
		: >"$out/build/ready"
	fi
	step="run the tests"
	cd -- "$tree"
	# The five at once save most of the time, but under their load chroma
	# gives up on some more texts, which are then left out.
	side instructions '' "$corpus" "$out" &
	vm=$!
	side Go gen "$corpus" "$out" &
	go=$!
	side C c "$corpus" "$out" &
	c=$!
	side JavaScript node "$corpus" "$out" &
	js=$!
	side compact compact "$corpus" "$out" &
	small=$!
	wait "$vm" || failed='the tests on the instructions'
	wait "$go" || failed="$failed${failed:+, }the tests on the Go"
	wait "$c" || failed="$failed${failed:+, }the tests on the C"
	wait "$js" || failed="$failed${failed:+, }the tests on the JavaScript"
	wait "$small" || failed="$failed${failed:+, }the tests on the compact Go"
	for f in instructions Go C JavaScript compact; do
		for n in '' -corpus-40 -corpus-600 -edges; do
			cat -- "$out/$f$n.log.record" >>"$record"
			rm -f -- "$out/$f$n.log.record" "$out/$f$n.log.passed"
		done
	done
	if [ -n "$failed" ]; then
		step=$failed
		exit 5
	fi
	cd -- "$out"
	rm -rf -- "${out:?}/build"
	step=
}

main "$@"
