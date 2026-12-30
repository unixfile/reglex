# make lists the examples. make test runs them all and checks what they print.
EXAMPLES = $(patsubst %/Makefile,%,$(wildcard */Makefile))

.PHONY: list test clean $(EXAMPLES)

list:
	@for e in $(EXAMPLES); do $(MAKE) -s --no-print-directory -C $$e describe; done

test: $(EXAMPLES)

$(EXAMPLES):
	$(MAKE) -C $@ test

clean:
	for e in $(EXAMPLES); do $(MAKE) -C $$e clean || exit; done
