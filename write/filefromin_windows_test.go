package write

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// On Windows FileFromIn replaces as FileIn does, a stream of more than one buffer in place of
// bytes: a file put at the temp name after the last check is never renamed over the name, as the
// rename goes by the handle held on the file written, and an old file a reader holds for a moment
// is replaced once the reader lets go, the reader's handle still reading the old bytes. Each row
// runs for FileIn and for FileFromIn, and both must answer the same.
//
// What it costs when this fails: a cache file replaced from a stream on Windows is renamed by its
// temp name, so an account that can write the cache folder puts its own file at that name and the
// write puts it in place of the old one, or a reader's moment of holding fails the write that
// FileIn would have made.
func TestFileFromInReplacesOnWindowsAsFileInDoes(t *testing.T) {
	t.Parallel()
	const n = 100<<10 + 3
	writes := map[string]func(root *os.Root, opts ...Option) error{
		"FileIn": func(root *os.Root, opts ...Option) error {
			return FileIn(root, "app.toml", pattern(n), opts...)
		},
		"FileFromIn": func(root *os.Root, opts ...Option) error {
			return FileFromIn(root, "app.toml", &chunked{n: n, size: 4093}, opts...)
		},
	}
	for in, write := range writes {
		t.Run(in+" a file put at the temp name after the last check", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "app.toml")
			put0(t, path, "old")
			swapped := false
			var put error // a name the write's handle still holds may refuse the put
			step := stepWith(func(at string) {
				if at != "written" || swapped {
					return // "written" is past the last check and before the rename
				}
				swapped = true
				temps, err := filepath.Glob(filepath.Join(dir, ".app.toml.*.tmp"))
				if err != nil || len(temps) != 1 {
					t.Errorf("the temp file is at %v (%v), and want one", temps, err)
					return
				}
				if err := os.Rename(temps[0], filepath.Join(dir, "moved")); err != nil {
					t.Errorf("move the temp file away: %v", err)
				}
				put = os.WriteFile(temps[0], []byte("theirs"), 0o600)
			})
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			err = errors.Join(write(root, step), root.Close())
			if !swapped {
				t.Fatalf("%s never reached the written step", in)
			}
			b, rerr := os.ReadFile(path)
			t.Logf("%s: the put at the temp name: %v; the write: %v; the name holds %d bytes (%v)", in, put, err, len(b), rerr)
			switch {
			case rerr != nil || string(b) == "theirs":
				t.Errorf("%s with another file put at the temp name after the last check: the name holds %q (%v), and want the file written, never that file", in, b, rerr)
			case err != nil:
				t.Errorf("%s: %v, and want the file written, renamed by the handle held on it", in, err)
			case string(b) != string(pattern(n)):
				t.Errorf("%s: the name holds %d bytes, and want the %d written", in, len(b), n)
			}
			if put == nil {
				temps, _ := filepath.Glob(filepath.Join(dir, ".app.toml.*.tmp"))
				for _, tmp := range temps { // the other account's file, which the write leaves where it put it
					holds(t, tmp, "theirs")
					if err := os.Remove(tmp); err != nil {
						t.Error(err)
					}
				}
			}
			alone(t, dir, "app.toml")
		})
		t.Run(in+" an old file a reader holds for a moment", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "app.toml")
			put0(t, path, "old")
			read := make(chan string, 1)
			held := false
			step := stepWith(func(at string) {
				if at != "written" || held {
					return
				}
				f, err := os.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				held = true
				time.AfterFunc(20*time.Millisecond, func() {
					b, err := io.ReadAll(f)
					_ = f.Close()
					if err != nil {
						b = []byte(err.Error())
					}
					read <- string(b)
				})
			})
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			err = errors.Join(write(root, step), root.Close())
			if !held {
				t.Fatal("the old file was never held")
			}
			if err != nil {
				t.Fatalf("%s over an old file a reader held for a moment: %v, and want it replaced once let go", in, err)
			}
			if got := <-read; got != "old" {
				t.Errorf("%s: the reader's handle read %q, and want the old bytes", in, got)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != string(pattern(n)) {
				t.Errorf("%s: the name holds %d bytes (%v), and want the %d written", in, len(b), err, n)
			}
			alone(t, dir, "app.toml")
		})
	}
}
