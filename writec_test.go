package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// TestWriteC writes the C of every lexer under the directory REGLEX_C
// names, with the runtime, its tables and the registry, and builds them
// into libreglex.a there with CC, by default cc, and the flags in
// REGLEX_CFLAGS besides its own, eg -DRX_SIMD -mssse3. REGLEX_CODE_STATES
// takes the values of reglex c's --code-states, by default 1000.
func TestWriteC(t *testing.T) {
	dir := os.Getenv("REGLEX_C")
	if dir == "" {
		t.Skip("REGLEX_C names no directory")
	}
	codeStates := cCodeStates
	if v := os.Getenv("REGLEX_CODE_STATES"); v != "" {
		n, err := parseCodeStates(v)
		if err != nil {
			t.Fatalf("REGLEX_CODE_STATES: %v", err)
		}
		codeStates = n
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pairs, _ := load()
	var mu sync.Mutex
	var idents []string
	sources := []string{"tables.c", "all.c", "rt.c"}
	each(pairs, func(p *pair) {
		id, err := writeCLexer(dir, p.file, p.mine, codeStates)
		if err != nil {
			t.Errorf("%s: %v", p.file, err)
			return
		}
		mu.Lock()
		idents = append(idents, id)
		sources = append(sources, cName(p.file)+".c")
		mu.Unlock()
	})
	if err := writeCRuntime(dir, idents); err != nil {
		t.Fatal(err)
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	var objs []string
	each(sources, func(src string) {
		obj := filepath.Join(dir, strings.TrimSuffix(src, ".c")+".o")
		args := []string{"-std=c11", "-O2", "-fPIC", "-w"}
		args = append(args, strings.Fields(os.Getenv("REGLEX_CFLAGS"))...)
		args = append(args, "-c", filepath.Join(dir, src), "-o", obj)
		out, err := exec.Command(cc, args...).CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v\n%.2000s", src, err, out)
			return
		}
		mu.Lock()
		objs = append(objs, obj)
		mu.Unlock()
	})
	if t.Failed() {
		return
	}
	slices.Sort(objs)
	lib := filepath.Join(dir, "libreglex.a")
	os.Remove(lib)
	if out, err := exec.Command("ar", append([]string{"rcs", lib}, objs...)...).CombinedOutput(); err != nil {
		t.Fatalf("ar: %v\n%s", err, out)
	}
	fmt.Printf("%d lexers as C in %s\n", len(idents), dir)
}
