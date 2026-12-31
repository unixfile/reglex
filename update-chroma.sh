#!/bin/sh
# update-chroma.sh: take reglex to another chroma release and report what
# changed. doc/update.md describes it.
set -eu

mod=github.com/alecthomas/chroma
out=update

usage() {
	cat <<'EOF'
Usage:
  update-chroma.sh [--no-suites] [VERSION]
  update-chroma.sh -h | --help
  update-chroma.sh -V | --version

Takes reglex to chroma VERSION, eg v3.1.1, by default the latest stable
release: updates go.mod, go.sum and the XML files in chroma/, compares the instructions of every
lexer before and after, checks the departures and runs the tests on
the instructions, the packed rules, the generated Go and the C. It writes update/report.txt
and stops at the first failure. It commits nothing.

Options:
  --no-suites   Stop after the departures, before the tests.
  -h --help     Show this screen.
  -V --version  Show the commit of reglex this script belongs to.
EOF
}

error() {
	local code="$1"
	shift
	printf 'E%s: %s\n' "$code" "$*" >&2
	exit "$code"
}

usage_error() {
	printf 'E22: %s\n' "$*" >&2
	usage >&2
	exit 22
}

say() {
	printf '%s\n' "$*" | tee -a "$out/report.txt"
}

# latest prints the newest tag without a pre-release suffix, over all major
# versions.
latest() {
	local tags=
	tags=$(git ls-remote --tags --refs "https://$mod") || error 5 "cannot list chroma's tags"
	printf '%s\n' "$tags" | sed -nE 's|.*refs/tags/(v[0-9]+\.[0-9]+\.[0-9]+)$|\1|p' | sort -V | tail -n 1
}

# renew FROM TO: make the XML files in TO those of FROM.
renew() {
	local from="$1" to="$2" f=
	for f in "${to:?}"/*.xml; do
		[ -e "$from/${f##*/}" ] || rm -- "$f"
	done
	for f in "$from"/*.xml; do
		cat <"$f" >"$to/${f##*/}" # the module cache's files are read-only
	done
}

# dump writes the instructions of every lexer in chroma/ to $out/$1, and
# the names of the XML files to $out/$1.names.
dump() {
	local side="$1"
	mkdir -p "$out/$side"
	(cd chroma/lexers && printf '%s\n' *.xml) | LC_ALL=C sort >"$out/$side.names"
	go run . dump --all "$out/$side" || error 22 "an XML file of the $side chroma does not translate"
}

# check runs the tests $3... with the tags $2 and reports the counts the
# checks log. The log is $out/$1.log.
check() {
	local name="$1" tags="$2"
	shift 2
	if ! go test -tags "$tags" -count=1 -v -timeout 7200s "$@" . >"$out/$name.log" 2>&1; then
		grep -E '^ *--- FAIL|differs on|panic:' "$out/$name.log" | head -n 20 >&2 || true
		error 5 "$name: tests failed, see $out/$name.log"
	fi
	say "$name: passed"
	awk '/^=== RUN/ { t = $3 } /comparisons,|rules at/ { sub(/^ *[a-z_]+\.go:[0-9]+: /, ""); print "  " t ": " $0 }' "$out/$name.log" | tee -a "$out/report.txt"
}

compare() {
	local only=
	LC_ALL=C comm -13 "$out/old.names" "$out/new.names" | sed 's/^/  added: /' >"$out/names"
	LC_ALL=C comm -23 "$out/old.names" "$out/new.names" | sed 's/^/  removed: /' >>"$out/names"
	say "XML files: $(wc -l <"$out/old.names") before, $(wc -l <"$out/new.names") after"
	tee -a "$out/report.txt" <"$out/names"
	diff -r "$out/old" "$out/new" >"$out/instructions.diff" || [ $? -eq 1 ]
	only=$(diff -rq "$out/old" "$out/new" | sed -nE 's|^Files .*/([^/]+)\.rlx and .*|\1|p') || true
	say "Lexers whose instructions changed: $(printf '%s' "$only" | grep -c . || true), in $out/instructions.diff"
	[ -z "$only" ] || printf '%s\n' "$only" | sed 's/^/  /' | tee -a "$out/report.txt"
}

main() {
	local suites=yes version='' old='' module='' cmd=''
	while [ $# -gt 0 ]; do
		case $1 in
		-h | --help)
			usage
			exit 0
			;;
		-V | --version)
			printf 'url=https://github.com/unixfile/reglex\nrev=%s\nversion=%s\n' \
				"$(git -C "${0%/*}" rev-parse HEAD)" "$(git -C "${0%/*}" describe --tags --always --dirty)"
			exit 0
			;;
		--no-suites) suites=no ;;
		-*) usage_error "unknown flag: $1" ;;
		*)
			[ -z "$version" ] || usage_error "unknown argument: $1"
			version=$1
			;;
		esac
		shift
	done
	for cmd in go git cc ar diff; do
		command -v "$cmd" >/dev/null || error 2 "$cmd: not found"
	done
	unset CDPATH
	cd -- "$(dirname -- "$0")"
	if [ -e "$out" ]; then
		error 17 "$out/ exists: move it away, since it may hold an earlier report"
	fi
	major=$(sed -nE "s|^.*$mod/(v[0-9]+) v.*|\\1|p" go.mod)
	old=$(go list -m -f '{{.Version}}' "$mod/$major")
	[ -n "$version" ] || version=$(latest)
	case $version in
	"$major".*.*) ;;
	v*.*.*) error 95 "chroma $version is module $mod/${version%%.*}, not $major: change the imports first" ;;
	*) usage_error "not a version: $version" ;;
	esac
	if [ "$version" = "$old" ]; then
		echo "reglex is at chroma $old already"
		exit 0
	fi

	mkdir -p "$out"
	say "chroma $old to $version, $(date +%F), $(sed -n 's/^model name[^:]*: //p' /proc/cpuinfo | head -n 1)"
	dump old
	go get "$mod/$major@$version"
	# -e, since tidy also reads the files with the tag gen, whose package
	# lexers/all git does not hold. The builds below find a real gap.
	go mod tidy -e 2>"$out/tidy.log"
	say "regexp2 $(go list -m -f '{{.Version}}' github.com/dlclark/regexp2/v2)"
	module=$(go list -m -f '{{.Dir}}' "$mod/$major")
	renew "$module/lexers/embedded" chroma/lexers
	renew "$module/styles" chroma/styles
	# the lexers that chroma writes in Go, for the packed rules
	REGLEX_UPDATE=1 go test -count=1 -run '^(TestChromasFiles|TestRulesByHand)$' ./compact >"$out/compact.log" 2>&1 || error 5 "cannot renew compact/, see $out/compact.log"
	dump new
	compare
	check departures '' -run '^TestDepartures$'
	if [ "$suites" = no ]; then
		say "The four checks did not run."
		exit 0
	fi
	check instructions ''
	check packed compact
	mkdir -p lexers clexers
	REGLEX_GO=$PWD/lexers go test -count=1 -run '^TestWriteGo$' . >"$out/write.log" 2>&1 || error 5 "cannot write the Go, see $out/write.log"
	check go gen
	REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 7200s . >"$out/write.log" 2>&1 || error 5 "cannot write the C, see $out/write.log"
	check c c
	say "All checks passed. doc/update.md says what to commit and record."
}

main "$@"
