#!/bin/sh
# check.sh [text]: the pipeline's checks, minutes long: the lexers as instructions,
# as JavaScript and as packed rules, and those of 25 languages as C built by gcc
# and by clang, compared with chroma on chroma's samples, and the Python,
# Ruby and wasm packages.
# With text, only the tests of the docs and the page, under a minute or two.
# bench/check.sh runs every check.
set -eu
cd -- "${0%/*}/.."
langs='Bash,C,C#,C++,CSS,Docker,Go,HTML,Java,JavaScript,JSON,Kotlin,Lua,Makefile,markdown,MySQL,Nix,PHP,Python,Ruby,Rust,TOML,TypeScript,XML,YAML'

# step NAME COMMAND...: run COMMAND and print its seconds.
step() {
	local name="$1" start='' status=0
	shift
	start=$(date +%s)
	"$@" || status=$?
	printf '%s: %s s, exit %s\n' "$name" "$(($(date +%s) - start))" "$status"
	return "$status"
}

formatted() {
	local files=''
	files=$(gofmt -l -- *.go rt native site compact)
	[ -z "$files" ] || {
		printf 'not formatted: %s\n' "$files" >&2
		return 1
	}
}

# write_c CC: write the lexers of langs as C into clexers and build them
# with CC.
write_c() {
	rm -rf clexers
	CC=$1 REGLEX_LANGS=$langs REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' .
}

text() {
	step 'check the docs' go test -count=1 -run '^(TestDoc.*|TestReadme.*|Test.*UsageIsDocopt)$' .
	step 'check the page' go test -count=1 ./site
}

case $#:${1-} in
0:) ;;
1:text)
	text
	exit
	;;
*)
	echo 'E22: usage: check.sh [text]' >&2
	exit 22
	;;
esac

step format formatted
step vet go vet . ./rt ./site
# chroma's own files there leave out the names of fields.
step 'vet compact' go vet -composites=false ./compact
step build go build -o reglex .
step instructions go test -count=1 -skip '^(TestCross|TestRules|TestDepartures)$' .
step 'check the packed rules' go test -tags compact -count=1 -run '^(TestSamples|TestCompactTogether|TestFallback|TestChromasFiles|TestRulesByHand)$' . ./compact
for cc in gcc clang; do
	step "write C, $cc" write_c "$cc"
	step "check C, $cc" env CC="$cc" REGLEX_LANGS="$langs" go test -tags c -count=1 -run '^(TestSamples|TestNativeHTML.*)$' .
done
step 'write JavaScript' ./reglex js --all jslexers
step 'check JavaScript' go test -tags node -count=1 -run '^(TestSamples|TestJS.*)$' .
step 'check packages' go test -tags packages -count=1 -run '^TestPackages$' .
step 'check the page' go test -count=1 ./site
