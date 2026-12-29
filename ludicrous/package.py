#!/usr/bin/env python3
"""Usage:
  package.py [--reglex-dir=DIR] [--build=DIR] REGLEX TEXTS OUT VERSION
  package.py -h | --help

Writes the Go module github.com/unixfile/reglex-ludicrous into the new
directory OUT: every lexer as machine code for Linux on amd64, and a package
that brings them all. REGLEX is the command reglex, which writes the lexers as
C. TEXTS holds a directory of texts for each language, on which gcc records a
profile; doc/ludicrous.md says how to make it. VERSION is the version of reglex
that the module needs, eg v0.3.0.

Options:
  --reglex-dir=DIR  Take reglex from the directory DIR and not from VERSION,
                    for a trial of a version that is not published.
  --build=DIR       Keep the C and the objects in DIR. A later run takes the
                    objects from there if the C, the texts and gcc are the same.
  -h --help         Show this screen.

It takes gcc, GNU ld, nm and Go. gcc needs over an hour on 24 threads and
several GB of memory for the largest files.
"""

import concurrent.futures
import hashlib
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
CC = ["gcc", "-std=c99", "-w", "-ffreestanding", "-fno-builtin", "-fPIC", "-fno-stack-protector",
      "-fno-asynchronous-unwind-tables", "-fcf-protection=none", "-DRX_ORIGIN"]
LD = ["ld", "-shared", "-Bsymbolic", "-s", "--gc-sections", "-z", "norelro", "-z", "noseparate-code",
      "-z", "max-page-size=4096"]
RECORD = ["-fprofile-generate", "-fprofile-update=single"]
USE = ["-include", HERE / "c" / "hidden.h", "-fprofile-use", "-fprofile-correction"]
MAIN = """#include "reglex.h"
extern const rx_lexer rx_lexer_{0} __attribute__((visibility("hidden")));
const rx_lexer *const lud_lexer = &rx_lexer_{0};
const rx_name rx_names[1] = {{{{0, 0}}}}, rx_globs[1] = {{{{0, 0}}}};
const int32_t rx_nnames = 0, rx_nglobs = 0;
"""


def fail(code, message):
    print(f"E{code}: {message}", file=sys.stderr)
    sys.exit(code)


def run(*command, **more):
    p = subprocess.run([str(c) for c in command], capture_output=True, text=True, **more)
    if p.returncode:
        fail(5, f"{command[0]} failed: {(p.stderr or p.stdout).strip()[-2000:]}")
    return p.stdout


def side_by_side(function, items):
    with concurrent.futures.ThreadPoolExecutor(len(os.sched_getaffinity(0))) as pool:
        list(pool.map(function, items))


def key(c, texts, version):
    """A sum of all that the objects are made from. The version of reglex in
    the C is left out, since no image holds it."""
    h = hashlib.sha256(run("gcc", "--version").encode())
    h.update(repr([str(x) for x in CC + RECORD + USE[2:]]).encode())
    v = version.encode()
    for f in sorted([*c.glob("*.[ch]"), *(HERE / "c").iterdir()]):
        # The version is in the first line and in rx_version. A comment may
        # have the same one as an example, and it stays.
        first, end, rest = f.read_bytes().partition(b"\n")
        rest = rest.replace(b'rx_version[] = "' + v, b'rx_version[] = "')
        h.update(f.name.encode() + b"\0" + first.replace(v, b"") + end + rest)
    for f in sorted(p for p in texts.glob("*/*") if p.is_file()):
        h.update(str(f.relative_to(texts)).encode() + b"\0" + hashlib.sha256(f.read_bytes()).digest())
    return h.hexdigest()


def compile_all(c, texts):
    """Compile the C in c twice: to record a profile on texts, and with it."""
    def build(sources, flags):
        def one(f):
            run(*CC, "-fvisibility=hidden", f"-I{c}", "-O3", *flags, "-c", f, "-o", f"{f}.o")
        side_by_side(one, sorted(sources, key=lambda f: -f.stat().st_size))
    lexers = list(c.glob("*.c"))
    # The names of the files are in the profile, so they stay the same.
    train = c / "train.c"
    shutil.copyfile(HERE / "c" / "train.c", train)
    build([*lexers, train], RECORD)
    run("gcc", "-fprofile-generate", "-o", c / "train", *sorted(c.glob("*.o")))
    print(run(c / "train", texts).strip(), file=sys.stderr)
    for f in (train, c / "train.c.o", c / "train"):
        f.unlink()
    shutil.copyfile(HERE / "c" / "shim.c", c / "shim.c")
    build([*lexers, c / "shim.c"], USE)


def link_all(c, names, out):
    """Link a library for each language, which holds only its own tables."""
    flags = [*CC, "-O2", f"-I{c}"]
    (out / "map").write_text("{ global: lud_lex; lud_lexer; local: *; };\n")
    run(*flags, "-fvisibility=hidden", "-fdata-sections", *USE[:2], "-c", "-o", out / "tables.o", c / "tables.c")

    def one(name):
        main, so = out / f"{name}.main.c", out / f"{name}.so"
        main.write_text(MAIN.format(name))
        run(*flags, "-c", "-o", f"{main}.o", main)
        run(*LD, f"--version-script={out / 'map'}", "-o", so, f"{main}.o",
            c / f"{name}.c.o", c / "rt.c.o", c / "shim.c.o", out / "tables.o")
        missing = run("nm", "-D", "-u", so).strip()
        if missing:
            fail(5, f"{name} needs what no library gives it: {missing}")
    side_by_side(one, names)


def main():
    args, options = sys.argv[1:], {}
    if args in (["-h"], ["--help"]):
        print(__doc__, end="")
        return
    while args and args[0].startswith("-"):
        name, _, value = args.pop(0).partition("=")
        if name not in ("--reglex-dir", "--build") or not value:
            args = []
            break
        options[name] = pathlib.Path(value).resolve()
    if len(args) != 4:
        print(f"E22: wrong arguments\n{__doc__}", end="", file=sys.stderr)
        sys.exit(22)
    reglex, texts, out, version = pathlib.Path(args[0]).resolve(), pathlib.Path(args[1]), pathlib.Path(args[2]), args[3]
    if out.exists() and any(out.iterdir()):
        fail(17, f"{out} is not empty")
    if not any(texts.glob("*/*")):
        fail(2, f"no texts in {texts}")
    about = run(reglex, "-V")
    made = re.search(r"^version=(.*)$", about, re.M)[1]
    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        run(reglex, "c", "--code-states=max", "--all", tmp / "c")
        c = options.get("--build", tmp / "build")
        want, mark = key(tmp / "c", texts, made), c / "made-from"
        if not mark.exists() or mark.read_text() != want:
            if c.exists() and any(c.iterdir()):
                fail(17, f"{c} holds objects of other lexers, texts or another gcc")
            shutil.copytree(tmp / "c", c, dirs_exist_ok=True)
            compile_all(c, texts)
            mark.write_text(want)
        names = re.findall(r"^extern const rx_lexer rx_lexer_(.*);$", (c / "all.c").read_text(), re.M)
        libraries = tmp / "so"
        libraries.mkdir()
        link_all(c, names, libraries)
        shutil.copytree(HERE / "module", out, dirs_exist_ok=True)
        print(run("go", "run", HERE / "pack.go", libraries, c / "all.c", out).strip(), file=sys.stderr)
        shutil.copyfile(tmp / "c" / "LICENSE.reglex", out / "LICENSE")
    (out / "VERSION").write_text(about)
    mod = out / "go.mod"
    text = re.sub(r"(unixfile/reglex) v\S+", rf"\1 {version}", mod.read_text())
    if "--reglex-dir" in options:
        text += f"\nreplace github.com/unixfile/reglex => {options['--reglex-dir']}\n"
    mod.write_text(text)


if __name__ == "__main__":
    main()
