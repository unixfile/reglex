package main

import (
	"fmt"

	"github.com/unixfile/reglex-go/json"
)

func main() {
	tokens, err := json.Lexer.Tokenise(`{"tea": 2.5, "cake": null}`)
	if err != nil {
		panic(err)
	}
	for t := range tokens {
		fmt.Println(t.Type, t.Value)
	}
}
