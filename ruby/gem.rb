#!/usr/bin/env ruby
# frozen_string_literal: true

USAGE = <<~TEXT
  Usage:
    gem.rb WHEEL OUT
    gem.rb -h | --help

  Makes the Ruby gem for the platform of WHEEL, a Python package for Linux
  that python/wheel.py built, in the directory OUT and prints its name. The gem
  takes the library, the themes and the licenses of the wheel.
TEXT

require "fileutils"
require "rubygems/package"
require "tmpdir"

PLATFORMS = { "x86_64" => "x86_64-linux-gnu", "aarch64" => "aarch64-linux-gnu" }.freeze

def fail(code, message)
  warn "E#{code}: #{message}"
  exit code
end

if %w[-h --help].include?(ARGV[0])
  puts USAGE
  exit
end
wheel, out = ARGV
platform = PLATFORMS[wheel.to_s[/(x86_64|aarch64)\.whl\z/, 1]]
unless ARGV.size == 2 && platform
  warn "E22: give a WHEEL for Linux of python/wheel.py and OUT", USAGE
  exit 22
end
wheel = File.expand_path(wheel)
out = File.expand_path(out)
# Two gems of one commit are the same bytes.
ENV["SOURCE_DATE_EPOCH"] ||= "315619200"

Dir.mktmpdir do |tmp|
  Dir.chdir(tmp) do
    system("python3", "-m", "zipfile", "-e", wheel, "wheel") || fail(5, "#{wheel} does not unpack")
    FileUtils.mkdir_p("lib/reglex")
    FileUtils.cp(File.join(__dir__, "lib/reglex.rb"), "lib")
    FileUtils.mv(Dir["wheel/reglex/{themes,libreglex.so}"], "lib/reglex")
    FileUtils.mv(Dir["wheel/*.dist-info/licenses/LICENSE"], ".")
    # 0.0.0.dev0+g123 of Python is 0.0.1.dev0.g123 here, since Ruby has
    # 0.0.0.dev0 below 0 and never loads it.
    metadata = File.read(Dir["wheel/*.dist-info/METADATA"].first, encoding: "UTF-8")
    summary = metadata[/^Summary: (.*)$/, 1]
    chroma = summary[/chroma (\S+),/, 1]
    home = "https://github.com/alecthomas/chroma"
    readme = File.read(File.join(__dir__, "README.md"), encoding: "UTF-8")
    File.write("README.md", readme.sub("[chroma](#{home})", "[chroma #{chroma}](#{home}/tree/#{chroma})"))
    version = metadata[/^Version: (.*)$/, 1].sub(/\A0\.0\.0\.(dev\d+)\+/, '0.0.1.\1.')
    FileUtils.chmod("u=rwX,go=rX", Dir["lib/**/*", "LICENSE", "README.md"])
    spec = Gem::Specification.new do |s|
      s.name = "reglex"
      s.version = version
      s.platform = platform
      s.summary = summary
      s.author = "unixfile"
      s.homepage = "https://reglex.frans.sh"
      s.metadata = { "source_code_uri" => "https://github.com/unixfile/reglex", "rubygems_mfa_required" => "true" }
      s.licenses = ["MIT", "BSD-2-Clause"]
      s.required_ruby_version = ">= 3.0"
      s.files = Dir["lib/**/*", "LICENSE", "README.md"].select { |f| File.file?(f) }.sort
      s.add_dependency "fiddle", "~> 1.0"
    end
    FileUtils.mkdir_p(out)
    file = Gem::DefaultUserInteraction.use_ui(Gem::SilentUI.new) { Gem::Package.build(spec, true) }
    FileUtils.mv(file, out)
    puts File.join(out, file)
  end
end
