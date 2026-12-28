#!/usr/bin/env python3
"""Usage:
  package.py REGLEX OUT [NAME...]
  package.py -h | --help

Writes the files of the npm package reglex-wasm into the directory OUT: each
lexer as a wasm module, and the JavaScript that loads them. REGLEX is the
command reglex, which writes the lexers. With NAMEs the package holds only
those lexers and the ones they call, for a quick trial. package.json has the
version 0.0.0.

It takes clang, wasm-ld, the C library wasi-libc and clang's runtime for
wasm32.
"""

import concurrent.futures
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
CC = ["clang", "--target=wasm32-wasi", "-std=c99", "-w", "-DRX_ORIGIN", "-ffunction-sections", "-fdata-sections"]
# Calls inside each other need up to 1,024 times some 700 bytes.
LINK = ["-mexec-model=reactor", "-Wl,-z,stack-size=2097152", "-Wl,--gc-sections", "-Wl,--strip-all"]
RUNTIME = ("rt", "tables")


def fail(code, message):
    print(f"E{code}: {message}", file=sys.stderr)
    sys.exit(code)


def run(*command):
    p = subprocess.run([str(c) for c in command], capture_output=True, text=True)
    if p.returncode:
        fail(5, f"{command[0]} failed: {p.stderr.strip()[-2000:]}")


def c_string(s):
    """The text of a C string with its quotes, whose octal escapes are bytes of UTF-8."""
    b = re.sub(rb"\\([0-7]{3}|.)", lambda m: bytes([int(m[1], 8)]) if len(m[1]) == 3 else m[1], s[1:-1].encode())
    return b.decode()


def read_names(src):
    """Each C file's stem with the lexer's symbol, its name and its other names."""
    lexers = {}
    for c in src.glob("*.c"):
        m = re.search(r'^const rx_lexer (rx_lexer_\w+) = \{("(?:[^"\\]|\\.)*"),', c.read_text("utf-8"), re.M)
        if m:
            lexers[m[1]] = (c.stem, c_string(m[2]), [])
    table = (src / "all.c").read_text("utf-8").split("rx_names[] =")[1].split("rx_nnames")[0]
    for name, symbol in re.findall(r'^\t\{("(?:[^"\\]|\\.)*"), &(\w+)\},$', table, re.M):
        name = c_string(name)
        if name != lexers[symbol][1]:
            lexers[symbol][2].append(name)
    return lexers


def main(argv):
    if argv[:1] in (["-h"], ["--help"]):
        print(__doc__, end="")
        return
    if len(argv) < 2 or argv[0].startswith("-"):
        print("E22: give REGLEX and OUT", file=sys.stderr)
        print(__doc__, end="", file=sys.stderr)
        sys.exit(22)
    reglex, out, names = str(pathlib.Path(argv[0]).resolve()), pathlib.Path(argv[1]), argv[2:]
    out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        src, js = pathlib.Path(tmp, "c"), pathlib.Path(tmp, "js")
        run(reglex, "c", "--code-states=0", *([] if names else ["--all"]), src, *names)
        run(reglex, "js", js, "json")
        lexers = read_names(src)

        def compile_one(stem):
            # The runtime decides the speed, the lexers the size.
            run(*CC, "-O2" if stem in RUNTIME else "-Os", "-c", src / f"{stem}.c", "-o", src / f"{stem}.o")

        def link_one(symbol):
            stem = lexers[symbol][0]
            run(*CC, "-O2", *LINK, f"-DLEXER={symbol}", f"-I{src}", HERE / "glue.c",
                *(src / f"{s}.o" for s in (stem, *RUNTIME)), "-o", out / f"{stem}.wasm")

        with concurrent.futures.ThreadPoolExecutor(len(os.sched_getaffinity(0))) as pool:
            stems = [*RUNTIME, *(stem for stem, _, _ in lexers.values())]
            list(pool.map(compile_one, sorted(stems, key=lambda s: -(src / f"{s}.c").stat().st_size)))
            list(pool.map(link_one, lexers))
        rows = "".join(f'\t[new URL("./{stem}.wasm", import.meta.url), {json.dumps([name, *sorted(others)], ensure_ascii=False)[1:]},\n'
                       for stem, name, others in sorted(lexers.values()))
        (out / "lexers.js").write_text("// Each module with its lexer's name and the other names it goes by. A bundler\n"
                                       f"// finds the modules by their addresses here.\nexport const LEXERS = [\n{rows}];\n", "utf-8")
        shutil.copyfile(js / "tables.js", out / "tables.js")
        shutil.copyfile(src / "LICENSE.reglex", out / "LICENSE.reglex")
    for name in ("reglex.js", "reglex.d.ts", "README.md", "package.json"):
        shutil.copyfile(HERE / name, out / name)


if __name__ == "__main__":
    main(sys.argv[1:])
