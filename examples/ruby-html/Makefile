COMMENT  = a JSON file as an HTML page, in Ruby
TOOLS    = ruby gem cc
GENERATE = ruby json
BUILD    = cd out && gem build -q reglex.gemspec && GEM_HOME=gems gem install -q --local --no-document ./reglex-*.gem
RUN      = GEM_HOME=out/gems ruby main.rb ../tea.json
EXPECTED = ../tea.html
include ../example.mk
