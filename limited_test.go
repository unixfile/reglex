package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLimited runs ci/limited.sh with a systemd-run that only prints what it
// is given.
func TestLimited(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "systemd-run"), []byte("#!/bin/sh\necho \"$GOFLAGS $GOMEMLIMIT|$*\"\n"))
	writeFile(t, filepath.Join(dir, "nproc"), []byte("#!/bin/sh\necho 8\n"))
	for _, f := range []string{"systemd-run", "nproc"} {
		if err := os.Chmod(filepath.Join(dir, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		args, flags, want string
		code              int
	}{
		{"--memory=8G go build .", "", "-p=3 1GiB|--user --scope --quiet -p MemoryMax=8589934592 -p MemorySwapMax=0 -- go build .", 0},
		{"--memory 4G -- go vet", "-mod=mod", "-mod=mod -p=1 1GiB|--user --scope --quiet -p MemoryMax=4294967296 -p MemorySwapMax=0 -- go vet", 0},
		{"--memory=999G true", "", "-p=8 1GiB|", 0},
		{"--memory=2G true", "", "E12: ", 12},
		{"--memory=much true", "", "E22: not a size: much", 22},
		{"--memory=8G", "", "E22: which command?", 22},
		{"--size=8G true", "", "E22: unknown flag: --size=8G", 22},
	} {
		cmd := exec.Command("ci/limited.sh", strings.Fields(c.args)...)
		cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "GOFLAGS="+c.flags)
		out, err := cmd.CombinedOutput()
		code := 0
		if e := (*exec.ExitError)(nil); errors.As(err, &e) {
			code = e.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if code != c.code || !strings.Contains(string(out), c.want) {
			t.Errorf("%s: exit %d, want %d with %q:\n%s", c.args, code, c.code, c.want, out)
		}
	}
}
