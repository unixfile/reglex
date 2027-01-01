#!/bin/sh
# all.sh: run check.sh and run.sh on a commit unattended and compare both
# with the published results. doc/checks.md describes it.
set -eu
. "${0%/*}/lib.sh"

bench=$repo/bench
out=
left=0

usage() {
	cat <<'USAGE'
Usage:
  all.sh [--rev=REV] [--wait=MIN] [--in-turn] [--all-langs] [--] CORPUS OUT
  all.sh -h | --help
  all.sh -V | --version

Runs bench/check.sh and then bench/run.sh --collector-off on a commit of
reglex, with nobody there, into OUT/checks and OUT/bench. While the machine
is too busy to time, it tries again every 5 minutes. It writes the tables of
both and how they compare with bench/results to OUT/report.txt, and prints
one line that says what came out. Failed checks end it before the timing.

The same command run again goes on where it stopped, eg after a reboot.

It exits 5 when a check or a step failed, 16 when the machine stayed busy
and 34 when a speed or a count is not the published one, by the limits of
bench/table.py.

Options:
  --rev=REV     Take the commit REV [default: HEAD].
  --wait=MIN    Wait at most MIN minutes in all for an idle machine
                [default: 180].
  --in-turn     Give --in-turn to check.sh, for a machine with 16 GB of memory.
  --all-langs   Then time every language that has files in CORPUS once, into
                OUT/langs. The report shows these times and does not judge
                them.
  -h --help     Show this screen.
  -V --version  Show the commit of reglex this script belongs to.
USAGE
}

# result NAME: print the result in the record of OUT/NAME, if it has one.
result() {
	[ ! -e "$out/$1/record.txt" ] || sed -n 's/^result: //p' "$out/$1/record.txt"
}

# part NAME SCRIPT ARG...: run SCRIPT into OUT/NAME, or go on with it, until
# it ends. It returns SCRIPT's exit code, and 5 for a part that failed in an
# earlier call.
part() {
	local name="$1" script="$2" resume='' status=0
	shift 2
	case $(result "$name") in
	ok) return 0 ;;
	failed*) return 5 ;;
	esac
	while :; do
		resume=
		if [ -e "$out/$name/build/ready" ]; then
			resume=--resume
		elif [ -e "$out/$name" ]; then
			# It stopped before its build was done, so there is nothing to keep.
			rm -rf -- "${out:?}/${name:?}"
		fi
		status=0
		"$bench/$script" $resume "$@" "$out/$name" 9>&- || status=$?
		[ "$status" -eq 16 ] || return "$status"
		[ "$left" -ge 5 ] || return 16
		left=$((left - 5))
		sleep 300
	done
}

# tables NAME TITLE: add the tables of OUT/NAME to the report, or why there
# are none.
tables() {
	printf '# %s\n\n' "$2" >>"$out/report.part"
	python3 -I "$bench/table.py" <"$out/$1/record.txt" >>"$out/report.part" 2>&1 || errmsg 5 "no tables of $out/$1, see the report"
	printf '\n' >>"$out/report.part"
}

# compare NAME FILE: add the tables of OUT/NAME to the report, and how it
# compares with FILE of bench/results. It prints that in a few words.
compare() {
	local name="$1" file="$bench/results/$2" status=0
	tables "$name" "$name"
	printf '# %s against the published record\n\n' "$name" >>"$out/report.part"
	python3 -I "$bench/table.py" --against="$file" <"$out/$name/record.txt" >>"$out/report.part" 2>&1 || status=$?
	printf '\n' >>"$out/report.part"
	case $status in
	0) echo same ;;
	34) echo differs ;;
	*) echo 'not comparable' ;;
	esac
}

# ended STATUS WHAT: print WHAT as the last line and exit with STATUS.
ended() {
	if [ "$1" -ne 0 ]; then
		error "$1" "$2"
	fi
	printf '%s\n' "$2"
	exit 0
}

main() {
	local rev=HEAD wait=180 all='' turns='' corpus='' short='' asked='' checks='' speed='' code=0 status=0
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
		--all-langs) all=yes ;;
		--in-turn) turns=--in-turn ;;
		--rev=*) rev=${1#*=} ;;
		--wait=*) wait=${1#*=} ;;
		--rev | --wait)
			[ $# -ge 2 ] || usage_error "missing value: $1"
			asked="$1=$2"
			shift 2
			set -- "$asked" "$@"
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
	case $wait in '' | *[!0-9]*) usage_error "not a number of minutes: $wait" ;; esac
	need git python3 flock
	left=$wait
	corpus=$(absolute "$1")
	out=$(absolute "$2")
	if [ -e "$out" ] && [ ! -e "$out/asked" ]; then
		error 17 "$2 exists"
	fi
	rev=$(commit "$rev")
	short=$(printf '%.7s' "$rev")
	asked="$rev $corpus${turns:+ $turns}${all:+ --all-langs}"
	mkdir -p -- "$out"
	exec 9>"$out/lock"
	flock -n 9 || error 114 "a run still works in $out"
	[ -e "$out/asked" ] || printf '%s\n' "$asked" >"$out/asked"
	[ "$(cat "$out/asked")" = "$asked" ] || error 22 "the run in $out was for $(cat "$out/asked")"

	part checks check.sh $turns --rev="$rev" -- "$corpus" || status=$?
	[ "$status" -eq 0 ] || ended "$status" "$short: the checks: $(result checks), see $out/checks"
	part bench run.sh --collector-off --rev="$rev" -- "$corpus" || status=$?
	[ "$status" -eq 0 ] || ended "$status" "$short: checks ok, the timing: $(result bench), see $out/bench"
	if [ -n "$all" ]; then
		part langs run.sh --all-langs --rounds=1 --rev="$rev" -- "$corpus" || status=$?
		[ "$status" -eq 0 ] || ended "$status" "$short: checks and timing ok, the timing of all languages: $(result langs), see $out/langs"
	fi

	: >"$out/report.part"
	checks=$(compare checks checks.txt)
	speed=$(compare bench bench.txt)
	if [ -n "$all" ]; then
		tables langs 'every language, one round, not judged'
	fi
	mv -- "$out/report.part" "$out/report.txt"
	[ "$checks $speed" = 'same same' ] || code=34
	ended "$code" "$short: no output differs from chroma's; against the published records the counts: $checks, the speed: $speed; see $out/report.txt"
}

main "$@"
