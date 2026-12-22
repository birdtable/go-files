//go:build !windows

// Not built on Windows: the go and the git the test puts first on PATH are /bin/sh scripts, which
// Windows does not start by those names. What it holds of prepare.sh has no branch by system, and
// each Windows job of CI runs the script itself.

package gofiles_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildingGo is a go that writes each call to the file $GO_CALLS names, as one line: the three
// variables a build of a tool reads, then its arguments. It fails the call that builds $GO_FAILS.
const buildingGo = `#!/bin/sh
echo "CGO_ENABLED=${CGO_ENABLED-unset} GOFLAGS=$GOFLAGS GOPROXY=$GOPROXY go $*" >> "$GO_CALLS"
for last; do :; done
[ "$last" != "$GO_FAILS" ]
`

// wholeGit is a git that says its repository is not a shallow one, so the script fetches nothing.
const wholeGit = "#!/bin/sh\necho false\n"

// TestThePrepareScriptBuildsWhatTheTestsWarm runs .github/ci/prepare.sh under bash, with a go and a
// git of the test's own first on PATH and a RUNNER_OS it sets nothing up for. In a job that runs
// tests, one it does not know among them, its calls of go are pushToolBuilds, one for one and in
// order, each with the GOFLAGS and GOPROXY it hands the later steps. In a job that runs no test wanting a
// tool it calls go never, nor in any job where GO_FILES_NO_TEST_TOOLS is set, as release-prepare.sh,
// which runs before no test, sets it. A build that fails ends it red, with the tool's name and no
// later build.
//
// What it costs when this fails: a tool warmPushTools gained is built inside a test again, beside
// every other test, where a runner with no cache waited 29 minutes for one (go-files' run
// 51063267958); or the job every other job waits for, or a release job that runs no test, builds
// tools it never runs.
func TestThePrepareScriptBuildsWhatTheTestsWarm(t *testing.T) {
	t.Parallel()
	var builds []string
	for _, b := range pushToolBuilds() {
		cgo := "unset"
		if b.cgoOff {
			cgo = "0"
		}
		builds = append(builds, fmt.Sprintf("CGO_ENABLED=%s GOFLAGS=-mod=mod GOPROXY=https://proxy.golang.org %s", cgo, strings.Join(b.ask(t.Context()).Args, " ")))
	}
	type row struct {
		name, job, fails string
		calls            []string
		said             string // in what the script says
		noTools          string // GO_FILES_NO_TEST_TOOLS, unset where empty
	}
	rows := []row{
		{"a job of no name", "", "", builds, "", ""},
		{"a job the script does not know", "a-job-of-tomorrow", "", builds, "", ""},
		{"hatch fails", "unit", "hatch", builds[:1], "prepare.sh: the tool hatch did not build", ""},
		{"gitleaks fails", "unit", "gitleaks", builds[:2], "prepare.sh: the tool gitleaks did not build", ""},
		{"task fails", "unit", "task", builds[:3], "prepare.sh: the tool task did not build", ""},
		{"no tests: GO_FILES_NO_TEST_TOOLS set in extra-check", "extra-check", "", nil, "GO_FILES_NO_TEST_TOOLS is set", "1"},
	}
	for _, job := range []string{"unit", "os-leg", "os-leg-macos", "os-report", "race", "race-macos", "hunt", "hunt-macos", "extra-check", "extra-check-macos"} {
		rows = append(rows, row{"tests: " + job, job, "", builds, "", ""})
	}
	for _, job := range []string{"changes", "static", "deps", "deps-leg", "deps-leg-macos", "build-matrix", "fuzz"} {
		rows = append(rows, row{"no tests: " + job, job, "", nil, "", ""})
	}
	release, err := os.ReadFile(filepath.Join(".github", "ci", "release-prepare.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "\nGO_FILES_NO_TEST_TOOLS=1 bash .github/ci/prepare.sh\n"; !strings.Contains(string(release), want) {
		t.Errorf(".github/ci/release-prepare.sh does not hold %q", strings.TrimSpace(want))
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, body := range map[string]string{"go": buildingGo, "git": wholeGit} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			calls := filepath.Join(dir, "calls")
			cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(".github", "ci", "prepare.sh")) //nolint:gosec // G204: bash and the script the tree has, by names spelled out here
			for _, kv := range os.Environ() {
				if !strings.HasPrefix(kv, "CGO_ENABLED=") && !strings.HasPrefix(kv, "GO_FILES_NO_TEST_TOOLS=") {
					cmd.Env = append(cmd.Env, kv)
				}
			}
			cmd.Env = append(cmd.Env, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "RUNNER_OS=none",
				"GITHUB_ENV="+filepath.Join(dir, "env"), "GITHUB_JOB="+c.job, "GO_CALLS="+calls, "GO_FAILS="+c.fails)
			if c.noTools != "" {
				cmd.Env = append(cmd.Env, "GO_FILES_NO_TEST_TOOLS="+c.noTools)
			}
			out, err := cmd.CombinedOutput()
			if red := c.fails != ""; (err != nil) != red {
				t.Fatalf("prepare.sh: %v, and wants a failure: %t:\n%s", err, red, out)
			}
			if !strings.Contains(string(out), c.said) {
				t.Errorf("prepare.sh does not say %q:\n%s", c.said, out)
			}
			got, err := os.ReadFile(calls)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			want := strings.Join(c.calls, "\n")
			if len(c.calls) != 0 {
				want += "\n"
			}
			if string(got) != want {
				t.Errorf("prepare.sh's calls of go are\n%s\nand want pushToolBuilds in taskfile_test.go,\n%s", got, want)
			}
		})
	}
}
