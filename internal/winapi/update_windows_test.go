package winapi_test

import (
	"crypto/rand"
	"errors"
	"os"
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
// does before it asks for the token: the system answers ERROR_CANNOT_IMPERSONATE until the server
// has called a read on the pipe, whatever the client sent. It answers how many bytes it read; a
// client that sent nothing answers ERROR_NO_DATA, or ERROR_BROKEN_PIPE once it has closed, and 0.
func drain(server windows.Handle) (int, error) {
	var n uint32
	err := windows.ReadFile(server, make([]byte, 512), &n, nil)
	if errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		return 0, nil
	}
	return int(n), err
}

// update.JSON on Windows reads its file through an open that asks for identification alone, so
// where a link at the path leads to a named pipe, the pipe's server takes on the caller's token at
// SecurityIdentification: it may learn who the caller is and act as it in nothing. A pipe's server
// is made and a link to it planted at the path; JSON is called, and refuses the pipe with
// nowait.ErrNotRegular; and the server, which the read reached, calls a read on the pipe, as a
// server that means to act as the caller does, then takes on the token of the client that opened
// it and reads its level. The read sends the pipe nothing, and the token is the server's all the
// same. The control, run first, is os.Open of a link to a pipe of its own and its close, Go's
// open, which is nowait.Read's and was JSON's: it asks for no quality of service, so its server is
// to take on the caller's token at SecurityImpersonation, and the test is seen to tell the two
// apart. The row is here, in winapi's external tests, as clientLevel's ImpersonateNamedPipeClient
// is the one proc go-files acquires, which the lint excepts in this folder's client_windows_test.go
// alone, and winapi's own tests cannot import update.
//
// What it costs when this fails: a link a less-trusted account planted at the path of a program's
// state file sends JSON's read to that account's pipe, whose server, holding
// SeImpersonatePrivilege, acts as the program with every right its account holds.
func TestJSONThroughALinkToAPipeGivesItsServerIdentificationAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	link, server := pipeAtALink(t, dir, "control")
	f, err := os.Open(link)
	if err != nil {
		t.Fatalf("the control: os.Open of a link to a pipe: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if ok, err := reached(server); !ok {
		t.Fatalf("the control: os.Open of the link %s reached no pipe (%v), so this test cannot see a level", link, err)
	}
	if n, err := drain(server); err != nil {
		t.Fatalf("the control: the server's read: %d bytes, %v", n, err)
	}
	if level, err := winapi.ClientLevel(server); err != nil || level != windows.SecurityImpersonation {
		t.Fatalf("the control: os.Open, as nowait.Read opens, gave the pipe's server the caller's token at %s, %v, and want SecurityImpersonation, so this test cannot see the level",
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
		t.Fatalf("JSON's read reached no pipe through the link %s where os.Open's did (%v), so this test cannot see its level", link, err)
	}
	if n, err := drain(server); err != nil {
		t.Fatalf("the server's read of what JSON sent: %d bytes, %v", n, err)
	}
	if level, err := winapi.ClientLevel(server); err != nil || level != windows.SecurityIdentification {
		t.Errorf("JSON's read through a link to a pipe gave the pipe's server the caller's token at %s, %v, and want SecurityIdentification",
			winapi.Levels(level), err)
	}
}
