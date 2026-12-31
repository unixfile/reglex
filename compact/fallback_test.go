package compact

import (
	"slices"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// TestFallback compares Fallback with chroma's, called as a formatter calls
// it.
func TestFallback(t *testing.T) {
	for _, text := range []string{"", "\n", "a", "a\nb\n", "a\r\n\r\nb", "\xffé\n\n"} {
		for _, opts := range []*chroma.TokeniseOptions{nil, {State: "root", EnsureLF: true}, {State: "root", Nested: true}} {
			tokens := func(l chroma.Lexer) []chroma.Token {
				it, err := l.Tokenise(text, func(o *chroma.TokeniseOptions) {
					if opts != nil {
						*o = *opts
					}
				})
				if err != nil {
					t.Fatal(err)
				}
				return slices.Collect(it)
			}
			if got, want := tokens(chroma.Coalesce(Fallback())), tokens(chroma.Coalesce(lexers.Fallback)); !slices.Equal(got, want) {
				t.Errorf("%q: %q, want %q", text, got, want)
			}
		}
	}
}
