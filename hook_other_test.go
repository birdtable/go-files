//go:build !windows

package gofiles_test

import (
	"errors"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test runs the committed hook under /bin/sh, as git runs it; the module has no runner
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeGo is a go that writes each call to the file $GO_CALLS names, as one line with each argument in
// brackets, so a line shows where each argument begins and ends, and exits 0.
const fakeGo = "#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done >> \"$GO_CALLS\"\necho >> \"$GO_CALLS\"\nexit 0\n"

// TestThePrePushHookPassesGitsArgumentsAsValues runs hooks/pre-push, hatch's shim, under /bin/sh, as git
// runs it, with a go of the test's own first on PATH, in a folder that holds tools/hatch.mod as the
// row has it. A remote name or url that begins with - reaches hatch hook pre-push as the value of
// --remote= or --url=, one argument each, never as a flag of its own. A replace or vendor/ that would
// stand in for the pinned hatch, and a birdtable module at a pseudo-version, are refused with exit 2
// before go runs at all.
//
// What it costs when this fails: a remote named --x, which anyone can give a push, reaches hatch hook
// pre-push as a flag of its own, or a branch's replace builds a hatch of its own choosing, so the
// check a push runs is not the pinned hatch's.
func TestThePrePushHookPassesGitsArgumentsAsValues(t *testing.T) {
	t.Parallel()
	const url = "https://example.invalid/go-files.git"
	pin, err := os.ReadFile(filepath.Join("tools", "hatch.mod"))
	if err != nil {
		t.Fatal(err)
	}
	hook, err := filepath.Abs(filepath.Join("hooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	runner := func(remote, url string) string {
		return "[tool][-modfile=tools/hatch.mod][hatch][hook][pre-push][--remote=" + remote + "][--url=" + url + "]"
	}
	const stand = "pre-push: refused: vendor/ or a replace in tools/hatch.mod would stand in for the pinned hatch"
	const release = "pre-push: refused: tools/hatch.mod must name each github.com/birdtable module unquoted, at a release vX.Y.Z"
	for _, c := range []struct {
		name, remote, url string
		mod               string // tools/hatch.mod as the row has it
		vendor            bool
		code              int
		calls             []string
		said              string
	}{
		{"a remote named --x", "--x", url, string(pin), false, 0, []string{runner("--x", url)}, ""},
		{"a remote named -", "-", url, string(pin), false, 0, []string{runner("-", url)}, ""},
		{"a url that begins with -", "origin", "-x", string(pin), false, 0, []string{runner("origin", "-x")}, ""},
		{"a remote named origin", "origin", url, string(pin), false, 0, []string{runner("origin", url)}, ""},
		{"a replace in the pin", "origin", url, string(pin) + "\nreplace github.com/birdtable/hatch => ../hatch\n", false, 2, nil, stand},
		{"a vendor folder", "origin", url, string(pin), true, 2, nil, stand},
		{"a birdtable module at a pseudo-version", "origin", url,
			strings.Replace(string(pin), "github.com/birdtable/hatch v0.19.3", "github.com/birdtable/hatch v0.19.4-0.20261213000000-abcdefabcdef", 1),
			false, 2, nil, release},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if c.code == 2 && c.mod == string(pin) && !c.vendor {
				t.Fatal("the row plants nothing: tools/hatch.mod is the pin and there is no vendor/")
			}
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "tools"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "tools", "hatch.mod"), []byte(c.mod), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.vendor {
				if err := os.Mkdir(filepath.Join(dir, "vendor"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0o700); err != nil {
				t.Fatal(err)
			}
			calls := filepath.Join(t.TempDir(), "calls")
			cmd := exec.CommandContext(t.Context(), "/bin/sh", hook, c.remote, c.url) //nolint:gosec // G204: /bin/sh on the committed hook, with git's two arguments as this test spells them
			cmd.Dir = dir
			cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "GO_CALLS=" + calls}
			var stderr strings.Builder
			cmd.Stderr = &stderr
			code := 0
			if err := cmd.Run(); err != nil {
				exit := (*exec.ExitError)(nil)
				if !errors.As(err, &exit) {
					t.Fatalf("hooks/pre-push %s %s: %v: %s", c.remote, c.url, err, stderr.String())
				}
				code = exit.ExitCode()
			}
			if code != c.code {
				t.Errorf("hooks/pre-push %s %s exited %d, and want %d: %s", c.remote, c.url, code, c.code, stderr.String())
			}
			var got []string
			body, err := os.ReadFile(calls)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if len(body) > 0 {
				got = strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
			}
			if !slices.Equal(got, c.calls) {
				t.Errorf("hooks/pre-push %s %s called go %q, and want %q", c.remote, c.url, got, c.calls)
			}
			if !strings.Contains(stderr.String(), c.said) {
				t.Errorf("hooks/pre-push %s %s said %q, and want it to say %q", c.remote, c.url, stderr.String(), c.said)
			}
		})
	}
}
