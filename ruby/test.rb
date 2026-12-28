# frozen_string_literal: true

# Tests an installed reglex: ruby ruby/test.rb

require "minitest/autorun"
require "reglex"

class ReglexTest < Minitest::Test
  def test_html
    want = "<span class=\"n\">x</span> <span class=\"o\">=</span> <span class=\"s1\">&#39;é&lt;&#39;</span>\n"
    assert_equal want, Reglex.html("x = 'é<'\n", "python", pre: false)
    assert_equal want, Reglex.html("x = 'é<'\n".b, "PY", pre: false)
    assert_equal want, Reglex.html("x = 'é<'\n".encode("UTF-16LE"), :python, pre: false)
    assert Reglex.html("x\n", "python").start_with?('<pre class="chroma"><code><span class="line">')
    assert_equal Encoding::UTF_8, Reglex.html("x", "python").encoding
  end

  def test_filename
    assert_equal Reglex.html("x\n", "ruby"), Reglex.html("x\n", filename: "a/b.rb")
  end

  def test_odd_texts
    assert_equal "", Reglex.html("", "json", pre: false)
    assert_includes Reglex.html("\"\xff\"", "json"), "\ufffd"
    assert_includes Reglex.html("\"a\0b\"", "json"), "\0"
  end

  def test_errors
    ["nosuch", "", "py\0"].each { |bad| assert_raises(Reglex::NotFound) { Reglex.html("x", bad) } }
    assert_raises(Reglex::NotFound) { Reglex.html("x", filename: "a.nosuch") }
    assert_raises(Reglex::NotFound) { Reglex.css("../github") }
    assert_raises(ArgumentError) { Reglex.html("x") }
  end

  def test_lists
    names = Reglex.languages
    assert_equal names.uniq, names
    assert_includes names, "Python"
    names.each { |name| Reglex.html("a 'b' <c> 1\n", name) }
    assert_includes Reglex.themes, "github"
    Reglex.themes.each { |theme| assert_includes Reglex.css(theme), ".chroma" }
  end

  def test_threads
    text = File.read(__FILE__)
    want = Reglex.html(text, "ruby")
    8.times.map { Thread.new { 50.times.map { Reglex.html(text, "ruby") }.uniq } }.each { |t| assert_equal [want], t.value }
  end
end
