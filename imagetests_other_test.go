//go:build !windows

// Not built on Windows, as prepare_other_test.go is not: the go and the git the test puts first on
// PATH are /bin/sh scripts.

package gofiles_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheDailysIntelMacLegAloneLeavesTheImageTestsOutAndNamesEach runs .github/ci/prepare.sh, as
// TestThePrepareScriptBuildsWhatTheTestsWarm does, as the job of a workflow. In the daily's
// os-report job, which holds the Intel Mac legs alone, the last GOFLAGS it hands the later steps
// skips each test of .github/ci/image-tests.txt by its whole name, and its log names each. In any
// other job, and in that job of any other workflow, it skips none and names none.
//
// What it costs when this fails: the leg is red for a disk its runner does not let go; or the
// image tests run nowhere, or on fewer systems than anyone knows; or a green Intel job reads as if
// they had passed.
func TestTheDailysIntelMacLegAloneLeavesTheImageTestsOutAndNamesEach(t *testing.T) {
	t.Parallel()
	var names, skips []string
	for _, it := range imageTests(t) {
		names = append(names, "left out of this leg, as it mounts a disk image: "+it.dir+" "+it.name)
		skips = append(skips, "^"+strings.ReplaceAll(it.name, "/", "$/^")+"$")
	}
	for _, c := range []struct {
		workflow, job string
		out           bool
	}{
		{"daily", "os-report", true},
		{"daily", "os-leg-macos", false},
		{"daily", "unit", false},
		{"test", "os-report", false},
		{"release-tier", "extra-check-macos", false},
		{"", "", false},
	} {
		t.Run(c.workflow+" "+c.job, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, body := range map[string]string{"go": buildingGo, "git": wholeGit} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			env := filepath.Join(dir, "env")
			cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(".github", "ci", "prepare.sh")) //nolint:gosec // G204: bash and the script the tree has, by names spelled out here
			cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "RUNNER_OS=none", "RUNNER_TEMP="+dir,
				"GITHUB_ENV="+env, "GITHUB_WORKFLOW="+c.workflow, "GITHUB_JOB="+c.job, "GO_CALLS="+filepath.Join(dir, "calls"), "GO_FAILS=")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("prepare.sh: %v:\n%s", err, out)
			}
			raw, err := os.ReadFile(env)
			if err != nil {
				t.Fatal(err)
			}
			var flags string // the last line of a name is the one the later steps have
			for line := range strings.Lines(string(raw)) {
				if v, ok := strings.CutPrefix(line, "GOFLAGS="); ok {
					flags = strings.TrimSuffix(v, "\n")
				}
			}
			var said []string
			for line := range strings.Lines(string(out)) {
				if strings.HasPrefix(line, "left out of this leg") {
					said = append(said, strings.TrimSuffix(line, "\n"))
				}
			}
			wantFlags, wantSaid := "-mod=mod", ""
			if c.out {
				wantFlags, wantSaid = "-mod=mod -skip="+strings.Join(skips, "|"), strings.Join(names, "\n")
			}
			if flags != wantFlags {
				t.Errorf("the later steps have GOFLAGS=%s\nand want %s", flags, wantFlags)
			}
			if got := strings.Join(said, "\n"); got != wantSaid {
				t.Errorf("the log names as left out\n%s\nand want\n%s", got, wantSaid)
			}
		})
	}
}
