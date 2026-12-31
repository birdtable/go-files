# inuse

`inuse` says which programs Windows lists as using a file, so a program that could not remove or
replace the file can say who to close. On every other system a file in use is removed and replaced
like any other, and `By` answers `ErrCannotAsk`. Experimental.

Built on Windows' Restart Manager, which installers ask the same question, and
[`golang.org/x/sys`](https://pkg.go.dev/golang.org/x/sys). It adds the call Go has no wrapper of,
one session ended on every way out, and the refusal of a question whose answer would be about
something else. The program configures nothing: it hands `By` a path.

## Install

```sh
go get github.com/birdtable/go-files/inuse@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/inuse).

## How it works

Ask once, after your own last try at the file has failed, and never on each try: one call costs far
more than a try does.

```go
func remove(path string) error {
	err := os.Remove(path)
	if err == nil {
		return nil
	}
	programs, askErr := inuse.By(path)
	if askErr != nil || len(programs) == 0 {
		return err // nobody the system lists, or it cannot be asked: the first error says all there is
	}
	var using []string
	for _, p := range programs {
		using = append(using, fmt.Sprintf("%q (process %d)", p.Name, p.PID))
	}
	return fmt.Errorf("%w; close %s and try again", err, strings.Join(using, ", "))
}
```

The answer is a hint for a person and no proof. A program it names may have let the file go since,
and nobody named does not say that nobody uses the file: a program may have let go between your try
and the call, or be one the system does not list. Decide nothing on it, and end no process by it:
Windows gives a process ID to a new process once its own has ended.

It asks and changes nothing: it ends and starts no program. This package does not open the file;
Restart Manager reads it by its name.

`By` looks at the path before it asks, and a path changed between the two is not seen: Restart
Manager then reads what the name leads to by then, and a pipe's server put there may act as your
account. So do not ask, from an account with more rights, about a path another account may change. Nor
about a file another account may hold: Windows gives each program's name, and may read that program's
own file for it as your account, wherever that file is.

What Windows was seen to answer, on GitHub's Windows machines:

- A program that holds the file, or runs from it, is named, and so is one that does so by another hard
  link of the file, one of another account, and your own program where it holds the file itself.
- For a file on a share, by its path or by a drive letter, only the programs of this computer that
  reached it by the share are listed. One that holds it on its own computer, or from a third, may not
  be named, so a list with nobody on it is `ErrCannotAsk` there.
- On NTFS, ReFS, FAT, FAT32 and exFAT, each on a virtual disk, a program that holds a file, or runs
  from it, is named. No other file system was tried, so a list with nobody on it is `ErrCannotAsk` on
  any other, and where the file system's name cannot be read. The name is the file system's own word:
  one that calls itself by another's is taken for that one.
- A file that is marked for removal while a program still holds it, so that its folder still lists it,
  is `ErrCannotAsk` on each of the five: Windows refuses the question.
- A file of this computer that is held over a share is used by `System`.
- A path of more than about 255 characters is not taken, and is `ErrCannotAsk`.
- One call took from 16 to 114 milliseconds.

## What it holds

| call | what it does |
|---|---|
| `By(path)` | Answers the programs Windows lists as using the file at `path`, a full path, in the order it lists them; one process may be there more than once, as one that runs several services. None and no error is a list with nobody on it. Anything else is an `*fs.PathError` matching `ErrCannotAsk`, and no programs. |
| `Program` | One program: `PID`, its process ID when the system answered, and `Name`, the name Windows shows for it, which its author chose, or a service's long name. The name is another program's text, given as it is: quote it, by `%q`, wherever it is shown. No path, command line or start time is given. |
| `ErrCannotAsk` | The question was not put to the system, or not answered, so nothing is known of who uses the file. It is never told as an empty answer. The error matches `errors.ErrUnsupported` too on every system but Windows, `fs.ErrNotExist` where there is no file at `path`, and not where the path's host was not reached, and `fs.ErrInvalid` for a question about no file, as the guards below say. It matches `ErrCannotAsk` alone where the system refused or failed: a Windows without Restart Manager, a folder whose entries this account may not read, a host that was not reached, a path longer than Restart Manager takes, nobody listed for a file on a share or on a file system other than NTFS, ReFS, FAT, FAT32 and exFAT, or a list that kept growing. |

## What it refuses

| guard | test |
|---|---|
| a path that is not full, a folder, a link, a junction, a device's, a pipe's or a stream's name, a wildcard, and a path on a host's pipes share, matching `ErrCannotAsk` and `fs.ErrInvalid`; a missing file, matching `ErrCannotAsk` and `fs.ErrNotExist` | `TestOnWindowsAQuestionAboutNoFileIsRefused` |
| a path whose host was not reached, matching `ErrCannotAsk` and not `fs.ErrNotExist` | `TestOnWindowsAHostThatIsNotReachedIsNoMissingFile`, and `TestAHostThatIsNotReachedIsNoMissingFile` in internal/winapi |
| a list with nobody on it for a file on a share, by its path or by a drive letter | `TestOnWindowsNobodyNamedOnAShareIsNoAnswer`, and `TestNobodyListedOnAShareIsNoAnswer` in internal/winapi |
| a list with nobody on it on a file system where Windows was not seen to name a program that holds a file, or whose name was not read | `TestNobodyListedIsAnAnswerOnlyWhereAHolderWasSeenNamed` in internal/winapi |
| a path longer than Restart Manager takes | `TestOnWindowsAPathLongerThanTheSystemTakesCannotBeAsked` |
| a reparse point that stands for another name, by its tag, matching `fs.ErrInvalid`; one that is the file itself, as a cloud drive or the system's own compression leaves, is asked about | `TestOnlyAReparsePointThatStandsForAnotherNameIsRefused` in internal/winapi |
| a file in a folder a junction leads to the pipes from, matching `fs.ErrInvalid`, the pipe's server seeing no client | `TestAFileInAFolderThatIsThePipesIsNeverAskedAbout` in internal/winapi |
| a Windows without Restart Manager, an error and no empty answer | `TestAWindowsWithoutRestartManagerIsAnError` in internal/winapi |
| a list the system did not give whole: one that failed, one that outgrew its room at each of 8 asks, or one that names nobody and says that somebody uses the file | `TestOnlyAListTheSystemGaveWholeIsAnAnswer` in internal/winapi |
| every system but Windows, matching `errors.ErrUnsupported` | `TestOffWindowsTheSystemCannotBeAsked` |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `By` | `ErrCannotAsk`, matching `errors.ErrUnsupported` | the same | Restart Manager's list for the one file: `rstrtmgr.dll`, from the system's own folder, loaded at the first call | `ErrCannotAsk`, matching `errors.ErrUnsupported` |
