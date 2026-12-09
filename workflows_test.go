package gofiles_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// workflowText is the text of a workflow file in .github/workflows, its comments left out, so a
// word in a comment neither passes nor fails a row.
func workflowText(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(".github", "workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	return withoutComments(string(raw))
}

// blockScalar is a key whose value is a block scalar (run: |, script: >-), its comment cut: group 1
// is the key's indent, group 2 the "- " of a list item in front of it.
var blockScalar = regexp.MustCompile(`^( *)(- )?[^ #:][^:]*: [|>][1-9+-]{0,2}$`)

// withoutComments is a workflow's text with its comments cut: a line whose first word starts with
// #, and the rest of a line from a # that follows a space. A # inside a word is code, and a block
// scalar's lines, each one indented past its key or blank, are read whole: YAML has no comment
// inside one.
func withoutComments(raw string) string {
	var b strings.Builder
	key := -1 // the column of the key whose block scalar the lines are in, or -1
	for line := range strings.Lines(strings.ReplaceAll(raw, "\r\n", "\n")) {
		line = strings.TrimRight(line, "\n")
		if key >= 0 {
			if strings.TrimSpace(line) == "" || len(line)-len(strings.TrimLeft(line, " ")) > key {
				b.WriteString(line + "\n")
				continue
			}
			key = -1
		}
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		code, _, _ := strings.Cut(line, " #")
		code = strings.TrimRight(code, " ")
		if m := blockScalar.FindStringSubmatch(code); m != nil {
			key = len(m[1]) + len(m[2])
		}
		b.WriteString(code + "\n")
	}
	return b.String()
}

// TestEveryWorkflowIsPinnedReadOnlyAndHoldsNoSecret holds each workflow in .github/workflows to the
// shape a public library's CI keeps: every action or workflow it uses is pinned by a full commit
// sha, its token reads the repository's contents alone, it takes no secret, and it never runs under
// pull_request_target, which would hand a pull request's code a token.
//
// What it costs when this fails: a moved tag of an action runs other code in CI, or a pull request
// runs with a token that writes.
func TestEveryWorkflowIsPinnedReadOnlyAndHoldsNoSecret(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range files {
		found[filepath.Base(f)] = true
	}
	for _, want := range []string{"test.yml", "public-text.yml", "release-tier.yml"} {
		if !found[want] {
			t.Errorf("no .github/workflows/%s among %v", want, files)
		}
	}
	pinned := regexp.MustCompile(`@[0-9a-f]{40}$`)
	readOnly := regexp.MustCompile(`(?m)^permissions:\n  contents: read\n(?:\S|\n)`)
	for _, f := range files {
		name := filepath.Base(f)
		text := workflowText(t, name)
		for line := range strings.Lines(text) {
			if _, uses, ok := strings.Cut(line, "uses:"); ok && !pinned.MatchString(strings.TrimSpace(uses)) {
				t.Errorf("%s: %q is not pinned by a full commit sha", name, strings.TrimSpace(line))
			}
		}
		if !readOnly.MatchString(text) {
			t.Errorf("%s: its top-level permissions are not contents: read alone", name)
		}
		for _, bad := range []string{"write", "pull_request_target", "secrets."} {
			if strings.Contains(text, bad) {
				t.Errorf("%s names %q: a token that writes, a pull request's code with a token, or a secret", name, bad)
			}
		}
	}
}

// TestTheReleaseTierWorkflowRunsTheTierByHandAtOneShaAndPublishesNothing holds release-tier.yml to
// its job: started by hand alone, with the full sha and the tag as required inputs, its run named by
// both; one run of a sha at a time, never cancelled; the checkout is that sha, whole, with every
// commit and tag and no credential kept, checked and said before the tier runs, and the run stopped
// red when it is another; Go with no Actions cache, and every module through the public proxy; one
// job each on Linux and Windows on amd64 and arm64, and on macOS on arm64, each to its end whatever
// another does, with the job's backstop of 180 minutes and 35 on each step that builds the tools,
// warms the cache or runs the tier, runs go tool task release with the tag; nothing is published.
//
// What it costs when this fails: the release tier runs at a commit other than the one a run says it
// proved, on fewer systems than a tag claims, from a cache or a proxy a user's build never sees, on
// a push or a pull request, cut short by a later run, held for hours by a hung step, or it
// publishes a tag.
// jobBackstop fails t unless every job of the workflow file, its text, has timeout-minutes: 180 of
// its own, right after its runs-on, and no other: a backstop far past the minutes on its steps,
// which are what hold a run. A job spares names, by its name, has 10 in its place: test.yml's
// scope and verdict, which run no Go, only a git diff and a read of the other jobs' results.
func jobBackstop(t *testing.T, file, text string, spares ...string) {
	t.Helper()
	jobs := len(regexp.MustCompile(`(?m)^    runs-on: `).FindAllStringIndex(text, -1))
	held := len(regexp.MustCompile(`(?m)^    runs-on: [^\n]+\n    timeout-minutes: 180\n`).FindAllStringIndex(text, -1))
	all := len(regexp.MustCompile(`(?m)^    timeout-minutes:`).FindAllStringIndex(text, -1))
	for _, spare := range spares {
		if !regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(spare) + `:\n(?:    [^\n]*\n)*?    runs-on: [^\n]+\n    timeout-minutes: 10\n`).MatchString(text) {
			t.Errorf("%s has no job %s with timeout-minutes: 10 right after its runs-on", file, spare)
		}
	}
	if jobs == 0 || held != jobs-len(spares) || all != jobs {
		t.Errorf("%s has %d jobs, %d with timeout-minutes: 180 after runs-on, and %d job-level timeout-minutes in all, and wants each job but %q to have 180, and no other", file, jobs, held, all, spares)
	}
}

func TestTheReleaseTierWorkflowRunsTheTierByHandAtOneShaAndPublishesNothing(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "release-tier.yml")
	for _, want := range []struct{ what, re string }{
		{"starts by hand alone", `(?m)^on:\n  workflow_dispatch:\n    inputs:\n`},
		{"takes the sha as a required input", `(?m)^      sha:\n(?:        .*\n)*?        required: true\n`},
		{"takes the tag as a required input", `(?m)^      version:\n(?:        .*\n)*?        required: true\n`},
		{"names its run by the tag and the sha", `(?m)^run-name: release-tier \$\{\{ inputs\.version \}\} at \$\{\{ inputs\.sha \}\}$`},
		{"is one run of a sha at a time, never cancelled", `(?m)^concurrency:\n  group: release-tier-\$\{\{ inputs\.sha \}\}\n  cancel-in-progress: false\n`},
		{"runs on Linux and Windows on amd64 and arm64, and on macOS", `(?m)^        os: \[ubuntu-latest, windows-latest, ubuntu-24\.04-arm, windows-11-arm, macos-latest\]$`},
		{"runs every job to its end whatever another job does", `(?m)^      fail-fast: false$`},
		{"gives the tools, the cache and the tier 35 minutes each", `(?m)^      - name: build the tools\n        timeout-minutes: 35\n(?s:.*)^      - name: warm the build cache for api\n        timeout-minutes: 35\n(?s:.*)^      - name: release\n        timeout-minutes: 35\n`},
		{"fetches modules through the public proxy alone", `(?m)^      GOPROXY: https://proxy\.golang\.org$`},
		{"checks out the sha asked for", `(?m)^          ref: \$\{\{ inputs\.sha \}\}$`},
		{"keeps no credential in the checkout", `(?m)^          persist-credentials: false$`},
		{"checks out every commit and tag", `(?m)^          fetch-depth: 0$`},
		{"keeps nothing in the Actions cache", `(?m)^          cache: false$`},
		{"checks the checkout is that sha", `(?m)^          if \[ "\$head" != "\$SHA" \]; then$`},
		{"stops the run when the checkout is not that sha", `(?m)^          if \[ "\$head" != "\$SHA" \]; then\n            echo "the checkout is \$head, and the run was asked for \$SHA: give the full sha"\n            exit 1\n          fi$`},
		{"says the sha it runs at", `(?m)^          echo "the release tier runs at \$head"$`},
		{"runs the release tier through go-task with the tag", `(?m)^        run: go tool -modfile=tools/task\.mod task release VERSION="\$VERSION"$`},
	} {
		if !regexp.MustCompile(want.re).MatchString(text) {
			t.Errorf("release-tier.yml does not hold that it %s (/%s/)", want.what, want.re)
		}
	}
	jobBackstop(t, "release-tier.yml", text)
	for _, bad := range []string{"push:", "pull_request", "schedule:", "workflow_run", "gh release", "git push", "git tag", "gh api", "upload-artifact", "continue-on-error", "cancel-in-progress: true", "GOPRIVATE", "GONOSUMDB", "GOFLAGS: -insecure"} {
		if strings.Contains(text, bad) {
			t.Errorf("release-tier.yml names %q: it starts on more than a hand, publishes, or fetches past the proxy", bad)
		}
	}
}

// TestTheTestWorkflowRepeatsATestByHandThroughTheEnvironment holds test.yml's run by hand: it may
// name the tests to run (run) and how many times each (repeat), so a test red on one runner, as
// confine's was on windows-11-arm in the release tier, can be run again and again on every runner.
// Each input reaches a step through its environment alone, never spliced into a script, by any
// expression that names inputs, one in a comment included, and none is written to GITHUB_ENV; a
// count that is not a whole number from 1 to 1000, or has a leading 0, fails the step; go test has
// 10 minutes for each run of a package's tests, up to 25, so a package that hangs from the step's
// start ends at its own timeout before the step's 30 and names the test still running; each job
// has a backstop of 180 minutes, but scope and verdict, which run no Go, 10, and the go test and lint steps have 30 minutes each; a test red in any run
// is never printed as passed; a run that names tests is not red for no test passed, as a system may
// have none of them; and the counts line says what ran.
//
// What it costs when this fails: a test red on one runner is run again only by a push; a count ends
// a package at go test's 10 minutes, or the step ends before any package's timeout and cancels the
// run, so no step names the test that hung; a hung job holds a runner for hours; a test red in
// one run is printed as passed; an input
// runs as shell on a runner, or a newline in one sets another variable for the steps after it; a
// count the shell cannot compare runs go test without end; or one with a leading 0 runs as octal,
// "010" eight times, and is said as ten.
func TestTheTestWorkflowRepeatsATestByHandThroughTheEnvironment(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "test.yml")
	for _, want := range []struct{ what, re string }{
		{"takes the tests to run, every test by default", `(?m)^      run:\n        description: [^\n]+\n        type: string\n        default: ''$`},
		{"takes how many times to run each, once by default", `(?m)^      repeat:\n        description: [^\n]+\n        type: string\n        default: '1'$`},
		{"hands go test its inputs through the environment", `(?m)^        env:\n          GO_TEST_RUN: \$\{\{ inputs\.run \}\}\n          GO_TEST_COUNT: \$\{\{ inputs\.repeat \}\}\n        run: \|\n          count="\$\{GO_TEST_COUNT:-1\}"$`},
		{"fails on a count that is not a whole number of at most four digits, or that has a leading 0, read as octal", `(?m)^            ''\|0\*\|\*\[!0-9\]\*\|\[0-9\]\[0-9\]\[0-9\]\[0-9\]\[0-9\]\*\) echo "count: \$count is not a whole number from 1 to 1000" >&2; exit 1;;$`},
		{"fails on a count under 1 or over 1000", `(?m)^          if \[ "\$count" -lt 1 \] \|\| \[ "\$count" -gt 1000 \]; then\n            echo "count: \$count is not a whole number from 1 to 1000" >&2; exit 1\n          fi$`},
		{"hands the counts line its inputs through the environment", `(?m)^          TEST_OUTCOME: \$\{\{ steps\.test\.outcome \}\}\n          GO_TEST_RUN: \$\{\{ inputs\.run \}\}\n          GO_TEST_COUNT: \$\{\{ inputs\.repeat \}\}$`},
		{"is not red on no test passed when a run by hand names tests, which a system may not have", `(?m)^            \|\| \{ \[ "\$passed" -eq 0 \] && \[ -z "\$GO_TEST_RUN" \]; \}; then$`},
		{"gives go test 10 minutes for each run of a package's tests, up to 25, under the step's 30", `(?m)^          timeout=\$\(\(count \* 10\)\)\n          if \[ "\$timeout" -gt 25 \]; then timeout=25; fi\n          go test [^\n]* -count="\$count" -timeout="\$\{timeout\}m" `},
		{"gives the go test step 30 minutes, past go test's 25", `(?m)^      - name: go test\n        timeout-minutes: 30\n`},
		{"gives the lint step 30 minutes", `(?m)^      - name: lint\n        timeout-minutes: 30\n`},
		{"prints a test failed or skipped in any run with the failures alone", `(?m)^                \| any\(\$good\[\]; \. == \$k\) and \(any\(\$bad\[\]; \. == \$k\) \| not\)\)$`},
		{"says in the counts line what ran", `(?m)^          line="tests: [^\n]*; count \$\{GO_TEST_COUNT:-1\}\$\{GO_TEST_RUN:\+, run \$GO_TEST_RUN\}\)"$`},
	} {
		if !regexp.MustCompile(want.re).MatchString(text) {
			t.Errorf("test.yml does not hold that it %s (/%s/)", want.what, want.re)
		}
	}
	jobBackstop(t, "test.yml", text, "scope", "verdict")
	// Actions expands an expression wherever it stands, a shell comment inside a script included, so
	// every ${{ }} of the file as written is read, and any that names inputs, in any form
	// (inputs.run, inputs['run'], toJSON(inputs), github.event.inputs), stands on an env line alone.
	raw, err := os.ReadFile(filepath.Join(".github", "workflows", "test.yml"))
	if err != nil {
		t.Fatal(err)
	}
	written := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(written, "\n")
	read := regexp.MustCompile(`^          GO_TEST_(RUN|COUNT): \$\{\{ inputs\.(run|repeat) \}\}$`)
	names := regexp.MustCompile(`\binputs\b`)
	for _, at := range regexp.MustCompile(`(?s)\$\{\{.*?\}\}`).FindAllStringIndex(written, -1) {
		if n := strings.Count(written[:at[0]], "\n"); names.MatchString(written[at[0]:at[1]]) && !read.MatchString(lines[n]) {
			t.Errorf("test.yml's line %d (as written) reads an input where it is not an environment variable: %s", n+1, lines[n])
		}
	}
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "GITHUB_ENV") && (strings.Contains(line, "GO_TEST_RUN") || strings.Contains(line, "GO_TEST_COUNT")) {
			t.Errorf("test.yml's line %d (comments left out) writes an input to GITHUB_ENV: %s", i+1, line)
		}
	}
}

// TestTheTestWorkflowRunsOnBothArchitecturesAndRacesWhereGoCan holds test.yml's matrix: one, for
// every run, a pull request's and one by hand alike, on Linux and Windows on amd64 and
// arm64 and on macOS, every job to its end whatever another job does. The push tier tests nothing,
// so a pull request lands on this run, and on all three systems. Its go test step drops -race on
// Windows on any architecture but amd64, where Go has no race detector, and where cgo finds no C
// compiler, and says why in the counts line; everywhere else it races.
//
// What it costs when this fails: a pull request lands with no run on a system the README calls
// tested, one red job cancels the others and hides what they would have shown, windows-11-arm goes
// red at every run on a -race go test refuses, or a run without the race detector says nothing of
// it.
func TestTheTestWorkflowRunsOnBothArchitecturesAndRacesWhereGoCan(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "test.yml")
	matrix := regexp.MustCompile(`(?m)^        os: (.*)$`).FindAllStringSubmatch(text, -1)
	if len(matrix) != 1 {
		t.Fatalf("test.yml has %d os lines in its matrix, and wants one", len(matrix))
	}
	if got, want := matrix[0][1], "[ubuntu-latest, windows-latest, ubuntu-24.04-arm, windows-11-arm, macos-latest]"; got != want {
		t.Errorf("test.yml runs on %s, and wants %s for every run", got, want)
	}
	// The scope job alone may read the event: it diffs a pull request's files, checked out on a
	// pull request alone, and no runner or matrix hangs on it. Every other job, from test on, is
	// held to name it nowhere.
	from, to := strings.Index(text, "\n  scope:\n"), strings.Index(text, "\n  test:\n")
	if from < 0 || to < from {
		t.Fatal("test.yml has no scope job ahead of its test job")
	}
	for _, bad := range []string{"github.event_name", "fromJSON"} {
		if strings.Contains(text[:from]+text[to:], bad) {
			t.Errorf("test.yml names %s outside its scope job: its runners hang on what started the run, and want one matrix for every run", bad)
		}
	}
	for _, want := range []struct{ what, re string }{
		{"runs every job to its end whatever another job does", `(?m)^      fail-fast: false$`},
		{"races by default", `(?m)^          race=-race$`},
		{"drops -race on Windows on any architecture but amd64, and says why", `(?m)^          if \[ "\$RUNNER_OS" = Windows \] && \[ "\$\(go env GOARCH \| tr -d '\\r'\)" != amd64 \]; then\n            race="off: go has no race detector for windows/\$\(go env GOARCH \| tr -d '\\r'\)"$`},
		{"drops -race where cgo finds no C compiler, and says why", `(?m)^          elif \[ "\$\(go env CGO_ENABLED \| tr -d '\\r'\)" != 1 \]; then\n            race="off: go finds no C compiler for cgo here"$`},
		{"hands the counts line what it ran with", `(?m)^          echo "GO_TEST_RACE=\$race" >> "\$GITHUB_ENV"\n          if \[ "\$race" != -race \]; then race=; fi\n`},
		{"runs go test with that race flag, as many times as a run by hand asks", `(?m)^          go test -json \$race -shuffle=on -count="\$count" -timeout="\$\{timeout\}m" \$\{GO_TEST_RUN:\+-run "\$GO_TEST_RUN"\} \./\.\.\. \\\n            > "\$RUNNER_TEMP/go-test\.json"$`},
		{"says it in the counts line", `(?m)^          line="tests: [^\n]* \(race \$GO_TEST_RACE; count [^\n]*"$`},
	} {
		if !regexp.MustCompile(want.re).MatchString(text) {
			t.Errorf("test.yml does not hold that it %s (/%s/)", want.what, want.re)
		}
	}
}

// TestTheTestWorkflowRunsMacOSUnderALongTMPDIRInAGroupNotTheAccounts holds test.yml's go test
// step on macOS: it makes its TMPDIR below /private/tmp, stops red where that folder is under 90
// bytes or in the account's group, and exports it to go test.
//
// What it costs when this fails: the macOS job runs under the runner's short temp folder in the
// account's group, and a socket test that binds past darwin's sun_path under a long TMPDIR, or one
// that takes its temp folder's group for the account's, passes in CI and is red on a Mac whose
// TMPDIR is long (go-files PR 101).
func TestTheTestWorkflowRunsMacOSUnderALongTMPDIRInAGroupNotTheAccounts(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "test.yml")
	for _, want := range []struct{ what, re string }{
		{"makes go test's TMPDIR on macOS below /private/tmp", `(?m)^          if \[ "\$RUNNER_OS" = macOS \]; then\n            TMPDIR=\$\(mktemp -d /private/tmp/[^)\n]*\.XXXXXX\)$`},
		{"stops red where it is under 90 bytes or in the account's group", `(?m)^            if \[ "\$\{#TMPDIR\}" -lt 90 \] \|\| \[ "\$\(stat -f %g "\$TMPDIR"\)" = "\$\(id -g\)" \]; then\n              echo [^\n]*>&2\n              exit 1\n            fi$`},
		{"exports it to go test", `(?m)^            export TMPDIR\n(?:.*\n)*?          go test -json `},
	} {
		if !regexp.MustCompile(want.re).MatchString(text) {
			t.Errorf("test.yml does not hold that it %s (/%s/)", want.what, want.re)
		}
	}
}

// TestTheREADMEsPlatformsTableClaimsOnlyWhatCIProves holds each row of the README's Platforms table to
// the job or the check that proves it. A "tested" row names a hosted runner of that system and
// architecture, and both test.yml and release-tier.yml run on it. A "built and vetted" row is in
// both build's and vet's systems in Taskfile.yml, and a "vetted" row is in vet's. A runner may join
// a workflow before its row says "tested": a system moves there once its job is green.
//
// What it costs when this fails: the README tells a reader that a system is tested when no job runs
// the tests there, or built when nothing builds for it.
func TestTheREADMEsPlatformsTableClaimsOnlyWhatCIProves(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n## Platforms\n")
	if !ok {
		t.Fatal("README.md has no Platforms section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	taskfile, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	loop := func(task string) map[string]bool {
		set := map[string]bool{}
		for _, s := range gateSystems(t, string(taskfile), task, "systems") {
			set[s] = true
		}
		return set
	}
	vet, build := loop("vet"), loop("build")
	matrix := map[string]string{}
	for _, name := range []string{"test.yml", "release-tier.yml"} {
		m := regexp.MustCompile(`(?m)^ +os: (.+)$`).FindStringSubmatch(workflowText(t, name))
		if m == nil {
			t.Fatalf("%s has no os matrix", name)
		}
		matrix[name] = m[1]
	}
	runners := map[string]string{
		"ubuntu-latest":    "linux/amd64",
		"ubuntu-24.04-arm": "linux/arm64",
		"windows-latest":   "windows/amd64",
		"windows-11-arm":   "windows/arm64",
		"macos-latest":     "darwin/arm64",
	}
	goos := map[string]string{"Linux": "linux", "macOS": "darwin", "Windows": "windows"}
	row := regexp.MustCompile(`(?m)^\| (\w+) \| ([^|]+) \| ([^|]+) \|$`)
	tested := regexp.MustCompile("^tested, on `([a-z0-9.-]+)`$")
	rows := 0
	for _, m := range row.FindAllStringSubmatch(section, -1) {
		system, claim := m[1], strings.TrimSpace(m[3])
		if system == "System" {
			continue
		}
		rows++
		if goos[system] == "" {
			t.Errorf("the Platforms table names %s, which is not Linux, macOS or Windows", system)
			continue
		}
		for arch := range strings.SplitSeq(strings.TrimSpace(m[2]), ", ") {
			target := goos[system] + "/" + arch
			switch {
			case tested.MatchString(claim):
				runner := tested.FindStringSubmatch(claim)[1]
				if runners[runner] != target {
					t.Errorf("the Platforms table says %s is tested on %s, which runs %q", target, runner, runners[runner])
				}
				for name, list := range matrix {
					if !strings.Contains(list, `"`+runner+`"`) && !regexp.MustCompile(`[\[ ]`+regexp.QuoteMeta(runner)+`[,\]]`).MatchString(list) {
						t.Errorf("the Platforms table says %s is tested on %s, and %s does not run there", target, runner, name)
					}
				}
			case claim == "built and vetted, not tested":
				if !build[target] || !vet[target] {
					t.Errorf("the Platforms table says %s is built and vetted, and build has it %v, vet %v", target, build[target], vet[target])
				}
			case claim == "vetted, not tested":
				if !vet[target] {
					t.Errorf("the Platforms table says %s is vetted, and vet does not name it", target)
				}
			default:
				t.Errorf("the Platforms table says %q of %s, and wants tested on a runner, built and vetted, or vetted", claim, target)
			}
		}
	}
	if rows == 0 {
		t.Error("the README's Platforms section has no table rows")
	}
}

// TestTheWorkflowsBuildTheToolsBeforeTheTierAndLint holds release-tier.yml and test.yml to one step
// each that builds golangci-lint, apigate and apidiff, with cgo off, from their tools/*.mod into a folder
// below the runner's temp folder, and names that folder to the steps after it in GO_FILES_TOOLS;
// and to that step coming before the step that runs the release tier, and in test.yml before both
// the lint step and the api step.
//
// What it costs when this fails: lint and the API gate build their tools cold inside their own
// timeouts, at the same time as every other member of the release tier, and on macOS's three cores
// lint meets its 10-minute timeout and the release tier is red with no line of the tree wrong
// (run 46765442913).
func TestTheWorkflowsBuildTheToolsBeforeTheTierAndLint(t *testing.T) {
	t.Parallel()
	step := regexp.MustCompile(`(?m)^      - name: build the tools\n` +
		`        timeout-minutes: [0-9]+\n` +
		`        env:\n` +
		`          CGO_ENABLED: "0"\n` +
		`        run: \|\n` +
		`          tools="\$RUNNER_TEMP/go-files-tools"\n` +
		`          mkdir -p "\$tools"\n` +
		`          exe=\$\(go env GOEXE \| tr -d '\\r'\)\n` +
		`          go build -modfile=tools/golangci-lint\.mod -o "\$tools/golangci-lint\$exe" github\.com/golangci/golangci-lint/v2/cmd/golangci-lint\n` +
		`          go build -modfile=tools/apigate\.mod -o "\$tools/apigate\$exe" github\.com/birdtable/go-testkit/cmd/apigate\n` +
		`          go build -modfile=tools/apidiff\.mod -o "\$tools/apidiff\$exe" golang\.org/x/exp/cmd/apidiff\n` +
		`          echo "GO_FILES_TOOLS=\$tools" >> "\$GITHUB_ENV"\n`)
	for _, w := range []struct {
		file   string
		before []string
	}{
		{"release-tier.yml", []string{"      - name: release\n"}},
		{"test.yml", []string{"      - name: lint\n", "      - name: api\n"}},
	} {
		text := workflowText(t, w.file)
		at := step.FindAllStringIndex(text, -1)
		if len(at) != 1 {
			t.Errorf("%s has %d steps that build golangci-lint, apigate and apidiff into GO_FILES_TOOLS, and want 1 (/%s/)", w.file, len(at), step)
			continue
		}
		for _, before := range w.before {
			if next := strings.Index(text, before); next < at[0][1] {
				t.Errorf("%s builds the tools at byte %d, and its step %q is at byte %d: the tools are built before it", w.file, at[0][0], strings.TrimSpace(before), next)
			}
		}
	}
}

// TestTheReleaseTierWarmsTheCacheForAPIBeforeTheTier holds release-tier.yml to one step that runs
// go build ./... with cgo off for darwin, linux and windows, the three systems whose export data
// the API gate writes, and to that step coming before the step that runs the release tier.
//
// What it costs when this fails: api compiles the standard library and every dependency for three
// systems from a cold cache inside its own 10-minute timeout, at the same time as every other
// member, and on macOS's three cores api meets that timeout and the release tier is red with no
// line of the tree wrong (run 46850320328).
func TestTheReleaseTierWarmsTheCacheForAPIBeforeTheTier(t *testing.T) {
	t.Parallel()
	step := regexp.MustCompile(`(?m)^      - name: warm the build cache for api\n` +
		`        timeout-minutes: [0-9]+\n` +
		`        env:\n` +
		`          CGO_ENABLED: "0"\n` +
		`        run: \|\n` +
		`          for goos in darwin linux windows; do\n` +
		`            GOOS=\$goos go build \./\.\.\.\n` +
		`          done\n`)
	text := workflowText(t, "release-tier.yml")
	at := step.FindAllStringIndex(text, -1)
	if len(at) != 1 {
		t.Fatalf("release-tier.yml has %d steps that build the tree for darwin, linux and windows before the tier, and want 1 (/%s/)", len(at), step)
	}
	if next := strings.Index(text, "      - name: release\n"); next < at[0][1] {
		t.Errorf("release-tier.yml warms the cache for api at byte %d, and its step \"- name: release\" is at byte %d: the cache is warmed before it", at[0][0], next)
	}
}

// setupGoLib is the commit of birdtable/.github whose setup-go-lib and setup-go-lib/save test.yml
// runs: both from one commit, as the save reads what that setup restored.
const setupGoLib = "555e3ef446310518b460e1b35c00c69d382aaaf0"

// TestTheTestWorkflowReadsTheCacheMainWritesAndWritesNoOther holds test.yml's cache: each job that
// runs Go, test and checks, sets Go up by setup-go-lib, right after its checkout, and ends with
// setup-go-lib/save, both at setupGoLib, so the cache is written by that save alone, whose gate
// writes only on main's own commit on a schedule or by hand; the jobs that run no Go, scope and
// verdict, name neither. No step sets Go up another way or names actions/cache, which would read
// or write a cache past that gate. release-tier.yml names neither and keeps cache: false, so a tag
// is proved from what a program's build fetches, not from a cache.
//
// What it costs when this fails: a pull request's run writes a cache main's runs then read, so code
// a branch built runs in a later run, or a job sets up Go cold, or the release tier proves a tag
// from a cache a user's build never sees.
func TestTheTestWorkflowReadsTheCacheMainWritesAndWritesNoOther(t *testing.T) {
	t.Parallel()
	setup := "uses: birdtable/.github/.github/actions/setup-go-lib@" + setupGoLib
	save := "uses: birdtable/.github/.github/actions/setup-go-lib/save@" + setupGoLib
	text := workflowText(t, "test.yml")
	// Each job's steps, by its name: a step is its first line, "- " cut, and trailing space cut.
	steps := map[string][]string{}
	var jobs []string
	job, in := "", false
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, " \n")
		switch {
		case line == "jobs:":
			in = true
			continue
		case line != "" && !strings.HasPrefix(line, " "):
			in = false
		}
		if !in {
			continue
		}
		if j, ok := strings.CutSuffix(strings.TrimPrefix(line, "  "), ":"); ok && strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			job = j
			jobs = append(jobs, j)
			continue
		}
		if s, ok := strings.CutPrefix(line, "      - "); ok {
			steps[job] = append(steps[job], s)
		}
	}
	if !slices.Equal(jobs, []string{"scope", "test", "checks", "verdict"}) {
		t.Fatalf("test.yml's jobs are %q, and want scope, test, checks and verdict", jobs)
	}
	for _, j := range []string{"test", "checks"} {
		s := steps[j]
		if len(s) < 3 || !strings.HasPrefix(s[0], "uses: actions/checkout@") || s[1] != setup || s[len(s)-1] != save {
			t.Errorf("test.yml's %s job runs %q, and wants the checkout, then %q, and %q last", j, s, setup, save)
		}
		for i, step := range s {
			if (step == setup && i != 1) || (step == save && i != len(s)-1) {
				t.Errorf("test.yml's %s job runs %q again at step %d", j, step, i+1)
			}
		}
	}
	for _, j := range []string{"scope", "verdict"} {
		if strings.Contains(strings.Join(steps[j], "\n"), "setup-go-lib") {
			t.Errorf("test.yml's %s job runs no Go, and names setup-go-lib: %q", j, steps[j])
		}
	}
	if n, m := strings.Count(text, "setup-go-lib@"), strings.Count(text, "setup-go-lib/save@"); n != 2 || m != 2 {
		t.Errorf("test.yml names setup-go-lib %d times and its save %d times, and wants each twice, in test and checks", n, m)
	}
	for _, bad := range []string{"actions/setup-go@", "actions/cache", "cache: true"} {
		if strings.Contains(text, bad) {
			t.Errorf("test.yml names %q: Go set up, or a cache read or written, past setup-go-lib's gate", bad)
		}
	}
	tier := workflowText(t, "release-tier.yml")
	for _, bad := range []string{"setup-go-lib", "actions/cache", "cache: true"} {
		if strings.Contains(tier, bad) {
			t.Errorf("release-tier.yml names %q: a tag proved from a cache", bad)
		}
	}
	if !regexp.MustCompile(`(?m)^          cache: false$`).MatchString(tier) {
		t.Error("release-tier.yml sets up Go with no cache: false")
	}
}

// TestTheScopeJobListsBothNamesOfARename holds test.yml's scope job to git diff --no-renames: its
// one git diff, the pull request's merge commit against main, lists a renamed file under its old
// name and its new, so a code file renamed into .changes/ is read as code and every job runs. With
// git's default rename detection, --name-only prints the new name alone, .changes/ the only folder
// it names, and scope skips every job while verdict passes.
//
// What it costs when this fails: a pull request that moves code into .changes/, or into
// CHANGELOG.md, lands on a green verdict with no test or check run.
func TestTheScopeJobListsBothNamesOfARename(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "test.yml")
	if n := strings.Count(text, "git diff"); n != 1 {
		t.Errorf("test.yml runs git diff %d times, and wants once, in its scope job", n)
	}
	want := `(?m)^            files=\$\(git diff --no-renames --name-only HEAD\^1 HEAD\) \|\| files=$`
	if !regexp.MustCompile(want).MatchString(text) {
		t.Errorf("test.yml's scope job does not list both names of a rename (/%s/)", want)
	}
}

// TestTheVerdictOfARunByHandThatNamesTestsIsRed runs test.yml's verdict step, the check main's
// rules require, under bash: a run by hand with run set ran only the tests run names, and on a pull
// request's branch its verdict stands on that head, so it exits 1 there, every job green or the
// pull request's change the changelog alone, and never skips; without run, it is green on every
// job green, or on scope's changelog-only skip, and red on any other job's red. The step reads run
// by its environment, from inputs.run.
//
// What it costs when this fails: a run by hand that names one test puts a green verdict on a pull
// request's head, and the pull request lands on that test alone, with no other test or check run.
func TestTheVerdictOfARunByHandThatNamesTestsIsRed(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "test.yml")
	_, job, ok := strings.Cut(text, "\n  verdict:\n")
	if !ok {
		t.Fatal("test.yml has no verdict job")
	}
	if !regexp.MustCompile(`(?m)^          GO_TEST_RUN: \$\{\{ inputs\.run \}\}$`).MatchString(job) {
		t.Error("test.yml's verdict step does not read run from inputs.run as GO_TEST_RUN")
	}
	script := stepScript(t, "verdict", job)
	for _, c := range []struct {
		run, scope, code, results string
		green                     bool
	}{
		{"TestX", "success", "true", "success success success", false},
		{"TestX", "success", "false", "success skipped skipped", false},
		{"TestX", "failure", "", "failure skipped skipped", false},
		{"", "success", "true", "success success success", true},
		{"", "success", "false", "success skipped skipped", true},
		{"", "success", "true", "success failure success", false},
		{"", "success", "true", "success success cancelled", false},
		{"", "failure", "", "failure skipped skipped", false},
	} {
		out, err := runStep(t, script, "GO_TEST_RUN="+c.run, "SCOPE="+c.scope, "CODE="+c.code, "RESULTS="+c.results)
		if green := err == nil; green != c.green {
			t.Errorf("verdict with run %q, scope %s, code %q, results %q: green %t, and wants %t (%v):\n%s", c.run, c.scope, c.code, c.results, green, c.green, err, out)
		}
	}
}

// TestTheScopeStepFindsCodeInALongFileList runs test.yml's scope step under bash as its runner
// does, -e and -o pipefail, with git a bash function in front of the script that prints a file
// list, and reads the code the step writes to GITHUB_OUTPUT. It is true on one code path among ten
// thousand changelog paths, before or after them, alone, and on no path; on an image beside a code
// path, an image under testdata/, a Go file whose name holds .svg or docs/mark, and a Go or text
// file in docs/mark/; and on docs/mark's five marks when a grep fails, through a grep function in
// front of the script that exits 2 when its arguments hold GREP_FAILS: the code grep alone, the
// testdata/ grep alone, or both. One grep failing at a time holds each grep's exit 2 on its own, so a
// step that reads either one's failure as a pass goes red. It is false on changelog paths alone, on
// docs/mark's five marks, and on an image of each kind outside testdata/.
//
// What it costs when this fails: a filter that pipes the list into grep -q fails open. grep stops at
// the first code path, the printf left writing the rest dies on the closed pipe, pipefail fails the
// pipeline, and its ! reads that as a changelog-only change: a pull request with one code path among
// a few thousand others runs no test and no checks job, and verdict passes it. A filter that reads
// any image as no code, or that reads grep's exit 2 as "no code path", passes a code change the same
// way; and one that reads no image as no code runs every job on a change of marks alone, and verdict
// waits on the slowest runner for a change no test reads.
func TestTheScopeStepFindsCodeInALongFileList(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "test.yml")
	from, to := strings.Index(text, "\n  scope:\n"), strings.Index(text, "\n  test:\n")
	if from < 0 || to < from {
		t.Fatal("test.yml has no scope job ahead of its test job")
	}
	script := `git() { printf '%s\n' "$(<"$FILES")"; }` + "\n" +
		`grep() { if [ -n "${GREP_FAILS-}" ] && [[ "$*" == *"$GREP_FAILS"* ]]; then return 2; fi; command grep "$@"; }` + "\n" +
		stepScript(t, "scope", text[from:to])
	marks := "docs/mark/go-files-banner-dark.svg\ndocs/mark/go-files-banner-light.svg\ndocs/mark/go-files-dark.svg\n" +
		"docs/mark/go-files-light.svg\ndocs/mark/go-files-small.svg"
	changelog := make([]string, 10000)
	for i := range changelog {
		changelog[i] = fmt.Sprintf(".changes/unreleased/Fixed-%05d.yaml", i)
	}
	long := strings.Join(changelog, "\n")
	// grepFails names the grep that fails by a piece of its arguments: CHANGELOG is in the code grep's
	// pattern alone, testdata/ in the fixture grep's alone, and -q in both.
	for _, c := range []struct {
		name, files, code, grepFails string
	}{
		{"one code path, then ten thousand changelog paths", "nowait/read_windows.go\n" + long, "true", ""},
		{"ten thousand changelog paths, then one code path", long + "\nnowait/read_windows.go", "true", ""},
		{"one code path alone", "nowait/read_windows.go", "true", ""},
		{"ten thousand changelog paths and CHANGELOG.md", long + "\nCHANGELOG.md", "false", ""},
		{"no path", "", "true", ""},
		{"docs/mark's five marks", marks, "false", ""},
		{"docs/mark's five marks and CHANGELOG.md", marks + "\nCHANGELOG.md", "false", ""},
		{"an image of each kind outside testdata/", "a.svg\nb/c.png\nd.jpg\ne/f.jpeg\ng.gif\nh/i.webp", "false", ""},
		{"an SVG and one code path", "docs/mark/go-files-light.svg\nnowait/read_windows.go", "true", ""},
		{"an image under testdata/", "nowait/testdata/golden.png", "true", ""},
		{"a Go file named x.svg.go", "x.svg.go", "true", ""},
		{"a Go file named docs/mark.go", "docs/mark.go", "true", ""},
		{"a Go file in docs/mark/", "docs/mark/x.go", "true", ""},
		{"a text file in docs/mark/", "docs/mark/README.md", "true", ""},
		{"docs/mark's five marks, with the code grep failing", marks, "true", "CHANGELOG"},
		{"docs/mark's five marks, with the testdata/ grep failing", marks, "true", "testdata/"},
		{"docs/mark's five marks, with both greps failing", marks, "true", "-q"},
	} {
		dir := t.TempDir()
		files, output := filepath.Join(dir, "files"), filepath.Join(dir, "output")
		if err := os.WriteFile(files, []byte(c.files), 0o600); err != nil {
			t.Fatal(err)
		}
		env := []string{"EVENT=pull_request", "FILES=" + filepath.ToSlash(files), "GITHUB_OUTPUT=" + filepath.ToSlash(output)}
		if c.grepFails != "" {
			env = append(env, "GREP_FAILS="+c.grepFails)
		}
		out, err := runStep(t, script, env...)
		if err != nil {
			t.Errorf("scope on %s: exits %v, and wants 0: ...%s", c.name, err, out[max(0, len(out)-200):])
			continue
		}
		got, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		if want := "code=" + c.code + "\n"; string(got) != want {
			t.Errorf("scope on %s: writes %q to GITHUB_OUTPUT, and wants %q: ...%s", c.name, got, want, out[max(0, len(out)-200):])
		}
	}
}

// TestWorkflowTextCutsACommentOutsideABlockAlone holds workflowText to YAML's comment: a # that
// starts the line, after its indent, or follows a space, outside a block scalar (run: | and the
// like). A # inside a word stays code, and a block scalar's lines are read whole, since YAML has no
// comment inside one: what bash reads there as a comment, or as a quoted #, is the script's text.
//
// What it costs when this fails: workflowText cuts a line at a # inside a word, as in
// "$GITHUB_OUTPUT"#$(...), or at a quoted ' #' in a run block, as in echo "a #"; echo ... >>
// "$GITHUB_ENV", and a row that reads workflowText's text for what must be absent, the GITHUB_ENV
// row among them, never sees what follows it, though Actions and bash run it.
func TestWorkflowTextCutsACommentOutsideABlockAlone(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"  # a comment line\n":                                         "",
		"        run: echo x # a comment\n":                            "        run: echo x\n",
		`          echo "x=1" >> "$GITHUB_OUTPUT"#$(cat input)` + "\n": `          echo "x=1" >> "$GITHUB_OUTPUT"#$(cat input)` + "\n",
		"      - uses: a/b@0123 # v1\r\n":                              "      - uses: a/b@0123\n",
		"        run: |\n" +
			`          echo "a #"; echo "GO_TEST_RUN=$GO_TEST_RUN" >> "$GITHUB_ENV"` + "\n" +
			"          # a shell comment, which YAML keeps\n" +
			"        env: # a comment\n" +
			"          A: b # a comment\n": "        run: |\n" +
			`          echo "a #"; echo "GO_TEST_RUN=$GO_TEST_RUN" >> "$GITHUB_ENV"` + "\n" +
			"          # a shell comment, which YAML keeps\n" +
			"        env:\n" +
			"          A: b\n",
		"      - run: |- # a comment\n" +
			`          echo "b #$(cat input)"` + "\n" +
			"\n" +
			"          echo c # in the block\n" +
			"      - uses: a/b@0123 # v1\n": "      - run: |-\n" +
			`          echo "b #$(cat input)"` + "\n" +
			"\n" +
			"          echo c # in the block\n" +
			"      - uses: a/b@0123\n",
	} {
		if got := withoutComments(in); got != want {
			t.Errorf("withoutComments(%q) = %q, and wants %q", in, got, want)
		}
	}
}

// stepScript is the script of the one run: | step in a workflow job's text, its indent taken off.
func stepScript(t *testing.T, name, job string) string {
	t.Helper()
	_, block, ok := strings.Cut(job, "\n        run: |\n")
	if !ok {
		t.Fatalf("test.yml's %s job has no run: | step", name)
	}
	var script strings.Builder
	for line := range strings.Lines(block) {
		body, ok := strings.CutPrefix(line, "          ")
		if !ok && strings.TrimSpace(line) != "" {
			break
		}
		script.WriteString(body)
	}
	return script.String()
}

// runStep runs a step's script under bash as an Actions runner runs a bash step, with env added to
// the test's environment, and returns its output and its exit.
func runStep(t *testing.T, script string, env ...string) ([]byte, error) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("bash, which runs the step on its runner: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), bash, "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", script) //nolint:gosec // G204: bash on the committed workflow's script, with the environment each case spells out
	cmd.Env = append(os.Environ(), env...)
	return cmd.CombinedOutput() //nolint:wrapcheck // the test reads the exit itself, and wraps nothing
}
