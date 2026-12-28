# appdirs

`appdirs` names the folders a Go program keeps its files in, on Linux, FreeBSD, macOS and
Windows, says how much room a folder has and what kind of volume holds it, and makes the one
folder that is hard to make safely: the program's own temp folder. It imports the standard
library, `golang.org/x/sys` and this module's `trust`, which judges that folder, and `confine`, whose `Portable` checks a program's name.

## Install

```sh
go get github.com/birdtable/go-files/appdirs@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/appdirs). Runnable examples are in [example_test.go](example_test.go).

## How it works

Built on the XDG Base Directory layout, macOS's `Library` and Windows' `LOCALAPPDATA`, as
`github.com/adrg/xdg` reads them. `os.UserConfigDir` agrees on the XDG layout alone. On Windows it
is the roaming `%AppData%`, which `appdirs` never uses. It adds the system, the home folder and
the environment handed in, so a test on one system checks another's, a `Run` and a `Data` folder,
the folders programs are installed in, `Temp`, `ShortTemp`, `TempRoots`, `Free` and `Volume`. The program configures its name, the system, the home folder, the environment
reader, the `Layout` on macOS, and what `Temp`'s `trust.Who` values carry: its apart folders and mounts.

`For` is a pure function of what it is handed: the system, the program's name, the home folder
and a reader of the environment. It reads no environment and no disk, so a program run on Linux
tests its Windows folders, and a program that reads its environment once hands the same reader to
everything. It makes no folder: the program makes the one it writes to, with the mode it wants.
`Temp` and `ShortTemp` alone make one, and read the disk to. `TempRoots` reads it, and makes nothing.


## What it holds

| call | what it does |
|---|---|
| `For(goos, app, home, env, layout)` | The five folders of the program `app` on the system `goos`, for the account whose home folder is `home`, with `env` reading its environment. A nil `env` reads every variable as unset. It gives `Folders` and an error. |
| `Here(app, layout)` | `For` on the system it runs on, for the account that runs it: the system's layout it is built for, Windows', macOS's or the XDG one, which the `here_*.go` files give by their build constraints, `os.UserHomeDir` and `os.Getenv`, each read once, at the call, so a program keeps all three out of its own code. A system `For` names no folders for, ios, js, plan9, wasip1 and hurd among them, is `ErrSystem`. A home the system will not say is `ErrHome`, with its cause. |
| `HereWith(app, layout, env)` | `Here` with the caller's environment: `For` on the system it is built for, as `Here` takes it, with the home and every other variable read from `env`. The home is `USERPROFILE` on Windows and `HOME` on every Unix system, as `os.UserHomeDir` reads it; a nil `env` reads every variable as unset, and an empty home, or one `For` refuses, is `ErrHome`. It never reads the process's own home or environment, and answers exactly as `For` does, so a program that may not name the system can give each of a parallel test's programs a home and XDG variables of its own. |
| `HomeVar` | The variable `HereWith` reads the home from on the system it is built for: `USERPROFILE` on Windows, `HOME` on every Unix system, and `""` where `HereWith` answers `ErrSystem`. A test builds its program's environment from `map[string]string{appdirs.HomeVar: dir}`, so it names no system. |
| `Sources(layout)` | For each of the five folders, the variable `For` reads it from on the system it is built for, in `layout`, or `""` where the home alone moves it: the five `XDG_*` variables in the XDG layout, `LOCALAPPDATA` for all five on Windows, and none on macOS in `Native`. The home's variable is `HomeVar`, and no field repeats it. A layout neither `XDG` nor `Native` is `ErrLayout`, and a system `For` names no folders for `ErrSystem`. |
| `Vars()` | The name of each variable that moves a folder of this account that `For`, `Here`, `HereWith` or `Temp` gives on the system it is built for, in either layout, so a test that starts a program with an environment of its own sets or clears each and names no system: `USERPROFILE`, `LOCALAPPDATA`, `TMP` and `TEMP` on Windows; `HOME`, the five `XDG_*` variables and `TMPDIR` on every Unix system, macOS among them. Each is there once, `HomeVar` first, in a new slice at each call, and no environment is read. `APPDATA`, which `appdirs` never reads, and `PROGRAMDATA`, `XDG_DATA_DIRS` and the Program Files variables, which name the machine's folders, are not in it. `nil` on a system `For` names no folders for. |
| `System(goos, app, env)` | The machine-wide folder of the program `app`, the settings every account shares, which an administrator writes: below. Pure, as `For` is. |
| `PerSystem` | One path for each system a caller has one for, in the fields `Darwin`, `Linux` and `Windows`, as where another program keeps a file at a fixed path of its own on each. `Here()` is the path for the system it runs on, and false where none was given: below. Experimental. |
| `Applications(goos, home, env)` | The folders the system `goos` installs programs in, the account's before the machine's, in the order a program looking for an installed one searches them: below. Pure, as `For` is. |
| `HereApplications()` | `Applications` on the system it runs on, for the account that runs it; on Windows each folder is the system's known folder, and a variable stands in only where the call fails: below. |
| `Folders` | `Config`, `State`, `Cache`, `Run` and `Data`, each an absolute path for the system `For` was given, but `Run` where `For` gives `ErrRun`, which is `""`. |
| `Layout`: `XDG`, `Native` | The layout `For` gives on macOS, which every call names, as there is no default: `XDG`, as on Linux, or `Native`, the system's own folders under `~/Library`. It changes nothing on another system. |
| `Temp(app, who...)` | The running account's own temp folder for the program `app`, made `0700` when it is not there (on Windows with an access list only this account and SYSTEM reach, none of the temp folder's inherited), judged by `trust` as this account's with no link on its way, and kept apart from each folder of `who`'s `Apart`, below. |
| `ShortTemp(app, room, who...)` | `Temp`'s folder where a path of `room` bytes more, below it and past one separator, still fits a Unix socket's address, and else the same folder under `/tmp`. Length alone moves it; where neither has the room the error matches `syscall.ENAMETOOLONG` and nothing is made. On Windows it is `Temp`, whatever `room` is. |
| `TempRoots()` | The temp folders of this system and of this account, as this process is told them, as a `Roots`: `os.TempDir()`, `/tmp` and `/var/tmp` on Unix, `/var/folders` on macOS and the system's `Temp` on Windows, each as written and with its links resolved, and on Windows in its long and its 8.3 form. It reads the disk once, at the call, and gives no error. |
| `Roots.Holds(path)` | Whether an absolute path is below one of the folders, by its text alone. It decides nothing about safety: that is `trust`'s and `confine`'s. |
| `Roots.Dirs()` | Every folder `Holds` answers by, in every spelling `TempRoots` kept, each spelling once, in a new slice at each call: for showing, and not for comparing a path with, below. |
| `TempOverflow(app, who...)` | `Temp` for a test in a Linux user namespace that maps this account and not root: both walks set `trust.Who.Overflow`, below. For tests alone. |
| `Free(path)` | The bytes free to this account on the file system that holds `path`: what a write by this process may fill. |
| `Volume(path)` | What kind of volume holds `path`, links followed, as a `VolumeInfo`, so a program that keeps a database or a lock file there can refuse one whose locks and fsync it may not trust: below. Experimental. |
| `VolumeInfo` | `Type`, the system's own name for the file system (`apfs`, `ext4`, `fuse.sshfs`, `NTFS`), which names and decides nothing, and `Kind`. `Local()` is true for `Local` alone. Experimental. |
| `VolumeKind`: `Local`, `Network`, `FUSE`, `SyncPlaceholder`, `Unknown` | A file system the system mounts as a disk of this machine's, removable ones among them, not a network share and not FUSE, at a path with no sync provider's mark `Volume` reads, which says what the system mounts and no more (below); a share served over the network; a file system served through FUSE; a folder a sync provider keeps and may evict; or a volume `Volume` cannot place. The zero value is `Unknown`, so an unset `VolumeInfo` never reads as local. Experimental. |
| `AccountHome()` | The home of the account that runs the process, from the system's account records and never the environment: below. Experimental. |
| `ErrLayout`, `ErrHome`, `ErrApp`, `ErrSystem` | `For`'s four refusals, below. |
| `ErrNoAccountHome` | `AccountHome`'s refusal, where the system cannot say the home or says one empty, relative or not clean. Experimental. |
| `ErrRun` | `For`'s answer where the XDG layout has no `$XDG_RUNTIME_DIR`: the other four folders, and `Run` `""`. |


## The folders

`<app>` is the program's name, `~` the home folder `For` is handed, and `$X` the variable `X` as
`env` reads it.

| folder | Linux, FreeBSD, macOS in `XDG` | macOS in `Native` | Windows |
|---|---|---|---|
| `Config` | `$XDG_CONFIG_HOME/<app>`, or `~/.config/<app>` | `~/Library/Application Support/<app>` | `%LOCALAPPDATA%\<app>` |
| `State` | `$XDG_STATE_HOME/<app>`, or `~/.local/state/<app>` | `~/Library/Application Support/<app>` | `%LOCALAPPDATA%\<app>\State` |
| `Cache` | `$XDG_CACHE_HOME/<app>`, or `~/.cache/<app>` | `~/Library/Caches/<app>` | `%LOCALAPPDATA%\<app>\Cache` |
| `Run` | `$XDG_RUNTIME_DIR/<app>`, or `""` with `ErrRun` | `~/Library/Application Support/<app>` | `%LOCALAPPDATA%\<app>\Run` |
| `Data` | `$XDG_DATA_HOME/<app>`, or `~/.local/share/<app>` | `~/Library/Application Support/<app>` | `%LOCALAPPDATA%\<app>` |

- **A variable that is not an absolute path is read as unset.** A relative value in a checkout's
  environment never puts a folder under the working folder.
- **Windows** takes `%LOCALAPPDATA%`, or `~\AppData\Local` without it, and never the roaming
  `%APPDATA%`, which a roaming profile copies to every machine the account signs in to. It reads
  no XDG variable. Its paths are joined with a backslash on whatever system `For` runs.
- **macOS in `Native`** reads no variable; both folders are built from the home given.
- **`Run` is never `State`.** Without `$XDG_RUNTIME_DIR`, as in a session no login manager
  started, `For` gives the other four folders and `ErrRun`, and `Run` is `""`: a program that
  keeps a socket or a process file checks the error before it uses `Run`, and one that keeps
  none goes on past `ErrRun`. `State` outlives the session, so a socket there outlives the
  process that made it.
- **Cache is apart, as the paths are written.** Where a person's variables make `Cache` the
  folder `Config` or `Data` is, or one that holds it, `Cache` is its own `Cache` folder, and that
  again, until it is neither, so a program that clears its cache does not delete its settings.
  The paths are compared as written: `For` reads no disk, by design, so the same folder written
  in another case on a volume that ignores case, or reached through a link, is not seen.
- **Linux and the other Unix systems** (OpenBSD, NetBSD, DragonFly, illumos, Solaris, AIX,
  Android) take the XDG layout. A system with no layout here, plan9 or js among them, is
  `ErrSystem`.


## The machine-wide folder

| system | `System` |
|---|---|
| Linux, FreeBSD and the other Unix systems | `/etc/xdg/<app>` |
| macOS | `/Library/Application Support/<app>` |
| Windows | `%PROGRAMDATA%\<app>`, or `C:\ProgramData\<app>` where it is not an absolute path on a drive |

- **`XDG_CONFIG_DIRS` is never read.** `/etc/xdg` is its default, and a variable any account
  sets does not move the folder every account trusts. The table is `github.com/adrg/xdg`'s, read
  as a reference.
- **Any account may make a folder in Windows' `ProgramData`.** A folder there the program's
  installer did not make may be another account's: a program judges it with `trust` before it
  reads settings from it.
- **A share in `PROGRAMDATA` is never taken.** `\\host\share` gives `C:\ProgramData\<app>`:
  opening a share offers its host this account's credentials before `trust` judges anything.
  Windows' variable is read at all, where `XDG_CONFIG_DIRS` is not, because `ProgramData` may
  be moved, and a folder on a drive it names is judged with `trust` as one in `ProgramData` must
  be anyway.
- **Nothing is made and nothing on the disk is read.** `System` refuses a name as `For` does,
  with `ErrApp`, and a system with no folder here with `ErrSystem`.

### Each of `System`'s guards and its test

| guard | test |
|---|---|
| `XDG_CONFIG_DIRS` is never read | `TestSystemGivesEachSystemsFolder` |
| a `PROGRAMDATA` that is not absolute, a device path or a climb is `C:\ProgramData` | `TestSystemGivesEachSystemsFolder` |
| a share in `PROGRAMDATA` is `C:\ProgramData` | `TestSystemGivesEachSystemsFolder` |
| a bad name is `ErrApp`, and an unknown system `ErrSystem` | `TestSystemRefusesWhatForRefuses` |

## A path another program fixes for each system

`System` names a program's own folder. Where another program documents one fixed path for each
system, `PerSystem` holds them, and `Here` gives the one for the system it runs on, so the caller
names no system in a branch of its own:

```go
func ExamplePerSystem_Here() {
	settings := appdirs.PerSystem{
		Darwin:  "/Library/Application Support/Example/settings.json",
		Linux:   "/etc/example/settings.json",
		Windows: `C:\Program Files\Example\settings.json`,
	}
	path, ok := settings.Here()
	if !ok {
		fmt.Println("Example keeps no settings on this system")
		return
	}
	fmt.Println(filepath.Base(path))
	// Output: settings.json
}
```

- **A system with no path is `false`, not an error.** A field left out, and a system with no field,
  give `""` and `false`. `filepath.Join("", "x")` is `x`, a path below the working folder, so the
  second result makes the caller say what it does without one.
- **Each field is that system alone.** iOS is not given macOS's path, nor Android Linux's, and
  FreeBSD has no field.
- **The paths are taken as written.** Nothing is checked, cleaned or read from the disk: that they
  are right is the caller's to test.

### Each of `PerSystem`'s guards and its test

| guard | test |
|---|---|
| each system's own field, as written, and `false` for a field left out or a system with none | `TestPerSystemGivesEachSystemItsOwnFieldAlone` |
| `Here` answers for the system it is built for | `TestPerSystemHereIsTheSystemItIsBuiltFor` |
| each system builds its own name, and iOS, Android and the others none | `TestEachSystemBuildsItsOwnNameForPerSystem` |

## The install folders

| system | `Applications`, in order |
|---|---|
| Linux, FreeBSD and the other Unix systems | `$XDG_DATA_HOME/applications`, or `~/.local/share/applications`; then `<each $XDG_DATA_DIRS entry>/applications`, or `/usr/local/share/applications` and `/usr/share/applications` |
| macOS | `~/Applications`, `/Applications`, `/System/Applications` |
| Windows | `%LOCALAPPDATA%\Programs`, or `~\AppData\Local\Programs`; the native Program Files: `%ProgramW6432%`, then `%ProgramFiles%`, then `C:\Program Files`; then `%ProgramFiles(x86)%` where it is set |

- **The folders are where to look, and decide nothing.** A variable any program of the account
  sets moves the account's folders and XDG's anywhere, so a program judges what it finds there
  before it runs or trusts it.
- **XDG's folders are where a desktop finds programs' entries** (`.desktop` files), as the Base
  Directory and Desktop Entry specifications give them, and not where each program's files are:
  a program under `/opt`, a Flatpak, a snap or an AppImage is found by its entry. A relative
  entry of `XDG_DATA_DIRS` is ignored, and where it is unset, empty or holds no absolute path the
  specification's defaults stand in.
- **macOS's folders are fixed**, as the system's own answer, Foundation's application folders,
  gives them; it also names `/Network/Applications`, which is left out, and the cryptex folders
  of programs it updates apart from the system, which are linked into `/Applications`.
- **Windows: `HereApplications` asks the system** for the known folders `UserProgramFiles`,
  `ProgramFilesX64` (or `ProgramFiles` where a 32-bit program cannot ask for it) and
  `ProgramFilesX86`, so a moved Program Files is followed, and a variable stands in only for a
  call that fails or answers no absolute path. `Applications`, which must not call the system,
  reads the variables the system sets from the same settings. A share or a path not on a drive
  in a Program Files variable reads as unset, as `System` reads `PROGRAMDATA`.
- **A folder is given once**, at its first place, compared without case on Windows. Nothing is
  made and nothing on the disk is read, so a folder may not be there.

### Each of `Applications`' guards and its test

| guard | test |
|---|---|
| each system's folders, in order, and macOS reads no variable | `TestApplicationsGivesEachSystemsFolders` |
| XDG's defaults where `XDG_DATA_DIRS` is unset, empty or holds no absolute path; a relative entry ignored; a relative `XDG_DATA_HOME` read as unset | `TestApplicationsGivesEachSystemsFolders` |
| a share or a relative path in a Program Files variable reads as unset | `TestApplicationsGivesEachSystemsFolders` |
| a folder named twice is given once, without case on Windows | `TestApplicationsGivesEachSystemsFolders` |
| a home that is not absolute is `ErrHome`, and an unknown system `ErrSystem` | `TestApplicationsRefusesABadHomeAndAnUnknownSystem` |
| a known folder wins over its variable, and a 32-bit program's `ProgramFiles` is not taken for the native one, and a drive root is kept `D:\`, not `D:`, drive D's current folder | `TestWindowsTakesEachKnownFolderAndAVariableOnlyWhereItsCallFailed` |
| `HereApplications` is `Applications` with this account's home and environment | `TestHereApplicationsIsApplicationsOnTheSystemItIsBuiltFor` |
| on Windows, `HereApplications` answers the known folders, not the variables | `TestHereApplicationsAsksTheSystemNotTheVariables` |

## The account's home

`AccountHome` is the home of the account that runs the process, from the system's account records,
for a program that must not take the home from the environment it is handed: `Here` reads
`os.UserHomeDir`, which is `HOME` or `USERPROFILE`, and any caller sets those.

| system | `AccountHome` |
|---|---|
| Linux, FreeBSD, macOS and the other Unix systems, built with cgo, and macOS and iOS without it | the home of the real user ID, `os.Getuid`, by `os/user`'s `LookupId`, which asks the C library's account database (macOS's through libSystem) |
| Linux, FreeBSD and the other Unix systems but macOS and iOS, built without cgo or with `osusergo`, and android | the home field of the line of `/etc/passwd` whose uid is `os.Getuid`, read by `AccountHome` itself; `os/user` is not called |
| macOS and iOS (`darwin` and `ios`) built with `osusergo` | `ErrNoAccountHome`: their accounts are not in `/etc/passwd` |
| Windows | the profile folder of the process's token, by `os/user`'s `Current` |
| any other system | `ErrNoAccountHome`: `os/user` reads the home there from the environment |

- **No variable is read.** Where `os/user` takes its account from the system, the build of its
  `cgo_lookup_unix.go`, `AccountHome` asks it. Where it falls back to `HOME` when `/etc/passwd`
  does not hold the account, the build of its `lookup_stubs.go`, `AccountHome` calls none of it:
  `LookupId` asks `Current` first, so the fallback reaches it too. `account_system.go` and
  `account_passwd.go` carry those two files' build constraints, at go.mod's Go, and for every
  target the go command knows, with cgo on and off and with `osusergo`, exactly one of them, or
  `account_notunix.go`, is built.
- **Where the system cannot say, it is `ErrNoAccountHome`, with the cause.** A uid the records do
  not hold, as an account only in LDAP or sssd is to a build that reads `/etc/passwd`, a line of
  that uid that is not seven fields, a read that fails, and a home the records give empty,
  relative or not clean are refused. The answer is absolute, clean and never empty.
- **Nothing is made and the folder is not opened.** A program judges it with `trust` before it
  trusts what is in it.

### Each of `AccountHome`'s guards and its test

| guard | test |
|---|---|
| the home's variables, set to another folder or unset, never move the answer | `TestAccountHomeIsTheAccountsWhateverTheEnvironmentSays` |
| a program built with `osusergo` and without cgo, run with `HOME` set to a folder of the test's, never answers it, and answers `/etc/passwd`'s home, macOS's refusal or the token's profile | `TestAProgramBuiltWithOsusergoAndWithoutCgoNeverAnswersHOME` |
| every target `go tool dist list` gives, with cgo on and off and with and without `osusergo`, builds exactly one of `account_system.go`, `account_passwd.go` and `account_notunix.go` | `TestEveryTargetBuildsOneAccountLookup` |
| iOS built with `osusergo` takes `account_passwd.go`, by `go list`, and is refused there as macOS is | `TestIOSWithOsusergoTakesDarwinsRefusal` |
| a failed lookup, and an empty, relative or unclean home, are `ErrNoAccountHome` with the cause | `TestAccountHomeRefusesALookupThatFailsAndAnEmptyRelativeOrUncleanHome` |
| `/etc/passwd`'s first line of the uid answers, NIS's lines skipped; no line, a line not of seven fields and a read that fails are `ErrNoAccountHome` | `TestOnUnixPasswdIsReadForTheUIDsOwnHomeAlone` |
| on Unix, a uid no account has is `ErrNoAccountHome` | `TestOnUnixAnUnknownUIDIsErrNoAccountHome` |

## What is refused

| refusal | what it is |
|---|---|
| `ErrLayout` | A `Layout` that is neither `XDG` nor `Native`, the zero `Layout` among them, on every system, so a program that chose none finds out on the system it is tested on. |
| `ErrHome` | A home folder that is empty or not absolute for the system: `/home/u` on Windows, `C:\Users\u` on Linux, `C:Users`, a device path (`\\?\`, `\\.\`), a share with no host or share name, or a path with a `.` or `..` element on Windows. |
| `ErrApp` | A program name that is not one plain folder name on every system: one holding `..`, or one `confine.Portable` refuses: empty, `.`, holding `/`, `\`, `:`, a control character, or one of `<>"\|?*`, ending in a dot or a space, which Windows drops, a Windows device (`CON`, `PRN`, `AUX`, `NUL`, `CONIN$`, `CONOUT$`, `COM0` to `COM9`, `LPT0` to `LPT9`), with or without an extension, which Windows opens in place of a folder, an 8.3 short name (`APP~1`), `.git`, a format character, a default-ignorable character such as a variation selector, or a character whose case folding is several. |
| `ErrSystem` | A system `For` names no folders for. |
| `ErrNoAccessList` | `Temp`'s folder to make on a Windows volume that keeps no access lists (FAT, exFAT), where it would be every account's, and where this account cannot open by name what it makes with that list (a restricted token or an AppContainer the list does not name, a share that knows this account by another SID): nothing is made. It matches `errors.ErrUnsupported`. This is tried first on a throwaway folder beside it, `.probe-` and random letters, made and removed, and only where the name is not there already: a process killed in that instant leaves it, empty, and it is the caller's to remove, and so does a removal of it that fails, with an error that names it and is `ErrNoAccessList` only where it could not be opened by name either. Where the cause is a denial, it matches `fs.ErrPermission` too, so test `ErrNoAccessList` first. |

The layout is checked first, then the name, then the home, so a call with all three wrong is
`ErrLayout`, and one with the name and home wrong is `ErrApp`.

### Each of `For`'s guards and its test

| guard | test |
|---|---|
| no default layout: a zero or unknown `Layout` is `ErrLayout` on every system, before the name and home | `TestALayoutNeitherXDGNorNativeIsRefusedWithErrLayout` |
| `Run` is `""` with `ErrRun` without `$XDG_RUNTIME_DIR`, and never `State` | `TestForGivesEachSystemsFolders`, `TestEachVariableMovesItsOwnFolderAlone`, `TestEveryFolderIsAbsoluteHoldsTheNameAndCacheIsApart` |
| a bad home is `ErrHome` | `TestABadHomeIsRefusedWithErrHome` |
| a bad name is `ErrApp` | `TestABadAppIsRefusedWithErrApp` |
| an unknown system is `ErrSystem` | `TestAnUnknownSystemIsRefusedWithErrSystem` |
| a variable not absolute is read as unset | `TestEveryFolderIsAbsoluteHoldsTheNameAndCacheIsApart` |

### Each of `Vars`' guards and its test

| guard | test |
|---|---|
| `HereWith` asks its reader for no name outside `Vars`, in either layout | `TestHereWithReadsNoVariableOutsideVars` |
| each name moves a folder of `HereWith`'s, in one layout, or `os.TempDir`; each name that moves `os.TempDir` is there, and the first of two is the one the system takes, `TMP` before `TEMP` on Windows | `TestEachOfVarsMovesAFolderOrTheTempFolder` |
| a new slice at each call, and `nil` where `For` names no folders | `TestVarsIsANewSliceEachTime` |


## Temp

`Temp(app, who...)` is `<temp>/<app>-<uid>` on Unix, `<uid>` the effective one, and
`<temp>\<app>` on Windows, where `%TEMP%` is the account's own already. `<temp>` is
`os.TempDir()` read through its links, as what it names, so macOS's `/var/folders/...` is
`/private/var/folders/...`, once `trust` has judged each of them: `trust.Path` walks
`<temp>/<app>-<uid>` with links followed, so each link and junction on the way passes `trust`'s
own rule (its owner, its access list, the hold right in a sticky folder) before it is read, and
the walk ends below `<temp>`, since a sticky folder as the last name is refused. The name not
there yet is that walk's pass. From `<temp>` down, every name is judged by `trust.Path` as a
folder, with `Who{NoLinks: true}` and the `Apart`, `FileSystems` and `Mounts` of each of `who`, joined; `apart` below is the joined `Apart`:

1. The walk runs before anything is made. It judges each folder above the temp folder as a
   folder above the last name, so root's sticky `/tmp` passes, and ends at the temp folder,
   which is not there yet: that is its pass. Any other refusal is answered, and nothing is made.
   A name not there above the temp folder, or at a folder of `apart` removed since it was read,
   is such a refusal: only the temp folder's own name not there is the pass.
2. `os.Mkdir` makes it `0700`, and makes no name that is there by now.
3. The walk runs again, over the whole path. A folder of the way swapped for a link between
   the check and the make, or a temp folder another account made first, is judged here, so
   what is answered is what was judged.
4. The temp folder may not hold a folder of `apart`. Each one's way, as written and as its
   links resolve, is read by file ID (device and inode, or volume serial and file index), with
   no judgement, and one that is the temp folder is refused. A Windows folder whose 64-bit index
   reads zero (a WebDAV or SMB drive) or all-ones (ReFS, with no 64-bit form of its 128-bit ID)
   gives `os.SameFile` nothing to tell it apart by, so it is refused with `ErrNoFileIndex`, the one
   value `write.ErrNoFileIndex` is, matching `errors.ErrUnsupported`. On Windows the links and junctions
   resolve as the system's final path of the folder: `filepath.EvalSymlinks` keeps a junction,
   which `os` reads as no link since Go 1.23. A folder of `apart` that is a bind mount, or on
   Windows a mounted volume folder, of a folder inside the temp folder is on no such way, and is
   not seen: only root, or an administrator, makes one.

Each of `apart` must be an absolute, clean path to a folder that is there; each is read before
anything is made. An empty entry is not absolute, and is refused: a caller drops empty entries
itself. `Temp` is built where `trust` is, on Unix and Windows: plan9, js and wasip1 have no `Temp`.

**A temp folder on a disk mounted `nosuid` is refused until it is named.** On Linux `trust`
refuses, with `trust.ErrMount`, a name on a disk mounted `nosuid`, as an account's stick is, and
a CIS `/tmp`, `/var/tmp` or `/home` partition is too, as is every disk in a systemd unit with
`ProtectSystem=strict` or `DynamicUser=`, and every podman volume and bwrap or Flatpak bind.
A program whose temp folder is on one names that disk's folder in `Who.Mounts`, as
`Temp("app", trust.Who{Mounts: []string{"/var/tmp"}})`, and a type `trust` does not judge in
`Who.FileSystems`; both walks take them. A tmpfs `/tmp` needs neither. A temp folder on a FUSE mount with
`allow_other` and no `default_permissions` is refused with `trust.ErrMount` too, whoever made the mount, and is
mended by the mount's options, or named in `Who.Mounts` where root or this account made it.

**The answer is a path judged once, and not kept.** `Temp` holds no folder open. Right in a
sticky folder the judgement lasts only while the folder is there: a cleaner that ages `/tmp`
removes an idle folder, and another account may then make the name. Call `Temp` again before each
use, and never keep the string across a wait.

**A sub-folder of the temp folder is two calls, with no join.** Open `Temp`'s answer with
`os.OpenRoot`, and make the sub-folder with `confine.Mkdir(root, sub, 0o700)`, which makes each
missing folder by handle, following no link, and answers the sub-folder's own `*os.Root`: nothing
is made through a name another account could swap between a join and a mkdir. On Windows the
folder made has an access list only this account and SYSTEM reach. `appdirs` adds
no function for it:

```go
func cacheIn(app string) (*os.Root, error) {
	dir, err := appdirs.Temp(app)
	if err != nil {
		return nil, err
	}
	top, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer top.Close()
	return confine.Mkdir(top, "cache", 0o700) // on Windows the owner-only list, as Temp's
}
```

**`Who.Overflow` is refused where it does not apply, never ignored.** Off Linux, and on Linux
outside a test binary, a walk with `Who.Overflow` set refuses with `trust.ErrOverflow`, matching
`errors.ErrUnsupported` off Linux, as `TempOverflow` does: a no-op would let a refusal pass
silently, and there is no overflow account off Linux, so a test that sets it would pass a
namespace check it never made. A caller sets it only in a Linux test, as the field's doc says.

**`TempOverflow` is `Temp` for a test in a user namespace.** In a Linux user namespace that maps
this account and not root, `/` and root's `/tmp` show as the kernel's overflow account, so `Temp`
refuses there, naming it (`/ is owned by uid:65534`). `TempOverflow(app, who...)` is `Temp` with
`trust.Who.Overflow` set in both its walks, the one through `<temp>`'s links and the one from
`<temp>` down, so `trust` trusts that account as root, and judges every other rule as `Temp`'s
walks do. It is for tests alone: outside a test binary in such a namespace it
refuses with an error matching `trust.ErrOverflow`, as `trust` does, and off Linux one matching
`errors.ErrUnsupported` too, and nothing is made. `Temp` never sets `Who.Overflow`.

**A temp folder already there must be private, and keeps its mode.** `Temp` makes the folder
`0700`, and judges the folder as `trust.PrivateFolder`, both before the make and after it. One this
account made earlier that its group or others may read is refused with `trust.ErrOthersRead`, and
the error names its mode. The judgement covers the mode, a Linux access list's mask,
a macOS access list and a Windows access list, whose inherit-only entries, which the files made
in it start with, are judged as its own, all but CREATOR OWNER's. `Temp` changes no
mode: the refusal's `Fix` says
what to clear.

**Root's temp folder right in root's sticky folder is root's own.** When this account is root,
as in a container, and `<temp>` is `/tmp` with `TMPDIR` unset, `trust` judges root's folder there
as this account's own. For every account, the folder there passes only on `/tmp`'s
own device: a file system another account mounts on the folder reports any owner.

| refusal | when |
|---|---|
| `ErrApp` | the program's name is not one plain folder name, as for `For` |
| `ErrNoAccessList` | on Windows, the temp folder is not there and its volume keeps no access lists (FAT, exFAT), or this account cannot open by name what it makes there with that list: nothing is made |
| `trust.ErrNotOwners` | another account owns a folder or a link of the way, or `<temp>`'s way passes a link right in root's sticky folder, whoever owns it, or, when this account is not root, a folder of root's there, as libpam-tmpdir's `/tmp/user/<uid>` |
| `trust.ErrNotOwners` | the temp folder right in root's sticky folder is on another device than that folder, as a FUSE file system another account mounts there |
| `trust.ErrOthersWrite` | a folder of the way can be written by its group or by others, but root's sticky folder above the temp folder |
| `trust.ErrOthersRead` | the temp folder, made earlier, can be read by its group or by others, by its mode or an access list: the error names the mode |
| `trust.ErrNotPlain` | a link, or on Windows a junction, is below `<temp>` or at the temp folder's own name, before or after the make |
| `trust.ErrInside` | the temp folder is a folder of `apart`, lies below one, or holds one |
| `trust.ErrMountEntry` | a folder of `who`'s `Mounts` is not a mount's root at a name only root can move, or names nothing, which is never read as the temp folder not yet made: before anything is made |
| `fs.ErrNotExist` | a folder of `apart` is not there, or a folder above the temp folder is not there: before anything is made |

### Each guard and its test

| guard | test |
|---|---|
| the walk before the make: a refusal makes nothing | `TestOnUnixAFolderOfTheWayItsGroupOrOthersCanWriteIsRefusedAndNothingIsMade`, `TestATempFolderThatIsOrLiesBelowAnApartFolderIsRefusedAndNotMade` |
| no link on the way or at the name (`Who.NoLinks`) | `TestALinkOnTheWayOrAtTheNameIsRefusedAndNothingIsMadeThroughIt` |
| the walk after the make, over the whole path | `TestAFolderOfTheWaySwappedForALinkBetweenTheCheckAndTheMakeIsRefused` |
| the temp folder holds no folder of `apart`, through its links | `TestATempFolderThatHoldsAnApartFolderIsRefusedHoweverTheFolderIsSpelled` |
| each of `apart` read before anything is made | `TestAnApartFolderThatIsNotThereIsAnErrorBeforeAnythingIsMade` |
| made `0700` | `TestOnUnixTheTempFolderIsMadeForThisAccountAlone` |
| a temp folder already there is private (`trust.PrivateFolder`), and its mode is kept | `TestOnUnixATempFolderAlreadyThereItsGroupOrOthersCanReadIsRefusedAndKeptAsItIs`; the access lists are `trust`'s, in its `PrivateFolder` rows |
| each link of `<temp>`'s way judged by `trust` before it is read | `TestOnUnixATempFolderThroughALinkTrustRefusesIsRefusedAndNothingIsMade`, `TestATempFolderThroughALinkTrustPassesIsAnsweredAsWhatTheLinkNames` |
| a temp folder right in root's sticky folder is this account's own, root's too, and `0700` | `TestOnUnixATempFolderRightInRootsStickyFolderIsThisAccountsOwn`, run as root in a container; the device rule is `trust`'s, in `TestRootsOwnFolderRightInRootsStickyFolderPassesForRootAloneAndOnItsDevice` |
| only the temp folder's own name not there is the first walk's pass | `TestANameNotThereAboveTheTempFolderIsAnErrorAndNothingIsMade` |
| on Linux, a temp folder on a mount `trust` does not judge, or on a mount `nosuid`, refused with `trust.ErrMount` until `who`'s `FileSystems` and `Mounts` name it, both walks passing then | `TestOnLinuxATempFolderOnAMountNosuidIsRefusedUntilTempNamesIt` |
| a folder of `who`'s `Mounts` that names nothing refused with `trust.ErrMountEntry`, never `fs.ErrNotExist`, so not taken for the temp folder not yet made | `TestOnUnixAWhoMountsEntryThatNamesNothingRefusesTheTempBase` |
| the `Apart` of each `who` given, joined | `TestTempJoinsTheApartFoldersOfEachWhoItIsGiven` |
| `TempOverflow` refuses with `trust.ErrOverflow` off Linux (matching `errors.ErrUnsupported` too) and on Linux where the uid_map maps root, and makes nothing | `TestTempOverflowRefusesOffLinuxAndWhereTheUIDMapMapsRoot` |
| on Windows, a device or pipe path (`\\.\`, or `\\?\` or `\??\` naming neither a drive nor a `Volume{GUID}`) as a folder of `apart`, refused matching `fs.ErrInvalid` before anything is opened or made | `TestAPathToAPipeOrADeviceIsRefusedBeforeAnyOpen` |
| on Windows, the temp folder made by `internal/winapi`'s `MakeFolder`, its parent opened by `winapi.OpenFolder`, which asks for identification alone, and refused matching `fs.ErrInvalid`, nothing made, where that parent is a host's pipes by its own handle (the pipes' device or a pipes share, a junction to the pipes' folder among them) | internal/winapi's `TestAFolderOnAHostsPipesIsRefusedByItsOwnHandleAndNoMakeInItReachesAPipe` |
| in a namespace that maps this account and not root, `TempOverflow` is a private folder `0700`, answered again, and `Temp` refuses the overflow account by name | `TestInAUserNamespaceTempOverflowIsAPrivateFolderAndTempRefusesTheOverflowAccount` (Linux, in `unshare --user --map-current-user`) |

Another account's folder on the way cannot be made by a test that is not root, which every rule
trusts; that refusal is `trust`'s owner rule, proven in `trust`'s own tests. One already there is
refused by the first walk, as the others-write case proves; one another account makes between the
check and the make is refused by the second walk, the walk the link-swap case proves.

The two Unix tests that need root's sticky folder (`TestOnUnixATempFolderThroughALinkTrustRefusesIsRefusedAndNothingIsMade`
and `TestOnUnixATempFolderRightInRootsStickyFolderIsThisAccountsOwn`) fail, and do not skip, where `/tmp` is not root's sticky folder, as in a user
namespace where `/` reads as another account's: a runner that cannot prove those guards shows red.

## A temp folder for a socket

A Unix socket's address holds a path of 103 bytes on macOS and the BSDs, and of 107 on Linux, and
macOS's own temp folder or a long `TMPDIR` takes most of it. `ShortTemp(app, room, who...)` is `Temp`'s
folder while `room` bytes more fit below it, past one separator, and the same folder under `/tmp` when
they do not:

```go
func ExampleShortTemp() {
	dir, err := appdirs.ShortTemp("go-files-example", len("run-0123456789/s.sock"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(filepath.IsAbs(dir))
	// Output: true
}
```

1. `Temp`'s folder under `os.TempDir()`, where the room fits. The length is the answer's own, its
   links resolved, against the address the system declares.
2. The same folder under `/tmp`, only where the first is too long. A temp folder `trust` refuses, or
   one that is not there, is the error `Temp` gives, and `/tmp` is not tried.
3. Where neither has the room, an error matching `syscall.ENAMETOOLONG` that names both folders, their
   lengths and the limit. Nothing is made.

On Windows it is `Temp`'s folder whatever `room` is: there is no `/tmp`, and a program that binds a
socket there measures the answer itself. Either folder is made, judged and answered as `Temp`'s is.

- It is one folder for the account and app, and is not removed: make each run's own folder in it, and
  remove that.
- The answer follows `TMPDIR` and `room`, so two programs that are to meet in it ask with the same two.
- `XDG_RUNTIME_DIR` is not read. `Folders.Run` stays a program's first choice for its own sockets.
- A program a test starts with a long `TMPDIR` falls to `/tmp`, and meets there this account's other
  programs of that `app`, so a test gives it a short `TMPDIR`.
- The name under `/tmp` can be guessed, so another local account can make it first. `ShortTemp` then
  answers `trust`'s refusal until that name is gone, and never uses the folder: it fails closed, and
  such an account can keep a program from its socket, not read or take it.

### Each of `ShortTemp`'s guards and its test

| guard | test |
|---|---|
| `/tmp` from the first byte that does not fit, by the resolved length, and a socket as long as the room binds | `TestOnUnixShortTempFallsToTmpFromTheFirstByteThatDoesNotFit` |
| a room neither folder has refused by lengths and limit, nothing made | `TestOnUnixShortTempRefusesARoomNeitherFolderHasAndMakesNothing` |
| a temp folder `trust` refuses, or one not there, is the error, and `/tmp` is not tried | `TestOnUnixShortTempRefusesATempFolderTrustRefusesAndNeverTriesTmp` |
| either folder made and judged as `Temp`'s | `TestOnUnixShortTempJudgesEitherFolderAsTempDoes` |
| the program's name is one plain folder name | `TestShortTempRefusesANameThatIsNoPlainFolderName` |
| on Windows, `Temp`'s folder whatever the room | `TestOnWindowsShortTempIsTempWhateverTheRoom` |

## Whether a path is in a temp folder

`TempRoots()` answers the temp folders as a `Roots`, and `Holds` says whether a path is below one:

```go
func ExampleTempRoots() {
	roots := appdirs.TempRoots()
	fmt.Println(roots.Holds(filepath.Join(os.TempDir(), "x")))
	fmt.Println(roots.Holds("x")) // a relative path is below no folder
	// Output:
	// true
	// false
}
```

Below the system's own folders, by the text alone:

| path | held |
|---|---|
| `/tmp/x` | on Unix |
| `/private/tmp/x` | on macOS, where `/tmp` is a link to `/private/tmp` |
| `/tmpfoo/x`, `/tmp/../etc/hosts` | no, unless `os.TempDir()` holds it |

The folders are:

| system | the folders |
|---|---|
| every system | `os.TempDir()`, left out where it is not absolute |
| Unix | `/tmp`, `/var/tmp` |
| macOS | `/var/folders`, `/private/var/folders` |
| Windows | the system's own `Temp`, as `C:\Windows\Temp` |

Each is there as written and with its links resolved. On Windows each of those is there in its long
and its 8.3 form too, as `C:\Program Files\...` and `C:\PROGRA~1\...`. Both names are asked
of a handle opened for attributes alone, by an open that lets no pipe's server act as the program.
A folder that is not there, or does not resolve, is there as written, and is no error.

`Holds` reads no disk, so it answers the same once the folder is gone. The folder itself, a
relative path and an empty one are not below it. `.` and `..` are worked out in the text first. On
Windows upper and lower case are one, and `/` is `\`. A path as a Unix shell on Windows spells it,
`/c/Users/...` or `/tmp/x`, is not absolute there, and is not held: turn it into Windows' own form
first.

`Dirs` lists those folders in the order they were found, each spelling once, to show in a report or an
error. One folder may be there more than once, as `/tmp` and `/private/tmp` on macOS or in its long and
its 8.3 form on Windows, so the count is not a count of folders, and one that is not there is listed as
written. Ask `Holds` whether a path is below one, as it knows the system's upper and lower case; don't
compare the text yourself. None of them is this account's alone, so none is a folder to empty or to
trust.

**It decides nothing about safety.** A link below a temp folder may lead anywhere, and any account
may write in `/tmp`. What a path leads to and who can change it is `trust`'s to judge, and `confine`
holds a program to a folder.

### Each of `Roots`' guards and its test

| guard | test |
|---|---|
| a folder is held as written and with its links resolved, one not there as written; the folder itself and a sibling of the same start are not | `TestRootsHoldAFileInEachSpellingAndNoSiblingOfTheSameStart` |
| `os.TempDir()` and the system's own temp folders are there | `TestTempRootsHoldsTheTempFolderAndTheSystemsOwn` |
| a relative path, an empty one and the zero `Roots` hold nothing | `TestRootsHoldNoRelativePathAndTheZeroRootsNothing` |
| no disk read by `Holds` | `TestHoldsAnswersTheSameOnceTheFolderIsGone` |
| `Dirs` lists each folder `Holds` answers by, in the order found, each spelling once; the zero `Roots` lists none | `TestDirsListsEachFolderHoldsAnswersBy` |
| `Dirs` is the caller's own slice | `TestDirsIsTheCallersOwnSlice` |
| on Unix, `.` and `..` worked out first, and case told apart | `TestOnUnixTempRootsHoldsTmpByItsTextAlone` |
| on macOS, each folder with and without `/private` | `TestOnMacOSTempRootsHoldsEachTempFolderWithAndWithoutPrivate` |
| on macOS, `Dirs` lists `/tmp` in both spellings | `TestOnMacOSDirsListsTmpWithAndWithoutPrivate` |
| on Windows, the long and the 8.3 form, any case and either slash | `TestOnWindowsRootsHoldEachFormCaseAndSlash` |
| on Windows, a temp folder that names a pipe is opened by nothing | `TestOnWindowsRootsOpenNoPipe` |
| on Windows, a file below a bare share is held, and the share itself is not | `TestOnWindowsRootsHoldAFileBelowABareShare` |
| on Windows, a volume's root is its own long and 8.3 form | `TestOnWindowsAVolumesRootIsItsOwnForms` |

## Free, per system

| system | the call | what it counts |
|---|---|---|
| Linux, macOS, FreeBSD | `statfs` | blocks free to an account that is not root, times the block size. FreeBSD's count is signed and below zero once root has used its reserve: that is 0. |
| Windows | `GetDiskFreeSpaceEx` | bytes free to the caller, under its quota. |
| the others | none | an `*fs.PathError` matching `errors.ErrUnsupported`. |

A path that is not there is an `*fs.PathError` matching `fs.ErrNotExist`.

On Windows, `Free` and `Volume` refuse a path that names a device or a pipe (`\\.\`, or `\\?\` or
`\??\` naming neither a drive nor a `Volume{GUID}`), matching `fs.ErrInvalid`, before anything is
opened, and each asks the system from a handle of its own, opened with identification alone, so a
pipe a junction leads to learns who the caller is and may act as it in nothing; what that handle
names must be a file or a folder on a volume, so a junction to a pipe is refused too, and `Free`
asks `GetDiskFreeSpaceEx` of the volume's root read from that handle. The tests are
`TestAPathToAPipeOrADeviceIsRefusedBeforeAnyOpen` and `TestAJunctionToAPipeIsNoFolderToAppdirs`.

## Volume, per system

| system | what it asks | what is `Local` | what is not |
|---|---|---|---|
| macOS | `statfs`'s `f_fstypename` and `MNT_LOCAL`, then `listxattr` of the path and each folder above it, and the path's `SF_DATALESS` flag | `apfs`, `hfs`, `msdos` and `exfat` with `MNT_LOCAL` set and no File Provider mark | a type that holds `fuse` is `FUSE`, whatever `MNT_LOCAL` says, as macFUSE may set it; `nfs`, `smbfs`, `afpfs`, `webdav`, `cifs` and `ftp` are `Network`, FUSE-T's mounts among them, as it serves through NFS or SMB; a path in a File Provider domain, which an attribute that the system's `com.apple.file-provider-domain-id` or `com.apple.fileprovider.` leads, on it or a folder above it, shows, or an evicted file, is `SyncPlaceholder`; a path below a `Library/CloudStorage` or `Library/Mobile Documents` folder with no mark, found by identity, not spelling: a folder of the path that is the same file (`lstat`'s device and inode) as its folder's `CloudStorage` or `Mobile Documents` entry, in a folder that is the same file as its own folder's `Library` entry, so every spelling the volume takes for them is seen, and on a volume that matches names by their bytes no other folder is; a path where such an entry is there and cannot be read, one whose folders' attributes cannot be listed, and any other type, `devfs` among them, are `Unknown` |
| Linux | `statfs`'s `f_type`, and `/proc/self/mountinfo`'s fstype for `Type` | ext2 to ext4, XFS, btrfs, f2fs, tmpfs, ZFS, FAT, exFAT, bcachefs and overlay, as a container's root needs, whatever its layers are on: an overlay whose upper layer is FUSE, virtiofs among them, is `Local`, where the upper folder asked itself is `FUSE` | `FUSE` by its magic number, `fuseblk` and every `fuse.<subtype>` among them; NFS, SMB, CIFS, AFS, Ceph, Coda and 9p are `Network`; any other, procfs, sysfs and NTFS's kernel driver among them, is `Unknown`. The magic number alone decides: `Type` names it. Linux keeps no sync placeholders |
| Windows | `GetFinalPathNameByHandle` (`VOLUME_NAME_NT`), `GetVolumeInformationByHandleW`'s file system name and `GetDriveType` of the volume; then, on a volume not served over the network, `GetFileInformationByHandleEx` (`FileAttributeTagInfo`) of the final path and each folder above it up to the volume's root, each opened with `FILE_FLAG_OPEN_REPARSE_POINT`, and the sync roots registered under `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\SyncRootManager`, each root's `UserSyncRoots` | NTFS, ReFS, FAT, FAT32 and exFAT on a numbered local disk volume, fixed or removable, under no sync root | a remote drive or a `\Device\Mup` path is `Network`, a share of this machine's own disk among them; a file system whose name holds FUSE is `FUSE`; a path below an `IO_REPARSE_TAG_CLOUD` tag or one of its variants, or below a registered sync root, matched by whole names with no case, OneDrive among them, is `SyncPlaceholder`; a path whose tags or the registered roots cannot be read, another device, a WinFsp or Dokan drive that names itself NTFS among them, another drive type and another file system are `Unknown`. The Cloud Files API's own `CfGetSyncRootInfoByPath` is not asked: go-files reaches no DLL's call by name |
| the others, FreeBSD among them | none | none | an `*fs.PathError` matching `errors.ErrUnsupported` |

A path that is not there is an `*fs.PathError` matching `fs.ErrNotExist`, and any error comes with
the zero `VolumeInfo`, which is `Unknown`. An error and `Unknown` are separate answers, and neither
reads as local. The answer is the volume's when asked: a mount over the folder, or a sync provider
set up later, may answer otherwise.

`Local` says what the system mounts, and no more. It does not say that no sync client copies the
folder as whole files, nor that no network serves the block device under the file system. So these
read `Local`:

- a plain folder a sync client keeps as whole files, with no placeholder and no mark: Dropbox on
  Linux, Syncthing on any system, a mirror-mode folder;
- a local file system on a block device the network serves: an APFS or HFS+ disk image or sparse
  bundle kept on a share, ext4 on iSCSI or NBD, a loop file on NFS, NTFS in a VHDX opened from a
  share.

macOS's File Provider detection is not yet proved on a real domain, and Windows' Cloud Files
detection is not yet proved on a real OneDrive sync root: no runner they are tested on has one. On
macOS, iCloud's Desktop and Documents sync keeps `~/Desktop` and `~/Documents` outside both
`Library` folders, so where those carry no mark they read `Local`. On Windows the reparse tag half
may never see a tag, as the Cloud Files filter can disguise placeholders from a process that has not
opted in to seeing them, and the registry half matches a root as the registry spells it, so a root
registered through a junction or another spelling of its path does not match.

So a caller that must not run on a sync folder learns from `Volume` only what the system marks: a
File Provider domain or a Cloud Files sync root it can read, and on macOS an unmarked
`Library/CloudStorage` or `Library/Mobile Documents` folder, however the path spells it, which reads
`Unknown`. It does not learn of a whole-file sync client or a block device the network serves.
No run proves the detection on a real sync root of either system, and none is planned
([go-files#19](https://github.com/birdtable/go-files/issues/19) was closed as not planned), so that
caller should take `SyncPlaceholder` on macOS and Windows as best effort.

### Each of `Volume`'s guards and its test

| guard | test |
|---|---|
| on macOS, an unmarked `Library/CloudStorage` or `Library/Mobile Documents` folder found by identity, not spelling: `Unknown` in each of five spellings APFS takes for one folder (as made, all in lower case, the long s, the `st` ligatures U+FB05 and U+FB06), a missing entry no match, an entry there that cannot be read `Unknown`, and a folder of those names that is not the entry, on a volume that matches names by their bytes, no match | `TestVolumeReadsAProviderFolderUnknownInEachSpelling` (macOS, APFS), and the rule on every system in `TestDarwinSyncRule` |



## The alternatives looked at

Each was read on 15 Nov 2026.

| what | version | what it does | why it falls short |
|---|---|---|---|
| `os.UserConfigDir`, `os.UserCacheDir` | Go 1.27.4 | The parent folder of a program's settings or cache on this system. | Each reads the process's own environment, so a program cannot test another system's folders or hand in a reader. On Windows `UserConfigDir` is the roaming `%AppData%`. On macOS it is `~/Library/Application Support`, with no XDG layout. There is no state, runtime or data folder. |
| `github.com/adrg/xdg` | v0.5.3 | The XDG folders on each system, in package variables. | It reads the environment once, at `init`, into variables shared by the whole program, and `Reload` reads it again. On macOS its defaults are `~/Library`, with no `~/.config`. On Windows it honours the XDG variables, and looks up the known folders. A dependency, with testify in its graph. |

**The verdict.** Written here, over `path`, `strings` and two system calls.
