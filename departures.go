package main

// departure is a rule reglex writes differently from chroma, listed in
// doc/departures.md. groups is how many groups, from group 0, must be
// the same as chroma's: the ones the rule's emitter uses.
type departure struct {
	lexers []string
	chroma string
	mine   string
	groups int
}

// departures are keyed by chroma's pattern, as its XML file has it.
var departures = map[string]departure{}

func init() {
	for _, d := range []departure{
		{
			// The lookahead's star repeats a group that can match nothing.
			lexers: []string{"Devicetree"},
			chroma: `[a-zA-Z_][\w-]*(?=(?:\s*,\s*[a-zA-Z_][\w-]*|(?:\s*(?:/[*][^*/]*?[*]/\s*)*))*\s*[=;])`,
			mine:   `[a-zA-Z_][\w-]*(?=(?>(?:\s|/[*][^*/]*[*]/|,\s*[a-zA-Z_][\w-]*)*)[=;])`,
			groups: 1,
		},
		{
			// The lookahead's star repeats \s+. A long comment may end at
			// any later close of its level; levels 0 to 3 are written out,
			// so their bodies read no group and the VM's memo makes each
			// body run once at a position.
			lexers: []string{"Luau"},
			chroma: `[a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:(?:--\[(=*)\[[\w\W]*?\]\1\])|(?:--.*$)|\s+)*[({"\'])`,
			mine:   `[a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:--\[\[[\w\W]*?\]\]|--\[=\[[\w\W]*?\]=\]|--\[==\[[\w\W]*?\]==\]|--\[===\[[\w\W]*?\]===\]|--\[(====+)\[[\w\W]*?\]\1\]|--.*$|\s)*[({"\'])`,
			groups: 1,
		},
		{
			// The body's star repeats .*, which can match nothing. chroma
			// takes the first line end that whitespace and the marker
			// follow, else the last place in a line they follow, and its
			// group 4 is always empty.
			lexers: []string{"Caddyfile", "Caddyfile Directives"},
			chroma: `(<<([a-zA-Z0-9_-]+))(\n(.*|\n)*)(\s*)(\2)`,
			mine:   `(<<([a-zA-Z0-9_-]+))(\n(?:(?:.*\n)*?(?>.*)|[\s\S]*))()(\s*)(\2)`,
			groups: 7,
		},
		{
			// The first line's blanks are all of its indentation, since
			// the rule's last branch lets any line match. A line end comes
			// before each further line, and .* takes all of a line, so
			// nothing is tried twice.
			lexers: []string{"YAML"},
			chroma: `([>|](?:[+-])?)(\n(^ {1,})(?:(?:.*\n*(?:^\3 *).*)+|.*))`,
			mine:   `([>|](?:[+-])?)(\n(^ {1,})(?>.*)(?:\n+\3(?>.*))*)`,
			groups: 4,
		},
		{
			// An automaton follows neither the look at two characters nor
			// the atomic group. No text can be split in two ways among the
			// pieces of the star, so the group need not be atomic.
			lexers: []string{"CSS"},
			chroma: `(?!--)(?=(?>[^;{}"']+|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')*\{)`,
			mine:   `(?=-?(?:\{|(?:[^-;{}"']|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')(?:[^;{}"']|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')*\{))`,
			groups: 1,
		},
	} {
		departures[d.chroma] = d
	}
}
