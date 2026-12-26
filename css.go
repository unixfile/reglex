package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/formatters/html"
)

// cssAll writes each of chroma's themes in files as OUT/NAME.css.
func cssAll(files []string, out string) syscall.Errno {
	files, code := admit(files, baseName, nil)
	if c := eachFile(files, func(file string) (syscall.Errno, error) {
		r, err := openInput(file)
		if err != nil {
			return errnoOf(err), err
		}
		defer r.Close()
		style, err := chroma.NewXMLStyle(r)
		if err != nil {
			return syscall.EINVAL, err
		}
		b, err := writeCSS(style, baseName(file))
		if err != nil {
			return syscall.EINVAL, err
		}
		if err := os.WriteFile(filepath.Join(out, baseName(file)+".css"), b, 0o644); err != nil {
			return errnoOf(err), err
		}
		return 0, nil
	}); c != 0 {
		code = c
	}
	return code
}

// writeCSS gives a theme as chroma's CSS for elements with its classes,
// and then the same for custom highlights named by those classes. A
// highlight takes no bold or italic, so those are left out there.
func writeCSS(style *chroma.Style, file string) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "/* %s */\n", header("the XML file "+file+".xml"))
	if err := html.New(html.WithClasses(true)).WriteCSS(&b, style); err != nil {
		return nil, err
	}
	bg := style.Get(chroma.Background)
	for _, t := range chroma.TokenTypeValues() {
		class := chroma.StandardTypes[t]
		if class == "" || t < 0 && t != chroma.Error {
			continue // the parts of a page, eg line numbers
		}
		e := style.Get(t).Sub(bg)
		e.Bold, e.Italic = chroma.Pass, chroma.Pass
		if css := html.StyleEntryToCSS(e); css != "" {
			fmt.Fprintf(&b, "/* %s */ ::highlight(%s) { %s }\n", t, class, css)
		}
	}
	return b.Bytes(), nil
}
