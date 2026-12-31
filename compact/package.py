#!/usr/bin/env python3
"""Usage:
  package.py [--reglex-dir=DIR] REGLEX OUT VERSION
  package.py -h | --help

Writes the Go module github.com/unixfile/reglex-compact into the directory
OUT: a package with every lexer as packed rules. REGLEX is the command reglex,
which writes the package. VERSION is the version of reglex that the module
needs, eg v0.4.0.

Options:
  --reglex-dir=DIR  Take reglex from the directory DIR and not from VERSION,
                    for a trial of a version that is not published.
  -h --help         Show this screen.
"""

import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
MODULE = "github.com/unixfile/reglex-compact"


def fail(code, message):
    print(f"E{code}: {message}", file=sys.stderr)
    sys.exit(code)


def main():
    args = sys.argv[1:]
    if args in (["-h"], ["--help"]):
        print(__doc__, end="")
        return
    local = None
    if args and args[0].startswith("--reglex-dir="):
        local = pathlib.Path(args.pop(0).partition("=")[2]).resolve()
    if len(args) != 3 or args[0].startswith("-"):
        print(f"E22: wrong arguments\n{__doc__}", end="", file=sys.stderr)
        sys.exit(22)
    reglex, out, version = args[0], pathlib.Path(args[1]), args[2]
    if out.exists() and any(out.iterdir()):
        fail(17, f"{out} is not empty")
    if subprocess.run([reglex, "compact", "--all", str(out)]).returncode:
        fail(5, "reglex did not write the lexers")
    own = (ROOT / "go.mod").read_text()
    chroma = re.search(r"chroma/v3 (v\S+)", own)[1]
    go = re.search(r"^go (\S+)", own, re.M)[1]
    (out / "README.md").write_text((ROOT / "compact" / "README.md").read_text().replace("CHROMA", chroma))
    (out / "lexers_test.go").write_text((ROOT / "golexers" / "lexers_test.go").read_text())
    # Go's documentation site knows a license by the name of its file.
    (out / "LICENSE.reglex").rename(out / "LICENSE")
    (out / "VERSION").write_text(subprocess.run([reglex, "-V"], check=True, capture_output=True, text=True).stdout)
    mod = f"module {MODULE}\n\ngo {go}\n\nrequire (\n\tgithub.com/alecthomas/chroma/v3 {chroma}\n\tgithub.com/unixfile/reglex {version}\n)\n"
    if local:
        mod += f"\nreplace github.com/unixfile/reglex => {local}\n"
    (out / "go.mod").write_text(mod)


if __name__ == "__main__":
    main()
