//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// fakeGo stands in for go in TestCheckResumes. It logs each run of the tests
// to $FAKE/calls and passes it, but stops the whole process group once, in
// the edges on the C, when $FAKE/stop exists.
const fakeGo = `#!/bin/sh
case "$*" in
'env GOVERSION') echo go0 ;;
'list -m'*) echo /nowhere ;;
'test -c -o vm.test .')
	printf '#!/bin/sh\n' >vm.test
	chmod +x vm.test
	;;
'build -o reglex .')
	printf '#!/bin/sh\n' >reglex
	chmod +x reglex
	;;
'test -tags '*)
	echo "$*" >>"$FAKE/calls"
	case "$*" in
	'test -tags c '*TestEdges*)
		if [ -e "$FAKE/stop" ]; then
			rm "$FAKE/stop"
			kill -TERM 0
			sleep 5
		fi
		;;
	esac
	echo 'TestFake.differ: 0' >>"$REGLEX_RECORD"
	echo '--- PASS: TestFake (0.00s)'
	;;
*)
	echo "fake go: $*" >&2
	exit 1
	;;
esac
`

// fakePart stands in for check.sh and run.sh in TestAll. Each call takes the
// next exit code from $FAKE/NAME, 0 when there is none, and leaves in OUT
// what the real script does.
const fakePart = `#!/bin/sh
name=${0##*/}
for out in "$@"; do :; done
echo "$name $*" | sed "s|$FAKE|F|g" >>"$FAKE/calls"
code=$(head -n 1 "$FAKE/$name" 2>/dev/null)
sed -i 1d "$FAKE/$name" 2>/dev/null
case "$*" in
*--resume*) [ -e "$out/build/ready" ] || exit 99 ;;
*) [ ! -e "$out" ] || exit 17 ;;
esac
mkdir -p "$out/build"
case ${code:-0} in
0)
	echo 'result: ok' >"$out/record.txt"
	rm -r "$out/build"
	;;
5) echo 'result: failed: x' >"$out/record.txt" ;;
early) exit 143 ;;
*) : >"$out/build/ready" ;;
esac
exit "${code:-0}"
`

// fakeTable stands in for table.py: it exits with the code in $FAKE/table
// when it compares, and makes no tables when $FAKE/broken exists.
const fakeTable = `import os, sys
if os.path.exists(os.environ["FAKE"] + "/broken") and len(sys.argv) == 1:
    sys.exit(22)
print("a table")
f = os.environ["FAKE"] + "/table"
sys.exit(int(open(f).read()) if len(sys.argv) > 1 and os.path.exists(f) else 0)
`

// benchRepo makes a repository with the scripts of bench and the files given
// by path in place of theirs, and a directory of commands to put first in
// PATH. It gives the repository, the directory FAKE and the environment.
func benchRepo(t *testing.T, files, commands map[string]string) (repo, fake string, env []string) {
	t.Helper()
	for _, c := range []string{"git", "flock", "python3"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s is not installed", c)
		}
	}
	repo, fake = t.TempDir(), t.TempDir()
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"bench/lib.sh", "bench/check.sh", "bench/run.sh", "bench/all.sh", "go.mod"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(repo, f), string(b))
	}
	for f, text := range files {
		write(filepath.Join(repo, f), text)
	}
	for c, text := range commands {
		write(filepath.Join(fake, "bin", c), text)
	}
	env = append(os.Environ(), "FAKE="+fake, "PATH="+filepath.Join(fake, "bin")+":"+os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x")
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-q", "-m", "x"}} {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return repo, fake, env
}

// runScript runs a script in a process group of its own and gives its output
// and exit code.
func runScript(t *testing.T, env []string, script string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(script, args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatal(err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// TestCheckInTurn checks that check.sh --in-turn ends the runs of one side
// before it begins those of the next, and names a side that failed.
func TestCheckInTurn(t *testing.T) {
	const slow = "'test -tags '*)\n\techo \"$*\" >>\"$FAKE/calls\"\n"
	if strings.Count(fakeGo, slow) != 1 {
		t.Fatal("fakeGo has changed")
	}
	repo, fake, env := benchRepo(t, map[string]string{"testdata/corpus/fetch.sh": "#!/bin/sh\n"},
		map[string]string{"node": "#!/bin/sh\n", "go": strings.Replace(fakeGo, slow,
			slow+"\tcase \"$*\" in 'test -tags gen '*TestEdges*) exit 1 ;; 'test -tags  '*) sleep 0.1 ;; esac\n", 1)})
	msg, code := runScript(t, env, filepath.Join(repo, "bench/check.sh"), "--in-turn", "corpus", filepath.Join(fake, "out"))
	if code != 5 || !strings.Contains(msg, "failed: the tests on the Go, see") {
		t.Errorf("exit %d, want 5 for the Go alone\n%s", code, msg)
	}
	var order []string
	for _, l := range readLines(t, filepath.Join(fake, "calls")) {
		tags, _, _ := strings.Cut(strings.TrimPrefix(l, "test -tags "), " ")
		order = append(order, tags)
	}
	want := strings.Split(strings.Repeat(",", 4)+strings.Repeat("gen,", 4)+strings.Repeat("c,", 4)+
		strings.Repeat("node,", 4)+strings.TrimSuffix(strings.Repeat("compact,", 4), ","), ",")
	if !slices.Equal(order, want) {
		t.Errorf("the sides ran as %q, want %q", order, want)
	}
}

// TestCheckResumes stops check.sh in one of its 20 runs of the tests and
// goes on with it: those that passed do not run again, and the record holds
// all 20.
func TestCheckResumes(t *testing.T) {
	const runs = 20
	repo, fake, env := benchRepo(t, map[string]string{"testdata/corpus/fetch.sh": "#!/bin/sh\n"},
		map[string]string{"go": fakeGo, "node": "#!/bin/sh\n"})
	script, out := filepath.Join(repo, "bench/check.sh"), filepath.Join(fake, "out")
	if err := os.WriteFile(filepath.Join(fake, "stop"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, code := runScript(t, env, script, "corpus", out); code != 143 && code != -1 || !strings.Contains(msg, "--resume goes on") {
		t.Fatalf("stopped with %d\n%s", code, msg)
	}
	record := filepath.Join(out, "record.txt")
	if s := strings.Join(readLines(t, record), "\n"); strings.Contains(s, "result:") {
		t.Errorf("the stopped record has a result:\n%s", s)
	}
	passed, _ := filepath.Glob(filepath.Join(out, "*.passed"))
	if len(passed) == 0 || len(passed) >= runs {
		t.Errorf("%d runs passed before the stop", len(passed))
	}
	before := len(readLines(t, filepath.Join(fake, "calls")))
	if msg, code := runScript(t, env, script, "--resume", "--rev=HEAD", "corpus", out); code != 22 {
		t.Errorf("other options gave %d, not 22\n%s", code, msg)
	}
	if msg, code := runScript(t, env, script, "--resume", "corpus", out); code != 0 {
		t.Fatalf("--resume gave %d\n%s", code, msg)
	}
	if again := len(readLines(t, filepath.Join(fake, "calls"))) - before; again != runs-len(passed) {
		t.Errorf("%d runs after the stop, want %d", again, runs-len(passed))
	}
	s := strings.Join(readLines(t, record), "\n") + "\n"
	if n := strings.Count(s, "\nrun: "); n != runs || strings.Count(s, "TestFake.differ: 0") != runs || !strings.HasSuffix(s, "\nresult: ok\n") {
		t.Errorf("%d runs in the record:\n%s", n, s)
	}
	if left, _ := filepath.Glob(filepath.Join(out, "*.passed")); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
	if msg, code := runScript(t, env, script, "--resume", "corpus", out); code != 2 {
		t.Errorf("--resume of a run that ended gave %d, not 2\n%s", code, msg)
	}
}

// TestAll checks in what order all.sh calls the scripts, what it waits for,
// where it goes on and what it exits with.
func TestAll(t *testing.T) {
	const check, bench, langs = "check.sh", "run.sh --collector-off", "run.sh --all-langs"
	type call struct {
		args  string
		code  int
		says  string
		calls []string
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		calls []call
	}{
		{"all ok, then nothing left to do", nil, []call{
			{"", 0, "counts: same, the speed: same", []string{check, bench}},
			{"", 0, "counts: same, the speed: same", nil},
		}},
		{"another speed", map[string]string{"table": "34"}, []call{{"", 34, "the speed: differs", []string{check, bench}}}},
		{"no comparison", map[string]string{"table": "22"}, []call{{"", 34, "not comparable", []string{check, bench}}}},
		{"no tables", map[string]string{"broken": ""}, []call{
			{"--all-langs", 0, "counts: same, the speed: same", []string{check, bench, langs}},
		}},
		{"every language", nil, []call{{"--all-langs", 0, "", []string{check, bench, langs}}}},
		{"failed checks", map[string]string{"check.sh": "5"}, []call{
			{"", 5, "the checks: failed: x", []string{check}},
			{"", 5, "the checks: failed: x", nil},
		}},
		{"a busy machine", map[string]string{"run.sh": "16\n16\n0"}, []call{
			{"", 0, "", []string{check, bench, "sleep 300", "run.sh --resume", "sleep 300", "run.sh --resume"}},
		}},
		{"busy for too long", map[string]string{"run.sh": "16\n16\n16"}, []call{
			{"--wait=9", 16, "", []string{check, bench, "sleep 300", "run.sh --resume"}},
			{"--wait=0", 16, "", []string{"run.sh --resume"}},
		}},
		{"stopped in the checks", map[string]string{"check.sh": "143"}, []call{
			{"", 143, "", []string{check}},
			{"", 0, "", []string{"check.sh --resume", bench}},
		}},
		{"stopped in the build", map[string]string{"run.sh": "early"}, []call{
			{"", 143, "", []string{check, bench}},
			{"", 0, "", []string{bench}},
		}},
		{"in turn", nil, []call{{"--in-turn", 0, "", []string{"check.sh --in-turn", bench}}}},
		{"other options", nil, []call{
			{"", 0, "", []string{check, bench}},
			{"--all-langs", 22, "the run in", nil},
		}},
		{"bad arguments", nil, []call{
			{"--wait=x", 22, "not a number of minutes: x", nil},
			{"--colour", 22, "unknown flag: --colour", nil},
			{"--rev=nothing", 2, "no commit nothing", nil},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, fake, env := benchRepo(t, map[string]string{
				"bench/check.sh": fakePart, "bench/run.sh": fakePart, "bench/table.py": fakeTable,
			}, map[string]string{"sleep": "#!/bin/sh\necho \"sleep $*\" >>\"$FAKE/calls\"\n"})
			for f, text := range c.files {
				if err := os.WriteFile(filepath.Join(fake, f), []byte(text+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			log := filepath.Join(fake, "calls")
			for i, w := range c.calls {
				os.Remove(log)
				args := append(strings.Fields(w.args), "corpus", filepath.Join(fake, "out"))
				msg, code := runScript(t, env, filepath.Join(repo, "bench/all.sh"), args...)
				if code != w.code || !strings.Contains(msg, w.says) {
					t.Errorf("call %d: exit %d, want %d with %q\n%s", i, code, w.code, w.says, msg)
				}
				var got []string
				for _, l := range readLines(t, log) {
					if l != "" {
						got = append(got, l)
					}
				}
				ok := len(got) == len(w.calls)
				for j := 0; ok && j < len(got); j++ {
					ok = strings.HasPrefix(got[j], w.calls[j])
				}
				if !ok {
					t.Errorf("call %d called %q, want %q", i, got, w.calls)
				}
			}
		})
	}
}
