package rt

import (
	"runtime/debug"
	"testing"
)

func TestVersionIn(t *testing.T) {
	other := &debug.Module{Path: "example.com/other", Version: "v9.0.0"}
	for want, info := range map[string]*debug.BuildInfo{
		"v0.3.0":      {Main: debug.Module{Path: "example.com/tea"}, Deps: []*debug.Module{other, {Path: module, Version: "v0.3.0"}}},
		"v0.3.1":      {Main: debug.Module{Path: module, Version: "v0.3.1"}},
		"(devel)":     {Deps: []*debug.Module{{Path: module, Version: "v0.3.0", Replace: &debug.Module{Path: "../reglex"}}}},
		"v0.3.0-fork": {Deps: []*debug.Module{{Path: module, Version: "v0.3.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v0.3.0-fork"}}}},
		"unknown":     {Main: debug.Module{Path: "example.com/tea"}, Deps: []*debug.Module{other}},
	} {
		if got := versionIn(info); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
