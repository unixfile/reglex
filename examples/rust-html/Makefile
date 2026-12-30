COMMENT  = a JSON file as an HTML page, in Rust through the C version
TOOLS    = rustc cc ar
GENERATE = c json styles/github
BUILD    = cd out && cc -std=c99 -O2 -I. -c ../highlight.c *.c && ar rc libhighlight.a *.o && rustc -O -L. -o main ../main.rs
RUN      = out/main out/github.css ../tea.json
EXPECTED = ../tea.html
include ../example.mk
