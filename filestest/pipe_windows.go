package filestest

import (
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

// noPipes is why the system makes no named pipe in a folder: Windows keeps its pipes on a device of
// their own, named \\.\pipe\, not in a folder.
const noPipes = "Windows keeps its named pipes on a device of their own, not in a folder"

// mkfifo is never called on Windows: Pipe skips the test first.
func mkfifo(string, uint32) error { return errors.ErrUnsupported }

// mkfifoIn is never called on Windows: PipeIn skips the test first.
func mkfifoIn(*os.File, string, uint32) error { return errors.ErrUnsupported }

// pipeReader is never called on Windows: Pipe skips the test first.
func pipeReader(testing.TB, string, time.Duration) io.Reader { return nil }
