"""medians.py ROUNDS: from a record of bench/calls.sh on stdin, give each side's median speed over the languages.

A language's time is the median of its rounds. HTML is set against chroma's HTML, the rest against its tokens.
"""

import collections
import re
import statistics
import sys

rounds = int(sys.argv[1])
times, files = collections.defaultdict(list), collections.defaultdict(set)
for line in sys.stdin:
    if m := re.match(r"round \d+ (\S+) (\S+): (\d+) bytes (\d+) files \d+ rounds (\S+) ns/B", line):
        times[m[2], m[1]].append(float(m[5]))
        files[m[1]].add((m[3], m[4]))
if not times or {len(v) for v in times.values()} != {rounds} or {len(v) for v in files.values()} != {1}:
    sys.exit("E22: a round is missing, or the sides read different files")
for side in dict.fromkeys(s for s, _ in times):
    base = "chroma-html" if side.endswith("-html") else "chroma"
    mid = {x: statistics.median(v) for (s, x), v in times.items() if s == side}
    over = {x: statistics.median(times[base, x]) / t for x, t in mid.items()}
    spread = statistics.median((max(v) - min(v)) / statistics.median(v) for (s, _), v in times.items() if s == side)
    least, most = min(over, key=over.get), max(over, key=over.get)
    print(f"median_{side}: {1000 / statistics.median(mid.values()):.3g} MB/s, {statistics.median(over.values()):.1f} times {base}, "
          f"{over[least]:.1f} for {least} to {over[most]:.1f} for {most}, spread {100 * spread:.1f}%")
