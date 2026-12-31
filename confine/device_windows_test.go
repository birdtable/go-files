package confine

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// listeningPipe makes the first instance of a new named pipe whose server never waits, and answers
// its name below \\.\pipe\ and reached, which is nil while no client has opened the pipe, and
// otherwise ConnectNamedPipe's answer, ERROR_PIPE_CONNECTED or, once the client closed it,
// ERROR_NO_DATA.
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

// openedByHand opens the pipe name with windows.CreateFile and closes it, the control that shows
// reached sees a client.
func openedByHand(t *testing.T, name string, reached func() error) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(`\\.\pipe\` + name)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatalf("the control's open of the pipe %s: %v", name, err)
	}
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	if reached() == nil {
		t.Fatal("the control: the pipe opened by hand reads as never opened, so this test cannot see an open")
	}
}

// A \\.\ path and a \\?\ or \??\ path that names neither a drive nor a Volume{GUID} name a device
// or a pipe, not a file on a volume, and an open of a pipe tells its server who the caller is:
// Resolve, Below's folder and its path, Nearest's start, Folds' root, Final's path and the target
// of LinkFolder, LinkFile and LinkName refuse each, matching fs.ErrInvalid, before anything is opened. The pipe's server,
// which never waits, is asked after them whether a client came; a control opens a second pipe by
// hand and is seen.
//
// What it costs when this fails: a path a less-trusted account wrote leads confine's open to that
// account's pipe, whose server learns which account runs the program.
func TestAPathToAPipeOrADeviceIsRefusedBeforeAnyOpen(t *testing.T) {
	t.Parallel()
	name, reached := listeningPipe(t)
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	refused := func(what string, err error, outside bool) {
		t.Helper()
		switch {
		case err == nil:
			t.Errorf("%s: no error, and want a refusal", what)
		case !errors.Is(err, fs.ErrInvalid) || outside && !errors.Is(err, ErrOutside):
			t.Errorf("%s: %v, and want fs.ErrInvalid (and ErrOutside: %v)", what, err, outside)
		case !strings.Contains(err.Error(), "names a device or a pipe"):
			t.Errorf("%s: %v does not say it names a device or a pipe", what, err)
		}
	}
	for i, p := range []string{`\\.\pipe\` + name, `\\?\pipe\` + name, `\??\pipe\` + name, `\\.\NUL`, `\\?\GLOBALROOT\Device\NamedPipe\` + name} {
		_, err := Resolve(p)
		refused("Resolve of "+p, err, true)
		_, err = Below(p, dir)
		refused("Below of the folder "+p, err, true)
		_, err = Below(dir, p)
		refused("Below of the path "+p, err, true)
		_, err = Nearest(p, "go.mod", "")
		refused("Nearest from "+p, err, true)
		_, err = Folds(p)
		refused("Folds of "+p, err, false)
		_, err = Final(p)
		refused("Final of "+p, err, true)
		refused("LinkFolder to "+p, LinkFolder(root, p, fmt.Sprint("d", i)), false)
		refused("LinkFile to "+p, LinkFile(root, p, fmt.Sprint("f", i)), false)
		refused("LinkName of "+p, LinkName(root, p, fmt.Sprint("n", i)), false)
	}
	if err := reached(); err != nil {
		t.Error(err)
	}
	other, seen := listeningPipe(t)
	openedByHand(t, other, seen)
}

// A path on a host's pipes share, IPC$ or pipe, names a pipe as \\.\pipe\ does, and an open of one
// connects to that pipe as a client: Resolve, Below's folder and its path, Nearest's start, Folds'
// root and Final's path refuse each spelling winapi.PipesShare reads, matching fs.ErrInvalid (and
// ErrOutside, but Folds), before anything is opened, and the pipe's server, asked after them, has
// seen no client. A UNC path on any other share is not refused by its name: \\localhost\C$\ answers
// as a share, not as a pipe.
//
// What it costs when this fails: a path a less-trusted account wrote leads confine's open to that
// account's pipe, or to a pipe on another host, whose server learns which account runs the program.
func TestAPathOnAHostsPipesShareIsRefusedBeforeAnyOpen(t *testing.T) {
	t.Parallel()
	name, reached := listeningPipe(t)
	dir := t.TempDir()
	refused := func(what string, err error, outside bool) {
		t.Helper()
		switch {
		case err == nil:
			t.Errorf("%s: no error, and want a refusal", what)
		case !errors.Is(err, fs.ErrInvalid) || outside && !errors.Is(err, ErrOutside):
			t.Errorf("%s: %v, and want fs.ErrInvalid (and ErrOutside: %v)", what, err, outside)
		case !strings.Contains(err.Error(), "a host's pipes share"):
			t.Errorf("%s: %v does not say it is on a host's pipes share", what, err)
		}
	}
	for _, p := range []string{`\\localhost\pipe\` + name, `\\localhost\IPC$\` + name, `\\127.0.0.1\pipe\` + name,
		`\\?\UNC\localhost\pipe\` + name, `\\?\GLOBALROOT\Device\Mup\localhost\pipe\` + name, `\\localhost\pipe.\` + name} {
		_, err := Resolve(p)
		refused("Resolve of "+p, err, true)
		_, err = Below(p, dir)
		refused("Below of the folder "+p, err, true)
		_, err = Below(dir, p)
		refused("Below of the path "+p, err, true)
		_, err = Nearest(p, "go.mod", "")
		refused("Nearest from "+p, err, true)
		_, err = Folds(p)
		refused("Folds of "+p, err, false)
		_, err = Final(p)
		refused("Final of "+p, err, true)
	}
	if err := reached(); err != nil {
		t.Error(err)
	}
	other, seen := listeningPipe(t)
	openedByHand(t, other, seen)
	if err := notDevice(opResolve, `\\localhost\C$\`+name); err != nil {
		t.Errorf("a path on the share C$: %v, and want it not refused by its name", err)
	}
}

// plantSymlink makes link a symbolic link to target, a folder's link where folder is, by
// CreateSymbolicLink itself: os.Symlink looks at its target to choose the kind, and would open a
// pipe there. Making one needs the right to make links, which CI holds as an administrator.
func plantSymlink(t *testing.T, target, link string, folder bool) {
	t.Helper()
	if err := makeSymlink(target, link, folder); err != nil {
		t.Fatalf("make the link %s to %s (CI holds the right as an administrator): %v", link, target, err)
	}
}

// makeSymlink is plantSymlink, answering the system's error.
func makeSymlink(target, link string, folder bool) error {
	l, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var kind uint32
	if folder {
		kind = windows.SYMBOLIC_LINK_FLAG_DIRECTORY
	}
	return windows.CreateSymbolicLink(l, to, kind)
}

// viaAsResolve holds ResolveVia of p to Resolve's answer for it, want and wantErr: the same
// answer, or the same error, and no host alone (\\localhost\) handed out, as ResolveVia opens none.
func viaAsResolve(t *testing.T, p string, wantErr error, want ...string) {
	t.Helper()
	var handed []string
	got, err := ResolveVia(p, func(name string, _ fs.FileInfo) error {
		handed = append(handed, name)
		return nil
	})
	if fmt.Sprint(err) != fmt.Sprint(wantErr) || len(want) > 0 && got != want[0] {
		t.Errorf("ResolveVia of %s: %q, %v, and want Resolve's answer, %q, %v", p, got, err, want, wantErr)
	}
	for _, h := range handed {
		if strings.EqualFold(strings.TrimRight(h, `\`), `\\localhost`) {
			t.Errorf("ResolveVia of %s handed out %s, a host alone, which it opens not", p, h)
		}
	}
}

// A link to a host alone, \\localhost, with a drive's share below it, <drive>$, is answered by
// ResolveVia as Resolve answers it, the host itself neither opened nor handed out.
//
// What it costs when this fails: ResolveVia refuses, or answers otherwise, a path through another
// host's share that Resolve answers, or opens \\<host>\, which reaches the host before any share.
func TestALinkToAHostAloneWithADrivesShareBelowIsAnsweredByResolveViaAsByResolve(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "to-host")
	if err := makeSymlink(`\\localhost`, link, true); err != nil {
		t.Fatalf("make %s, a link to the host alone (CI holds the right as an administrator): %v", link, err)
	}
	vol := filepath.VolumeName(dir)
	p := filepath.Join(link, vol[:1]+"$", dir[len(vol):], "f")
	want, err := Resolve(p)
	t.Logf("native: Resolve of %s: %q, %v", p, want, err)
	viaAsResolve(t, p, err, want)
}

// A symbolic link any account that may make one plants can lead to a host's pipes share: to a pipe
// there, \\localhost\pipe\<name>, or to the share itself, \\localhost\pipe, with the pipe's name
// below the link in the path. Resolve and Below's path and its folder refuse each by the link's
// target, matching fs.ErrInvalid and ErrOutside and saying it is on a host's pipes share, before
// the walk's next look would open it, ResolveVia refuses each with Resolve's own error and hands
// out no host alone, and LinkFolder, LinkFile and LinkName refuse such a target, matching fs.ErrInvalid. The share's name moved out of the target is refused too: a folder's link to the
// host alone, \\localhost, with pipe\<name> below it in the path, by the share's name before the
// walk opens it, and a symbolic link, not relative, whose substitute name is an NT name not under
// \??\ (\Device\Mup\localhost\pipe\<name>, \DosDevices\UNC\localhost\pipe\<name> or
// \Device\NamedPipe\<name>), which no link Go makes holds, by that alone; a row whose link the
// system will not make fails, saying why, as no test here is skipped. Final opens a link at the
// last name itself, and the pipe's server, asked after those, has seen no client. Nearest and Final
// do not walk: the system follows a link before the last name in their opens, at identification
// alone, as their docs say, so Nearest from each path and Final of the pipe's name below the
// folder's link are logged as this system's answer, with whether the pipe saw a client, and Final's
// is refused, as no folder or file where the system opens it.
//
// What it costs when this fails: a link a less-trusted account planted in a folder the program
// resolves leads confine's walk to that account's pipe, or to a pipe on another host, whose server
// learns which account runs the program.
func TestALinkToAHostsPipesShareIsRefusedByItsTarget(t *testing.T) {
	t.Parallel()
	name, reached := listeningPipe(t)
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	toPipe, toShare := filepath.Join(dir, "to-pipe"), filepath.Join(dir, "to-share")
	plantSymlink(t, `\\localhost\pipe\`+name, toPipe, false)
	plantSymlink(t, `\\localhost\pipe`, toShare, true)
	refused := func(what string, err error, outside bool, says string) {
		t.Helper()
		switch {
		case err == nil:
			t.Errorf("%s: no error, and want a refusal", what)
		case !errors.Is(err, fs.ErrInvalid) || outside && !errors.Is(err, ErrOutside):
			t.Errorf("%s: %v, and want fs.ErrInvalid (and ErrOutside: %v)", what, err, outside)
		case !strings.Contains(err.Error(), says):
			t.Errorf("%s: %v does not say %s", what, err, says)
		}
	}
	for _, p := range []string{toPipe, filepath.Join(toShare, name)} {
		_, err := Resolve(p)
		refused("Resolve of "+p, err, true, "a host's pipes share")
		viaAsResolve(t, p, err)
		_, err = Below(dir, p)
		refused("Below of the path "+p, err, true, "a host's pipes share")
		_, err = Below(p, dir)
		refused("Below of the folder "+p, err, true, "a host's pipes share")
	}
	type linkRow = struct {
		link, what, says string
		plant            func(link string) error
		paths            func(link string) []string
	}
	raw := func(link, sub, shown string) linkRow {
		return linkRow{link, "a symbolic link whose substitute name is " + sub + ", not relative", `an NT name not under \??\`,
			func(l string) error { return plantRawSymlink(l, sub, shown) },
			func(l string) []string { return []string{l} }}
	}
	for _, row := range []linkRow{
		{"to-host", `a folder's link to \\localhost, the host alone, with pipe\<name> below it`, "a host's pipes share",
			func(l string) error { return makeSymlink(`\\localhost`, l, true) },
			func(l string) []string { return []string{filepath.Join(l, "pipe", name)} }},
		raw("to-mup", `\Device\Mup\localhost\pipe\`+name, `\\localhost\pipe\`+name),
		raw("to-dosdevices", `\DosDevices\UNC\localhost\pipe\`+name, `\\localhost\pipe\`+name),
		raw("to-namedpipe", `\Device\NamedPipe\`+name, `\\.\pipe\`+name),
	} {
		link := filepath.Join(dir, row.link)
		if err := row.plant(link); err != nil {
			t.Errorf("the system will not make %s, so its row is not run (CI holds the right as an administrator): %v", row.what, err)
			continue
		}
		for _, p := range row.paths(link) {
			_, err := Resolve(p)
			refused("Resolve of "+p+", "+row.what, err, true, row.says)
			viaAsResolve(t, p, err)
			_, err = Below(dir, p)
			refused("Below of the path "+p+", "+row.what, err, true, row.says)
			_, err = Below(p, dir)
			refused("Below of the folder "+p+", "+row.what, err, true, row.says)
		}
		if err := reached(); err != nil {
			t.Errorf("after %s: %v", row.what, err)
		}
	}
	for i, target := range []string{`\\localhost\pipe\` + name, `\\localhost\pipe`} {
		refused("LinkFolder to "+target, LinkFolder(root, target, fmt.Sprint("d", i)), false, "is on a host's pipes share")
		refused("LinkFile to "+target, LinkFile(root, target, fmt.Sprint("f", i)), false, "is on a host's pipes share")
		refused("LinkName of "+target, LinkName(root, target, fmt.Sprint("n", i)), false, "is on a host's pipes share")
	}
	_, err = Final(toPipe)
	t.Logf("native: Final of the link %s itself: %v", toPipe, err)
	if err := reached(); err != nil {
		t.Error(err)
	}
	for _, p := range []string{toPipe, filepath.Join(toShare, name)} {
		got, err := Nearest(p, "marker", dir)
		t.Logf("native: Nearest from %s, its looks through the link by the system: %q, %v; %v", p, got, err, reachedSays(reached()))
	}
	other, seen := listeningPipe(t)
	below := filepath.Join(toShare, other)
	_, err = Final(below)
	t.Logf("native: Final of %s, through the folder's link to \\\\localhost\\pipe: %v; %v", below, err, reachedSays(seen()))
	if err == nil {
		t.Errorf("Final of %s answered, and want it refused: by its file type, no folder or file, where the system opens it", below)
	}
	opened, by := listeningPipe(t)
	openedByHand(t, opened, by)
}

// A junction any account may plant can name a pipe, \Device\NamedPipe\<name> or \??\pipe\<name>,
// or the pipes' own folder with the pipe's name below it in the path. Each of confine's calls that
// takes a path refuses one: none answers a pipe as a folder or a file, a \??\pipe\ target is
// refused as a device path where the walk reads it, and the opens that follow a name are
// winapi.Stat and winapi.OpenPath, which reach a pipe at identification alone, so its server
// learns who the caller is and may act as it in nothing (internal/winapi's tests show the level).
// Whether each reaches the pipe is logged, as this system's own answer, with what os.Stat does.
// Where the path goes on below the junction to the pipes' folder, the system opens the pipe, so
// each refusal there is confine's own, matching fs.ErrInvalid or ErrOutside.
// Nearest takes the junction itself as its marker where the path ends at it, as it takes any link
// there, and Final opens the junction itself there, as it opens a link at the last name, and
// neither look may reach the pipe; a marker below it that is the pipe is refused, and so is Final
// of the pipe below it, which its open reaches at identification alone.
//
// What it costs when this fails: a junction planted in a folder the program resolves, copies or
// links from passes a pipe as a folder or a file, or lets its server act as the program.
func TestAJunctionToAPipeIsNoFolderOrFileToConfine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	sites := []struct {
		name string
		call func(path string) error
	}{
		{"os.Stat, the control", func(p string) error { _, err := os.Stat(p); return err }},
		{"Resolve", func(p string) error { _, err := Resolve(p); return err }},
		{"Below's path", func(p string) error { _, err := Below(dir, p); return err }},
		{"Below's folder", func(p string) error { _, err := Below(p, dir); return err }},
		{"Folds", func(p string) error { _, err := Folds(p); return err }},
		{"Nearest", func(p string) error { _, err := Nearest(filepath.Dir(p), filepath.Base(p), ""); return err }},
		{"Final", func(p string) error { _, err := Final(p); return err }},
		{"LinkFolder", func(p string) error { return LinkFolder(root, p, "d-"+rand.Text()) }},
		{"LinkFile", func(p string) error { return LinkFile(root, p, "f-"+rand.Text()) }},
		{"LinkName", func(p string) error { return LinkName(root, p, "n-"+rand.Text()) }},
	}
	for _, c := range []struct {
		name string
		sub  func(pipe string) string
		path func(junction, pipe string) string
	}{
		{`\Device\NamedPipe\<name>`, func(n string) string { return `\Device\NamedPipe\` + n }, func(j, _ string) string { return j }},
		{`\??\pipe\<name>`, func(n string) string { return `\??\pipe\` + n }, func(j, _ string) string { return j }},
		{`\Device\NamedPipe\, the name below it`, func(string) string { return `\Device\NamedPipe\` }, func(j, n string) string { return filepath.Join(j, n) }},
	} {
		for _, s := range sites {
			name, reached := listeningPipe(t)
			j := filepath.Join(dir, "j-"+rand.Text())
			if err := plantRawJunction(j, c.sub(name), c.sub(name)); err != nil {
				t.Logf("native: the system refuses the junction %s: %v", c.name, err)
				break
			}
			p := c.path(j, name)
			err := s.call(p)
			r := reached()
			t.Logf("native: %s through the junction %s: %v; %v", s.name, c.name, err, reachedSays(r))
			switch {
			case (s.name == "Nearest" || s.name == "Final") && p == j:
				if r != nil {
					t.Errorf("%s of the junction %s itself reached the pipe: %v", s.name, c.name, r)
				}
			case s.name == "os.Stat, the control":
			case err == nil:
				t.Errorf("%s of %s through the junction %s: no error, and a pipe is no folder or file to it", s.name, p, c.name)
			case p != j && !errors.Is(err, fs.ErrInvalid) && !errors.Is(err, ErrOutside):
				t.Errorf("%s of %s through the junction %s: %v, and want its own refusal, matching fs.ErrInvalid or ErrOutside", s.name, p, c.name, err)
			}
		}
	}
}

// reachedSays is a listeningPipe's reached answer said for the log.
func reachedSays(err error) string {
	if err == nil {
		return "the pipe saw no client"
	}
	return "the pipe was opened (" + err.Error() + ")"
}

// Resolve's walk looks at each name by winapi.Lstat and reads each link by winapi.Readlink, whose
// opens ask for identification alone, never by os.Lstat and os.Readlink, whose opens let a pipe's
// server act as the caller (internal/winapi's tests show the level). A folder the walk has passed
// may change under it: here it becomes a junction to the pipes' own folder as the walk looks at
// the pipe's name below it, so the walk's look lands on the pipe. Resolve refuses the path all the
// same, as the pipe is no file it answers, and whether the walk reached the pipe is logged as this
// system's answer. The control resolves the path before the swap and finds its last name not there.
//
// What it costs when this fails: a junction planted under a walk that has passed its folder
// answers a pipe as a file, or lets the pipe's server act as the program.
func TestAFolderTheWalkPassedTurnedToAPipeIsNoFileToResolve(t *testing.T) {
	t.Parallel()
	name, reached := listeningPipe(t)
	a := filepath.Join(t.TempDir(), "a")
	if err := os.Mkdir(a, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a, name)
	if _, rest, err := resolveChecked(path, func() {}); err != nil || len(rest) != 1 {
		t.Fatalf("the control: Resolve of %s before the swap: rest %v, %v, and want its last name not there", path, rest, err)
	}
	swapped := false
	got, rest, err := resolveCheckedFollowing(path, byName{looking: func(next string) {
		if swapped || !strings.HasSuffix(next, `\a\`+name) {
			return
		}
		swapped = true
		if err := os.Remove(a); err != nil {
			t.Fatal(err)
		}
		if err := plantRawJunction(a, `\Device\NamedPipe\`, `\Device\NamedPipe\`); err != nil {
			t.Fatalf("make %s a junction to the pipes' folder: %v", a, err)
		}
	}}, followAny, func() {})
	t.Logf("native: Resolve of %s, its folder turned to a junction to the pipes' folder as the walk looked at the pipe's name: %q, rest %v, %v; %v", path, got, rest, err, reachedSays(reached()))
	switch {
	case !swapped:
		t.Fatal("the walk never looked at the pipe's name, so the folder was never swapped")
	case err == nil:
		t.Errorf("Resolve of %s: %q, rest %v, and no error, and a pipe is no file to it", path, got, rest)
	}
}

// A root opened on the pipes' folder, by os.OpenRoot through a junction to \Device\NamedPipe\ or of
// \\.\pipe\ itself, holds each pipe as a name beneath it, and Go's open within a root passes no
// quality of service. Each confine call that opens a name beneath a caller's root, rootCalls' list,
// refuses such a root, matching fs.ErrInvalid, read from the root's own handle before any open
// beneath it, and the pipe whose name each was given sees no client. The control opens a second
// pipe's name by the root's own OpenFile and is seen, so the route is live; where the system opens
// no root on \\.\pipe\ itself, or no name within it, that is logged as its own answer. A root on a
// disk is unchanged, as every other test of these calls shows.
//
// What it costs when this fails: a junction planted where the program opens a root leads confine's
// open, removal, folder or link of a name beneath it to a less-trusted account's pipe, whose server
// may then act as the program.
func TestARootOnThePipesFolderIsRefusedBeforeAnyOpenBeneathIt(t *testing.T) {
	t.Parallel()
	j := filepath.Join(t.TempDir(), "pipes")
	if err := plantRawJunction(j, `\Device\NamedPipe\`, `\Device\NamedPipe\`); err != nil {
		t.Fatalf("plant the junction %s to the pipes' folder: %v", j, err)
	}
	disk := diskRoot(t)
	for _, c := range []struct {
		name, path string
		must       bool
	}{
		{`through a junction to \Device\NamedPipe\`, j, true},
		{`of \\.\pipe\ itself`, `\\.\pipe\`, false},
	} {
		root, err := os.OpenRoot(c.path)
		switch {
		case err != nil && c.must:
			t.Fatalf("the control: os.OpenRoot of the pipes' folder %s: %v", c.name, err)
		case err != nil:
			t.Logf("native: os.OpenRoot of the pipes' folder %s: %v", c.name, err)
			continue
		}
		t.Cleanup(func() { _ = root.Close() })
		other, seen := listeningPipe(t)
		f, err := root.OpenFile(other, os.O_RDWR, 0)
		if err == nil {
			err = f.Close()
		}
		saw := seen() != nil
		switch {
		case (err != nil || !saw) && c.must:
			t.Fatalf("the control: the root's own open of a pipe's name in the root %s: %v, and the pipe saw a client: %t, so this test cannot see an open", c.name, err, saw)
		case err != nil || !saw:
			t.Logf("native: the root's own open of a pipe's name in the root %s: %v", c.name, err)
			continue
		}
		refusesEveryCall(t, root, c.name, disk)
	}
}

// rootCall is one confine call that opens a name beneath a caller's root, given that root and the
// name.
type rootCall struct {
	name string
	call func(root *os.Root, name string) error
}

// rootCalls are the confine calls that open a name beneath a caller's root, each of which asks
// rootOnPipes first, by walkOpen or at its own entry. disk is a root on a disk, the target of the
// links and CopyTree's other root where it is copied from; linked, a root on a disk that holds only
// a junction to itself, is CopyTree's other root where it is copied into, so the copy has a link and
// nothing else to make there.
func rootCalls(disk, linked *os.Root) []rootCall {
	closed := func(r *os.Root, err error) error {
		if r != nil {
			err = errors.Join(err, r.Close())
		}
		return err
	}
	return []rootCall{
		{"Open", func(r *os.Root, n string) error {
			f, err := Open(r, n, os.O_RDWR, 0)
			if f != nil {
				err = errors.Join(err, f.Close())
			}
			return err
		}},
		{"OpenNoWait", func(r *os.Root, n string) error {
			f, err := OpenNoWait(r, n, os.O_RDWR, 0)
			if f != nil {
				err = errors.Join(err, f.Close())
			}
			return err
		}},
		{"ReadCapped", func(r *os.Root, n string) error { _, err := ReadCapped(r, n, 1); return err }},
		{"IsRunnable", func(r *os.Root, n string) error { _, err := IsRunnable(r, n); return err }},
		{"Names", func(r *os.Root, n string) error { _, err := Names(r, n); return err }},
		{"NoLinks", func(r *os.Root, n string) error { _, err := NoLinks(r, n); return err }},
		{"Readlink", func(r *os.Root, n string) error { _, err := Readlink(r, n); return err }},
		{"Remove", func(r *os.Root, n string) error { return Remove(r, n) }},
		{"RemoveAll", func(r *os.Root, n string) error { return RemoveAll(r, n) }},
		{"RemoveAllOwned", func(r *os.Root, n string) error { return RemoveAllOwned(r, n) }},
		{"Mkdir", func(r *os.Root, n string) error { return closed(Mkdir(r, n, 0o700)) }},
		{"MkdirPrivate", func(r *os.Root, n string) error { return closed(MkdirPrivate(r, n)) }},
		{"MkdirShared", func(r *os.Root, n string) error { return closed(MkdirShared(r, n)) }},
		{"MkdirFresh", func(r *os.Root, n string) error { d, _, err := MkdirFresh(r, n); return closed(d, err) }},
		{"Collide", func(r *os.Root, n string) error { _, err := Collide(r, n, n+"-b"); return err }},
		{"RenameNoReplace", func(r *os.Root, n string) error { return RenameNoReplace(r, n, n+"-to") }},
		{"RenameEntry", func(r *os.Root, n string) error { return RenameEntry(r, n, n+"-to") }},
		{"RenameExchange", func(r *os.Root, n string) error { return RenameExchange(r, n, n+"-to") }},
		{"LinkFolder", func(r *os.Root, n string) error { return LinkFolder(r, disk.Name(), n) }},
		{"LinkFile", func(r *os.Root, n string) error { return LinkFile(r, filepath.Join(disk.Name(), "file"), n) }},
		{"LinkName", func(r *os.Root, n string) error { return LinkName(r, filepath.Join(disk.Name(), "file"), n) }},
		{"CopyTree from it", func(r *os.Root, _ string) error { return CopyTree(disk, r) }},
		{"CopyTree into it", func(r *os.Root, _ string) error { return CopyTree(r, linked) }},
	}
}

// diskRoot is a root on a disk, a temporary folder holding the file "file", closed at the test's end.
func diskRoot(t *testing.T) *os.Root {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

// linkedRoot is a root on a disk, a temporary folder holding only the junction "j" to itself, closed
// at the test's end.
func linkedRoot(t *testing.T) *os.Root {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	if err := LinkFolder(root, dir, "j"); err != nil {
		t.Fatalf("the control: LinkFolder of j to %s: %v", dir, err)
	}
	return root
}

// refusesEveryCall gives each of rootCalls the name of a pipe of its own, listening, beneath root,
// and wants each refused, matching fs.ErrInvalid, with the pipe seeing no client. where says what
// root is.
func refusesEveryCall(t *testing.T, root *os.Root, where string, disk *os.Root) {
	t.Helper()
	for _, s := range rootCalls(disk, linkedRoot(t)) {
		name, reached := listeningPipe(t)
		err := s.call(root, name)
		switch {
		case err == nil:
			t.Errorf("%s of the pipe %s in the root %s: no error, and want the root refused", s.name, name, where)
		case !errors.Is(err, fs.ErrInvalid):
			t.Errorf("%s of the pipe %s in the root %s: %v, and want the root refused, matching fs.ErrInvalid", s.name, name, where, err)
		}
		if err := reached(); err != nil {
			t.Errorf("%s of the pipe %s in the root %s: %v", s.name, name, where, err)
		}
	}
}
