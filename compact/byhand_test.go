package compact

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// withFuncs are the rules of chroma's lexers for Haxe and HTTP that call a
// Go function, by pattern, as rules in XML that do the same.
var withFuncs = map[string]string{
	// httpHeaderBlock, httpContinuousHeaderBlock and httpContentBlock. HTTP
	// lexes the text of the last one by its Content-Type; see http.go.
	`([^\s:]+)( *)(:)( *)([^\r\n]+)(\r?\n|\Z)`: rule(`([^\s:]+)( *)(:)( *)([^\r\n]+)(\r?\n|\Z)`,
		byGroups("Name", "Text", "Operator", "Text", "Literal", "Text")),
	`([\t ]+)([^\r\n]+)(\r?\n|\Z)`: rule(`([\t ]+)([^\r\n]+)(\r?\n|\Z)`, byGroups("Text", "Literal", "Text")),
	`.+`:                           rule(`.+`, `<token type="Generic"/>`),
	// haxePreProcMutator, a rule for each of its cases.
	`(#)(if|elseif|else|end|error)\b`: rule(`#if\b`, comment+`<mutators><save/><push state="preproc-expr"/></mutators>`) +
		rule(`#elseif\b`, comment+`<mutators><restore/><push state="preproc-expr"/></mutators>`) +
		rule(`#else\b`, comment+`<restore/>`) +
		rule(`#end\b`, comment+`<drop/>`) +
		rule(`#error\b`, comment+`<push state="preproc-error"/>`),
}

const comment = `<token type="CommentPreproc"/>`

func rule(pattern, actions string) string {
	return fmt.Sprintf("      <rule pattern=%s>%s</rule>\n", attr(pattern), actions)
}

func byGroups(types ...string) string {
	return `<bygroups><token type="` + strings.Join(types, `"/><token type="`) + `"/></bygroups>`
}

func attr(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return `"` + b.String() + `"`
}

// TestRulesByHand compares haxe.xml and http.xml with the rules that the
// chroma of go.mod has in Go. With REGLEX_UPDATE set it writes them.
func TestRulesByHand(t *testing.T) {
	for _, name := range []string{"haxe", "http"} {
		l, ok := lexers.Get(name).(*chroma.RegexLexer)
		if !ok {
			// HTTP is a lexer around one.
			l = reflect.ValueOf(lexers.Get(name)).Elem().FieldByName("Lexer").Interface().(*chroma.RegexLexer)
		}
		want, err := rulesXML(l)
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("REGLEX_UPDATE") != "" {
			if err := os.WriteFile(name+".xml", want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if got, err := os.ReadFile(name + ".xml"); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s.xml is not chroma's any more (%v): run REGLEX_UPDATE=1 go test -run TestRulesByHand ./compact", name, err)
		}
	}
}

// rulesXML gives l in the form of chroma's XML files, its states sorted.
func rulesXML(l *chroma.RegexLexer) ([]byte, error) {
	rules, err := l.Rules()
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("<!-- Written by TestRulesByHand from chroma's Go. DO NOT EDIT. -->\n<lexer>\n")
	e := xml.NewEncoder(&b)
	e.Indent("  ", "  ")
	if err := e.EncodeElement(l.Config(), xml.StartElement{Name: xml.Name{Local: "config"}}); err != nil {
		return nil, err
	}
	b.WriteString("\n  <rules>\n")
	for _, state := range slices.Sorted(maps.Keys(rules)) {
		fmt.Fprintf(&b, "    <state name=%s>\n", attr(state))
		for _, ru := range rules[state] {
			if !callsFunc(ru) {
				b.WriteString(rule(ru.Pattern, action(ru.Type)+action(ru.Mutator)))
			} else if x, ok := withFuncs[ru.Pattern]; ok {
				b.WriteString(x)
			} else {
				return nil, fmt.Errorf("%s: the rule %q calls a new function", state, ru.Pattern)
			}
		}
		b.WriteString("    </state>\n")
	}
	b.WriteString("  </rules>\n</lexer>\n")
	return b.Bytes(), nil
}

func callsFunc(ru chroma.Rule) bool {
	_, emits := ru.Type.(chroma.EmitterFunc)
	_, moves := ru.Mutator.(chroma.MutatorFunc)
	return emits || moves
}

// action gives an emitter or a mutator of chroma's, whose types it does not
// export, as an element. It panics on one that these two lexers do not use.
func action(a any) string {
	if typ, ok := a.(chroma.TokenType); ok {
		return fmt.Sprintf("<token type=%s/>", attr(typ.String()))
	}
	v := reflect.ValueOf(a)
	if !v.IsValid() {
		return ""
	}
	v = v.Elem()
	switch kind := v.Type().Name(); kind {
	case "byGroupsEmitter":
		// reflect does not hand out what lies in a field that is not
		// exported, but gives the number of a token type.
		var types []string
		for i := range v.FieldByName("emitterList").Len() {
			types = append(types, chroma.TokenType(v.FieldByName("emitterList").Index(i).Elem().Int()).String())
		}
		return byGroups(types...)
	case "multiMutator":
		out := "<mutators>"
		for _, m := range v.FieldByName("Mutators").Interface().([]chroma.Mutator) {
			out += action(m)
		}
		return out + "</mutators>"
	case "includeMutator":
		return fmt.Sprintf("<include state=%s/>", attr(v.FieldByName("State").String()))
	case "popMutator":
		return fmt.Sprintf(`<pop depth="%d"/>`, v.FieldByName("Depth").Int())
	case "pushMutator":
		out := "<push"
		for _, s := range v.FieldByName("States").Interface().([]string) {
			out += " state=" + attr(s)
		}
		return out + "/>"
	default:
		panic("no XML for " + kind)
	}
}
