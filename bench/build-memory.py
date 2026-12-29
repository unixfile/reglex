#!/usr/bin/env python3
"""Peak memory of a first `go build .` in a Go module.

Usage: build-memory.py MODULE OUT [P...]

Builds MODULE with an empty build cache, once for each P as `go build -p P`,
and samples the memory of go and of every compiler and linker it starts, ten
times a second. OUT gets the peak sum and the largest single packages. Go
starts as many compilers as it sees CPUs, so set those with taskset.
"""
import os, platform, subprocess, sys, tempfile, time

def read(pid):
    try:
        with open(f"/proc/{pid}/status") as f:
            s = dict(l.split(":", 1) for l in f if ":" in l)
        with open(f"/proc/{pid}/cmdline", "rb") as f:
            c = f.read().decode(errors="replace").split("\0")
        return int(s["PPid"]), int(s.get("RssAnon", "0").split()[0]), int(s.get("VmHWM", "0").split()[0]), c
    except (OSError, ValueError, KeyError):
        return None

def build(module, p, out):
    with tempfile.TemporaryDirectory(dir=os.path.dirname(os.path.abspath(out))) as cache:
        env = dict(os.environ, GOCACHE=cache)
        start = time.time()
        go = subprocess.Popen(["go", "build", f"-p={p}", "."], cwd=module, env=env)
        peak, at, together, single = 0, 0, 0, {}
        while go.poll() is None:
            procs = {int(d): r for d in os.listdir("/proc") if d.isdigit() and (r := read(d))}
            mine, grew = {go.pid}, True
            while grew:
                new = {q for q, r in procs.items() if r[0] in mine} - mine
                mine |= new
                grew = bool(new)
            total = n = 0
            for q in mine & procs.keys():
                _, rss, high, c = procs[q]
                total += rss
                if c[0].endswith("/compile") and "-p" in c:
                    n += 1
                    name = c[c.index("-p") + 1]
                    single[name] = max(single.get(name, 0), high)
            if total > peak:
                peak, at, together = total, time.time() - start, n
            time.sleep(0.1)
        secs = time.time() - start
    with open(out, "a") as f:
        gb = lambda k: f"{k * 1024 / 1e9:.1f} GB"
        print(f"p={p} exit={go.returncode} peak={gb(peak)} at={at:.0f}s compilers={together} time={secs:.0f}s", file=f)
        for name, k in sorted(single.items(), key=lambda x: -x[1])[:12]:
            print(f"  {gb(k)} {name}", file=f)

module, out, *ps = sys.argv[1:]
cpus = len(os.sched_getaffinity(0))
model = next((l.split(":")[1].strip() for l in open("/proc/cpuinfo") if l.startswith("model name")), platform.machine())
with open(out, "w") as f:
    print(f"{time.strftime('%Y-%m-%d')} {subprocess.check_output(['go', 'version'], text=True).strip()}; {cpus} CPUs of {model}", file=f)
for p in ps or [cpus]:
    build(module, int(p), out)
