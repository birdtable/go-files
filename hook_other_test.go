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

// fakeGo is a go that writes each call's arguments as a line to the file $GO_CALLS names, and
// exits 0.
const fakeGo = "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$GO_CALLS\"\nexit 0\n"

// TestThePrePushHookRefusesARemoteThatBeginsWithADash runs hooks/pre-push under /bin/sh, as git runs
// it, with a go of the test's own first on PATH: a remote name or url that begins with - is refused
// with exit 2, saying which, before go runs at all; a push to a remote named origin runs go once,
// with hatch's hook runner and git's two arguments where the hook puts them.
//
// What it costs when this fails: a remote named --x, which anyone can give a push, reaches hatch hook
// pre-push as a flag of its own, so the runner holds the pushed commits to other sources, keeps
// other variables, or runs something other than task pre-push.
func TestThePrePushHookRefusesARemoteThatBeginsWithADash(t *testing.T) {
	t.Parallel()
	const url = "https://example.invalid/go-files.git"
	const flag = "which hatch would read as a flag of its own: refused"
	runner := func(remote, url string) string {
		return "tool -modfile=tools/hatch.mod hatch hook pre-push " + remote + " " + url +
			" --sources hooks/pre-push,tools/hatch.mod,tools/hatch.sum,Taskfile.yml" +
			" --keep HATCH_ALLOW_HOOKS,GRAGAS_NAMES_FILE -- go tool -modfile=tools/task.mod task pre-push"
	}
	hook, err := filepath.Abs(filepath.Join("hooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, remote, url string
		code              int
		calls             []string
		said              string
	}{
		{"a remote named --x", "--x", url, 2, nil, "pre-push: git's argument --x begins with -, " + flag},
		{"a remote named -", "-", url, 2, nil, "pre-push: git's argument - begins with -, " + flag},
		{"a url that begins with -", "origin", "-x", 2, nil, "pre-push: git's argument -x begins with -, " + flag},
		{"a remote named origin", "origin", url, 0, []string{runner("origin", url)}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0o700); err != nil { //nolint:gosec // G306: the fake go must be executable, in a folder of the test's own
				t.Fatal(err)
			}
			calls := filepath.Join(t.TempDir(), "calls")
			cmd := exec.CommandContext(t.Context(), "/bin/sh", hook, c.remote, c.url) //nolint:gosec // G204: /bin/sh on the committed hook, with git's two arguments as this test spells them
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
