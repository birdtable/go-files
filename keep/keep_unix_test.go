//go:build linux || darwin

package keep

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test reads a stat's owner from its *syscall.Stat_t and makes a pipe
	"testing"
	"time"

	"github.com/birdtable/go-files/fileprint"
	"github.com/birdtable/go-files/write"
	"github.com/birdtable/go-testkit"
)

// opened is a store in a new folder of the test's, and the folder.
func opened(t *testing.T) (*Store, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "keep")
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

// standing is a settled print of a path not there, which stands until a file is made at the path,
// and the path: a print of a file would wait out fileprint.Settle before it settled.
func standing(t *testing.T) (fileprint.Print, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "not there yet")
	p := fileprint.Begin(path).Take()
	if !p.Settled() {
		t.Fatal("a print of a path not there is not settled")
	}
	return p, path
}

// put keeps val at key held by p, and fails the test on an error.
func put(t *testing.T, s *Store, key, val string, p fileprint.Print) {
	t.Helper()
	if err := s.Put(key, []byte(val), p); err != nil {
		t.Fatalf("Put(%q): %v", key, err)
	}
}

// hit fails the test unless Get(key) is val.
func hit(t *testing.T, s *Store, key, val, when string) {
	t.Helper()
	if got, ok := s.Get(key); !ok || string(got) != val {
		t.Fatalf("%s: Get(%q) is %q %v, and want %q true", when, key, got, ok, val)
	}
}

// miss fails the test unless Get(key) is a miss.
func miss(t *testing.T, s *Store, key, when string) {
	t.Helper()
	if got, ok := s.Get(key); ok || got != nil {
		t.Errorf("%s: Get(%q) is %d bytes, %.40q, %v, and want a miss", when, key, len(got), got, ok)
	}
}

// What it costs when this fails: an answer is handed back after a file it was read from changed,
// or never kept at all.
func TestAnEntryIsAHitUntilItsPrintMoves(t *testing.T) {
	t.Parallel()
	s, _ := opened(t)
	miss(t, s, "k", "nothing put")
	p, path := standing(t)
	put(t, s, "k", "the answer", p)
	hit(t, s, "k", "the answer", "put, and nothing moved")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "a file made where the print found none")
}

// What it costs when this fails: an answer read from a file changed inside its clock's tick is
// kept, and a second change in that tick, with its size kept, is never seen.
func TestAPrintTakenWithinTheSettleWindowIsNeverKept(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	path := filepath.Join(t.TempDir(), "just written")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := fileprint.Begin(path).Take()
	if p.Settled() {
		t.Fatal("a print of a file written just now is settled")
	}
	if err := s.Put("k", []byte("v"), p); err != nil {
		t.Fatalf("Put with a print not settled is %v, and want nil", err)
	}
	miss(t, s, "k", "put with a print not settled")
	if names, _ := os.ReadDir(dir); len(names) != 0 {
		t.Errorf("Put with a print not settled left %d files in the folder", len(names))
	}
}

// foreign is fi with its owner another account's.
type foreign struct{ fs.FileInfo }

func (f foreign) Sys() any {
	st := *f.FileInfo.Sys().(*syscall.Stat_t)
	st.Uid++
	return &st
}

// What it costs when this fails: an entry another account wrote, or could have, is trusted, and its
// answer, which that account chose, is handed to this one.
func TestAnEntryOfAnotherAccountIsAMiss(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "keep")
	var other sync.Map // the names whose stat reads as another account's
	s, err := openWith(dir, func(name string, fi fs.FileInfo) fs.FileInfo {
		if _, ok := other.Load(name); ok {
			return foreign{fi}
		}
		return fi
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	p, _ := standing(t)
	put(t, s, "k", "v", p)
	hit(t, s, "k", "v", "this account's entry")
	other.Store(name("k"), true)
	miss(t, s, "k", "an entry of another account")
}

// What it costs when this fails: an entry its group or others could have written is trusted.
func TestAnEntryWithAGroupOrOtherBitOrAnotherModeIsAMiss(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	put(t, s, "k", "v", p)
	entry := filepath.Join(dir, name("k"))
	for _, mode := range []fs.FileMode{0o640, 0o620, 0o610, 0o604, 0o602, 0o601, 0o400, 0o700, 0o600 | fs.ModeSetuid} {
		if err := os.Chmod(entry, mode); err != nil {
			t.Fatal(err)
		}
		miss(t, s, "k", "an entry of mode "+mode.String())
	}
	if err := os.Chmod(entry, 0o600); err != nil {
		t.Fatal(err)
	}
	hit(t, s, "k", "v", "the entry put back to 0600")
}

// What it costs when this fails: a link at an entry's name is followed, to a file of another's or
// one outside the folder.
func TestALinkAtAnEntryIsAMiss(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	put(t, s, "k", "v", p)
	entry := filepath.Join(dir, name("k"))
	real := filepath.Join(dir, "real")
	if err := os.Rename(entry, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", entry); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "a link in the folder to the entry")
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Rename(real, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(entry); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, entry); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "a link out of the folder to the entry")
}

// What it costs when this fails: an entry with a second name, which another account may hold in a
// folder of its own and write through, is trusted.
func TestAnEntryWithASecondNameIsAMiss(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	put(t, s, "k", "v", p)
	second := filepath.Join(t.TempDir(), "second")
	if err := os.Link(filepath.Join(dir, name("k")), second); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "an entry with a second name")
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	hit(t, s, "k", "v", "the second name removed")
}

// writeEntry writes an entry's bytes at key's name as Put does, 0600 beneath the folder.
func writeEntry(t *testing.T, s *Store, key string, b []byte) {
	t.Helper()
	if err := write.FileIn(s.root, name(key), b, write.NoSync()); err != nil {
		t.Fatal(err)
	}
}

// What it costs when this fails: an entry of any size is read whole into memory, and Put writes one
// no Get will read.
func TestAnOversizedEntryIsAMissAndIsNeverWritten(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	print, _ := p.MarshalBinary()
	writeEntry(t, s, "k", encodeEntry("k", print, []byte("v")))
	hit(t, s, "k", "v", "an entry written as Put writes it")
	writeEntry(t, s, "k", encodeEntry("k", print, make([]byte, MaxEntry)))
	miss(t, s, "k", "an entry past MaxEntry")
	if err := s.Put("big", make([]byte, MaxEntry), p); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Put of an entry past MaxEntry is %v, and want ErrTooLarge", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, name("big"))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Put of an entry past MaxEntry left a file: %v", err)
	}
}

// What it costs when this fails: an entry cut short by a crash, or a killed writer's temp file, is
// read as an answer, and the temp files of killed writers fill the folder.
func TestATornEntryOrTempFileIsAMissAndAStaleTempIsSwept(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	put(t, s, "k", strings.Repeat("an answer long enough to be cut in its value ", 4), p)
	entry := filepath.Join(dir, name("k"))
	fi, err := os.Stat(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(entry, fi.Size()-sha256Size-3); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "an entry cut short")

	print, _ := p.MarshalBinary()
	whole := encodeEntry("t", print, []byte("v"))
	stale := filepath.Join(dir, "."+name("t")+".0123abcd.tmp")
	fresh := filepath.Join(dir, "."+name("t")+".4567cdef.tmp")
	other := filepath.Join(dir, "notes.txt")
	for _, f := range []string{stale, fresh, other} {
		if err := os.WriteFile(f, whole[:len(whole)/2], 0o600); err != nil {
			t.Fatal(err)
		}
	}
	miss(t, s, "t", "a key whose temp file alone is there")
	old := time.Now().Add(-2 * staleTemp)
	for _, f := range []string{stale, other} {
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}
	put(t, s, "another", "v", p)
	if _, err := os.Lstat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a temp file older than an hour is there after a Put: %v", err)
	}
	for _, f := range []string{fresh, other} {
		if _, err := os.Lstat(f); err != nil {
			t.Errorf("%s, which is no stale temp file of an entry, is gone after a Put: %v", filepath.Base(f), err)
		}
	}
}

const sha256Size = 32

// What it costs when this fails: an entry whose print cannot be read back, or was written by
// another go-files, is answered with nothing to say its files are as they were.
func TestAnEntryWhosePrintFailsToDecodeIsAMiss(t *testing.T) {
	t.Parallel()
	s, _ := opened(t)
	p, _ := standing(t)
	print, _ := p.MarshalBinary()
	writeEntry(t, s, "k", encodeEntry("k", print, []byte("v")))
	hit(t, s, "k", "v", "an entry with its print")
	for what, bad := range map[string][]byte{
		"no print":        nil,
		"bytes no print":  []byte("not a print"),
		"cut short":       print[:len(print)-1],
		"another version": append(append([]byte("fileprint\x00"), 2), print[len("fileprint\x00")+1:]...),
	} {
		writeEntry(t, s, "k", encodeEntry("k", bad, []byte("v")))
		miss(t, s, "k", "a print that is "+what)
	}
}

// What it costs when this fails: an entry is answered for a key whose name it holds but that is not
// its key, as two keys whose hashes clash would be.
func TestAnEntryHoldingAnotherKeyIsAMiss(t *testing.T) {
	t.Parallel()
	s, _ := opened(t)
	p, _ := standing(t)
	print, _ := p.MarshalBinary()
	writeEntry(t, s, "b", encodeEntry("a", print, []byte("a's answer")))
	miss(t, s, "b", "the entry at b's name holds a")
}

// What it costs when this fails: the folder grows by an entry for every key ever put.
func TestTheFolderHoldsAtMostItsBound(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	s.max = 3
	p, _ := standing(t)
	base := time.Now().Add(-time.Hour)
	for i := range 3 {
		k := "k" + strconv.Itoa(i)
		put(t, s, k, k, p)
		at := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(filepath.Join(dir, name(k)), at, at); err != nil {
			t.Fatal(err)
		}
	}
	put(t, s, "k3", "k3", p)
	miss(t, s, "k0", "the oldest entry, past the bound")
	for _, k := range []string{"k1", "k2", "k3"} {
		hit(t, s, k, k, "an entry within the bound")
	}
	put(t, s, "k3", "again", p)
	hit(t, s, "k1", "k1", "a key put again, which adds no entry")
	names, err := os.ReadDir(dir)
	if err != nil || len(names) != 3 {
		t.Errorf("the folder holds %d files, %v, and want 3", len(names), err)
	}
}

// What it costs when this fails: a folder another account can write, or one a link or a file stands
// at, is taken, and entries written there by another are trusted.
func TestOpenRefusesAFolderThatIsNotThisAccountsAlone(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	made := filepath.Join(base, "missing", "keep")
	s, err := Open(made)
	if err != nil {
		t.Fatalf("Open of a missing folder: %v", err)
	}
	s.Close()
	if fi, err := os.Lstat(made); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Errorf("Open made %v, %v, and want a folder of mode 0700", fi, err)
	}

	open := filepath.Join(base, "open")
	file := filepath.Join(base, "file")
	link := filepath.Join(base, "link")
	if err := os.Mkdir(open, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(made, link); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []fs.FileMode{0o750, 0o730, 0o710, 0o705, 0o703, 0o701} {
		if err := os.Chmod(open, mode); err != nil {
			t.Fatal(err)
		}
		if s, err := Open(open); !errors.Is(err, ErrNotTrusted) {
			t.Errorf("Open of a folder of mode %v is %v, %v, and want ErrNotTrusted", mode, s, err)
		}
	}
	for what, folder := range map[string]string{"a file": file, "a link to a folder of this account's": link} {
		if s, err := Open(folder); !errors.Is(err, ErrNotTrusted) {
			t.Errorf("Open of %s is %v, %v, and want ErrNotTrusted", what, s, err)
		}
	}
	if s, err := openWith(made, func(_ string, fi fs.FileInfo) fs.FileInfo { return foreign{fi} }); !errors.Is(err, ErrNotTrusted) {
		t.Errorf("Open of a folder of another account is %v, %v, and want ErrNotTrusted", s, err)
	}
}

// What it costs when this fails: a folder opened to its group or others after Open is still read
// and written, though another account may since have put an entry in it.
func TestAFolderOpenedToOthersAfterOpenKeepsNothing(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	put(t, s, "k", "v", p)
	if err := os.Chmod(dir, 0o770); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "the folder opened to its group")
	if err := s.Put("k2", []byte("v"), p); !errors.Is(err, ErrNotTrusted) {
		t.Errorf("Put in a folder opened to its group is %v, and want ErrNotTrusted", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	hit(t, s, "k", "v", "the folder put back to 0700")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "the store closed")
	if err := s.Put("k", []byte("v"), p); err == nil {
		t.Error("Put on a closed store is no error")
	}
}

// TestTheHelperRunsOnlyWhenRerun is testkit.HelperTest. A rerun is given a folder, a key, a value,
// a count, a path not there and a pipe of the parent's: it reads the pipe to its end, which comes
// when the parent has opened every writer's pipe and closed them, so both writers start at once;
// then it puts the value at the key that many times, each held by a print of the path, and logs
// each 50th as it goes, so a writer ended by its deadline shows how far it got. In a run go test
// started it does nothing.
func TestTheHelperRunsOnlyWhenRerun(t *testing.T) {
	t.Parallel()
	args, child := testkit.Helper()
	if !child {
		return
	}
	if len(args) != 6 {
		t.Fatalf("the rerun was given %q, and wants a folder, a key, a value, a count, a path and a pipe", args)
	}
	n, err := strconv.Atoi(args[3])
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	gate, err := os.Open(args[5])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(gate); err != nil {
		t.Fatal(err)
	}
	gate.Close()
	for i := range n {
		if err := s.Put(args[1], []byte(args[2]), fileprint.Begin(args[4]).Take()); err != nil {
			t.Fatal(err)
		}
		if done := i + 1; done%50 == 0 {
			t.Logf("%d of %d puts done", done, n)
		}
	}
}

// What it costs when this fails: two processes that keep one key at once leave an entry that mixes
// their answers, or a reader sees half of one.
func TestTwoProcessesWritingOneKeyEachReadIsOneOfTheirAnswers(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	_, path := standing(t)
	ctx, stop := context.WithTimeout(t.Context(), 2*time.Minute)
	defer stop()
	// Of one length, and unlike at each end, so an entry that mixed the two would parse but for its
	// sum, and read as neither.
	answers := []string{"first answer, by the first writer", "other answer, by the other writer"}
	pipes := make([]string, len(answers))
	var wg sync.WaitGroup
	for i, a := range answers {
		pipes[i] = filepath.Join(t.TempDir(), "gate")
		if err := syscall.Mkfifo(pipes[i], 0o600); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			// 200 puts each, a count of work: on a hosted Intel macOS runner, 2000 each, read all
			// the while by the loop below, ran past the deadline twice in three.
			code, out, err := testkit.Rerun(ctx, 1<<16, dir, "k", a, "200", path, pipes[i])
			if err != nil || code != 0 {
				t.Errorf("the writer of %q: code %d, %v; it printed:\n%s", a, code, err, out)
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	// Each open for writing waits for its writer to open the pipe for reading; once both are
	// open, closing them ends both reads at once.
	gate := make(chan error, 1)
	go func() {
		var ends []*os.File
		for _, p := range pipes {
			f, err := os.OpenFile(p, os.O_WRONLY, 0)
			if err != nil {
				gate <- err
				return
			}
			ends = append(ends, f)
		}
		for _, f := range ends {
			f.Close()
		}
		gate <- nil
	}()
	select {
	case err := <-gate:
		if err != nil {
			t.Fatal(err)
		}
	case <-done:
		t.Fatal("a writer ended before both were ready")
	}
	hits := 0
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		if got, ok := s.Get("k"); ok {
			hits++
			if string(got) != answers[0] && string(got) != answers[1] {
				t.Fatalf("a read while two processes write the key is %q, which neither wrote", got)
			}
		}
	}
	got, ok := s.Get("k")
	if !ok || (string(got) != answers[0] && string(got) != answers[1]) {
		t.Fatalf("once both writers are done, Get is %q %v, and want one of their answers", got, ok)
	}
	t.Logf("%d reads hit while the two wrote", hits)
}

// What it costs when this fails: a print kept by a process in one working folder holds a relative
// path, a process in another stats another file by it, and an answer read with no config.worktree
// in the first is handed back after one is made there.
func TestAnEntryKeptInOneWorkingFolderIsAMissInAnotherOnceItsFileMoves(t *testing.T) {
	s, _ := opened(t)
	a, b := t.TempDir(), t.TempDir()
	t.Chdir(a)
	p := fileprint.Begin("config.worktree").Take()
	if !p.Settled() {
		t.Fatal("a print of a path not there is not settled")
	}
	put(t, s, "k", "read with no config.worktree in a", p)
	t.Chdir(b)
	hit(t, s, "k", "read with no config.worktree in a", "asked after a chdir to b, with nothing made in a")
	if err := os.WriteFile(filepath.Join(a, "config.worktree"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	miss(t, s, "k", "config.worktree made in a, asked after a chdir to b")
}

// What it costs when this fails: a Put into a folder that holds files of another program's, named
// as entries are, counts and removes them as its own oldest entries.
func TestTheSweepRemovesOnlyFilesThatAreKeepsOwn(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	old := time.Now().Add(-2 * staleTemp)
	var theirs []string
	for i := range MaxEntries {
		theirs = append(theirs, filepath.Join(dir, name("theirs "+strconv.Itoa(i))))
	}
	theirs = append(theirs, filepath.Join(dir, "."+name("t")+".0123abcd.tmp"))
	for _, f := range theirs {
		if err := os.WriteFile(f, []byte("another program's"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}
	print, _ := p.MarshalBinary()
	elsewhere := filepath.Join(t.TempDir(), "an entry elsewhere")
	if err := os.WriteFile(elsewhere, encodeEntry("x", print, nil), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, name("a link"))
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	put(t, s, "k", "v", p)
	for _, f := range append(theirs, link) {
		if _, err := os.Lstat(f); err != nil {
			t.Errorf("%s, which is no file of keep's, is gone after a Put: %v", filepath.Base(f), err)
		}
	}
	hit(t, s, "k", "v", "put beside 1,024 files of another's")
}

// What it costs when this fails: a folder whose access list, its own or one it inherits from the
// folder above, lets another account add or change entries is trusted by its owner and mode alone,
// and that account's entries are answered.
func TestOpenRefusesAFolderThatCarriesOrInheritsAnAccessList(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	grant(t, parent, true)
	if s, err := Open(filepath.Join(parent, "keep")); !errors.Is(err, ErrNotTrusted) {
		t.Errorf("Open of a folder made beneath one whose list it inherits is %v, and want ErrNotTrusted", err)
		if s != nil {
			s.Close()
		}
	}
	own := filepath.Join(t.TempDir(), "keep")
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	grant(t, own, false)
	if s, err := Open(own); !errors.Is(err, ErrNotTrusted) {
		t.Errorf("Open of a folder of mode 0700 carrying an access list is %v, and want ErrNotTrusted", err)
		if s != nil {
			s.Close()
		}
	}
}

// What it costs when this fails: an entry, or the folder, given an access list after Open, through
// which another account may write it while its owner and mode read as before, is still read.
func TestAnEntryOrFolderGivenAnAccessListIsAMiss(t *testing.T) {
	t.Parallel()
	s, dir := opened(t)
	p, _ := standing(t)
	put(t, s, "k", "v", p)
	put(t, s, "k2", "v2", p)
	entry := filepath.Join(dir, name("k"))
	grant(t, entry, false)
	if fi, err := os.Lstat(entry); err != nil || fi.Mode() != 0o600 {
		t.Fatalf("the entry given a list reads as %v, %v, and want mode 0600 as before", fi, err)
	}
	miss(t, s, "k", "an entry carrying an access list")
	hit(t, s, "k2", "v2", "an entry beside one carrying a list")
	grant(t, dir, false)
	miss(t, s, "k2", "the folder carrying an access list")
	if err := s.Put("k3", []byte("v3"), p); !errors.Is(err, ErrNotTrusted) {
		t.Errorf("Put into a folder carrying an access list is %v, and want ErrNotTrusted", err)
	}
}
