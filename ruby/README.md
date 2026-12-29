# reglex

Syntax highlighting for 320 languages in one call, compiled to C. The lexers are those of [chroma](https://github.com/alecthomas/chroma), and the output is HTML with the CSS classes of chroma, Pygments and Rouge.

The gem is not on RubyGems. Take the one for your system from [a release](https://github.com/unixfile/reglex/releases), from v0.3.0 on:

```sh
gem install ./reglex-*.gem
```

```ruby
require "reglex"

puts Reglex.html("x = 1\n", "ruby")
puts Reglex.css("github")
```

- `html(text, language)` gives a `<pre class="chroma">` with an element for each line. `language` is a name or an alias
- `html(text, filename: "Rakefile")` goes by the name of the file
- `html(text, language, pre: false)` gives the tokens alone
- `css(theme)` gives the style sheet of a theme
- `languages` and `themes` list the names

A language that reglex lacks raises `Reglex::NotFound`. The tokens are chroma's, so they differ in places from Rouge's.

The gems are for Linux with glibc on x86-64 and arm64. They need Ruby 3.0 or later.

[reglex.frans.sh](https://reglex.frans.sh) has a demo of each language and theme.
