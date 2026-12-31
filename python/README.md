# reglex

Syntax highlighting for 320 languages in one call, compiled to C. The lexers are those of [chroma](https://github.com/alecthomas/chroma), and the output is HTML with the CSS classes of Pygments and chroma.

With [uv](https://docs.astral.sh/uv/) this writes a file as a web page, with nothing installed first:

```sh
uvx reglex setup.py > setup.html
```

`--theme=dracula` gives other colours, and `--fragment` the `<pre>` alone. `uvx reglex -h` has the rest.

In a project:

```sh
uv add reglex
```

```python
import reglex

print(reglex.html("x = 1\n", "python"))
print(reglex.css("github"))
```

- `html(text, language)` gives a `<pre class="chroma">` with an element for each line. `language` is a name or an alias
- `html(text, filename="setup.py")` goes by the name of the file
- `html(text, language, pre=False)` gives the tokens alone
- `css(theme)` gives the style sheet of a theme
- `languages()` and `themes()` list the names

A language that reglex lacks raises `LookupError`. Other threads run during a call.

The packages are for Linux with glibc on x86-64 and arm64, and for Windows on x86-64. They need Python 3.9 or later and nothing else.

[reglex.frans.sh](https://reglex.frans.sh) has a demo of each language and theme.
