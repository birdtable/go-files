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
	var b strings.Builder
	for line := range strings.Lines(strings.ReplaceAll(string(raw), "\r\n", "\n")) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		code, _, _ := strings.Cut(line, " #")
		b.WriteString(strings.TrimRight(code, "\n") + "\n")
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
// commit and tag and no credential kept, checked and said before the tier runs; Go with no Actions
// cache, and every module through the public proxy; one job each on Linux, Windows and macOS, under
// a timeout, runs go tool task release with the tag; nothing is published.
//
// What it costs when this fails: the release tier runs at a commit other than the one a run says it
// proved, on fewer systems than a tag claims, from a cache or a proxy a user's build never sees, on
// a push or a pull request, cut short by a later run, or it publishes a tag.
func TestTheReleaseTierWorkflowRunsTheTierByHandAtOneShaAndPublishesNothing(t *testing.T) {
	t.Parallel()
	text := workflowText(t, "release-tier.yml")
	for _, want := range []struct{ what, re string }{
		{"starts by hand alone", `(?m)^on:\n  workflow_dispatch:\n    inputs:\n`},
		{"takes the sha as a required input", `(?m)^      sha:\n(?:        .*\n)*?        required: true\n`},
		{"takes the tag as a required input", `(?m)^      version:\n(?:        .*\n)*?        required: true\n`},
		{"names its run by the tag and the sha", `(?m)^run-name: release-tier \$\{\{ inputs\.version \}\} at \$\{\{ inputs\.sha \}\}$`},
		{"is one run of a sha at a time, never cancelled", `(?m)^concurrency:\n  group: release-tier-\$\{\{ inputs\.sha \}\}\n  cancel-in-progress: false\n`},
		{"runs on Linux, Windows and macOS", `(?m)^        os: \[ubuntu-latest, windows-latest, macos-latest\]$`},
		{"has a job timeout", `(?m)^    timeout-minutes: [1-9][0-9]*$`},
		{"fetches modules through the public proxy alone", `(?m)^      GOPROXY: https://proxy\.golang\.org$`},
		{"checks out the sha asked for", `(?m)^          ref: \$\{\{ inputs\.sha \}\}$`},
		{"keeps no credential in the checkout", `(?m)^          persist-credentials: false$`},
		{"checks out every commit and tag", `(?m)^          fetch-depth: 0$`},
		{"keeps nothing in the Actions cache", `(?m)^          cache: false$`},
		{"checks the checkout is that sha", `(?m)^          if \[ "\$head" != "\$SHA" \]; then$`},
		{"says the sha it runs at", `(?m)^          echo "the release tier runs at \$head"$`},
		{"runs the release tier through go-task with the tag", `(?m)^        run: go tool -modfile=tools/task\.mod task release VERSION="\$VERSION"$`},
	} {
		if !regexp.MustCompile(want.re).MatchString(text) {
			t.Errorf("release-tier.yml does not hold that it %s (/%s/)", want.what, want.re)
		}
	}
	for _, bad := range []string{"push:", "pull_request", "schedule:", "workflow_run", "gh release", "git push", "git tag", "gh api", "upload-artifact", "continue-on-error", "cancel-in-progress: true", "GOPRIVATE", "GONOSUMDB", "GOFLAGS: -insecure"} {
		if strings.Contains(text, bad) {
			t.Errorf("release-tier.yml names %q: it starts on more than a hand, publishes, or fetches past the proxy", bad)
		}
	}
}
