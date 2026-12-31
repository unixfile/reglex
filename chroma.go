package main

import (
	"embed"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// chromaFiles is a copy of the XML files of the chroma that go.mod names,
// since chroma keeps its own to itself. update-chroma.sh renews it.
//
//go:embed chroma/lexers/*.xml chroma/styles/*.xml
var chromaFiles embed.FS

// builtin begins the path of a file of chromaFiles, eg
// chroma://lexers/json.xml. No path that filepath.Clean gives has it.
const builtin = "chroma://"

func isBuiltin(file string) bool { return strings.HasPrefix(file, builtin) }

// openInput opens an XML file, on disk or built in.
func openInput(file string) (fs.File, error) {
	if name, ok := strings.CutPrefix(file, builtin); ok {
		if strings.HasPrefix(name, "compact/") {
			return compactFiles.Open(name)
		}
		return chromaFiles.Open("chroma/" + name)
	}
	return os.Open(file)
}

func readInput(file string) ([]byte, error) {
	r, err := openInput(file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// builtins gives the paths of chroma's files of a kind, lexers or styles.
func builtins(kind string) []string {
	ents, err := chromaFiles.ReadDir("chroma/" + kind)
	if err != nil {
		panic(err) // the build put them there
	}
	var out []string
	for _, e := range ents {
		out = append(out, builtin+kind+"/"+e.Name())
	}
	return out
}

func hasBuiltin(file string) bool {
	_, err := fs.Stat(chromaFiles, "chroma/"+strings.TrimPrefix(file, builtin))
	return err == nil
}

// findInput gives the path of what a command line names: styles/NAME is a
// theme of chroma's, an argument that ends in .xml or has another slash a
// file on disk, and any other a lexer of chroma's. When chroma has none of
// the name, it gives "" and what to say.
func findInput(arg string) (file, trouble string) {
	name, theme := strings.CutPrefix(arg, "styles/")
	switch {
	case strings.HasSuffix(arg, ".xml"), !theme && strings.ContainsAny(arg, `/\`):
		return filepath.Clean(arg), ""
	case theme:
		if f := builtin + "styles/" + name + ".xml"; fs.ValidPath(name) && hasBuiltin(f) {
			return f, ""
		}
		return "", "chroma has no theme " + name
	}
	if f := builtin + "lexers/" + arg + ".xml"; fs.ValidPath(arg) && hasBuiltin(f) {
		return f, ""
	}
	trouble = "chroma has no XML lexer " + arg
	if x, err := indexLangs(builtins("lexers")); err == nil && x.called(arg) != "" {
		return "", trouble + "; its name here is " + strings.TrimSuffix(path.Base(x.called(arg)), ".xml")
	}
	if hasBuiltin(builtin + "styles/" + arg + ".xml") {
		return "", trouble + "; the theme is styles/" + arg
	}
	return "", trouble
}
