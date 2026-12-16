package gofiles_test

import (
	"os"
	"path/filepath"
	"regexp"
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

// huntJob is hunt.yml's hunt job, its text from its name's line to the next job's.
func huntJob(t *testing.T, text string) string {
	t.Helper()
	_, job, ok := strings.Cut(text, "\n  hunt:\n")
	if !ok {
		t.Fatal("hunt.yml has no hunt job")
	}
	if end := regexp.MustCompile(`\n  [^ \n]`).FindStringIndex(job); end != nil {
		job = job[:end[0]]
	}
	return job
}

// ciJob is test.yml's ci job, its text from its name's line to the next job's, comments left out.
func ciJob(t *testing.T, text string) string {
	t.Helper()
	_, job, ok := strings.Cut(text, "\n  ci:\n")
	if !ok {
		t.Fatal("test.yml has no ci job")
	}
	if end := regexp.MustCompile(`\n  [^ \n]`).FindStringIndex(job); end != nil {
		job = job[:end[0]]
	}
	return job
}

// prepareText is .github/ci/prepare.sh, the script go-lib runs before each of ci's test jobs and
// hunt runs before its go test.
func prepareText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(".github", "ci", "prepare.sh"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// TestTheTestWorkflowRunsMacOSUnderALongTMPDIRInAGroupNotTheAccounts holds .github/ci/prepare.sh on
// macOS: it makes the TMPDIR below /private/tmp, stops red where that folder is under 90 bytes or
// in the account's group, and hands it to the steps after it, go test among them; test.yml's ci job and hunt.yml's hunt job to run it before go test.
//
// What it costs when this fails: the macOS job runs under the runner's short temp folder in the
// account's group, and a socket test that binds past darwin's sun_path under a long TMPDIR, or one
// that takes its temp folder's group for the account's, passes in CI and is red on a Mac whose
// TMPDIR is long (go-files PR 101).
func TestTheTestWorkflowRunsMacOSUnderALongTMPDIRInAGroupNotTheAccounts(t *testing.T) {
	t.Parallel()
	text := prepareText(t)
	for _, want := range []struct{ what, re string }{
		{"makes go test's TMPDIR on macOS below /private/tmp", `(?m)^  macOS\)\n(?:    [^\n]*\n)*?    TMPDIR=\$\(mktemp -d /private/tmp/[^)\n]*\.XXXXXX\)$`},
		{"stops red where it is under 90 bytes or in the account's group", `(?m)^    if \[ "\$\{#TMPDIR\}" -lt 90 \] \|\| \[ "\$\(stat -f %g "\$TMPDIR"\)" = "\$\(id -g\)" \]; then\n      echo [^\n]*>&2\n      exit 1\n    fi$`},
		{"hands it to the steps after it", `(?m)^    echo "TMPDIR=\$TMPDIR" >> "\$GITHUB_ENV"$`},
	} {
		if !regexp.MustCompile(want.re).MatchString(text) {
			t.Errorf(".github/ci/prepare.sh does not hold that it %s (/%s/)", want.what, want.re)
		}
	}
	wf := workflowText(t, "test.yml")
	if !strings.Contains(ciJob(t, wf), "      prepare: .github/ci/prepare.sh\n") {
		t.Error("test.yml's ci job does not run .github/ci/prepare.sh before its tests")
	}
	if !strings.Contains(huntJob(t, workflowText(t, "hunt.yml")), "      prepare: .github/ci/prepare.sh\n") {
		t.Error("hunt.yml's hunt job does not hand go-flake-hunt .github/ci/prepare.sh")
	}
}

// TestThePrepareScriptSetsUpWhatTheTestsNeed holds .github/ci/prepare.sh to what the test job set up
// before go-lib ran it: it stops at its first failed command; every module is read as go.mod and
// go.sum may need it and fetched through the public Go module proxy alone; a checkout of one commit
// is made whole, with its tags; on Linux it lifts AppArmor's rule on unprivileged user namespaces,
// makes the automount point, the two accounts of the group row and a reflink file system (XFS, or
// btrfs, loop-mounted and the runner's), and names them in the environment; on macOS it puts the account in a 17th group, and stops red after twenty made.
//
// What it costs when this fails: CI fetches a module past the proxy, which a program that imports
// go-files never does; the contract test, which reads the last release tag, runs without it; or
// confine's rows for ResolveVia, MkdirGroup and its membership, or clone's reflink row, pass in CI
// by skipping what no runner set up.
func TestThePrepareScriptSetsUpWhatTheTestsNeed(t *testing.T) {
	t.Parallel()
	text := prepareText(t)
	for _, want := range []string{
		"\nset -euo pipefail\n",
		"\necho \"GOFLAGS=-mod=mod\" >> \"$GITHUB_ENV\"\n",
		"\necho \"GOPROXY=https://proxy.golang.org\" >> \"$GITHUB_ENV\"\n",
		"\nif [ \"$(git rev-parse --is-shallow-repository)\" = true ]; then\n  git fetch --quiet --unshallow --tags origin\nfi\n",
		"\n  Linux)\n",
		"\n    sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0\n",
		"\n    sudo systemd-mount --automount=yes --type=tmpfs tmpfs /run/go-files-automount\n    echo \"GO_FILES_AUTOMOUNT=/run/go-files-automount\" >> \"$GITHUB_ENV\"\n",
		"\n    sudo useradd -M -N -g nogroup -G \"$group\" go-files-in\n    sudo useradd -M -N -g nogroup go-files-out\n",
		"\n    echo \"GO_FILES_GROUP_ROW=/run/go-files-group $group go-files-in go-files-out\" >> \"$GITHUB_ENV\"\n",
		"\n      mkfs.xfs -q -m reflink=1 \"$img\"\n    elif command -v mkfs.btrfs >/dev/null; then\n      mkfs.btrfs -q \"$img\"\n    else\n",
		"\n    sudo mount -o loop \"$img\" /run/go-files-reflink\n    sudo chown \"$(id -un):$(id -gn)\" /run/go-files-reflink\n    echo \"GO_FILES_REFLINK=/run/go-files-reflink\" >> \"$GITHUB_ENV\"\n",
		"\n  macOS)\n",
		"\n    while [ \"$i\" -eq 0 ] || [ \"$(held)\" -lt 17 ]; do\n      if [ \"$i\" -ge 20 ]; then\n",
		"\n      sudo dseditgroup -o edit -a \"$me\" -t user \"go-files-row-$i\"\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf(".github/ci/prepare.sh does not hold %q", strings.TrimSpace(want))
		}
	}
	for _, bad := range []string{"GOPRIVATE", "GONOSUMDB", "GONOSUMCHECK", "GOINSECURE", "direct", "secrets"} {
		if strings.Contains(text, bad) {
			t.Errorf(".github/ci/prepare.sh names %q: a module fetched past the proxy or its checksum, or a secret", bad)
		}
	}
}

// TestTheCIChecksScriptBuildsTheToolsBeforeLintAndAPI holds .github/ci/ci-checks.sh, which runs test.yml's
// checks, to the same build: golangci-lint, apigate and apidiff, with cgo off, from their tools/*.mod
// into a folder below the runner's temp folder that GO_FILES_TOOLS names, all before the lint and
// api members run.
//
// What it costs when this fails: lint and the API gate build their tools cold inside their own
// timeouts, as the release tier once did (run 46765442913).
func TestTheCIChecksScriptBuildsTheToolsBeforeLintAndAPI(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(".github", "ci", "ci-checks.sh"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(raw)
	last := -1
	for _, want := range []string{
		"tools=\"$RUNNER_TEMP/go-files-tools\"\n",
		"export CGO_ENABLED=0\n",
		"go build -modfile=tools/golangci-lint.mod -o \"$tools/golangci-lint$exe\" github.com/golangci/golangci-lint/v2/cmd/golangci-lint || exit 1\n",
		"go build -modfile=tools/apigate.mod -o \"$tools/apigate$exe\" github.com/birdtable/go-testkit/cmd/apigate || exit 1\n",
		"go build -modfile=tools/apidiff.mod -o \"$tools/apidiff$exe\" golang.org/x/exp/cmd/apidiff || exit 1\n",
		"export GO_FILES_TOOLS=\"$tools\"\n",
		"result lint member lint\n",
		"result api member api\n",
	} {
		at := strings.Index(script, want)
		if at < 0 {
			t.Errorf(".github/ci/ci-checks.sh has no line %q", strings.TrimSpace(want))
			continue
		}
		if at < last {
			t.Errorf(".github/ci/ci-checks.sh has %q before an earlier step of the build, lint and api order", strings.TrimSpace(want))
		}
		last = at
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

// TestEveryJobThatRunsPrepareRunsCleanupWhichPrintsEachHeldLine holds the one way an excused disk
// image hold's fixed line reaches the job log: prepare.sh names $RUNNER_TEMP/go-files-held.log in
// GO_FILES_HELD on macOS, where imagetest appends each line; every workflow that hands a reusable
// workflow prepare.sh hands it cleanup.sh too, which its test jobs run after their tests; and
// cleanup.sh prints that one file whole, with a count, and exits 0, since a hold whose line cannot be
// written is red in its test.
//
// What it costs when this fails: a hold that storagekitd alone has passes its test with no line in
// any log, as go test -json keeps a passing test's output in a file no step prints, and nobody can
// count how often a night has one; or a job's cleanup goes red over a hold its test excused.
func TestEveryJobThatRunsPrepareRunsCleanupWhichPrintsEachHeldLine(t *testing.T) {
	t.Parallel()
	if want := "\n    echo \"GO_FILES_HELD=$RUNNER_TEMP/go-files-held.log\" >> \"$GITHUB_ENV\"\n"; !strings.Contains(prepareText(t), want) {
		t.Errorf(".github/ci/prepare.sh does not hold %q", strings.TrimSpace(want))
	}
	for _, name := range []string{"test.yml", "daily.yml", "hunt.yml", "release-tier.yml"} {
		text := workflowText(t, name)
		prepares := regexp.MustCompile(`(?m)^( +)prepare: \.github/ci/prepare\.sh\n`).FindAllStringSubmatchIndex(text, -1)
		if len(prepares) == 0 {
			t.Errorf("%s hands no reusable workflow .github/ci/prepare.sh", name)
		}
		for _, at := range prepares {
			indent := text[at[2]:at[3]]
			if !strings.HasPrefix(text[at[1]:], indent+"cleanup: .github/ci/cleanup.sh\n") {
				t.Errorf("%s hands prepare.sh at byte %d with no cleanup: .github/ci/cleanup.sh on the next line", name, at[0])
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(".github", "ci", "cleanup.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := withoutComments(string(raw))
	for _, want := range []string{
		"\nheld=\"${RUNNER_TEMP:-}/go-files-held.log\"\n",
		"\necho \"go-files: disk images held by storagekitd alone in this job: $(grep -c '' \"$held\")\"\ncat \"$held\"\nexit 0\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf(".github/ci/cleanup.sh does not hold %q", strings.TrimSpace(want))
		}
	}
	if strings.Contains(text, "exit 1") || strings.Contains(text, "set -e") {
		t.Errorf(".github/ci/cleanup.sh can exit non-zero: %q", text)
	}
}
