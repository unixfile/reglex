#!/bin/sh
# build.sh: write chroma's lexers, two themes and the list of languages into
# out/ beside index.html. doc/js.md describes the page.
set -eu
cd -- "$(dirname -- "$0")/.."
go build -o demo/out/reglex .
chroma=$(go list -m -f '{{.Dir}}' github.com/alecthomas/chroma/v3)
demo/out/reglex js demo/out "$chroma"/lexers/embedded/*.xml "$chroma"/styles/github.xml "$chroma"/styles/github-dark.xml
rm -- demo/out/reglex
{
	echo 'export default ['
	for f in demo/out/*.js; do
		n=$(sed -nE 's/^export default lexer\("[^"]*", ("[^"]*"),.*/\1/p' "$f")
		[ -z "$n" ] || printf '[%s, "%s"],\n' "$n" "$(basename -- "$f" .js)"
	done | LC_ALL=C sort -f
	echo '];'
} >demo/out/langs.js
echo 'demo/ is ready: python3 -m http.server --bind 127.0.0.1 --directory demo'
