#!/bin/sh
# release.sh: pack reglex into a tarball per platform, and every lexer as C,
# as JavaScript, as WebAssembly and as Python and Ruby packages, and write the
# page or one of the Go modules reglex-go and reglex-compact.
# doc/release.md describes it.
set -eu

url=https://github.com/unixfile/reglex
chroma=github.com/alecthomas/chroma/v3
regexp2=github.com/dlclark/regexp2/v2
platforms='linux/amd64 linux/arm64 windows/amd64 windows/arm64'
# Cloudflare Pages serves no file over 25 MiB.
max_bytes=26214400
tmp=

usage() {
	cat <<'USAGE'
Usage:
  release.sh [-f | --force] [ARTIFACT...]
  release.sh -h | --help
  release.sh -V | --version

Writes each ARTIFACT into release/, by default all, and SHA256SUMS, the sums
of the files it wrote. An ARTIFACT is:

  OS/ARCH  reglex-VERSION-OS-ARCH.tar.gz: the command for a platform, one of
           linux and windows on amd64 and arm64, with the licenses
           of reglex, chroma, Pygments, regexp2 and Go
  c        reglex-VERSION-c.tar.xz: every lexer as C, with the runtime
  js       reglex-VERSION-js.tar.gz: every lexer as JavaScript, with the
           runtime
  npm      reglex-VERSION-npm.tgz: the same as an npm package, with types,
           which npm publish takes
  wasm     reglex-VERSION-wasm-npm.tgz: every lexer as WebAssembly, as the npm
           package reglex-wasm; wasm/package.py has the compiler it takes,
           and wasm-opt of Binaryen makes it smaller
  python   reglex-NUMBER-py3-none-*.whl: every lexer as a Python package, for
           Linux on amd64 and arm64 and for Windows on amd64; python/wheel.py
           has the compilers it takes
  ruby     reglex-NUMBER-*-linux-gnu.gem: the Python packages for Linux as
           Ruby gems; it brings python along
  go       reglex-go/, the Go module with every lexer finished, for its own
           repository; it is not among the files built by default, and
           SHA256SUMS leaves it out
  compact  reglex-compact/, the Go module with every lexer as packed rules, for
           its own repository, in the same way
  site     site/, the page that offers all of these, and each lexer alone;
           it brings the others along

NUMBER is VERSION without its v. Each archive holds a file VERSION, which
names the commit it was built from.
release.sh refuses a tree with uncommitted changes, a commit that origin
lacks and a file over 25 MiB.

Options:
  -f --force    Build all the same, and mark the version -dirty or add
                the line pushed=no to VERSION and to what reglex -V
                prints. A tagged commit is refused still.
  -h --help     Show this screen.
  -V --version  Show the commit of reglex this script belongs to.
USAGE
}

error() {
	errmsg "$@"
	exit "$1"
}

errmsg() {
	local code="$1"
	shift
	printf 'E%s: %s\n' "$code" "$*" >&2
}

usage_error() {
	errmsg 22 "$*"
	usage >&2
	exit 22
}

cleanup() {
	[ -z "$tmp" ] || rm -rf -- "${tmp:?}"
}

# build PLATFORM SOURCE FLAGS OUT: build the command from SOURCE for PLATFORM,
# or for this machine if it is empty, with the linker's FLAGS as OUT.
build() {
	(cd -- "$2" && CGO_ENABLED=0 GOOS=${1%/*} GOARCH=${1#*/} \
		go build -trimpath -buildvcs=true -ldflags="$3" -o "$4" .) ||
		error 5 "reglex does not build${1:+ for $1}"
}

# archive STAGE NAME: write the directory STAGE as release/NAME, a .tar.gz,
# a .tgz or a .tar.xz, whose bytes depend on the files and the commit alone.
archive() {
	local stage="$1" name="$2" part="release/$2.part" size=0
	tar --sort=name --mtime="@$(git log -1 --format=%ct)" --owner=0 --group=0 --numeric-owner \
		--mode='u=rwX,go=rX' -C "${stage%/*}" -cf "$part.tar" "${stage##*/}"
	case $name in
	*.gz | *.tgz) gzip -9n <"$part.tar" >"$part" ;;
	*.xz) xz -9e -T1 <"$part.tar" >"$part" ;;
	esac
	rm -- "$part.tar"
	size=$(wc -c <"$part")
	if [ "$size" -gt "$max_bytes" ]; then
		rm -- "$part"
		error 27 "release/$name has $size bytes, over the $max_bytes that Cloudflare Pages takes"
	fi
	mv -- "$part" "release/$name"
	printf 'release/%s\n' "$name"
	printf '%s\n' "$name" >>"$tmp/names"
}

# pack_command PLATFORM SOURCE VERSION FLAGS: build the command for PLATFORM
# and write its tarball.
pack_command() {
	local platform="$1" source="$2" version="$3" flags="$4"
	local os="${1%/*}" name='' exe='' module='' regex='' goroot='' stage=''
	name=$os-${platform#*/}
	stage=$tmp/$name/reglex
	[ "$os" != windows ] || exe=.exe
	mkdir -p -- "$stage/licenses"
	build "$platform" "$source" "$flags" "$stage/reglex$exe"
	module=$(cd -- "$source" && go list -m -f '{{.Dir}}' "$chroma")
	regex=$(cd -- "$source" && go list -m -f '{{.Dir}}' "$regexp2")
	goroot=$(cd -- "$source" && go env GOROOT)
	cp -- "$tmp/VERSION" "$source/LICENSE" "$stage/"
	cp -- "$module/COPYING" "$stage/licenses/chroma"
	cp -- "$source/licenses/pygments" "$stage/licenses/pygments"
	cp -- "$regex/LICENSE" "$stage/licenses/regexp2"
	cp -- "$regex/ATTRIB" "$stage/licenses/regexp2-attrib"
	cp -- "$goroot/LICENSE" "$stage/licenses/go"
	archive "$stage" "reglex-$version-$name.tar.gz"
}

# pack_lexers TARGET VERSION: write every lexer as TARGET, c or js, and their
# archive.
pack_lexers() {
	local target="$1" version="$2" stage="$tmp/reglex-$1" suffix=gz
	# gzip leaves the C within a tenth of max_bytes.
	[ "$target" != c ] || suffix=xz
	"$tmp/reglex" "$target" --all "$stage" ||
		error 5 "reglex does not write the lexers as $target"
	cp -- "$tmp/VERSION" "$stage/"
	archive "$stage" "reglex-$version-$target.tar.$suffix"
}

# write_meta DIR VERSION STAGE: write the package.json and README.md of DIR into
# STAGE, with VERSION and chroma's version. npm takes a semver alone, so a commit
# without a tag becomes 0.0.0-COMMIT.
write_meta() {
	local semver="${2#v}" of='' home=https://github.com/alecthomas/chroma
	of=$(sed -n 's/^chroma=//p' "$tmp/VERSION")
	case $2 in
	v[0-9]*) ;;
	*) semver=0.0.0-g$2 ;;
	esac
	sed "s/^  \"version\": \"0\.0\.0\",/  \"version\": \"$semver\",\\
  \"chroma\": \"$of\",/" "$1/package.json" >"$3/package.json"
	sed "s|\[chroma\]($home)|[chroma $of]($home/tree/$of)|" "$1/README.md" >"$3/README.md"
}

# pack_npm SOURCE VERSION: write every lexer as JavaScript as an npm package.
pack_npm() {
	local source="$1" version="$2" stage="$tmp/npm/package"
	mkdir -p -- "$stage"
	"$tmp/reglex" js --all "$stage" ||
		error 5 'reglex does not write the lexers for npm'
	cp -- "$tmp/VERSION" "$source/LICENSE" "$source"/npm/*.d.ts "$stage/"
	write_meta "$source/npm" "$version" "$stage"
	archive "$stage" "reglex-$version-npm.tgz"
}

# write_module NAME DIR SOURCE VERSION: write the Go module NAME with the
# package.py in DIR of SOURCE. It needs reglex at VERSION, or in this directory
# if that is no tag.
write_module() {
	local name="$1" dir="$2" source="$3" version="$4" root="$PWD" local_dir=yes
	! git describe --tags --exact-match >/dev/null 2>&1 || local_dir=
	rm -rf -- "release/${name:?}.part"
	"$source/$dir/package.py" ${local_dir:+"--reglex-dir=$root"} "$tmp/reglex" "release/$name.part" \
		"$([ -n "$local_dir" ] && echo v0.0.0 || echo "$version")" ||
		error 5 "the module $name does not build"
	rm -rf -- "release/${name:?}"
	mv -- "release/$name.part" "release/$name"
	echo "release/$name"
}

# pack_wasm SOURCE VERSION: write every lexer as WebAssembly as an npm package.
pack_wasm() {
	local source="$1" version="$2" stage="$tmp/wasm/package"
	"$source/wasm/package.py" --wasm-opt "$tmp/reglex" "$stage" ||
		error 5 'the package reglex-wasm does not build'
	cp -- "$tmp/VERSION" "$source/LICENSE" "$stage/"
	write_meta "$source/wasm" "$version" "$stage"
	archive "$stage" "reglex-$version-wasm-npm.tgz"
}

# pack_python SOURCE: write every lexer as Python packages. Python names them
# by its own rules, so they do not go through archive.
pack_python() {
	local source="$1" platform='' file=''
	for platform in linux-amd64 linux-arm64 windows-amd64; do
		file=$("$source/python/wheel.py" "$platform" "$tmp/reglex" release) ||
			error 5 "the Python package for $platform does not build"
		[ "$(wc -c <"$file")" -le "$max_bytes" ] || error 27 "$file is over the size limit"
		printf '%s\n' "$file"
		printf '%s\n' "${file##*/}" >>"$tmp/names"
	done
}

# pack_ruby SOURCE: make Ruby gems of the Python packages for Linux that this
# run wrote.
pack_ruby() {
	local source="$1" wheel='' file=''
	# shellcheck disable=SC2013 # a name has no blanks, and the loop adds lines
	for wheel in $(grep 'linux.*\.whl$' "$tmp/names"); do
		file=$("$source/ruby/gem.rb" "release/$wheel" release) ||
			error 5 "the gem from $wheel does not build"
		file=release/${file##*/}
		[ "$(wc -c <"$file")" -le "$max_bytes" ] || error 27 "$file is over the size limit"
		printf '%s\n' "$file"
		printf '%s\n' "${file##*/}" >>"$tmp/names"
	done
}

# write_site SOURCE: write the page into release/site, with the archives
# there.
write_site() {
	local source="$1" root="$PWD" new="$PWD/release/site.part"
	rm -rf -- "${new:?}"
	(cd -- "$source" && go run -buildvcs=false ./site --time="$(git log -1 --format=%ct)" \
		--fonts="$root/site/fonts" --archives="$root/release" "$tmp/reglex" "$new") >/dev/null ||
		error 5 'the page does not build'
	rm -rf -- release/site
	mv -- "$new" release/site
	echo release/site
	(cd release && find site -type f) >>"$tmp/names"
}

main() {
	local force=no all=no version='' source='' flags='' trouble='' artifact='' cmd='' heading=''
	unset CDPATH
	while [ $# -gt 0 ]; do
		case $1 in
		-h | --help)
			usage
			exit 0
			;;
		-V | --version)
			cd -- "$(dirname -- "$0")"
			printf 'url=%s\nrev=%s\nversion=%s\n' "$url" \
				"$(git rev-parse HEAD)" "$(git describe --tags --always --dirty)"
			exit 0
			;;
		-f | --force) force=yes ;;
		--)
			shift
			break
			;;
		-*) usage_error "unknown flag: $1" ;;
		*) break ;;
		esac
		shift
	done
	for artifact in "$@"; do
		case " $platforms c js npm wasm python ruby go compact site " in
		*" $artifact "*) ;;
		*) usage_error "not one of $platforms c js npm wasm python ruby go compact site: $artifact" ;;
		esac
	done
	for cmd in go git tar gzip xz sha256sum; do
		command -v "$cmd" >/dev/null || error 2 "$cmd: not found"
	done
	cd -- "$(dirname -- "$0")"

	version=$(git describe --tags --always --dirty)
	flags="-X main.described=$version"
	case $version in
	*-dirty) trouble='the tree has uncommitted changes' ;;
	esac
	if [ -z "$(git branch -r --contains HEAD --list 'origin/*')" ]; then
		trouble="${trouble:+$trouble and }origin lacks the commit"
		flags="$flags -X main.pushed=no"
	fi
	if [ -n "$trouble" ]; then
		[ "$force" = yes ] || error 1 "$trouble; --force builds all the same"
		[ -z "$(git tag --points-at HEAD)" ] || error 1 "$trouble, and the commit is tagged"
		printf 'warning: %s\n' "$trouble" >&2
	fi

	if git describe --tags --exact-match >/dev/null 2>&1; then
		heading=$(git show HEAD:CHANGELOG.md | sed -n '/^## /{s/^## //p;q;}')
		[ "$heading" = "${version%-dirty}" ] ||
			error 1 "CHANGELOG.md starts with $heading, not with the tag ${version%-dirty}"
		of=$(go list -m -f '{{.Version}}' "$chroma")
		git show HEAD:CHANGELOG.md | awk '/^## / { n++ } n == 1' | grep -qF "chroma $of" ||
			error 1 "CHANGELOG.md does not say that $heading is of chroma $of"
	fi

	trap cleanup EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	tmp=$(mktemp -d)
	: >"$tmp/names"
	mkdir -p release
	# A clone holds no untracked file that go build would take in.
	source=$tmp/source
	case $version in
	*-dirty) source=$PWD ;;
	*) git clone --quiet --shared . "$source" ;;
	esac
	build '' "$source" "$flags" "$tmp/reglex"
	"$tmp/reglex" -V >"$tmp/VERSION"
	case " $* " in
	'  ' | *' site '*) all=yes ;;
	esac
	if [ "$all" = yes ]; then
		# shellcheck disable=SC2086 # the list is split into words
		set -- $platforms c js npm wasm python ruby site
	fi
	for artifact in "$@"; do
		case $artifact in
		site) write_site "$source" ;;
		go) write_module reglex-go golexers "$source" "$version" ;;
		compact) write_module reglex-compact compact "$source" "$version" ;;
		*/*) pack_command "$artifact" "$source" "$version" "$flags" ;;
		npm) pack_npm "$source" "$version" ;;
		wasm) pack_wasm "$source" "$version" ;;
		python) grep -q '\.whl$' "$tmp/names" || pack_python "$source" ;;
		ruby)
			grep -q '\.whl$' "$tmp/names" || pack_python "$source"
			pack_ruby "$source"
			;;
		*) pack_lexers "$artifact" "$version" ;;
		esac
	done
	[ -s "$tmp/names" ] || return 0
	# shellcheck disable=SC2046 # a name has no blanks
	(cd release && sha256sum -- $(LC_ALL=C sort -u "$tmp/names") >SHA256SUMS.part &&
		mv -- SHA256SUMS.part SHA256SUMS)
	echo release/SHA256SUMS
}

main "$@"
