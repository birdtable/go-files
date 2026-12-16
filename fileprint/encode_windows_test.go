//go:build windows

package fileprint

import (
	"bytes"
	"path/filepath"
	"testing"
)

// What it costs when this fails: a print taken on Windows, whose identity its encoding cannot hold
// and whose stat gives no change time, is read back from disk as one that stands, and a fact kept
// across processes is answered after a file was written in place with its size and time kept.
func TestOnWindowsEveryPrintIsWrittenAsMoved(t *testing.T) {
	t.Parallel()
	zero, _ := Print{}.MarshalBinary()
	p := Begin(filepath.Join(t.TempDir(), "not there")).Take()
	if !p.Settled() {
		t.Fatal("a print of a path not there is not settled")
	}
	b, err := p.MarshalBinary()
	if err != nil || !bytes.Equal(b, zero) {
		t.Fatalf("a settled print is written as %x, %v, and want the zero Print's %x", b, err, zero)
	}
	back, err := DecodePrint(b)
	if err != nil {
		t.Fatalf("DecodePrint: %v", err)
	}
	if _, moved := back.Moved(); !moved {
		t.Error("a print written on Windows reads back as one that has not moved")
	}
}
