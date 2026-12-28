# frozen_string_literal: true

require "fiddle"

# Syntax highlighting, compiled to C.
module Reglex
  # A language, file or theme that reglex lacks.
  class NotFound < ArgumentError; end

  # A gem compiled at its install may have the library in a directory of its own.
  LIBRARY = Fiddle.dlopen([__dir__, *$LOAD_PATH].map { |d| File.join(d.to_s, "reglex", "libreglex.so") }.find { |f| File.exist?(f) } ||
                          raise(LoadError, "reglex/libreglex.so is not built"))
  THEMES = File.join(__dir__, "reglex", "themes")
  P = Fiddle::TYPE_VOIDP
  FIND = Fiddle::Function.new(LIBRARY["reglex_find"], [P], P)
  MATCH = Fiddle::Function.new(LIBRARY["reglex_match"], [P], P)
  LANGUAGE = Fiddle::Function.new(LIBRARY["reglex_language"], [Fiddle::TYPE_INT], P)
  HTML = Fiddle::Function.new(LIBRARY["reglex_html"], [P, P, Fiddle::TYPE_SIZE_T, Fiddle::TYPE_INT, P, P], P)
  FREE = Fiddle::Function.new(LIBRARY["reglex_free"], [P], Fiddle::TYPE_VOID)
  private_constant :LIBRARY, :THEMES, :P, :FIND, :MATCH, :LANGUAGE, :HTML, :FREE

  module_function

  # Gives text as HTML with a CSS class on each token. The language is a name
  # or an alias, eg "ruby" or "rb". Without it, the name of the file decides,
  # which is not read. With pre: false the tokens come without the <pre>
  # around them and the elements of the lines.
  def html(text, language = nil, filename: nil, pre: true)
    raise ArgumentError, "html needs a language or a filename" unless language || filename

    lexer = language ? lexer(FIND, language.to_s) : lexer(MATCH, File.basename(filename))
    # Bytes without an encoding are taken as UTF-8.
    text = text.encode(Encoding::UTF_8, invalid: :replace, undef: :replace) unless [Encoding::UTF_8, Encoding::BINARY].include?(text.encoding)
    size = "\0" * Fiddle::SIZEOF_SIZE_T
    trouble = "\0" * Fiddle::SIZEOF_VOIDP
    html = HTML.call(lexer, text, text.bytesize, pre ? 1 : 0, size, trouble)
    if html.null?
      why = trouble.unpack1("J")
      raise why.zero? ? "out of memory" : Fiddle::Pointer.new(why).to_s
    end
    begin
      html[0, size.unpack1("J")].force_encoding(Encoding::UTF_8)
    ensure
      FREE.call(html)
    end
  end

  # Gives the names of the languages, sorted.
  def languages
    names = []
    until (name = LANGUAGE.call(names.size)).null?
      names << name.to_s.force_encoding(Encoding::UTF_8)
    end
    names.sort_by(&:downcase)
  end

  # Gives the names of the themes, sorted.
  def themes
    Dir.children(THEMES).map { |f| File.basename(f, ".css") }.sort
  end

  # Gives the style sheet of a theme for the classes that html writes.
  def css(theme = "github")
    raise NotFound, "no theme #{theme.inspect}" unless themes.include?(theme)

    File.read(File.join(THEMES, "#{theme}.css"), encoding: Encoding::UTF_8)
  end

  def lexer(find, name)
    found = find.call(name) unless name.include?("\0")
    raise NotFound, "no language for #{name.inspect}" if found.nil? || found.null?

    found
  end
  private_class_method :lexer
end
