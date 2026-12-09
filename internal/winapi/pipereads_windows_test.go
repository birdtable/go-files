package winapi_test

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: go-files is a platform library and internal/winapi its folder for x/sys (layer-winapi); the preset has no place for a platform library yet

	"github.com/birdtable/go-files/internal/winapi"
	"github.com/birdtable/go-files/nowait"
	"github.com/birdtable/go-files/update"
)

// pipeAtALink makes the first instance of a new named pipe, its connect never waiting, and at at
// in dir a symbolic link to it, \\.\pipe\<name>, made by CreateSymbolicLink, as os.Symlink would
// open the pipe to choose the link's kind. Making one needs the right to make links, which CI
// holds as an administrator. It answers the link's path and the server's handle, closed when t
// ends.
func pipeAtALink(t *testing.T, dir, at string) (link string, server windows.Handle) {
	t.Helper()
	pipe := `\\.\pipe\go-files-test-` + rand.Text()
	p, err := windows.UTF16PtrFromString(pipe)
	if err != nil {
		t.Fatal(err)
	}
	server, err = windows.CreateNamedPipe(p, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_NOWAIT, 1, 512, 512, 0, nil)
	if err != nil {
		t.Fatalf("make the pipe %s: %v", pipe, err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(server) })
	link = filepath.Join(dir, at)
	l, err := windows.UTF16PtrFromString(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.CreateSymbolicLink(l, p, 0); err != nil {
		t.Fatalf("make the link %s to %s (CI holds the right as an administrator): %v", link, pipe, err)
	}
	return link, server
}

// reached answers whether a client opened server's pipe. ConnectNamedPipe, which never waits on a
// PIPE_NOWAIT pipe, answers ERROR_PIPE_LISTENING where none has, ERROR_PIPE_CONNECTED where one
// holds it, and ERROR_NO_DATA where one opened it and has closed it.
func reached(server windows.Handle) (bool, error) {
	err := windows.ConnectNamedPipe(server, nil)
	switch {
	case err == nil, errors.Is(err, windows.ERROR_PIPE_CONNECTED), errors.Is(err, windows.ERROR_NO_DATA):
		return true, nil
	case errors.Is(err, windows.ERROR_PIPE_LISTENING):
		return false, nil
	}
	return false, fmt.Errorf("ConnectNamedPipe: %w", err)
}

// drain has server read what its client sent, as a pipe's server that means to act as the caller
// does before it asks for the token. It answers how many bytes it read; a
// client that sent nothing answers ERROR_NO_DATA, or ERROR_BROKEN_PIPE once it has closed, and 0.
func drain(server windows.Handle) (int, error) {
	var n uint32
	err := windows.ReadFile(server, make([]byte, 512), &n, nil)
	if errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		return 0, nil
	}
	return int(n), err
}

// levelAfter has server, whose pipe the call named by what was to reach through a link, call a
// read on the pipe, as a server that means to act as the caller does, and answers the level at
// which it then takes on the token of the client that opened it, held or closed. An open that asks
// a quality of service leaves the server the level it asked for, though it sent the pipe nothing.
// One that asks none, as Go's own, and writes nothing leaves it no token, held or closed, and
// the system answers ERROR_CANNOT_IMPERSONATE (run 47835255980, and
// TestGosOpenOfALinkToAPipeHeldGivesItsServerNoToken).
func levelAfter(t *testing.T, server windows.Handle, what string) (uint32, error) {
	t.Helper()
	if ok, err := reached(server); !ok {
		t.Fatalf("%s reached no pipe through its link (%v), so this test cannot see a level", what, err)
	}
	if n, err := drain(server); err != nil {
		t.Fatalf("the server's read after %s: %d bytes, %v", what, n, err)
	}
	level, err := winapi.ClientLevel(server)
	if err != nil {
		return 0, fmt.Errorf("the server's level after %s: %w", what, err)
	}
	return level, nil
}

// control opens a link in dir to a pipe of its own, read-only, by CreateFile asking for
// impersonation, SECURITY_SQOS_PRESENT with SECURITY_IMPERSONATION, the level the system gives an
// open that asks none, and closes it, and wants the pipe's server, once it has called a read, to
// take on the caller's token at SecurityImpersonation: a row is seen to read the level an open asked
// through a link once the open has closed, and to tell it from identification.
func control(t *testing.T, dir string) {
	t.Helper()
	link, server := pipeAtALink(t, dir, "control")
	p, err := windows.UTF16PtrFromString(link)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING,
		windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IMPERSONATION, 0)
	if err != nil {
		t.Fatalf("the control: CreateFile of a link to a pipe, asking for impersonation: %v", err)
	}
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	if level, err := levelAfter(t, server, "the control's CreateFile"); err != nil || level != windows.SecurityImpersonation {
		t.Fatalf("the control: CreateFile asking for impersonation gave the pipe's server the caller's token at %s, %v, and want SecurityImpersonation, so this test cannot see the level",
			winapi.Levels(level), err)
	}
}

// nowait.Read on Windows opens its file by an open that asks for identification alone, so where a
// link at the name leads to a named pipe, the pipe's server takes on the caller's token at
// SecurityIdentification: it may learn who the caller is and act as it in nothing. A pipe's server
// is made and a link to it planted; Read is called, and refuses the pipe with ErrNotRegular; and
// the server, which the read reached, calls a read and reads the level of the caller's token,
// against the control. It wants SecurityIdentification itself, the level Read's open asks: Go's
// own open, Read's before, asks none, and writing nothing it leaves a pipe of this host no token,
// on which this row is red. The row is here, in winapi's external tests, as
// clientLevel's ImpersonateNamedPipeClient is the one proc go-files acquires, which the lint
// excepts in this folder's client_windows_test.go alone.
//
// What it costs when this fails: Read's open asks a pipe's server more than identification, so a
// link a less-trusted account planted at a name a program reads sends the open to that account's
// pipe, whose server, holding SeImpersonatePrivilege, may act as the program with every right its
// account holds.
func TestReadThroughALinkToAPipeGivesItsServerIdentificationAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	control(t, dir)
	link, server := pipeAtALink(t, dir, "name")
	if b, err := nowait.Read(link, 1<<20); len(b) != 0 || !errors.Is(err, nowait.ErrNotRegular) {
		t.Errorf("Read of a link to a pipe: %d bytes, %v, and want none and nowait.ErrNotRegular", len(b), err)
	}
	if level, err := levelAfter(t, server, "Read"); err != nil || level != windows.SecurityIdentification {
		t.Errorf("Read through a link to a pipe gave the pipe's server the caller's token at %s, %v, and want SecurityIdentification, the level its open asks",
			winapi.Levels(level), err)
	}
}

// update.JSON reads its file by nowait.Read, so where a link at the path leads to a named pipe,
// the pipe's server takes on the caller's token at SecurityIdentification, as
// TestReadThroughALinkToAPipeGivesItsServerIdentificationAlone shows for Read: JSON is called,
// refuses the pipe with nowait.ErrNotRegular, calls no change and writes nothing, and the server
// reads the level, against the control.
//
// What it costs when this fails: JSON's read asks a pipe's server more than identification, so a
// link a less-trusted account planted at the path of a program's state file sends the read to that
// account's pipe, whose server, holding SeImpersonatePrivilege, may act as the program with every
// right its account holds.
func TestJSONThroughALinkToAPipeGivesItsServerIdentificationAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	control(t, dir)
	link, server := pipeAtALink(t, dir, "state.json")
	called := false
	wrote, err := update.JSON(t.Context(), link, func(*map[string]any) (bool, error) {
		called = true
		return true, nil
	})
	if wrote || called || !errors.Is(err, nowait.ErrNotRegular) {
		t.Errorf("JSON of a link to a pipe: wrote %v, change called %v, %v, and want nothing written, no call and nowait.ErrNotRegular", wrote, called, err)
	}
	if level, err := levelAfter(t, server, "JSON"); err != nil || level != windows.SecurityIdentification {
		t.Errorf("JSON's read through a link to a pipe gave the pipe's server the caller's token at %s, %v, and want SecurityIdentification, the level its open asks",
			winapi.Levels(level), err)
	}
}

// Go's own open, nowait.Open's, which was Read's in v0.25.1, asks for no quality of service and,
// read-only, writes nothing, so a pipe of this host it reaches through a link gives its server no
// token of the caller's while the open is held, as once it has closed: the server, which the open
// reached, calls a read, which answers nothing on its pipe that never waits, and asks for the
// caller's token while the open is still held, and the system answers ERROR_CANNOT_IMPERSONATE. It
// is a control of what the old open gave a pipe of this host, by which the notes tell it; over a
// host's pipes share the same open gave impersonation at the open, as the os.Open row of
// TestALinkToTheLoopbackPipesShareGivesItsServerIdentificationAlone shows.
//
// What it costs when this fails: the notes say v0.25.1's Read gave a pipe of this host no token of
// the caller's, where its server took one on.
func TestGosOpenOfALinkToAPipeHeldGivesItsServerNoToken(t *testing.T) {
	t.Parallel()
	link, server := pipeAtALink(t, t.TempDir(), "name")
	f, err := nowait.Open(link, os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("nowait.Open of a link to a pipe: %v", err)
	}
	defer f.Close()
	level, err := levelAfter(t, server, "nowait.Open, held")
	t.Logf("native: the server of a pipe nowait.Open reached through a link, the open held, took on the caller's token at %s, %v", winapi.Levels(level), err)
	if !errors.Is(err, windows.ERROR_CANNOT_IMPERSONATE) {
		t.Errorf("nowait.Open of a link to a pipe, held, gave the pipe's server the caller's token at %s, %v, and want none, ERROR_CANNOT_IMPERSONATE", winapi.Levels(level), err)
	}
}
