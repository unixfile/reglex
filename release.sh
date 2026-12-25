#!/bin/sh
# release.sh: pack reglex and chroma's XML files into a tarball per platform.
# doc/release.md describes it.
set -eu

url=https://github.com/unixfile/reglex
chroma=github.com/alecthomas/chroma/v3
regexp2=github.com/dlclark/regexp2/v2
platforms='linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64'
tmp=

usage() {
	cat <<'USAGE'
Usage:
  release.sh [-f | --force] [PLATFORM...]
  release.sh -h | --help
  release.sh -V | --version

Writes release/reglex-VERSION-OS-ARCH.tar.gz for each PLATFORM, eg
linux/amd64, by default Linux, macOS and Windows, each on amd64 and arm64.
A tarball holds reglex, chroma's lexers and themes as XML, and the licenses
of reglex, chroma, Pygments, regexp2 and Go. It refuses a tree with uncommitted
changes and a commit that origin lacks.

Options:
  -f --force    Build all the same, and mark the version -dirty or add
                the line pushed=no to what reglex -V prints. A tagged
                commit is refused still.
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

# pack PLATFORM SOURCE VERSION FLAGS: build SOURCE for PLATFORM with the
# linker's FLAGS and write its tarball.
pack() {
	local platform="$1" source="$2" version="$3" flags="$4"
	local os="${1%/*}" arch="${1#*/}" exe='' module='' regex='' goroot='' stage='' name=''
	name=reglex-$version-$os-$arch.tar
	stage=$tmp/$os-$arch
	[ "$os" != windows ] || exe=.exe
	mkdir -p -- "$stage/reglex/lexers" "$stage/reglex/styles" "$stage/reglex/licenses"
	(cd -- "$source" && CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
		go build -trimpath -buildvcs=true -ldflags="$flags" -o "$stage/reglex/reglex$exe" .) ||
		error 5 "reglex does not build for $platform"
	module=$(cd -- "$source" && go list -m -f '{{.Dir}}' "$chroma")
	regex=$(cd -- "$source" && go list -m -f '{{.Dir}}' "$regexp2")
	goroot=$(cd -- "$source" && go env GOROOT)
	cp -- "$source/LICENSE" "$stage/reglex/"
	cp -- "$module/COPYING" "$stage/reglex/licenses/chroma"
	cp -- "$source/licenses/pygments" "$stage/reglex/licenses/pygments"
	cp -- "$regex/LICENSE" "$stage/reglex/licenses/regexp2"
	cp -- "$regex/ATTRIB" "$stage/reglex/licenses/regexp2-attrib"
	cp -- "$goroot/LICENSE" "$stage/reglex/licenses/go"
	cp -- "$module"/lexers/embedded/*.xml "$stage/reglex/lexers/"
	cp -- "$module"/styles/*.xml "$stage/reglex/styles/"
	tar --sort=name --mtime="@$(git log -1 --format=%ct)" --owner=0 --group=0 --numeric-owner \
		--mode='u=rwX,go=rX' -C "$stage" -cf "release/$name.part" reglex
	gzip -9n <"release/$name.part" >"release/$name.gz.part"
	rm -- "release/$name.part"
	mv -- "release/$name.gz.part" "release/$name.gz"
	printf 'release/%s.gz\n' "$name"
}

main() {
	local force=no version='' source='' flags='' trouble='' platform='' cmd=''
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
	for platform in "$@"; do
		case " $platforms " in
		*" $platform "*) ;;
		*) usage_error "not one of $platforms: $platform" ;;
		esac
	done
	for cmd in go git tar gzip; do
		command -v "$cmd" >/dev/null || error 2 "$cmd: not found"
	done
	cd -- "$(dirname -- "$0")"

	version=$(git describe --tags --always --dirty)
	case $version in
	*-dirty) trouble='the tree has uncommitted changes' ;;
	esac
	if [ -z "$(git branch -r --contains HEAD --list 'origin/*')" ]; then
		trouble="${trouble:+$trouble and }origin lacks the commit"
		flags='-X main.pushed=no'
	fi
	if [ -n "$trouble" ]; then
		[ "$force" = yes ] || error 1 "$trouble; --force builds all the same"
		[ -z "$(git tag --points-at HEAD)" ] || error 1 "$trouble, and the commit is tagged"
		printf 'warning: %s\n' "$trouble" >&2
	fi

	trap cleanup EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	tmp=$(mktemp -d)
	mkdir -p release
	# A clone holds no untracked file that go build would take in.
	source=$tmp/source
	case $version in
	*-dirty) source=$PWD ;;
	*) git clone --quiet --shared . "$source" ;;
	esac
	if [ $# -eq 0 ]; then
		# shellcheck disable=SC2086 # the list is split into words
		set -- $platforms
	fi
	for platform in "$@"; do
		pack "$platform" "$source" "$version" "$flags"
	done
}

main "$@"
