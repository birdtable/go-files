package filestest_test

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/filestest"
)

// listeningPipe makes the first instance of a new named pipe whose ConnectNamedPipe never waits,
// and answers its name below \\.\pipe\ and a check that its server has seen no client.
func listeningPipe(t *testing.T) (name string, reached func() error) {
	t.Helper()
	name = "go-files-test-" + rand.Text()
	p, err := windows.UTF16PtrFromString(`\\.\pipe\` + name)
	if err != nil {
		t.Fatal(err)
	}
	server, err := windows.CreateNamedPipe(p, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_NOWAIT, 1, 512, 512, 0, nil)
	if err != nil {
		t.Fatalf("make the pipe %s: %v", name, err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(server) })
	return name, func() error {
		if err := windows.ConnectNamedPipe(server, nil); !errors.Is(err, windows.ERROR_PIPE_LISTENING) {
			return fmt.Errorf("the pipe's server saw a client: ConnectNamedPipe answered %w, not ERROR_PIPE_LISTENING", err)
		}
		return nil
	}
}

// HoldLog, given a root opened on a folder whose name is a host's pipes, in each spelling write's
// own test of Append tries, fails the test before any open beneath it, as write.Append refuses such
// a root, saying it is a host's pipes, and the pipe whose name it was given sees no client. A
// folder the system opens no root on is logged as native. This is the HoldLog row of write's
// TestEachCallByRootRefusesARootOnAHostsPipesAndThePipeSeesNoClient, here as write's own tests
// cannot import filestest, which imports write.
//
// What it costs when this fails: a test that holds a log beneath a root on a host's pipes has
// HoldLog open the pipe, with no quality of service, and the pipe's server may act as the test.
func TestHoldLogRefusesARootOnAHostsPipesAndThePipeSeesNoClient(t *testing.T) {
	t.Parallel()
	for _, folder := range []string{`\\.\pipe\`, `\\localhost\IPC$\`, `\\localhost\pipe\`, `\\127.0.0.1\pipe\`,
		`\\?\UNC\localhost\IPC$\`, `\\?\GLOBALROOT\Device\Mup\localhost\IPC$\`,
		`\\?\GLOBALROOT\Device\Mup\127.0.0.1\pipe\`, `\\localhost\\IPC$\`, `\\localhost\IPC$.\`} {
		root, err := os.OpenRoot(folder)
		if err != nil {
			t.Logf("native: os.OpenRoot of %s: %v", folder, err)
			continue
		}
		t.Cleanup(func() { _ = root.Close() })
		name, reached := listeningPipe(t)
		r := (&recorder{TB: t}).run(func(r *recorder) { filestest.HoldLog(r, root, name) })
		r.end()
		if !r.failed || !r.says("pipes") {
			t.Errorf("HoldLog of the pipe %s in %s: said %q, and want the test failed saying the root is a host's pipes", name, folder, r.said)
		}
		if err := reached(); err != nil {
			t.Errorf("HoldLog of the pipe %s in %s: %v", name, folder, err)
		}
	}
}
