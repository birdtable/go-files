package write

import (
	"os"
)

// syncWith flushes the folder with flush instead of syncFolder, so a test can make a flush fail,
// which no test machine's disk does on its own. put reads it only under testing.Testing().
func syncWith(flush func(root *os.Root, dir string) error) Option {
	return func(o *options) { o.flush = flush }
}

// flushFileWith answers Replace's flush of the file it moves with flush, handed the descriptor held on
// it, so a test can make that flush fail, and see it made or skipped. freshFlushed reads it only
// under testing.Testing().
func flushFileWith(flush func(f *os.File) error) Option {
	return func(o *options) { o.flushFile = flush }
}

// stepWith calls at at each step of a write: "temp" once the temp file is made, before it is
// opened again to read, under Runnable's fork lock, so a test starts no process there, "closed"
// once it is written, owned, flushed and closed, outside any fork lock, before Check, "written" after
// Check and the temp file's last look, before IfHolds' second look and the rename, "compared" between the second look's comparison of size, mode and owner and its hash, "rehashed" after
// that second look and hash and the held descriptor's close, before the rename, "relook" on
// Windows as IfHolds' look before a rename try after a denial begins, "relooked" in each try's look, the file held,
// between its hash and the stat it compares, "renaming" on Windows just before each
// rename try, once the try has looked, "placed" once it is renamed or linked
// in place, before the folder's flush, "taking" in linked between its two looks at a name just linked, "gripping" in ready between its compare and gripTemp, "look" in regular between the look and the open, and "kept"
// in kept between its look at the old file and heldBy's open of it, before anything is made; in
// Keep and KeepIn, "copying" once the copy is made by its last name under its folder's handle,
// before it is filled; in
// Append, "held" once the log is held and "checked" once it matched the name, before its names
// are counted, and with KeepAside, "shifted" after each move of an older log one name on, before
// the next; in Replace, "flushed" once its new file is held and flushed, before the last looks and the
// steps of a write from "gripping" on; in Swap, "told" after its looks, before it reads the files' indexes, "swap" after it
// reads them, before the old file is moved aside, and "aside" once it is, before the new file is
// moved in; in RemoveIn, "hashed" once the file is hashed, before its last look, and on Unix "looked" after that look and the second hash, before the removal. A test swaps a file
// or a folder there, or kills the writer, which no test can time
// from outside.
func stepWith(at func(string)) Option {
	return func(o *options) { o.step = at }
}

// asideWith is Aside for a test's appendWith, whose options settle builds: Append takes no default
// name aside, so each test names its own.
func asideWith(name string) Option {
	return func(o *options) { o.aside = name }
}

// removeWith answers linked's remove of a name, and place's remove of the temp name after the link,
// with remove, so a test can make it fail as it does in a folder this account may not write to,
// which root, running the tests, may write to. take reads it only under testing.Testing().
func removeWith(remove func(root *os.Root, name string) error) Option {
	return func(o *options) { o.remove = remove }
}

// closeWith answers the close of the grip with answer, which gets the close's own result, so a test
// can make it fail, which no descriptor opened to read does on its own. put reads it only under
// testing.Testing().
func closeWith(answer func(error) error) Option {
	return func(o *options) { o.closing = answer }
}
