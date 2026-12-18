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
// names, with the runtime's tables and the registry, and builds them and
// crt/rt.c into libreglex.a there with CC, by default cc.
func TestWriteC(t *testing.T) {
	dir := os.Getenv("REGLEX_C")
	if dir == "" {
		t.Skip("REGLEX_C names no directory")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pairs, _ := load()
	var mu sync.Mutex
	var idents []string
	sources := []string{"tables.c", "all.c"}
	each(pairs, func(p *pair) {
		id := cIdent(p.file)
		src, err := writeC(p.mine, id)
		if err != nil {
			t.Errorf("%s: %v", p.file, err)
			return
		}
		name := cName(p.file) + ".c"
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o644); err != nil {
			t.Error(err)
		}
		mu.Lock()
		idents = append(idents, id)
		sources = append(sources, name)
		mu.Unlock()
	})
	slices.Sort(idents)
	if err := os.WriteFile(filepath.Join(dir, "tables.c"), writeCTables(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "all.c"), writeCRegistry(idents), 0o644); err != nil {
		t.Fatal(err)
	}
	crt, err := filepath.Abs("crt")
	if err != nil {
		t.Fatal(err)
	}
	sources = append(sources, filepath.Join(crt, "rt.c"))
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	var objs []string
	each(sources, func(src string) {
		obj := filepath.Join(dir, strings.TrimSuffix(filepath.Base(src), ".c")+".o")
		if filepath.Base(src) == "rt.c" {
			obj = filepath.Join(dir, "crt_rt.o")
		}
		path := src
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, src)
		}
		out, err := exec.Command(cc, "-std=c11", "-O2", "-fPIC", "-w", "-I", crt, "-c", path, "-o", obj).CombinedOutput()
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
