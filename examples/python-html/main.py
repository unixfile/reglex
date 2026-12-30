import sys

import reglex

with open(sys.argv[1], encoding="utf-8") as f:
    html = reglex.html(f.read(), "json")
print(f"<!doctype html>\n<style>\n{reglex.css('github')}</style>\n{html}")
