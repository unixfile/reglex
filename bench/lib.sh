# shellcheck shell=sh
# lib.sh: what run.sh, compare.sh, check.sh and all.sh share.

unset CDPATH
repo=$(cd -- "${0%/*}/.." && pwd)
record=
step=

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

version() {
	printf 'url=https://github.com/unixfile/reglex\nrev=%s\nversion=%s\n' \
		"$(git -C "$repo" rev-parse HEAD)" "$(git -C "$repo" describe --tags --always --dirty)"
}

need() {
	local cmd=
	for cmd in "$@"; do
		command -v "$cmd" >/dev/null || error 2 "$cmd: not found"
	done
}

# commit REV: print the hash of the commit REV.
commit() {
	git -C "$repo" rev-parse --verify --quiet "$1^{commit}" || error 2 "no commit $1"
}

# absolute PATH: print PATH as an absolute one.
absolute() {
	case $1 in
	/*) printf '%s\n' "$1" ;;
	*) printf '%s/%s\n' "$PWD" "$1" ;;
	esac
}

# export_rev REV DIR: write the files of the commit REV to the new DIR.
export_rev() {
	mkdir -p -- "$2"
	git -C "$repo" archive --format=tar -o "$2.tar" "$1"
	tar -xf "$2.tar" -C "$2"
	rm -- "$2.tar"
}

# field KEY VALUE: add a line to the record.
field() {
	printf '%s: %s\n' "$1" "$2" >>"$record"
}

# begin KIND REV TREE COMMAND...: start the record with what made it. The
# home directory is written as ~ and the host is not named.
begin() {
	local kind="$1" rev="$2" tree="$3" tool=yes v=
	shift 3
	started=$(date +%s)
	field kind "$kind"
	field command "$(printf '%s' "$*" | sed "s|$HOME|~|g")"
	field commit "$rev"
	[ -z "$(git -C "$repo" status --porcelain -- bench)" ] || tool=no
	field scripts_committed "$tool"
	field scripts_commit "$(git -C "$repo" rev-parse HEAD)"
	field date "$(date -u +%FT%TZ)"
	field go "$(cd "$tree" && go env GOVERSION)"
	field cc "$("${CC:-cc}" --version | head -n 1)"
	field kernel "$(uname -sr)"
	field machine "$(uname -m)"
	field chroma "$(module "$tree" github.com/alecthomas/chroma/v3)"
	field regexp2 "$(module "$tree" github.com/dlclark/regexp2/v2)"
	field cpu_model "$(sed -n 's/^model name[^:]*: //p' /proc/cpuinfo | head -n 1)"
	for v in CC CGO_CFLAGS GOAMD64 GODEBUG GOEXPERIMENT GOFLAGS GOGC GOMAXPROCS GOMEMLIMIT GOTOOLCHAIN \
		REGLEX_CFLAGS REGLEX_CODE_STATES REGLEX_CORPUS_BYTES REGLEX_PARSED; do
		if printenv "$v" >/dev/null; then
			field "env.$v" "$(printenv "$v" | sed "s|$HOME|~|g")"
		fi
	done
}

# module TREE PATH: print the version of a module in TREE's go.mod.
module() {
	awk -v m="$2" '$1 == "require" { sub(/^require /, "") } $1 == m { print $2 }' "$1/go.mod"
}

# require_stopped OUT: fail unless OUT holds a run that stopped after its
# build.
require_stopped() {
	[ -e "$1/build/ready" ] || error 2 "no stopped run in $1"
}

# go_on REV COMMAND: check that the run in the record's directory stopped
# and was COMMAND on the commit REV, and take its start from the record.
go_on() {
	local rev="$1" command="$2" old=''
	old=$(sed -n 's/^result: //p' "$record")
	[ -z "$old" ] || error 2 "the run in ${record%/*} ended: $old"
	old=$(sed -n 's/^command: //p' "$record")
	[ "$old" = "$(printf '%s' "$command" | sed "s|$HOME|~|g")" ] || error 22 "the run in ${record%/*} was: $old"
	[ "$(sed -n 's/^commit: //p' "$record")" = "$rev" ] || error 22 "the run in ${record%/*} had another commit than $rev"
	started=$(date -d "$(sed -n 's/^date: //p' "$record")" +%s)
}

# finish STATUS: end the record of a run that exits with STATUS, with the
# step that failed or that a signal stopped, unless it came to its end.
finish() {
	local status="$1"
	if [ -z "$record" ] || [ ! -e "$record" ]; then
		return 0
	fi
	field seconds "$(($(date +%s) - started))"
	if [ -z "$step" ]; then
		field result ok
	elif [ "$status" -eq 130 ] || [ "$status" -eq 143 ]; then
		field result "stopped: $step"
	else
		field result "failed: $step"
		errmsg 5 "failed: $step, see ${record%/*}"
	fi
}

# on_exit: run finish however the script ends.
on_exit() {
	trap 'finish $?' EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
}

# busy: print the percent of all CPU time not spent idle over 5 s.
busy() {
	local a='' b=''
	a=$(head -n 1 /proc/stat)
	sleep 5
	b=$(head -n 1 /proc/stat)
	printf '%s\n%s\n' "$a" "$b" | awk '{
		t = 0
		for (i = 2; i <= 9; i++) t += $i
		idle = $5 + $6
		if (NR == 1) { t0 = t; i0 = idle } else printf "%.2f\n", 100 * (1 - (idle - i0) / (t - t0))
	}'
}

# require_idle MAX: stop when more than MAX percent is busy.
require_idle() {
	local b=''
	b=$(busy)
	if awk -v b="$b" -v m="$1" 'BEGIN { exit !(b > m) }'; then
		error 16 "the machine is $b% busy, more than $1%"
	fi
}

# throttle DIR CPUS: print the throttle counters of the CPUS, eg 0-7,16, or of
# all when that is empty, from DIR, which is /sys/devices/system/cpu: a line
# for each CPU with its number, how often and how many ms its core was slowed
# down for heat, and the same for the whole processor.
throttle() {
	local dir="$1" cpus="$2" d='' n='' part=''
	for d in "$dir"/cpu[0-9]*/thermal_throttle; do
		[ -r "$d/core_throttle_total_time_ms" ] || continue
		n=${d%/*}
		n=${n##*/cpu}
		if [ -n "$cpus" ]; then
			part=$(printf '%s\n' "$cpus" | tr , '\n' | awk -F- -v n="$n" 'n + 0 >= $1 + 0 && n + 0 <= $NF + 0')
			[ -n "$part" ] || continue
		fi
		printf '%s %s %s %s %s\n' "$n" "$(cat "$d/core_throttle_count")" "$(cat "$d/core_throttle_total_time_ms")" \
			"$(cat "$d/package_throttle_count")" "$(cat "$d/package_throttle_total_time_ms")"
	done
}

# throttled BEFORE AFTER: print what the counters moved between two outputs of
# throttle, for the core that moved most and for the whole processor, or
# unknown where the CPU has none.
throttled() {
	printf '%s\n\n%s\n' "$1" "$2" | awk '
		function most(i, x) { if (x > max[i]) max[i] = x }
		NF == 0 { after = 1 }
		NF == 5 && !after { for (i = 2; i <= 5; i++) old[$1, i] = $i }
		NF == 5 && after { seen = 1; for (i = 2; i <= 5; i++) most(i, $i - old[$1, i]) }
		END {
			if (!seen) print "unknown"
			else printf "core %d times %d ms, processor %d times %d ms\n", max[2], max[3], max[4], max[5]
		}'
}

# write_lexers TREE LOG: write every lexer of TREE as Go and as C into it,
# both at the same time.
write_lexers() {
	local tree="$1" log="$2" go_pid='' status=0
	(cd "$tree" && mkdir -p lexers clexers && go test -c -o vm.test .) >>"$log" 2>&1
	(cd "$tree" && REGLEX_GO=$tree/lexers ./vm.test -test.run '^TestWriteGo$') >"$log.go" 2>&1 &
	go_pid=$!
	(cd "$tree" && REGLEX_C=$tree/clexers ./vm.test -test.run '^TestWriteC$' -test.timeout 7200s) >>"$log" 2>&1 || status=$?
	wait "$go_pid" || status=$?
	cat -- "$log.go" >>"$log"
	rm -- "$log.go"
	return "$status"
}
