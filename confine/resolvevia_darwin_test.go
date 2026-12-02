package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// TestResolveViaRefusesAnAnswerFolderItMayNotSearchWhereResolveAnswersIt holds a/b, a folder this
// account may not search, as the answer: Resolve, which only looks at it, answers it, and ResolveVia,
// whose open of it with O_SEARCH needs the right to search it, is refused with the system's error.
func TestResolveViaRefusesAnAnswerFolderItMayNotSearchWhereResolveAnswersIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may search any folder")
	}
	t.Parallel()
	b := at(resolvedTemp(t), "a", "b")
	if err := os.MkdirAll(b, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(b, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(b, 0o755) })
	if got, err := confine.Resolve(b); err != nil || got != b {
		t.Fatalf("Resolve of %s, a folder this account may not search = %q, %v, want its own name", b, got, err)
	}
	got, err := confine.ResolveVia(b, func(string, fs.FileInfo) error { return nil })
	if !errors.Is(err, fs.ErrPermission) || got != "" {
		t.Errorf("ResolveVia of %s, a folder this account may not search = %q, %v, want a refusal matching fs.ErrPermission", b, got, err)
	}
}
