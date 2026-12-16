package trust

import "os"

// Listed is whether f, a file or folder already open, carries an access list of any kind, of any
// entries: whether a program that trusts nothing but its owner and mode bits would be misled by
// it. On Linux it reads f's descriptor by fgetxattr for a POSIX access list or default list, an
// NFSv4 list and a CIFS one; a file system with no attributes holds none. On macOS it reads the
// extended list by f.Name(), held to the descriptor by its device and inode as Held reads it, and a
// name that names another file, or none, at each of eight tries is ErrReplaced. On any other system
// it is false and errors.ErrUnsupported, as no list is read there: a caller takes that as doubt.
func Listed(f *os.File) (bool, error) { return listedFile(f) }
