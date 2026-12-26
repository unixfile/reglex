package main

import (
	"fmt"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"

	_ "example.com/tea/lexers/json"
)

func main() {
	src, spans := rt.Registered("JSON").Spans(`{"tea": 2.5, "cake": null}`)
	for _, s := range spans {
		fmt.Println(chroma.TokenType(s.Type), src[s.Start:s.End])
	}
}
