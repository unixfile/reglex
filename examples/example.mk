# What the examples have in common. A Makefile that includes this file sets:
#   COMMENT   what the example shows, in one line
#   TOOLS     the programs it needs
#   GENERATE  what reglex writes into out/: a command, then lexers and themes
#   BUILD     the commands that build it, if any
#   RUN       the command that runs it
#   EXPECTED  a file with what it prints
# REGLEX is the command reglex. It is built from this checkout, which takes Go.
# With one of your own: make REGLEX=reglex
SHELL = /bin/sh
.DELETE_ON_ERROR:
.DEFAULT_GOAL = run
.PHONY: run test build describe clean reglex

ifeq ($(origin REGLEX),undefined)
REGLEX = ../../reglex
reglex:
	@$(MAKE) -s --no-print-directory -C ../.. reglex
endif

describe:
	@printf '%-12s %s (%s)\n' '$(notdir $(CURDIR))' '$(COMMENT)' '$(TOOLS)'

build: $(if $(GENERATE),reglex)
	@for t in $(TOOLS); do command -v $$t >/dev/null || { echo "this example needs $$t" >&2; exit 1; }; done
	rm -rf out
	mkdir out
	$(if $(GENERATE),$(REGLEX) $(firstword $(GENERATE)) out $(wordlist 2,99,$(GENERATE)))
	$(BUILD)

run: build
	$(RUN)

ifdef EXPECTED
test: build
	$(RUN) >out/printed
	diff $(EXPECTED) out/printed
endif

clean:
	rm -rf out
