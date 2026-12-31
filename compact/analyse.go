package compact

import (
	"sync"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// analyser gives the function that scores how likely a text is in the
// language of conf, or nil where chroma has none. packed holds the patterns
// of conf.Analyse.
func analyser(conf *chroma.Config, packed string, sets *setList) func(text string) float32 {
	if conf.Name == "MySQL" {
		return analyseMySQL
	}
	if conf.Analyse == nil {
		return nil
	}
	searches := sync.OnceValue(func() []*rt.Search { return unpackSearches(inflate(packed), sets) })
	return func(text string) float32 {
		score := float32(0)
		for i, s := range searches() {
			if !s.In(text) {
				continue
			}
			if score += conf.Analyse.Regexes[i].Score; conf.Analyse.First {
				break
			}
		}
		return min(score, 1)
	}
}

// analyseMySQL scores a text as mysql.go of chroma's package lexers does:
// MySQL quotes names in backticks where T-SQL has brackets.
func analyseMySQL(text string) float32 {
	backticks, brackets := quotedNames(text, '`', '`'), quotedNames(text, '[', ']')
	switch {
	case backticks > 0 && backticks >= 2*brackets:
		return 0.5
	case backticks > brackets:
		return 0.2
	case backticks > 0:
		return 0.1
	}
	return 0
}

// quotedNames counts the names between an opening and a closing character.
func quotedNames(text string, opening, closing byte) int {
	count := 0
	for i := 0; i < len(text); i++ {
		if text[i] != opening {
			continue
		}
		end := i + 1
		for end < len(text) && isNameChar(text[end]) {
			end++
		}
		if end > i+1 && end < len(text) && text[end] == closing && (text[i+1] < '0' || text[i+1] > '9') {
			count++
			i = end
		}
	}
	return count
}

func isNameChar(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
