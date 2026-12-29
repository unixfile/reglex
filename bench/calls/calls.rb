# frozen_string_literal: true

# calls.rb LANGUAGE DIR WARM MEASURE: as calls.go, for the HTML of the gem.
require "reglex"

language, dir, warm, measure = ARGV
texts = Dir[File.join(dir, "*")].sort.map { |f| File.read(f, encoding: "UTF-8") }
size = texts.sum(&:bytesize)

clock = ->(id) { Process.clock_gettime(id, :nanosecond) }
run = lambda do |seconds|
  rounds = wall = 0
  cpu = clock.(Process::CLOCK_PROCESS_CPUTIME_ID)
  start = clock.(Process::CLOCK_MONOTONIC)
  while wall < seconds * 1e9 || rounds.zero?
    texts.each { |t| Reglex.html(t, language) }
    rounds += 1
    wall = clock.(Process::CLOCK_MONOTONIC) - start
  end
  [rounds, wall, clock.(Process::CLOCK_PROCESS_CPUTIME_ID) - cpu]
end

run.(warm.to_f)
n, wall, used = run.(measure.to_f)
per = (n * size).to_f
puts format("%d bytes %d files %d rounds %.4g ns/B %.4g cpu-ns/B", size, texts.size, n, wall / per, used / per)
