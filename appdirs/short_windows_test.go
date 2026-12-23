package appdirs

import (
	"path/filepath"
	"testing"
)

// On Windows ShortTemp is Temp's folder whatever the room is.
//
// What it costs when this fails: a program on Windows is refused a temp folder for a length that
// only its own socket's bind can judge, or gets another than Temp's.
func TestOnWindowsShortTempIsTempWhateverTheRoom(t *testing.T) {
	b := testDir(t)
	t.Setenv("TMP", b) // serial: the process environment, which os.TempDir reads
	want := filepath.Join(b, "app")
	for _, room := range []int{0, -1, 1 << 20} {
		if got, err := ShortTemp("app", room); err != nil || got != want {
			t.Errorf("ShortTemp with %d bytes of room = %q, %v, want %s", room, got, err, want)
		}
	}
	if got, err := Temp("app"); err != nil || got != want {
		t.Errorf("Temp = %q, %v, want %s, as ShortTemp", got, err, want)
	}
}
