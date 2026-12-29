"""calls.py PACKAGE LANGUAGE DIR WARM MEASURE: as calls.go, for the HTML of the Python package in PACKAGE."""

import pathlib
import sys
import time

package, language, where, warm, measure = sys.argv[1:]
sys.path.insert(0, package)
import reglex  # noqa: E402

files = [p.read_bytes() for p in sorted(pathlib.Path(where).iterdir())]
texts, size = [b.decode() for b in files], sum(map(len, files))


def run(seconds):
    rounds, wall, cpu, start = 0, 0, time.process_time_ns(), time.perf_counter_ns()
    while wall < seconds * 1e9 or not rounds:
        for t in texts:
            reglex.html(t, language)
        rounds += 1
        wall = time.perf_counter_ns() - start
    return rounds, wall, time.process_time_ns() - cpu


run(float(warm))
n, wall, used = run(float(measure))
print(f"{size} bytes {len(texts)} files {n} rounds {wall / n / size:.4g} ns/B {used / n / size:.4g} cpu-ns/B")
