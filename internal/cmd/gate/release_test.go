package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// standIn is a program that stands in for changie, run from the folder it is asked about: merge
// writes merged.md there, and batch fails where an unreleased change file holds the word unreadable.
const standIn = `package main

import (
	"bytes"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 3 && len(os.Args) != 4 || os.Args[len(os.Args)-1] != "--dry-run" {
		os.Exit(3)
	}
	switch os.Args[1] {
	case "merge":
		b, err := os.ReadFile("merged.md")
		if err != nil {
			os.Exit(4)
		}
		os.Stdout.Write(b)
	case "batch":
		files, _ := filepath.Glob(filepath.Join(".changes", "unreleased", "*.yaml"))
		for _, f := range files {
			if b, err := os.ReadFile(f); err != nil || bytes.Contains(b, []byte("unreadable")) {
				os.Exit(5)
			}
		}
	default:
		os.Exit(6)
	}
}
`

// TestAPullRequestsChangelogIsWhatChangieMergeWrites runs the changes step in a folder with a
// CHANGELOG.md, unreleased change files and a program that stands in for changie. It is green where
// CHANGELOG.md is what the merge writes and each change file is read; red, naming the line, where
// CHANGELOG.md has one blank line too many before a version, as v0.41.0's had, or one too few; and
// red where a change file is not read. A VERSION changes none of it.
//
// What it costs when this fails: such a CHANGELOG.md lands, and is red first in the release tier,
// at a tag that then has no release.
func TestAPullRequestsChangelogIsWhatChangieMergeWrites(t *testing.T) {
	t.Parallel()
	const merged = "# Changelog\n\n## v0.41.0\n\nnotes\n\n## v0.40.0\n\nnotes\n"
	for _, c := range []struct {
		name, have, entry, version string
		code                       int
		says                       string
	}{
		{"as merged", merged, "", "", 0, "changes: CHANGELOG.md is what changie merge writes\nchangelog: .changes has no unreleased change file\n"},
		{"as merged, with an entry", merged, "kind: Fixed", "", 0, "changelog: changie reads the 1 unreleased change files of .changes\n"},
		{"as merged, with a version that has no notes", merged, "", "v9.9.9", 0, "changes: CHANGELOG.md is what changie merge writes\n"},
		{"one blank line too many", strings.Replace(merged, "\n## v0.40.0", "\n\n## v0.40.0", 1), "", "", 1, "line 7:\n- changie merge: ## v0.40.0\n+ CHANGELOG.md:  \nCHANGELOG.md is not what changie merge writes\n"},
		{"one blank line too few", strings.Replace(merged, "\n\n## v0.40.0", "\n## v0.40.0", 1), "", "", 1, "line 6:\n- changie merge: \n+ CHANGELOG.md:  ## v0.40.0\nCHANGELOG.md is not what changie merge writes\n"},
		{"an entry not read", merged, "unreadable", "", 1, "changie cannot read the change files of .changes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			files := map[string]string{"changie.go": standIn, "merged.md": merged, "CHANGELOG.md": c.have}
			if c.entry != "" {
				files[filepath.Join(".changes", "unreleased", "one.yaml")] = c.entry
			}
			for name, body := range files {
				name = filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out strings.Builder
			s := &stream{w: &out}
			g := gate{ctx: t.Context(), getenv: func(string) string { return c.version }, stdout: s, stderr: s, dir: dir}
			code := g.changes([]string{"--", "go", "run", "changie.go"})
			// The step names each file from the folder it reads, which is the tree's root in a run.
			said := strings.ReplaceAll(out.String(), g.file("")+"/", "")
			if code != c.code || !strings.Contains(said, c.says) {
				t.Errorf("changes exited %d saying\n%s\nand wants %d saying\n%s", code, said, c.code, c.says)
			}
		})
	}
}
