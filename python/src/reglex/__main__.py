"""Usage:
  reglex [--language=NAME] [--theme=NAME] [--] [FILE]
  reglex --fragment [--language=NAME] [--] [FILE]
  reglex -h | --help
  reglex -V | --version

Writes FILE as a web page with highlighted code to stdout. Without FILE it
reads stdin and needs --language.

Options:
  --language=NAME  The language, eg python or py. By default the name of
                   FILE decides.
  --theme=NAME     The colours, eg dracula [default: github].
  --fragment       Write the <pre> element alone, without its style sheet.
  -h --help        Show this screen.
  -V --version     Show the version and where it comes from.
"""

import errno
import getopt
import html
import os
import pathlib
import sys

import reglex

PAGE = """<!doctype html>
<html>
<head>
<meta charset="utf-8">
<title>{title}</title>
<style>
{css}</style>
</head>
<body class="bg">
{code}</body>
</html>
"""


class Failure(Exception):
    """An errno and a message."""


def parse(argv):
    """Give the options, by their names, and the file or None."""
    try:
        pairs, rest = getopt.gnu_getopt(argv, "hV", ["help", "version", "fragment", "language=", "theme="])
    except getopt.GetoptError as e:
        raise Failure(errno.EINVAL, str(e)) from None
    options = {{"-h": "--help", "-V": "--version"}.get(name, name): value for name, value in pairs}
    if "--help" in options or "--version" in options:
        return options, None
    if len(rest) > 1:
        raise Failure(errno.EINVAL, "give one FILE")
    if "--fragment" in options and "--theme" in options:
        raise Failure(errno.EINVAL, "--theme does nothing with --fragment")
    if not rest and "--language" not in options:
        raise Failure(errno.EINVAL, "give a FILE, or --language for stdin")
    return options, rest[0] if rest else None


def write(options, file):
    """Give what the command writes for file, as bytes."""
    try:
        css = "" if "--fragment" in options else reglex.css(options.get("--theme", "github"))
        # The name is looked up before stdin is read, which may be a terminal.
        reglex.html("", options.get("--language"), filename=file)
    except LookupError as e:
        hint = "" if "--language" in options or "language" not in str(e) else "; name one with --language"
        raise Failure(errno.ENOENT, f"{e.args[0]}{hint}") from None
    if file is None:
        text = sys.stdin.buffer.read()
    else:
        try:
            text = pathlib.Path(file).read_bytes()
        except OSError as e:
            raise Failure(e.errno or errno.EIO, f"{file}: {e.strerror}") from None
    code = reglex.html(text, options.get("--language"), filename=file)
    if "--fragment" not in options:
        code = PAGE.format(title=html.escape(os.path.basename(file or options["--language"])), css=css, code=code)
    return code.encode("utf-8", "replace")


def main(argv=None):
    try:
        options, file = parse(sys.argv[1:] if argv is None else argv)
        if "--help" in options:
            out = __doc__.encode()
        elif "--version" in options:
            out = pathlib.Path(__file__).with_name("version.txt").read_bytes()
        else:
            out = write(options, file)
        sys.stdout.buffer.write(out)
        sys.stdout.buffer.flush()
    except Failure as e:
        code, message = e.args
        print(f"E{code}: {message}", file=sys.stderr)
        if code == errno.EINVAL:
            print(__doc__, end="", file=sys.stderr)
        return code
    except BrokenPipeError:
        os.dup2(os.open(os.devnull, os.O_WRONLY), sys.stdout.fileno())
        return errno.EPIPE
    except KeyboardInterrupt:
        return 130
    return 0


if __name__ == "__main__":
    sys.exit(main())
