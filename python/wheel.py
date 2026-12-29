#!/usr/bin/env python3
"""Usage:
  wheel.py PLATFORM REGLEX OUT [NAME...]
  wheel.py -h | --help

Builds the Python package for PLATFORM as a wheel in the directory OUT and
prints its name. PLATFORM is linux-amd64, linux-arm64 or windows-amd64.
REGLEX is the command reglex, which writes the package's source. With NAMEs
the wheel holds only those lexers, for a quick trial.

It runs on Linux on x86-64 and takes gcc, ld.lld and, for the other
platforms, aarch64-linux-gnu-gcc and x86_64-w64-mingw32-gcc.
"""

import pathlib
import sys
import tempfile

import backend

HERE = pathlib.Path(__file__).resolve().parent
# lld keeps one copy of the tables that lexers have in common.
FOLD = ["-fuse-ld=lld", "-Wl,--icf=all", "-Wl,--ignore-data-address-equality"]
# By default ld takes the time and an address made from the path of the output.
# The address is ld's own for a DLL without that.
SAME = ["-Wl,--no-insert-timestamp", "-Wl,--disable-auto-image-base", "-Wl,--image-base=0x180000000"]
# The compiler, its flags, those of the linker, the library and the wheel's tag.
PLATFORMS = {
    "linux-amd64": ("gcc", ["-fPIC"], FOLD, "libreglex.so", "manylinux_2_17_x86_64.manylinux2014_x86_64"),
    "linux-arm64": ("aarch64-linux-gnu-gcc", ["-fPIC"], FOLD, "libreglex.so", "manylinux_2_17_aarch64.manylinux2014_aarch64"),
    "windows-amd64": ("x86_64-w64-mingw32-gcc", [], ["-static-libgcc", *SAME], "reglex.dll", "win_amd64"),
}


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
    with backend.reporting(), tempfile.TemporaryDirectory() as tmp:
        root, library = pathlib.Path(tmp, "package"), pathlib.Path(tmp, library)
        backend.run(reglex, "python", *([] if names else ["--all"]), str(root), *names)
        backend.compile_library([cc], flags, link, root / "c", library)
        print(backend.pack(root, out, tag, library, (HERE / "README.md").read_text("utf-8")))


if __name__ == "__main__":
    main(sys.argv[1:])
