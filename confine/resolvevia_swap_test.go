package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// handedFolder is one folder ResolveVia handed out: its name and its info.
type handedFolder struct {
	name string
	info fs.FileInfo
}

// gateTree makes, in base, gate/x a folder holding go, a link to far, and far a folder holding
// names.txt, and answers the path gate/x/go/names.txt.
func gateTree(t *testing.T, base string) string {
	t.Helper()
	for _, d := range []string{at(base, "gate", "x"), at(base, "far")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(at(base, "far", "names.txt"), []byte("far"), 0o644); err != nil {
		t.Fatal(err)
	}
	plantLink(t, at(base, "far"), at(base, "gate", "x", "go"))
	return at(base, "gate", "x", "go", "names.txt")
}

// folderSwap changes the folder x into a link to decoy, keeping x itself beside it as held, and puts
// it back, once each.
type folderSwap struct {
	t                *testing.T
	x, held, decoy   string
	swapped, putBack bool
}

func (s *folderSwap) swap() {
	if s.swapped {
		return
	}
	s.swapped = true
	if err := os.Rename(s.x, s.held); err != nil {
		s.t.Fatal(err)
	}
	plantLink(s.t, s.decoy, s.x)
}

func (s *folderSwap) back() {
	if !s.swapped || s.putBack {
		return
	}
	s.putBack = true
	if err := os.Remove(s.x); err != nil {
		s.t.Fatal(err)
	}
	if err := os.Rename(s.held, s.x); err != nil {
		s.t.Fatal(err)
	}
}

// decoyRow walks gateTree's path with ResolveVia, gate/x made a link to decoy as it is handed out
// and put back as the walk looks at go, and holds the answer: where it comes back with no error,
// gate/x, whose link go decided it, was handed out by its name with its own info, never decoy's.
func decoyRow(t *testing.T, base, decoy string) {
	t.Helper()
	path := gateTree(t, base)
	x := at(base, "gate", "x")
	s := &folderSwap{t: t, x: x, held: at(base, "gate", "x.held"), decoy: decoy}
	var handed []handedFolder
	answer, err := confine.ResolveViaSwapped(path, func(name string, info fs.FileInfo) error {
		handed = append(handed, handedFolder{name, info})
		return nil
	}, func(step, name string) {
		switch {
		case step == "hand" && name == x:
			s.swap()
		case step == "look" && name == at(x, "go"):
			s.back()
		}
	})
	if !s.swapped || !s.putBack {
		t.Fatalf("ResolveVia(%s) never handed out %s and then looked at go in it, so the swap never ran: swapped %v, put back %v", path, x, s.swapped, s.putBack)
	}
	if err != nil {
		if !errors.Is(err, confine.ErrChanged) {
			t.Errorf("ResolveVia(%s) with %s swapped for a link to %s = %v, want an answer or ErrChanged", path, x, decoy, err)
		}
		return
	}
	now, serr := os.Stat(x)
	if serr != nil {
		t.Fatal(serr)
	}
	if !slices.ContainsFunc(handed, func(h handedFolder) bool { return h.name == x && os.SameFile(h.info, now) }) {
		t.Errorf("the walk looked in %s, whose link go decided the answer %s, answered with no error, and never handed that folder out", x, answer)
	}
	if slices.ContainsFunc(handed, func(h handedFolder) bool { return h.name == x && !os.SameFile(h.info, now) }) {
		t.Errorf("ResolveVia(%s) handed out %s with the info of another folder, %s's", path, x, decoy)
	}
}

// A folder of the path that is a link to a folder already handed out as the walk hands it out, and
// a folder again as the walk looks in it, is handed out all the same, as the folder the walk looked
// in, or the path is refused as changed. Here the decoy is the temp folder above it.
//
// What it costs when this fails: ResolveVia answers a path decided by a link in gate/x with no
// error, and its caller, judging each folder handed out, is never told of gate/x at all, so a
// folder another account may change decides the path unseen.
func TestResolveViaHandsOutTheFolderItLookedInNotADecoyHandedOutBefore(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	decoyRow(t, base, base)
}

// A folder of the path that is a link to a folder not yet handed out as the walk hands it out, and
// a folder again as the walk looks in it, is handed out all the same, with its own info and not the
// decoy's, or the path is refused as changed.
//
// What it costs when this fails: the caller is handed gate/x with the info of a folder it trusts,
// judges that one, and takes a path decided by a link in gate/x, which it would have refused.
func TestResolveViaHandsOutTheFolderItLookedInNotADecoyNotYetHandedOut(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	decoy := at(base, "decoy")
	if err := os.Mkdir(decoy, 0o755); err != nil {
		t.Fatal(err)
	}
	decoyRow(t, base, decoy)
}

// A folder of the path renamed away as the walk hands it out is refused as changed, matching
// ErrChanged, and not answered as a name not there.
//
// What it costs when this fails: a caller that reads fs.ErrNotExist from ResolveVia as "nothing is
// there" is told that of a path whose names all exist.
func TestResolveViaRefusesAFolderGoneAsItIsHandedOutAsChanged(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	a := at(base, "a")
	if err := os.Mkdir(a, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at(a, "f"), []byte("f"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := false
	_, err := confine.ResolveViaSwapped(at(a, "f"), func(string, fs.FileInfo) error { return nil }, func(step, name string) {
		if step == "hand" && name == a && !gone {
			gone = true
			if err := os.Rename(a, at(base, "b")); err != nil {
				t.Fatal(err)
			}
		}
	})
	switch {
	case !gone:
		t.Fatalf("ResolveVia never handed out %s, so it was never renamed", a)
	case !errors.Is(err, confine.ErrChanged):
		t.Errorf("ResolveVia of %s, renamed away as it was handed out: %v, want ErrChanged", at(a, "f"), err)
	}
}

// Resolve still looks at each name by its spelling: gate/x made a link to a decoy as its walk looks
// at go, and left so, leads its walk into the decoy, whose own go leads to decoyfar, and the
// system's look at the path agrees. ResolveVia, given the same swap, looks at go in the folder it
// went into, and the system's look by name, which goes through the decoy, finds another file, so it
// refuses the path as changed.
//
// What it costs when this fails: either Resolve's answers changed in this pull request, which the
// ruling keeps out of it, or ResolveVia's walk looks by name again and answers the decoy's path.
func TestResolveStillLooksByNameWhereResolveViaLooksInTheFolderItHolds(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	path := gateTree(t, base)
	for _, d := range []string{at(base, "decoy"), at(base, "decoyfar")} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(at(base, "decoyfar", "names.txt"), []byte("decoyfar"), 0o644); err != nil {
		t.Fatal(err)
	}
	plantLink(t, at(base, "decoyfar"), at(base, "decoy", "go"))
	x := at(base, "gate", "x")
	byName := &folderSwap{t: t, x: x, held: at(base, "gate", "x.held"), decoy: at(base, "decoy")}
	got, err := confine.ResolveLooking(path, func(name string) {
		if name == at(x, "go") {
			byName.swap()
		}
	})
	if want := at(base, "decoyfar", "names.txt"); err != nil || got != want {
		t.Errorf("Resolve(%s) with gate/x swapped for a link to decoy as it looks at go = %q, %v, want %q, decided by name through the decoy", path, got, err, want)
	}
	byName.back()
	held := &folderSwap{t: t, x: x, held: at(base, "gate", "x.held"), decoy: at(base, "decoy")}
	got, err = confine.ResolveViaSwapped(path, func(string, fs.FileInfo) error { return nil }, func(step, name string) {
		if step == "look" && name == at(x, "go") {
			held.swap()
		}
	})
	if !errors.Is(err, confine.ErrChanged) {
		t.Errorf("ResolveVia(%s) with gate/x swapped for a link to decoy as it looks at go = %q, %v, want ErrChanged: its walk looked in the folder it held, and the system's look by name went through the decoy", path, got, err)
	}
}

// A folder renamed away between the walk's look at it and the walk going into it is refused as
// changed: where the walk opens it from the folder above, it is gone, and where it went in from its
// look's own handle, the system's look by name at the end finds nothing.
//
// What it costs when this fails: ResolveVia reads the names of a folder that is no longer where the
// answer says, and answers a path its caller cannot open.
func TestResolveViaRefusesAFolderGoneAsItGoesInAsChanged(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	a := at(base, "a")
	if err := os.Mkdir(a, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at(a, "f"), []byte("f"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := false
	_, err := confine.ResolveViaSwapped(at(a, "f"), func(string, fs.FileInfo) error { return nil }, func(step, name string) {
		if step == "enter" && name == a && !gone {
			gone = true
			if err := os.Rename(a, at(base, "b")); err != nil {
				t.Fatal(err)
			}
		}
	})
	switch {
	case !gone:
		t.Fatalf("ResolveVia never went into %s, so it was never renamed", a)
	case !errors.Is(err, confine.ErrChanged):
		t.Errorf("ResolveVia of %s, renamed away as the walk went into it: %v, want ErrChanged", at(a, "f"), err)
	}
}

// TestResolveViaRefusesAFolderSwappedForALinkAsItGoesInAsChanged swaps gate/x for a link to an
// empty folder as the walk goes into it, and leaves it so. On Linux and macOS the walk's open of x
// refuses the link; on Windows the walk goes in by the look's own handle, and the system's look at
// the end, through the link, finds nothing there. Each is ErrChanged.
func TestResolveViaRefusesAFolderSwappedForALinkAsItGoesInAsChanged(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	path := gateTree(t, base)
	decoy := at(base, "decoy")
	if err := os.Mkdir(decoy, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &folderSwap{t: t, x: at(base, "gate", "x"), held: at(base, "gate", "held"), decoy: decoy}
	_, err := confine.ResolveViaSwapped(path, func(string, fs.FileInfo) error { return nil }, func(step, name string) {
		if step == "enter" && name == s.x {
			s.swap()
		}
	})
	switch {
	case !s.swapped:
		t.Fatalf("ResolveVia never went into %s, so it was never swapped", s.x)
	case !errors.Is(err, confine.ErrChanged):
		t.Errorf("ResolveVia of %s, %s swapped for a link as the walk went into it: %v, want ErrChanged", path, s.x, err)
	}
}
