package main

import (
	"strings"
	"testing"
)

// The instruction sets of doc/instructions.md, each with the ones before it.
const (
	setThompson = iota
	setPike
	setPlaces
	setLook
	setBackreference
	setCount
)

// instructionSet gives the smallest set that holds what the rule needs. It
// passes over the \G that chroma puts before every rule, and over the cuts
// that regexp2 adds to a pattern that has none.
func instructionSet(ru *rule) int {
	need := setThompson
	for _, in := range ru.prog.code {
		s := setThompson
		switch in.op {
		case opChar, opSplit, opJmp, opMatch:
			if in.back {
				s = setLook
			}
		case opSave, opCap:
			s = setPike
		case opAt:
			if in.x != atRuleStart {
				s = setPlaces
			}
		case opMoved:
			s = setPlaces
		case opLook:
			s = setLook
		case opCut:
			if strings.Contains(ru.pattern, "(?>") {
				s = setLook
			}
		case opSame:
			s = setBackreference
		default:
			panic("an instruction in no set")
		}
		need = max(need, s)
	}
	return need
}

// Every instruction is in a set. The counts are those of doc/instructions.md.
func TestInstructionSets(t *testing.T) {
	pairs, _ := load()
	seen := map[*rule]bool{}
	var rules, languages [setCount]int
	for _, p := range pairs {
		most := setThompson
		for _, state := range p.mine.states {
			for _, ru := range state {
				s := instructionSet(ru)
				most = max(most, s)
				if !seen[ru] {
					seen[ru] = true
					rules[s]++
				}
			}
		}
		languages[most]++
	}
	t.Logf("%d rules, %d languages; Thompson, Pike, places, look and cut, backreferences: rules %v, languages %v",
		len(seen), len(pairs), rules, languages)
}
