BUILD   = build
WASM    = $(BUILD)/reglex-wasm
SOURCES = go.mod go.sum LICENSE \
	$(filter-out %_test.go,$(wildcard *.go rt/*.go rt/html/*.go)) \
	$(wildcard crt/*.[ch] js/*.js python/*.* python/src/reglex/*.* ruby/*.* ruby/lib/*.* \
	licenses/* compact/*.* chroma/lexers/*.xml chroma/styles/*.xml)

.DELETE_ON_ERROR:
.PHONY: all test check packages wasm release bench clean

all: reglex

# A commit changes the version that reglex -V prints.
reglex: $(SOURCES) $(wildcard .git/logs/HEAD)
	go build -o $@ .
	@touch $@

# Every lexer as wasm. It takes clang, wasi-libc and binaryen.
wasm: $(WASM)/package.json

# package.py writes package.json last. A commit alone does not build it again.
$(WASM)/package.json: $(SOURCES) $(wildcard wasm/*.*) | reglex
	wasm/package.py --wasm-opt ./reglex $(@D)
	@touch $@

# The Go tests, some 20 minutes. Go skips a package where nothing changed.
test:
	go test -timeout 1800s . ./rt/... ./site

# The lexers against chroma as Go, C and JavaScript, and the packages.
check:
	ci/check.sh

# The Python, Ruby and wasm packages of a few languages, built and tried.
packages:
	go test -tags packages -count=1 -run '^TestPackages$$' .

# FORCE=1 allows changes that are not committed or not pushed.
release:
	./release.sh $(if $(FORCE),--force)

# CORPUS is the directory of the texts, OUT a new one for the record.
bench:
	$(if $(and $(CORPUS),$(OUT)),,$(error E22: give CORPUS=DIR and OUT=DIR))
	bench/run.sh -- $(CORPUS) $(OUT)

clean:
	rm -fr $(BUILD) reglex
