package winapi_test

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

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
	return false, err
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
// which it then takes on the token of the client that opened it and has closed. An open that asks
// a quality of service leaves the server the level it asked for, though it sent the pipe nothing.
// One that asks none, as Go's own, leaves it no token once closed, and the system answers
// ERROR_CANNOT_IMPERSONATE (run 47835255980), so the level of an open of that kind is not seen
// here.
func levelAfter(t *testing.T, server windows.Handle, what string) (uint32, error) {
	t.Helper()
	if ok, err := reached(server); !ok {
		t.Fatalf("%s reached no pipe through its link (%v), so this test cannot see a level", what, err)
	}
	if n, err := drain(server); err != nil {
		t.Fatalf("the server's read after %s: %d bytes, %v", what, n, err)
	}
	return winapi.ClientLevel(server)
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
// own open, Read's before, asks none, so the system's default, impersonation, was what it asked,
// and once closed it leaves the server no token, on which this row is red. The row is here, in winapi's external tests, as
// clientLevel's ImpersonateNamedPipeClient is the one proc go-files acquires, which the lint
// excepts in this folder's client_windows_test.go alone.
//
// What it costs when this fails: a link a less-trusted account planted at a name a program reads
// sends Read's open to that account's pipe, whose server, holding SeImpersonatePrivilege, acts as
// the program with every right its account holds.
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
// What it costs when this fails: a link a less-trusted account planted at the path of a program's
// state file sends JSON's read to that account's pipe, whose server, holding
// SeImpersonatePrivilege, acts as the program with every right its account holds.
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
