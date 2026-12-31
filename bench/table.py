#!/usr/bin/env python3
"""Make the tables of the docs from a record, or compare two records.

Usage:
  table.py [--against=FILE] < RECORD
  table.py -h | --help
  table.py -V | --version

Reads a record.txt of bench/run.sh, bench/compare.sh or bench/check.sh on
stdin and prints its tables in Markdown. With --against, it compares the
record with the one in FILE, eg bench/results/bench.txt, and exits 34 when
they differ: a benchmark's speed as a multiple of chroma's by over 3% at
the median of the languages or 10% for one, or a check's count at all. The
speed is judged by its cycles, and by its wall time where a record lacks
them. The texts left out do not count, since chroma gives up by the clock.
Speeds on another CPU model are shown and not judged.

Options:
  --against=FILE  Compare the record on stdin with the one in FILE.
  -h --help       Show this screen.
  -V --version    Show the commit of reglex this script belongs to.
"""
import collections
import os
import re
import statistics
import subprocess
import sys

MEDIAN_TOLERANCE = 0.03
LANGUAGE_TOLERANCE = 0.10

SIDES = {"gen": "Go", "spans": "Go, spans", "append": "Go, spans in a used list", "compact": "compact Go",
         "compactappend": "compact Go, spans in a used list", "c": "C"}
# SPANS are the sides that give no tokens of chroma's.
SPANS = ("spans", "append", "compactappend")
# LATER came after v0.1.0, so an old record may lack them.
LATER = ("append", "compact", "compactappend")
CHECKS = {
    "TestSamples": "each language on its own samples",
    "TestCross": "each language on every language's samples",
    "TestGenerated": "each language on texts generated from its own rules",
    "TestRules": "each rule at each position of a text, with the groups it captures",
    "TestCorpus": "files of real projects",
    "TestEdges": "texts made from the transitions of the automata",
}


class Trouble(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code


class Record:
    """A record: its fields, and what its runs gave by build, collector,
    language, side and unit, or by side, run and key."""

    def __init__(self, lines, name):
        self.name = name
        self.fields = {}
        self.times = collections.defaultdict(list)
        self.texts = collections.defaultdict(set)
        self.counts = collections.defaultdict(dict)
        self.throttled = []
        now = {}
        for line in lines:
            m = re.match(r"BenchmarkCorpus/lang=(\S+)/lexer=(\w+?)(?:-\d+)?\s+\d+\s(.*)", line)
            if m:
                lang, side, rest = m.groups()
                v = {u: float(x) for x, u in re.findall(r"([\d.e+-]+) (ns/B|cycles/B|misses/kB|bytes|files)", rest)}
                self.texts[lang].add((int(v.pop("bytes")), int(v.pop("files"))))
                for unit, x in v.items():
                    self.times[now["build"], now["collector"], lang, side, unit].append(x)
                continue
            m = re.match(r"([A-Za-z_][\w.]*): ?(.*)", line)
            if not m:
                continue
            key, value = m.groups()
            if key in ("round", "build", "collector", "side", "run"):
                now[key] = value
            elif key == "throttled":
                self.throttled.append((dict(now), value))
            elif "side" in now and re.match(r"(Test\w+|tests)\.", key):
                self.counts[now["side"], now["run"]][key] = value
            else:
                self.fields[key] = value
        kind = self.fields.get("kind")
        if kind not in ("benchmark", "checks"):
            raise Trouble(22, f"{name} is no record")
        self.kind = kind
        if self.fields.get("result") != "ok":
            raise Trouble(5, f"{name} is of a run that {self.fields.get('result', 'did not end')}")
        if kind == "benchmark":
            self.check_times()

    def check_times(self):
        if not self.times:
            raise Trouble(22, f"{self.name} has no times")
        for lang, texts in self.texts.items():
            if len(texts) != 1:
                raise Trouble(22, f"{self.name}: {lang} was timed on different files")
        rounds = int(self.fields["rounds"])
        have = {len(v) for v in self.times.values()}
        if have != {rounds}:
            raise Trouble(22, f"{self.name}: {sorted(have)} rounds of {rounds}")
        for build, collector in {k[:2] for k in self.times}:
            sides = {k[3] for k in self.times if k[:2] == (build, collector)}
            for lang in self.langs():
                for side in sides:
                    if (build, collector, lang, side, "ns/B") not in self.times:
                        raise Trouble(22, f"{self.name}: no time of {lang}, {side}")

    def langs(self):
        return sorted(self.texts, key=str.lower)

    def has(self, build, collector, side, unit="ns/B"):
        return all((build, collector, x, side, unit) in self.times for x in self.texts)

    def sides(self):
        """SIDES without those of LATER that the record lacks."""
        return {s: n for s, n in SIDES.items() if s not in LATER or self.has("new", "on", s)}

    def median(self, lang, side, unit="ns/B", build="new", collector="on"):
        return statistics.median(self.times[build, collector, lang, side, unit])

    def over(self, side, unit="ns/B", collector="on"):
        """How many times faster than chroma a side is, by language."""
        return {x: self.median(x, "chroma", unit, collector=collector) / self.median(x, side, unit, collector=collector)
                for x in self.langs()}

    def spread(self, side, unit="ns/B", build="new", collector="on"):
        return statistics.median((max(v) - min(v)) / statistics.median(v)
                                 for (b, g, _, s, u), v in self.times.items()
                                 if (b, g, s, u) == (build, collector, side, unit))


def num(x):
    """x with three digits, and without decimals from 100 up."""
    return f"{x:,.0f}" if x >= 99.95 else f"{x:.1f}" if x >= 9.995 else f"{x:.2f}"


def table(head, rows):
    print("| " + " | ".join(head) + " |")
    print("|" + "---|" * len(head))
    for r in rows:
        print("| " + " | ".join(r) + " |")
    print()


def spans_of(values):
    """The median of a dict's values, with its least and most."""
    least, most = min(values, key=values.get), max(values, key=values.get)
    return statistics.median(values.values()), f"{num(values[least])} for {least}", f"{num(values[most])} for {most}"


def made(r):
    f = r.fields
    print(f"reglex {f['commit'][:7]}, chroma {f['chroma']}, regexp2 {f['regexp2']}, {f['date'][:10]}, {f['cpu_model']}, "
          f"{f['go']}, {f['cc']}, {f['kernel']}")
    print(f"`{f['command']}`, {int(f['seconds']) / 60:.0f} min\n")


def times(r):
    made(r)
    if r.has("new", "on", "c", "cycles/B"):
        speeds(r, "cycles/B", "on", True)
    speeds(r, "ns/B", "on", not r.has("new", "on", "c", "cycles/B"))
    if r.has("new", "off", "c", "cycles/B"):
        print("Without the garbage collector:\n")
        speeds(r, "cycles/B", "off", False)
        speeds(r, "ns/B", "off", False, rows=False)


def speeds(r, unit, collector, first, rows=True):
    """The table of a unit and what it comes to over the languages. The
    first table has the sizes and the branch misses too."""
    sides = r.sides()
    misses = first and r.has("new", collector, "c", "misses/kB")
    over = {s: r.over(s, unit, collector) for s in sides}
    head = ["Language"] + (["kB"] if first else []) + [f"chroma, {unit}"] + list(sides.values())
    head += [f"chroma over {n}" for s, n in sides.items() if s not in SPANS]
    if misses:
        head += ["chroma, misses/kB", "Go", "C"]
    lines = []
    for x in r.langs():
        ((size, _),) = r.texts[x]
        row = [x] + ([f"{size / 1000:,.0f}"] if first else [])
        row += [num(r.median(x, s, unit, collector=collector)) for s in ("chroma", *sides)]
        row += [f"{over[s][x]:.0f}" for s in sides if s not in SPANS]
        if misses:
            row += [num(r.median(x, s, "misses/kB", collector=collector)) for s in ("chroma", "gen", "c")]
        lines.append(row)
    if rows:
        table(head, lines)
    what = "times fewer cycles than" if unit == "cycles/B" else "times faster than"
    for s, name in sides.items():
        median, least, most = spans_of(over[s])
        mid = statistics.median(r.median(x, s, unit, collector=collector) for x in r.langs())
        print(f"{name}: a median {median:.1f} {what} chroma, from {least} to {most}; {num(mid)} {unit} at the median")
    print(f"Go, spans over Go: a median {statistics.median(r.median(x, 'spans', unit, collector=collector) / r.median(x, 'gen', unit, collector=collector) for x in r.langs()):.2f}")
    if "append" in sides:
        print(f"Go, spans in a used list over Go, spans: a median {statistics.median(r.median(x, 'append', unit, collector=collector) / r.median(x, 'spans', unit, collector=collector) for x in r.langs()):.2f}")
    print("Median spread of the rounds: " + ", ".join(
        f"{100 * r.spread(s, unit, collector=collector):.1f}% for {n}" for s, n in {"chroma": "chroma", **sides}.items()) + "\n")


def throttled(r):
    """Say in which parts of the run the CPU was slowed down for heat."""
    if not r.throttled:
        return
    if any(v == "unknown" for _, v in r.throttled):
        print("Throttled: not known, the CPU has no counters for it")
        return
    hot = [(now, v) for now, v in r.throttled if re.search(r"[1-9]", v)]
    print(f"Throttled: in {len(hot)} of {len(r.throttled)} parts of the run")
    for now, v in hot:
        print(f"  round {now['round']}, build {now['build']}, collector {now['collector']}: {v}")


def steps(r):
    """The new build over the base: its cycles where they were counted, and
    its wall time."""
    made(r)
    sides = [s for s in SIDES if r.has("base", "on", s)]
    counted = all(r.has(b, "on", s, "cycles/B") for b in ("new", "base") for s in sides)
    units = {"cycles/B": "cycles"} if counted else {}
    units["ns/B"] = "wall time"
    over = {(u, s): {x: r.median(x, s, u) / r.median(x, s, u, build="base") for x in r.langs()} for u in units for s in sides}
    table(["Language"] + [f"{SIDES[s]}, {n}" for n in units.values() for s in sides],
          [[x] + [f"{over[u, s][x]:.3f}" for u in units for s in sides] for x in r.langs()])
    print(f"{r.fields['commit'][:7]} over {r.fields['base'][:7]}:")
    for u, n in units.items():
        for s in sides:
            v = over[u, s]
            least, most = min(v, key=v.get), max(v, key=v.get)
            print(f"{SIDES[s]}: a median {statistics.median(v.values()):.3f} of the {n}, from {v[least]:.3f} for {least} "
                  f"to {v[most]:.3f} for {most}, median spread {100 * r.spread(s, u):.1f}%")


def checks(r):
    made(r)
    rows = []
    left = []
    for (side, run), c in r.counts.items():
        for test, what in CHECKS.items():
            if test + ".comparisons" not in c:
                continue
            if test == "TestCorpus":
                what += f", at most {c['TestCorpus.files_of_a_language']} of a language"
            size = int(c.get(test + ".bytes", 0))
            rows.append([what, side, f"{int(c[test + '.comparisons']):,}", f"{size / 1e6:,.0f} MB" if size >= 5e5 else "",
                         c[test + ".differ"], c.get(test + ".left_out", "0")])
            for k, v in c.items():
                if k.startswith(test + ".left_out."):
                    left.append(f"{side}, {test}: {v}")
    first = [x[0] for x in rows]
    order = list(CHECKS.values())
    rows.sort(key=lambda x: (order.index(x[0].split(", at most")[0]), first.index(x[0])))
    table(["Check", "Side", "Comparisons", "Text", "Differ", "Left out"], rows)
    for (side, run), c in r.counts.items():
        print(f"{side}, {run}: {c['tests.passed']} tests passed; skipped: {c['tests.skipped'] or 'none'}")
        for key in ("TestSamples.languages", "TestSamples.languages_without_a_sample", "TestSamples.rules", "TestSamples.instructions",
                    "TestCorpus.languages", "TestCorpus.languages_without_a_sample"):
            if key in c:
                print(f"  {key.split('.')[1].replace('_', ' ')}: {int(c[key]):,}")
    if left:
        print("\nLeft out:")
        for x in left:
            print("  " + x)


def against(r, old):
    """Compare r with the record old. Gives whether they agree."""
    if r.kind != old.kind:
        raise Trouble(22, f"{r.name} is of kind {r.kind}, {old.name} of {old.kind}")
    for key in ("commit", "chroma", "go", "cc", "cpu_model"):
        print(f"{key}: {old.fields[key]} recorded, {r.fields[key]} now")
    print()
    return (same_counts if r.kind == "checks" else same_times)(r, old)


def same_counts(r, old):
    bad = 0
    n = 0
    loose = re.compile(r".*\.(left_out(\.\d+)?|lexed_again_without_a_bound|rules_out_of_\w+)|tests\..*")
    for run in {**old.counts, **r.counts}:
        a, b = old.counts.get(run, {}), r.counts.get(run, {})
        for key in {**a, **b}:
            if loose.fullmatch(key):
                continue
            n += 1
            if a.get(key) != b.get(key):
                bad += 1
                print(f"differs: {run[0]}, {run[1]}, {key}: {a.get(key)} recorded, {b.get(key)} now")
    if n == 0:
        raise Trouble(22, "the records hold no counts")
    print(f"{n} counts, {bad} differ")
    return bad == 0


def same_times(r, old):
    if r.texts != old.texts:
        raise Trouble(22, "the records time different languages or files")
    known = {s: n for s, n in r.sides().items() if s in old.sides()}
    counted = all(q.has("new", "on", s, "cycles/B") for q in (old, r) for s in ("chroma", *known))
    units = ["cycles/B", "ns/B"] if counted else ["ns/B"]
    ok = True
    for unit in units:
        what = "fewer cycles than" if unit == "cycles/B" else "faster than"
        sides = {s: (old.over(s, unit), r.over(s, unit)) for s in known}
        moved = {s: {x: b[x] / a[x] - 1 for x in r.langs()} for s, (a, b) in sides.items()}
        table([f"Times {what} chroma"] + list(known.values()),
              [[x] + [f"{a[x]:.1f} to {b[x]:.1f}, {100 * moved[s][x]:+.1f}%" for s, (a, b) in sides.items()] for x in r.langs()])
        for s, (a, b) in sides.items():
            m = moved[s]
            # The languages move, not the median over them, which may jump
            # from one language to the next.
            mid, worst = statistics.median(m.values()), max(m, key=lambda x: abs(m[x]))
            inside = abs(mid) <= MEDIAN_TOLERANCE and abs(m[worst]) <= LANGUAGE_TOLERANCE
            if unit == units[0]:
                ok = ok and inside
                verdict = "same" if inside else "differs"
            else:
                verdict = "not judged"
            print(f"{known[s]}: a median {statistics.median(a.values()):.1f} times {what} chroma recorded, {statistics.median(b.values()):.1f} now; "
                  f"moved {100 * mid:+.1f}% at the median, most {100 * m[worst]:+.1f}% for {worst}: {verdict}")
        print()
    if r.fields["cpu_model"] != old.fields["cpu_model"]:
        print("The CPU models differ, so the speeds are not judged.")
        return True
    return ok


def main(args):
    path = None
    for a in args:
        if a in ("-h", "--help"):
            print(__doc__.strip())
            return 0
        if a in ("-V", "--version"):
            at = os.path.dirname(os.path.abspath(__file__))
            rev, version = (subprocess.run(["git", "-C", at, *c], capture_output=True, text=True, check=True).stdout.strip()
                            for c in (["rev-parse", "HEAD"], ["describe", "--tags", "--always", "--dirty"]))
            print(f"url=https://github.com/unixfile/reglex\nrev={rev}\nversion={version}")
            return 0
    while args:
        a = args.pop(0)
        if a.startswith("--against="):
            path = a.split("=", 1)[1]
        elif a == "--against" and args:
            path = args.pop(0)
        else:
            print(f"E22: unknown argument: {a}\n{__doc__.split('Reads')[0].split('.', 1)[1].strip()}", file=sys.stderr)
            return 22
    r = Record(sys.stdin, "the record on stdin")
    if path is None:
        if r.kind == "checks":
            checks(r)
        elif "base" in r.fields:
            steps(r)
        else:
            times(r)
        throttled(r)
        return 0
    try:
        with open(path, encoding="utf-8") as f:
            old = Record(f, path)
    except OSError as e:
        raise Trouble(e.errno, f"{path}: {e.strerror}") from e
    return 0 if against(r, old) else 34


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except Trouble as e:
        print(f"E{e.code}: {e}", file=sys.stderr)
        sys.exit(e.code)
    except BrokenPipeError:
        os.dup2(os.open(os.devnull, os.O_WRONLY), sys.stdout.fileno())
        sys.exit(32)
