# frozen_string_literal: true

# Writes the Makefile by which RubyGems compiles the lexers. It leaves out
# mkmf, which takes Ruby's headers, since the C does not call Ruby.

require "etc"
require "rbconfig"

File.write("Makefile", <<~MAKE)
  MAKEFLAGS += -j#{Etc.nprocessors}
  CC = #{ENV.fetch("CC", "cc")}
  CFLAGS = -std=c99 -fPIC -fvisibility=hidden -fdata-sections -ffunction-sections -fno-asynchronous-unwind-tables
  # The runtime decides the speed, the lexers the size.
  LEVEL = -Os
  # Newer versions of RubyGems give this to make, older ones to this script.
  sitearchdir = #{RbConfig::CONFIG["sitearchdir"]}
  OBJECTS = #{Dir["*.c"].sort.map { |c| c.sub(/c\z/, "o") }.join(" ")}

  all: libreglex.so

  rt.o tables.o all.o reglex-glue.o: LEVEL = -O2

  %.o: %.c reglex.h
  	$(CC) $(CFLAGS) $(LEVEL) -c -o $@ $<

  libreglex.so: $(OBJECTS)
  	$(CC) -shared -s -Wl,--gc-sections -o $@ $(OBJECTS)

  install: libreglex.so
  	mkdir -p "$(DESTDIR)$(sitearchdir)/reglex"
  	cp libreglex.so "$(DESTDIR)$(sitearchdir)/reglex/"

  clean:
  	rm -f libreglex.so $(OBJECTS)

  .PHONY: all install clean
MAKE
