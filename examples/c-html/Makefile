COMMENT  = a JSON file as an HTML page, in C
TOOLS    = cc
GENERATE = c json styles/github
BUILD    = cc -std=c99 -O2 -Iout -o out/main main.c out/*.c
RUN      = out/main out/github.css <../tea.json
EXPECTED = ../tea.html
include ../example.mk
