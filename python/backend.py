"""Builds the package reglex as a wheel, for pip: compiles c/ and packs it with reglex/.

It takes a C compiler, cc or that of the variable CC, and nothing from PyPI.
"""

import base64
import concurrent.futures
import contextlib
import hashlib
import os
import pathlib
import re
import shlex
import subprocess
import sys
import sysconfig
import tempfile
import zipfile


class Failure(Exception):
    """An errno and a message; many files compile at once, and one report is enough."""


@contextlib.contextmanager
def reporting():
    """Ends the program with the report of a Failure."""
    try:
        yield
    except Failure as e:
        code, message = e.args
        print(f"E{code}: {message}", file=sys.stderr)
        sys.exit(code)


def run(*command):
    try:
        p = subprocess.run(command, capture_output=True, text=True)
    except FileNotFoundError:
        raise Failure(2, f"{command[0]}: not found") from None
    if p.returncode:
        raise Failure(5, f"{command[0]} failed: {p.stderr.strip()[-2000:]}")
    return p.stdout


def compile_library(cc, flags, link, src, out):
    """Compiles the C in src into the library out; cc is a list, eg ["gcc"]."""
    with tempfile.TemporaryDirectory() as tmp:
        def one(c):
            # The runtime decides the speed, the lexers the size.
            own = c.stem in ("rt", "tables", "all", "reglex-glue")
            o = pathlib.Path(tmp, c.stem + ".o")
            run(*cc, "-std=c99", "-O2" if own else "-Os", "-fvisibility=hidden", *flags, "-fdata-sections", "-ffunction-sections",
                "-fno-asynchronous-unwind-tables", f"-I{src}", "-c", str(c), "-o", str(o))
            return str(o)

        files = sorted(src.glob("*.c"), key=lambda c: (-c.stat().st_size, c.name))
        with concurrent.futures.ThreadPoolExecutor(os.cpu_count()) as pool:
            objects = sorted(pool.map(one, files))
        # A file of arguments, since 320 names are long.
        arguments = pathlib.Path(tmp, "objects")
        arguments.write_text("\n".join(objects))
        run(*cc, "-shared", "-s", *link, "-Wl,--gc-sections", "-o", str(out), f"@{arguments}")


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


def pack(root, out, tag, library, readme=""):
    """Packs the package in root, with its compiled library, into the directory out and gives the wheel's path."""
    project = (root / "pyproject.toml").read_text("utf-8")
    version, summary = (re.search(rf'^{key} = "(.*)"$', project, re.M)[1] for key in ("version", "description"))
    chroma = re.search(r"chroma (\S+),", summary)[1]
    home = "https://github.com/alecthomas/chroma"
    readme = readme.replace(f"[chroma]({home})", f"[chroma {chroma}]({home}/tree/{chroma})")
    info = f"reglex-{version}.dist-info"
    metadata = f"""Metadata-Version: 2.4
Name: reglex
Version: {version}
Summary: {summary}
Project-URL: Homepage, https://reglex.frans.sh
Project-URL: Source, https://github.com/unixfile/reglex
Keywords: syntax,highlighting,highlighter,lexer,chroma,pygments
License-File: LICENSE
Requires-Python: >=3.9
Description-Content-Type: text/markdown

{readme}"""
    tags = "".join(f"Tag: py3-none-{t}\n" for t in tag.split("."))
    package = root / "reglex"
    files = [
        *((f"reglex/{p.name}", p.read_bytes()) for p in package.iterdir() if p.is_file()),
        *((f"reglex/themes/{p.name}", p.read_bytes()) for p in (package / "themes").glob("*.css")),
        (f"reglex/{library.name}", library.read_bytes()),
        (f"{info}/METADATA", metadata.encode()),
        (f"{info}/WHEEL", f"Wheel-Version: 1.0\nGenerator: reglex\nRoot-Is-Purelib: false\n{tags}".encode()),
        (f"{info}/entry_points.txt", b"[console_scripts]\nreglex = reglex.__main__:main\n"),
        (f"{info}/licenses/LICENSE", (root / "LICENSE.reglex").read_bytes()),
    ]
    out.mkdir(parents=True, exist_ok=True)
    path = out / f"reglex-{version}-py3-none-{tag}.whl"
    write_wheel(path, files)
    return path


def build_wheel(wheel_directory, config_settings=None, metadata_directory=None):
    """The call by which pip builds a package, of PEP 517."""
    root = pathlib.Path(__file__).resolve().parent
    windows = os.name == "nt"
    cc = shlex.split(os.environ.get("CC") or ("gcc" if windows else "cc"))
    with reporting(), tempfile.TemporaryDirectory() as tmp:
        library = pathlib.Path(tmp, "reglex.dll" if windows else "libreglex.so")
        compile_library(cc, [] if windows else ["-fPIC"], ["-static-libgcc"] if windows else [], root / "c", library)
        tag = re.sub(r"[-.]", "_", sysconfig.get_platform())
        return pack(root, pathlib.Path(wheel_directory), tag, library).name


def build_editable(wheel_directory, config_settings=None, metadata_directory=None):
    """The call of PEP 660, by which uv builds a package inside a project. The library is compiled, so it is a plain wheel."""
    return build_wheel(wheel_directory, config_settings, metadata_directory)
