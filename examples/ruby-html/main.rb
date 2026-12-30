require "reglex"

html = Reglex.html(File.read(ARGV[0], encoding: "utf-8"), "json")
puts "<!doctype html>\n<style>\n#{Reglex.css("github")}</style>\n#{html}"
