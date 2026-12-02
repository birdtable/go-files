package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// ancestors is base and every folder above it, top first, as the walk spells them.
func ancestors(base string) []string {
	top := filepath.VolumeName(base) + string(filepath.Separator)
	got := []string{top}
	for i := len(top); i < len(base); i++ {
		if base[i] == filepath.Separator {
			got = append(got, base[:i])
		}
	}
	if base != top {
		got = append(got, base)
	}
	return got
}

// handedVia holds ResolveVia(path) to answer what Resolve answers and to hand out want, in order,
// each folder's info the same file as os.Stat's look at it.
func handedVia(t *testing.T, path string, want []string) {
	t.Helper()
	var got []string
	answer, err := confine.ResolveVia(path, func(name string, info fs.FileInfo) error {
		now, err := os.Stat(name)
		if err != nil || !os.SameFile(now, info) {
			t.Errorf("ResolveVia(%s) handed %s with info not the same file as os.Stat's look at it, %v", path, name, err)
		}
		got = append(got, name)
		return nil
	})
	resolved, rerr := confine.Resolve(path)
	if err != nil || rerr != nil || answer != resolved {
		t.Errorf("ResolveVia(%s) = %q, %v, want Resolve's answer %q, %v", path, answer, err, resolved, rerr)
	}
	if !slices.Equal(got, want) {
		t.Errorf("ResolveVia(%s) handed out\n\t%s\nwant\n\t%s", path, strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}

// hatchTree makes, in base, a tree repo holding sub1 and sub2, each with a names.txt, and a folder
// outside it holding far, with its own names.txt.
func hatchTree(t *testing.T, base string) {
	t.Helper()
	for _, d := range []string{"repo/sub1", "repo/sub2", "outside/far"} {
		if err := os.MkdirAll(at(base, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(base, filepath.FromSlash(d), "names.txt"), []byte(d), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// hatchRows holds ResolveVia to hatch's two cases in a tree hatchTree made in base, with in1 a link
// or junction outside/l1 into repo/sub1, in2 one outside/l2 into repo/sub2, and back one in
// repo/sub2 that leads out to outside/far: each folder the walk looks in is handed out once, in
// the order reached, the tree's own folder among them, and the answer only where it is a folder.
func hatchRows(t *testing.T, base, in1, in2, back string) {
	t.Helper()
	above := ancestors(base)
	handedVia(t, at(base, "outside", in1, "names.txt"),
		append(slices.Clone(above), at(base, "outside"), at(base, "repo"), at(base, "repo", "sub1")))
	handedVia(t, at(base, "outside", in1),
		append(slices.Clone(above), at(base, "outside"), at(base, "repo"), at(base, "repo", "sub1")))
	handedVia(t, at(base, "outside", in2, back, "names.txt"),
		append(slices.Clone(above), at(base, "outside"), at(base, "repo"), at(base, "repo", "sub2"), at(base, "outside", "far")))
	handedVia(t, at(base, "repo", "gone", "names.txt"), append(slices.Clone(above), at(base, "repo")))
}

// A link into a tree, and a link in the tree back out of it reached through a link outside, hand
// out the tree's folder they pass, each link's own folder and the folder each leads to, once each,
// in the order the walk reaches them: a folder reached again after a link restarts the walk at the
// top is not handed out again; a file or a missing answer is not handed out; a folder answer is.
//
// What it costs when this fails: a caller that judges the folders a path passes, to refuse one
// that passes through a tree another account or a commit can change, is never told of the tree's
// folder when the path is spelled from outside it, and takes outside/l2/back/names.txt, decided by
// a link inside the tree, as a path that never touched it.
func TestResolveViaHandsOutEachFolderTheWalkLooksIn(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	hatchTree(t, base)
	plantLink(t, at(base, "repo", "sub1"), at(base, "outside", "l1"))
	plantLink(t, at(base, "repo", "sub2"), at(base, "outside", "l2"))
	plantLink(t, raw("..", "..", "outside", "far"), at(base, "repo", "sub2", "back"))
	hatchRows(t, base, "l1", "l2", "back")
}

// A non-nil error from the callback ends the walk at that folder: ResolveVia answers it as it is,
// and hands out no folder past it.
//
// What it costs when this fails: a caller that refuses a folder is ignored, and the walk goes on
// looking through the folder it refused, or answers a path through it.
func TestResolveViaStopsAtTheCallbacksError(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	hatchTree(t, base)
	plantLink(t, at(base, "repo", "sub2"), at(base, "outside", "l2"))
	stop := errors.New("refused by the caller")
	var got []string
	answer, err := confine.ResolveVia(at(base, "outside", "l2", "names.txt"), func(name string, _ fs.FileInfo) error {
		got = append(got, name)
		if name == at(base, "repo") {
			return stop
		}
		return nil
	})
	if err != stop || answer != "" { //nolint:errorlint // the caller's error is answered as it is, not wrapped
		t.Errorf("ResolveVia with a callback that refuses repo = %q, %v, want no answer and the callback's error as it is", answer, err)
	}
	if want := append(ancestors(base), at(base, "outside"), at(base, "repo")); !slices.Equal(got, want) {
		t.Errorf("ResolveVia with a callback that refuses repo handed out\n\t%s\nwant it to stop there:\n\t%s", strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}
