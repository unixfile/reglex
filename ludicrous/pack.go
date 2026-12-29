// pack SODIR ALL.C OUT: write the libraries of package.py as Go packages. An
// image is five numbers of 32 bits, the length of the code, the length of all
// that is mapped, how many addresses to mend, and where lud_lex and lud_lexer
// are; then what is mapped, then the places of the addresses.
package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const module = "github.com/unixfile/reglex-ludicrous"

const lexer = `// Package %[2]s has the lexer of chroma's %[1]s as machine code.
package %[2]s

import "` + module + `/internal/lud"

// Lexer is loaded when it lexes its first text.
var Lexer = lud.Register(%[3]d, image)
`

const embedded = `package %[2]s

import _ "embed"

//go:embed image
var image string
`

const without = `//go:build !linux || !amd64

package %[2]s

const image = ""
`

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func pack(path string) []byte {
	f, err := elf.Open(path)
	check(err)
	defer f.Close()
	var mem []byte
	code := 0
	for _, p := range f.Progs {
		if p.Type != elf.PT_LOAD {
			continue
		}
		if n := int(p.Vaddr + p.Memsz); n > len(mem) {
			mem = append(mem, make([]byte, n-len(mem))...)
		}
		_, err := p.ReadAt(mem[p.Vaddr:][:p.Filesz], 0)
		check(err)
		if p.Flags&elf.PF_X != 0 {
			if p.Vaddr != 0 {
				panic("the code is not first")
			}
			code = int(p.Memsz+4095) &^ 4095
		} else if p.Vaddr < uint64(code) {
			panic("data in a page of code")
		}
	}
	var places []uint32
	if s := f.Section(".rela.dyn"); s != nil {
		b, err := s.Data()
		check(err)
		for ; len(b) >= 24; b = b[24:] {
			if binary.LittleEndian.Uint64(b[8:]) != uint64(elf.R_X86_64_RELATIVE) {
				panic(path + ": a relocation that is not relative")
			}
			at := binary.LittleEndian.Uint64(b)
			if at < uint64(code) {
				panic("an address in the code")
			}
			places = append(places, uint32(at))
			binary.LittleEndian.PutUint64(mem[at:], binary.LittleEndian.Uint64(b[16:]))
		}
		// The loader does not need the list.
		clear(mem[s.Addr:][:s.Size])
	}
	syms, err := f.DynamicSymbols()
	check(err)
	var fn, lexer uint64
	for _, s := range syms {
		switch s.Name {
		case "lud_lex":
			fn = s.Value
		case "lud_lexer":
			lexer = s.Value
		}
	}
	if fn == 0 || lexer == 0 {
		panic(path + ": no entry")
	}
	var out []byte
	for _, n := range []int{code, len(mem), len(places), int(fn), int(lexer)} {
		out = binary.LittleEndian.AppendUint32(out, uint32(n))
	}
	out = append(out, mem...)
	for _, p := range places {
		out = binary.LittleEndian.AppendUint32(out, p)
	}
	return out
}

func main() {
	all, err := os.ReadFile(os.Args[2])
	check(err)
	out := os.Args[3]
	id := map[string]int{}
	var stems []string
	for _, m := range regexp.MustCompile(`(?m)^extern const rx_lexer rx_lexer_(.*);`).FindAllSubmatch(all, -1) {
		stems = append(stems, string(m[1]))
		id[string(m[1])] = len(stems)
	}
	type name struct {
		name string
		id   int
	}
	var names []name
	part, _, _ := strings.Cut(string(all), "rx_nnames")
	for _, m := range regexp.MustCompile(`(?m)^\t\{("(?:[^"\\]|\\.)*"), &rx_lexer_(.*)\},`).FindAllStringSubmatch(part, -1) {
		var s string
		_, err := fmt.Sscanf(m[1], "%q", &s)
		check(err)
		names = append(names, name{s, id[m[2]]})
	}
	// chroma's own lexer takes Plan 9 rc: the XML file is one chroma does not use.
	rc := slices.IndexFunc(names, func(n name) bool { return n.name == "Plan 9 rc" })
	if rc < 0 {
		panic("no Plan 9 rc")
	}
	unused := names[rc].id
	names = slices.DeleteFunc(names, func(n name) bool { return n.id == unused })
	slices.SortFunc(names, func(a, b name) int { return cmp.Compare(a.name, b.name) })
	var b strings.Builder
	b.WriteString("package lud\n\n// The names and aliases in order, each with the number of its lexer.\nvar nameList = []struct {\n\tname string\n\tid   int\n}{\n")
	for _, n := range names {
		fmt.Fprintf(&b, "\t{%q, %d},\n", n.name, n.id)
	}
	fmt.Fprintf(&b, "}\n\nconst lexers = %d\n", len(stems))
	check(os.WriteFile(filepath.Join(out, "internal", "lud", "names.go"), []byte(b.String()), 0o644))
	b.Reset()
	b.WriteString("package lexers\n\nimport (\n")
	size := 0
	for _, s := range stems {
		dir := filepath.Join(out, s)
		check(os.MkdirAll(dir, 0o755))
		image := pack(filepath.Join(os.Args[1], s+".so"))
		size += len(image)
		check(os.WriteFile(filepath.Join(dir, "image"), image, 0o644))
		pkg := s
		if token.IsKeyword(s) {
			pkg += "lexer"
		}
		for name, text := range map[string]string{
			"lexer.go":             fmt.Sprintf(lexer, s, pkg, id[s]),
			"image_linux_amd64.go": strings.ReplaceAll(embedded, "%[2]s", pkg),
			"image_other.go":       strings.ReplaceAll(without, "%[2]s", pkg),
		} {
			check(os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644))
		}
		fmt.Fprintf(&b, "\t_ \"%s/%s\"\n", module, s)
	}
	b.WriteString(")\n")
	check(os.WriteFile(filepath.Join(out, "all.go"), []byte(b.String()), 0o644))
	fmt.Printf("%d languages, %.1f MB\n", len(stems), float64(size)/1e6)
}
