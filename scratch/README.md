# scratch

`scratch` gives each run of a program a folder of its own, held by a lock for as long as the run
uses it, and sweeps away the folders of runs that ended without removing them, a killed run's
among them. A folder a run still holds is never removed, whatever its age. It imports the standard
library, `lock` and `confine`, and on Windows `internal/winapi`.

## Install

```sh
go get github.com/birdtable/go-files/scratch@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/scratch).

## Use it

```go
func ExampleMake() {
	dir, err := os.MkdirTemp("", "myprogram")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		log.Fatal(err)
	}
	defer root.Close()

	// First take away what stopped runs left. A folder a run still holds stays.
	left, err := scratch.Sweep(root, "run-", scratch.Options{})
	if err != nil {
		log.Fatal(err)
	}
	for _, l := range left {
		if l.Err != nil {
			log.Print(l.Err)
		}
	}

	f, err := scratch.Make(root, "run-")
	if err != nil {
		log.Fatal(err)
	}
	if err := root.WriteFile(f.Name()+"/out.txt", []byte("hello\n"), 0o600); err != nil {
		log.Fatal(err)
	}

	// Another run's sweep would leave it, here one that only looks.
	now, err := scratch.Sweep(root, "run-", scratch.Options{Dry: true})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(now), now[0].Held)

	if err := f.Remove(); err != nil {
		log.Fatal(err)
	}
	now, err = scratch.Sweep(root, "run-", scratch.Options{Dry: true})
	fmt.Println(len(now), err)
	// Output:
	// 1 true
	// 0 <nil>
}
```

## How it works

Built on `lock`, whose lock the kernel drops when its holder ends, however it ends, and on
`confine`'s make and removal, which follow no link. It adds the order of the two, the names, and
the sweep that goes by the lock files. The program configures the folder they are all made in, as
an `*os.Root`, and the prefix of the names; whether a sweep only looks (`Options.Dry`); and, for
folders it made before it used this package, which folder a lock file is for (`Options.Folder`).

A folder is `<prefix><16 hex digits>`, the digits random, and its lock file is beside it, the same
name and `.lock`.

1. `Make` makes the lock file and takes its lock, and only then makes the folder, for this account
   alone. A sweep that comes in between has the lock or has removed the file, and `Make` goes on
   under a new name, 16 at most. It does the same where anything is at the folder's name already,
   a link too: that stays as it is, and the lock file goes.
2. The run works in the folder. A sweep, in this process or another, finds the lock held and
   leaves it.
3. `Remove` removes the folder, then the lock file, and lets the lock go. A run that is killed
   lets its lock go too, and leaves both for a sweep.
4. `Sweep` lists the lock files of its prefix, takes each lock, not waiting, and removes the
   folder and then the lock file while it holds the lock. On Windows, which removes no file a
   process has open, the lock file goes once the lock is let go.

`Make` sweeps nothing: a program calls `Sweep` when it wants to, at its start perhaps.

### When `Make` fails

`errors.Is` tells the failures apart, and finds the cause beneath each.

| what went wrong | what the error matches |
|---|---|
| No lock could be taken, as on a volume with no file locks | `ErrNoLock` |
| The lock file could not be made or opened, as with a full disk, a root that is gone or too many open files | `ErrNoLock` |
| The lock file was refused for want of permission | `ErrNoLock` and `fs.ErrPermission` |
| The lock of each of the 16 names was held by another | `lock.Held`, by `lock.IsHeld`, and not `ErrNoLock` |
| Something was at each of the 16 folders' names | `fs.ErrExist`, and not `ErrNoLock` |
| The lock was taken, and the folder could not be made | the cause, and not `ErrNoLock` |
| The prefix is empty, or makes no portable name | `fs.ErrInvalid`, and not `ErrNoLock` |

### What a sweep answers

`Sweep` answers a `Found` for each folder: its name, whether it is held, and what went wrong.

| what is there | what `Sweep` does | what it answers |
|---|---|---|
| A folder and its lock file, the lock free | removes both | the name |
| A folder whose lock is held | leaves both | `Held` |
| A lock file with no folder | removes it | nothing, or `Err` where the lock cannot be taken |
| On Windows, a lock file or a folder that another process is just removing | leaves it to that process | nothing |
| On Windows, a lock file that another process has open, and shares for reading but not for its lock to be taken | tries for about 635 ms, each such file after the other, then leaves it, and the folder | what it finds then, or `Err` |
| On Windows, a lock file that another process has open and does not share even for reading | leaves it, and the folder | `Err`, at once |
| A folder that cannot be removed | leaves what is left of it, and its lock file, for the next sweep; goes on to the other folders | `Err` |
| A link, a pipe or a folder in place of a lock file | leaves it, and the folder | `Err`, matching `fs.ErrInvalid` |
| A link in place of a folder, its lock free | removes the link, never what it leads to | the name |
| A folder with no lock file | leaves it: nothing says whether a run uses it | nothing |
| A name of another prefix, or of another form | leaves it | nothing |

With `Dry` it answers the same, but for a failure only a removal would meet, and makes, removes
and changes nothing.

### Several prefixes in one folder

A sweep takes one prefix, so that programs, or the parts of one, can share a folder and each
sweeps its own. A program that makes folders of several prefixes sweeps once for each. An empty
prefix is refused by `Make` and by `Sweep`, matching `fs.ErrInvalid`. A prefix is best ended by a
`-`.

### Folders made before

A program that made such folders by names of its own hands `Sweep` an `Options.Folder`, which
answers the folder of a lock file, `run-x` for `held-x` say, or false for any other name. What it
answers has to be one plain name in the root that starts with the prefix and is not the lock file
itself; anything else is refused in `Err`, with nothing touched. Such a sweep passes over the names
`Make` gives unless `Folder` answers those too, so while both are about, a program sweeps twice.

## What is promised

- No sweep removes a folder whose run is alive, in this process or another, or one a run is just
  making.
- A folder of a killed run is taken by the next sweep, wherever the run stopped. This is tested by
  killing a child process at each step.
- No link is followed, in place of a lock file, in place of a folder or inside one.
- A folder that could not be removed keeps its lock file, so a later sweep finds it.

## What is not promised

- The folder they are made in is the program's to choose, and is to be one other accounts cannot
  write in, as `trust` or `appdirs` answers one. Who can write there can remove a lock file.
- A process the run started that outlives it holds no lock: the lock is the run's own. A program
  whose children work in the folder ends them before it ends.
- `Held` may be another sweep's lock, held for the instant it takes to remove the folder.
- A lock file may stay for a while after its folder is gone. That is no error, and a later sweep
  removes it.
- What the lock itself does not hold, on a network drive for one, [`lock`](../lock/README.md) says.
