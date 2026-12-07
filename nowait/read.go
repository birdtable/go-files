package nowait

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
)

const opRead = "read"

// ErrNotRegular is Read's refusal of a name that opened as anything but a regular file: a folder, a
// pipe or a device, by the handle's own Stat. Nothing was read from it.
var ErrNotRegular = errors.New("nowait: not a regular file")

// ErrOverCap is Read's refusal of a file longer than the cap, told by one byte read past it. None of
// its bytes are answered.
var ErrOverCap = errors.New("nowait: longer than the cap")

// Read opens name as Open does, read-only, but on Windows by an open of its own, below: a clean
// absolute path, a link at any component followed, and never waiting for a pipe's other end. On Unix it adds O_NOCTTY, so a terminal at the name,
// refused as below, never becomes the caller's controlling terminal. It answers the bytes of a
// regular file of at most limit bytes, read from that handle alone. It waits as long as the file's
// own read does: a regular file whose read waits, such as Linux's trace_pipe or one on a FUSE or a
// hard-mounted NFS volume, holds Read until the read answers.
//
// It refuses, each with an *fs.PathError naming name: what opened as anything but a regular file,
// by the handle's Stat, matching ErrNotRegular, and nothing is read, so a pipe, or a link to one, is
// refused at once; and a file longer than limit bytes, matching ErrOverCap, which reading limit+1
// bytes tells, so no more than that is ever read and a file is never cut. A file of exactly limit
// bytes is answered whole. A limit below zero matches fs.ErrInvalid, and a name that is not a clean
// absolute path is refused as Open refuses it, and nothing is opened. A socket at the name is
// refused by the open on Unix, with the system's own error and not ErrNotRegular, and nothing is
// read.
//
// The cap is on what is read, not on what Stat says: a file that grows while it is read is refused
// once it passes limit, and one that shrinks is answered as read.
//
// On Windows the open is not Open's, whose open asks for no quality of service. It is
// internal/winapi's OpenFolder, CreateFile asking for identification alone, SECURITY_SQOS_PRESENT
// with SECURITY_IDENTIFICATION, read-only and sharing read, write and delete. A pipe's server it
// reaches through a link at the name may learn who the caller is and act as it in nothing: over
// a host's pipes share, \\host\pipe\<name>, where Open's open gave the server the caller's
// token at impersonation as it opened, and on this host, \\.\pipe\<name>, where Open's, which
// writes nothing, gave it none. A long path, of 248 UTF-16 units or more, is opened by its \\?\
// form, which matters on a system before build 15063. SECURITY_SQOS_PRESENT is one bit with
// FILE_FLAG_OPEN_NO_RECALL, so the open asks the system to leave a file's data in remote storage.
func Read(name string, limit int64) ([]byte, error) {
	if limit < 0 {
		return nil, &fs.PathError{Op: opRead, Path: name, Err: fmt.Errorf("a cap of %d bytes: %w", limit, fs.ErrInvalid)}
	}
	f, err := openRead(name, os.O_RDONLY|noTerminal)
	if err != nil {
		return nil, err
	}
	b, err := readHandle(f, name, limit)
	if cerr := f.Close(); cerr != nil {
		return nil, errors.Join(err, cerr)
	}
	return b, err
}

// readHandle reads f, opened at name, as Read answers it: a regular file of at most limit bytes.
func readHandle(f *os.File, name string, limit int64) ([]byte, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &fs.PathError{Op: opRead, Path: name, Err: fmt.Errorf("%s: %w", info.Mode().Type(), ErrNotRegular)}
	}
	return readUpTo(f, name, limit)
}

// readUpTo reads r, the file at name, through limit+1 bytes, and answers what it read, or
// ErrOverCap when that is more than limit.
func readUpTo(r io.Reader, name string, limit int64) ([]byte, error) {
	past := limit
	if past < math.MaxInt64 {
		past++
	}
	b, err := io.ReadAll(io.LimitReader(r, past))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, &fs.PathError{Op: opRead, Path: name, Err: fmt.Errorf("more than %d bytes: %w", limit, ErrOverCap)}
	}
	return b, nil
}
