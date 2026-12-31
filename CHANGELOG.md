# Changelog

What each release of go-files changed. Made by changie from the files in .changes/unreleased.


## v0.45.0 (2026-12-31)

v0.45.0 is a minor release. `confine.RenameEntry` moves a link, a junction or a file with a second name as itself, where `RenameNoReplace` refuses them. The doc of `RenameNoReplace` now names the one exception to its refusal of a taken name. No exported name is removed, moved or changed.

### Added

- `confine.RenameEntry(root, from, to)` moves the entry at `from`, whatever it is, to a name that is free: a link, a junction, a link to nothing and a file with a second name are moved as they are, where `RenameNoReplace` refuses them. Nothing is followed or opened through the entry, and what it leads to is not touched. A name that is there, whatever it is, is `fs.ErrExist`, with the one exception under Fixed, and a link on the way to either name is refused, matching `ErrOutside`. The entry moved may be a second name of a file elsewhere, and a relative link moved to another folder leads somewhere else from there. Linux, macOS and Windows; every other system refuses with `errors.ErrUnsupported`. `RenameNoReplace` and `RenameExchange` refuse what they did.

### Fixed

- The doc of `confine.RenameNoReplace` promised that a taken name is always refused. It now names the one exception, with no change in what the call does: another name of the moved entry itself, there since the call looked. That is a second name of it, be it a file or a link, or its own name in another case. On Windows, and on macOS in one folder that ignores case, the answer may then be nil. The entry keeps a name, and no other entry is replaced.

### API

Since v0.44.0, added: the function `confine.RenameEntry`. No exported name is removed, moved or changed. There is no `api/breaks/v0.44.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 8 promise rows and loses none, all for `confine`: 4 on every system, 2 on Linux and macOS, and 2 on Windows.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/`, `journal/` and `ordered/`. The count goes from 28,971 to 29,013, the new ceiling, up 42 (0.1%), all in `confine`. treesum stays 935, journal 1,307 and ordered 2,456, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64, Linux on 386 and arm, and `portable`, `splice` and `jsonmerge` on WebAssembly are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.44.0 (2026-12-31)

v0.43.1 is tagged and has no release: its release checks failed on `macos-latest` in the cleanup of one of go-files' own tests, `TestTreeRefusesOnHFSAndAcrossVolumesWithErrNoClone`. v0.44.0 carries its change for callers: on Windows, `lock.Probe` and `lock.Holder` take a missing folder as they do on macOS and Linux: it holds no lock and names nobody.

v0.44.0 is a minor release. A new package, `portable`, holds the rule that says whether a file name means one file on every system, for a program that wants the rule alone or is built for WebAssembly. No exported name is removed, moved or changed.

### Added

- `portable.Name(name)`. For a program that takes a file name from outside and must know that it means one file, and the same one, on every system: it answers the name's key, the form two names share where a folder that folds case reads them as one, or refuses the name with an error that matches `fs.ErrInvalid` and says why. It is the rule of `confine.Portable`, which stays and now calls it: the same key, the same refusals and the same error text. It is a pure function over a string and opens no file. The package imports the standard library and `golang.org/x/text/unicode/norm` alone, so it builds with `GOOS=wasip1 GOARCH=wasm`, where `confine` does not. Experimental.
- CI builds `portable`, `splice` and `jsonmerge` for WebAssembly, `wasip1` on wasm. They are built there, not tested, and nothing is promised there of any other package.

### API

Since v0.43.1, added: the package `portable`, with the function `Name`. No exported name is removed, moved or changed. There is no `api/breaks/v0.43.1.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 6 promise rows and loses none, each on every system: 5 for `portable` and 1 for `confine`.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/`, `journal/` and `ordered/`. The count goes from 28,943 to 28,971, the new ceiling, up 28 (0.1%): 209 in `portable`, less 181 that left `confine`. treesum stays 935, journal 1,307 and ordered 2,456, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64, Linux on 386 and arm, and the three packages on WebAssembly are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.43.1 (2026-12-31)

v0.43.1 is a patch release. On Windows, `lock.Probe` and `lock.Holder` take a missing folder as they do on macOS and Linux: it holds no lock and names nobody. No exported name is added, removed, moved or changed.

### Fixed

- `lock.Probe` of a lock whose folder is missing is false with no error on Windows, as on macOS and Linux and as its doc says of a missing lock file; it was the error of the folder's open. Where the note's folder alone is missing, `Probe` answers for the lock and names nobody, and `lock.Holder` of such a note names nobody; both were errors on Windows too. Nothing is made. A folder that is there and shut, a host that cannot be reached, and a name that is a device or a pipe or on a host's pipes stay errors.

### API

No exported name is added, removed, moved or changed since v0.43.0. There is no `api/breaks/v0.43.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 5 promise rows and loses none, all for `lock`: 3 on every system, and 2 on Windows.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 28,919 to 28,943, the new ceiling, up 24 (0.1%), all in `lock`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.43.0 (2026-12-31)

v0.43.0 is a minor release. `write.Replace` puts a file already written in the place of another in one rename, and `confine.LinkName` gives a file a second name. For tests, `filestest.ReadOnly` leaves a tree as a module cache is left, and `filestest.PipeReader` reads a named pipe. No exported name is removed, moved or changed.

### Added

- `write.Replace(file, fresh, opts...)` gives a file already written the name of another, over it, in one rename, so the name always holds the old file or the new one: for content another program wrote, or too large to copy through `write.File`. Both are plain names in one folder, neither a link. A missing `file` is fine. The bytes of `fresh` and the folder are flushed, unless `NoSync` is given, and `fresh` keeps its own mode or access list. `IfHolds` is taken as `Swap` takes it, and every other option is refused. On Windows a reader that holds the old file for a moment is waited out, as `File` waits. A refusal leaves both names as they were.
- `confine.LinkName(root, target, at)` makes `at`, in `root`, a second name of the plain file `target`, a hard link: never a symbolic link or a copy, and never over a name that is there. A link at `target` is refused and not followed. The name made is the regular file that was looked at and opened. Off Windows, where another file was put at `target` just before, the name is that one's for a moment, and is then removed. The calls that refuse a file with a second name refuse this one from then on: `Open` to write, `RenameNoReplace` and `RenameExchange`, and `write.Append`. A target on another volume, or a volume with no hard links, is the system's error. Linux, macOS, FreeBSD and Windows; every other system refuses with `errors.ErrUnsupported`.
- `filestest.ReadOnly(t, paths...)` leaves each file or tree as the go command leaves a module cache, for a test of a program that must remove or replace one: on Unix without its write bits, so a plain `os.RemoveAll` fails on it, and on Windows with the read-only attribute. `confine.RemoveAllOwned` removes such a tree on every system. What is still there at the test's end gets its mode back, so the test's folder can go. No link is followed.
- `filestest.PipeReader(t, path, perm)` makes a named pipe and answers its read end, open before any writer, for a test of what a program writes to one. A read waits for the first writer and answers `io.EOF` after the last, the same on Linux and macOS, and misses no writer that wrote and closed before it. No read waits past the test's deadline, or a minute where the test has none: it fails the test, saying that no writer came or that one still holds the pipe. On Windows it skips the test, as `Pipe` does.

### API

Since v0.42.0, added: the functions `confine.LinkName`, `filestest.PipeReader`, `filestest.ReadOnly` and `write.Replace`. No exported name is removed, moved or changed. There is no `api/breaks/v0.42.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 26 promise rows and loses none: 12 on every system, 11 on Linux and macOS, and 3 on Windows.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/`, `journal/` and `ordered/`. The count goes from 28,128 to 28,919, the new ceiling, up 791 (2.8%): 294 in `filestest`, 316 in `confine` and 181 in `write`. treesum stays 935, journal 1,307 and ordered 2,456, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.42.0 (2026-12-31)

v0.42.0 is a minor release. `trusttest.DenyWrite` keeps a test's account from writing a file, or the names of a folder, that it may still read, the same way on Unix and on Windows. No exported name is removed, moved or changed.

### Added

- `trusttest.DenyWrite(t, path)`. For a test of a program that must fail, or do without, where it may not write. Of a folder, this account can list it, read what is in it and write into a file already there, and can't make, remove or rename a name in it; of a file, it can read it and not write it. Each refusal matches `fs.ErrPermission`. On Unix it clears the three write bits. On Windows, where a folder ignores the read-only attribute, it adds an entry to the access list that denies this account the write, and one that denies it `DELETE` to each name directly in the folder. The test's end puts everything back, and the `restore` it returns does so at once. It skips the test, saying so, where this account may write still, as root does; on Windows a test package's `TestMain` gives `testkit.Before(trusttest.First)`, as for `Deny`. It is not for a test in which the program must get past a read-only folder, as `confine.RemoveAllOwned` does on Unix: on Windows no call of go-files gets past an access list.

### Fixed

- `trusttest.Deny` of a folder on Windows puts back the access list of a name in it that ends in a dot or a space. It opened such a name without the dot or the space, found nothing there, took the name for removed and said nothing.

### API

Since v0.41.1, added: the function `trust/trusttest.DenyWrite`. No exported name is removed, moved or changed. There is no `api/breaks/v0.41.1.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 4 promise rows and loses none: 3 for `trust/trusttest` on every system, and 1 on Windows.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 27,525 to 28,128, the new ceiling, up 603 (2.2%), all in `trust/trusttest`: 598 for `DenyWrite` and 5 for the fix of `Deny`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.41.1 (2026-12-31)

v0.41.0 is tagged and has no release: its release checks failed on a blank line in `CHANGELOG.md`, one too many before v0.40.0's section. v0.41.1 is that version with the line put right, and carries its changes for callers. A new package, `inuse`, says which programs Windows lists as using a file, for the message when a remove or a replace fails. `confine.Below` now says that a path leads outside in one case on Windows where it gave the system's error alone. No Go line of the library changes since v0.41.0, and no exported name is removed, moved or changed since v0.40.0.

**A caller of `confine.Below` looks at this first.** Its refusal of a file link to what is now a folder, on Windows, matches `ErrOutside` where the link leads out of the folder, with the system's error still wrapped beside it. A caller that tests for `fs.ErrPermission` before `ErrOutside` turns the two round.

### Added

- `inuse.By(path)`, as tagged in v0.41.0. For a program on Windows whose own last try to remove or replace a file has failed: the programs Windows lists as using it, each with its process ID and name, by Restart Manager. It ends no program, and does not open the file; Restart Manager reads it by its name, after `By`'s own look at the path, so do not ask, from an account with more rights, about a path another account may change, nor about a file another account may hold: Windows may read the program file of each program it names, as the asking account. No programs and no error is a list with nobody on it, which is no proof that nobody uses the file. A question that could not be asked is never an empty answer: it is an error matching `inuse.ErrCannotAsk`, as is every call on a system but Windows, where it matches `errors.ErrUnsupported` too, a path of more than about 255 characters, which Restart Manager does not take, and a list with nobody on it for a file on a share, where Windows lists only the programs of this computer that reached it by the share, or on a file system other than NTFS, ReFS, FAT, FAT32 and exFAT, the five on which Windows was seen to name a program that holds a file. A program's name is its author's text: quote it. Experimental.

### Changed

- `confine`, as tagged in v0.41.0: on Windows, `Below` refuses a file link to what is now a folder outside with `ErrOutside` beside the system's error. It gave the system's error alone. `CopyTree` refuses such a link in the tree it copies the same way. A link to a folder inside is refused as before, and nothing that was refused is let through.

### Fixed

- `CHANGELOG.md` is again what `changie merge` writes. For people working on go-files: every pull request is now held to that, by `task changes`, which until now read the unreleased change files alone. A release's own check, `task changelog`, is as it was.

### API

No exported name is added, removed, moved or changed since v0.41.0. Since v0.40.0, v0.41.0 added the package `inuse`, with the function `By`, the type `Program` with its fields `PID` and `Name`, and the error `ErrCannotAsk`. There is no `api/breaks/v0.41.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged since v0.41.0, which gave it 22 promise rows and took none: 2 for `confine`, 8 for `internal/winapi` and 11 for `inuse` on Windows, and 1 for `inuse` on macOS and Linux.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count stays 27,525, the ceiling, which v0.41.0 took up 375 (1.4%) from v0.40.0's 27,150: 362 for `inuse` and its calls in `internal/winapi`, and 13 in `confine`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.41.0 (2026-12-31)

v0.41.0 is a minor release. A new package, `inuse`, says which programs Windows lists as using a file, for the message when a remove or a replace fails. `confine.Below` now says that a path leads outside in one case on Windows where it gave the system's error alone. No exported name is removed, moved or changed.

**A caller of `confine.Below` looks at this first.** Its refusal of a file link to what is now a folder, on Windows, matches `ErrOutside` where the link leads out of the folder, with the system's error still wrapped beside it. A caller that tests for `fs.ErrPermission` before `ErrOutside` turns the two round.

### Added

- `inuse.By(path)`. For a program on Windows whose own last try to remove or replace a file has failed: the programs Windows lists as using it, each with its process ID and name, by Restart Manager. It ends no program, and does not open the file; Restart Manager reads it by its name, after `By`'s own look at the path, so do not ask, from an account with more rights, about a path another account may change, nor about a file another account may hold: Windows may read the program file of each program it names, as the asking account. No programs and no error is a list with nobody on it, which is no proof that nobody uses the file. A question that could not be asked is never an empty answer: it is an error matching `inuse.ErrCannotAsk`, as is every call on a system but Windows, where it matches `errors.ErrUnsupported` too, a path of more than about 255 characters, which Restart Manager does not take, and a list with nobody on it for a file on a share, where Windows lists only the programs of this computer that reached it by the share, or on a file system other than NTFS, ReFS, FAT, FAT32 and exFAT, the five on which Windows was seen to name a program that holds a file. A program's name is its author's text: quote it. Experimental.

### Changed

- `confine`: on Windows, `Below` refuses a file link to what is now a folder outside with `ErrOutside` beside the system's error. It gave the system's error alone. `CopyTree` refuses such a link in the tree it copies the same way. A link to a folder inside is refused as before, and nothing that was refused is let through.

### API

Since v0.40.0, added: the package `inuse`, with the function `By`, the type `Program` with its fields `PID` and `Name`, and the error `ErrCannotAsk`. No exported name is removed, moved or changed. There is no `api/breaks/v0.40.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 22 promise rows and loses none: 2 for `confine`, 8 for `internal/winapi` and 11 for `inuse` on Windows, and 1 for `inuse` on macOS and Linux.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 27,150 to 27,525, the new ceiling, up 375 (1.4%): 362 for `inuse` and its calls in `internal/winapi`, and 13 in `confine`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.40.0 (2026-12-30)

v0.40.0 is a minor release. `fileprint` serves two more reads: one that finds its files as it goes, by `Look.Add`, and a watch, by `Print.Changed`. A print of no path no longer stands. No exported name is removed, moved or changed.

**A caller of `fileprint` looks at this first.** The print of `Begin()` with no path was settled and never moved, so a fact kept on it was kept for good. It is now not settled and has moved at `""`: `Kept` and `keep` keep nothing on it, and `DecodePrint` refuses with `ErrEncoding` the bytes an older version wrote for one, so an entry `keep` holds on such a print is a miss. `Begin` and `Add` leave the path `""` out, as it names no file on any system, so a print of `""` alone is one of no path too; it was settled on every system and never moved. A caller that hands `Begin` a list that may be empty, or that may hold `""` alone, as `strings.Split` of an empty text does, reads its fact again each time it is so. A print that holds any other path, and its bytes, are as they were, but that `Paths` no longer holds a `""` given beside it.

### Added

- `fileprint.Look.Add(paths...)`. For a read that finds its paths as it goes, as one that follows an include or walks a folder. It looks at each path at once, and `Take` looks again, so a file swapped, removed or made between the two is not settled, as with a path given to `Begin`. Call it before the path is opened: a path added only after it was read has both looks after the read, and a file removed during the read, among other changes, is then not seen. The doc comment lists them, and says what to do where a read can name its paths only once it is over. `Begin` may be given no path, and `Settle` counts from it. A read that lists a folder adds the folder itself before it lists it, and a walk each folder it lists: only the folder's own print moves when a file is made in it later. On a FAT volume on Windows a folder's time does not move then, so no print sees it there.
- `fileprint.Print.Changed()`. For a watch: the first path that reads otherwise than when the print was taken, or that was swapped during the read. Unlike `Moved` it does not count a file as changed for having been written just before the read, so a watch begun on a file just saved does not fire until the file is written again. No fact may be kept on its answer: `Settled` and `Moved` say that.

### Changed

- `fileprint`: a print of no path is not settled and has moved at `""`. It was settled and never moved.
- `fileprint`: `Begin` leaves the path `""` out, and `Paths` does not hold it.

### API

Since v0.39.0, added: the method `Add` of `Look` and the method `Changed` of `Print`, in `fileprint`. No exported name is removed, moved or changed. There is no `api/breaks/v0.39.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 12 promise rows, all for `fileprint`, and loses none: 11 on every system, and 1 on macOS and Linux.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 27,048 to 27,150, the new ceiling, up 102 (0.4%), all in `fileprint`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.39.0 (2026-12-28)

v0.39.0 is a minor release. `jsonl` refuses, by a name of its own, a number that a float64 cannot hold or whose text is longer than it reads. It adds `appdirs.PerSystem`, one path for each system a caller has one for, and `trusttest.FUSERun`, a real FUSE mount for a test on Linux; and `scratch.Sweep` on Windows answers nothing for a name that another process is just removing. No exported name is removed, moved or changed.

**A caller of `jsonl` looks at this first.** `jsonl.Marshal` and `Writer.Write` answer an error that matches `jsonl.ErrNumber` for a number handed in as text, as raw JSON, by a `MarshalJSON` method or as `encoding/json`'s `Number`, that is past the largest float64, as `1e400`; that is not zero and has 0 for its nearest float64, as `1e-400`; that has a point or an exponent and more than 800 digits before them; or that is not zero and has an exponent of more than five digits. `Reader.Next` answers it, in a `*LineError`, for a line that holds one of the last two, whatever it reads into; with `Canonical` that line is `ErrNotCanonical`.

What a caller does: check the error of `Marshal`, `Write` and `Next`; find the member by `errors.As` on `*jsonl.MemberError`; and to keep such a number's text, hand it on as a JSON string. A refused `Write` writes nothing and the `Writer` goes on. A refused `Next` ends the read: every later `Next` answers the same error. A float64, and a whole number written with no point and no exponent, never match `ErrNumber`.

### Added

- `trusttest.FUSERun(t, options, body)`. A real FUSE mount for a test on Linux, with `allow_other`, `default_permissions`, both or neither, so a program that judges its paths with `trust` holds its answer on one. `body` gets the mount's folder, which holds one file, `f`. The mount wants root: the test binary runs again as root, the calling test alone and its `TestMain` with it, in a mount namespace of its own, with a short environment that holds nothing of the caller's. Under CI root comes by `sudo -n`, and where it can't mount the test fails. Elsewhere `sudo` is never called, and the test skips unless it is root already.
- `appdirs.PerSystem` and its method `Here`. One path for each system a caller has one for, in the fields `Darwin`, `Linux` and `Windows`, as where another program keeps a file at a fixed path of its own on each. `Here` gives the path for the system it runs on, and `""` and `false` where none was given. iOS, Android and every other system have no field and get `false`. The paths are taken as written, and nothing is read from the disk.
- `jsonl.ErrNumber`. The refusal, by `Marshal` and by `Next`, of a number written with a point or an exponent that has more than 800 digits before its point, or before its exponent where it has no point, and of one other than zero whose exponent has more than five digits. `Marshal` also refuses with it a number past the largest float64, and one other than zero whose nearest float64 is 0. It comes in a `*MemberError`, which names the member.

### Changed

- `scratch.Sweep` on Windows answers nothing for a lock file or a folder that another process is just removing, a dry sweep too, and tries a lock file that another process has open, and shares for reading but not for its lock to be taken, for about 635 ms before it says it in `Err`. One that is not shared even for reading is said at once. A lock file that this account may not open is said in `Err`.
- `jsonl.Marshal`, `Writer.Write` and `Reader.Next` refuse with `ErrNumber` a number with more than 800 digits before its point, where it is written with a point or an exponent, and one other than zero whose exponent has more than five digits, `Next` on its line and whatever it reads into. `Marshal` and `Write` refuse `1e400` and `1e-400` too, which a float64 cannot hold, and `jsontext.CanonicalizeRawInts` and `CanonicalizeRawFloats` among their options have no effect. A caller that hands on raw JSON, or reads lines others wrote, gets an error for such a number: it finds the member by `errors.As` on `*MemberError`, and hands the number on as a string to keep its text.

### API

Since v0.38.0, added: `ErrNumber` in `jsonl`; `PerSystem` and its method `Here` in `appdirs`; and `FUSERun` in `trusttest`. No exported name is removed, moved or changed. There is no `api/breaks/v0.38.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 17 promise rows, 7 for `scratch`, 6 for `jsonl`, 3 for `appdirs` and 1 for `trusttest`, and loses none: 12 on every system, 4 on Windows, and 1 on Linux.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 26,846 to 27,048, the new ceiling, up 202 (0.8%): 145 in `jsonl`, 50 in `appdirs`, 43 in `scratch` and 31 in `internal/winapi`, less 40 in `trusttest` and 27 in `confine`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.38.0 (2026-12-28)

v0.38.0 is a minor release. It adds the package `canon`, a JSON value in one form, to sign, hash or compare, with a reader that refuses what two readers could read two ways; and `filestest.Files`, which reads a folder's files into a map for a test to compare. No exported name is removed, moved or changed.

### Added

- The package `canon`. `canon.Encode(value, layout)` writes a value built from seven types, `Null`, `Bool`, `Int`, `Float`, `String`, `Array` and `Object`, in RFC 8785's canonical form. The bytes are those of `Value.Canonicalize` in the standard library's `encoding/json/jsontext`. There are three layouts: `Canonical` is the RFC's bytes alone, `Line` the same with a line end after them, and `Document` is indented for a file a person reads. A value that has no canonical form is refused, as NaN, text that is not UTF-8, or a nil `Value`.
  - `canon.Decode(b)` reads JSON anyone wrote and refuses what two readers could read two ways: a key given twice, bytes that are not UTF-8, half a surrogate pair, a number whose nearest binary64 is past 2^53 - 1, one other than zero that a binary64 reads as 0, one other than zero whose exponent has more than five digits, leading zeros aside, one written with more than 800 digits before its point, even where its value is in range, and nesting past 512 levels. It sets no limit on the length of `b`.
  - Every refusal is a `*canon.Error`, with a `Kind` to switch on, and the byte `Decode` stopped at or the JSON Pointer of the place `Encode` refused. Its `Detail` may quote up to 64 bytes of a key, an id, a string or a number, and the text of a refusal of `Encode` also holds its `Path`, with its keys whole: do not log the text for a document that holds a secret.
  - `canon.Compare`, `canon.SortedKeys` and `canon.SortByID` give the order the keys are written in, by UTF-16 code units. `SortByID` refuses an id that stands twice.
  - It imports the standard library alone, and does not normalize Unicode.
- `filestest.Files(t, dir, skip...)`. Every file below a folder, by its slash path, with its bytes, as a map, so a folder is compared before and after with `maps.Equal`. `skip` names folders that are not entered, as `.git`. It calls `Fatalf` where it finds no file, so no compare passes on nothing, and, saying the name, at a link, a pipe, a socket or a device, which it does not open, and at a file it cannot read.

### API

Since v0.37.0, added: the package `canon`, with `Encode`, `Decode`, `Compare`, `SortedKeys` and `SortByID`; `Value` and its types `Null`, `Bool`, `Int`, `Float`, `String`, `Array` and `Object`; `Layout` and its three constants; `Kind`, its ten constants and its method `String`; `Error` and its method `Error`; and `MaxDepth` and `MaxSafe`; and `Files` in `filestest`. No exported name is removed, moved or changed. There is no `api/breaks/v0.37.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 29 promise rows, 26 for `canon` and 3 for `filestest`, and loses none: 28 on every system, and 1 on macOS and Linux.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 25,935 to 26,846, the new ceiling, up 911 (3.5%): 847 in `canon` and 64 in `filestest`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.37.0 (2026-12-28)

v0.37.0 is a minor release. It adds one name, `scratch.ErrNoLock`, by which a program tells a lock that could not be taken from a folder that could not be made. No exported name is removed, moved or changed.

### Added

- `scratch.ErrNoLock`. The error of `scratch.Make` matches it where no lock could be taken in the root, as on a volume with no file locks. It does not match where others held the lock of each name tried, nor where the folder itself could not be made. A lock file refused for want of permission matches both `ErrNoLock` and `fs.ErrPermission`. The texts of the errors, and what they matched before, do not change.

### API

Since v0.36.0, added: `ErrNoLock` in `scratch`. No exported name is removed, moved or changed. There is no `api/breaks/v0.36.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains one promise row, for `scratch` on every system, and loses none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 25,918 to 25,935, the new ceiling, up 17 (0.07%), all in `scratch`. treesum stays 935 and journal 1,307, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.36.0 (2026-12-27)

v0.36.0 is a minor release. It adds the package `scratch`, a folder of its own for each run, held by a lock, and a sweep of the folders that stopped runs left; and `jsonl.MemberError`, which names the member a line or a value is refused for. It mends `journal`'s `Forget`, which could lose the copies of a run still in the journal when it was stopped partway. No exported name is removed, moved or changed.

### Added

- The package `scratch`. `scratch.Make(root, prefix)` makes a new, empty folder that only this account reaches, in an `*os.Root` of the program's, and holds it by a lock file beside it. The lock is taken before the folder is made, and the kernel lets it go when the process ends, however it ends. Anything already at the name `Make` picks, a link too, stays as it is, and `Make` goes on under another name. `Folder.Name` is the folder's name in the root, and `Folder.Remove` removes the folder and then its lock file.
  - `scratch.Sweep(root, prefix, options)` removes each folder of that prefix whose lock nobody holds, a killed run's among them, and answers a `Found` for each folder. One a run still holds stays, whatever its age, and is answered as `Held`. A folder that cannot be removed is said in `Err`, keeps its lock file for a later sweep, and stops no other's removal. No link is followed, and a folder with no lock file is never touched.
  - With `Options.Dry` a sweep only looks. `Options.Folder` says which folder a lock file is for, for folders a program made by names of its own before it used `scratch`.
  - `Make` sweeps nothing: a program calls `Sweep` when it wants to. The root is to be a folder other accounts cannot write in, as `trust` or `appdirs` answers one. A process the run started that outlives it holds no lock.
- `jsonl.MemberError` names the member. `errors.As` finds a `*jsonl.MemberError` in every refusal that matches `ErrDuplicateName`, `ErrInexactInteger` or `ErrNotCanonical`, from `Next` and from `Marshal`. Its `Member` is the path of member names from the top of the line, each whole and unescaped, with the indexes of lists left out. It is empty where no one member is known, as for a line that is not canonical for its white space. It holds no value of the line, but the names are the file's own text, for the program to judge before it prints them.

### Fixed

- A crash inside `journal`'s `Forget` no longer leaves a run in the journal without the copies `Undo` needs. `Forget` removed the copies first and the records second; it now writes the journal without the run's records first, and removes the copies only then. A stop in between leaves copies that no run names, and the next `Forget`, of any run, removes them.

### Changed

- `journal`'s `Forget` also removes every other folder beneath `copies/` that is named as a run and that no run in the journal names. A `Forget` of a run that is not there does so too, and still matches `fs.ErrNotExist`. Where the copies cannot be removed, the error says that the run is forgotten, and the next `Forget` tries them again.
- `journal`'s `Begin` first removes the copies a stopped `Forget` left under the same id, so the id can begin again. The journal's format does not change.
- After a duplicate name, `jsonl.Marshal` marshals the value once more, to find where the name stands, so a `MarshalJSON` method of the value may run twice. The texts of `jsonl`'s errors, and what `errors.Is` matches, do not change.
- For people working on go-files: CI builds the API gate's two tools before the tests start, so a module proxy that fails for a moment is red in that step and not in a test.

### API

Since v0.35.1, added: the package `scratch`, with `Make`, `Sweep`, `Folder` and its methods `Name` and `Remove`, `Found` and `Options`; and `MemberError` in `jsonl`, with its methods `Error` and `Unwrap`. No exported name is removed, moved or changed. There is no `api/breaks/v0.35.1.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 24 promise rows, 17 for `scratch`, 4 for `jsonl` and 3 for `journal`, and loses none: 22 on every system, and 2 on macOS and Linux.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 25,435 to 25,918, the new ceiling, up 483 (1.9%): 350 in `scratch` and 133 in `jsonl`. journal goes from 1,268 to 1,307, its new ceiling, up 39. treesum stays 935, its ceiling.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.35.1 (2026-12-27)

v0.35.1 is a patch release, for one mend in `trust/trusttest`, the package a program's tests use: `trusttest.Loosen` on Windows. Nothing changes on Linux or macOS, and nothing in what a program itself runs. No exported name is added, removed, moved or changed.

### Fixed

- On Windows, `trusttest.Loosen` no longer fails by chance with `SetEntriesInAcl: The parameter is incorrect.` The group it lets in was named by a security identifier (SID) that Go's garbage collector could free before Windows read it. Where the freed memory by then held another SID, `Loosen` could let in that account or group, not the one the test asked for, and report no error. The SID is now held until the access list is made.

### Changed

- For people working on go-files: the commit hooks run on hatch v0.28.1. No library code changes with it.

### API

Since v0.35.0, no exported name is added, removed, moved or changed. There is no `api/breaks/v0.35.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 25,424 to 25,435, the new ceiling, up 11 (0.04%), all in `trust/trusttest`. treesum stays 935 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.35.0 (2026-12-23)

v0.35.0 is a minor release, for one change of what `trust` refuses on Linux: a name on a FUSE mount open to other accounts whose modes the kernel does not check. Nothing changes on macOS. On Windows `trust.OthersWrite` alone changes, for a file one service owns. No exported name is added, removed, moved or changed.

### Breaking

- On Linux, `trust.Path`, `trust.Held` and `trust.ReadOwned` refuse a name on a FUSE mount that has `allow_other` and not `default_permissions`, with `ErrMount`, which matches `ErrNotOwners`, and the zero `Fix`. It is refused whoever made the mount, root and this account included, and with `RootOnly` too. `trust.MkdirPrivate`, `appdirs.Temp` and `journal.Open` refuse a folder there as well, as they call these.
  - **Which mounts.** Both options are in the mount's line of `/proc/self/mountinfo`. Without `default_permissions` the kernel checks no mode, and with `allow_other` every account reaches the mount, so its server alone says who may write a file, whatever mode it shows. sshfs and rclone mount so when given `allow_other` alone, ceph-fuse by default, and glusterfs when mounted with `acl`. snapd, where it runs in a container and mounts snaps by squashfuse or snapfuse, sets `allow_other` and not `default_permissions`, so a program that judges a name in a snap there names each snap's mount in `Who.Mounts`, where the mounter can be read. A mount with `default_permissions`, and one without `allow_other`, is judged by who made it and its `nosuid` and `noexec`.
  - **How the owner mends it.** Whoever mounts it adds `default_permissions`, or drops `allow_other`, which libfuse's `allow_root` sets too, and mounts it again. For ceph-fuse, set `fuse_default_permissions = true` in `ceph.conf`, which costs the mount its POSIX access lists; for glusterfs, mount without `acl`.
  - **Where the options must stay.** A program names the mount's folder in `Who.Mounts`, and so vouches for its server. That lets through a mount made by root or, without `RootOnly`, by this account. One another account made is refused though named. A mount in the account's own home cannot be named, as an entry's folder must be one only root can move, and is mended by its options.

### Fixed

- On Windows, `trust.OthersWrite` takes a file owned by one service's own SID, `NT SERVICE\<name>`, as owned by one account, and does not report its owner as a group. `NT SERVICE\ALL SERVICES` is still a group.

### Changed

- For people working on go-files: the lint runs `gomodguard_v2`, whose settings were there and which was not enabled.

### API

Since v0.34.0, no exported name is added, removed, moved or changed. There is no `api/breaks/v0.34.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 2 promise rows, both for `trust`, 1 on every system and 1 on Linux, and loses none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 25,381 to 25,424, the new ceiling, up 43 (0.17%), all in `trust`. treesum stays 935 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. The refusal of a FUSE mount is proved on CI's Linux by two real mounts root makes, one with `allow_other` alone and one with `default_permissions` too, and in its other rows on a host the test makes up, from mountinfo lines. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.34.0 (2026-12-23)

v0.34.0 is a minor release, for its new API: `trust.OthersWrite`, what lets another account write a file or folder held open, and `appdirs.Roots.Dirs`, the folders `Roots.Holds` answers by. No answer of a call v0.33.0 has changes. No exported name is removed, moved or changed.

### Added

- `trust.OthersWrite(f)` is what lets an account besides the owner and root write the open file or folder `f`, or change its mode or list, as `[]*Unsafe` and an error. One or more is yes, each the mode's group and others bits, one account or group of an access list, or a group that owns `f` on Windows, everyone in which may change its list; none and a nil error is no; an error, with none, is unread, and is never to be taken for no. Each matches `ErrOthersWrite` and has its `Fix` with no `Path`, as `f` is judged by its handle: the caller sets `Fix.Path` to the name it opened, and until then `Fix.Commands` gives no steps. The top of a Windows volume, told by its handle, gets no fix, and nor does a group that owns `f`. A mount that may make its owners, modes or lists up is unread, matching `ErrMount`: on Linux CIFS, 9p, and a FUSE mount with `allow_other` and no `default_permissions`, whoever made it; on macOS a volume of any type but `apfs` and `hfs`; on Windows a volume that keeps no access lists. It judges `f` alone: not the folders above it, who owns it, or who is in its group, so a folder its group can write is yes whoever that is.
- `appdirs.Roots.Dirs()` is every folder `Holds` answers by, in every spelling `TempRoots` kept, in the order found and each spelling once, in a new slice at each call. It is for showing: one folder may be there in two spellings, and whether a path is below one is `Holds`' to answer. It reads no disk.

### Changed

- The documentation says two things it left out. `ShortTemp`'s name under `/tmp` can be guessed, so another local account can make it first, and `ShortTemp` then answers a refusal until it is gone. Where Windows has `GetTempPath2`, a SYSTEM process's temp folder is `C:\Windows\SystemTemp`, or what `SystemTemp` names, and not `TMP`'s.
- For people working on go-files: the commit hooks run on hatch v0.26.0, and the hunt workflow takes the system it runs on as an input, `ubuntu-latest` by default. No library code changes with these.

### API

Since v0.33.0, added: `OthersWrite` in `trust`, and the method `Dirs` of `Roots` in `appdirs`. No exported name is removed, moved or changed. There is no `api/breaks/v0.33.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 18 promise rows, 12 for `trust` and 6 for `appdirs`, and loses none: 7 on every system, 1 on macOS and Linux, 4 on macOS and 6 on Windows. Three of the Windows rows are for tests of `Roots` that v0.33.0 had and did not list.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 25,039 to 25,381, the new ceiling, up 342 (1.37%): `trust` 321, `appdirs` 14 and `internal/winapi` 7. treesum stays 935 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says. FreeBSD and NetBSD, which that section does not name, are linted alone: neither built nor tested.

## v0.33.0 (2026-12-23)

v0.33.0 is a minor release, for its new API, all of it in `appdirs`: `Vars`, the environment variables that move this account's folders; `TempRoots` and `Roots.Holds`, whether a path is below a temp folder; and `ShortTemp`, a temp folder with room for a socket's path below it. One answer changes, on Windows: `confine.Remove` of a name another process removed and still holds open is `fs.ErrNotExist` at once, where it was `fs.ErrPermission` after about 635 ms. A caller that takes `fs.ErrPermission` there for "try again" now meets `fs.ErrNotExist`. No exported name is removed, moved or changed.

### Added

- `appdirs.Vars()` is the name of each environment variable that moves a folder of this account that `For`, `Here`, `HereWith` or `Temp` gives on the system it is built for, in either layout, so a test that starts a program with an environment of its own sets or clears each and names no system: `USERPROFILE`, `LOCALAPPDATA`, `TMP` and `TEMP` on Windows, and `HOME`, the five `XDG_*` variables and `TMPDIR` on every Unix system. It answers a new slice at each call and reads no environment.
- `appdirs.TempRoots()` is the temp folders of this system and of this account as a `Roots`, and `Roots.Holds(path)` is whether an absolute path is below one of them, by its text alone: `os.TempDir()`, `/tmp` and `/var/tmp` on Unix, `/var/folders` on macOS and the system's `Temp` on Windows, each as written and with its links resolved, and on Windows in its long and its 8.3 form, in any case and with either slash. `Holds` reads no disk and decides nothing about safety, which is `trust`'s and `confine`'s.
- `appdirs.ShortTemp(app, room, who...)` is `Temp`'s folder where a path of `room` bytes more, below it and past one separator, still fits a Unix socket's address, and else the same folder under `/tmp`, made and judged as `Temp`'s is. Length alone moves it: a temp folder `trust` refuses is still an error. Where neither folder has the room the error matches `syscall.ENAMETOOLONG`, names both lengths and the limit, and nothing is made. On Windows it is `Temp`'s folder, whatever `room` is.

### Changed

- On Windows, `confine.Remove` of a name another process removed and still holds open, which is delete-pending, answers at once with an error matching `fs.ErrNotExist`. It answered after about 635 ms of tries, with one matching `fs.ErrPermission`, which it no longer matches. The answer is never nil, as the call removed nothing, and the name is not free until that process lets go: making a file or folder at it can still be refused. A file that is there keeps its window and its `fs.ErrPermission`, whether another process holds it open or this account may not remove it. `RemoveAll` and `RemoveAllOwned` answer as before, and no longer wait on such a name.
- For people working on go-files: on a Mac, one test at a time has its disk images attached, over every package's test binary, and the tools the tests run are built before any test starts. `task release` runs `tidy`, then `verify`, each alone, before its other members. A test process looked at before it is past its exec is looked at again, and is not taken for one that carries no mark. No library code changes with these.

### API

Since v0.32.5, added, all in `appdirs`: `Vars`, `TempRoots`, `Roots` with its method `Holds`, and `ShortTemp`. No exported name is removed, moved or changed. There is no `api/breaks/v0.32.5.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 16 promise rows, all for `appdirs`, and loses none: 8 on every system, 5 on macOS and Linux, 1 on macOS and 2 on Windows.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 24,720 to 25,039, the new ceiling, up 319 (1.29%): `appdirs` 269, `internal/winapi` 28 (a file's 8.3 name, asked of a handle, for `TempRoots`) and `confine` 22 (`Remove`'s answer on a delete-pending name). treesum stays 935 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the arm64 Linux runner alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says. On an Intel Mac, the daily run of main before this change had one disk-image test red, by the runner's own hold on the disk, and the rest green.

## v0.32.5 (2026-12-22)

v0.32.4 is tagged and has no release: its release checks failed on macos-latest, in one of go-files' own tests, `TestOnMacOSTheWaitWakesWhenTheVolumeIsUnmounted`. v0.32.5 is that version with its tests put right, and carries its one change for callers, the words of a refusal on Windows. A name joined by `/`, such as `a/b/c`, is refused there by every call of `confine` that takes a name in a root but `OpenNoWait`, which takes it as `os.Root` does, and by `treesum.Sum`; the refusal now says to pass the form `confine.Local` gives. `Collide`, which takes one component alone and refuses a joined name on every system, keeps its own words. What is taken and what is refused does not change. No Go line of the library changes since v0.32.4, and no exported name since v0.32.3.

### Changed

- `confine`, `treesum`, as tagged in v0.32.4: on Windows, the refusal of a `/`-joined name that `confine.Local` would take says `it is /-joined, and confine.Local gives this system's form to pass`, in place of `it is not a clean name inside the root`, or `below the root` as the removes, the renames and the links said. It is still an `*fs.PathError` matching `confine.ErrOutside`. A name `Local` refuses too, such as `a/../b`, `a//b`, `C:x` or one that starts with `\\?\`, is refused in the words it was. confine's README and `treesum.Sum`'s doc say so.
- trust's README names its example homes `/home/x` and `/home/someone`. What it says of them does not change.

### Fixed

- For people working on go-files: on a GitHub Actions macOS runner, three checks that tests make after a disk image's cleanup failed on a disk that storagekitd, the system's StorageKit daemon, alone still held, a hold the cleanup itself had excused and logged. imagetest's test of the wait on the mount table wanted the image's helper gone; it now takes the helper still running where the hold's line names that very process. confine's test of a volume whose make fails with its image attached wanted the image off, and now takes it on the disk the hold was excused on. confine's test of a make that fails busy wanted the image made again; where storagekitd alone holds the half-made image, it now wants no make tried over it. Any other holder, or none seen, another disk, another image or another process still fails them, as does every such hold on a developer's Mac. No deadline is longer, and no test is skipped.

### API

No exported name is added, removed, moved or changed since v0.32.4. There is no `api/breaks/v0.32.4.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count stays 24,720, the ceiling. treesum stays 935 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the two Linux runners alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.32.4 (2026-12-22)

v0.32.4 changes the words of one refusal on Windows. A name joined by `/`, such as `a/b/c`, is refused there by every call of `confine` that takes a name in a root but `OpenNoWait`, which takes it as `os.Root` does, and by `treesum.Sum`; the refusal now says to pass the form `confine.Local` gives. `Collide`, which takes one component alone and refuses a joined name on every system, keeps its own words. What is taken and what is refused does not change. The rest is go-files' own tests: the macOS disk-image cleanup no longer takes an image for off because one listing missed it. No exported name changes.

### Changed

- `confine`, `treesum`: on Windows, the refusal of a `/`-joined name that `confine.Local` would take says `it is /-joined, and confine.Local gives this system's form to pass`, in place of `it is not a clean name inside the root`, or `below the root` as the removes, the renames and the links said. It is still an `*fs.PathError` matching `confine.ErrOutside`. A name `Local` refuses too, such as `a/../b`, `a//b`, `C:x` or one that starts with `\\?\`, is refused in the words it was. confine's README and `treesum.Sum`'s doc say so.
- For people working on go-files: two of trust's tests, of an image a way fails to eject and of an image detached however its test ends, no longer fail on a disk that storagekitd alone still holds when the cleanup ends, on a GitHub Actions macOS runner. They read the cleanup's own log, and take the image only on the disk the log names. The hold's fixed line is in the job log as before, once. Any other holder, or none seen, still fails them. In v0.32.2 they stayed red on such a hold.

### Fixed

- For people working on go-files: the tests' macOS disk-image cleanup took an attached image for off when one `hdiutil info` missed it, at the look after a way to take it off or at the look before the next. It then said the image came off and left it attached, its volume mounted. It turned trust's eject test red on macos-latest in run 50963638497. Now each look that finds no disk is made again, after a wait on the mount table and within the cleanup's own time, while a volume is mounted on or beneath the image's folder. An image still not listed at the end fails the test, naming the volume, and no way runs on a disk number the last look did not give. An image with no volume mounted can still be missed, as the listing alone cannot tell it from one that is off.

### API

No exported name is added, removed, moved or changed since v0.32.3. There is no `api/breaks/v0.32.3.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 24,711 to 24,720, the new ceiling, up 9, all in `confine`: the refusal's words. treesum goes from 934 to 935, its new ceiling, a line of `Sum`'s doc. journal stays 1,268, its ceiling.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the two Linux runners alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.32.3 (2026-12-22)

v0.32.3 fixes what `trust` tells a person to do when it refuses the top of a Windows volume, `C:\` or `D:\`. It gave a fix whose steps would have changed the access list of the whole drive. It gives none there now, and says what to use instead. What `trust` passes and refuses does not change. Two of go-files' own tests now pass when they run more than once in one process. No exported name changes.

### Changed

- For people working on go-files: two tests of the macOS disk-image cleanup, on a disk that storagekitd alone holds, pass under `go test -count`, as the daily run counts to 3. Each named its image by a fixed path, and the tests' package remembers each hold it excused for as long as the process runs, so from the second pass on they found the hold of the pass before and failed. Each image now has a path of its own. The cleanup itself does not change.

### Fixed

- `trust`: on Windows, a refusal by the owner or the access list at the top of a volume, `C:\` or a share, carries the zero `Fix`, since a step there would change the whole volume, and its words say what to use in its place: a folder under the profile. `Fix.Commands` gives no steps and `ok` false for a Windows fix whose path is spelled as the top of a volume, `D:\` and `D:\::$INDEX_ALLOCATION` among them.

### API

No exported name is added, removed, moved or changed since v0.32.2. There is no `api/breaks/v0.32.2.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 24,670 to 24,711, the new ceiling, up 41, all in `trust`: the refusal at a volume's top without a fix, and the check of a path that names one. treesum stays 934 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the two Linux runners alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.32.2 (2026-12-16)

v0.32.2 is the library of v0.32.1, released again with changes to go-files' own tests and CI alone. One of keep's tests is made lighter, so that the daily run on a hosted Intel macOS runner can finish it, and made able to fail. The macOS disk-image cleanup the tests share logs, not fails, a hold that only the system's StorageKit daemon keeps on a hosted runner, and the run's check then leaves that image's disk-image helper running, while it still serves that image's disk, and no other process. Not every such hold passes: two of trust's tests check that their image came off, and still fail on one. Once an image is off, the cleanup waits for its own helper and for each helper the test run started that no attached image names. No exported name, promise or Go line of the library changes.

### Changed

- For people working on go-files: keep's test of two processes writing one key at once has each writer make 200 puts instead of 2000, and each writer logs every 50th put as it goes. On a hosted Intel macOS runner, two writers of 2000 puts each, read all the while by the test's own loop, ran past the test's 2-minute deadline in two of three runs; the third took 35 seconds. The test still starts both writers at once, and its deadline is unchanged. A writer ended by the deadline now shows how far it got.
- For people working on go-files: the same test can now fail. Each writer puts a value of its own at each put, past a page long, that names the writer and the put and checks itself, and reads the key back after every put while the other writes, through keep and by the entry's file name; a read that finds part of an entry, both writers' bytes or a value not whole fails it. The test's own loop no longer reads. Before, a keep that wrote its entries over the file in place, with its sum checks off, passed the test at 200 puts and at 2000. A new test runs the two writers with a writer of the test's own that writes in place, and must see their reads catch it.
- For people working on go-files: on a GitHub Actions macOS runner, a test's disk image that only storagekitd, the system's StorageKit daemon, running as root, still holds when its cleanup's deadline passes, with nothing mounted from it, no longer fails the image's cleanup. On a hosted Intel macOS runner, storagekitd opened each new image's raw disk by itself and held it past every `hdiutil detach`, `-force` included. The cleanup asks root's lsof, by `sudo -n`, about the device nodes of the image's disks, and excuses the hold only when it names storagekitd alone, as root. Anything else stays red: another process, lsof failing or naming nobody, a volume still mounted, or a run that is not GitHub Actions'. A test that checks its own image is off still fails on an excused hold: trust's test that ejects an image, and its test of an image detached however its test ends, stay red on a real hold, failing closed. Each excused hold writes one fixed line, once however many of the image's cleanups find it, `imagetest: held by storagekitd: pid=<n> disk=<dev> helper=<pid> run=<mark> test=<name>`, naming the holder, the disk, the image's diskimages-helper as `hdiutil info` names it when the hold is excused (0 where it names none), and the run, to the file in the runner's temp folder that `.github/ci/prepare.sh` names. A new `.github/ci/cleanup.sh`, run by the cleanup step of the test, daily, hunt and release-tier workflows, prints each line to the job log.
- For people working on go-files: an excused hold leaves the image attached, so its diskimages-helper keeps running past the run. The run's check, which ends each process a test run left and fails the run, leaves that helper alone, and says so on the run's stderr, only on a GitHub Actions run, only for a diskimages-helper, only where the file has a line that a test of the same run wrote naming that process as its disk's helper, and only where `hdiutil info` says at the run's end that the process still serves that disk. A process that has taken the pid since, a helper of another disk, or a listing that cannot be read is ended. Any other process still running is ended and fails the run, and on a developer's Mac nothing is spared. clone, confine, trust and treesum now keep `GO_FILES_HELD`, and trust and treesum `GITHUB_ACTIONS`, for their tests. Before, their test setup cleared the file's name, and in trust and treesum the runner's variable, so a hold there was red with no file to write its line to. A test in each of the four fails where its setup drops either.
- For people working on go-files: once a test's disk image is off, its cleanup waits, within the same 30 seconds, for each diskimages-helper the test run started that no attached image names, such as the one `hdiutil create -fs` starts to format a new image, and not only for the attached image's own helper. A helper of another image still attached is not waited for. A helper still running then is still ended by the run's check, which fails the run, as it failed trust's test of an image detached however its test ends on macos-latest. That test now runs its child verbose, so a red shows the child's cleanup lines.

### API

No exported name is added, removed, moved or changed since v0.32.1. There is no `api/breaks/v0.32.1.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count stays 24,670, the ceiling. treesum stays 934 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the two Linux runners alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.32.1 (2026-12-16)

v0.32.1 is the library of v0.32.0, released again so that the release checks prove its tree: v0.32.0's release tier at the tag was cancelled on macOS, where release-static ran past CI's 10-minute cap, so v0.32.0 has no GitHub release. No exported name, promise or Go line of the library changes. What changes is where the release tier runs lint.

### Changed

- For people working on go-files: the release tier's release-static job on Windows and macOS no longer runs lint, which runs on Linux alone, in release whole. lint lints every system it names, and its plants are for Windows whatever system runs them, so it answers the same on any host. On macos-latest, release-static ran past CI's 10-minute cap with lint taking 6 of its minutes, and was cancelled, as at v0.32.0's tag.

### API

No exported name is added, removed, moved or changed since v0.32.0. There is no `api/breaks/v0.32.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count stays 24,670, the ceiling. treesum stays 934 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. At the tag, lint runs on the two Linux runners alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.32.0 (2026-12-16)

v0.32.0 is a minor release, for its new API: it adds the package `keep`, bytes kept by key on disk across processes, each entry held by the `fileprint` print of the files its bytes were read from; `fileprint.Print.MarshalBinary` and `fileprint.DecodePrint`, a print written as bytes and read back; and `trust.Listed`, whether an open file or folder carries an access list. `fileprint.Begin` holds a relative path joined to the working folder, so a print stands for the same file after a change of working folder. No exported name is removed or changed, so there is no break. The module's own tests take a macOS disk image off by `hdiutil` alone and read the disk again before each way of a detach after the first, so a cleanup on a hosted macOS runner no longer fails on a disk a system daemon still holds or a disk number freed and reused during its wait (#198, #199); no library code changes with them. The go line stays 1.27.4.

### Added

- A new package, `keep`, holds bytes by key on disk across processes, each entry held by the `fileprint` print of the files its bytes were read from, so a program answers again from disk while none of those files moved and asks afresh once one did. `keep.Open(folder)` makes the folder, and any folder above it that is missing, with mode 0700, and refuses with `ErrNotTrusted` one that is a link, not a folder, another account's, open to its group or others, or carrying an access list, one it made that inherited a list from the folder above among them: the list is refused, never taken off. It holds the folder open as an `os.Root` until `Close`, so a folder renamed away or swapped afterwards is not followed, and checks it again on every `Get` and `Put`. `Get(key)` is a hit only for an entry of mode 0600 exactly, of this account, with one name and no access list, no larger than `MaxEntry` (1 MiB), whole by its SHA-256, holding the whole key asked for, and with a print that decodes and has not moved; owner and mode alone are not the trust test, and any list is doubt. Any doubt is a miss, never an error. `Put(key, val, print)` writes the entry with `write.FileIn`, a temp file renamed over, so a reader never sees half an entry and no reader waits on a lock; it keeps nothing for a print that is not settled, refuses an entry past `MaxEntry` with `ErrTooLarge`, and holds the folder to `MaxEntries` (1,024), oldest first, removing after an hour a temp file a killed writer left with keep's head. It removes only keep's own files, ones led by keep's head and version and reached with no link followed, so the folder should be keep's alone. Off Linux and macOS it keeps nothing and makes no folder: a Windows stat gives no change time, and the other Unix systems read no access list.
- `fileprint.Print.MarshalBinary` and `fileprint.DecodePrint` write a print as bytes and read it back, so a print can be kept beside its fact past the process that took it, as `keep` keeps it. The bytes are led by a version and the system they were written on, and `DecodePrint` refuses another of either, bytes cut short or with more past their end, a field out of range, a relative path, a count of paths past what the bytes can hold, and any bytes `MarshalBinary` would write otherwise, with `fileprint.ErrEncoding` and the zero `Print`, which has moved. A print that is not settled, one holding a relative path, and on Windows every print, whose stat hands out no file identity and no change time, is written as one that has moved.
- `trust.Listed(f)` answers whether the file or folder `f` holds open carries an access list of any kind, one that only denies included, for a caller that trusts nothing a list touches: on Linux its POSIX access and default lists and the NFSv4 and CIFS lists, read by `fgetxattr` on its descriptor; on macOS its extended list, read by `getattrlist` on its name and held to `f` by device and inode, a name renamed over read again up to eight tries and then refused with `ErrReplaced`; elsewhere false and an error matching `errors.ErrUnsupported`. A list it cannot read is an error, never false.

### Changed

- `fileprint.Begin` holds a relative path joined to the working folder, so a print stands for the same file after a change of working folder, and `Paths` answers the joined path. On Unix the working folder's links are resolved and the join is made as text and not cleaned, so `link/..` keeps the meaning the kernel gives it; on Windows the path is made absolute by `filepath.Abs`, which cleans it. Before, a relative path was held as given, and a print read back in another working folder looked at other files.

### API

Since v0.31.0, added: the package `keep`, with `Open`, `Store` and its `Get`, `Put` and `Close`, `MaxEntry`, `MaxEntries`, `ErrNotTrusted` and `ErrTooLarge`; in `fileprint`, `Print.MarshalBinary`, `DecodePrint` and `ErrEncoding`; in `trust`, `Listed`. No exported name is removed, moved or changed. `api/contract.txt` gains 30 promise rows and loses none: 21 for `keep` (18 on macOS and Linux, 2 on every system and 1 on Windows), 7 for `fileprint` (3 on every system, 3 on macOS and Linux and 1 on Windows) and 2 for `trust` (1 on macOS and Linux and 1 on Windows).

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 23,786 to 24,670, up 884 (3.72%): `keep` 492, `fileprint` 316 (the print's encoding, and the working folder's join in `Begin`) and `trust` 76 (`Listed`). The ceiling moves with it, from 23,786 to 24,670. treesum stays 934 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the drain's pull request, #196, in its full run, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says, and FreeBSD and NetBSD are linted alone.

## v0.31.0 (2026-12-16)

v0.31.0 is a minor release, for its new API: it adds the package `clone`, a copy-on-write clone of a folder tree; the package `fileprint`, a fact kept with the stats of the files it was read from; `appdirs.Applications` and `appdirs.HereApplications`, the folders a system installs programs in; and `treesum.TreeSizeGit`. It writes a lock note's time in UTC, and fixes the handles a panic beneath a call of `write` left open. No exported name is removed or changed, so there is no break. The release checks' jobs are split to fit within CI's time limit for a job, and this tag is the first they run at in that form. The go line stays 1.27.4.

### Added

- A new package, `clone`, makes a copy-on-write clone of a folder tree with `Tree(ctx, src, dst)`: one `clonefile(2)` on macOS, with `CLONE_NOFOLLOW` and `CLONE_NOOWNERCOPY`, and on Linux a walk through `os.Root` at both ends that follows no link, holds each folder of src to be the one it looked at, and clones into a dst held to be the folder it made, each regular file with `FICLONE`. A file system that cannot clone, or two of them, answers `ErrNoClone` wrapping `EXDEV`, `ENOTSUP` or `EOPNOTSUPP`, and every other system `ErrNoClone` wrapping `errors.ErrUnsupported`, before any look at either path: `Tree` never copies in full. A `dst` inside `src`, or a `src` inside `dst`, is refused with an error naming both, a link before a `..` in either followed as the system follows it. A `dst` that exists answers `fs.ErrExist` and is left as it is; on any other failure `Tree` removes what it made. On both systems a clone keeps each file's bytes, permission bits and times, the sticky bit and each link's target, turns setuid and setgid bits off, a folder's as well as a file's, gives each folder its own times and copies no ACL; macOS keeps extended attributes and clones a FIFO or a socket, and Linux copies no extended attribute and refuses a FIFO, device or socket.
- `treesum.TreeSizeGit(root, name, maxEntries)` is `TreeSize`, and answers too, from the same walk, each folder named `.git` below the top as a `GitFolder`, its path from the top in the system's form, so `filepath.Join(name, Path)` is a name `TreeSize` takes, and the `Usage` `TreeSize` of it answers, sorted by path, so a caller that weighs a tree and its git folders walks it once. A `.git` folder counts in the tree's `Usage` as any other folder does, and the names below one are not looked at for another. A `.git` that is a file, a link or a mounted volume is counted and not answered. `TreeSize` is unchanged.
- A new package, `fileprint`, keeps a fact read from files with the stats of those files and says it still stands only while none of them moves: `Begin` looks at each path just before the read and `Take` again just after, each look there or not, by its size, modification time, mode and identity, its device and inode and change time on Unix and its volume serial and file index on Windows, and `Moved` asks again at one stat a path, starting no process and reading no content. A print is settled only where every path read the same at both looks and its time, on Unix the later of its modification and change times, is older than `Settle`, 2 seconds, before the read began, so a file removed, made, written or renamed over during the read, or one under a folder or link turned during it, is not settled, and `Kept`, a cache of facts by key, never keeps a fact read with it. On Windows each look opens and closes one handle that lets no named pipe's server act as the caller. It is a freshness check, not a trust check.
- `appdirs.Applications(goos, home, env)` is the folders the system installs programs in, the account's before the machine's, in the order a program looking for an installed one searches them, so a program that checks whether another is installed names no system's folders itself: `~/Applications`, `/Applications` and `/System/Applications` on macOS; `%LOCALAPPDATA%\Programs`, the native Program Files and the 32-bit one on Windows; and on Linux, FreeBSD and the other Unix systems the folders a desktop finds programs' entries in, `$XDG_DATA_HOME/applications` then each `$XDG_DATA_DIRS` entry's, with the XDG specification's defaults where they are unset or empty and a relative entry ignored. It is pure, as `For` and `System` are. `appdirs.HereApplications()` is it on the system it runs on, for the account that runs it; on Windows each folder is the system's known folder, so a moved Program Files is followed, and a variable stands in only where the call fails. The folders are where to look, and decide nothing about trusting what is found there.

### Changed

- `trust.Who.Overflow` and `trust.Who.OverflowAbove` say what they already did: a Linux user namespace nested in one that maps this account as root, which maps this account to that root, is refused as one that maps host root, since from inside the two read the same. A test holds it in that namespace, and holds `MkdirPrivate` with `Overflow` passing where the namespace maps this account as itself.
- A lock note's `since`, which `lock.Note` writes, is in UTC, ending in `Z`, whatever the holder's local zone, so a note read in another zone or beside a UTC log compares as it is. `Holder` reads a note an older holder wrote with an offset as before, as the same instant.

### Fixed

- A panic beneath a call of `write` no longer leaves a handle open until the collector closes it, so on Windows the folder can be removed as soon as the panic is recovered. `write.FileFrom` left its handle on the file's folder open when its reader panicked. `write.PutBack` left its folder's handle and the kept copy's open when a `Check` panicked, and `write.PutBackIn` left the kept copy's. `write.Keep` and `write.KeepIn` closed the file they read, their folder and the copy only on return, and so did `write.Swap` its folder, so a panic beneath them left those open too, and Keep's half-made copy behind. Each of these is now closed as the panic goes on, and a half-made copy is removed, as `FileFrom`'s temp file already was.

### API

Since v0.30.0, added: the package `clone`, with `Tree` and `ErrNoClone`; the package `fileprint`, with `Begin`, `Look` and its `Take`, `Print` and its `Moved`, `Paths` and `Settled`, `Kept` and its `Get` and `Counts`, and `Settle`; in `appdirs`, `Applications` and `HereApplications`; in `treesum`, `TreeSizeGit` and `GitFolder`. No exported name is removed, moved or changed. `api/contract.txt` gains 35 promise rows and loses none: 14 for `clone` (6 on Linux, 4 on macOS, 3 on both and 1 on Windows), 13 for `fileprint` (9 on every system and 4 on macOS and Linux), 5 for `appdirs` (3 on every system, 1 on macOS and Linux and 1 on Windows), and 1 each for `lock` and `treesum` on every system and for `internal/winapi` on Windows.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 22,635 to 23,786, up 1,151 (5.09%): `clone` 605, `fileprint` 322, `appdirs` 184 (`Applications` and `HereApplications`), `write` 20 (the closes moved into defers, and the cleanup of Keep's half-made copy), `internal/winapi` 17 (the known folders `HereApplications` asks the system for on Windows, and what a rename over a file does while `fileprint`'s look holds its handle) and `trust` 3. The ceiling moves with it, from 22,635 to 23,786. treesum goes from 884 to 934, up 50, all in `treesum/size.go`, `TreeSizeGit` and `GitFolder`, and its ceiling with it; journal stays 1,268, its ceiling.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, as the README's Platforms section says, and FreeBSD and NetBSD are linted alone.

## v0.30.0 (2026-12-14)

v0.30.0 adds `write.FileFromIn`, a replace beneath an `os.Root` from an `io.Reader`, builds `write.FileIn` on it, and fixes the temp file `write.FileFrom` left behind when its reader panicked. No exported name is removed or changed, so there is no break. The go line stays 1.27.4.

### Added

- `write.FileFromIn(root, name, src, opts...)` replaces a name beneath an `os.Root` with what an `io.Reader` gives, as `FileFrom` does by a path, so a file of any size is replaced in place without being held in memory whole. It takes the options `FileIn` takes, and its every step goes through the root, which refuses a name, or a link or folder swapped in on the way, that leads out of it, before the reader is read, under `Runnable` too. An error from the reader comes back wrapped, matching it by `errors.Is`, and leaves the old file as it was and no temp file. A panic from the reader goes on with the old file kept and no temp file left, and a nil reader is refused, matching `fs.ErrInvalid`. Under `Runnable` the reader is read whole first, as `FileFrom` reads it. `FileIn` is now built on it, with a reader of its bytes, so the two go by one path.

### Fixed

- `write.FileFrom`: a reader that panicked, recovered above the call, left the temp file with the bytes it had given, and both of the temp's descriptors open until the collector closed them. The temp is now removed and both are closed as the panic goes on. A nil reader, which panicked once the temp file was made and left it, is refused with an error matching `fs.ErrInvalid` before it is made.

### API

Since v0.29.0, added: in `write`, `FileFromIn`. No exported name is removed, moved or changed. `api/contract.txt` gains 7 promise rows for `write`, 6 on every system and 1 on Windows, and loses none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 22,599 to 22,635, up 36 (0.16%), all in `write/write.go`: `FileFromIn` and its doc, with `FileIn`'s body now a call of it, and in `create` the folder looked at before `Runnable`'s read, the nil reader's refusal and the cleanup after a panic. The ceiling moves with it, from 22,599 to 22,635. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.29.0 (2026-12-14)

v0.29.0 adds a package, `jsonmerge`, adds `splice.Slots`, and removes the package `update`. The removal is the one break: a program that called `update.JSON` holds a lock, reads, decodes, encodes and writes the file itself, as the Removed entry says. The go line stays 1.27.4.

### Added

- A new package, `jsonmerge`, merges a project's JSON into a preset's on `encoding/json/jsontext`: objects member by member with the project winning, the preset's member order kept and the project's new members after it, and each list the caller names by its JSON pointer merged element by element on a string key member, every other list taken whole from the project. `Merge` refuses a duplicate name, an element without its key, a key twice in one list, a keyed place that is not a list, an object or a list against another kind, and an input that is not one JSON value, with an `*Error` naming the input and the JSON pointer. A file saved with a byte order mark is refused as a syntax error.
  - A list key is a string, compared once its JSON escapes are read, so `"a"` and `"a"` are one key. In a `listKeys` pointer a list index is written `*`, as in `/rules/*/tags`, so an object member named `*` reads as a list index there.
  - An object or a list against any other kind, `null` included, is `ErrKindClash`: unlike RFC 7386, a project cannot delete a preset's member with `null`.
- `splice.Slots` fills a base's named slots, each a `# slot <name> begin` line, its lines and a `# slot <name> end` line, with a project's overrides at the begin line's indent, keeps a slot no override names, takes the slot lines out, keeps every other byte and answers where each slot's lines lie and its begin line's indent. It refuses an end line of no open slot, an override no slot has, a name begun twice and a slot never ended with a `*SlotError` naming the line.
  - Each `Span` carries `Indent`, the begin line's leading spaces and tabs, byte for byte, which the answer no longer holds.
  - Two refusals differ from the slots of gragas, which `Slots` replaces: a begin line inside an open slot is refused with `ErrSlotUnclosed` at the outer begin line, and an end line of another name inside an open slot with `ErrSlotUnknown` at that line. gragas read both as the slot's own lines.

### Removed

- Package `update` is removed, and `update.JSON`, `ErrTorn` and the fixed `<path>.lock` and `<path>.holder` names with it. In its place, hold `lock.Wait` (or `lock.Take`) on a lock file your program names, read with `nowait.Read`, decode and encode with `encoding/json`, and replace the file with `write.File`, which takes the same `write.Option`s. `nowait.Read` never waits on a pipe and answers `fs.ErrNotExist` for a missing file; a program that relied on `ErrTorn` checks for an empty file, `null` and data after the value itself.

### API

Since v0.28.1, the package `update` is removed, and `api/breaks/v0.28.1.txt` lists that one break, on darwin, linux and windows. Added: the package `jsonmerge`, with `Merge`, `Error` with its fields `Input`, `Pointer` and `Err` and its methods `Error` and `Unwrap`, and the errors `ErrDuplicateName`, `ErrNotOneValue`, `ErrNotList`, `ErrNoKey`, `ErrDuplicateKey` and `ErrKindClash`; and in `splice`, `Slots`, `Span` with its fields `Name`, `First`, `Last` and `Indent`, `SlotError` with its fields `Line`, `Name` and `Err` and its methods `Error` and `Unwrap`, and the errors `ErrSlotUnknown`, `ErrSlotTwice` and `ErrSlotUnclosed`. No other exported name is removed, moved or changed. `api/contract.txt` gains 17 promise rows, 13 for `jsonmerge` and 4 for `splice`, on every system, and loses 13, `update`'s 12 and one `internal/winapi` row that called `update.JSON`; `api/breaks/v0.28.1.contract.txt` lists the 13.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 22,207 to 22,599, up 392 (1.77%): 397 in `jsonmerge/jsonmerge.go` and 129 in `splice/slots.go`, less 134 for `update/update.go`. The ceiling moves with it, from 22,207 to 22,599. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.28.1 (2026-12-14)

v0.28.1 is the library of v0.28.0, released again so that the release checks prove its tree: no full CI run reached the commit v0.28.0 tags, so v0.28.0 has no GitHub release. No exported name, promise or Go line of the library changes. What changes is the tooling a contributor's push runs.

### Changed

- tools/hatch.mod pins hatch v0.19.3, and hooks/pre-push is hatch's shim, byte for byte, so a push runs the hatch the pin names; `task hooks` arms the clone with `hatch hook arm`, installing origin/main's hooks and pinned hatch into the git dir, and `task hooks-armed` checks it.

### API

No exported name is added, removed, moved or changed since v0.28.0. There is no `api/breaks/v0.28.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count stays 22,207, the ceiling. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged: the go line stays 1.27.4, with `toolchain go1.27.5`.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.28.0 (2026-12-13)

v0.28.0 adds a package, `jsonl`, which reads and writes JSON lines in RFC 8785's canonical form, so a file read and written again changes by no byte, and refuses each bad line by its number. Every other exported name is unchanged, and the go line stays 1.27.4.

### Added

- A new package, `jsonl`, a sibling of `write`, on `encoding/json/v2` and `jsontext`. It writes one JSON object per line in RFC 8785's canonical form, as `jsontext.Value.Canonicalize` writes it.
  - Member names are sorted by their UTF-16 code units at every depth, so the bytes do not depend on the order of a struct's fields.
  - `Marshal` and `Writer.Write` refuse a value that is not an object (`ErrNotObject`), a duplicate name (`ErrDuplicateName`), and an integer the canonical form would write with other digits (`ErrInexactInteger`). A refused value writes nothing, and the `Writer` goes on.
  - `Reader.Next` refuses a duplicate name, a blank line (`ErrBlankLine`), invalid JSON, a value that is not an object, a carriage return outside a string, and a line past `MaxLine` (`ErrLineTooLong`; 16 MiB by default). Each refusal is a `*LineError` naming the 1-based line, and it never matches `io.EOF`, so a refusal is never taken for the end of the records.
  - With `Canonical`, a line that is not its canonical form is refused (`ErrNotCanonical`). Member order is checked first, in one pass, and the first name out of order is refused there, naming the byte where it ends. So a deep line out of order costs no more than its length.

### API

The package `jsonl` is added since v0.27.3, with these exported names: the six errors `ErrDuplicateName`, `ErrBlankLine`, `ErrNotObject`, `ErrNotCanonical`, `ErrLineTooLong` and `ErrInexactInteger`; `Marshal`; `LineError` with its fields `Line` and `Err` and its methods `Error`, `Is` and `As`; `ReadOption` with `Canonical`, `Decode` and `MaxLine`; `Reader` with `NewReader`, `Next` and `Line`; and `Writer` with `NewWriter` and `Write`. No exported name is removed, moved or changed. There is no `api/breaks/v0.27.3.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` gains 22 promise rows for `jsonl`, on every system.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 21,804 to 22,207, up 403 (1.85%), all in `jsonl/jsonl.go`. The ceiling moves with it, from 21,804 to 22,207. treesum stays 884 and journal 1,268, their ceilings.

go.mod adds `toolchain go1.27.5` (#164); the go line stays 1.27.4, and no requirement changes.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.27.3 (2026-12-10)

v0.27.3 adds `trusttest.BindRun`, so a test of a nosuid or noexec disk runs as a plain `go test` on Linux, with no `unshare` around it, and can't pass unless its body ran where the disk is mounted. `Bind` and every other exported name are unchanged, and the go line stays 1.27.4.

### Added

- `trusttest.BindRun(t, how, body)` calls `body` with `Bind`'s entry and folder only where `Bind` has mounted, and never in a process that can't mount.
  - On Linux, when the test isn't already in a user and mount namespace it may mount in, it runs the calling test again, alone, in a namespace of its own. That namespace maps only this account's uid and gid, with setgroups denied and `CAP_SYS_ADMIN` alone.
  - The run again's result is the test's own. It records only the test it was run for, never a subtest, and a run again that still can't mount fails rather than running again.
  - It skips, saying why, where the kernel refuses a user namespace, where the test runs as root (whose namespace would map root, where `Bind` never binds), or where `Bind` itself skips.
  - On Linux under CI, every one of those skips is a failure, so a CI run can't pass a test whose body never ran. Off Linux it is `Bind`, then `body`, and since `Bind` mounts on Linux alone, it skips there, under CI too.
  - `Bind` is unchanged.

### API

One exported name is added since v0.27.2, the function `trusttest.BindRun`, and none is removed, moved or changed. There is no `api/breaks/v0.27.2.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 21,444 to 21,804, up 360 (1.68%), all in `trust/trusttest`: 289 in `rerun_linux.go`, the run again on Linux; 47 in `trusttest.go`, `BindRun`'s doc and code and one field of the test hook; 14 in `rerun_other.go`, the run again's stub off Linux; and 10 in `bind_linux.go`, where `Bind`'s refusals to mount fail in the run again rather than skip. The ceiling moves with it, from 21,444 to 21,804. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.27.2.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.27.2 (2026-12-10)

v0.27.2 narrows what `trust.ReadOwned` on Windows counts as another account. The user SID of the process token is no longer one, and every group in the token, and every client a thread impersonates, still is. An elevated process's own file under its profile is now read where it was refused. Unix is unchanged. No exported name is added, removed, moved or changed, and the go line stays 1.27.4.

### Security

- `trust.ReadOwned` on Windows no longer takes the process's own account for another account. The user SID of the process token may hold an allow entry on the file, so an elevated process's own file under its profile, owned by Administrators with the account's own entry inherited, is read where it was refused with `ErrOthersWrite`. The trust goes to that one user SID alone. A thread's impersonation token is never read, so a client a service impersonates is another account, and so is every group in the token: an allow entry with write for the client, Users, Authenticated Users, the logon SID, Everyone or any other group still gives `ErrOthersWrite`, as one for another account does. The cost: the same account unelevated may write such a file too, so a pass with Administrators as the owner does not mean only elevated code wrote it, and `Path` or `Held` with `Who{RootOnly: true}` is the stricter rule. The owner asked for is still the owner, and Unix is unchanged.

### API

No exported name is added, removed, moved or changed since v0.27.1. There is no `api/breaks/v0.27.1.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 21,431 to 21,444, up 13 (0.06%): 7 in `trust`'s `read.go`, 4 in `trust.go` and 2 in `trust_windows.go`, all doc comments but one field and one clause. The ceiling moves with it, from 21,431 to 21,444. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.27.1.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.27.1 (2026-12-09)

v0.27.1 fixes the docs where they said other than what the code does, in `write`, `confine`, `appdirs`, `nowait`, `trust`, `fileid` and `trust/trusttest`. No code a program builds changes: the 14 lint findings in v0.26.0's Windows read of `nowait` are fixed by a lint note or a test's wrapped error, and CI's own checks are tightened, neither of which a program builds. No exported name is added, removed, moved or changed, and the go line stays 1.27.4.

### Fixed

- The docs say what the code does. `write`'s README says `RemoveIn` on Unix removes the name once a last look finds the held file there and a second hash through its descriptor finds what was asked, where it said a change time and size were compared. `confine`'s README names `golang.org/x/text/unicode/norm` among its imports, and `appdirs`'s names `confine`. `nowait`'s doc and README say `Read` on Windows opens by `internal/winapi`'s `OpenFolder`, and that the program configures `Read`'s cap. `trust`'s doc and README name every field of `Who` the program configures. `fileid` and `trust/trusttest` say what they are built on, what they add and what the program configures. `appdirs.Volume`'s doc and README no longer wait on go-files#19, closed as not planned: take `SyncPlaceholder` on macOS and Windows as best effort.

### API

No exported name is added, removed, moved or changed since v0.27.0. There is no `api/breaks/v0.27.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 21,419 to 21,431, up 12 (0.06%), all doc comments: 7 in `trust/trusttest`'s `trusttest.go`, 4 in `fileid`'s `fileid.go`, and 1 in `trust`'s `trust.go`. The ceiling moves with it, from 21,419 to 21,431. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.27.0.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.27.0 (2026-12-09)

v0.27.0 adds `confine.OpenNoWait`, an open beneath a folder that follows a link only while it stays inside the folder and never waits on a pipe, for a name in the program's own tree that may be a link to a file beside it. It adds `filestest.Pipe` and `filestest.PipeIn`, which make a named pipe for a test with no build tag and no `syscall` in the test, and `trust.GroupOf`, an open file's group read on its handle, beside `trust.OwnerOf`, and `trust.OwnerOf` of a nil file now answers an error where it panicked. No exported name is removed, moved or changed, and the go line stays 1.27.4.

### Added

- `confine.OpenNoWait(root, name, flag, perm)` opens a name as `root.OpenFile` does, by `os.Root`'s rule for links rather than `Open`'s: a link at any component that stays inside the root is followed, so `.env -> .env.local` opens `.env.local`, and one that leads outside it, by a relative or an absolute target, or a chain whose last link leads out, is refused matching `ErrOutside`, as is a name that climbs out. The open never waits: on Unix it is made with `O_NONBLOCK`, so a pipe at the name or at the end of a link inside the root opens at once to be read, or is refused at once (`ENXIO`) to be written with no reader; elsewhere it is the plain open, and on Windows a root on a host's pipes is refused first, as by `Open`. A name with `..namedfork` in it is refused, as by every call of `confine`. `Open` still follows no link at all: it is for a name an untrusted hand may have planted a link at, and `OpenNoWait` for a name in the program's own tree that may be a link to a file beside it. Any other error is an `*fs.PathError` of op `open` naming the name, so a missing name matches `fs.ErrNotExist`, and a root already closed matches `fs.ErrClosed` and not `ErrOutside`. That speaks of the open alone: on some systems, macOS among them, a read of a pipe it opened, while a writer holds it and has written nothing yet, may return at once with `EAGAIN` where Linux waits.
- `filestest.Pipe(t, path, perm)` and `filestest.PipeIn(t, root, name, perm)` make a named pipe, a FIFO, for a test of a read that must never wait, so the test needs no build tag and no `syscall` of its own. The pipe has the permission bits of `perm` less the umask, and nothing writes it, so a read-only open with `O_NONBLOCK` opens it at once and reads to its end. `Pipe` makes it at a path by `mkfifo`. `PipeIn` opens the folder of `name` through `root`, by `os.Root`'s rule for links, and makes the pipe at that folder's handle by `mkfifoat` on Linux, NetBSD and OpenBSD. On macOS and FreeBSD, where `golang.org/x/sys` holds no `mkfifoat`, it makes the pipe by the folder's path and then checks from the folder's handle that the pipe is there, and fails the test before anything is made in a root opened by a path that is not absolute, which a change of the working folder would send elsewhere. Each fails the test, saying the path or the name, for a name already there, a link among them, or a missing folder. `PipeIn` also fails it for a name that is absolute, climbs out by `..` or leads outside the root through a link, and checks the name before anything else on every system. On Windows, which keeps its named pipes on a device of their own and not in a folder, each skips the test with a reason that names Windows.
- `trust.GroupOf(f)` is the group of an open file or folder, read on its descriptor and never by a name, as `OwnerOf` reads its owner, so a program that checks a file's group names no `syscall` of its own. On Unix it answers the gid with `ok` true, and an error with `ok` false where the descriptor cannot be read, a closed file's among them, and an error matching `os.ErrInvalid` for a nil file. Windows gives a file no gid, and there `ok` is false and the error nil, with nothing read. Like `OwnerOf`, it judges nothing.

### Fixed

- `trust.OwnerOf(nil)` answers an error matching `os.ErrInvalid`, with nothing read, where it panicked on reading the nil file's name. `GroupOf(nil)` answers the same on Unix, with `ok` false.

### API

Four exported names are added since v0.26.0: the function `confine.OpenNoWait`, the functions `filestest.Pipe` and `filestest.PipeIn`, and the function `trust.GroupOf`. None is removed, moved or changed. There is no `api/breaks/v0.26.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` adds 14 lines, 6 for `confine`, 5 for `filestest` and 3 for `trust`, and removes none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 21,165 to 21,419, up 254 (1.2%): 171 in `filestest`, for `Pipe` and `PipeIn` and the per-system files that make the pipe; 53 in `confine`, for `OpenNoWait`; and 30 in `trust`, for `GroupOf` and the check of a nil file in `OwnerOf` and `GroupOf`.

go.mod is unchanged since v0.26.0.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs. macOS on amd64 and Linux on 386 and arm are built or vetted there and not tested, and FreeBSD and NetBSD are linted alone, as the README's Platforms section says.

## v0.26.0 (2026-12-07)

v0.26.0 adds the `update` package, whose `JSON` reads a small JSON file, hands it to the program's change and writes it back under one lock, and `trust.RootOwners`, the owners trust's walk takes as root. `confine.MkdirGroup` now takes a group past the 16 that `getgroups` answers on macOS, as the kernel does, and on Linux refuses a folder that carries an NFSv4 or CIFS access list with the new `confine.ErrUnreadList`. `trusttest.Deny` on Windows puts back what it read when its set fails partway, and walks the folder a junction names. On Windows `nowait.Read`, and `update.JSON` through it, open by an open that asks for identification alone, so a named pipe's server reached through a link over a host's pipes share may no longer act as the caller. No exported name is removed, moved or changed, and the go line stays 1.27.4.

The tests and checks ran in CI on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone), in the run of pull request #145 (run 47871810494) at the head whose tree is the tagged commit's tree. The release checks, `task release`, run at the tag.

### Added

- A new package, `update`, whose `JSON` reads a small JSON file, hands it to the program's change and writes it back, all under `lock.Wait` on `<path>.lock`, so two processes that change one file at once each see what the other wrote and neither change is lost. A missing file is the type's zero value. A file that is empty, cut short, not JSON, null, a value the type cannot hold or with more after its value is refused with `ErrTorn` and its path, and nothing is written. The file is written by `write.File` with the options the program hands it, indented by two spaces with a newline after it, and only when the change answers true and no error; `JSON` answers whether it wrote. A field the type does not hold is dropped at the next write. A panic in the change lets the lock go and goes on up, and a context that ends while another holds the lock fails as `lock.Wait` does. An empty path is refused.
- `trust.RootOwners()` is the owners `Path`, `ReadOwned` and `Held` trust as root whatever `Who` says, in the form `Account` and `OwnerOf` give: `uid:0` on Unix, and Administrators (`S-1-5-32-544`), SYSTEM (`S-1-5-18`) and TrustedInstaller's service SID on Windows. It is the list the walk itself reads, so a caller that judges an owner by it never keeps a list of its own that drifts from trust's, and each call answers a slice of the caller's own.

### Changed

- `confine.MkdirGroup` on Linux refuses a folder whose handle carries an NFSv4 list (`system.nfs4_acl`) or a CIFS one (`system.cifs_acl`) with the new `confine.ErrUnreadList`, which matches `ErrOutside` and names the attribute, before the folder is given the group or any group bit, as it refuses a POSIX list. confine does not read such a list, which may give the folder to an account its mode does not. A mount that keeps such lists answers one for every folder, so `MkdirGroup` makes no folder for a group there.

### Fixed

- `trusttest.Deny` on Windows puts back what it read when its set of the empty list fails. A set that failed partway through passing the list on left the folder, and each name beneath it already given the list, unreadable, with no put registered to undo it. `Deny` now puts back the list of the folder and of each name beneath it, each only on the file it was read from, and fails the test saying both the failure and that the lists are put back, or why one could not be.
- `confine.MkdirGroup` on macOS takes a group this account is in past the 16 `getgroups` answers. It checked membership with `os.Getgroups`, which there answers at most 16 groups, so an account in more was refused a group it is in, matching `fs.ErrPermission`, though the kernel would let it give the folder to it. A group past the effective group and those 16 is now looked up as the kernel looks it up, in the groups the directory service has the account of the effective uid in (`getgrouplist`, by `os/user` without cgo); a directory that cannot be read refuses the group with its error. A program built with `osusergo` reads `/etc/group` there, not the directory service, and takes the 16 alone, as before.
- `trusttest.Deny` on Windows of a path that is a junction to a folder puts back the list of each name in that folder. The set follows the junction, so the folder it names took the empty list and passed it on to its names, but the walk that reads those names first started at the junction itself, which go 1.23 and later no longer resolve as a link, and read none of them, so a file whose list was only inherited stayed unreadable after the test. The walk now starts at the folder the handle `Deny` reads the list on names, as `GetFinalPathNameByHandle` gives it.

### Security

- On Windows, `nowait.Read` opens its file by an open that asks for identification alone, `SECURITY_SQOS_PRESENT` with `SECURITY_IDENTIFICATION`, and no longer by `nowait.Open`'s, which asks for no quality of service, so that the system's default, impersonation, applied: a level at which a server may act as the caller with every right its account holds. Where a link at the name leads to a pipe over a host's pipes share, `\\host\pipe\<name>`, the old open gave the pipe's server the caller's token at impersonation as it opened, though `Read` writes nothing; the new one gives it identification, at which it may learn who the caller is and act as it in nothing. Where a link at the name leads to a pipe of this host, `\\.\pipe\<name>`, the old open, which writes nothing, gave the server no token, held or closed, and the new one gives it the caller's identity at identification, as go-files' other opens do. `Read` still follows a link, refuses what is not a regular file with `ErrNotRegular`, and refuses a name that is not a clean absolute path as `Open` does. It opens a path of 248 UTF-16 units or more by its `\\?\` form, which matters on a system before build 15063, Windows Server 2016 among them, where `os.Open` passed the same form; from that build Go's runtime marks the process long-path aware, and `os.Open` passed no prefix. Its open shares read, write and delete, and asks the system to leave a file's data in remote storage, the flag being one bit with `FILE_FLAG_OPEN_NO_RECALL`. `nowait.Open` is unchanged, and its doc says what it asks.
- On Windows, `update.JSON` reads its file by `nowait.Read`, so its read asks for identification alone too, and gives a named pipe's server reached through a link at the path what `Read`'s does. A link at the path to another host's share is still followed, and the read connects to that host and authenticates the caller to it, which the level asked does not bound, so its doc, and the package docs of `update` and `nowait`, tell a caller that does not own the folder to judge the path with `trust` first.

### API

Four exported names are added since v0.25.1: the package `update`, with the function `update.JSON` and the error `update.ErrTorn`; the function `trust.RootOwners`; and the error `confine.ErrUnreadList`. None is removed, moved or changed. There is no `api/breaks/v0.25.1.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` adds 19 lines, 12 for `update`, 3 for `confine`, 2 for `trust` and 2 for `internal/winapi`, the rows of `nowait.Read`'s and `update.JSON`'s reads through a link to a pipe, and removes none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 20,762 to 21,165, up 403 (1.9%): 134 in `update`, for `JSON`; 104 in `confine`, for `MkdirGroup`'s membership on macOS and its read of NFSv4 and CIFS lists on Linux; 50 in `trust/trusttest`, for `Deny`'s put-back after a failed set, its walk through a junction and its skip's message; 50 in `internal/winapi`, for `OpenFolder`'s long-path form and its doc; 48 in `nowait`, for `Read`'s open on Windows and its doc; and 17 in `trust`, for `RootOwners`. The ceiling moves with it, from 20,762 to 21,165. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.25.1.

## v0.25.1 (2026-12-06)

v0.25.1 fixes `trusttest.Deny` of a folder on Windows, which left the names beneath the folder unreadable after the test. Windows passes the empty list `Deny` sets on to every name the folder holds, and v0.25.0 put back the folder's own list alone. `Deny` now puts back the list of each name beneath it too, each only on the file it was read from, with its auto-inherited mark where it had one, and a test may deny a name and then the folder that holds it. No exported name is added, removed, moved or changed, and the go line stays 1.27.4.

The release checks, `task release`, ran in CI on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone), at commit f311c8917cd520dd7282a0aafc83446e424f7137 (run 47651626179), whose tree differs from the tagged commit's only in the changelog; the tests and checks ran at the tagged commit.

### Fixed

- `trusttest.Deny` of a folder on Windows puts back the access list of each name beneath it, as well as the folder's. Windows passes the empty list `Deny` sets on to the names a folder holds, and the put set back the folder's list alone, so a file whose list was only inherited stayed unreadable to its owner after the test. `Deny` now reads the list of each name beneath the folder before it changes anything, a link's own for a link, and after the test puts each back as it was, its auto-inherited mark too. Each list, the folder's as well, goes back only on the file it was read from: a name removed and made again, or reached through a link or junction put on the way to it, is not given it, and the test fails naming it. A name beneath whose list `Deny` cannot read fails the test before anything changes. A name beneath that a `Deny` of its own already holds is read as that `Deny` left it, and each `Deny` puts back what it holds, so a test may deny a file and then the folder that holds it.

### API

No exported name is added, removed, moved or changed since v0.25.0. There is no `api/breaks/v0.25.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` is unchanged.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 20,554 to 20,762, up 208 (1.0%), all in `trust/trusttest`: 201 in `trusttest_windows.go`, for the read and the put of each name beneath a denied folder, and 7 in `Deny`'s doc in `trusttest.go`. The ceiling moves with it, from 20,554 to 20,762. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.25.0.

## v0.25.0 (2026-12-06)

v0.25.0 adds `trusttest.First` and `trusttest.Held`, the plain-token step for a program's tests. A program's test package gives `First` to `testkit.Main` as `testkit.Before(trusttest.First)`, and before any test it disables `SeBackupPrivilege` and `SeRestorePrivilege` where the process's token has them enabled, as a hosted Windows runner's elevated token does. With either enabled, a name `Deny` keeps out is opened still, so `Deny`'s tests skipped there; on the plain token they run and hold. Elsewhere `First` changes nothing. A token it cannot make plain ends the run with code 1 before any test, and nothing is skipped. `Held` fails a test whose process `First` did not make plain. These are the step go-files' own tests take. No exported name is removed, moved or changed, and the go line stays 1.27.4.

The release checks, `task release`, ran in CI on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone), at commit 124f83118815f6ea61fb21791f3166ed6fb19dc2 (run 47617159024), whose tree differs from the tagged commit's only in the changelog; the tests and checks ran at the tagged commit.

### Added

- `trusttest.First` is the step a test package's `TestMain` gives `testkit.Main` as `testkit.Before(trusttest.First)`: before the process is isolated and before any test, it disables `SeBackupPrivilege` and `SeRestorePrivilege` in the process's token where they are enabled, as a hosted runner's elevated token has them, and every process a test starts takes the token as it is left, so on Windows a name `Deny` keeps out stays out and `Deny` no longer skips there. The token is read again after the change, and either privilege still enabled is an error. Elsewhere it changes nothing. A token it cannot make plain ends the run with code 1 and the reason before any test, and nothing is skipped. `trusttest.Held(t)` fails a test unless `First` made the token plain in its process, so a package whose `TestMain` leaves `First` out is told so by its own test. `Held` checks that `First` ran, not when, and reads no token: `First` disables the two privileges and does not remove them, so code under test that enables either again still passes `Held`. `trusttest` does not import go-testkit: `First`'s signature is the function `testkit.Before` takes. These are the step go-files' own tests take.

### API

Two exported names are added since v0.24.0, the functions `trusttest.First` and `trusttest.Held`, and none is removed, moved or changed. There is no `api/breaks/v0.24.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` adds two lines, for the test of `First` and `Held` in `trusttest`'s own package and the test that sees `Held` fail in a program's test process whose `TestMain` ran no `First`, and removes none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 20,524 to 20,554, up 30 (0.1%), all in `trust/trusttest`: 28 in `plain.go`, for `First` and `Held`, and 2 in its package doc. The ceiling moves with it, from 20,524 to 20,554. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.24.0.

## v0.24.0 (2026-12-06)

v0.24.0 adds `confine.MkdirGroup`, for a folder that this account and one named group reach and no other account does, as a service's socket folder that one group of clients connects through. It makes each missing folder of a name as `Mkdir` does, gives each folder it makes the group and a mode of `0o750` or `0o710`, and answers the last as a root. The group is checked before anything is made: a name no group has, a group this account is not in, and any other mode are each refused. On Unix the group and mode are set on the handle of the folder opened and checked, never by name, and the group is read back before any group bit is set; on Linux a folder that holds a POSIX access or default list is refused. On Windows each folder is made with the owner-only list and one entry for the group, inherited by nothing inside. A group every account is in gives the folder to every account. No exported name is removed, moved or changed, and the go line stays 1.27.4.

The release checks, `task release`, ran in CI on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone), at commit 82d5f5b681d16e8a6980488a67f5a2212138f275 (run 47582376983), whose tree differs from the tagged commit's only in the changelog; the tests and checks ran at the tagged commit.

### Added

- `confine.MkdirGroup(root, name, group, perm)` makes each missing folder of a name as `Mkdir` does, for this account and one named group alone, and answers the last as a root. The group is looked up by `os/user.LookupGroup` on every system; a name no group has is refused matching `fs.ErrNotExist`, and a group this account is not in matching `fs.ErrPermission`, each naming the group, before anything is made. On macOS `os.Getgroups` answers at most 16 groups, so a group this account is in beyond them is refused that way too. `perm` is `0o750` or `0o710`, and any other, or the name `.`, is `fs.ErrInvalid` before anything is made. A group every account is in, as `Users`, `Authenticated Users` or `Everyone` on Windows or `users` on Unix, gives the folder to every account. On Unix each folder is made with the owner's bits alone and then given the group and `perm` on the handle of the folder opened and checked, never by name, so a folder swapped in after the open is never given the group; the group is read back from the handle, and any other gid, as a mount that answers nil to a chown it does not make leaves, is refused with `ErrOutside` before any group bit is set; a setgid bit taken from the folder above is kept. On Linux a folder that holds a POSIX access or default list, one made under a default list or the last there already, is refused with `ErrOutside` before any group bit is set; other Unix systems' lists are not read. On Windows each folder is made with the owner-only list and one entry for the group (read, list and traverse for `0o750`, traverse alone for `0o710`), inherited by nothing inside, read back from the make's handle; a volume with no access lists is refused with `ErrNoAccessList`. A folder above the last that is there already is taken as it is and must let the group search; the last, there already, is taken only when it is this account's and already as the call makes one, and is otherwise refused with `ErrOutside` and left as it was.

### API

One exported name is added since v0.23.0, the function `confine.MkdirGroup`, and none is removed, moved or changed. There is no `api/breaks/v0.23.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` adds nine lines, for the tests of `MkdirGroup` (its mode, its group's lookup and membership, the group and mode of each folder it makes, the last folder there already, the group set on the folder opened and read back from its handle, the list read back on Windows, and two live rows on Linux with two other accounts), and removes none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 20,100 to 20,524, up 424 (2.1%): 381 in `confine` and 43 in `internal/winapi`, for `MkdirGroup`. The ceiling moves with it, from 20,100 to 20,524. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.23.0.

## v0.23.0 (2026-12-05)

v0.23.0 adds `trust.Who.OverflowAbove`, for a program that runs on Linux in a rootless container's or a sandbox's own user namespace, where the folders above the home show as the kernel's overflow account. Set to the home folder, it trusts that account as owner on `/` and on each folder above the home, and on no other name: not the home, nothing below it, no other home. A folder above the home that only it lets pass, and that its group may write, is refused whatever `Who.Group` answers. What it cannot tell apart: in such a namespace every host account the map leaves out shows as the overflow account, so a folder above the home that a host account other than root owns, and that neither its group nor others may write, passes; and where a privileged parent is itself a user namespace, its id 0 need not be host root, and it may map host root under another id. `Who.Overflow` now also refuses a `uid_map` that maps host root under any id. `filestest.CopyTree` no longer flushes what it copies. No exported name is removed, moved or changed, and the go line stays 1.27.4.

The release checks, `task release`, ran in CI on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone), at commit 051126eecfbbc55b3bc7430c16f1b99cc272c877, whose tree differs from the tagged commit's only in the changelog; the tests and checks ran at the tagged commit.

### Added

- `trust.Who.OverflowAbove` names a home folder above which the folders show as the kernel's overflow account, as in a rootless container's or a sandbox's own user namespace, and trusts that account as owner on `/` and each folder strictly above the home, matched by whole names, and on no other name: not the home, nothing below it, no other home. The mode bits are judged as without it, but a folder above the home that it alone passes, and that its group may write, is refused with `ErrOthersWrite` whatever `Who.Group` answers, since the overflow group stands for every group the namespace leaves out; the spelling is not resolved. It applies on Linux alone, in a user namespace whose `uid_map` maps neither root, nor host root under any id, nor the overflow id, where this account is not the overflow account, and elsewhere adds nothing and is no error; a program may set it. It trusts every folder above the one it names, so name the home itself and nothing deeper. In such a namespace every host account the map leaves out shows as the overflow account, so a folder above the home that a host account other than root owns, and that neither its group nor others may write, passes; and where a privileged parent is itself a user namespace, its id 0 need not be host root, and it may map host root under another id. A value that is not absolute and clean is refused with `fs.ErrInvalid` on every system. `ReadOwned` takes it from each `Who`, and `Held`, which walks no folder above its file, trusts nothing by it.

### Changed

- `trust.Who.Overflow` now also refuses, with `ErrOverflow`, a `uid_map` that maps host root under any id.
- `filestest.CopyTree` flushes nothing, folder or file, where `confine.CopyTree` flushes the folder above each folder it makes: the same walk, refusals and modes, and a power cut may lose the copy, as it loses the test that made it. `confine.CopyTree` is unchanged, and no name is added.

### API

One exported name is added since v0.22.1, the field `trust.Who.OverflowAbove`, and none is removed, moved or changed. There is no `api/breaks/v0.22.1.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` adds five lines, for the tests of `Who.OverflowAbove`, of `ReadOwned` and `Held` with it, and of the copy that flushes nothing, and removes none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 19,986 to 20,100, up 114 (0.6%): 82 in `trust` for `Who.OverflowAbove`, and 26 in `confine` and 6 in `filestest` for the copy that flushes nothing. The ceiling moves with it, from 19,986 to 20,100. treesum stays 884 and journal 1,268, their ceilings.

go.mod is unchanged since v0.22.1.

## v0.22.1 (2026-12-03)

v0.22.1 fixes one bug in `journal`: each step of a `Change`, and each file a roll back puts back, is now written in the folder its read went through. No exported name is added, removed, moved or changed, and the go line stays 1.27.4.

The release checks, `task release`, ran green in CI on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone), at commit 413245439ca42fb9ece7543ad6be3dc5be99af71, which has the same Go code. At the tagged commit they ran green on Linux and Windows, and their macOS job failed (run 47062650899). The tests and checks ran green at the tagged commit.

### Fixed

- `journal`: each step of a `Change`, a `Replace`, an `Append` or a `Remove`, reads and writes its file in one folder, held from the read to the write, and so does each file `RollBack`, `Recover` or `Undo` puts back. A name that leads through a link at any of its folders is refused matching `confine.ErrOutside`, and so is a name with a folder on a system that cannot open a folder with no link followed. Nothing is written where the link was there by the step's last look before its write; where it came after that look, the file is written in the folder the step held, under that folder's new name, and a file a roll back puts back is not put back until its name leads to that folder again.

### API

No exported name is added, removed, moved or changed since v0.22.0. There is no `api/breaks/v0.22.0.txt`, so the API check allows no breaks on darwin, linux or windows. `api/contract.txt` adds five lines, one for each of journal's new tests of these refusals, and removes none.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count stays 19,986, the ceiling, and treesum stays 884, its ceiling. journal goes from 1,163 to 1,268, up 105, for the folder each step and each put-back holds; its cap moves from 1,200 to that count, 1,268, up 68 (5.7%), and moves as the ceiling does from now on.

go.mod is unchanged since v0.22.0.

## v0.22.0 (2026-12-03)

v0.22.0 adds a new package, `journal`, which changes several files as one, and a new package, `fileid`, which gives an open file's identity. It adds `confine.ResolveVia`, `nowait.Read`, `write.KeepAside`, `treesum.TreeSize` and `trust.OwnGroupContext`. It closes a folder swap in `confine`'s makes on Windows, refuses a `CopyTree` link whose way leaves src, names `write.IfHolds`'s limit on Windows and reads every Windows security descriptor at its own length. It fixes four bugs. No exported name is removed, moved or changed, and the go line stays 1.27.4.

The release checks, `task release`, ran in CI at the tagged commit on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone).

### Added

- The new package `journal` changes several files beneath an `os.Root` as one.
  - Its names: `Open`, `Journal.Begin`, `Runs`, `Recover`, `Undo` and `Forget`; `Change.Replace`, `Append`, `Remove`, `Done` and `RollBack`; the options `Mode`, `Shared`, `KeepMode`, `KeepOwner` and `IfHolds`; the types `Run` and `Kept`; and `ErrOpen`, `ErrChanged`, `ErrJournal`, `ErrVersion` and `ErrDone`.
  - Each file's old bytes are kept and each step is journalled, as JSON Lines with a version, before it is made. So a run is either done, all-new, or rolled back, all-old, by the caller or, after a crash, by `Recover`. A run said done can be taken back with `Undo`.
  - A file another hand changed is never written over, and a copy whose bytes differ from its record is never put back. A journal folder another account may read or write is refused.
  - `journal/README.md` holds the format, the promises and what is not promised.
- The new package `fileid`: `fileid.Of` gives an open file's identity as an `ID` a program can keep and compare: the device and inode on Unix, and the volume serial number and 64-bit file index on Windows. A Windows file whose index is zero or all-ones, as on a WebDAV drive, is refused with `fileid.ErrNoFileIndex`, the same value as `write.ErrNoFileIndex`.
- `confine.ResolveVia(path, folder)` is `Resolve` with `folder(name, info)` called at each folder the walk looks in, once each, in the order reached.
  - The folders are the top of the volume and each folder below it, each link's or junction's own folder, each folder a target leads to and each a `..` returns to, and the answer where it is a folder, never where it is a file or missing. So a path spelled from outside a tree, through a link to a link in the tree back out, hands out the tree's folder.
  - `info` is the `Stat` of a handle the walk holds on the folder, so `os.SameFile` compares it with a later look.
  - The walk looks at each name from a handle on the folder it is in, opened from the handle of the folder above, from the top of the volume down. So the folder handed out is the one whose names it read, and a folder renamed or swapped for a link between the look and the walk going in is refused with `ErrChanged`. A host alone, `\\host\`, is neither opened nor handed out.
  - A folder reached again by any spelling is not handed out again. Each folder handed out is held open until `ResolveVia` returns, so one removed during the walk keeps its file ID, and no folder made after it is passed over as the same folder.
  - An error from `folder` ends the walk and is answered as it is. Every refusal of `Resolve`'s holds, and a folder on a Windows volume with no file index is refused with `ErrNoFileIndex` before it is handed out.
  - A folder may be renamed or replaced after it is handed out. A caller that holds the folders opens each and compares it by `os.SameFile`, or judges each with `trust.Path`.
  - It works alike on Linux, macOS and Windows, a Windows junction taken as a link. `Resolve` is unchanged.
- `nowait.Read(name, limit)` reads a regular file by its path, capped, and never waits.
  - It opens as `nowait.Open` does: read-only, a clean absolute path, a link at any component followed. On Unix it adds `O_NOCTTY`, so a terminal at the name never becomes the caller's controlling terminal.
  - By the handle's own `Stat`, it refuses anything but a regular file with `nowait.ErrNotRegular`, and reads nothing from it: a pipe or a link to one, a folder, a device. A socket at the name is refused by the open on Unix.
  - A file longer than `limit` is refused whole with `nowait.ErrOverCap`, told by reading `limit+1` bytes. A file of exactly `limit` bytes is answered. A negative `limit` matches `fs.ErrInvalid`.
  - `nowait` still imports the standard library alone.
- `write.KeepAside(n)` is a `LogOption` for `Append`, `AppendAfter` and `LogWriter`: a log keeps n old logs, not one.
  - The first is at `Aside`'s name, which then ends in `.1`, and the others at the same name ending `.2` to `.n`.
  - Before a full log moves aside, under `Append`'s hold, the old logs move one name on into the first free name, or over the oldest, which is dropped. Every move but the one over the oldest is `confine.RenameNoReplace`'s, so a crash in the middle loses no old log, and the next move finishes it.
  - These are refused before anything is opened, matching `fs.ErrInvalid`: a count under 1, `KeepAside` with `Unbounded`, an `Aside` not ending in `.1` for n over 1, and a name among the n that cleans to the log's.
  - A program no longer moves its last old log on itself before it calls `Append`.
- `treesum.TreeSize(root, name, maxEntries)` answers what a folder tree holds on the disk, as a `Usage`: its space, its length, its entries and its newest time. It walks by handle as `Sum` walks: a file with several names is counted once, a sparse file by what it holds, a link, a FIFO or a device is never opened, and a mounted volume is not walked. A tree over its cap is refused with `ErrTooMany` and what it counted.

### Changed

- `write.RemoveIn`'s doc and README row now say what it answers on Windows for a file mapped for write before the call: the open that holds the file to hash and remove it is refused as in use, before any hash, and the file stays. The behaviour is unchanged.
- `write.Append`'s doc now says what Windows answers, as its native run shows for `lock.Take`. With `lock.Take` held on an empty or one-byte log, or `lock.Wait`, `lock.TakeIn` or `lock.WaitIn`, which take the same lock of the first byte, `Append` fails at once with `ERROR_LOCK_VIOLATION`. It is neither let in nor kept waiting, and its line is not written. Earlier notes said this was not yet seen on a run. The behaviour is unchanged.
- Windows on arm64 is now tested, on `windows-11-arm`, without the race detector, as Go has none there. It was built and vetted only.
- For contributors only: the API check runs go-testkit's apigate v0.13.0, and `gate/api.sh` is gone. A test fails when a process it started outlives it, and a run fails when one outlives the run. The library is unchanged.

### Fixed

- On Windows, `confine.RemoveAll` and `confine.RemoveAllOwned` wait longer on a folder whose remaining names are all delete-pending: about 10.2 s (waits of 5 ms, each twice as long, up to 5120 ms), where it was about 635 ms.
  - On a loaded machine the other sweep's handle closed after the shorter window, and two sweeps of one tree at once answered "The directory is not empty.".
  - The wait still ends, and after it the removal is refused with the system's own error, as before. Every other retry, of a file another process holds, keeps its 635 ms.
- `appdirs.AccountHome` on iOS built with `osusergo` is `ErrNoAccountHome`, as on macOS, and no longer reads `/etc/passwd`, which does not hold iOS's accounts. A test now holds the build split: for every target the go command knows, with cgo on and off and with `osusergo`, exactly one of `AccountHome`'s lookups is built.
- `confine.CopyTree` makes a link again by each name as `src`'s folders hold it, not as the link spells it. A link spelt `SUB/f` to `sub/f` on a volume that ignores case, or spelt in another form of a name on one that ignores that, was made as `<dst>/SUB/f`, so a copy onto a volume that does not ignore it held a link to nothing.
- On macOS, `appdirs.Volume` finds an unmarked `Library/CloudStorage` or `Library/Mobile Documents` folder by identity, not by spelling.
  - A match is a folder of the path that is the same file, by device and inode, as its folder's `CloudStorage` or `Mobile Documents` entry, in a folder that is the same file as its own folder's `Library` entry.
  - Before, the names were matched by Go's simple case folding. A spelling APFS or HFS+ takes for the same folder, but the simple folding does not, read `Local` below an unmarked provider folder, where the system's own spelling reads `Unknown`. A ligature for `st` (U+FB05, U+FB06) is one such spelling.
  - Now every spelling the volume takes for those folders reads `Unknown`. A missing entry is no match, and an entry that is there and cannot be read is `Unknown`.
  - On a volume that matches names by their bytes, a folder of those names in another case is no longer taken for the provider's.

### Security

- On Windows, `confine.Mkdir`, `MkdirPrivate`, `MkdirFresh` and `CopyTree` judge each folder they make by the make's own handle, and hold the folder at its name until it is answered, as `MkdirShared` does since v0.21.0.
  - Before, the make's handle was closed at once, so between the make and the open another folder could be renamed in at the name. An empty owner-only folder of the calling account, made elsewhere, has the same access list as the made folder. So it passed the check and was answered, and what the caller then made in it was open to the swapping account through a handle it kept on it.
  - The folder is now made by one `NtCreateFile` that returns its own handle and doesn't share delete, so it can't be renamed away or removed while it is judged. Its owner, access list and emptiness are read from that handle, and the folder opened by name must be that very folder, or it is refused with `ErrOutside`.
  - A folder already at a path component is taken as it is. Unix is unchanged.
- `confine.CopyTree` refuses a link whose way follows a link outside src, though it ends in src, matching `ErrOutside`.
  - Before, a link judged only by where it ended was made again: `src/a` to `/elsewhere/hop`, with `hop` back to `src/real`, was copied as a link to `real`. So a link outside src that another account may hold picked which name inside the copy the link was made to.
  - A link on the way to src's own Name, as `/var` on macOS, is still followed, as the caller follows it in naming src, but only as the same link in the same folder, each by file ID. A hard link of it in another folder is refused.
  - The way is walked as `ResolveVia` walks it, each folder held open from the one above and judged by its handle. So a folder on it renamed, or swapped for a link, as the walk goes into it is refused with `ErrChanged`.
  - Where src holds a link, `ResolveVia`'s refusals of a way are `CopyTree`'s: on Windows a name that ends in a dot or a space, matching `ErrOutside`; on NetBSD and the systems with no `O_SEARCH`, a folder this account may search but not read, matching `fs.ErrPermission`; on Linux an automount point with nothing mounted on it yet, with `ErrChanged`, which a second call passes while it stays mounted.
  - Each link is judged in src's folder by the root's own handle, never by the folder at src's `Name`. So src renamed aside during the copy, and another folder put at its `Name`, picks no link's name.
  - Limit: on Unix, a link on src's own way, as `/var` on macOS, is looked at and then read by its name, in two calls, so an account that may write the folder holding it may swap it between them.
  - `confine.Below` is unchanged.
- On Windows, `write.IfHolds` names its limit between a rename try's look and its rename. No sound close exists on NTFS or ReFS: no rename there refuses unless the file it replaces is a given one, and the held file shares delete, as the POSIX rename over it needs. So after the rename, a try can't tell the held file replaced from one removed or replaced by another program first.
  - In that moment another program can rename its own file over the name, move the held file away and put another there, or remove the held file. The rename then replaces what is at the name, or makes the name again, with nil answered.
  - The same share lets another program open the held file in that moment with the disposition FILE_SUPERSEDE, which asks for delete, not write, and empties it in place, as CI shows on NTFS. The rename replaces the emptied file, with nil answered.
  - A store through a view mapped writable is held, as CI shows on NTFS. A writable section on the file, with a view of it mapped or not, denies the try's open as a handle open to write does, and none can be made while the try holds the file.
  - The doc's "is gone, is refused" now says "at a look". Nothing in the code changed; the doc, the README row and tests holding each of these say so.
- `trust.OwnGroupContext(ctx)` answers the running account's primary group as `OwnGroup` does. On a Linux host whose `nsswitch.conf` names `systemd` for `passwd` or `group`, it reads systemd's userdb as well, by `ctx`'s deadline.
  - It reads every `.user`, `.group` and `.membership` drop-in of `/etc/userdb`, `/run/userdb`, `/run/host/userdb`, `/usr/local/lib/userdb`, `/usr/lib/userdb` and `/lib/userdb`, masked or not, and each of the seven services systemd ships under `/run/systemd/userdb`.
  - Any record of any source that gives the gid or the name to another account or member answers `ok` false. The account and its group must each be found where the system's own lookup finds them: a line of the files, the drop-in named by its id and first in order, or a service nss-systemd asks.
  - Each of these answers `ok` false: a folder above a drop-in, a link's target or a socket's folder that its group can write; a drop-in others can write; an unknown service; a socket or peer not root's; an error or a reply not asked for; Machine's or NamespaceResource's records of another shape than systemd gives them; a record with no uid or gid; the group's own `.group-privileged` unreadable or with a password; and the deadline passing.
  - A context with no deadline answers `ok` false and reads nothing. `initgroups` and `subid` still name `files` alone.
  - `OwnGroup()` is unchanged: it reads no userdb and answers `ok` false wherever `systemd` is named. Off Linux, `OwnGroupContext` answers `ok` false and reads nothing.
- On Windows, go-files reads every security descriptor at its own length.
  - golang.org/x/sys v0.50.0's `GetSecurityInfo`, `GetNamedSecurityInfo`, `SecurityDescriptorFromString` and `BuildSecurityDescriptor` copy the descriptor the system allocates at no fewer than 40 bytes, so they read past the end of a shorter one. A null access list's descriptor is 20 bytes, and a short owner's 32 to 36.
  - On windows/arm64, where the system's allocation can end at a page's edge, `trust.Check` of such a path could fault, as could the checks `confine` and `write` make of an owner and an access list.
  - go-files now reads each descriptor through advapi32 itself and copies it at `GetSecurityDescriptorLength`'s length, until go.mod pins an x/sys whose copy reads no further.

### API

No exported name is removed, moved or changed since v0.21.0. There is no `api/breaks/v0.21.0.txt`, so the API check allows no breaks on darwin, linux or windows.

Two promises in `api/contract.txt` are reworded for `appdirs.Volume`'s match by identity, and their v0.21.0 lines are in `api/breaks/v0.21.0.contract.txt`. `TestDarwinSyncRule` no longer promises a provider folder of those names in any case: on a volume that matches names by their bytes, one in another case is none. `TestVolumeReadsAProviderFolderUnknownInEachSpelling` holds every spelling the volume takes for one folder, where it held three.

Added, as `experimental`:
- the package `journal`: `Open`, `Journal` with its methods `Begin`, `Runs`, `Recover`, `Undo` and `Forget`, `Change` with its methods `Replace`, `Append`, `Remove`, `Done` and `RollBack`, `Option`, `Mode`, `Shared`, `KeepMode`, `KeepOwner`, `IfHolds`, `Run`, `Kept`, `ErrOpen`, `ErrChanged`, `ErrJournal`, `ErrVersion` and `ErrDone`;
- the package `fileid`: `Of`, `ID` and `ErrNoFileIndex`;
- in `confine`: `ResolveVia`;
- in `nowait`: `Read`;
- in `write`: `KeepAside`;
- in `treesum`: `TreeSize` and `Usage`;
- in `trust`: `OwnGroupContext`.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/` and `journal/`. The count goes from 17,445 at v0.21.0 to 19,986, up 2,541 (14.6%), and 19,986 is the ceiling. treesum goes from 548 to 884, its ceiling. journal is a new package, counted apart at 1,163 under a cap of its own of 1,200.

| Package | v0.21.0 | v0.22.0 | Change | For |
|---|---|---|---|---|
| `trust` | 4,869 | 6,036 | +1,167 | `OwnGroupContext` and systemd's userdb |
| `confine` | 5,436 | 6,267 | +831 | `ResolveVia`; `CopyTree`'s and `Below`'s held walk; the Windows makes by handle |
| `internal/winapi` | 1,068 | 1,254 | +186 | each security descriptor read at its own length |
| `write` | 2,830 | 2,961 | +131 | `KeepAside` |
| `fileid` | | 96 | +96 | the new package |
| `nowait` | 47 | 140 | +93 | `Read` |
| `appdirs` | 1,684 | 1,738 | +54 | `Volume` by identity; iOS's `AccountHome` |
| `lock` | 1,101 | 1,084 | -17 | the Windows index checks written once |
| `filestest` | 296 | 296 | 0 | |
| `splice` | 114 | 114 | 0 | |
| `treesum` (apart) | 548 | 884 | +336 | `TreeSize` |
| `journal` (apart) | | 1,163 | +1,163 | the new package |

## v0.21.0 (2026-12-01)

v0.21.0 adds a way to tell whether a lock is held without taking it, a counted lock, two options for logs, and a way to find the running account's own group. On Windows it narrows a race in `write.IfHolds` between a rename's check and the rename, within the limits under Security, and closes a folder swap in `confine.MkdirShared`. It fixes three bugs. No exported name is removed, moved or changed, and the go line stays 1.27.4.

The release checks, `task release`, ran in CI at the tagged commit on Linux, macOS and Windows, on amd64 and arm64 (macOS on arm64 alone).

### Added

- `lock.Probe(path, note)` and `lock.ProbeIn(root, name, note)` say whether a lock is held, without holding it.
  - They answer true while a process holds the lock, with the holder as `Holder` reads the note. They answer false while no process does, including after the holder is killed.
  - A missing lock file answers false, and nothing is created.
  - The lock file is opened to read, without following a link, and anything `Take` refuses is refused.
  - The probe takes a shared lock for an instant and drops it before it returns. A `Take` at that instant may be declined with `Held`, so a caller that must win uses `Wait` with a short context.
- `lock.Slots` is a counted lock: one slot for each name in `Each`, each a lock below `Root`, so at most that many holders at once. A slot whose holder dies is free again.
  - `Take` and `Wait` hold the first free slot and return its `Lock` and index. When every slot is held, they are declined with each slot's `Held`.
  - `Probe` lists each slot's holder and the raw JSON of its note, and holds none.
  - These are refused before anything is opened, matching `fs.ErrInvalid`: a `Slots` with no root, one with no slot, and one where two of its slots' names and notes clean to one in any case, such as `a` and `./A`, or a note and a slot's name.
  - Two hard links to one file are not caught, so the names must be different files.
  - There is no queue. The program decides the order of its waiters.
- `write.Unbounded()` is a `LogOption` for a log that is never moved aside, whose readers count bytes or lines from its start. With it, `Append`, `AppendAfter` and a `LogWriter` read no cap and need no `Aside`. Together with an `Aside` that names a file, it is refused before anything is opened, matching `fs.ErrInvalid`. Without it, `Append` works as before and `ErrNoAside` still applies.
- `write.AppendAfter(ctx, root, name, next, limit, opts...)` appends a line computed from the log's last whole line. It runs under `Append`'s own hold, so no other writer gets in between the read and the write.
  - `next` gets the last line without its newline, or nil when there is none. When the last line is torn, it gets the whole line before it.
  - An empty answer writes nothing. An error from `next` writes nothing and is returned.
  - The read looks back at most 64 KiB for the line, and 64 KiB more past a torn one. A longer line is refused, and so is an answer longer than 64 KiB, before anything is written.
  - If the answer would take the log past its cap, the log is moved aside and `next` runs again on the new log. That log may hold no whole line yet, or a line another writer put there first, so a chain of lines takes `Unbounded()`.
  - Links and second names are refused before `next` runs, as `Append` refuses them. A refusal when moving aside comes after `next` has run, with nothing written. That covers a name aside that is the log under another spelling, and one that isn't a plain file.
- `trust.OwnGroup()` answers the running account's primary group, with `ok` true only where the system's records show the group is that account's alone. A program can then let a user-private group write a checkout made under umask 002, through `Who.Group`: `func(g uint32) bool { return ok && g == gid }`.
  - On Linux it reads `/etc/nsswitch.conf`, `/etc/passwd`, `/etc/group` and `/etc/subgid` at each call. It answers `ok` only where `files` alone are the sources of accounts, groups and subid ranges. `systemd` doesn't count, because its userdb records are not in the files. Those lines of `nsswitch.conf` must have no `#`, which glibc 2.33 and later reads as a source.
  - Neither `passwd` nor `group` may hold a NIS line. No line of `group` led by `#` may have three or more colons, because glibc's initgroups reads it as a group.
  - One `passwd` line has the effective uid, and no other has its name or has its gid as primary. Every `group` line for that gid has the account's name, no other member and no password.
  - No `subgid` range may hold the gid, whoever it is given to, the account's own included. shadow can read an owner string as another account, such as one named by the uid in decimal.
  - A file it can't read, or a source it can't judge, answers `ok` false with no error. A malformed line or id is an error.
  - Limits: of the grants root can make outside those records, only a `subgid` range is read. A password in `/etc/gshadow`, a `pam_group` rule and a sudoers rule with `-g` are not seen. `ok` speaks for this host's records alone, not for a file another host or a container reaches its own way.
  - Every other system answers `ok` false and reads nothing. `OwnGroup` trusts nothing itself.

### Changed

- For contributors only: the repository's tools move to hatch v0.13.0 from v0.7.0, with go-proc v0.24.0, regexp2 v1.12.0 and yaml v3.0.6 as hatch requires. The library is unchanged.
- For contributors only: a push now runs a quick leak check alone. It reads what the push adds for public text and secrets, refuses a change under `hooks/`, and builds and vets the changed packages. Every test and check runs in CI on each pull request, on Linux, macOS and Windows, and a pull request lands only when that run is green.

### Fixed

- On Linux, `confine.RemoveAll` and `confine.RemoveAllOwned` now both answer nil when two sweeps of one tree run at once. Linux marks a removed folder dead a moment before its name goes, and reading it in that moment answers ENOENT. The second sweep returned `readdirent ...: no such file or directory`. That read now counts as no names. The sweep goes on to remove the folder, and a name already gone counts as removed.
- `write.IfHolds` with `KeepMode` or `KeepOwner` no longer undoes a chmod or chown that another program makes while the temp file is written.
  - Before, a file tightened from 0644 to 0600 meanwhile went back to 0644, and the write answered nil.
  - The new file now takes its mode and owner from the first look at the held file. The look before the rename refuses with `ErrChanged` if, since then, the mode has changed under `KeepMode` or the owner under `KeepOwner`. On Windows, each rename try's look refuses the same way.
  - Those looks also refuse a file whose size has changed, before hashing it again, so a file that has since grown large is not read whole.
  - On Windows the mode is the read-only attribute. The looks also compare the owner under `KeepOwner` and the access list under `KeepMode`, so a `takeown` or `icacls` meanwhile is not undone either.
- On Windows, when a write over a read-only file fails after its rename tries begin, it no longer makes read-only a file another program has put at the name. The write clears the old file's read-only attribute before renaming and restores it on failure. It now restores it only if the file at the name is still the one it cleared. Otherwise it leaves the name alone and says so in its error.

### Security

- On Windows, `write.IfHolds` closes the gap v0.20.0 left between a rename try's check and the rename.
  - Before, another program could open the file in that moment, write other bytes and close it. The rename then went over those bytes, and the write answered nil.
  - Each try, the first included, now opens the file without sharing write. It checks that the file is the one first looked at and still has the same hash, and holds it open through the rename, which uses POSIX semantics.
  - While another program holds the file open to write, each try is denied. The tries go on for about 635 ms, then the write returns that denial.
  - Limits:
    - On a volume without POSIX renames (FAT), the file is released before the rename, so the gap stays there.
    - On every volume, a file renamed onto the name in that moment, or put there after the held file is moved away, is still replaced unseen, and nil is answered. The held file has to share delete for the rename over it to work.
    - An open of the file with the disposition FILE_SUPERSEDE, which asks for delete and not write, empties the held file in that moment, and the rename then replaces it, with nil answered. A native caller can make that open, and so can an SMB server for a client. Win32's CreateFile never makes it.
- On Windows, `confine.MkdirShared` now checks each folder it creates through the handle the create returned. It keeps the folder at its name until it answers.
  - Before, a folder could be swapped in by rename between the create and the open. The folder belonged to the calling account and was made under another folder whose inheritable entries grant more, for example `BUILTIN\Users` full control. Its access list looked like a newly made folder's, so the check passed. Whatever the caller then created in it was open to what that other folder allows, or to the swapping account through a handle it kept.
  - The folder is now created by one `NtCreateFile`, which returns its handle and doesn't share delete, so the folder can't be renamed or removed while it is checked.
  - Its owner, access list and emptiness are read through that handle. The folder opened by name must be that same folder, or it is refused with `ErrOutside`.
  - A folder already present at a path component is taken as it is.
  - `Mkdir`, `MkdirPrivate`, `MkdirFresh` and `CopyTree` are unchanged, and so is Unix.

### API

No exported name is removed, moved or changed since v0.20.0. There is no `api/breaks/v0.20.0.txt`, so the API check allows no breaks on darwin, linux or windows.

Added, as `experimental`:
- in `lock`: `Probe`, `ProbeIn`, `Slots` with its methods `Take`, `Wait` and `Probe`, `Slot` and `Probed`;
- in `trust`: `OwnGroup`;
- in `write`: `Unbounded` and `AppendAfter`.

### Size

Counted as `task size` counts: non-test Go lines, outside `internal/` except `internal/winapi`, and outside `treesum/`. The count goes from 16,376 at v0.20.0 to 17,445, up 1,069 (6.5%), and 17,445 is the ceiling. treesum is unchanged at 548, its ceiling.

| Package | v0.20.0 | v0.21.0 | Change | For |
|---|---|---|---|---|
| `lock` | 847 | 1,101 | +254 | `Probe`, `ProbeIn` and `Slots` |
| `write` | 2,480 | 2,830 | +350 | `Unbounded` and `AppendAfter` (132); `IfHolds` keeping the first look's mode and owner (128, of which 54 for the Windows owner and access list); `IfHolds` holding the file through each Windows rename try (61); restoring read-only only on the file cleared (29) |
| `trust` | 4,543 | 4,869 | +326 | `OwnGroup`: its rule over the records (305), the Linux reads (14), every other system (7) |
| `internal/winapi` | 1,003 | 1,068 | +65 | the POSIX rename of a held file (35); the owner and access-list compare (15); `MkdirShared` creating by handle (15) |
| `confine` | 5,372 | 5,436 | +64 | `MkdirShared` creating by handle (59); `RemoveAll`'s dead folder on Linux (5) |
| `filestest` | 291 | 296 | +5 | the package doc's line on what it is built on |
| `splice` | 109 | 114 | +5 | the package doc's line on what it is built on |

`appdirs` and `nowait` are unchanged.

### Dependencies

go.mod is unchanged since v0.20.0. go-files v0.21.0 requires golang.org/x/sys v0.50.0 and golang.org/x/text v0.44.0. Its tests alone require github.com/birdtable/go-testkit v0.3.1. The go line is 1.27.4.

## v0.20.0 (2026-11-30)

v0.20.0 fixes a security issue in `write.IfHolds`, GHSA-66m8-jr9r-hw4x, adds `write.RemoveIn`, fixes `confine.RemoveAll`, `confine.RemoveAllOwned`, `confine.Nearest`, `trust.Path` and `trust.ReadOwned`, and removes, moves or changes no exported name. Its go line is 1.27.4.

The full release checks, `task release`, ran on macOS at the tagged commit. On Linux, macOS and Windows, the test workflow ran at the tagged commit in CI: go vet, the tests with the race detector, lint, the API check and the vulnerability check. No full release checks ran on Linux or Windows for this release.

### Added

- `write.RemoveIn(root, name, holds, opts...)` removes the file at a name beneath an `os.Root` only while its SHA-256 is `holds`, so a roll-back never removes a file changed since the run made it. A file that holds anything else, or is not there, is `ErrChanged`; a link, a folder or a pipe at the name is refused, never followed, and not as `ErrChanged`; a name the root refuses gives the `os` package's error. It takes `NoSync` alone, and refuses every other option, matching `fs.ErrInvalid`. On Windows the file hashed is removed by the handle it was hashed through, which shares no write, rename or removal; on Unix it is looked at again just before the removal, refused where another file has its name, and hashed again through the descriptor it was opened by, refused where it no longer holds `holds`, so a write or a store through a mapping since the first hash is seen; the file is read twice. That removal goes by name, so between the second hash and the removal a write to the file is not seen, and a file, or an empty folder, put at the name is removed in its place: that window is the one left.

### Changed

- Tooling, for contributors: `task hooks` sets the clone's `core.hooksPath` to the committed `hooks` folder, so git runs the hooks the checked-out tree has there, and no longer runs any hook in the clone's own `.git/hooks`. A test holds `hooks` to `pre-push` alone, so a pull request that adds another hook is red on CI. CONTRIBUTING says to check out someone else's pull request only in a clone where `task hooks` has not run.

### Fixed

- `confine.Nearest` stops at a file on its way, the same on Linux, macOS and Windows, with an `*fs.PathError` naming it, matching `syscall.ENOTDIR` and not `fs.ErrNotExist`: a start that is a file or runs through one (`<dir>/a-file/b`), and a folder of the marker's path that is a file in a folder the walk asks (`<dir>/.app` a file where `.app/pin.yaml` needs a folder), a link to a file among them. Before, it walked on up past either, Linux and macOS on "not a folder", Windows on "not there", and answered a marker above it, or none, so a caller could not tell a broken marker or a start below a file from "no marker". A folder of the marker's path that is not there still sends the walk up, and a file above `top` is not asked.
- `confine.RemoveAll` and `confine.RemoveAllOwned` count a name another process removes during the walk as removed, as `os.RemoveAll` counts it, so two sweeps of one tree at once both answer nil. A file or folder gone between its look and its remove answered no such file or directory, and a folder gone between its look and its open, to be emptied, was refused as a component changed while it was walked, matching `ErrOutside`. Such a folder is now looked at once more by its name, from the folder the walk holds: nothing there is that folder removed, and the walk goes on; another file or folder there is still refused as a swap, matching `ErrOutside`, before its mode is touched. On Windows a name another process removed and still holds open is delete-pending, and every look at it and its remove answered "Access is denied."; it now counts as removed too, told apart from every other denial by the status of an open of it, STATUS_DELETE_PENDING, or STATUS_OBJECT_NAME_NOT_FOUND where that process has let it go since the look was denied, and any other denial is still returned, matching `fs.ErrPermission`. `Remove` of a name that is not there still matches `fs.ErrNotExist`.
- `trust.Path` and `trust.ReadOwned` read a folder of `Who.Mounts` again when it names another file between their reads, as a mount placed over it and taken off again does, as they read each name of the path: a pass while a try is left, and an `*Unsafe` matching `ErrReplaced` once every try met a swap. Before, the first such swap came back as a bare error, no `*Unsafe` and matching no refusal, so a caller could not tell it from an error reading the folder, and `trusttest.Bind` failed while a second process's Bind over the same entry stood a moment before it was undone.
- `confine.RemoveAll` and `confine.RemoveAllOwned` on Windows wait on a folder whose names left are all delete-pending, as the other of two sweeps of one tree at once leaves a child it still holds open: such a folder is not empty to Windows until those handles close, and its removal answered "The directory is not empty.". Inside the walk it is now tried again in `Remove`'s window, about 635 ms, while every name left in it is delete-pending, read through the folder opened as the walk opens one, or the folder is gone. A folder that holds any other name, or another folder in its place, is still refused at once with the system's error. `Remove` is unchanged, and Unix, where a folder is empty once its names are removed, has no such race.

### Security

- GHSA-66m8-jr9r-hw4x, low severity. Affected versions and functions: go-files v0.16.1 through v0.19.0: `write.IfHolds` as used by `write.File`, `write.FileFrom`, `write.FileIn`, `write.PutBack` and `write.PutBackIn`. `write.IfHolds` now looks at the file a second time just before the rename, for `File`, `FileFrom`, `FileIn`, `PutBack` and `PutBackIn`: the file is hashed through a descriptor held open while the temp file is written and flushed, and just before the rename the name is looked at again without following it, which must find the same file (device and inode on Unix, volume serial and file index on Windows), and hashed again through that descriptor. A file another program rewrote, or another file put at the name, since the first hash is refused with `ErrChanged`, nothing is written and the temp file is removed. Before, a change made while the temp file was written and flushed was not seen. The descriptor is closed before the rename, so Windows never refuses the rename for a handle of the write's own. On Windows, where a rename the system denies is tried again for about 635 ms while another program holds the file, each try after a denial looks at the name and hashes it again first, so a program that wrote to the file meanwhile is refused with `ErrChanged` too. The window left is, on Unix, the moment between the second look and the rename, and on Windows the moment between each try's look and that try. `write.Swap` is unchanged: it keeps its documented window between its look and its first move.

### API

Against v0.19.0, no exported name is removed, moved or changed: the API check's breaks from v0.19.0 to v0.20.0 have no lines, alike on darwin, linux and windows.

Added, `experimental`: in `write`, `RemoveIn`.

### Size

Non-test Go lines outside `internal/` except `internal/winapi`, and outside `treesum/`, as `task size` counts them, go from 15,896 at v0.19.0 to 16,376, 480 more, which is the ceiling of 16,376. treesum is 548, unchanged, at its ceiling of 548.

- `write`: 2,214 to 2,480, 266 more: 148 for `RemoveIn` (89 of them in `remove.go`) and 118 for `IfHolds`' second look.
- `confine`: 5,165 to 5,372, 207 more: 98 for `Nearest`'s stop at a file, and 109 for `RemoveAll` and `RemoveAllOwned`, which count a name another sweep removed and, on Windows, wait on a folder whose names are delete-pending.
- `internal/winapi`: 996 to 1,003, 7 more: 4 for `RemoveIn` and 3 for the delete-pending status.
- `appdirs`, `filestest`, `lock`, `nowait`, `splice` and `trust`: unchanged.

go-files v0.20.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.3.1, as v0.19.0 did. go.mod's go line is 1.27.4, from 1.27.2, as govulncheck at 1.27.2 finds GO-2026-6859 (net/http), fixed in go1.27.4, and GO-2026-6809 (crypto/x509), fixed in go1.27.3, and its toolchain line is gone; its requirements are unchanged since v0.19.0.

## v0.19.0 (2026-11-29)

v0.19.0 adds `confine.Final` and `filestest.HoldLog`, hardens go-files on Windows against paths that name a device or a pipe, and removes, moves or changes no exported name.

`confine.Final` answers the system's own name for the folder or file an absolute path opens, read from a handle open on it. Two spellings of one file answer the same name, so a record keyed by a path can be keyed by that answer. It answers on Linux and Windows, and on macOS for a folder on APFS alone. It refuses a name on a Windows share, and every path on any other system, matching `errors.ErrUnsupported`.

`filestest.HoldLog` holds a log the way a `write.Append` in progress holds it, so a program's test can show that its own `Append` waits on a held log.

On Windows, `trust`, `confine`, `appdirs`, `lock` and `write` refuse a path that names a device or a pipe before anything is opened, and `lock` and `write` refuse a path or a root on a host's pipes share, as `confine` does. Every open go-files makes with `CreateFile` asks for identification alone, so a pipe that a junction leads to can learn who the caller is but cannot act as it.

The repository's tidy check no longer needs a release to hold a package the tree adds, and the release tier's budget on a Mac is 20 s.

The full release checks, `task release`, ran on macOS at the tagged commit. On Linux, macOS and Windows, the test workflow ran at the tagged commit in CI: go vet, the tests with the race detector, lint, the API check and the vulnerability check. No full release checks ran on Linux or Windows for this release.

### Added

- `filestest.HoldLog(t, root, name)` holds the log at `name` beneath `root` as a `write.Append` in progress holds it, on macOS, Linux and Windows, until the release it answers is called or the test ends. A program's test can then show that its own `Append` waits on a held log and ends with its ctx's error.
  - It is `Append`'s own hold, which `lock.Take` is not on Windows. `Append`'s open, refusals and hold moved from `write` into an internal package that both import; `Append` itself is unchanged.
  - A log that is not there is made empty, as `write.File` makes a file. A link, a folder or anything else that is not a plain file, and a log with a second name, fail the test, saying the name.
- `confine.Final(path)` answers the system's own name for the folder or file an absolute path opens, read from a handle open on it, so two spellings of one file answer the same bytes.
  - **Linux** answers from the link `/proc/self/fd/<n>`, read with `readlinkat` from its own handle. That handle is opened by `openat2`, crossing no mount and following no magic link, beneath a `/proc` held to a procfs's root as `trust` reads `/proc`. A name this account may not read answers too, as it is opened with `O_PATH`. In a folder that folds case, the answer is the spelling the name was first looked up by since it entered the kernel's cache, which may not be the stored one.
  - **Windows** answers from `GetFinalPathNameByHandle` with `VOLUME_NAME_DOS`: the long name in its stored case, with its drive, for an 8.3 short name or another case. It drops the `\\?\` prefix only where the name is shorter than `MAX_PATH` and `GetFullPathName` gives it back unchanged, so a name ending in a dot or a space, a device's name and a long name keep it.
    - A path that names a device or a pipe, not a path on a drive or a volume, is refused before anything is opened, matching `fs.ErrInvalid` and `ErrOutside`. The open asks for identification alone, and a pipe or a device that a link on the way leads to is refused, matching `fs.ErrInvalid`.
    - An answer on a share is refused, matching `errors.ErrUnsupported`: a UNC name, a remote volume and a mapped drive alike. A share answers by the host and the share it was reached by, so `C:\a` and `\\localhost\C$\a` are one folder with two answers, and its server decides what one folder is.
  - **macOS** answers a folder alone, from `fcntl`'s `F_GETPATH`: its stored case, and its name through the firmlink for `/System/Volumes/Data`.
    - It answers only where the folder's volume, and the volume of every folder of the answer up to `/`, is APFS. A name on or beneath any other volume (HFS+, msdos, exFAT, a network or FUSE volume) is refused, matching `errors.ErrUnsupported`. On HFS+ a folder may have a second name, as a Time Machine disk's folders do, and `F_GETPATH` answers whichever name was looked at last; msdos and exFAT answer the spelling a name was first looked up by, not the stored one; and a network or FUSE volume's server decides what one folder is.
    - No volume type closes a volume whose bytes another account wrote and attached, such as a disk image or a removable disk, which may give a folder two names on APFS too. A caller judges such a volume with `trust.Path` first.
    - Anything but a folder (a file, a link at the last name, a FIFO or a device) is refused by the open, which takes a folder alone, before anything is opened, matching `errors.ErrUnsupported`: a FIFO's waiting writer finds no reader, a device's open does not run, and a file's access is not asked. A file is refused because `F_GETPATH` answers whichever of its names any process looked at last. A part of the path that is no folder keeps the system's `ENOTDIR`, and a folder this account may not read is refused, matching `fs.ErrPermission`.
  - **On every system:** every link before the last name is followed, and a link at the last name is not, so on Linux and Windows a link answers its own name. A file with a second name, by a hard link, answers on Linux and Windows the name it was opened by. A relative path is refused, matching `fs.ErrInvalid` and `ErrOutside`, and a name not there is `fs.ErrNotExist`. An answer that is no longer the file opened, by `os.SameFile`, is refused with `ErrChanged`, though on a Windows volume that gives no file index there is nothing to compare.
  - **Where it cannot answer:** on any system but Linux, macOS and Windows, and wherever the call fails or answers no absolute path (on Linux: no `/proc`, a `/proc` that is not a procfs's root, a mount on the way to `/proc/self/fd/<n>` or on the link itself, or no `openat2`), it is an `*fs.PathError` matching `errors.ErrUnsupported`, never `fs.ErrNotExist`.
  - **What it promises:** the answer is a key only for a path whose folders no other account or process renames while `Final` runs. A folder of the path renamed during the call and put back may have `Final` answer another name of what it opened, so a caller that cannot promise that judges the path with `trust.Path` first.

### Changed

- The repository's tidy check, in `task tidy` and in CI, tidies `tools/hatch.mod` alone, as the `go.mod` of an empty folder, and `tools/hatch.mod` holds hatch's own closure at the same versions. That file names a module of its own that requires the published go-files, so tidied over the whole tree it had to find each package the tree imports in that release, and a package the tree added was red until a release held it. The library is unchanged.
- The release tier's budget on a Mac (`host: Darwin-arm64`) is 20 s, in place of 15 s: three runs of the release tier at v0.18.0 took 16 s to 19 s there, so 15 s would hold a green release red. The library is unchanged.

### Security

- Hardening on Windows: `trust`, `confine` and `appdirs` refuse a path that names a device or a pipe before anything is opened, matching `fs.ErrInvalid` (`trust`: `ErrNotPlain`). Such a path is `\\.\`, or a `\\?\` or `\??\` path that names neither a drive nor a `Volume{GUID}`.
  - Every open go-files makes with `CreateFile`, and `internal/winapi`'s `OpenAt`, asks for identification alone (`SECURITY_SQOS_PRESENT` with `SECURITY_IDENTIFICATION`), so a pipe that a junction leads to can learn who the caller is but cannot act as it. `confine`'s `Resolve` walk looks and reads links by those opens, `trust`'s `MkdirPrivate` looks for the part of its folder that is there by them, and `Free` and `Volume` ask the system from a handle of their own.
  - A UNC path is not refused: opening one connects to the named host and authenticates the caller to it, so a program that takes paths from another account refuses them itself.
  - The lint keeps a raw `CreateFile` and a by-name `os` open out of the three packages' Windows code.
- Hardening on Windows: `lock` and `write` refuse a path, a note or a root on a host's named pipes before any open beneath it, matching `fs.ErrInvalid`, as `confine` does.
  - A path is refused by its name when it names a device or a pipe, or is on a host's pipes share (`IPC$` or `pipe`, in any UNC spelling, or a `\\?\GLOBALROOT\Device\Mup\` name).
  - `confine` refuses a path on a host's pipes share by its name too, before any open, matching `fs.ErrInvalid` and `ErrOutside`: `Resolve`, `Below`, `Folds`, `Nearest` and `Final`. It refuses a link whose target is on a host's pipes share by that target's name too, an NT name under `\Device\Mup\` among them, and any name on such a share the walk would look at next, as one below a link to the host alone, and a symbolic link that is not relative and whose target is not under `\??\`, an NT name `os.Symlink` never writes, such as `\Device\NamedPipe\<name>`: `Resolve` and `Below` before the walk's next look would open it, matching `fs.ErrInvalid` and `ErrOutside`, and `LinkFolder` and `LinkFile`, matching `fs.ErrInvalid`. Any other UNC path is not refused by its name.
  - A root, or the folder of a path, is refused by its own handle (its final path, or its file type where the system reads none), so a junction to the pipes' folder is refused too.
  - `lock`'s looks and opens by path, and the opens of the folder a lock file, a private folder or `appdirs`' temp folder is made in, ask for identification alone, and each make refuses a folder on a host's pipes.
  - `confine`'s pipes share rule now reads a `GLOBALROOT` name, empty components, and a share name's trailing dots and spaces. `confine`'s documentation says how far a root on any other share is trusted: only as far as every account that may change a folder above it on the server.

### API

Against v0.18.0, no exported name is removed, moved or changed: the API check's breaks from v0.18.0 to v0.19.0 have no lines, alike on darwin, linux and windows.

Added, each `experimental`: in `confine`, `Final`; in `filestest`, `HoldLog`.

### Size

Non-test Go lines outside `internal/` except `internal/winapi`, and outside `treesum/`, as `task size` counts them, go from 14,525 at v0.18.0 to 15,896, 1,371 more, which is the ceiling of 15,896. treesum is 548, unchanged, at its ceiling of 548.

- `confine`: 4,488 to 5,165, 677 more: 502 in `Final`'s files (`final.go`, `final_rule.go`, and one for each of macOS, Linux, Windows and the other systems), the rest in the Windows device and pipe refusals.
- `internal/winapi`: 659 to 996, 337 more, in the opens that ask for identification alone and the rule of a host's pipes share.
- `appdirs` 1,545 to 1,684, 139 more; `lock` 753 to 847, 94 more; `trust` 4,450 to 4,543, 93 more: the same Windows hardening.
- `filestest`: 236 to 291, 55 more, in `holdlog.go`.
- `nowait`: 44 to 47, 3 more, in its doc.
- `write`: 2,241 to 2,214, 27 fewer, as `Append`'s open, refusals and hold moved into the internal package `filestest` shares.
- `splice`: unchanged.

go-files v0.19.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.3.1, as v0.18.0 did. go.mod's go line is 1.27.2, from 1.27.1, for GO-2026-6604 in the standard library on Windows; its requirements are unchanged since v0.18.0.

## v0.18.0 (2026-11-26)

v0.18.0 adds one function to `appdirs`, `Volume`, which answers what kind of volume holds a path, `Local`, `Network`, `FUSE`, `SyncPlaceholder` or `Unknown`, so a program that keeps a database or a lock file there can refuse a volume whose locks and fsync it may not trust; only `Local` reads as local, and an error and `Unknown` are separate answers. It adds one to `write`, `LogWriter`, an `io.Writer` over `Append` for `log/slog`'s handlers and other line loggers, which appends each whole line through `Append` and refuses a Write that does not end in a newline. Neither macOS's File Provider detection nor Windows' Cloud Files detection is yet proved on a real domain or sync root, and until the run of go-files#19 proves them, a caller should take `SyncPlaceholder` on macOS and Windows as best effort. `Local` says what the system mounts: a sync client that keeps a plain folder as whole files, and a network behind the block device, are not seen. The pre-push tier is now judged by its CPU time. No exported name is removed, moved or changed.

The full release checks, `task release`, ran on macOS at the tagged commit. On Linux, macOS and Windows, the test workflow ran at the tagged commit in CI: go vet, the tests with the race detector, lint, the API check and the vulnerability check. No full release checks ran on Linux or Windows for this release.

### Added

- appdirs.Volume(path) answers what kind of volume holds a path, links followed, as an appdirs.VolumeInfo: Type, the system's own name for the file system, and Kind, one of appdirs.Local, Network, FUSE, SyncPlaceholder and Unknown. VolumeInfo.Local() is true for Local alone; the zero VolumeKind is Unknown, and an error comes with the zero VolumeInfo, so neither reads as local. Removable disks are Local. What is detected where: macOS asks statfs's type name and local-mount flag: APFS, HFS+, FAT and exFAT with the flag are Local, a type that holds fuse is FUSE whatever the flag says, NFS, SMB, AFP, WebDAV, CIFS and FTP are Network, FUSE-T among them, as it mounts through NFS or SMB, and a path in a File Provider domain, told by an attribute that the system's domain mark or com.apple.fileprovider. leads, on it or a folder above it, or an evicted file, is SyncPlaceholder. Linux asks statfs's magic number, which alone decides, and the mount table's fstype for Type, fuse.sshfs and other FUSE subtypes among them: ext2 to ext4, XFS, btrfs, f2fs, tmpfs, ZFS, FAT, exFAT, bcachefs and overlay are Local, NFS, SMB, CIFS, AFS, Ceph, Coda and 9p Network, and FUSE FUSE; Linux keeps no sync placeholders. overlay is Local, as a container's root needs, whatever its layers are on: an overlay whose upper layer is FUSE, virtiofs among them, is Local, where the upper folder asked itself is FUSE. Windows asks the volume's NT device, drive type and file system name: a remote drive or a \Device\Mup path is Network, a file system whose name holds FUSE is FUSE, and only NTFS, ReFS, FAT and exFAT on a numbered local disk volume, fixed or removable, under no sync root, Local; a path is SyncPlaceholder where it or a folder above it, up to the volume's root, each opened with no link followed, carries an IO_REPARSE_TAG_CLOUD reparse tag or one of its variants, or where a sync root registered under the SyncRootManager key holds it, matched by whole names with no case. The Cloud Files API's CfGetSyncRootInfoByPath is not asked, as go-files reaches no DLL's call by name. The macOS File Provider detection is not yet proved on a real domain, nor the Windows Cloud Files detection on a real OneDrive sync root, as no runner they are tested on has one: on macOS, iCloud's Desktop and Documents sync keeps ~/Desktop and ~/Documents outside both Library folders, so where those carry no mark they read Local; on Windows the Cloud Files filter can disguise placeholders from a process that has not opted in to seeing them, so the tag half may never see a tag, and the registry half matches a root only as the registry spells it. Until the run of go-files#19 (https://github.com/birdtable/go-files/issues/19) proves them, a caller that must not run on a sync folder should take SyncPlaceholder on macOS and Windows as best effort. Local says what the system mounts and no more, so these read Local: a plain folder a sync client keeps as whole files, with no placeholder and no mark, Dropbox on Linux, Syncthing and a mirror-mode folder among them, and a local file system on a block device the network serves, a disk image or sparse bundle on a share, iSCSI or NBD, a loop file on NFS and a VHDX opened from a share among them. What reads as Unknown: on macOS a path below Library/CloudStorage or Library/Mobile Documents with no mark, each name matched by Go's simple case folding, not the file system's, so another spelling the file system takes for the same folder, a ligature for st among them, is not seen, a path whose folders' attributes cannot be listed, a volume without the local-mount flag that is neither FUSE nor network, and any other type, devfs among them; on Linux any other magic number, procfs, sysfs and the kernel's NTFS among them; on Windows a path whose reparse tags or the registered sync roots cannot be read, another device, a WinFsp or Dokan drive that names itself NTFS among them, another drive type and another file system. Any other system, FreeBSD among them, is an *fs.PathError matching errors.ErrUnsupported. Non-test Go lines, as task size counts them: appdirs 949 to 1,545, 596 more, the 111 of volume.go, the rules of each system in volume_rule.go, a file for macOS, Linux, Windows and the other systems, and 1 of the package doc.
- write.LogWriter(ctx, root, name, limit, opts...) is an io.Writer over write.Append, for log/slog's handlers and other line loggers. Each Write must hold whole lines, each ending in a newline, and each line goes through Append with the writer's ctx, cap and options, so each is one write and the cap holds line by line. A Write that does not end in a newline, an empty one included, is refused with an error matching fs.ErrInvalid, nothing of it written and nothing kept back; a Write that fails on a line returns the bytes of the lines before it and writes none after. The ctx is the writer's for its whole life, as io.Writer's Write takes none.

### Changed

- The pre-push tier is judged by the CPU time its tree uses, user plus system, through hatch budget --cpu: on macOS arm64 it fails over 322 s, twice the least of three runs from a fresh clone, each after go clean -testcache (160.6, 164.7 and 165.4 s). CPU time is the same on a quiet machine and a loaded one, so the load no longer excuses a push. Its wall budget of 10 s is only a hang guard: a push past it and within its CPU limit passes, saying so, and one still running at 100 s is killed and fails as hung. The commit and release tiers keep their wall-time budgets.

### API

Against v0.17.0, no exported name is removed, moved or changed: the API check's breaks from v0.17.0 to v0.18.0 have no lines, alike on darwin, linux and windows.

Added, each `experimental`: in `appdirs`, `Volume`, `VolumeInfo` with its method `Local`, `VolumeKind` with its method `String`, and the constants `Unknown`, `Local`, `Network`, `FUSE` and `SyncPlaceholder`; in `write`, `LogWriter`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.17.0 to v0.18.0, as `task size` counts them: appdirs 949 to 1,545, 596 more, in volume.go, volume_rule.go, a file for each of macOS, Linux, Windows and the other systems, and the package doc; write 2,186 to 2,241, 55 more, in logwriter.go; every other package unchanged. 13,874 to 14,525 in all, 651 more: 14,525 of the ceiling's 14,525. treesum: 548, unchanged, of its ceiling's 548.

go-files v0.18.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.3.1, as v0.17.0 did. go.mod is unchanged since v0.17.0.

## v0.17.0 (2026-11-25)

v0.17.0 adds one function to `confine`, `Folds`, which answers how a folder reads names, whether it takes two that differ only in case or in Unicode composition for one, by asking the system and writing nothing, with the type `Folding` and the error `ErrNoFolding`. No exported name is removed, moved or changed.

The full release checks, `task release`, ran on macOS at the tagged commit. On Linux, macOS and Windows, the test workflow ran at the tagged commit in CI: go vet, the tests with the race detector, lint, the API check and the vulnerability check. No full release checks ran on Linux or Windows for this release.

### Added

- confine.Folds(root) answers how a folder reads names, writing nothing, as a confine.Folding: FoldNone, FoldCase, FoldComposition, FoldBoth or FoldUnknown. macOS asks the volume's type and case sensitivity, Windows the volume's file system and flags and the folder's own case-sensitivity flag, Linux the file system's type and the folder's casefold attribute. Where the system cannot say without a write, a case-sensitive APFS volume, a network share, FUSE, XFS and ZFS among them, the answer is FoldUnknown with an error matching confine.ErrNoFolding and errors.ErrUnsupported. FoldUnknown holds both fold bits, so FoldsCase and FoldsComposition answer true for it. Collide's doc points to Folds for a caller that only asks or must not be swayed to true by other calls' probes, and to Portable's keys as the filter before either. Non-test Go lines, as task size counts them: confine 4,156 to 4,488, 332 more, the 328 of folds.go, the rules of each system in folds_rule.go and a file for macOS, Linux, Windows and the other systems, and 4 of Collide's doc; 13,542 to 13,874 in all, of the ceiling's 13,874.

### API

Against v0.16.2, no exported name is removed, moved or changed: the API check's breaks from v0.16.2 to v0.17.0 have no lines, alike on darwin, linux and windows.

Added, each `experimental`: in `confine`, `Folds`, `Folding` with its methods `FoldsCase`, `FoldsComposition` and `String`, the constants `FoldNone`, `FoldCase`, `FoldComposition`, `FoldBoth` and `FoldUnknown`, and `ErrNoFolding`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.16.2 to v0.17.0, as `task size` counts them: confine 4,156 to 4,488, 332 more, in folds.go, folds_rule.go, a file for each of macOS, Linux, Windows and the other systems, and Collide's doc; every other package unchanged. 13,542 to 13,874 in all, 332 more: 13,874 of the ceiling's 13,874. treesum: 548, unchanged, of its ceiling's 548.

go-files v0.17.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.3.1, as v0.16.2 did. go.mod is unchanged since v0.16.2.

## v0.16.2 (2026-11-25)

v0.16.2 fixes one security defect, GHSA-5j6g-3rm2-q3r8: `confine.Collide` could answer that two names are apart when a file made or removed at one of them, another call's probe among them, fell between its looks at the two. The rest of the release is the repository's own CI and tooling. No exported name is added, removed, moved or changed.

On Linux, macOS and Windows, the test workflow ran at the tagged commit in CI: go vet, the tests with the race detector, lint, the API check and the vulnerability check. No full release checks ran for this release. The pre-push tier ran on macOS on the tagged tree.

### Added

- A test workflow, .github/workflows/test.yml, runs go vet and go test with the race detector on GitHub's hosted Linux, macOS and Windows runners for every pull request and every push to main, prints the passed, failed and skipped counts, and is red on any failure or skip.

### Changed

- The repository's own tools resolve from the public module proxy: each tools/*.mod requires go-testkit v0.3.1, and tools/hatch.mod requires hatch v0.7.0 and go-proc v0.16.0. tools/hatch.mod names a module of its own, github.com/birdtable/go-files/tools, since hatch imports go-files: hatch is built against the published go-files it requires, never against the tree it checks. The test workflow runs every test again, with none skipped, and its tidy check covers each tools/*.mod as well as go.mod.
- The test workflow also runs lint, the API check and the vulnerability check, each through the repository's own task tooling as the local tiers do, forced so that no stamp under .task/ can skip one, with no wall-clock budget, and each writes its pass or fail line to the job summary. A test fails when git tracks any file under .task/. Pull requests run on Linux and Windows; pushes to main, v* tags and runs by hand add macOS. A newer run for the same ref cancels the older one.

### Removed

- The release workflow, .github/workflows/release.yml, which ran only by hand. Each release is proved by the test workflow at its commit on Linux, macOS and Windows, and the release notes say what else ran.

### Security

- GitHub Actions on this repository accepts only actions pinned by a full commit sha, and a workflow's token can read the repository and nothing more. The test workflow holds no secret and keeps no credential after checkout.
- GHSA-5j6g-3rm2-q3r8: confine.Collide no longer answers that two names are apart when a file made or removed at one of them, another call's probe among them, falls between its looks at the two. Before it answers apart it looks at both names again, and answers apart only where neither changed; where they did, it looks again from the start, and where the folder changes under each of three tries it answers that the names are one. Before, on a volume that folds the two names, such as APFS or NTFS, two Collide calls on one folder at once could be told that names the volume takes for one are two. The answer that the names are one is the safe one, and it can now be wrong the other way: raced by other calls, Collide can answer that two names are one on a volume that folds neither, 2 to 9 calls in 100 with eight at once on one folder. One race is left: a file moved away, back and away again at the first name within one call, each move between two of its looks, can still be answered apart.

### API

Against v0.16.1, no exported name is removed, moved or changed: the API check's breaks from v0.16.1 to v0.16.2 have no lines, alike on darwin, linux and windows. No name is added.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.16.1 to v0.16.2, as `task size` counts them: confine 4,122 to 4,156, all of it in collide.go; every other package unchanged. 13,508 to 13,542 in all, 34 more: 13,542 of the ceiling's 13,542. treesum: 548, unchanged, of its ceiling's 548.

go-files v0.16.2 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.3.1, as v0.16.1 did. go.mod is unchanged since v0.16.1.

## v0.16.1 (2026-11-25)

v0.16.1 changes no code a program runs. Its comments, messages and description files are rewritten for readers outside the project, and two description files move to a new folder. No exported name is added, removed, moved or changed, and nothing behaves differently.

Each release is proved by its release checks, `task release`, run at the release's commit on three systems: macOS, Linux and Windows.

### Changed

* The Go doc comments, the other Go comments, the comments in the configuration files and the messages that the checks, lint rules and tests print now say what each rule does, in words that need no knowledge of the project's own tracker. They no longer cite internal issues, decisions or runs. No behaviour changes.
* The two files that describe the library move from their old folder to `.library/`: `.library/library.yaml`, which names each package, its one job and the calls a program no longer makes by hand once it imports it, and `.library/uses.yaml`, which names the libraries and tools this repository uses, the lint rule that keeps out a second way to do each job, and the libraries it chose not to use, with the reason. A tool that reads them finds them there. Their keys, the libraries and tools they name, the calls each lint rule bans and the patterns are unchanged. Their free text now cites this repository's own files, lint rules and commits.
* go-files' tests require go-testkit v0.3.1, up from v0.2.0. Nothing a program imports from go-files changes.

### API

Against v0.16.0, no exported name is removed, moved or changed: the API check's breaks from v0.16.0 to v0.16.1 have no lines, alike on darwin, linux and windows. No name is added.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.16.0 to v0.16.1, as `task size` counts them: appdirs 949, unchanged; confine 4,123 to 4,122; filestest 236, unchanged; lock 755 to 753; nowait 44, unchanged; splice 109, unchanged; trust, trust/trusttest among it, 4,455 to 4,450; write 2,191 to 2,186; and internal/winapi 661 to 659. 13,523 to 13,508 in all, 15 fewer, all of it in comments: 13,508 of the ceiling's 13,508. treesum: 550 to 548, of its ceiling's 548.

go-files v0.16.1 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.3.1. go.mod's one change since v0.16.0:

```diff
-	github.com/birdtable/go-testkit v0.2.0
+	github.com/birdtable/go-testkit v0.3.1
```

go-testkit is required by go-files' tests alone, so a program that imports go-files builds none of it. The other two requirements are unchanged.

## v0.16.0 (2026-11-25)

v0.16.0 adds a package, `splice`, and new names to `confine`, `filestest`, `lock`, `treesum`, `trust` and `trust/trusttest`, and lets `write` keep a copy under a second root and put back a file that was removed. No exported name is removed or moved. Three change, and a program that uses one must change with them:

- **`write.KeepIn` and `write.PutBackIn` take two roots.** Each now takes the root of the file and the root of the copy, one for each name: `KeepIn(from, file, to, kept, opts...)` and `PutBackIn(from, kept, to, file, holds, opts...)`. A call written for v0.15.0 gives the one root twice: `KeepIn(root, file, kept)` becomes `KeepIn(root, file, root, kept)`, and `PutBackIn(root, kept, file, holds)` becomes `PutBackIn(root, kept, root, file, holds)`. The refusals, the mode, the group rule and `holds` are as they were.
- **`treesum.Caps` is no longer comparable.** It holds the func field `Skip`, so two `Caps` values no longer compare with `==`, and a `Caps` cannot be a map key. A `Caps` written with field names compiles as before. Compare the fields a program sets instead.

One change touches no code: the README is rewritten, and `SECURITY.md` and `CONTRIBUTING.md` are new.

Each release is proved by its release checks, `task release`, run at the release's commit on three systems: macOS, Linux and Windows.

### Changed

**write**
* `KeepIn` and `PutBackIn` take two roots, one for each name: `KeepIn(from *os.Root, file string, to *os.Root, kept string, opts ...Option) error` and `PutBackIn(from *os.Root, kept string, to *os.Root, file string, holds [sha256.Size]byte, opts ...Option) error`. So a program keeps its copies in a folder of its own anywhere, on another file system included. Each name is opened through its own root, and no rename or link crosses the two: the copy is made in `to` by an exclusive create, and `PutBackIn` replaces `file` by a temp file beside it in `to`. An error names each name beneath its root.

**treesum**
* `Caps` holds the func field `Skip`, below, so two `Caps` no longer compare with `==`.

**trust**
* `Fix.Commands` gives the step that makes an account the owner for any account in `Account`'s form, not only root and Administrators. So a caller's own `Fix` with `Account()`'s answer as its `Owner` gives a name to this account: `chown -h <N> <path>` for `uid:N`, `root` still for `uid:0`, and `icacls <path> /setowner *<SID> /L` for a SID, each with `Admin` true. An owner not in that form, such as a name, a gid or a uid with a leading zero, gives no steps and `ok` false, as any owner but those two did before.

### Added

**splice**, a new package
* `Splice(text, begin, end, block)` replaces what stands between two marker lines with a block, and keeps both markers and every other byte. It is a pure function over bytes that reads no file and imports the standard library alone, so a wasip1 build with the standard library only can use it. A marker line is found when indented by spaces and tabs or ending in `\r\n`. Each block line that holds more than white space takes the begin line's indent, and a `\n` is added after a last block line that has none. A missing marker is `ErrNoMarker`, a doubled one `ErrMarkerTwice`, and an end not after the begin `ErrMarkerOrder`, a begin equal to the end included.

**confine**
* `CopyTree(dst, src *os.Root) error` copies everything in `src` into `dst`, root to root, walking each name by handle and following no link. Each folder is made as `Mkdir` makes one, 0o700 and the owner-only list on Windows, and each file 0o600, or 0o700 where `IsRunnableFile` answers the source runnable, whatever the umask. Each link that leads inside `src`, as `Below` says, is made again at the same name in `dst`: to a folder as `LinkFolder` makes one, a junction on Windows, and to a file as `LinkFile` does, `ErrNoFileLink` where this account may not make one. Its target is relative to its own folder on Linux, macOS and FreeBSD, so the copy can be moved and read through an `os.Root`, and absolute under `dst`'s `Name` on Windows, as a junction needs. A link that leads outside `src` is refused with `ErrOutside`, a link to nothing with `fs.ErrNotExist`, a name already in `dst` with `fs.ErrExist`, and a pipe, a device or a socket with `fs.ErrInvalid`. `src` and `dst` the same folder, and a root whose `Name` is not absolute, clean and the folder it holds, are refused before anything is made. `dst` met in the walk of `src` is refused when it is met, with `ErrOutside`. What was made before a refusal stays, for the caller's `RemoveAll`.
* `ReadCapped(root *os.Root, name string, limit int64) ([]byte, error)` reads one file below a held root by its local name. It opens the file as `Open` does, read-only, with no link followed at any component, and reads from that handle alone. A link or junction at any component, the last included, and a name that is not clean and local are refused with an `*fs.PathError` matching `ErrOutside`. Anything that opened as other than a regular file (a folder, a pipe, a device), by the handle's `Stat`, is refused with the new `ErrNotRegular`; a socket is refused by the open itself, with the system's own error. A file longer than `limit` bytes is refused with the new `ErrOverCap`, told by reading `limit`+1 bytes and never more. A file of exactly `limit` bytes is answered whole, a `limit` below zero is `fs.ErrInvalid` with nothing opened, and a pipe is refused at once, never waited on. A file with a second name, by a hard link, is read as any other.
* `ErrChanged` and `ErrNotEmpty`, each matching `ErrOutside`, so a caller can tell two races with a second run apart from a hostile change. `Resolve` and `Below` refuse a path that changed while it was walked with `ErrChanged`: the system's own look found another file than the walk did, or something where the walk found nothing, a missing name another process made meanwhile among them, or a folder of the walk was another file when its file index was read. `Mkdir`, `MkdirPrivate`, `MkdirShared` and `MkdirFresh` refuse a folder the call made that holds something when it is checked with `ErrNotEmpty`, whether another process put a name in it or swapped in a folder that holds one. Another account's folder, a link and what is not a folder stay `ErrOutside` alone. Nothing refused before is answered now.
* `RemoveAllOwned(root, name)` is `RemoveAll` for a tree the caller made and owns that a program may have left read-only, as the go command leaves a module cache. On Unix each folder this account owns that lacks its owner's write bit is given that bit (u+w) and no other, by `fchmod` on the folder opened and held to be the one looked at, before it is emptied. A folder another account owns, or one without its owner's search bit, keeps its mode; a link is never followed or changed; a folder swapped in is refused with `ErrOutside` before its mode is touched; and the folder the name is in is not changed. On Windows it is `RemoveAll`, which already removes read-only folders and files.

**filestest**
* `CopyTree(t, dst, src string)` is `confine.CopyTree` for a test's fixture tree, and fails the test naming both paths.

**lock**
* `TakeIn(root *os.Root, name, note string)`, `WaitIn(ctx, root, name, note)` and `HolderIn(root, note)` take, wait for and read a lock and its note below a held root, by local name, so no step goes by a path that could be swapped between steps. The lock file is opened or made, checked, locked and its name read again, and the note written, read and removed, each through the root. A name or note that leaves the root is refused as `os.Root` refuses it, and one whose last element is `..` before any open; nothing is made outside. The `Lock` keeps a root of its own, which `Release` closes, so the caller may close its root once `TakeIn` returns. An older `TakeIn` and `WaitIn` were removed at v0.1.0 with their options; these are new, take a note and take no option.

**treesum**
* `Caps.Skip` leaves names out of the walk of `Sum` and `Check`. It is asked of each name a listing holds, by its slash path from the top, before anything about the name is looked at. A name it skips, and everything below it, is never opened, counted against the caps or refused, and is not listed. The listing's format and the `t2:` digest are unchanged, and a walk with no `Skip` gives the digest it gave before. A link whose target reaches a skipped name, or a missing name in a folder where a name was skipped, is refused with `confine.ErrOutside`.

**trust**
* `MkdirPrivate(dir string, who Who) (*os.Root, error)` makes a folder only this account reaches and answers it as a root. The nearest part of `dir` that is there, and every folder above the first missing name, are judged by `Path` for `who` before anything is made. Each missing folder is made by `confine.MkdirPrivate`, 0700 on Unix and the owner-only list on Windows, below the folder the walk reached. `dir` is then judged as a `PrivateFolder` and held to be the folder answered. A folder that was there and is not private is refused with `Path`'s refusal and its `Fix`, and never changed. Another make of `dir` at the same time sends the call back to the judge, as does a folder filled meanwhile (`confine.ErrNotEmpty`) or one not there at a second look; after 8 such tries it is refused with `ErrReplaced`. `RootOnly` is refused, matching `ErrNotOwners`. `trust` now imports `confine`.

**trust/trusttest**
* `GiveGroup(t testing.TB, path string, gid uint32)` gives `path` to the group `gid` until the test ends, following a link, so a test can plant a name of this account's given to a group, as the one `trust.AdminGroup` answers, with no `os.Chown` of its own. At the test's end it puts back the group, and the set-user-ID and set-group-ID bits a change of group clears. It skips the test, saying why, where this account may not give the name to `gid` (`EPERM`), where a Linux user namespace maps no such gid (`EINVAL`), where the disk keeps another group, and on Windows, which keeps no group id on a name. A `gid` of `math.MaxUint32`, which `chown` reads as no change, fails the test, as does any other failure.

**write**
* `Gone()` lets `PutBackIn` put a copy back where the file was removed. It places the copy exclusively, by a temp file linked to the name and never by a replace, with the copy's mode and `Keep`'s group rule. Anything at the name, a link or a folder included, is `ErrChanged`, and nothing there or through it is written. `holds` must be zero with `Gone()`, and a sum is refused with an error matching `fs.ErrInvalid`. Without `Gone()` nothing widens: a missing file is `ErrChanged` whatever `holds` is. `Gone()` given to `PutBack`, the path form, or to `File`, `FileFrom`, `FileIn`, `Keep`, `KeepIn` or `Swap`, is refused with an error matching `fs.ErrInvalid`.

### Known limitations

* On iOS, a build with `osusergo` has `AccountHome` read `/etc/passwd`, where it should be refused as macOS is, and no test yet holds which of `AccountHome`'s files each system builds with cgo on, off and with `osusergo`.
* No test yet swaps the folder of `KeepIn`'s copy for a link while a copy that could not be finished is removed. `KeepIn` removes it by its last name under the folder of `to` it first opened, which is read from the code and not yet shown by a test.
* On Windows, with `lock.Take`, `lock.Wait`, `lock.TakeIn` or `lock.WaitIn` held on a log, `write.Append` to an empty or one-byte log may fail at once with the system's lock error, neither let in nor kept waiting, and its line is not written. This is read from the system's locking rule and not yet seen on a run. Rely on `Append`'s own hold for a log, not on `lock`'s.
* On Windows, `MkdirShared` checks that every entry of a folder's list was inherited, not from which folder it was inherited.
* The release workflow in `.github/workflows` runs only by hand and is not what proves a release: each release is proved by its release checks on macOS, Linux and Windows machines of the maintainers' own, and no hosted runner proves it.
* In a Linux user namespace that maps root over the host's files, as `unshare --map-root-user` makes, `/` is the overflow account's, and `filestest.Private` fails the test. In one that maps this account alone, as `--map-current-user` makes, it passes.

### API

Against v0.15.0, no exported name is removed or moved, so no name has a new place to point to. Three change, the three lines of the API check's breaks from v0.15.0 to v0.16.0, alike on darwin, linux and windows:

* **treesum**: `Caps` was comparable and is not.
* **write**: `KeepIn` changed from `func(*os.Root, string, string, ...Option) error` to `func(*os.Root, string, *os.Root, string, ...Option) error`.
* **write**: `PutBackIn` changed from `func(*os.Root, string, string, [32]byte, ...Option) error` to `func(*os.Root, string, *os.Root, string, [32]byte, ...Option) error`.

Added, each `experimental`: the package `splice`, with `Splice`, `ErrNoMarker`, `ErrMarkerTwice` and `ErrMarkerOrder`; in `confine`, `CopyTree`, `ErrChanged`, `ErrNotEmpty`, `ErrNotRegular`, `ErrOverCap`, `ReadCapped` and `RemoveAllOwned`; in `filestest`, `CopyTree`; in `lock`, `HolderIn`, `TakeIn` and `WaitIn`; in `treesum`, the field `Caps.Skip`; in `trust`, `MkdirPrivate`; in `trust/trusttest`, `GiveGroup`; and in `write`, `Gone`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.15.0 to v0.16.0, as `task size` counts them: appdirs 949, unchanged; confine 3,679 to 4,123; filestest 201 to 236; lock 567 to 755; nowait 44, unchanged; splice, new, 109; trust, trust/trusttest among it, 4,094 to 4,455; write 2,145 to 2,191; and internal/winapi 661, unchanged. 12,340 to 13,523 in all, 1,183 more: 13,523 of the ceiling's 13,523, with no headroom. treesum: 479 to 550, of its ceiling's 550.

go-files v0.16.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.2.0, all unchanged since v0.15.0: go.mod's requirements have no diff. Its youngest requirement, github.com/birdtable/go-testkit v0.2.0, tagged 2026-11-21, is 4 days old on 2026-11-25; golang.org/x/text v0.44.0, published 2026-11-09, is 16 days old.

## v0.15.0 (2026-11-22)

v0.15.0 adds one name to `appdirs` with its refusal, `AccountHome` and `ErrNoAccountHome`, which answer the running account's home from the system's account records and never from the environment. No exported name is removed, moved or changed. Before upgrading, check two things a program may meet:

- **A build without cgo, or with `osusergo`, and Android in every build.** On Linux and the BSDs built so, and on Android with cgo or without, `AccountHome` reads `/etc/passwd` itself, so an account kept only in LDAP or sssd, or a process run under a uid `/etc/passwd` does not hold, as a container may be, is `ErrNoAccountHome`, never the `HOME` the environment gives. On macOS a build without cgo still asks the system; one with `osusergo` is `ErrNoAccountHome`, since macOS keeps its accounts outside `/etc/passwd`. A program built so that runs under such accounts needs another way to its home.
- **A path over 260 bytes on Windows.** The promise that every call takes one now says what it was proved under: Windows with `LongPathsEnabled` set to 1. It is not measured with the setting unset or 0. No call changes.

One doc says more and changes no code: `confine`'s now says that `os.Root` follows a link that stays inside its folder only where the link's target is relative, and refuses a junction.

### Added

**appdirs**
* `AccountHome()` answers the home folder of the account that runs the process, from the system's account records, and reads no variable, `HOME` and `USERPROFILE` among them, so a home a caller or a test sets in the environment never answers. On Windows it is the profile folder of the process's token. On Unix it is the home of the real user ID, `os.Getuid`: from the C library's account database in a build with cgo but on Android, and on macOS in any build without `osusergo`; and in a build without cgo or with `osusergo`, and on Android in every build, from that user ID's line in `/etc/passwd`, read by `appdirs` itself, where macOS is refused. The answer is absolute, clean and never empty. Nothing is made, and the folder is not opened: judge it with `trust` before trusting what is in it.
* `ErrNoAccountHome` is `AccountHome`'s refusal, matched by `errors.Is`, with the cause: a user ID the records do not hold, an account kept only in LDAP or sssd where `/etc/passwd` is read, a line of `/etc/passwd` that is not seven fields, a home the records give empty, relative or not clean, a macOS build with `osusergo`, and every system but Unix and Windows, where the home is read from the environment.

### Changed

**The promise index**
* The line for a path of more than 260 bytes on Windows now says it was proved with `LongPathsEnabled` set to 1, and not measured with it unset or 0. A program whose users may run Windows without that setting has no proof here for a path over 260 bytes. The line as it stood at v0.14.0 is kept in `api/breaks/v0.14.0.contract.txt`, and the README says the same. No call changes.

### Fixed

**confine** and **treesum**
* Their docs said `os.Root` follows a link that stays inside its folder. It follows one only where the link's target is relative: a link with an absolute target is refused wherever it leads, as v0.14.0's notes say of `write.KeepIn`. A comment also said `os.Root` follows a Windows junction: a run on Windows shows it refuses one, even to a folder beneath the root. The package doc, the README's opening and its table of what was read, and the root README's row now say so. `confine`'s own promise is unchanged: it follows no link.

### Known limitations

* On iOS, a build with `osusergo` has `AccountHome` read `/etc/passwd`, where it should be refused as macOS is, and no test yet holds which of `AccountHome`'s files each system builds with cgo on, off and with `osusergo`.
* No test yet swaps the folder of `KeepIn`'s copy for a link while a copy that could not be finished is removed. `KeepIn` removes it by its last name under the folder it first opened, which is read from the code and not yet shown by a test.
* On Windows, with `lock.Take` or `lock.Wait` held on a log, `write.Append` to an empty or one-byte log may fail at once with the system's lock error, neither let in nor kept waiting, and its line is not written. This is read from the system's locking rule and not yet seen on a run. Rely on `Append`'s own hold for a log, not on `lock`'s.
* On Windows, `MkdirShared` checks that every entry of a folder's list was inherited, not from which folder it was inherited.
* The release workflow in `.github/workflows` is not run: each release is proved by its release checks on macOS, Linux and Windows machines of the maintainers' own, and no hosted runner proves it.
* In a Linux user namespace that maps root over the host's files, as `unshare --map-root-user` makes, `/` is the overflow account's, and `filestest.Private` fails the test. In one that maps this account alone, as `--map-current-user` makes, it passes.

### API

Against v0.14.0, no exported name is removed, moved or changed: the API check finds no break from v0.14.0 to v0.15.0 on darwin, linux or windows. Added, each `experimental`: in `appdirs`, `AccountHome` and `ErrNoAccountHome`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.14.0 to v0.15.0, as `task size` counts them: appdirs 799 to 949; confine 3,679, unchanged; filestest 201, unchanged; lock 567, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 4,094, unchanged; write 2,145, unchanged; and internal/winapi 661, unchanged. 12,190 to 12,340 in all, 150 more: 12,340 of the ceiling's 12,340, with no headroom. treesum: 479, unchanged.

go-files v0.15.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.2.0, all unchanged since v0.14.0. Its youngest requirement, github.com/birdtable/go-testkit v0.2.0, tagged 2026-11-21, is 1 day old on 2026-11-22; golang.org/x/text v0.44.0, published 2026-11-09, is 13 days old.

## v0.14.0 (2026-11-22)

v0.14.0 adds two names to `write`, `KeepIn` and `PutBackIn`, which keep a copy of a file and put it back by names beneath an `os.Root`, and narrows the mode a kept or restored copy gets: its group bits now stay only where the new file is in the group of the file it copies, or in the group `Owner` named. No exported name is removed, moved or changed. Before upgrading, check each program that calls `Keep` or `PutBack` on a file with group bits, where the copy lands in another group than the file's: the copy's group bits are cleared. Read Security. Two docs say more and change no code: `write.Append`'s and `lock.Take`'s now say that a lock taken with `lock` on a log keeps `Append` out on Unix and not on Windows, and `trust/trusttest`'s says how a test finds out whether a plant for `RootOnly` can be made on Windows.

### Added

**write**
* `KeepIn(root, file, kept, opts...)` keeps a copy of the file `file` at `kept`, as `Keep` does, where both are names beneath an `os.Root` and may lie in different folders. Every step goes through the root, as `FileIn`'s do: a name, or a folder on the way turned into a link, that leads out of the root is refused, and nothing outside the root is read or made. A folder on the way linked by a relative path to another beneath the root is followed, and a link with an absolute target is refused wherever it leads: the root is the bound, not a folder beneath it. The refusals are `Keep`'s: a taken `kept`, a link among them, is `fs.ErrExist`; a last name of `kept` that is not plain is refused as `Keep` refuses its `name`; a link or a pipe at `file` is refused; a missing `file` is `fs.ErrNotExist`. `kept`'s folder must be there, and none is made. A copy that could not be finished is removed from the folder it was made in. The copy takes `file`'s mode, with the group bits as Security says.
* `PutBackIn(root, kept, file, holds, opts...)` puts the copy at `kept` back over `file`, as `PutBack` does, by the same two names beneath the root and through it at every step, so nothing outside the root is read, hashed or written over. A `file` that holds anything but `holds`, or is missing, is `ErrChanged`, and is left as it is. A link or a pipe at `kept` or at `file` is refused, and not as `ErrChanged`.

### Security

**write**
* `Keep`, `KeepIn`, `PutBack` and `PutBackIn` keep a copy's group bits only where the new file is in its source's group, or in the group `Owner` gave it. What decides is the group the new file lands in: its folder's on macOS and in a setgid folder on Linux, and elsewhere on Linux its writer's. So a file 0640 whose copy landed in another group was 0640 in that group, and its members could read what only the source's group could. It is 0600 now, and 0644 is 0604: others' bits are not touched. Nothing is chowned to make the groups match: `Owner` alone gives a group. Windows is unchanged. This narrows the mode `Keep` and `PutBack` promised.

### Known limitations

* No test yet swaps the folder of `KeepIn`'s copy for a link while a copy that could not be finished is removed. `KeepIn` removes it by its last name under the folder it first opened, which is read from the code and not yet shown by a test.
* On Windows, with `lock.Take` or `lock.Wait` held on a log, `write.Append` to an empty or one-byte log may fail at once with the system's lock error, neither let in nor kept waiting, and its line is not written. This is read from the system's locking rule and not yet seen on a run. Rely on `Append`'s own hold for a log, not on `lock`'s.
* The library's own release checks ran in 54 s of their 60 s on Windows for this release's candidate, from 51 s at v0.13.0 and 36 s at v0.12.0. Where they grew is not yet measured.
* On Windows, `MkdirShared` checks that every entry of a folder's list was inherited, not from which folder it was inherited.
* The release workflow's run at a given commit, by hand, is not yet proved on GitHub's hosted runners.
* In a Linux user namespace that maps root over the host's files, as `unshare --map-root-user` makes, `/` is the overflow account's, and `filestest.Private` fails the test. In one that maps this account alone, as `--map-current-user` makes, it passes.

### API

Against v0.13.0, no exported name is removed, moved or changed: the API check finds no break from v0.13.0 to v0.14.0 on darwin, linux or windows. Added, `experimental`: in `write`, `KeepIn` and `PutBackIn`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.13.0 to v0.14.0, as `task size` counts them: appdirs 799, unchanged; confine 3,679, unchanged; filestest 201, unchanged; lock 561 to 567; nowait 44, unchanged; trust, trust/trusttest among it, 4,091 to 4,094; write 2,029 to 2,145; and internal/winapi 661, unchanged. 12,065 to 12,190 in all, 125 more: 12,190 of the ceiling's 12,190, with no headroom. treesum: 479, unchanged.

go-files v0.14.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.2.0, all unchanged since v0.13.0. Its youngest requirement, github.com/birdtable/go-testkit v0.2.0, tagged 2026-11-21, is 1 day old on 2026-11-22; golang.org/x/text v0.44.0, published 2026-11-09, is 13 days old.

## v0.13.0 (2026-11-22)

v0.13.0 adds two names to `confine`, for how many names a file has, by hard links. `treesum`, and `write` on Windows, now count a file's names by them, as `confine`'s own `Open` does, so the count is read one way everywhere. No exported name is removed, moved or changed, and no package a program runs with changes what it does, so there is nothing to check before upgrading.

### Added

**confine**
* `Names(root, name)` answers how many names the file `name` in `root` has, from the file itself, opened as `Open` opens it, read-only and never waiting, and from nothing outside the root. A link or junction at any component, the last included, is refused with an error matching `ErrOutside`, whether it leads outside the root or stays inside it; a name swapped for a link during the call is never read outside; a pipe is refused at once. An error is no count, and a guard should refuse on it: a file this account may write but not read is refused by the read-only open, with its error.
* `NamesFile(f)` answers the same for a file the caller opened itself, from that handle: `st_nlink` on Unix and `NumberOfLinks` on Windows, as the volume reports them. Only a regular file is counted: a folder, a pipe, a device or a socket is refused with an error matching `fs.ErrInvalid`. A count the system won't give is its error, never 1. A count past 2^31-1 is answered as 2^31-1 on every build, 32-bit ones included. 0 is an answer, for a file whose every name was removed while it was held, so a guard compares with 1. A volume that cannot hold a second name, as FAT, reports 1, and a network volume reports what its server sends. A name made after the count is not seen, so a guard keeps the handle it counted through to the act it guards.

### Known limitations

* On Windows, `MkdirShared` checks that every entry of a folder's list was inherited, not from which folder it was inherited.
* The release workflow's run at a given commit, by hand, is not yet proved on GitHub's hosted runners.
* In a Linux user namespace that maps root over the host's files, as `unshare --map-root-user` makes, `/` is the overflow account's, and `filestest.Private` fails the test. In one that maps this account alone, as `--map-current-user` makes, it passes.

### API

Against v0.12.0, no exported name is removed, moved or changed: the API check finds no break from v0.12.0 to v0.13.0 on darwin, linux or windows. Added, `experimental`: in `confine`, `Names` and `NamesFile`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.12.0 to v0.13.0, as `task size` counts them: appdirs 799, unchanged; confine 3,601 to 3,679; filestest 201, unchanged; lock 561, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 4,091, unchanged; write 2,031 to 2,029; and internal/winapi 661, unchanged. 11,989 to 12,065 in all, 76 more: 12,065 of the ceiling's 12,065, with no headroom. treesum: 504 to 479, 25 fewer, its count of names now `confine`'s. Across the module, 51 more.

go-files v0.13.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.2.0, all unchanged since v0.12.0. Its youngest requirement, github.com/birdtable/go-testkit v0.2.0, tagged 2026-11-21, is 1 day old on 2026-11-22; golang.org/x/text v0.44.0, published 2026-11-09, is 13 days old.

## v0.12.0 (2026-11-22)

v0.12.0 adds two names to `confine`, for whether this system would run a file, and corrects a line of `write`'s doc. No exported name is removed, moved or changed, and no package a program runs with changes what it does, so there is nothing to check before upgrading.

### Added

**confine**
* `IsRunnable(root, name)` answers whether this system would run the file `name` in `root` for this account, from the file itself, opened as `Open` opens it, read-only and never waiting, and from nothing outside the root. A link or junction at any component, the last included, is refused with false and an error matching `ErrOutside`, whether it leads outside the root or stays inside it; a name swapped for a link during the call is never read outside; a pipe or a device is false at once. A file this account may run but not read (mode 0111, or a Windows list that grants execute alone) is refused by the read-only open, with false and that error.
* `IsRunnableFile(f)` answers the same for a file the caller opened itself, for whatever file it is: anything but a regular file is false, with no error. On Unix it is the exec bit that applies to this account by the open file's `fstat`: the owner's, else the group's for an account in the file's group, primary or supplementary, else other's, and for root, euid 0, any one. Access lists, mount options and capabilities are not read, so a 0755 file on a `noexec` mount is answered true, and so may a file be for a root without `CAP_DAC_OVERRIDE` over it. On Windows it is the extension of the long name the handle gives, whatever the caller spelled, against `PATHEXT`, without case, or Go's own `.com`, `.exe`, `.bat` and `.cmd` when it is unset; a name with no extension is false, and a file with several names is answered by the one the handle gives.

Both are stricter than `exec.LookPath` on an absolute path, which follows links and on Windows asks only for a dot in the name, so it answers `README.md` runnable.

### Fixed

**write**
* `Runnable`'s doc no longer says that `exec.LookPath` on an absolute path checks `PATHEXT` on Windows, as v0.5.0's changelog said ("which checks the exec bit on Unix and `PATHEXT` on Windows"): on Windows it asks only for a dot in the name, and it follows links. The doc now points at `confine.IsRunnable`. Only the doc changes; `Runnable` does what it did.

### Known limitations

* On Windows, `MkdirShared` checks that every entry of a folder's list was inherited, not from which folder it was inherited.
* The release workflow's run at a given commit, by hand, is not yet proved on GitHub's hosted runners.
* In a Linux user namespace that maps root over the host's files, as `unshare --map-root-user` makes, `/` is the overflow account's, and `filestest.Private` fails the test. In one that maps this account alone, as `--map-current-user` makes, it passes.

### API

Against v0.11.0, no exported name is removed, moved or changed: the API check finds no break from v0.11.0 to v0.12.0 on darwin, linux or windows. Added, `experimental`: in `confine`, `IsRunnable` and `IsRunnableFile`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.11.0 to v0.12.0, as `task size` counts them: appdirs 799, unchanged; confine 3,436 to 3,601; filestest 201, unchanged; lock 561, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 4,091, unchanged; write 2,030 to 2,031; and internal/winapi 661, unchanged. 11,823 to 11,989 in all, 166 more: 11,989 of the ceiling's 11,989, with no headroom. treesum: 504, unchanged.

go-files v0.12.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.2.0, all unchanged since v0.11.0. Its youngest requirement, github.com/birdtable/go-testkit v0.2.0, tagged 2026-11-21, is 1 day old on 2026-11-22; golang.org/x/text v0.44.0, published 2026-11-09, is 13 days old.

## v0.11.0 (2026-11-22)

v0.11.0 adds one name to `trust/trusttest`, for a program's tests. No exported name is removed, moved or changed, and no package a program runs with changes, so there is nothing to check before upgrading.

### Added

**trust/trusttest**
* `SystemFile(t)` answers a file the system owns that this account neither owns nor may open to write, and its owner as `trust.OwnerOf` reads it and `trust.ReadOwned` takes it, for a test of a refusal of another account's file. The file is found, never named: the first of a short list per system (`ntdll.dll` in the system folder `GetSystemDirectory` gives on Windows, `/private/etc/hosts` and `/usr/bin/true` on macOS, `/etc/passwd` and `/bin/sh` on Linux and another Unix) that is a regular file reached with no link on the way, owned by another account, and refused to an open to write. In a Linux user namespace that does not map root, root's file is answered owned by the overflow account, `uid:65534` by default, not `uid:0`. Where none passes, the test is skipped when this account is root or SYSTEM, saying nothing is proved, and failed otherwise; each names every candidate and why it did not pass.

### Known limitations

* On Windows, `MkdirShared` checks that every entry of a folder's list was inherited, not from which folder it was inherited.
* The release workflow's run at a given commit, by hand, is not yet proved on GitHub's hosted runners.
* In a Linux user namespace that maps root over the host's files, as `unshare --map-root-user` makes, `/` is the overflow account's, and `filestest.Private` fails the test. In one that maps this account alone, as `--map-current-user` makes, it passes.

### API

Against v0.10.0, no exported name is removed, moved or changed: the API check finds no break from v0.10.0 to v0.11.0 on darwin, linux or windows. Added, `experimental`: in `trust/trusttest`, `SystemFile`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.10.0 to v0.11.0, as `task size` counts them: appdirs 799, unchanged; confine 3,436, unchanged; filestest 201, unchanged; lock 561, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 3,932 to 4,091; write 2,030, unchanged; and internal/winapi 661, unchanged. 11,664 to 11,823 in all, 159 more: 11,823 of the ceiling's 11,823, with no headroom. treesum: 504, unchanged.

go-files v0.11.0 requires golang.org/x/sys v0.50.0, golang.org/x/text v0.44.0 and, for its tests alone, github.com/birdtable/go-testkit v0.2.0, all unchanged since v0.10.0. Its youngest requirement, github.com/birdtable/go-testkit v0.2.0, tagged 2026-11-21, is 1 day old on 2026-11-22; golang.org/x/text v0.44.0, published 2026-11-09, is 13 days old.

## v0.10.0 (2026-11-22)

v0.10.0 adds eight names to `confine` and `write` and a new package, `filestest`, for a program's tests. No exported name is removed, moved or changed. Before upgrading, check four things a program may meet:

- **Windows volumes with no file IDs.** `confine`, `lock`, `appdirs`, `treesum` and `trust` now refuse, with `write.ErrNoFileIndex`, a file whose 64-bit index cannot tell it apart from another, as a WebDAV drive or some SMB servers give every file and ReFS gives some. They took two such files for one before. `confine.Below` refuses there too, where it answered that any path was below the folder.
- **Unclean paths in `confine.Resolve` and `confine.Below`.** An absolute path with `..` or a doubled separator is now taken and walked where the system takes it, where it was refused matching `fs.ErrInvalid`. On Unix the path is walked as written, so `tree/d/../x`, with `d` a link, is the `x` beside `d`'s target, and `Below(tree, ...)` refuses it with `ErrOutside`.
- **`trust`'s refusal texts.** Eighteen refusals that named a field of `Who` now say what the field stands for. Match the errors with `errors.Is`; a program that compared the text breaks.
- **go.mod.** It now requires `github.com/birdtable/go-testkit` for the module's tests alone. A program that imports go-files builds none of it, but it appears in `go mod graph`.

### Added

**confine**
* `MkdirShared(root, name)` makes folders other accounts reach, and `MkdirPrivate(root, name)` folders this account's alone. On Unix they are `Mkdir` with 0o755 and 0o700. On Windows a `MkdirShared` folder has no access list of its own and holds the folder above's inheritable entries alone, so who reaches it is that folder's say. Where a caller meets a refusal, with `ErrOutside`: a folder it made that is not this account's (or Administrators' where the token is elevated) or not empty when opened, and one whose list is not wholly inherited, as one swapped in with an entry of its own or a protected list. That includes every folder made under a folder above that has no inheritable entry: Windows gives such a folder the token's default list, with no inherited entry, so `MkdirShared` refuses it. A volume with no access lists is refused with `ErrNoAccessList`.
* `MkdirFresh(root, prefix)` makes one new folder of this account's alone under a name it picks, `prefix` and 16 random hex digits, and answers it opened, with its name, for `RenameNoReplace` to move into place. After 16 names taken it is refused matching `fs.ErrExist`; a prefix `Portable` would refuse in the name, or `.git`, matching `fs.ErrInvalid`. The folder is the owner's alone, but its name is `root`'s: an account that can write `root` can rename or remove it.
* `Nearest(start, marker, top)` answers the nearest folder at `start` or above it that holds `marker`, walked up by `start`'s own names with no link resolved. A link marker counts, a dangling one too. A `marker` `Local` refuses, an empty one, and a `top` that is not `start` or above it are refused with `ErrOutside` before any look; with no marker found, the error matches `fs.ErrNotExist`. The answer is not judged: hand it to `trust.Path(dir, trust.Folder, who)` before confining to it, or name a `top` you trust.
* `Readlink(root, name)` answers the target of the link at `name`, one hop, as the link holds it, with no link followed on the way. A program moving from `os.Root.Readlink` meets other refusals: a name with a link, junction or other reparse point before its last component is refused with `ErrOutside`, where `os.Root.Readlink` follows one that stays inside; a name that is no link matches `fs.ErrInvalid`, where it gave a bare `EINVAL`; and on Windows a reparse point that is neither a link nor a junction matches `ErrOutside` and never `fs.ErrNotExist`, which `os.Readlink` answered. A name that is not there still matches `fs.ErrNotExist`.
* `Remove(root, name)` and `RemoveAll(root, name)` remove a name in an `os.Root` with no link followed before the last component, where `root.Remove` follows one that stays inside. A link or junction at the last component, or in `RemoveAll`'s tree, is removed as the link and never walked. A name that is not clean and local, the root itself, and on Windows a component ending in a dot or a space are refused with `ErrOutside`. On Windows a file another process holds is tried again for about 600 ms, a read-only file is removed, and a refusal past that matches `fs.ErrPermission`.

**write**
* `Shared()` writes a file other accounts read: 0644 on Unix, 0755 with `Runnable`, and on Windows no access list of its own, so it holds the folder above's inheritable entries. It is taken on a volume with no access lists. `Shared` with `Mode`, in either order, is refused matching `fs.ErrInvalid` before anything is made, and `Swap` and `Append` refuse it. Over an old plain file under `KeepMode` or `KeepOwner` a Windows file keeps the owner-only list, and `Keep` and `PutBack` take `Shared` without applying it.

**filestest**, a new package for a program's tests
* `WriteFile(t, path, content)` writes the library's private file, and `WriteProgram(t, path, content)` a program the test then starts at once, with no "text file busy". Neither makes a missing folder, and each fails the test saying the path.
* `Private(t)` answers a fresh folder of this account's alone, which `trust.Path` judges a `trust.PrivateFolder` where on Unix it refuses `t.TempDir`'s. It is removed at the test's end, and a failed removal fails the test.
* `AllPortable(t, paths...)` fails a test once, naming each slash-separated path `confine.Local` refuses, each name in one `confine.Portable` refuses, and each pair that meets where a folder folds case or a normal form, with the same message on every system. `HostileNames()` answers the list of names and paths a program must refuse, each with the rule that refuses it.

**lock**
* A lock file this account may not open to write, or may not make in its folder, matches `fs.ErrPermission` on every system, Windows included, with nothing made.

### Changed

**confine**
* `Resolve` and `Below` take any absolute path, clean or not, and answer where the system takes it: walked as written on Unix, and on Windows, which takes a `..` by its spelling, as `filepath.Clean` gives it. A relative path is still refused matching `fs.ErrInvalid`, and so is a `folder` for `Below` that is not absolute and clean. A path the system refuses, as a trailing separator after a file, is refused with the system's own error. On Windows a device path (`\\?\`, `\??\`, `\\.\`) is still taken only clean.

**trust**
* The refusal texts that named a field of `Who` now say what it stands for: "the mounts named as trusted", "the folders named to be kept apart", "no file system type named as trusted" and "the overflow account setting". `ErrMountEntry`'s own text changes with them. Error identities, `Fix`, `Unsafe.Path` and every exported name are unchanged: match `ErrMount`, `ErrMountEntry`, `ErrInside` or `ErrOverflow` with `errors.Is`.

**The module**
* go.mod requires `github.com/birdtable/go-testkit`, the kit the module's own tests start from. No package of the module imports it, so a program that takes one builds none of it, and the module graph names no go-proc.
* `API.txt` is gone. A tag's exported surface is `go doc -all <package>@<tag>`, and `api/` holds what the release checks: the names each system exports alike, the breaks since the last tag, and the marks.
* `api/contract.txt` is the promise index: each line names a package, the test that proves the promise, the systems it holds on and the promise.
* What each package may import is said in its doc comment and held by the layer rows of `.golangci.yml`.

### Fixed

**confine**, **lock**, **appdirs**, **treesum**, **trust** and **write**, on Windows
* A file with no 64-bit index that tells it apart is refused, where two such files were taken for one and a file swapped in at a name could be missed. A zero index is what a volume with no file IDs gives every file, and an all-ones one what ReFS, whose real file ID is 128-bit, gives some files. The refusal is one value, `write.ErrNoFileIndex`, which matches `errors.ErrUnsupported`, so `errors.Is(err, write.ErrNoFileIndex)` holds of each package's refusal. `confine.Below` refuses on such a volume, where it would have answered that any path is below a folder. `write` already refused such a file but in two compares, which now refuse it too.

**write**
* A `NoReplace` write whose temp name cannot be removed once the file is placed now finishes the write before it says so: the folder is flushed, and on Windows a mode without owner write leaves the name read-only. The error still says the file is in place and its temp file is left, and a flush that then fails joins `ErrNotDurable` to it.

**trust/trusttest**, on Linux
* `Bind` skips, as its doc says, on a kernel from 5.2 to 5.11, where it failed the test on 5.2 to 5.7. Each skip of a refused mount names the call refused, `open_tree` before 5.2 and `mount_setattr` from 5.2 to 5.11, besides its errno. Its doc now says that a caller mixing `Nosuid` and `NoexecWithoutNosuid` across processes runs those `Bind`s one at a time.

The library needs no privilege: its tests run with no root on Linux and no elevated shell on Windows.

### Known limitations

* On Windows, `MkdirShared` checks that every entry of a folder's list was inherited, not from which folder it was inherited.
* The release workflow's run at a given commit, by hand, is not yet proved on GitHub's hosted runners.
* In a Linux user namespace that maps root over the host's files, as `unshare --map-root-user` makes, `/` is the overflow account's, and `filestest.Private` fails the test. In one that maps this account alone, as `--map-current-user` makes, it passes.

### API

Against v0.9.1, no exported name is removed, moved or changed: the API check finds no break from v0.9.1 to v0.10.0 on darwin, linux or windows. Added, each `experimental`: in `confine`, `MkdirFresh`, `MkdirPrivate`, `MkdirShared`, `Nearest`, `Readlink`, `Remove` and `RemoveAll`; in `write`, `Shared`; and the package `filestest`, with `AllPortable`, `HostileName`, `HostileNames`, `Private`, `WriteFile` and `WriteProgram`. A tag's whole surface is `go doc -all <package>@<tag>`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.9.1 to v0.10.0, as `task size` counts them: appdirs 733 to 799; confine 2,728 to 3,436; filestest, new, 201; lock 529 to 561; nowait 44, unchanged; trust, trust/trusttest among it, 3,884 to 3,932; write 1,936 to 2,030; and internal/winapi 515 to 661. 10,369 to 11,664 in all, 1,295 more: 11,664 of the ceiling's 11,664, with no headroom. treesum: 462 to 504, at its ceiling of 504.

go-files v0.10.0 requires golang.org/x/sys v0.50.0 and golang.org/x/text v0.44.0, both unchanged since v0.9.1, and now github.com/birdtable/go-testkit v0.2.0, for its tests alone. Its youngest requirement, github.com/birdtable/go-testkit v0.2.0, tagged 2026-11-21, is 1 day old on 2026-11-22; golang.org/x/text v0.44.0, published 2026-11-09, is 13 days old.

## v0.9.1 (2026-11-21)

v0.9.1 closes a way for an account that is not root to name another account as its FUSE mount's mounter, in how `trust` reads Linux's `/proc/self/mountinfo`, and fixes a test helper, `trust/trusttest`'s `Bind`. No exported name is added, removed or moved. Upgrade every program that calls `trust` on Linux: read Security. Before upgrading, check the kernel and the seccomp profile your tests that call `trusttest.Bind` run under: `Bind` now needs Linux 5.12 and a profile that lets `open_tree`, `mount_setattr` and `move_mount` through, and skips its test, saying so and naming the errno, `ENOSYS` or `EPERM`, where either is missing; v0.9.0's named no kernel of its own. A skip is not a pass: a test that skips has shown nothing of the mount it asked for, so read a run's skips on a kernel before 5.12 or under a container engine's seccomp profile.

### Fixed

**trust/trusttest**
* `Bind` judges an entry held across processes as well as in one, so test binaries that share one namespace, as `go test ./...` in one `unshare` runs them, no longer stack a mount over a live one's entry or skip where one is free. It reads `/proc/self/mountinfo` before and after its mount, with no lock between processes and no wait: an entry where a `Bind`'s mount stands, its root a folder named `trusttest-bind`, is held, and of two mounts made over one entry at once the earliest keeps it and the later is undone, its `Bind` going on to the next entry. A `Bind`'s mount left by a process that ended without its unmount holds its entry while the namespace lasts, and the skip says so. Each mount is made with its flag set before it is placed, by `open_tree`, `mount_setattr` and `move_mount`, so `Bind` now needs Linux 5.12 and a seccomp profile that lets those three calls through, and skips, saying so and naming the errno, `ENOSYS` or `EPERM`, where either is missing. Its read of mountinfo splits each line on the kernel's one space alone, so a temp folder named with a `\r` or U+00A0 hides no `Bind`'s mount from another, and two processes' `Bind`s do not stack on one entry there.

### Security

**trust**, on Linux
* `trust` read a FUSE mount's mounter, and a mount's type, from `/proc/self/mountinfo` with each line split at every character Unicode counts as space, where the kernel separates the fields with one space and escapes only a space, tab, newline or backslash within one. An account that is not root, mounting FUSE with `allow_other`, as `user_allow_other` in `/etc/fuse.conf` lets it, with a source or subtype holding a `\r`, `\v`, `\f`, U+0085 or U+00A0 followed by `user_id=` and another account's number, was taken for that account: named as the reader's own, `Path` and `ReadOwned` passed the reader a name on a server the mounter runs, its owner and mode the server's word. A mount point so spelled could read as virtiofs, which has no mounter, or as another type. Each line is now split on the kernel's one space alone, so such a mount names the account that mounted it, and a name on it is refused, with `ErrNotOwners`, as on any mount of an account not trusted. v0.9.0 and every earlier version are affected. `TestAMountinfoLineIsSplitOnTheKernelsSpaceAlone` holds it.

The library needs no privilege: its tests run with no root on Linux and no elevated shell on Windows.

### API

API.txt is the same at v0.9.0 and at v0.9.1: `git diff v0.9.0 v0.9.1 -- API.txt` prints nothing. No name is added, removed, moved or changed.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.9.0 to v0.9.1, as `task size` counts them: appdirs 733, unchanged; confine 2,728, unchanged; lock 529, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 3,735 to 3,884; write 1,936, unchanged; and internal/winapi 515, unchanged. 10,220 to 10,369 in all, 149 more: 10,369 of the ceiling's 10,369, with no headroom. treesum: 462, unchanged.

go-files v0.9.1 requires golang.org/x/sys v0.50.0 and golang.org/x/text v0.44.0, both unchanged since v0.9.0. Its youngest requirement, golang.org/x/text v0.44.0, published 2026-11-09, is 12 days old on 2026-11-21.

## v0.9.0 (2026-11-20)

v0.9.0 adds five names, `trust.ErrMountEntry` and, in `trust/trusttest`, `Bind`, its type `Bound` and the two `Bound` values `Nosuid` and `NoexecWithoutNosuid`, and changes no signature. `trust` now judges each folder of `Who.Mounts` before it lends a mount's pass. Before upgrading, check each `Who.Mounts` entry a program names: an entry that is not absolute and clean, lies below a name an account but root may change, is a link, is no mount's root, or names nothing now refuses the call with `ErrMountEntry`, where before it lent its pass or named none. `ReadOwned` now reads `Who.Overflow` from its `mounts`, and refuses it with `ErrOverflow` outside a test in a Linux namespace that maps no root, where before it ignored it.

### Added

**trust**
* `ErrMountEntry`, the refusal of a folder of `Who.Mounts` that is not a mount's root at a name only root can move, with the entry as `Unsafe.Path`; it matches `ErrMount` too. An entry that passes is not vouched for by whose ask it was mounted on: a mount point a root helper fills for whoever plugs a disk in, as `/media/usb0`, lends its pass to that disk.

**trust/trusttest**
* `Bind(t, how)`, which gives a test on Linux, with no root, a mount nosuid (`Nosuid`) or noexec and nodev without nosuid (`NoexecWithoutNosuid`) for trust to judge: it binds a folder of the test's temp folder over the first folder real root made of `/mnt` and `/srv`, whatever it holds, only in a user namespace other than the first, as `unshare --user --map-current-user --mount --keep-caps` makes, and returns that entry and a folder of this account's on the mount, which a test walks with `trust.Who{Overflow: true, Mounts: []string{entry}}`. Parallel tests may each call it. It skips, saying why, off Linux, in the first user namespace, where it may not mount, where no folder qualifies, and where the temp folder's disk is one whose flags trust does not judge, as a tmpfs `/tmp`.

### Changed

**trust**
* `Path`, `Held` and `ReadOwned` judge each folder of `Who.Mounts`, at every call and before the name, and refuse the call with the new `ErrMountEntry` unless the folder is absolute and clean, every name above it is one only root may change, with the call's entries above it, judged first, shallowest first, as the walk's `Who.Mounts`, so nested entries pass where each is named and none vouches for itself, it is no link, and it is the root of a mount: on Linux by its mount (statx's `STATX_ATTR_MOUNT_ROOT`, so a disk bound over a folder of the same disk counts, and a kernel before 5.8 tells none), on macOS and every other Unix by a device other than its parent's. The folder's owner is not judged, so an account's `/run/user/<uid>` passes. An entry that is a link, a folder an account made, or one whose disk is not mounted, which named the disk beneath it, lent a mount's pass before; an entry that names nothing is now refused with `ErrMountEntry` for every call, never matching `fs.ErrNotExist`. Windows reads no `Who.Mounts`, as before.
* `ReadOwned` reads `Who.Overflow` from its `mounts` too, as `Path` and `Held` do, where any of them sets it, behind the same gates, so a test in a namespace that maps no root can read a file below a `Who.Mounts` entry; outside them it refuses with `ErrOverflow`, reading nothing, where it ignored the field before. A read that sets no `Who.Overflow` is unchanged.

**appdirs**
* `Temp` and `TempOverflow` take the judgement of `trust` above: a `Who.Mounts` entry `trust` refuses refuses them too, before anything is made, and one that names nothing is no longer taken for the temp folder not yet made.

The library needs no privilege: its tests run with no root on Linux and no elevated shell on Windows.

### API

Against v0.8.0, API.txt gains five lines and loses none: `const trust/trusttest.NoexecWithoutNosuid`, `const trust/trusttest.Nosuid Bound`, `func trust/trusttest.Bind(t testing.TB, how Bound) (entry, dir string)`, `type trust/trusttest.Bound int` and `var trust.ErrMountEntry`, each marked `experimental`. No name is moved, removed or changed.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.8.0 to v0.9.0, as `task size` counts them: appdirs 733, unchanged; confine 2,728, unchanged; lock 529, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 3,369 to 3,735; write 1,936, unchanged; and internal/winapi 515, unchanged. 9,854 to 10,220 in all, 366 more, at the ceiling of 10,220 with no headroom. treesum: 462, unchanged.

go-files v0.9.0 requires golang.org/x/sys v0.50.0 and golang.org/x/text v0.44.0, both unchanged since v0.8.0. Its youngest requirement, golang.org/x/text v0.44.0, published 2026-11-09, is 11 days old on 2026-11-20.

## v0.8.0 (2026-11-20)

v0.8.0 adds two names, `appdirs.HomeVar` and `appdirs.Sources`, and removes or changes no other. They say which variables `HereWith` reads, for a program that may not name the system. Nothing to change before upgrading.

### Added

**appdirs**
* `HomeVar`, the variable `HereWith` reads the home from on the system it is built for (`USERPROFILE` on Windows, `HOME` on every Unix system), and `Sources(layout)`, for each of the five folders the variable `For` reads it from there, or `""` where the home alone moves it. A test that may not name the system builds its program's environment from `map[string]string{appdirs.HomeVar: dir}` and sets the variables `Sources` names, to give each of a parallel test's programs folders of its own.

The library needs no privilege: its tests run with no root on Linux and no elevated shell on Windows.

### API

Against v0.7.0, API.txt gains two lines and loses none: `const appdirs.HomeVar` and `func appdirs.Sources(layout Layout) (Folders, error)`, each marked `experimental`. No name is moved, removed or changed.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.7.0 to v0.8.0, as `task size` counts them: appdirs 686 to 733; confine 2,728, unchanged; lock 529, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 3,369, unchanged; write 1,936, unchanged; and internal/winapi 515, unchanged. 9,807 to 9,854 in all, 47 more, at the ceiling of 9,854 with no headroom. treesum: 462, unchanged.

go-files v0.8.0 requires golang.org/x/sys v0.50.0 and golang.org/x/text v0.44.0, both unchanged since v0.7.0. Its youngest requirement, golang.org/x/text v0.44.0, published 2026-11-09, is 11 days old on 2026-11-20.

## v0.7.0 (2026-11-20)

v0.7.0 adds one name, `appdirs.HereWith`, and removes or changes no other. It is `Here` with the caller's environment, for a program that may not name the system. Nothing to change before upgrading.

### Added

**appdirs**
* `HereWith(app, layout, env)`, `Here` with the caller's environment. It takes the system from its build constraints as `Here` does, reads the home from `env` (`USERPROFILE` on Windows, `HOME` on every Unix system, as `os.UserHomeDir` reads it) and every other variable from `env` too, and answers exactly as `For` does: a nil `env`, or an empty home, is `ErrHome`, and it never falls back to the process's own home or environment. A program that may not name the system can now give each of a parallel test's programs an environment of its own.

The library needs no privilege: its tests run with no root on Linux and no elevated shell on Windows.

### API

Against v0.6.0, API.txt gains one line and loses none: `func appdirs.HereWith(app string, layout Layout, env func(string) string) (Folders, error)`, marked `experimental`. No name is moved, removed or changed.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.6.0 to v0.7.0, as `task size` counts them: appdirs 656 to 686; confine 2,728, unchanged; lock 529, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 3,369, unchanged; write 1,936, unchanged; and internal/winapi 515, unchanged. 9,777 to 9,807 in all, 30 more, at the ceiling of 9,807 with no headroom. treesum: 462, unchanged.

go-files v0.7.0 requires golang.org/x/sys v0.50.0 and golang.org/x/text v0.44.0, both unchanged since v0.6.0. Its youngest requirement, golang.org/x/text v0.44.0, published 2026-11-09, is 11 days old on 2026-11-20.

## v0.6.0 (2026-11-20)

v0.6.0 adds one name, `write.ErrNoFileIndex`, and removes or changes no other. On Linux, `trust` now refuses a disk mounted `noexec` without `nosuid` as it refuses one mounted `nosuid`, until `Who.Mounts` names it. On Windows, `write` refuses a volume or file whose index cannot tell two files apart, and on every system `NoReplace` places only the file written. Read Breaking and Security before upgrading.

### Breaking

**trust**, on Linux
* `Path`, `Held`, `ReadOwned` and `appdirs.Temp` refuse a name on a disk mounted `noexec` without `nosuid` with `ErrMount`, as they refuse one mounted `nosuid`, until `Who.Mounts` names a folder on the same device. No CIS or STIG profile, systemd's `tmp.mount` or udisks mounts a disk so. These do, and carry the cost: a systemd unit's `NoExecPaths=`, which remounts each path `noexec` alone, so in a unit with `NoExecPaths=/` a walk is refused at `/` until `Who.Mounts` names each disk it crosses; a disk mounted in fstab with `noexec` alone; and a ZFS dataset with `exec=off`.

**trust/trusttest**, on Linux
* `Perm` calls `Held` with no `Who`, so a private want on a disk mounted `noexec` without `nosuid` now fails a program's test with "it is not private to this account", whatever the mode, as one on a disk mounted `nosuid` already did in v0.5.0. `Perm` has no `Who` to name the mount with, and its doc now says so: a test that needs a private name keeps it on a disk without those flags, as a GitHub runner's work folder is, or on a tmpfs.

### Added

**write**, on Windows
* `ErrNoFileIndex`, matching `errors.ErrUnsupported`: the refusal of a file whose 64-bit file index cannot tell it from another, as Fixed says.

### Fixed

**write**, on Windows
* A file whose 64-bit file index reads zero or all-ones is refused, where `os.SameFile` would call any two such files the same and miss one swapped in at the name. A zero index is a volume's answer (every file on a WebDAV drive or some SMB servers); an all-ones one is a file's (ReFS, whose 128-bit ID the 64 bits cannot hold, for some files). `File`, `Keep`, `PutBack`, `Swap` and `Append` each read the index of a handle they hold and refuse with the new `ErrNoFileIndex`. FAT32 answers a non-zero directory-entry index (measured on one FAT32 volume) and is refused earlier anyway for want of access lists; exFAT was not measured. Reading ReFS's 128-bit ID, and the compares still unguarded (`heldBy`, and `NoReplace`'s second look at the placed name), are left for a later release.

**write**
* `NoReplace` places only the file written. On Windows it links by the handle held on the file written, so a file put at the temp name after the last check is never linked (where the swap took the written file's last name, NTFS refuses the link, and the write is refused as swapped). On Unix, where no call links a descriptor on every system, it links by the temp name, reads the name against the file written, which the write holds open from the last check, and takes a file that is not it away again and refuses the write as swapped; a process that opens the name between the link and the take-away has the other file, and a take-away that fails says so. A close that fails on the handle held to the end of the write, after the file is in place, is an error that says the file is in place.

### Security

**trust**, on Linux
* An account's stick that usbmount mounts with its default options, `noexec` and `nodev` without `nosuid`, no longer passes on the owners its volume holds, so a file its maker set to root's is no longer taken as root's. A mount without `nosuid` passed because whoever can forge owners there can already plant a program setuid-root, and `noexec` takes that program away. A FUSE mount root's helper made `noexec` without `nosuid` is refused so too. The `noexec` flag is read by fstatfs on the name held, and the refusal is shown with no root, on a disk bound `noexec,nodev` in a user and mount namespace.

The library needs no privilege: its tests run with no root on Linux and no elevated shell on Windows.

### API

Against v0.5.0, API.txt gains one line and loses none: `var write.ErrNoFileIndex`, marked `experimental`. No name is moved, removed or changed.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.5.0 to v0.6.0, as `task size` counts them: appdirs 655 to 656; confine 2,728, unchanged; lock 529, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 3,345 to 3,369; write 1,683 to 1,936; and internal/winapi 494 to 515. 9,478 to 9,777 in all, 299 more, at the ceiling of 9,777 with no headroom. treesum: 462, unchanged.

go-files v0.6.0 requires golang.org/x/sys v0.50.0 and golang.org/x/text v0.44.0, both unchanged since v0.5.0. Its youngest requirement, golang.org/x/text v0.44.0, published 2026-11-09, is 11 days old on 2026-11-20.

## v0.5.0 (2026-11-20)

v0.5.0 adds 29 names in five packages, changes one signature, `appdirs.Temp`'s, and removes nothing else. New are a way to judge a file already open (`trust.Held`), the commands that make a `Fix` (`Fix.Commands`), the programs a `#!` line starts (`trust.Interpreters`), helpers for the tests of programs that use `trust` (`trust/trusttest`), path and name checks in `confine` (`Resolve`, `Below`, `Portable`, `Collide`, `LinkFile`, `FileURL` and `FromFileURL`), `write.Swap` for replacing a running program, and three `appdirs` calls (`Here`, `System`, `TempOverflow`). `trust.Path` now follows a `..` after a link as the system does, and on Linux refuses a disk mounted nosuid until the new `Who.Mounts` names it: read Breaking and Security before upgrading. The module now requires `golang.org/x/text`, for `confine.Portable`.

### Breaking

**trust**, on Linux
* A name on a disk mounted nosuid, as udisks, fuse2fs run by an account and fstab's user option mount an account's stick or image, and as a CIS /home, /tmp or /var/tmp partition is mounted, is refused with `ErrMount`, which matches `ErrNotOwners`, until the new `Who.Mounts` names a folder on the same device; a `Who.Mounts` entry that is relative, or that cannot be read, names none. A FUSE mount root's helper made nosuid, as udisks mounts a stick with ntfs-3g or exfat-fuse, is refused so too until `Who.Mounts` names it; tmpfs, ramfs, overlayfs, NFS and a FUSE mount this account made are not judged by nosuid. In a systemd unit with `ProtectSystem=strict` or `DynamicUser=`, on a podman volume and in every bwrap or Flatpak bind, every disk is nosuid, so a walk is refused at / until `Who.Mounts` names each disk it crosses; a Docker bind is not nosuid. `ReadOwned` refuses it as `Path` does, unless a `Who` given it names the mount.

**appdirs**
* `Temp(app string, apart ...string)` is now `Temp(app string, who ...trust.Who)`: apart folders move to `Who.Apart`, and the `Who.FileSystems` and `Who.Mounts` of each `Who` reach both of its walks, so a temp folder on a nosuid /tmp, /var/tmp or TMPDIR disk passes once named.

### Added

**trust**
* `Held(f, last, who)` judges a file or folder already open as `Path` judges the last name of a path of the kind `last`, on its descriptor, never by a name, and walks no folder above it: its type, owner, mode bits and access lists, and the volume it is on, by `fstat`, `fstatfs` and on Linux `fgetxattr`, and on Windows by `GetSecurityInfo` on the handle, so a folder there is judged by its access list and not by the 0777 Go reports. Every rule `Path` keeps for the last name holds, with the same refusals, and no `Fix`: `Held` judges a file, not its name, so a fix for a name is `Path`'s to give. `Who.Apart` is held to the file's own file ID. How `f` was reached is the caller's: it is not held to root's sticky folder, and a program walks the folder with `Path` before it opens the name. On macOS, where the access list is read by the name, a name moved away or replaced is refused with `ErrReplaced`.
* `Fix.Commands()` gives a `Fix` as the commands that make it, each a `Step` whose `Argv` is one program's words, never quoted or joined: `chmod` with symbolic words and `chown -h root` on Unix, and `icacls /reset /L`, `icacls /inheritance:d /L` then `/remove:g *<SID> /L`, and `icacls /setowner *S-1-5-32-544 /L` on Windows. Each step acts on the name itself, never on what a link there names, as the walk judges a link by its own owner and list, and the owner step comes last. `Step.Admin` says a step needs root or an elevated prompt; no argv holds `sudo`. What the fix holds decides the system its commands are for, not the system this runs on. It gives `ok` false, and no steps, for a fix no command here makes whole: a path not absolute for the fix's system or holding a NUL, bits beyond the nine, another owner, a macOS or NFSv4 revoke, a SID that is not one, or Windows's and Unix's changes mixed. The caller quotes each word for the shell it names. Nothing in trust quotes or joins a command line.
* `Interpreters(path)` gives the programs a file's `#!` line would have the system start, in order, the last being the program the system runs, each read by that system's own rule, proven by starting scripts there: on Linux the first 256 bytes and up to 5 scripts in one chain, on macOS a line a newline or a `#` ends within 512 bytes and no script's interpreter a script. `#!/usr/bin/env x` ends at `/usr/bin/env`; env's argument is not read. It is an error matching the system's errno where the system starts none of it: a line naming no interpreter or cut, an interpreter not absolute, a name not a regular file, a chain the system refuses. A file with no `#!` line gives none, and so does every file on Windows; on FreeBSD and NetBSD a `#!` file is an error matching `errors.ErrUnsupported`.
* `Who.Mounts`, the folders whose nosuid disks are trusted on Linux, as Breaking says.

**trust/trusttest**, a new package, for the tests of a program that judges its paths with `trust`
* `Loosen(t, path, who)` lets its group or others read or write a name, by one mode bit on Unix and an allow entry for Users or Everyone on Windows; `Deny(t, path)` keeps this account out, by clearing the mode on Unix and an empty protected access list on Windows; and `Perm(t, path, want)` checks the mode this system keeps for `want` and, where `want` lets group and others nothing, that `Held` judges the name private to this account. Each puts back what it changed when the test ends, and skips the test, saying so, only where this account still opens a denied name, as root on Unix, or a Windows volume keeps no access lists.

**confine**
* `Resolve(path)` answers an absolute, clean path with every link on it followed one hop at a time, as the system follows them, a junction on Windows included, which `filepath.EvalSymlinks` has not followed since Go 1.23, and judges no ownership: a relative target is taken against the link's own folder, no path is cleaned before its links are read, so `d/../x` with `d` a link out leads out on Unix, a target rooted with no drive is on the link's volume, and the system's own `os.Stat` must find the same file at the end or the path is refused as changed. `Below(folder, path)` answers the name of the resolved path in `folder`, comparing folders by file ID, never by spelling. Both refuse, matching `ErrOutside`, more than 32 links (`ErrLoop`), and on Windows a target on a drive with no root (`C:x`).
* The README says how to ask whether a path is inside a root, with no new function: `filepath.Rel` and `filepath.IsLocal`, then open the name through the `*os.Root` already held, so the file system and not the string decides about links.
* `Portable(name)` answers whether one name means one file, and the same one, on every system, with a key two names share when a folder that folds case or Unicode normal form reads them as one. It refuses a name Windows reserves or strips, an 8.3 short name, a format character and any other character that shows as nothing and no normal form removes (the combining grapheme joiner, the variation selectors, the Hangul fillers), a character whose full case folding is several, a name whose composed or decomposed form one of these rules refuses (`≮`, which macOS keeps as `<` and a slash), and `.git` in any case. A name in any normal form passes: the key is the name decomposed, folded a character at a time and composed again, by `golang.org/x/text/unicode/norm`, so `café` composed and decomposed share one. Its `.git`, 8.3 and HFS+ rules are ported from go-git.
* `FileURL(goos, abs)` and `FromFileURL(goos, uri)` turn an absolute path into a `file:` URL and back for the system named, in the form Go's own `go` command writes, ported from its `cmd/go/internal/web` with the licence in NOTICE: `/a/b` is `file:///a/b`, `C:\a\b` is `file:///C:/a/b`, and `\\host\share\a` is `file://host/share/a`. Both refuse, matching `fs.ErrInvalid`, a path that is not absolute, a `.` or `..` element and a NUL byte, and `FromFileURL` refuses a user, port, query or fragment, the short forms `file:/a` and `file:a`, a host but `localhost` off Windows, and on Windows a drive as the host, a backslash, and an element ending in a dot or a space, holding a colon, or a device name such as `CON` or `NUL`. A host that starts with `;`, and the hosts `.` and `..`, are refused on every system. An 8.3 short name such as `PROGRA~1` passes, since its spelling can't be told from a plain name, so a caller that matches names resolves the path first. A system with no form here matches `errors.ErrUnsupported`.
* `Collide(root, a, b)` answers whether a folder reads two names as one file, by looking at what is there with no link followed, or by making, looking for and removing a probe: case and Unicode normalisation belong to the volume and the folder, not to `runtime.GOOS`. The probe is held open from its making until its removal, so a file put in its place is never taken for it, even where the file system reuses a freed inode number at once (ext4).
* `LinkFile` makes a symbolic link to a file, under `LinkFolder`'s refusals, never a hard link or a copy: on Windows it is set by handle on a new file, and an account without the privilege to make a symbolic link, as one without Developer Mode, is refused with `ErrNoFileLink`, matching `errors.ErrUnsupported`, with nothing made.

**write**
* `Swap(file, fresh, aside, opts...)` replaces a program that may be running: the old file is moved aside to the name the program gives, the new one takes its name, and the old one is moved back if that fails, so the name never ends without one of the two. Windows will not write over or remove a running program but renames one. The three names are plain names in one folder, compared by `confine.Portable`'s key, so `café` composed beside `café` decomposed, or `pass` beside `paß`, is refused before anything moves. Neither move goes over anything, so a taken aside name is refused with `fs.ErrExist` before anything moves, and a file put at the name between the moves is kept, with `ErrNotSwapped` where the put-back fails too: then the name may hold a file `Swap` never checked, which the caller must not run. `IfHolds` refuses a program that changed, and a link, folder or pipe at either name is refused. On Unix each move is a hard link and a removal; on Windows a rename by the file's handle with no replace, written through unless `NoSync`. Every option but `IfHolds` and `NoSync` is refused with `fs.ErrInvalid`.

**appdirs**
* `Here(app, layout)` is `For` on the system it runs on, with the system it is built for, `os.UserHomeDir` and `os.Getenv` read inside, and `System(goos, app, env)` names the machine-wide folder: `%PROGRAMDATA%\<app>` on Windows, never a share, `/Library/Application Support/<app>` on macOS, `/etc/xdg/<app>` elsewhere, never moved by `XDG_CONFIG_DIRS`.
* `TempOverflow(app, who...)` is `Temp` for a test in a Linux user namespace that maps this account and not root, where `/` and root's `/tmp` show as the kernel's overflow account and `Temp` refuses, naming it: both of its walks set `trust.Who.Overflow`, so `trust` trusts that account as root and judges every other rule as `Temp` does. It is for tests alone: outside a test binary in such a namespace it refuses with an error matching `trust.ErrOverflow`, and off Linux one matching `errors.ErrUnsupported` too, and nothing is made. `Temp` never sets `Who.Overflow`.

### Changed

**appdirs** and **write**
* A program's name in `appdirs` (`For`, `System`, `Here`, `Temp`) and a name in `write` (`Keep`'s copy, `Swap`'s three) are judged by `confine.Portable`, on every system, so each now also refuses an 8.3 short name, `.git`, a format character or another character that shows as nothing, and a character whose case folding is several. `appdirs` still refuses `..` inside a name. Every name in the two packages' own tests gives the answer it gave before.

**write**
* `Runnable`'s doc says how to ask whether this system would run a file: `exec.LookPath` on its absolute path, which checks the exec bit on Unix and `PATHEXT` on Windows. No function is added.

**The module**
* go-files now requires `golang.org/x/text` v0.44.0, whose `unicode/norm` alone `confine` links; `write`, `appdirs` and `treesum` link it through `confine`, and `lock`, `trust`, `trust/trusttest` and `nowait` do not.

### Fixed

**write**
* `Append` ends a torn last line before it appends: a log whose last byte is not a newline, as a crash in another writer's write can leave, gets a newline before the new line, in the same one write, so the new line never joins the half-written one. The torn line is kept as it is, never cut; the newline counts toward the cap, and a log moved aside keeps its torn line.

### Security

**trust**
* `Path` no longer cleans a link's target before its links are read: on Unix a `..` in a target, after a link, goes up from where that link leads, as the system goes, and is judged there, so a link to `d/../x`, with `d` a link elsewhere, is judged at the `x` the system opens and not the `x` beside the link; Windows still takes a target by its spelling, as the system does.
* On Linux, an account's stick or image that udisks, fusermount, fuse2fs or fstab's user option mounted nosuid no longer passes on the owners it holds, so a file its maker set to root's is no longer taken as root's; nor does a stick root's FUSE helper mounted nosuid, as udisks' ntfs-3g or exfat-fuse, whose owners come from a map on the volume. The nosuid flag is read by fstatfs on the name held, never by a path, and the refusal is proven with no root, on a disk bound nosuid in a user and mount namespace, and with root, in a privileged container.

**write**, on Windows
* A write opens the handle it renames by, and compares it with the file written, while it still holds that file, and keeps it open to the rename, so no other file can take the written file's record between the last check and the rename; it opened the handle after letting the file go.

Not yet proven natively: `trust/trusttest` as root on Linux; on Windows, the `/setowner` step and `LinkFile` by FSCTL, which need an elevated account, and `LinkFile` with Developer Mode switched, and `Collide` on a case-sensitive folder, which need an admin to set them up.

### API

Against v0.4.0, API.txt gains 30 lines and loses one, every new line marked `experimental`. The one it loses is `func appdirs.Temp(app string, apart ...string) (string, error)`, whose signature is now `func appdirs.Temp(app string, who ...trust.Who) (string, error)`, as Breaking says; no name is moved, and none is kept as an alias. The 29 new names:
* **appdirs**: `func Here(app string, layout Layout) (Folders, error)`, `func System(goos, app string, env func(string) string) (string, error)`, `func TempOverflow(app string, who ...trust.Who) (string, error)`.
* **confine**: `func Below(folder, path string) (string, error)`, `func Collide(root *os.Root, a, b string) (bool, error)`, `func FileURL(goos, abs string) (string, error)`, `func FromFileURL(goos, uri string) (string, error)`, `func LinkFile(root *os.Root, target, at string) error`, `func Portable(name string) (key string, err error)`, `func Resolve(path string) (string, error)`, `var ErrLoop`, `var ErrNoFileLink`.
* **trust**: `func Held(f *os.File, last Kind, who Who) error`, `func Interpreters(path string) ([]string, error)`, `method Fix.Commands() (steps []Step, ok bool)`, `type Step struct` with `field Step.Admin bool` and `field Step.Argv []string`, `field Who.Mounts []string`.
* **trust/trusttest**: `type Who int`, `const GroupReads Who`, `const GroupWrites`, `const OthersRead`, `const OthersWrite`, `func Deny(t testing.TB, path string)`, `func Loosen(t testing.TB, path string, who Who)`, `func Perm(t testing.TB, path string, want fs.FileMode)`.
* **write**: `func Swap(file, fresh, aside string, opts ...Option) error`, `var ErrNotSwapped`.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.4.0 to v0.5.0, as `task size` counts them: appdirs 487 to 655; confine 1,687 to 2,728; lock 529, unchanged; nowait 44, unchanged; trust, trust/trusttest among it, 2,319 to 3,345; write 1,332 to 1,683; and internal/winapi 494, unchanged. 6,892 to 9,478 in all, 2,586 more, at the ceiling of 9,478 with no headroom. treesum: 462, unchanged.

go-files v0.5.0 requires golang.org/x/sys v0.50.0, unchanged since v0.4.0, and golang.org/x/text v0.44.0, new. Its youngest requirement, golang.org/x/text v0.44.0, published 2026-11-09, is 11 days old on 2026-11-20.

## v0.4.0 (2026-11-19)

v0.4.0 adds two names, `nowait.Open`, in a package of its own, and `trust.AdminGroup`, and changes no signature. On Windows, `write` and `confine.Mkdir` now take modes and owners they refused before, where the owner-only access list gives no more than they ask. Nothing changes on Unix but the two new names. No change is needed to keep a program that builds against v0.3.0 working.

### Added

**nowait**, a new package
* `Open(name, flag, perm)` opens a clean absolute path outside any root as `os.OpenFile` does, and never waits for a pipe's other end, one call on every system: on Unix it opens with `O_NONBLOCK`, so a pipe a user names opens at once to be read, or is refused at once (`ENXIO`) to be written with no reader, and a program needs no file of its own per system for it. It adds nothing else: it follows a link at any component, as `os.OpenFile` does, and checks nothing of what it opened, so a program that must follow no link opens through `confine` instead. A path that is not absolute, or not clean, is refused, matching `fs.ErrInvalid`.

**trust**
* `AdminGroup()` is the system's admin group: on macOS the group named `admin` (gid 80 as a Mac ships), read by `os/user` at each call, with cgo or without it, and on every other system none, `ok` false. A lookup that fails, or a gid that is not a decimal 32-bit number, is an error, never a guess. It trusts nothing: a program that lets the admin group write its folders passes it to `Who.Group` itself, as `func(g uint32) bool { return ok && g == gid }`.

### Changed

**write** and **confine**, on Windows
* Windows takes write's `Mode`, `KeepMode`, `KeepOwner` and `Owner(-1, -1)`, and `confine.Mkdir`'s perms beyond 0o700, where the owner-only access list gives no more than they ask. Before, each was refused there.
  * A file written with `Mode` keeps the owner-only list, narrower than the mode, and a mode without owner write makes it read-only, as `os.Chmod` does. A mode without owner read, or with setuid, setgid or sticky, is refused with `ErrNoMode`.
  * A `NoReplace` write whose mode has no owner write leaves the placed name read-only: it reads the attribute once the file is in place, and sets it again where the remove of the temp name took it off. Where it cannot be read or set, or another file has taken the placed name, the write answers an error, never success over a writable file, and the other file is left as it is.
  * `KeepMode` keeps the old file's read-only attribute, and is refused with `ErrNoMode` over a file whose list grants any account but the writer's, SYSTEM and Administrators, and over a name that is neither a plain file nor a link, as a junction or a reparse point of a driver's own tag, a cloud-files placeholder that shows its tag among them.
  * `KeepOwner` is taken over a file the writer's account owns, and refused with `ErrNoOwner` over another's, Administrators' among them, and over a name that is neither a plain file nor a link, as a junction or a reparse point of a driver's own tag, a cloud-files placeholder that shows its tag among them. `Owner` with any ids but exactly -1 and -1, a negative one included, is still refused with `ErrNoOwner`. `Keep` refuses `KeepMode` and `KeepOwner` as before.
  * `Keep`'s copy keeps the read-only attribute of the file it copies, and `PutBack` brings kept's back, with a `Mode` given or not, as Unix gives both their source's mode.
  * `Mkdir` takes a perm with owner read, write and search, and makes the owner-only, protected folder; one without, or with a bit beyond the nine, is refused with `ErrNoMode`. A folder it made that has another owner or list when opened, swapped in at the name, is refused with `ErrOutside`, and nothing is removed.

### API

Against v0.3.0, API.txt gains two lines and loses none: `func nowait.Open(name string, flag int, perm fs.FileMode) (*os.File, error)` and `func trust.AdminGroup() (gid uint32, ok bool, err error)`, both marked `experimental`. No signature changes, no name is moved, and none is kept as an alias.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.3.0 to v0.4.0, as `task size` counts them: appdirs 487, unchanged; confine 1,654 to 1,687; lock 529, unchanged; nowait 44, new; trust 2,275 to 2,319; write 1,128 to 1,332; and internal/winapi 370 to 494. 6,443 to 6,892 in all, the ceiling with no headroom. treesum: 462, unchanged.

Most of the growth is on Windows: in write, the read-only attribute and the checks over the old file; in internal/winapi, the reads of a file's owner and access list that `KeepOwner`, `KeepMode` and `Mkdir` share.

go-files v0.4.0 requires golang.org/x/sys v0.50.0 and no other module.

## v0.3.0 (2026-11-18)

v0.3.0 removes one exported name, `appdirs.Option`, and `appdirs.Native` is now a constant, not a function. Four signatures change: `trust.ReadOwned`'s, which still takes the calls it took, `appdirs.For`'s, and `lock.Take`'s and `lock.Wait`'s. Most of the release is two things. `trust` on Linux now needs Linux 5.8 or later, judges a file system by its type, and refuses one whose owners it cannot judge. On Windows, what `write`, `lock`, `confine` and `appdirs` make now has an access list only its owner and SYSTEM reach. Each break below says the change to make, or, where there is none, that there is none but to accept it.

### Breaking

**trust**
* **Linux 5.8 or later.** On Linux, trust needs 5.8 or later, and below it fails closed: with no `STATX_MNT_ID` it cannot read a mount's type, so every name on tmpfs, ramfs, overlayfs, FUSE, NFS, 9p, btrfs, ZFS or a type `Who.FileSystems` names is refused, and only ext4, xfs and f2fs keep trust. An older kernel loses `$XDG_RUNTIME_DIR` and `/dev/shm`, and a btrfs or ZFS root. The same holds on any kernel where the process is not in `/proc`'s pid namespace, so `/proc/self` names nothing, as after `nsenter --mount` into a container but not its pid namespace (not under `unshare --pid` without `--mount-proc`, whose `/proc` still holds the process), and where a seccomp filter refuses `openat2` with ENOSYS, as `/proc/self/mountinfo` cannot then be held to the kernel's procfs. Where one refuses `openat2` with EPERM, as older container runtimes' default profiles did, every name on those types is an error instead, the container's own overlayfs root among them. Run trust in the pid namespace whose `/proc` is mounted, and let `openat2` through the seccomp filter, as newer default profiles do: there is no other way to keep trust on those types.
* `ReadOwned(path, owner, private, limit, mounts ...Who)` takes optional `Who` values, of which only `FileSystems` is read. A call with four arguments compiles as before; a variable of the old function type does not take `ReadOwned` until its type gains `...Who`.
* On Linux, a name on a file system whose owners trust does not judge is refused with the new `ErrMount`, which matches `ErrNotOwners`. Judged are ext2/3/4, xfs, btrfs, f2fs, ZFS, tmpfs, ramfs, overlayfs, FUSE and NFS. Refused are CIFS, 9p, vfat, exfat, squashfs (so a snap's files), erofs and every other type, until the new `Who.FileSystems` names it by its `statfs` type. A type of 0 is refused. Keep the files on a judged type, or name the type in `Who.FileSystems` only if you trust whoever serves that file system.
  * ext2/3/4, xfs and f2fs pass on a device whose major number is not 0. On major 0, and for every other type, trust reads the mount's own type from `/proc/self/mountinfo`, found by the mount's `statx` number, and passes only that type. So a 9p share of a host's ext4, tmpfs or overlayfs is refused as 9p, whatever type its server answers, until `Who.FileSystems` names 9p's own type, `0x01021997`.
  * On ZFS, a socket, fifo or device, such as a program's socket under a home folder on ZFS, is an error, its NFSv4 list unread. A socket in `$XDG_RUNTIME_DIR`, a tmpfs, is judged.
  * `ReadOwned` refuses all of these as `Path` does, unless a `Who` given to it names the type.
* On Linux, on an NFS mount that cannot show the server's access list, as NFSv3, a key, a `PrivateFolder` and `ReadOwned`'s private file are refused, matching `ErrOthersRead` and `errors.ErrUnsupported`: the server judges access by a list this process cannot read. Other kinds pass on the mode as before. Keep keys on a local disk, or on a mount that shows its list.
* On Linux, on an NFS mount, each name is opened again to read its NFSv4 list, at three costs. A name there this account may not read, such as a folder of mode `--x`, and a device, fifo or socket there, are now errors and go unjudged, where their list was read before. Each name read costs the server one OPEN. A device that an owner of the mount namespace binds over the name's path is opened, without blocking, before it is refused. To have such a name judged, give this account read on it, and keep a device, fifo or socket off NFS. The OPEN per name and the open of a bound device have no change to make but to accept them.
* On Linux, a file under `/proc` larger than 4 MiB is refused, and a call that reads one is an error. There is no change to make but to accept it.

**write**
* `Append` takes no default name for a full log's move. Without the `Aside` option, or with `Aside("")`, it is refused with the new `ErrNoAside` before anything is opened, and no line is written. Before, a full log moved to `<name>.1`. Add `Aside(name + ".1")` to every `Append` to keep the old name.
* On Windows, `SyncFolder` flushes the folder: it opens the folder again by its own handle, to write, with backup semantics, and calls `FlushFileBuffers`. Before, it checked the folder and flushed nothing. A volume that will not flush a folder is now an error matching `errors.ErrUnsupported`. A folder this account may not write to, or that another process holds sharing no write, now gives that open's error, matching `fs.ErrPermission` or a sharing violation. None is answered nil. A program that flushes a folder it may only read takes the error, or keeps its change in a folder it may write.
* On Windows, `KeepOwner` is refused with `ErrNoOwner` and `KeepMode` with `ErrNoMode`, both matching `errors.ErrUnsupported`, as `Owner` and `Mode` are. This holds in `File`, `FileFrom`, `FileIn`, `Keep` and `PutBack`, with a file at the name or none, and nothing is written. Before, both did nothing there, and the new file took its folder's access list. A program that passes either on every system leaves it out on Windows.
* On Windows, a file `write` makes (`File`, `FileFrom`, `FileIn`, `PutBack`, `Keep`'s copy and `Append`'s new log) has an access list that only the making account and SYSTEM reach. The list is protected, so nothing of the folder above is inherited. Before, the file took its folder's list, which Administrators, Users or a program's own group may have been on. A file a write replaces in place gets that list too, as `KeepMode` is refused there, so the program must give its list after the write to a file that other accounts or services read.
* On Windows, where that list cannot be held, or would shut this account out of what it makes, a file to make is refused with the new `ErrNoAccessList`, which matches `errors.ErrUnsupported`, and nothing is made. These are a volume that keeps no access lists (FAT, exFAT), a share that will not take this account as the owner of what it makes (ERROR_INVALID_OWNER), a volume that will not say whether it keeps access lists, and a place where this account cannot open by name what it makes with that list: under a restricted token or an AppContainer the list does not name, or on a share that keeps the list and knows this account by another SID (see Security). Where the cause is a denial, as under a restricted token, the error matches `fs.ErrPermission` too, so a handler that tests `fs.ErrPermission` takes its permission branch: test `ErrNoAccessList` first. Every write is refused there, a replace of a file already there included, as each write makes a new file first. A log already there is written as before until `Append`'s first move: the new log it then makes is refused, so `Append` starts failing at its first move, not at its first call. No option turns `ErrNoAccessList` off: keep the files on a volume that keeps access lists (NTFS, ReFS), run with a token and in a share that can open what this account makes, or handle `ErrNoAccessList`.
* On Windows, `Append` refuses a last name ending in a dot or a space with an error matching `fs.ErrInvalid` before it opens anything, so a log at the stripped name is left as it was. Before, it made the name with the end stripped, as the Win32 rules read it. Name the log with no dot or space at its end.

**lock**
* The note's path is the caller's, given whole as the new `note` argument: `Take(path, note string)` and `Wait(ctx, path, note string)`. `Holder` reads the note at the path it is handed, no longer `<path>.holder`, and `lock` names no note of its own. Pass `path + ".holder"` to `Take`, `Wait` and `Holder` to keep the old name.
  * With `note` `""` the lock has no note: `Take` and `Wait` remove none, a declined run is told `Held{}`, and `Note` is refused with the new `ErrNoNote`.
  * A note path that cleans to the lock's is refused. One that is the lock file by another case or a second name is left alone by `Take` and `Wait`, which win the lock, and is refused by `Note` and `Release`.
  * On Unix, a note takes the lock file's owner only in the lock file's own folder. In any other folder it keeps the lock file's mode and is owned by the process that writes it.
* On Windows, a lock file `Take` or `Wait` makes has the owner-only access list that `write`'s files have. Where `write` refuses with `ErrNoAccessList`, a lock file to make is refused with `lock`'s new `ErrNoAccessList` and nothing is made. A lock file already there is taken as before. Keep the lock file on a volume that keeps access lists (NTFS, ReFS), or handle `ErrNoAccessList`. A last name ending in a dot or a space is refused with an error matching `fs.ErrInvalid`. Before, the name was made with the end stripped. Name the lock file with no dot or space at its end.

**confine**
* On Windows, `Mkdir` refuses any `perm` but 0o700 with the new `ErrNoMode`, which matches `errors.ErrUnsupported` as `write.ErrNoMode` does, before anything is made. Before, it applied no perm there. Pass 0o700 on Windows. Each folder it makes has the owner-only access list, and what is made in the folder inherits it. Where `write` refuses with `ErrNoAccessList`, `Mkdir` is refused with `confine`'s new `ErrNoAccessList` at the first folder to make. Keep the folders on a volume that keeps access lists (NTFS, ReFS), or handle `ErrNoAccessList`. A last name ending in a dot or a space is refused with an error matching `fs.ErrInvalid`. Before, the name was made with the end stripped. Name the folder with no dot or space at its end. Linux, macOS and FreeBSD are unchanged.

**appdirs**
* `For`'s call is now `For(goos, app, home, env, layout)`, and the macOS layout has no default. `layout` is `appdirs.XDG` or `appdirs.Native`, constants of the new type `Layout`, which replaces the `Option` type and the `Native()` function. A call that names neither, the zero `Layout` among them, is refused with the new `ErrLayout` on every system, so a program that chose no layout finds out on the system it is tested on. Write `For(goos, app, home, env, appdirs.XDG)` for a call that passed no option, and `appdirs.Native` for one that passed `appdirs.Native()`.
* In the XDG layout, where `XDG_RUNTIME_DIR` is unset, `Run` is `""` and `For` gives the other four folders with an error matching the new `ErrRun`. Before, `Run` was put in `State`, whose files outlive the session. A caller checks the error before it uses `Run`, and one that keeps no socket goes on past `ErrRun`.
* `Temp` keeps v0.2.0's signature and still judges its folder with `trust`, so on Linux it takes the rules above with no `Who.FileSystems` to pass. A temp folder on a type trust refuses (CIFS, 9p, vfat and the rest), or, below Linux 5.8, on tmpfs, overlayfs, btrfs or ZFS, is refused. Set `TMPDIR` to a folder on a type trust judges.
* On Windows, `Temp`'s folder has the owner-only access list. Where `write` refuses with `ErrNoAccessList`, `Temp`'s folder to make is refused with `appdirs`' new `ErrNoAccessList` and nothing is made. Set `TMP` to a folder on a volume that keeps access lists (NTFS, ReFS), or handle `ErrNoAccessList`.

### Changed

**lock**
* The lock is `flock(2)`, or `LockFileEx` on Windows, on the lock file `Take` opened and checked, so the file is opened once, and go-files no longer requires `github.com/gofrs/flock`. Once it holds the lock, `Take` reads the name again and refuses the lock unless the name is still that file, so a file, link or pipe put there after the check is still never locked. `Lock.File` still refuses with `ErrNoInherit` on every system, and `lock` still doesn't build on aix or solaris.

### Fixed

**lock**
* A `Lock` the program keeps no reference to is held until `Release` or the process exits, as `Lock`'s documentation says. Before, the garbage collector could close its file and drop the lock while the program ran, so a second run could take it.

### Security

**write, lock, confine and appdirs on Windows**
* The private defaults are private. A file or folder that `write`, `lock`, `appdirs.Temp` and `confine.Mkdir` make with no mode asked is made with an owner-only access list in the same call that makes it. So it never has its folder's list, even for a moment. Before, a key written 0600 or a temp folder made 0700 was readable by every account its folder let in.
* A make this account could not open again by name is refused, not left. Each file or folder made with the owner-only list is first made on a throwaway name in the same folder and removed. Where this account cannot then open it by name to read and write, as under a restricted token or an AppContainer the list does not name, or on a share that keeps the list and knows this account by another SID, the make is refused with the package's `ErrNoAccessList` and nothing is made. The denial is in the error, which matches `fs.ErrPermission` too, so test `ErrNoAccessList` first. Before, such a file was made and left, and the program's next open of it was denied. The try is made only where the name is not there already, so a `Take` of a lock file there, or a `Mkdir` over folders there, makes nothing, on a read-only or full volume too. A process killed in that instant leaves the throwaway name, `.probe-` and random letters, empty, for the caller to remove, and so does a removal of it that fails: the error names its path, and is `ErrNoAccessList` only where the throwaway could not be opened by name either. A file make's handle is the create's own, with no right to delete, so a lock's contender opening a new lock file is not refused for sharing.

**write**
* A temp name removed and made again between the temp file's close and the last check before the rename is refused. The write holds a descriptor of its temp file, opened before the one that wrote it is closed, until that last check, so a file made at the name cannot take the freed inode number, which Linux gives to the next file made. Before, anyone who could write the folder could have their own file put in place, unflushed, between the close and the rename. `Check` runs on that held descriptor. Between the last check and the rename, which goes by the name, a file put at the temp name is still put in place, as before.

**trust**
* Right in root's sticky folder, such as `/tmp`, another account's folder is refused with no `Fix`, since making it root's would leave it refused as root's. When this account is root, its own folder there passes. The sticky folder's rules now come before the owner's.
* On Linux, a name on an NFSv4 mount is judged by the server's access list, `system.nfs4_acl`, by the same rule as a macOS access list, in NFSv4's rights.
  * An allow entry giving another account a right that changes the name is refused with `ErrOthersWrite`.
  * On a key, `ReadOwned`'s private file or a `PrivateFolder`, an entry giving another account READ_DATA or EXECUTE, which a server reads a file for, is refused with `ErrOthersRead`. A mode of 0700 did not show it.
  * `OWNER@` is the owner and `GROUP@` the group; a named principal is never trusted. A `GROUP@` or `EVERYONE@` entry within WRITE_DATA, APPEND_DATA and DELETE_CHILD, as the Linux NFS server derives from the mode, is judged as the mode's bit for its class is. An entry of a type trust does not read, or a list that does not parse, is refused.
  * The list is read on the file held open, never by its path under `/proc/self/fd`, which an owner of the mount namespace could mount over to answer a clean list, or none. The name is opened again through `/proc/self/fd`, and that descriptor is held to the open one by mount number, device and inode before the list is read. Another file there, or any error before the read, leaves the name unjudged; it is never read as having no list.
* On Linux, a FUSE mount's `user_id=` is read only where this process's user namespace is the initial one and is the owner of its mount namespace, read by `NS_GET_USERNS`. Elsewhere every FUSE name is refused, as of a mounter not named. `user_id=` is numbered in the mounter's namespace: before, a reader in a user namespace of its own took a host account's `allow_other` mount as its own or root's, and host root that joined a rootless container's mount namespace read its fuse-overlayfs as root's. A container with no user namespace of its own reads as the host. `/proc` is trusted as the kernel's, and a loop or udisks mount is judged by what its files report.
* On Linux, what trust reads under `/proc` is held to the kernel's procfs, since an owner of a joined mount namespace may mount over `/proc`, or bind another procfs file there, such as a process's own `cmdline` over `/proc/self/mountinfo`.
  * `/proc/self/mountinfo` is opened by `openat2` from `/proc`, held to a procfs root by `fstatfs` and inode 1, crossing no mount and following no magic link. A mountinfo not so held names no mounter, so a name on a FUSE mount is refused with `ErrNotOwners`.
  * `Who.Overflow`'s `uid_map` and overflow account are read only from a file `fstatfs` shows is on procfs. Each file is read up to 4 MiB.
  * The user and mount namespaces come from a pidfd of this process by Linux 6.11's namespace calls, and on an older kernel from `/proc/self/ns`. Each is held to nsfs, and to its type by `NS_GET_NSTYPE`, before `NS_GET_USERNS` is asked of it.
* On Linux, a name on a mount whose server or image reports any owner, as CIFS, 9p, vfat or squashfs, no longer passes on the owners it reports (see Breaking). A 9p share of a host's disk, tmpfs or overlayfs, whose server answers `fstatfs` with the host's type, is refused as 9p is: by its device's major number for a disk, and by the type mountinfo gives its mount for any other. A name on ZFS carrying `system.nfs4_acl_xdr`, the NFSv4 list TrueNAS SCALE enforces and trust does not read, is refused with `ErrMount`. The type and that list are read on the name held, never by a path.
* Not yet judged: an account's ext4 stick that udisks mounted stays trusted on the owners it holds, as in v0.2.0, and so, from Linux 5.8, does a stick udisks mounts through root's FUSE helper, ntfs-3g or exfat-fuse, on the owners its volume gives, until v0.5.0.

### API

Against v0.2.0, gorelease reports the same on Linux, macOS and Windows. Its incompatible changes are each in Breaking above:
* `appdirs.For`'s signature, `appdirs.Native` changed from a function to a constant, and `appdirs.Option` removed;
* `lock.Take`'s and `lock.Wait`'s signatures;
* `trust.ReadOwned`'s signature.

Its additions are `appdirs.ErrLayout`, `ErrNoAccessList`, `ErrRun`, `Layout` and `XDG`; `confine.ErrNoAccessList` and `ErrNoMode`; `lock.ErrNoAccessList` and `ErrNoNote`; `trust.ErrMount` and `Who.FileSystems`; and `write.ErrNoAccessList` and `ErrNoAside`. No name is moved, and none is kept as an alias.

### Size

Non-test Go lines outside internal/ but internal/winapi, v0.2.0 to v0.3.0: write 1,089 to 1,128, lock 440 to 529, confine 1,633 to 1,654, trust 1,649 to 2,275, appdirs 451 to 487, and internal/winapi, new, 370; 5,262 to 6,443 in all. treesum: 462, unchanged. Most of the growth is trust's Linux checks of mounts, procfs and NFSv4 lists, and all of trust's 626 added lines are mechanism those checks need. The rest is Windows: the owner-only access list, made by one helper in internal/winapi with its try that this account can open by name what it makes, and the folder flush. It also counts the caller's note and log names, the layout `appdirs` now requires, and the Windows calls write, lock and confine now share in internal/winapi.

go-files v0.3.0 requires golang.org/x/sys v0.50.0 and no other module.

## v0.2.0 (2026-11-18)

v0.2.0 removes no exported name. Four signatures change, and several defaults that were the library's choice are now the program's. Each break below says the change to make.

### Breaking

**write**
* `Append(ctx, root, name, line, limit, opts ...LogOption)` takes the caller's context first, and options of their own type, `LogOption`.
  * It waits on another process's hold on the log until the context ends, not a fixed five seconds. The refusal now matches `context.Canceled` or `context.DeadlineExceeded`, no longer `os.ErrDeadlineExceeded`.
  * With no deadline it waits as long as the hold is kept. The hold is always tried once, so an ended context still writes to a log no other process holds.
  * `LogMode(perm)` sets the log's mode exactly, whatever the umask, at first and after each move. It is refused on Windows with `ErrNoMode`. A mode without owner read and write is refused.
  * `Aside(name)` names where a full log moves, in place of `<name>.1`. An `Aside` that is the log's own name, or one the volume reads as it, is refused.
* `Keep(file, folder, name string, opts ...Option)` makes the copy at the caller's name, in place of `now time.Time` and a timestamped name.
  * A taken name, a link among them, is refused with an error matching `fs.ErrExist`, and nothing is written.
  * A name that isn't one plain name in the folder is refused before anything is opened. That covers empty, `.`, `..`, a separator or colon, a trailing dot or space, and a name the system keeps.
* On Windows, an explicit `Mode` is refused with `ErrNoMode`, matching `errors.ErrUnsupported`, in `File`, `FileIn`, `FileFrom`, `Keep` and `PutBack`, and nothing is written. It was never applied there. Drop it: a new file takes its folder's access list. `PutBack`'s copy mode is not refused.
* On Windows, `File`, `FileIn`, `FileFrom` and `PutBack` refuse a name that isn't clean (a trailing or doubled separator, `.` or `..`), or that has a component ending in a dot or space, before anything opens, with an error matching `fs.ErrInvalid`. A device name such as `NUL` is refused with or without `NoSync`.
* `Check` gets a read-only descriptor of its own, opened by name after the written one is closed, in place of the written descriptor. So a `Check` that wrote to the temp file now gets an error, and a `Mode` or `KeepMode` that gives the owner no read is refused with EACCES before `Check` runs, with nothing put in place. With `Check`, give the owner read. A `Check` may run the file it checks.

**lock**
* `Lock.File` returns `(*os.File, error)`, and refuses on every system with `ErrNoInherit`, matching `errors.ErrUnsupported`. The lock is on a descriptor of gofrs/flock's own, so a child given the lock file wouldn't hold the lock. `Lock.Stat` is new for the file's information.
* The Unix lock is now taken through gofrs/flock, as on Windows. `Take` refuses the lock unless gofrs/flock's open is the lock file it opened and checked, so a file, link or pipe put at the name between the two is never locked. `lock` doesn't build on aix or solaris.
* `Take` and `Wait` write no `<name>.holder` note. One is written only when the holder calls `Note`. Until then a second `Take` is declined with `Held{}` ("another process holds the lock"), not the holder's details. Call `Note(nil)` after `Take` to have refused runs told who holds it. A note an earlier holder left is removed once the lock is won; a link there is removed as the link.

**trust**
* `Unsafe.Fix` is a `Fix` value, not a command line: `Path`, `Clear` and `Set` (mode bits), `Owner`, `Revoke` (a SID whose allow entries come off), and `Reset`. The zero `Fix` is none. Format it yourself; nothing in trust quotes a path for a shell.

**treesum**
* Digests start `t2:` and no longer cover the executable bit, so one tree has one digest on Linux, macOS and Windows. `Check` refuses a digest of any other format, v0.1's `t1:` included, with the new `ErrVersion`, before it reads the tree. A digest with no format prefix is refused with `ErrDiffers`. Check an old pin with the release that made it, or fetch the tree again, then `Sum` it anew. Set a run file's mode yourself, and choose what to run by its path, never its mode.

### Security

**trust**
* On macOS, `Path` and `ReadOwned` read each name's access list. They refuse an allow entry giving any account or group but root and this account (the file's owner, for `ReadOwned`) a right that changes the name, or that lets another read a key or a private file, with `Fix.Revoke` naming the entry. A list that can't be read is refused, matching `errors.ErrUnsupported`. An entry neither allow nor deny is refused with `ErrOthersWrite`.
  * The list is held to the file by device and inode. A name replaced between the two reads is read again, up to eight times. Then it is refused with the new `ErrReplaced`, which a later call may pass.
  * This account is trusted only by its kernel id, so an entry naming it by name is refused.
  * On FreeBSD, NetBSD and every Unix but Linux and macOS, whose lists aren't read, every name is refused.
* On macOS, a name on a volume that ignores ownership, as an external disk usually does, is refused with the new `ErrOwnersIgnored`, which matches `ErrNotOwners`.
* A name on a volume mounted by an account not trusted is refused with `ErrNotOwners`, wherever it is on the way. On Linux that is a FUSE file system's `user_id=`; on macOS, every volume's `f_owner`. `ReadOwned` trusts root and the owner it is asked for.
* A folder right in root's sticky folder, such as `/tmp`, on another device than that folder, is refused with `ErrNotOwners`, whoever it shows as owner. A bind mount of another volume, or a btrfs subvolume, there is refused too.
* When this account is root, root's own folder right in root's sticky folder passes as its own, on that folder's device only. For every other account, a folder of root's there is still refused.
* New kind `PrivateFolder`: a folder only its owner may read or write, judged as a `Key` is.
  * A mode or access-list entry that lets another account read it is refused with `ErrOthersRead`. That covers a Linux list's mask, macOS and Windows lists, and on macOS an entry giving search.
  * Its inherit-only entries are judged as its own, on Windows and macOS, all but CREATOR OWNER's.

**appdirs**
* `Temp` judges its folder as a `PrivateFolder`, before the make and after it. A temp folder made earlier that its group or others may read is refused, and its mode is left alone. Run as root with `/tmp`, it answers root's folder there.

**confine**
* `Open` never waits on a pipe. On Unix it opens with `O_NONBLOCK`, so a pipe at a name opens at once to be read, or is refused at once (ENXIO) for writing with no reader.

### Added

**confine**
* `Mkdir(root, name, perm)` makes each missing folder of a name beneath a root, with no link followed at any component, and answers the last as a root of its own.
  * A link or non-folder on the way is refused with `ErrOutside`. A folder swapped before its mode is set is refused, and its mode is left alone.
  * On Unix, `perm` is set exactly, whatever the umask, and the folder above is flushed. A `perm` beyond nine bits, or without this account's read and search, is refused with `fs.ErrInvalid`. On Windows `perm` is not applied.
* `LinkFolder(root, target, at)` makes `at` a link to the folder `target`: a symbolic link on Linux, macOS and FreeBSD, and a junction, which needs no privilege, on Windows.
  * It refuses an `at` that isn't a clean name below the root, or that passes a link on the way (`ErrOutside`), and a name already there (`fs.ErrExist`).
  * It refuses, with an `*os.LinkError` matching `fs.ErrInvalid`, a `target` that isn't a clean absolute path to a folder. That covers, on Windows, a letter not of a fixed or removable disk (a share, a mapped or `subst` letter among them), a letter defined only in one logon session, not mounted by the mount manager, or that `QueryDosDevice` fails on, a component ending in a dot or space, and mount data over 16 KiB. A `target` where nothing is gives the stat's own error in the `*os.LinkError`, such as `fs.ErrNotExist`.
  * On NetBSD and other systems it returns `errors.ErrUnsupported`. A refusal makes nothing.

**write**
* `Runnable()` writes a file that is run soon after.
  * On Unix the write holds `syscall.ForkLock`'s read side, so no child of this process holds the write descriptor (Linux's "text file busy").
  * The file is 0700 unless `Mode` or `KeepMode` says otherwise.
  * Under `Runnable`, `FileFrom` reads its reader whole before taking the lock; bound a large one with `io.LimitReader`.
* `KeepOwner()` gives the new file the owner and group of the file it replaces. On Unix, one this account may not give is refused, matching `fs.ErrPermission`. On Windows it does nothing.
* `SyncFolder(root, dir)` flushes a folder beneath a root, refusing a missing name, a non-folder, a link out of the root, or a pipe. On Windows it checks the folder and flushes nothing.
* On Windows, a write that isn't `NoSync` renames its file written through to disk. A volume that refuses that gets a plain rename and `ErrNotDurable`. NTFS and exFAT take it; SMB is not yet probed.

**trust**
* `Who.Apart` names folders a path may neither be nor lie below, compared by file ID, never by path. A match is refused with `ErrInside`, naming both paths. An empty entry, one not absolute and clean, or one that can't be read, is refused before any name is read.
* `OwnerOf(f)` is an open file's owner, read on its descriptor, as `uid:N` or a SID.
* `Unsafe.Path` is the name a refusal is about, as the walk reached it.

**appdirs**
* `Temp(app, apart...)` is the account's own temp folder for a program: `<temp>/<app>-<uid>` on Unix, `%TEMP%\<app>` on Windows. It is made 0700 when missing, and judged before and after the make, so a folder swapped for a link in between is refused. One that is, lies below, or holds a folder of `apart` is refused with `trust.ErrInside`. appdirs now imports trust.

**lock**
* `Lock.Stat` is the lock file's information, from the file `Take` opened and checked. After `Release` it is an error matching `fs.ErrClosed`.
* The README shows how to sweep the scratch folders stopped runs leave, safely, with no new function.

### Changed

**confine**
* On Windows, the refusal of a letter the mount manager doesn't list says so.

### Size

Non-test Go lines outside internal/, v0.1.2 to v0.2.0: write 689 to 1,089, lock 388 to 440, confine 1,028 to 1,633, trust 919 to 1,649, appdirs 236 to 451; 3,260 to 5,262 in all. treesum and apart: 450 to 462. The growth is the macOS access list, the Windows names and links, `Mkdir` and `LinkFolder`, `Runnable`, the new trust kinds, `Temp`, and the mount and device checks. An independent read found about 150 lines of it duplicated; v0.3.0 takes out what of that it can.

go-files v0.2.0 requires golang.org/x/sys v0.50.0 and github.com/gofrs/flock v0.13.2.

## v0.1.2 (2026-11-17)
### Added
- trust: `Who.Overflow` trusts the kernel's overflow account as root, and nothing more, for a test in a Linux user namespace that maps this account and not root, where every account the namespace does not map, root's `/` among them, shows as that one. `Path` refuses it with the new `ErrOverflow`, walking nothing: off Linux, test binary or not, where it matches `errors.ErrUnsupported` too; outside a test binary; and where `/proc/self/uid_map` cannot be read, maps root, maps none or maps the overflow id itself.
### Changed
- trust: on Linux, `Path`, `ReadOwned` and `Account` refuse with `ErrOverflow` a program that runs as the kernel's overflow account where `/proc/self/uid_map` is not the one line `0 0 4294967295`: in a user namespace that does not map it, the account is any the namespace leaves out, and every name it does not own shows as its own. In the first namespace, and in a container with no user namespace of its own, the overflow id is `nobody`, and a program run as `nobody` is served as at v0.1.0. In a namespace that maps part of the ids, as a rootless container's, a program run as `nobody` is newly refused.
- trust: on Linux, `Path`, `ReadOwned` and `Account` read the kernel's overflow account from `/proc/sys/kernel/overflowuid` before any name, and where it cannot be read they refuse every call with `ErrOverflow`, failing closed, as on a system with `/proc` not mounted.

The non-test Go lines, by the repo's own measure: 3260, and treesum 450 counted apart.

go-files v0.1.2 requires golang.org/x/sys v0.50.0 and github.com/gofrs/flock v0.13.2, as v0.1.1 does. A project that takes a module only once it is 14 days old can take it from 22 November 2026.


## v0.1.1 (2026-11-17)
### Added
- treesum: `Sum` gives a pinned digest of a folder tree beneath an os.Root, `t1:` and the SHA-256 of a listing of every entry by its slash path, and the listing itself; `Check` refuses a tree that is not the one a digest and its listing pin, naming the first entry that differs. Every entry is opened through confine and no link is followed: a link is hashed as its target's text, and one that leads out of the tree or loops is refused, as are a hard link, a device, a FIFO, a socket and a Windows junction. `Caps` bounds the entries and bytes a walk takes, and the steps its links take to resolve; a path of more than 4,095 bytes is refused with it, so the listing grows with the entries alone. The listing's format is in treesum/README.md, byte for byte.
### Changed
- go-files' own lint bans the modules weighed for a job and not taken (moby/sys/user, go-acl, securejoin, safeopen, continuity, go-filemutex, fslock, lockfile, renameio, atomicwriter, natefinch/atomic, safefile, tailscale atomicfile, xdg, configdir) in any file, gofrs/flock in lock/lock_windows.go alone, raw unix.Openat2 and unix.Renameat2 in confine's Linux files alone, and the kernel's lock calls (syscall.Flock, unix.Flock, windows.LockFileEx) in the system files of lock and of write's Append alone.

The non-test Go lines, by the repo's own measure: 3195, and treesum 450 counted apart.

go-files v0.1.1 requires golang.org/x/sys v0.50.0 and github.com/gofrs/flock v0.13.2, as v0.1.0 does. A project that takes a module only once it is 14 days old can take it from 22 November 2026.


## v0.1.0 (2026-11-16)
### Breaking
- lock: `Take` and `Wait` take no options.
### Added
- The first release of go-files: `write`, `lock`, `confine` and `trust`, taken from the module they were written in and cut to what os.Root does not already do, and `appdirs`, which is new. Each package's exported names are listed in API.txt, and a check fails when the source and API.txt differ.
- appdirs: `For` names the five folders a program keeps its files in, `Config`, `State`, `Cache`, `Run` and `Data`, on Linux, FreeBSD, macOS and Windows, from the system, the program's name, the home folder and a reader of the environment the program hands it, so it reads nothing itself. `Native` gives macOS's own layout under Library. `Cache` is never the same folder as `Config` or `Data`, nor one that holds them. `ErrApp`, `ErrHome` and `ErrSystem` refuse a name, a home or a system it cannot place. `Free` says how much room a folder has.
- write: `FileFrom` takes the content from an io.Reader. `Check` runs a function on the new file, read from its start, before it is put in place. `IfHolds` writes only over the file the program expects, and refuses with `ErrChanged` when it holds anything else, is gone or is not a plain file.
- write: `Append` adds a line to a log kept under a cap. At the cap the log moves to `<name>.1`, and a line is never cut. A link, or anything not a plain file, at the name or at `.1` is refused, and so is a log with a second name. The log is held against a second writer while it is checked, moved and written, for at most five seconds, then refused with os.ErrDeadlineExceeded.
- write: `ErrNoOwner`, for `Owner` on Windows, matching errors.ErrUnsupported; and `ErrNoHardLinks`, for `NoReplace` on a volume that keeps no hard links (FAT and exFAT on Windows), where nothing is written.
- lock: `Note` writes a note beside the lock, in `<name>.holder`, given the lock file's owner and mode, and `Holder` reads it back. The note is for a message only: a note that is missing, a link, not a plain file, cut short, over 64 KiB or naming no process reads as held by another process, never as an error. `File` gives the lock's open file.
- confine: `ErrNoExchange`, matching errors.ErrUnsupported, when the kernel or the file system cannot swap two names in one step.
- trust: `Path` checks a path from the top of its volume, following no link it has not judged, and answers it with no link left in it, or refuses it with an `*Unsafe` that says what was seen and the command that fixes it. The last name is a `File`, `Folder`, `Key`, `Program` or `Socket`. `Who.NoLinks` refuses a link anywhere on the path, and `Who.Group` lets a group the program names write a name. `ReadOwned` reads a whole file through one descriptor checked to be plain, owned and no larger than a limit. `Unsafe.Unwrap` gives the `Err` value a refusal matches, when there is one.
- trust: `Account` gives this account as `ReadOwned` takes an owner and the walk trusts it, `uid:N` on Unix and the SID on Windows, so a program reads its own file with no Windows code of its own. Where this account's SID cannot be read, it is the walk's own refusal.
### Changed
- write: every write is one recipe on os.Root: a hidden temporary file beside the name, made by an exclusive create at 0600, given its owner, content and mode on its own descriptor and flushed, checked to still be the file written, renamed over the name, and the folder flushed. A link at the name is replaced and its target is untouched. With `NoReplace`, a taken name gives an error matching fs.ErrExist. On Windows the folder is not flushed, `Mode` is not applied, and a read-only old file is made writable for the rename.
- lock: the lock is flock(2) on Linux, macOS, FreeBSD and the other Unix systems, and gofrs/flock on Windows, which is linked there alone. A link at the lock's name is refused and never followed, on Windows too. `Release` removes the note and drops the lock, even while a child forked on its way to exec still shares the descriptor.
- confine: `Open` opens in the kernel through golang.org/x/sys, never following a link: openat2 with RESOLVE_BENEATH and no links on Linux, O_NOFOLLOW_ANY on macOS, and elsewhere a walk by handle that checks each folder is the one it looked at. `RenameNoReplace` and `RenameExchange` use renameat2 on Linux and renameatx_np on macOS, through descriptors of the two folders. On Windows `RenameNoReplace` moves by handle, from folders it holds open with no share to delete, with NtSetInformationFile and ReplaceIfExists false, and refuses a name with a component that ends in a dot or a space; `RenameExchange` refuses there with `ErrNoExchange`. FreeBSD and the other systems refuse both, moving nothing.
- go-files takes golang.org/x/sys v0.50.0 and gofrs/flock v0.13.2, so a program that builds with it takes them as its least versions.
- trust: on Windows, `Path` checks a name by six rules of its owner and access list, where it refused every name before.
- trust: a link right in root's sticky folder, as `/tmp`, is refused whoever owns it, where a link of this account's passed before: any account can add a hard link to it there.
### Fixed
- write: on Windows, a rename over a file another process holds open for a moment, which Windows refuses as a sharing violation or as access denied, is tried again for about 600 ms. A denial from an access list looks the same, so it too reaches the caller about 600 ms late.
- write: `Append` counts the log's names again once it holds the log, so a link at the name after the look, swapped for a hard link to its target before the hold's check, is refused, and the line lands in no other file. On Unix the count comes from the look the check matched. On Windows the log is first opened again by its name, sharing no delete until the line is written or the log moved, and the count is taken through the handle after that: a remove of the name after that open is refused, and one before it is tried again.
### Removed
- write: `FollowLink`, `ErrOutside` and `ErrExists`, with no alias (a taken name under `NoReplace` matches fs.ErrExist), and the sweep of stale temporary files.
- lock: `Group`, `Mode`, `Option`, `TakeIn`, `WaitIn`, `ErrNotPermitted`, `ErrNotPlain`, `ErrNotTried` and `ErrOutside`, with no alias; the check that the holder's process is alive; and the making of the lock's folder.
- confine: `Create`, `List`, `Mkdir`, `Rmdir`, `Symlink`, `Unlink`, `OpenWith`, `NoMounts` and `Option`, with no alias. confine's README gives each one's stand-in on os.Root: `Create` is `Open` with O_CREATE|O_EXCL, `List` is `Open` and then ReadDir, and the rest are the root's own.
- trust: `Walk`, `Home`, `Stat`, `Ends`, `Read`, `ReadFile`, `RootOwned`, `AccountOf`, `InTheBlock`, `Opened`, `Quote`, the `Link` kind, the `Accounts`, `Facts`, `Failed`, `Look`, `Missing`, `Name`, `Subject` and `Want` types, `Who.Me`, `Who.Of` and `Unsafe.Owned`, with no alias, and the `trust/accounts` package. `Path` takes the place of `Walk` and `Home`, `ReadOwned` the place of `Read` and `ReadFile`, and `Who.Group` the place of a group reader.

The non-test Go lines, by the repo's own measure: 3195.

go-files v0.1.0 requires golang.org/x/sys v0.50.0 and github.com/gofrs/flock v0.13.2. A project that takes a module only once it is 14 days old can take this release from 22 November 2026 (x/sys from 20 November, flock from 22 November).

