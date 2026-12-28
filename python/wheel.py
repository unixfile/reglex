#!/usr/bin/env python3
"""Usage:
  wheel.py PLATFORM REGLEX OUT [NAME...]
  wheel.py -h | --help

Builds the Python package for PLATFORM as a wheel in the directory OUT and
prints its name. PLATFORM is linux-amd64, linux-arm64 or windows-amd64.
REGLEX is the command reglex, which writes the lexers. With NAMEs the wheel
holds only those lexers, for a quick trial.

It runs on Linux on x86-64 and takes gcc, ld.lld and, for the other
platforms, aarch64-linux-gnu-gcc and x86_64-w64-mingw32-gcc.
"""

import base64
import concurrent.futures
import hashlib
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import zipfile

HERE = pathlib.Path(__file__).resolve().parent
# lld keeps one copy of the tables that lexers have in common.
FOLD = ["-fuse-ld=lld", "-Wl,--icf=all", "-Wl,--ignore-data-address-equality"]
# The compiler, its flags, those of the linker, the library and the wheel's tag.
PLATFORMS = {
    "linux-amd64": ("gcc", ["-fPIC"], FOLD, "libreglex.so", "manylinux_2_17_x86_64.manylinux2014_x86_64"),
    "linux-arm64": ("aarch64-linux-gnu-gcc", ["-fPIC"], FOLD, "libreglex.so", "manylinux_2_17_aarch64.manylinux2014_aarch64"),
    "windows-amd64": ("x86_64-w64-mingw32-gcc", [], ["-static-libgcc"], "reglex.dll", "win_amd64"),
}


def fail(code, message):
    print(f"E{code}: {message}", file=sys.stderr)
    sys.exit(code)


def run(*command):
    p = subprocess.run(command, capture_output=True, text=True)
    if p.returncode:
        fail(5, f"{command[0]} failed: {p.stderr.strip()[-2000:]}")
    return p.stdout


def python_version(version):
    """v1.2.3 is 1.2.3; a commit without a tag is a development version."""
    if re.fullmatch(r"v\d+\.\d+\.\d+", version):
        return version[1:]
    return "0.0.0.dev0+" + re.sub(r"[^a-z0-9]+", ".", version.lower()).strip(".")


def compile_library(cc, flags, link, src, out):
    def one(c):
        # The runtime decides the speed, the lexers the size.
        own = c.stem in ("rt", "tables", "all", "glue")
        o = c.with_suffix(".o")
        run(cc, "-std=c99", "-O2" if own else "-Os", "-fvisibility=hidden", *flags, "-fdata-sections", "-ffunction-sections",
            "-fno-asynchronous-unwind-tables", f"-I{src}", "-c", str(c), "-o", str(o))
        return str(o)

    files = sorted([*src.glob("*.c")], key=lambda c: (-c.stat().st_size, c.name))
    with concurrent.futures.ThreadPoolExecutor(len(os.sched_getaffinity(0))) as pool:
        objects = sorted(pool.map(one, files))
    # A file of arguments, since 320 names are long.
    (src / "objects").write_text("\n".join(objects))
    run(cc, "-shared", "-s", *link, "-Wl,--gc-sections", "-o", str(out), f"@{src / 'objects'}")


def write_wheel(path, files):
    """Writes files, pairs of name and bytes, and their sums; the same files give the same wheel."""
    info = next(name for name, _ in files if name.endswith("/METADATA")).rsplit("/", 1)[0]
    record = []
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        def add(name, data):
            i = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
            i.external_attr, i.compress_type = 0o100644 << 16, zipfile.ZIP_DEFLATED
            z.writestr(i, data)

        for name, data in sorted(files):
            add(name, data)
            digest = base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=").decode()
            record.append(f"{name},sha256={digest},{len(data)}\n")
        add(f"{info}/RECORD", "".join(record) + f"{info}/RECORD,,\n")


def main(argv):
    if argv[:1] in (["-h"], ["--help"]):
        print(__doc__, end="")
        return
    if len(argv) < 3 or argv[0].startswith("-") or argv[0] not in PLATFORMS:
        print("E22: give a PLATFORM, REGLEX and OUT", file=sys.stderr)
        print(__doc__, end="", file=sys.stderr)
        sys.exit(22)
    cc, flags, link, library, tag = PLATFORMS[argv[0]]
    reglex, out, names = str(pathlib.Path(argv[1]).resolve()), pathlib.Path(argv[2]), argv[3:]
    version = python_version(re.search(r"^version=(.*)$", run(reglex, "-V"), re.M)[1])
    with tempfile.TemporaryDirectory() as tmp:
        src, themes = pathlib.Path(tmp, "c"), pathlib.Path(tmp, "themes")
        run(reglex, "c", "--code-states=0", *([] if names else ["--all"]), str(src), *names)
        run(reglex, "c", str(themes), *(f"styles/{p.stem}" for p in sorted((HERE.parent / "chroma/styles").glob("*.xml"))))
        (src / "glue.c").write_bytes((HERE / "glue.c").read_bytes())
        compile_library(cc, flags, link, src, pathlib.Path(tmp, library))
        info = f"reglex-{version}.dist-info"
        readme = (HERE / "README.md").read_text("utf-8")
        metadata = f"""Metadata-Version: 2.4
Name: reglex
Version: {version}
Summary: Syntax highlighting for 320 languages, compiled to C
Project-URL: Homepage, https://reglex.frans.sh
Project-URL: Source, https://github.com/unixfile/reglex
Keywords: syntax,highlighting,highlighter,lexer,chroma,pygments
License-File: LICENSE
Requires-Python: >=3.9
Description-Content-Type: text/markdown

{readme}"""
        tags = "".join(f"Tag: py3-none-{t}\n" for t in tag.split("."))
        files = [
            *((f"reglex/{p.name}", p.read_bytes()) for p in (HERE / "src/reglex").iterdir() if p.is_file()),
            *((f"reglex/themes/{p.name}", p.read_bytes()) for p in themes.glob("*.css")),
            (f"reglex/{library}", pathlib.Path(tmp, library).read_bytes()),
            (f"{info}/METADATA", metadata.encode()),
            (f"{info}/WHEEL", f"Wheel-Version: 1.0\nGenerator: reglex\nRoot-Is-Purelib: false\n{tags}".encode()),
            (f"{info}/licenses/LICENSE", (src / "LICENSE.reglex").read_bytes()),
        ]
        out.mkdir(parents=True, exist_ok=True)
        path = out / f"reglex-{version}-py3-none-{tag}.whl"
        write_wheel(path, files)
    print(path)


if __name__ == "__main__":
    main(sys.argv[1:])
