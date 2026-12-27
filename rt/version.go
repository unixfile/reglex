package rt

import "runtime/debug"

// module is the module this package is part of.
const module = "github.com/unixfile/reglex"

// Version gives the version of reglex whose runtime the program holds, eg
// v0.3.0, as Go recorded it when it built the program. It is (devel) for a
// copy on disk and unknown where Go recorded none. A generated lexer names
// the version that wrote it in its first line.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return versionIn(info)
}

func versionIn(info *debug.BuildInfo) string {
	for _, m := range append([]*debug.Module{&info.Main}, info.Deps...) {
		if m.Path != module {
			continue
		}
		if m.Replace != nil {
			m = m.Replace
		}
		if m.Version == "" {
			return "(devel)"
		}
		return m.Version
	}
	return "unknown"
}
