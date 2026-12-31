package compact

import (
	"unicode"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// Fallback gives chroma's lexer for a text that no other is found for: a
// token of Text for each line and one for its newline.
func Fallback() *rt.Lexer {
	newline := &rt.Set{ASCII: [2]uint64{1 << '\n', 0}}
	others := &rt.Set{ASCII: [2]uint64{^uint64(1 << '\n'), ^uint64(0)}, Ranges: []rune{128, unicode.MaxRune}}
	line := &rt.Prog{Code: []rt.Inst{{Op: rt.OpSave, X: 0}, {Op: rt.OpChar, Set: others}, {Op: rt.OpSplit, X: 1, Y: 3}, {Op: rt.OpSave, X: 1}, {Op: rt.OpMatch}}}
	end := &rt.Prog{Code: []rt.Inst{{Op: rt.OpSave, X: 0}, {Op: rt.OpChar, Set: newline}, {Op: rt.OpSave, X: 1}, {Op: rt.OpMatch}}}
	text := &rt.Emitter{Kind: "token", Type: chroma.Text}
	return &rt.Lexer{
		Name: "fallback",
		Conf: &chroma.Config{Name: "fallback", Filenames: []string{"*"}, Priority: -1},
		States: map[string][]*rt.Rule{"root": {
			{Match: line.Match, Regs: 2, Groups: 1, First: others, Emit: text},
			{Match: end.Match, Regs: 2, Groups: 1, First: newline, Emit: text},
		}},
	}
}
