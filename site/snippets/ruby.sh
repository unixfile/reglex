reglex ruby out json
(cd out && gem build reglex.gemspec && gem install ./reglex-*.gem)
ruby main.rb
