#!/bin/sh
# check.sh: the pipeline's checks, minutes long: the lexers as instructions
# and as JavaScript, and those of 25 languages as C built by gcc and by
# clang, compared with chroma on chroma's samples. bench/check.sh runs every
# check.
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
	files=$(gofmt -l -- *.go rt native)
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

write_js() {
	local xml=''
	xml=$(go list -m -f '{{.Dir}}' github.com/alecthomas/chroma/v3)/lexers/embedded
	./reglex js jslexers "$xml"/*.xml
}

step format formatted
step vet go vet . ./rt
step build go build -o reglex .
step instructions go test -count=1 -skip '^(TestCross|TestRules|TestDepartures)$' .
for cc in gcc clang; do
	step "write C, $cc" write_c "$cc"
	step "check C, $cc" env CC="$cc" REGLEX_LANGS="$langs" go test -tags c -count=1 -run '^TestSamples$' .
done
step 'write JavaScript' write_js
step 'check JavaScript' go test -tags node -count=1 -run '^(TestSamples|TestJS.*)$' .
