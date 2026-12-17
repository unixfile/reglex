//go:build gen

package main

import (
	_ "github.com/unixfile/reglex/lexers/all"
	"github.com/unixfile/reglex/rt"
)

// With the tag gen, every check runs on the lexers in lexers/, which
// TestWriteGo writes.
func init() { generated = rt.Registered }
