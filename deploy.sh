#!/bin/sh
# deploy.sh: build the page from this commit, with the downloads of a
# release, check it and upload it to Cloudflare Pages.
# doc/site.md describes it.
set -eu

url=https://github.com/unixfile/reglex
project=reglex
# The newest that runs on Node 22.0.
wrangler=wrangler@4.172.1
tmp=

usage() {
	cat <<'USAGE'
Usage:
  deploy.sh [-n | --dry-run] [-f | --force] [--release=VERSION]
  deploy.sh -h | --help
  deploy.sh -V | --version

Builds the page from this commit, with the command, the lexers and the
archives that release.sh wrote for VERSION into release/. Then it runs the
page's tests and uploads the page to Cloudflare Pages.

It refuses a tree with uncommitted changes and a commit that origin lacks,
of the page and of the release.

Options:
  -n --dry-run       Build and check the page, and upload nothing.
  -f --force         Deploy such a tree or commit all the same.
  --release=VERSION  The release to offer, by default the latest tag.
  -h --help          Show this screen.
  -V --version       Show the commit of reglex this script belongs to.

Environment:
  CLOUDFLARE_API_TOKEN   a token that may edit Cloudflare Pages
  CLOUDFLARE_ACCOUNT_ID  the account, if the token reaches several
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

# field NAME: print the value of NAME in the release's VERSION.
field() {
	sed -n "s/^$1=//p" release/site/VERSION
}

main() {
	local force=no dry=no want='' have='' rev='' pushed='' trouble='' token='' cmd='' source='' dirty=false platform='' root=''
	unset CDPATH
	# Only the upload gets the token.
	token=${CLOUDFLARE_API_TOKEN:-}
	unset CLOUDFLARE_API_TOKEN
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
		-n | --dry-run) dry=yes ;;
		-f | --force) force=yes ;;
		--release=*) want=${1#*=} ;;
		--release)
			[ $# -ge 2 ] || usage_error "missing value: $1"
			want=$2
			shift
			;;
		*) usage_error "unknown argument: $1" ;;
		esac
		shift
	done
	for cmd in go git tar sha256sum npx; do
		command -v "$cmd" >/dev/null || error 2 "$cmd: not found"
	done
	cd -- "$(dirname -- "$0")"
	root=$PWD

	if [ -z "$want" ]; then
		want=$(git describe --tags --abbrev=0 2>/dev/null) ||
			error 2 'no version is tagged; name what release/ holds with --release=VERSION'
	fi
	[ -e release/site/VERSION ] || error 2 "no release/site: run ./release.sh on $want"
	have=$(field version)
	[ "$have" = "$want" ] || error 2 "release/ holds $have, not $want: run ./release.sh on $want"
	rev=$(field rev)
	pushed=$(field pushed)

	if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
		dirty=true
		trouble='the tree has uncommitted changes'
	fi
	[ -n "$(git branch -r --contains HEAD --list 'origin/*')" ] ||
		trouble="${trouble:+$trouble, }origin lacks the commit"
	[ "$pushed" != no ] ||
		trouble="${trouble:+$trouble, }release $have was built before its commit was pushed"
	if [ -n "$trouble" ]; then
		[ "$force" = yes ] || error 1 "$trouble; --force deploys all the same"
		printf 'warning: %s\n' "$trouble" >&2
	fi
	[ "$dry" = yes ] || [ -n "$token" ] || error 2 'CLOUDFLARE_API_TOKEN is not set'

	trap cleanup EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	tmp=$(mktemp -d)
	(cd release && sha256sum --check --quiet SHA256SUMS >&2) ||
		error 5 'a file in release/ is not the one release.sh wrote'
	platform=$(go env GOOS)-$(go env GOARCH)
	tar -xzf "release/reglex-$have-$platform.tar.gz" -C "$tmp"
	git show "$rev:doc/bench.md" >"$tmp/bench.md"
	# v0.3.0 was tagged before its doc had the speed of each call.
	grep -q '^## Each way to use it' "$tmp/bench.md" || git show HEAD:doc/bench.md >"$tmp/bench.md"
	# A clone holds no untracked file.
	source=$tmp/source
	if [ "$dirty" = true ]; then
		source=$root
	else
		git clone --quiet --shared . "$source"
	fi

	(cd -- "$source" && go run -buildvcs=false ./site --from="$root/release/site" \
		--archives="$root/release" --fonts="$root/site/fonts" --figures="$tmp/bench.md" \
		--time="$(git log -1 --format=%ct "$rev")" --commit="$(git rev-parse HEAD)" "$tmp/reglex/reglex" "$tmp/page") >&2 ||
		error 5 'the page does not build'
	(cd -- "$source" && REGLEX_PAGE=$tmp/page REGLEX_PAGE_COMMAND=$tmp/reglex/reglex \
		REGLEX_PAGE_FIGURES=$tmp/bench.md go test -count=1 ./site) >&2 ||
		error 5 'the page fails its tests'
	printf 'version=%s\nrev=%s\n' "$have" "$(git rev-parse HEAD)"
	if [ "$dry" = yes ]; then
		echo 'nothing is uploaded' >&2
		return
	fi

	# Outside the repository, Wrangler sends no commit message along. The
	# first call installs it, and the install scripts see no token.
	cd -- "$tmp"
	export WRANGLER_SEND_METRICS=false
	npx --yes "$wrangler" --version >/dev/null || error 5 "$wrangler does not run"
	CLOUDFLARE_API_TOKEN=$token npx --yes "$wrangler" pages deploy page \
		--project-name="$project" --branch=master \
		--commit-hash="$(git -C "$root" rev-parse HEAD)" --commit-dirty="$dirty" ||
		error 5 'the upload failed'
}

main "$@"
