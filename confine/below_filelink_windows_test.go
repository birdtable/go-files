package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// lateFolderLink makes a link at link to target before anything is at target, so Windows makes a
// file link, and then a folder at target, which the system does not follow a file link to.
func lateFolderLink(t *testing.T, target, link string) {
	t.Helper()
	plantLink(t, target, link)
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(link); err == nil {
		t.Fatalf("the system follows %s, a file link to a folder, so this test shows nothing", link)
	}
}

// belows are Below and the Below of CopyTree, which judges every link on the way too.
func belows() map[string]func(folder, path string) (string, error) {
	return map[string]func(folder, path string) (string, error){
		"Below": confine.Below,
		"belowEveryHop": func(folder, path string) (string, error) {
			return confine.BelowEveryHopSwapped(folder, path, func(string, string) {})
		},
	}
}

// A file link to what is now a folder, which the system cannot follow, is refused by Below, and by
// CopyTree's own, as outside the folder where it leads out of it, with the system's error beside
// that, and with the system's own error alone where it leads to a folder inside.
//
// What it costs when this fails: a link out of the tree is refused with the system's error alone,
// and the caller looks for a right it lacks and not at the link.
func TestOnWindowsBelowSaysAFileLinkToAFolderOutsideIsOutside(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	tree(t, base)
	in := at(base, "tree")
	lateFolderLink(t, at(base, "out", "late"), at(in, "leaves"))
	lateFolderLink(t, at(in, "late"), at(in, "stays"))

	for name, below := range belows() {
		got, err := below(in, at(in, "leaves"))
		t.Logf("%s of a file link to a folder outside: %v", name, err)
		if got != "" || !errors.Is(err, confine.ErrOutside) || !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s(tree, tree/leaves), a file link to a folder outside, = %q, %v, want a refusal matching ErrOutside and the system's fs.ErrPermission", name, got, err)
		}

		got, err = below(in, at(in, "stays"))
		t.Logf("%s of a file link to a folder inside: %v", name, err)
		if got != "" || !errors.Is(err, fs.ErrPermission) || errors.Is(err, confine.ErrOutside) {
			t.Errorf("%s(tree, tree/stays), a file link to a folder inside, = %q, %v, want the system's fs.ErrPermission, not matching ErrOutside", name, got, err)
		}
	}
}

// A name that is not there below such a link is refused as outside where the link leads out. Where
// it leads to a folder inside, the name there is answered if the system's look finds nothing too,
// and refused with ErrChanged, which matches ErrOutside, if that look fails otherwise.
//
// What it costs when this fails: a name to be made outside the tree is answered as one in it, or
// its refusal does not say the path leads out.
func TestOnWindowsBelowSaysAMissingNameBelowAFileLinkOutsideIsOutside(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	tree(t, base)
	in := at(base, "tree")
	lateFolderLink(t, at(base, "out", "late"), at(in, "leaves"))
	lateFolderLink(t, at(in, "late"), at(in, "stays"))

	for name, below := range belows() {
		got, err := below(in, at(in, "leaves", "gone"))
		t.Logf("%s of a missing name below a file link to a folder outside: %v", name, err)
		if got != "" || !errors.Is(err, confine.ErrOutside) {
			t.Errorf("%s(tree, tree/leaves/gone), below a file link to a folder outside, = %q, %v, want a refusal matching ErrOutside", name, got, err)
		}

		got, err = below(in, at(in, "stays", "gone"))
		t.Logf("%s of a missing name below a file link to a folder inside: %q, %v", name, got, err)
		if (err != nil || got != at("late", "gone")) && !errors.Is(err, confine.ErrChanged) {
			t.Errorf("%s(tree, tree/stays/gone), below a file link to a folder inside, = %q, %v, want late's gone or a refusal matching ErrChanged", name, got, err)
		}
	}
}
