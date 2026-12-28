"""Syntax highlighting for 320 languages, compiled to C."""

import ctypes
import os
import pathlib

__all__ = ["css", "html", "languages", "themes"]

_here = pathlib.Path(__file__).parent
_lib = ctypes.CDLL(str(_here / ("reglex.dll" if os.name == "nt" else "libreglex.so")))


def _function(name, result, *arguments):
    f = getattr(_lib, name)
    f.restype, f.argtypes = result, arguments
    return f


_find = _function("reglex_find", ctypes.c_void_p, ctypes.c_char_p)
_match = _function("reglex_match", ctypes.c_void_p, ctypes.c_char_p)
_language = _function("reglex_language", ctypes.c_char_p, ctypes.c_int)
_free = _function("reglex_free", None, ctypes.c_void_p)
_html = _function(
    "reglex_html", ctypes.c_void_p, ctypes.c_void_p, ctypes.c_char_p, ctypes.c_size_t, ctypes.c_int,
    ctypes.POINTER(ctypes.c_size_t), ctypes.POINTER(ctypes.c_char_p),
)


def _utf8(text):
    try:
        return text.encode()
    except UnicodeEncodeError:  # half of a surrogate pair
        return text.encode("utf-16", "surrogatepass").decode("utf-16", "replace").encode()


def _lexer(find, name):
    b = _utf8(name)
    lexer = None if b"\0" in b else find(b)
    if not lexer:
        raise LookupError(f"no language for {name!r}")
    return lexer


def html(text, language=None, *, filename=None, pre=True):
    """Give text, a str or UTF-8 bytes, as HTML with a CSS class on each token.

    language is a name or an alias, eg "python" or "py". Without it, the name
    of the file decides, which is not read. A language or file that has no
    lexer raises LookupError. With pre=False the tokens come without the
    <pre> around them and the elements of the lines.
    """
    if language is not None:
        lexer = _lexer(_find, language)
    elif filename is not None:
        lexer = _lexer(_match, os.path.basename(os.fsdecode(filename)))
    else:
        raise TypeError("html needs a language or a filename")
    data = _utf8(text) if isinstance(text, str) else bytes(text)
    size, trouble = ctypes.c_size_t(), ctypes.c_char_p()
    p = _html(lexer, data, len(data), bool(pre), ctypes.byref(size), ctypes.byref(trouble))
    if not p:
        raise ValueError((trouble.value or b"out of memory").decode())
    try:
        return ctypes.string_at(p, size.value).decode()
    finally:
        _free(p)


def languages():
    """Give the names of the languages, sorted."""
    names, i = [], 0
    while (name := _language(i)) is not None:
        names.append(name.decode())
        i += 1
    return sorted(names, key=str.lower)


def themes():
    """Give the names of the themes, sorted."""
    return sorted(p.stem for p in (_here / "themes").glob("*.css"))


def css(theme="github"):
    """Give the style sheet of a theme for the classes that html writes."""
    if theme not in themes():
        raise LookupError(f"no theme {theme!r}")
    return (_here / "themes" / f"{theme}.css").read_text("utf-8")
