#!/usr/bin/env python3
"""Usage:
  site.py OUT DIR...
  site.py -h | --help

Writes a Hugo site into the new directory OUT, with a page for each file of
source code under each DIR. A page is one block of code. Files with a shortcode
of Hugo's or a mark that Hugo looks for in the pages it wrote are left out, since
Hugo would act on it, and those over 200 kB.
"""

import os
import sys

EXTS = set("go c h cpp cs java kt js ts tsx jsx py rb rs php lua sh css scss html xml yaml json toml md sql nix vim pl diff proto".split())
CONFIG = """baseURL = "https://example.org/"
title = "Code"
disableKinds = ["taxonomy", "term", "rss", "sitemap", "404"]
timeout = "300s"

[markup.highlight]
noClasses = false
"""


# Shortcodes, and what Hugo puts into a page to replace it at the end.
HUGOS = ("{{<", "{{%", "__hdeferred", "HAHAHUGO")


def files(top):
    """The files of top, and the language of each: that of its name, or for
    chroma's samples that of the directory."""
    for d, dirs, names in os.walk(top):
        dirs[:] = sorted(x for x in dirs if not x.startswith("."))
        for n in sorted(names):
            base, _, ext = n.rpartition(".")
            path = os.path.join(d, n)
            if ext == "actual":
                yield path, base
            elif ext in EXTS and not os.path.islink(path):
                yield path, ext


def main():
    args = sys.argv[1:]
    if args in (["-h"], ["--help"]):
        print(__doc__, end="")
        return
    if len(args) < 2 or args[0].startswith("-"):
        print(f"E22: want OUT and DIR\n{__doc__}", end="", file=sys.stderr)
        sys.exit(22)
    out, tops = args[0], args[1:]
    os.makedirs(f"{out}/layouts")
    os.makedirs(f"{out}/content")
    with open(f"{out}/hugo.toml", "w") as f:
        f.write(CONFIG)
    with open(f"{out}/layouts/all.html", "w") as f:
        f.write("<!doctype html><title>{{ .Title }}</title>{{ .Content }}\n")
    pages = size = 0
    for top in tops:
        for path, lang in files(top):
            with open(path, "rb") as f:
                b = f.read()
            try:
                t = b.decode()
            except UnicodeDecodeError:
                continue
            if not t or len(b) > 200_000 or any(x in t for x in (*HUGOS, "\0", "\r")):
                continue
            fence = "```"
            while fence in t:
                fence += "`"
            text = t.rstrip("\n")
            with open(f"{out}/content/{pages}.md", "w", newline="") as f:
                f.write(f"---\ntitle: {lang} {pages}\n---\n{fence}{lang}\n{text}\n{fence}\n")
            pages += 1
            size += len(b)
    print(f"{pages} pages, {size / 1e6:.1f} MB")


if __name__ == "__main__":
    main()
