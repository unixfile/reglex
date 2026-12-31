# Packages for Python and Ruby

`reglex python` writes a Python package and `reglex ruby` a Ruby gem. Both hold the lexers as C, which `uv` or `gem` compiles at the install, and give highlighted HTML in one call.

## Python

In a project of `uv`, eg one that `uv init` made:

```sh
reglex python out json python
uv add ./out
```

It takes Python 3.9 or later and a C compiler, `cc` or the one that the variable `CC` names. `uv` fetches nothing for it, and `pip install ./out` works too.

```python
import reglex

print(reglex.html("x = 1\n", "python"))
print(reglex.css("github"))
```

The package has a command too, which writes a file as a web page:

```sh
uv run reglex --theme=dracula setup.py > setup.html
```

[python/README.md](../python/README.md) lists the calls.

## Ruby

```sh
reglex ruby out json ruby
cd out
gem build reglex.gemspec
gem install ./reglex-*.gem
```

It takes Ruby 3.0 or later, a C compiler and GNU make, but not Ruby's headers.

```ruby
require "reglex"

puts Reglex.html("x = 1\n", "ruby")
puts Reglex.css("github")
```

[ruby/README.md](../ruby/README.md) lists the calls.

## What is in them

- The lexers you name and those they call, or all 320 with `--all`. Another language raises an error
- All of chroma's 80 themes. A theme of your own, eg `mine.xml`, goes along when you name it
- `LICENSE.reglex`, the licenses to pass on with the code

The lexers are written as with `reglex c --code-states=0` and compiled for size, as [c.md](c.md#a-small-library) describes. A package with every lexer takes minutes to compile. For fewer languages, or others, write the package into a new directory and install it again.

Both are tested on Linux.

## Built packages

[python/wheel.py](../python/wheel.py) and [ruby/gem.rb](../ruby/gem.rb) build packages with every lexer already compiled, which install without a compiler. `release.sh` makes them for a release. The Python one is on [PyPI](https://pypi.org/project/reglex/), so `uv add reglex` installs it, and `uvx reglex setup.py > setup.html` runs its command with nothing installed first.
