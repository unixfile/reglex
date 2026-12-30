COMMENT  = a web page whose code blocks get their colours in the browser
TOOLS    = python3
GENERATE = js python html css javascript styles/github
RUN      = python3 -m http.server --bind 127.0.0.1 8000
include ../example.mk

# Every file that the page names is there.
test: build
	for f in $$(sed -nE 's/.*(href|src)="([^"]*)".*/\2/p' index.html); do ls "$$f" || exit; done
