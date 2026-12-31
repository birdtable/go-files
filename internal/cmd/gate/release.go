package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// history is red, saying why, where the tree has no history of its own for gitleaks git to scan:
// gitleaks passes, having scanned 0 commits, where git reads no history, as in a tree taken from a
// tarball or a .git it may not read. git's own exit decides each question; gitleaks' own exit then
// decides the scan. secrets-tree needs no history.
func (g gate) history(_ []string) int {
	why := ""
	top := g.command(nil, "git", "rev-parse", "--show-cdup")
	var out strings.Builder
	top.Stdout, top.Stderr = &out, io.Discard
	switch {
	case top.Run() != nil:
		why = "git reads no repository here (no .git, or one it may not read)"
	case strings.TrimSpace(out.String()) != "":
		why = "the repository git reads is a folder above this tree, not the tree's own"
	case g.quiet("git", "rev-parse", "--verify", "--quiet", "HEAD^{commit}") != nil:
		why = "the repository has no commit"
	}
	if why != "" {
		g.stderr.printf("secrets: no history to scan: %s, and gitleaks would pass having scanned 0 commits. secrets-tree scans the tree alone.\n", why)
		return 1
	}
	return 0
}

// changelog runs the program after --, changie. CHANGELOG.md must be what changie merge writes. The
// version is VERSION, or the tag the checkout is on where VERSION is empty, and it must be one tag
// such as v0.1.0, the whole value, and the checkout's tag where it has one. The version must then
// have its notes, .changes/<version>.md; where it has none and the checkout is on no tag, what
// changie batch would make of the unreleased entries is printed, and red where it holds no entry.
// VERSION reaches the gate as a variable, never as text pasted into a script, so no value is shell.
//
// The root's tags are v0.1.0 and on, and those of the module in the folder ordered, which -C names,
// are ordered/v0.1.0 and on. A release is of one of the two, so where VERSION is the other module's
// tag this one has no version: its CHANGELOG.md is held the same, and changie must read each of its
// unreleased change files. ordered is held so too where there is no version at all, as on a pull
// request.
func (g gate) changelog(args []string) int {
	set := g.flags("changelog")
	if set.Parse(args) != nil {
		return 2
	}
	changie, ok := g.program("changelog", set)
	if !ok {
		return 2
	}
	if changie, ok = g.placed("changelog", changie); !ok {
		return 1
	}
	if code := g.merged(changie); code != 0 {
		return code
	}
	if v := g.getenv("VERSION"); g.others(v) {
		g.stdout.printf("%s is the other module's version, so %s is read for no notes of it\n", v, g.file(".changes"))
		return g.entries(changie)
	}
	tag, v, ok := g.version()
	switch {
	case !ok:
		return 1
	case v == "":
		return g.entries(changie)
	}
	return g.notes(changie, tag, v)
}

// changes is what of changelog a pull request can be held to, which has no version and so no notes
// to want: CHANGELOG.md is what changie, the program after --, merges, and changie reads each
// unreleased change file. It is a step of its own, which reads no VERSION, so changelog keeps its
// red where a release of the root names no version.
func (g gate) changes(args []string) int {
	set := g.flags("changes")
	if set.Parse(args) != nil {
		return 2
	}
	changie, ok := g.program("changes", set)
	if !ok {
		return 2
	}
	if changie, ok = g.placed("changes", changie); !ok {
		return 1
	}
	if code := g.merged(changie); code != 0 {
		return code
	}
	g.stdout.printf("changes: %s is what changie merge writes\n", g.file("CHANGELOG.md"))
	return g.entries(changie)
}

// merged is red where CHANGELOG.md is not what changie merge writes, saying the first line where
// they differ.
func (g gate) merged(changie []string) int {
	merged, err := g.outputWithin(append(changie, "merge", "--dry-run")...)
	if err != nil {
		return g.code("changelog", err)
	}
	have, err := os.ReadFile(g.file("CHANGELOG.md"))
	if err != nil {
		g.stderr.printf("changelog: %v\n", err)
		return 1
	}
	if merged != string(have) {
		g.stdout.printf("%s%s is not what changie merge writes\n", firstDifference(merged, string(have)), g.file("CHANGELOG.md"))
		return 1
	}
	return 0
}

// version is the tag the checkout is on, or empty, and the version: VERSION, or that tag where
// VERSION is empty. It is false, saying why, where there is none, it is no tag such as v0.1.0, or
// it is not the checkout's tag. A tag and a version are read whole, as ordered/v0.1.0 with -C, and
// of this module alone. With -C and no version at all it is true and both are empty: a pull request
// releases nothing.
func (g gate) version() (tag, v string, ok bool) {
	// git describe fails, saying so, where the checkout is on no tag: that says only that there is none.
	var out strings.Builder
	describe := g.command(nil, "git", "describe", "--tags", "--exact-match", "--match", g.tagged("v*"))
	describe.Stdout, describe.Stderr = &out, io.Discard
	if describe.Run() == nil {
		tag = strings.TrimSpace(out.String())
	}
	v = g.getenv("VERSION")
	if v == "" {
		v = tag
	}
	switch {
	case v == "" && g.dir != "":
		return "", "", true
	case v == "":
		g.stdout.printf("the release wants VERSION, as VERSION=v0.1.0, where the checkout is on no tag\n")
	case !isVersion(strings.TrimPrefix(v, g.tagged(""))) || !strings.HasPrefix(v, g.tagged("")):
		g.stdout.printf("the version is %s, and wants a tag such as %s\n", v, g.tagged("v0.1.0"))
	case tag != "" && tag != v:
		g.stdout.printf("the checkout is tagged %s, and VERSION is %s\n", tag, v)
	default:
		return tag, v, true
	}
	return "", "", false
}

// tagged is name as a tag of the module the step reads: name at the root, and ordered/<name> with -C,
// as Go wants the tags of a module in a folder.
func (g gate) tagged(name string) string {
	if g.dir == "" {
		return name
	}
	return g.dir + "/" + name
}

// others is whether v is a version of the module the step does not read: ordered/v0.1.0 at the
// root, v0.1.0 with -C.
func (g gate) others(v string) bool {
	if g.dir != "" {
		return isVersion(v)
	}
	num, ok := strings.CutPrefix(v, ordered+"/")
	return ok && isVersion(num)
}

// file is name, slash-separated, in the folder of the module the step reads, from the tree's root.
func (g gate) file(name string) string { return path.Join(g.dir, name) }

// outputWithin is output, of a program started in the module's folder.
func (g gate) outputWithin(argv ...string) (string, error) {
	var out strings.Builder
	cmd := g.within(nil, argv...)
	cmd.Stdout = &out
	err := cmd.Run()
	return out.String(), err
}

// entries is red where changie cannot read the unreleased change files, through a batch of them as
// a version no release takes, which --dry-run writes nowhere.
func (g gate) entries(changie []string) int {
	files, err := filepath.Glob(filepath.Join(filepath.FromSlash(g.file(".changes")), "unreleased", "*.yaml"))
	if err != nil {
		return g.code("changelog", err)
	}
	if len(files) == 0 {
		g.stdout.printf("changelog: %s has no unreleased change file\n", g.file(".changes"))
		return 0
	}
	if _, err := g.outputWithin(append(changie, "batch", "v0.0.0", "--dry-run")...); err != nil {
		g.stderr.printf("changelog: changie cannot read the change files of %s, as it says above\n", g.file(".changes"))
		return g.code("changelog", err)
	}
	g.stdout.printf("changelog: changie reads the %d unreleased change files of %s\n", len(files), g.file(".changes"))
	return 0
}

// notes is green where v has its notes, .changes/<v>.md, or where the checkout is on no tag and
// changie batch would make notes of an entry, which it prints.
func (g gate) notes(changie []string, tag, v string) int {
	num := strings.TrimPrefix(v, g.tagged(""))
	notes := g.file(".changes/" + num + ".md")
	_, err := os.Stat(notes)
	switch {
	case err == nil:
		g.stdout.printf("the notes of %s: %s\n", v, notes)
		return 0
	case !errors.Is(err, fs.ErrNotExist):
		g.stderr.printf("changelog: %v\n", err)
		return 1
	case tag != "":
		g.stdout.printf("the tag %s has no entry, %s\n", tag, notes)
		return 1
	}
	batch, err := g.outputWithin(append(changie, "batch", num, "--dry-run")...)
	if err != nil {
		return g.code("changelog", err)
	}
	if !strings.Contains(batch, "\n- ") {
		g.stdout.printf("changie batch %s would make notes of no entry\n", v)
		return 1
	}
	g.stdout.printf("the notes changie batch %s would make:\n%s\n", v, strings.TrimRight(batch, "\n"))
	return 0
}

// isVersion is whether v is v and three numbers, dot-separated, each with no leading zero: the
// whole value, so a second line or a byte after the third number is not one.
func isVersion(v string) bool {
	rest, ok := strings.CutPrefix(v, "v")
	if !ok {
		return false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') || strings.Trim(p, "0123456789") != "" {
			return false
		}
	}
	return true
}

// firstDifference says where want, what changie merge writes, and have, CHANGELOG.md, first
// differ: the line's number and each side's line, or that one side ends first. A line is counted
// as strings.Lines counts it, so text that ends in a newline has no empty line after it.
func firstDifference(want, have string) string {
	w, h := slices.Collect(strings.Lines(want)), slices.Collect(strings.Lines(have))
	for i := range min(len(w), len(h)) {
		if w[i] == h[i] {
			continue
		}
		wl, hl := strings.TrimSuffix(w[i], "\n"), strings.TrimSuffix(h[i], "\n")
		if wl == hl {
			return "line " + strconv.Itoa(i+1) + ": the two differ by its newline at the end of the text\n"
		}
		return "line " + strconv.Itoa(i+1) + ":\n- changie merge: " + wl + "\n+ CHANGELOG.md:  " + hl + "\n"
	}
	return "changie merge writes " + strconv.Itoa(len(w)) + " lines, and CHANGELOG.md holds " + strconv.Itoa(len(h)) + "\n"
}
