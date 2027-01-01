package main

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestBenchUsageIsDocopt checks the help of the scripts in bench and of
// release.sh and deploy.sh as TestUsageIsDocopt does reglex's.
func TestBenchUsageIsDocopt(t *testing.T) {
	uv, err := exec.LookPath("uv")
	if err != nil {
		t.Skip("uv is not installed")
	}
	for script, lines := range map[string]string{
		"run.sh":        "corpus out\n--rounds=1 --lang=C --lang=C++ --collector-off -- corpus out\n--rev HEAD --base=a --busy=5 --cpus=0-7 corpus out\n--resume --rounds=2 corpus out\n--all-langs --rounds=1 corpus out\n-h\n-V\n",
		"all.sh":        "corpus out\n--rev=HEAD --wait=60 --all-langs -- corpus out\n-h\n-V\n",
		"compare.sh":    "old new corpus out\n--rounds 1 --lang=C --collector-off old new corpus out\n-h\n-V\n",
		"check.sh":      "corpus out\n--rev=HEAD -- corpus out\n--resume corpus out\n-h\n-V\n",
		"kernel.sh":     "work out\n--check --source=llvm -- work out\n--rounds 1 --module=a --reglex=b work out\n-h\n-V\n",
		"hugo.sh":       "work out\n--check -- work out\n--rounds 1 --module=a --reglex=b work out\n-h\n-V\n",
		"hugo/site.py":  "out dir\nout a b\n-h\n",
		"calls.sh":      "corpus out\n--rounds=1 --busy=5 --cpus=0-7 -- corpus out\n-h\n-V\n",
		"table.py":      "\n--against=old\n-h\n-V\n",
		"../release.sh": "\n-f\n--force linux/amd64 linux/arm64\n-h\n-V\n",
		"../deploy.sh":  "\n-n\n--dry-run --force --release=v0.1.0\n-h\n-V\n",
	} {
		help, err := exec.Command("bench/"+script, "-h").Output()
		if err != nil {
			t.Fatalf("%s -h: %v", script, err)
		}
		path := filepath.Join(t.TempDir(), "usage")
		if err := os.WriteFile(path, bytes.ReplaceAll(help, []byte(" < RECORD"), nil), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(uv, "run", "--quiet", "--script", "testdata/docopt-check.py", path)
		cmd.Stdin = strings.NewReader(lines)
		out, err := cmd.CombinedOutput()
		var ee *exec.ExitError
		switch {
		case err == nil:
		case errors.As(err, &ee) && ee.ExitCode() == 22:
			t.Errorf("%s: docopt-ng:\n%s", script, out)
		default:
			t.Skipf("uv could not run docopt-ng: %v\n%s", err, out)
		}
	}
}

// TestBenchArguments checks that the scripts in bench refuse bad arguments
// before they write anything.
func TestBenchArguments(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	for _, c := range []struct {
		args string
		code int
		says string
	}{
		{"run.sh", 22, "want CORPUS and OUT"},
		{"run.sh --colour c " + out, 22, "unknown flag: --colour"},
		{"run.sh --rounds=0 c " + out, 22, "not a number of rounds: 0"},
		{"run.sh --rounds", 22, "missing value: --rounds"},
		{"run.sh --busy=x c " + out, 22, "not a percentage: x"},
		{"run.sh c " + t.TempDir(), 17, "exists"},
		{"run.sh --resume c " + t.TempDir(), 2, "no stopped run"},
		{"run.sh --all-langs --lang=C c " + out, 22, "exclude each other"},
		{"compare.sh a b c", 22, "want OLD, NEW, CORPUS and OUT"},
		{"compare.sh --rev=x a b c " + out, 22, "unknown flag: --rev=x"},
		{"check.sh c", 22, "want CORPUS and OUT"},
		{"check.sh --rev", 22, "missing value: --rev"},
		{"check.sh c " + t.TempDir(), 17, "exists"},
		{"check.sh --resume c " + t.TempDir(), 2, "no stopped run"},
		{"kernel.sh w", 22, "want WORK and OUT"},
		{"kernel.sh --rounds=0 w " + out, 22, "not a number of rounds: 0"},
		{"kernel.sh --source=bsd w " + out, 22, "not linux, llvm or go: bsd"},
		{"kernel.sh w " + t.TempDir(), 17, "exists"},
		{"hugo.sh w", 22, "want WORK and OUT"},
		{"hugo.sh --rounds=0 w " + out, 22, "not a number of rounds: 0"},
		{"hugo.sh w " + t.TempDir(), 17, "exists"},
		{"hugo/site.py w", 22, "want OUT and DIR"},
		{"calls.sh c", 22, "want CORPUS and OUT"},
		{"calls.sh --rounds=0 c " + out, 22, "not a number of rounds: 0"},
		{"calls.sh c " + t.TempDir(), 17, "exists"},
		{"all.sh c", 22, "want CORPUS and OUT"},
		{"all.sh c " + t.TempDir(), 17, "exists"},
	} {
		w := strings.Fields(c.args)
		msg, err := exec.Command("bench/"+w[0], w[1:]...).CombinedOutput()
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != c.code || !strings.Contains(string(msg), c.says) {
			t.Errorf("%s: %v, want E%d with %q\n%s", c.args, err, c.code, c.says, msg)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Errorf("a refused run made %s", out)
	}
}

// tablePy runs bench/table.py on a record and gives its output and exit
// code.
func tablePy(t *testing.T, record string, args ...string) (string, int) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	cmd := exec.Command(py, append([]string{"-I", "bench/table.py"}, args...)...)
	cmd.Stdin = strings.NewReader(record)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatal(err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

const benchRecord = `kind: benchmark
command: bench/run.sh c o
commit: 0123456789
date: 2026-12-23T00:00:00Z
go: go1.27.1
cc: cc 14
kernel: Linux 6
chroma: v3.1.1
regexp2: v2.10.1
cpu_model: A CPU
rounds: 1
round: 1
build: new
collector: on
BenchmarkCorpus/lang=C/lexer=chroma-8   5   1000 bytes   10.0 cycles/B   2.0 files   50 misses/kB   400 ns/B
BenchmarkCorpus/lang=C/lexer=gen-8      5   1000 bytes   10.0 cycles/B   2.0 files   50 misses/kB   10.0 ns/B
BenchmarkCorpus/lang=C/lexer=spans-8    5   1000 bytes   10.0 cycles/B   2.0 files   50 misses/kB   5.0 ns/B
BenchmarkCorpus/lang=C/lexer=append-8   5   1000 bytes   10.0 cycles/B   2.0 files   50 misses/kB   5.0 ns/B
BenchmarkCorpus/lang=C/lexer=c          5   1000 bytes   10.0 cycles/B   2.0 files   50 misses/kB   4.0 ns/B
seconds: 60
result: ok
`

const checkRecord = `kind: checks
command: bench/check.sh c o
commit: 0123456789
date: 2026-12-23T00:00:00Z
go: go1.27.1
cc: cc 14
kernel: Linux 6
chroma: v3.1.1
regexp2: v2.10.1
cpu_model: A CPU
side: C
run: suite
TestCross.comparisons: 233280
TestCross.bytes: 250000000
TestCross.differ: 0
TestCross.left_out: 1
TestCross.left_out.0: luau on x: chroma gives up
tests.passed: 50
tests.failed: 
tests.skipped: TestCorpus
seconds: 60
result: ok
`

// TestBenchTable checks what bench/table.py takes for the same result.
func TestBenchTable(t *testing.T) {
	dir := t.TempDir()
	appended := benchRecord[strings.Index(benchRecord, "BenchmarkCorpus/lang=C/lexer=append"):strings.Index(benchRecord, "BenchmarkCorpus/lang=C/lexer=c ")]
	noAppend := strings.Replace(benchRecord, appended, "", 1)
	timeRecord := strings.ReplaceAll(benchRecord, "10.0 cycles/B", "")
	for _, c := range []struct {
		name, old, from, to string
		code                int
		says                string
	}{
		{"same speed", benchRecord, "", "", 0, "Go: a median 1.0 times fewer cycles than chroma recorded, 1.0 now; moved +0.0% at the median, most +0.0% for C: same"},
		{"more cycles", benchRecord, "/lexer=c          5   1000 bytes   10.0 cycles/B", "/lexer=c          5   1000 bytes   10.5 cycles/B", 34,
			"moved -4.8% at the median, most -4.8% for C: differs"},
		{"more time in the same cycles", benchRecord, "10.0 ns/B", "10.5 ns/B", 0, "moved -4.8% at the median, most -4.8% for C: not judged"},
		{"within 3%", timeRecord, "400 ns/B", "409 ns/B", 0, "same"},
		{"slower by 5%, without cycles", timeRecord, "10.0 ns/B", "10.5 ns/B", 34, "differs"},
		{"another CPU", benchRecord, "cpu_model: A CPU", "cpu_model: B CPU", 0, "not judged"},
		{"other files", benchRecord, "1000 bytes", "1001 bytes", 22, "different languages or files"},
		{"a round missing", benchRecord, "rounds: 1", "rounds: 2", 22, "[1] rounds of 2"},
		{"failed run", benchRecord, "result: ok", "result: failed: build", 5, "failed: build"},
		{"killed run", benchRecord, "result: ok", "", 5, "did not end"},
		{"same counts", checkRecord, "", "", 0, "3 counts, 0 differ"},
		{"a text differs", checkRecord, "differ: 0", "differ: 1", 34, "TestCross.differ: 0 recorded, 1 now"},
		{"a text more left out", checkRecord, "left_out: 1", "left_out: 2", 0, "0 differ"},
		{"a check missing", checkRecord, "TestCross.bytes: 250000000\n", "", 34, "250000000 recorded, None now"},
		{"a side new since the record", noAppend, "BenchmarkCorpus/lang=C/lexer=c ", appended + "BenchmarkCorpus/lang=C/lexer=c ", 0, "Go, spans: a median 1.0 times fewer"},
		{"no record", benchRecord, "kind: benchmark", "", 22, "no record"},
	} {
		path := filepath.Join(dir, "old")
		if err := os.WriteFile(path, []byte(c.old), 0o600); err != nil {
			t.Fatal(err)
		}
		out, code := tablePy(t, strings.ReplaceAll(c.old, c.from, c.to), "--against="+path)
		if c.from == "" {
			out, code = tablePy(t, c.old, "--against="+path)
		}
		if code != c.code || !strings.Contains(out, c.says) {
			t.Errorf("%s: exit %d, want %d with %q\n%s", c.name, code, c.code, c.says, out)
		}
	}
}

// TestThrottled checks what run.sh records of a CPU that is slowed down for
// heat, and that table.py says in which part of the run it was.
func TestThrottled(t *testing.T) {
	cpus := t.TempDir()
	set := func(cpu string, counts ...string) {
		dir := filepath.Join(cpus, cpu, "thermal_throttle")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for i, f := range []string{"core_throttle_count", "core_throttle_total_time_ms", "package_throttle_count", "package_throttle_total_time_ms"} {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(counts[i]+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	read := func(list string) string { return shLib(t, `throttle "$1" "$2"`, cpus, list) }
	moved := func(before, after string) string { return shLib(t, `throttled "$1" "$2"`, before, after) }
	set("cpu0", "5", "100", "7", "300")
	set("cpu2", "9", "900", "7", "300")
	set("cpu10", "1", "10", "7", "300")
	all, some := read(""), read("0-1,10")
	if some != "0 5 100 7 300\n10 1 10 7 300" {
		t.Errorf("cpus 0-1,10 give %q", some)
	}
	if got := moved(all, all); got != "core 0 times 0 ms, processor 0 times 0 ms" {
		t.Errorf("counters at rest give %q", got)
	}
	set("cpu0", "8", "112", "8", "301")
	set("cpu2", "59", "9900", "8", "301")
	if got := moved(some, read("0-1,10")); got != "core 3 times 12 ms, processor 1 times 1 ms" {
		t.Errorf("cpus 0-1,10 throttled give %q", got)
	}
	if got := moved(all, read("")); got != "core 50 times 9000 ms, processor 1 times 1 ms" {
		t.Errorf("all cpus throttled give %q", got)
	}
	if got := moved("", ""); got != "unknown" {
		t.Errorf("no counters give %q", got)
	}
	for _, c := range []struct{ line, says string }{
		{"throttled: core 0 times 0 ms, processor 0 times 0 ms\n", "Throttled: in 0 of 1 parts of the run"},
		{"throttled: core 3 times 12 ms, processor 1 times 1 ms\n", "Throttled: in 1 of 1 parts of the run\n  round 1, build new, collector on: core 3 times 12 ms, processor 1 times 1 ms"},
		{"throttled: unknown\n", "Throttled: not known"},
	} {
		out, code := tablePy(t, strings.Replace(benchRecord, "seconds: 60\n", c.line+"seconds: 60\n", 1))
		if code != 0 || !strings.Contains(out, c.says) {
			t.Errorf("%q: exit %d, want %q\n%s", c.line, code, c.says, out)
		}
	}
	if out, _ := tablePy(t, benchRecord); strings.Contains(out, "Throttled") {
		t.Errorf("a record without the counters says\n%s", out)
	}
}

// shLib runs a command with the functions of bench/lib.sh and gives its output.
func shLib(t *testing.T, command string, args ...string) string {
	t.Helper()
	out, err := exec.Command("sh", append([]string{"-euc", ". bench/lib.sh; " + command, "bench/x"}, args...)...).Output()
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return strings.TrimSpace(string(out))
}

// TestCompareLeadsWithCycles checks that a step between two commits is shown
// by its cycles, and by its time alone where they were not counted.
func TestCompareLeadsWithCycles(t *testing.T) {
	round := benchRecord[strings.Index(benchRecord, "BenchmarkCorpus"):strings.Index(benchRecord, "seconds:")]
	r := strings.Replace(benchRecord, "rounds: 1\n", "rounds: 1\nbase: abcdef0123\n", 1)
	r = strings.Replace(r, "seconds:", "build: base\n"+strings.ReplaceAll(round, "10.0 cycles/B", "20.0 cycles/B")+"seconds:", 1)
	out, code := tablePy(t, r)
	if cycles, wall := strings.Index(out, "C: a median 0.500 of the cycles"), strings.Index(out, "C: a median 1.000 of the wall time"); code != 0 || cycles < 0 || wall < cycles {
		t.Errorf("exit %d\n%s", code, out)
	}
	out, code = tablePy(t, strings.NewReplacer("10.0 cycles/B", "", "20.0 cycles/B", "").Replace(r))
	if code != 0 || strings.Contains(out, "cycles") || !strings.Contains(out, "C: a median 1.000 of the wall time") {
		t.Errorf("without cycles: exit %d\n%s", code, out)
	}
}

// TestDocTables checks that the docs show the tables bench/table.py makes
// of the recorded results.
func TestDocTables(t *testing.T) {
	for record, doc := range map[string]string{
		"bench/results/bench.txt":  "doc/bench.md",
		"bench/results/checks.txt": "doc/checks.md",
	} {
		r, err := os.ReadFile(record)
		if errors.Is(err, os.ErrNotExist) {
			t.Skipf("no %s", record)
		}
		if err != nil {
			t.Fatal(err)
		}
		d, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		out, code := tablePy(t, string(r))
		if code != 0 {
			t.Fatalf("%s: exit %d\n%s", record, code, out)
		}
		n := 0
		for line := range strings.Lines(out) {
			if !strings.HasPrefix(line, "| ") {
				continue
			}
			n++
			if !strings.Contains(string(d), line) {
				t.Errorf("%s lacks a line of %s: %s", doc, record, line)
			}
		}
		if n < 5 {
			t.Errorf("%s: only %d lines of tables", record, n)
		}
	}
}

// TestDocSpeeds checks the table of each way to use reglex, in doc/bench.md,
// against the records, and that the README gives the same ratios to chroma. It
// gives no MB/s, since that depends on the computer.
func TestDocSpeeds(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	doc, readme, calls := read("doc/bench.md"), read("README.md"), read("bench/results/calls.txt")
	bench, _ := tablePy(t, read("bench/results/bench.txt"))
	round := func(s string) string {
		x, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return strconv.Itoa(int(math.Round(x)))
	}
	for _, w := range []struct{ row, side, name string }{
		{"reglex-go, `Tokenise` | tokens", "", "Go"},
		{"reglex-go, `SpansAppend` | spans", "", "Go, spans in a used list"},
		{"reglex-compact, `Tokenise` | tokens", "", "compact Go"},
		{"reglex-compact, `SpansAppend` | spans", "", "compact Go, spans in a used list"},
		{"C | spans", "", "C"},
		{"reglex-ludicrous, `Tokenise` | tokens", "ludicrous", ""},
		{"reglex-ludicrous, `SpansAppend` | spans", "ludicrous-spans", ""},
		{"reglex-ludicrous, `SpansAppend` and `rt/html` | HTML", "ludicrous-html", ""},
		{"JavaScript, `spans` | spans", "js", ""},
		{"Python, `html` | HTML", "python-html", ""},
		{"Ruby, `html` | HTML", "ruby-html", ""},
	} {
		var mb, times string
		if w.side != "" {
			m := regexp.MustCompile(`(?m)^median_` + w.side + `: (\S+) MB/s, (\S+) times`).FindStringSubmatch(calls)
			if m == nil {
				t.Fatalf("calls.txt has no median of %s", w.side)
			}
			mb, times = round(m[1]), round(m[2])
		} else {
			m := regexp.MustCompile(`(?m)^` + w.name + `: a median (\S+) times faster than chroma, .*; (\S+) ns/B at the median`).FindStringSubmatch(bench)
			if m == nil {
				t.Fatalf("table.py gives no median of %s", w.name)
			}
			ns, err := strconv.ParseFloat(m[2], 64)
			if err != nil {
				t.Fatal(err)
			}
			mb, times = round(fmt.Sprint(1000/ns)), round(m[1])
		}
		if row := "| " + w.row + " | " + mb + " | " + times + " | "; !strings.Contains(doc, row) {
			t.Errorf("doc/bench.md lacks %s", row)
		}
		if w.side != "ludicrous-html" && !strings.Contains(readme, times+" times faster") {
			t.Errorf("README.md lacks %s times faster, of %s", times, w.row)
		}
		if name, ok := map[string]string{"Go": "reglex-go", "compact Go": "reglex-compact"}[w.name]; ok {
			for _, f := range []string{"compact/README.md", "doc/go.md"} {
				if !regexp.MustCompile(`(?m)^\| \[?` + name + `\b[^|]*\| ` + times + ` \|`).MatchString(read(f)) {
					t.Errorf("the table of %s lacks %s times for %s", f, times, name)
				}
			}
		}
	}
	if strings.Contains(readme, "MB/s") {
		t.Error("README.md gives a speed in MB/s")
	}
}

// TestChanged checks what ci/changed.sh takes for text, since a push of text
// alone gets only the quick checks.
func TestChanged(t *testing.T) {
	script, err := filepath.Abs("ci/changed.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	run := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git := func(args ...string) string {
		return run("git", append([]string{"-c", "user.name=a", "-c", "user.email=a", "-c", "core.hooksPath=/dev/null"}, args...)...)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "base")
	base := git("rev-parse", "HEAD")
	for _, c := range []struct{ files, want string }{
		{"", "all"},
		{"README.md", "text"},
		{"doc/go.md site/index.html site/style.css", "text"},
		{"README.md main.go", "all"},
		{"site/page.js", "all"},
		{"site/snippets/main.go", "all"},
		{"chroma/lexers/a.html", "all"},
		{"README.md.go", "all"},
	} {
		git("checkout", "-q", "--detach", base)
		for _, f := range strings.Fields(c.files) {
			if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, f), []byte("a\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			git("add", "--", f)
		}
		git("commit", "-q", "--allow-empty", "-m", "change")
		if got := run(script, base); got != c.want {
			t.Errorf("a change of %q is %s, want %s", c.files, got, c.want)
		}
	}
}
