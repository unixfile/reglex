# Examples

Each directory holds a small program that uses reglex, and a Makefile that builds and runs it:

| Directory | Shows | Needs |
|---|---|---|
| [c-html](c-html) | a JSON file as an HTML page, in C | a C compiler |
| [python-html](python-html) | the same page, in Python | uv, a C compiler |
| [ruby-html](ruby-html) | the same page, in Ruby | Ruby, a C compiler |
| [rust-html](rust-html) | the same page, in Rust through the C version | rustc, a C compiler |
| [go-terminal](go-terminal) | a Go file in colour in the terminal | Go |
| [web-page](web-page) | a web page whose code blocks get their colours in the browser | Python, to serve it |

```sh
cd c-html
make
```

`make` in this directory lists the examples, and `make test` runs them all and compares what they print. The four that write HTML give [the same page](tea.html).

`go-terminal` takes the lexer from the module [reglex-go](https://github.com/unixfile/reglex-go). The others write their lexers with the command `reglex` into `out/`. The command is built from this checkout, which takes Go. To use one that you have installed, run `make REGLEX=reglex`.

A new example is a directory with a Makefile that sets a few variables and includes [example.mk](example.mk), which describes them.
