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
// would before it asks for the token: the system lets a server take on no token from a client
// until it has read data that client wrote. It answers how many bytes it read; a pipe whose client
// sent nothing answers ERROR_NO_DATA, or ERROR_BROKEN_PIPE once the client has closed, and so 0.
func drain(server windows.Handle) (int, error) {
	var n uint32
	err := windows.ReadFile(server, make([]byte, 512), &n, nil)
	if errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		return 0, nil
	}
	return int(n), err
}

// update.JSON's read, through a link at its path to a named pipe, gives the pipe's server no token
// of the caller's at any level: it sends the pipe nothing, and the system lets a server take on no
// token from a client until it has read data that client wrote. A pipe's server is made and a
// link to it planted at the path; JSON is called, and refuses the pipe with nowait.ErrNotRegular;
// and the server, which the read reached, reads what was sent, as a server that means to act as
// the caller would, and asks for the token, which the system refuses with ERROR_CANNOT_IMPERSONATE.
// The control, run first, opens a link to a pipe of its own with no quality of service, as Go's
// open and nowait.Read's ask none, writes a byte, and its server, having read it, takes on the
// caller's token at SecurityImpersonation: the test is seen to read a level through a link, and a
// read that sent the pipe anything would show the level its open asked. What JSON's open asks,
// identification alone, holds by the lint's pipe-by-path row, as nothing it sends shows it here.
// The row is in winapi's external tests, as clientLevel's ImpersonateNamedPipeClient is the one
// proc go-files acquires, which the lint excepts in this folder's client_windows_test.go alone,
// and winapi's own tests cannot import update.
//
// What it costs when this fails: a link a less-trusted account planted at the path of a program's
// state file sends JSON's read to that account's pipe, whose server, holding
// SeImpersonatePrivilege, may act as the program with every right its account holds.
func TestJSONThroughALinkToAPipeGivesItsServerNoToken(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	link, server := pipeAtALink(t, dir, "control")
	l, err := windows.UTF16PtrFromString(link)
	if err != nil {
		t.Fatal(err)
	}
	client, err := windows.CreateFile(l, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatalf("the control: open the link %s to a pipe with no quality of service: %v", link, err)
	}
	defer windows.CloseHandle(client)
	var w uint32
	if err := windows.WriteFile(client, []byte{1}, &w, nil); err != nil {
		t.Fatalf("the control: the client's write: %v", err)
	}
	if n, err := drain(server); n != 1 || err != nil {
		t.Fatalf("the control: the server read %d bytes, %v, and want the one the client wrote", n, err)
	}
	if level, err := winapi.ClientLevel(server); err != nil || level != windows.SecurityImpersonation {
		t.Fatalf("the control: an open of a link to a pipe with no quality of service, the client having written a byte, gave the pipe's server the caller's token at %s, %v, and want SecurityImpersonation, so this test cannot see a level",
			winapi.Levels(level), err)
	}
	link, server = pipeAtALink(t, dir, "state.json")
	called := false
	wrote, err := update.JSON(t.Context(), link, func(*map[string]any) (bool, error) {
		called = true
		return true, nil
	})
	if wrote || called || !errors.Is(err, nowait.ErrNotRegular) {
		t.Errorf("JSON of a link to a pipe: wrote %v, change called %v, %v, and want nothing written, no call and nowait.ErrNotRegular", wrote, called, err)
	}
	if ok, err := reached(server); !ok {
		t.Fatalf("JSON's read reached no pipe through the link %s where the control's open did (%v), so this test shows nothing", link, err)
	}
	n, err := drain(server)
	if err != nil {
		t.Fatalf("the server's read of what JSON sent: %v", err)
	}
	if level, err := winapi.ClientLevel(server); !errors.Is(err, windows.ERROR_CANNOT_IMPERSONATE) {
		t.Errorf("JSON's read through a link to a pipe sent it %d bytes and gave its server the caller's token at %s, %v, and want no token, ERROR_CANNOT_IMPERSONATE",
			n, winapi.Levels(level), err)
	}
}
