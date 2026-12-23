#!/bin/sh
# check.sh: compare the lexers of a commit with chroma's and record the
# counts. doc/checks.md describes it.
set -eu
. "${0%/*}/lib.sh"

usage() {
	cat <<'EOF'
Usage:
  check.sh [--rev=REV] [--] CORPUS OUT
  check.sh -h | --help
  check.sh -V | --version

Runs reglex's tests on the instructions, the generated Go and the C of a
commit, and compares each with chroma on the files of published projects,
up to 40 and up to 600 of a language. It writes the result to the new
directory OUT: record.txt, which says what ran, on what and the counts, and
the log of each run. A text on which a lexer differs from chroma is kept
whole in OUT/LOG.record.texts. It fetches the projects into CORPUS, 7.5 GB,
where they are missing, and fails if a file it reads is not the one summed
in testdata/corpus/SUMS. bench/table.py makes a table of the record.

Options:
  --rev=REV     Check the commit REV [default: HEAD].
  -h --help     Show this screen.
  -V --version  Show the commit of reglex this script belongs to.
EOF
}

# tests SIDE TAGS RUN LOG ARG...: run go test in the current directory and
# record its counts in LOG.record. It fails if a test does.
tests() {
	local side="$1" tags="$2" run="$3" log="$4" status=0
	shift 4
	printf 'side: %s\nrun: %s\n' "$side" "$run" >"$log.record"
	REGLEX_RECORD=$log.record go test -tags "$tags" -count=1 -v -timeout 7200s "$@" . >"$log" 2>&1 || status=1
	{
		printf 'tests.passed: %s\n' "$(grep -c '^--- PASS' "$log" || true)"
		printf 'tests.failed: %s\n' "$(names FAIL "$log")"
		printf 'tests.skipped: %s\n' "$(names SKIP "$log")"
	} >>"$log.record"
	return "$status"
}

# side SIDE TAGS CORPUS OUT: run the suite and TestCorpus on a side.
side() {
	local side="$1" tags="$2" corpus="$3" out="$4" n='' status=0
	tests "$side" "$tags" suite "$out/$side.log" &
	wait $! || status=1
	for n in 40 600; do
		REGLEX_CORPUS=$corpus REGLEX_CORPUS_FILES=$n \
			tests "$side" "$tags" "corpus, $n files" "$out/$side-corpus-$n.log" -run '^TestCorpus$' &
		wait $! || status=1
	done
	return "$status"
}

# names RESULT LOG: print the tests that ended in RESULT, on one line.
names() {
	awk -v r="$1:" '$1 == "---" && $2 == r && /^---/ { printf "%s%s", s, $3; s = " " }' "$2"
}

main() {
	local rev=HEAD corpus='' out='' tree='' failed='' vm='' go='' c='' f='' args="$*"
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
	need go git "${CC:-cc}" ar tar awk
	corpus=$(absolute "$1")
	out=$(absolute "$2")
	[ ! -e "$out" ] || error 17 "$2 exists"
	rev=$(commit "$rev")

	mkdir -p -- "$out"
	step="export $rev"
	tree=$out/build/new
	on_exit
	record=$out/record.txt
	export_rev "$rev" "$tree"
	begin checks "$rev" "$tree" "bench/check.sh $args"
	step="fetch the corpus"
	"$tree/testdata/corpus/fetch.sh" "$corpus"
	step="build $rev"
	write_lexers "$tree" "$out/build.log"
	step="run the tests"
	cd -- "$tree"
	# The three at once save most of the time, but under their load chroma
	# gives up on some more texts, which are then left out.
	side instructions '' "$corpus" "$out" &
	vm=$!
	side Go gen "$corpus" "$out" &
	go=$!
	side C c "$corpus" "$out" &
	c=$!
	wait "$vm" || failed='the tests on the instructions'
	wait "$go" || failed="$failed${failed:+, }the tests on the Go"
	wait "$c" || failed="$failed${failed:+, }the tests on the C"
	for f in instructions Go C; do
		cat -- "$out/$f.log.record" "$out/$f-corpus-40.log.record" "$out/$f-corpus-600.log.record" >>"$record"
		rm -- "$out/$f.log.record" "$out/$f-corpus-40.log.record" "$out/$f-corpus-600.log.record"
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
