package trust

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// overflowID is the overflow account of the Who.OverflowAbove rows, as Linux's is by default.
const overflowID = "uid:65534"

// aboveHost is a fake host for Who.OverflowAbove on disk f, whose /proc answers uidMap, or err
// where err is set, with the overflow account overflowID and this account meID.
func aboveHost(f *fake, uidMap string, err error) host {
	h := f.host(meID)
	h.overflow = overflowID
	h.proc = func(p string) ([]byte, error) {
		if p != "/proc/self/uid_map" {
			return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
		}
		return []byte(uidMap), err
	}
	return h
}

// mapsMe is the uid_map of a namespace that maps this account as itself, and neither root nor the
// overflow account.
const mapsMe = "       501        501          1\n"

// What it costs when this fails: Who.OverflowAbove trusts the overflow account, which is every host
// account a user namespace leaves out, on a name off the way to the home it names, on the home
// itself or below it, or for a name its group or others may write, a Group that lets in the overflow
// group, every group the namespace leaves out, included; or it trusts it outside such a
// namespace; or a test in one cannot walk its own home, whose folders above show as the overflow
// account's.
func TestOverflowAboveTrustsTheOverflowAccountOnlyOnTheFoldersAboveTheHomeItNames(t *testing.T) {
	t.Parallel()
	home := at("home", "a")
	f := disk(map[string]node{
		top():                      dir(overflowID, 0o755),
		at("home"):                 dir(overflowID, 0o755),
		home:                       dir(meID, 0o700),
		at("home", "a", "mine"):    file(meID, 0o600),
		at("home", "a", "f"):       file(overflowID, 0o600),
		at("home", "a", "d"):       dir(overflowID, 0o700),
		at("home", "a", "d", "in"): file(meID, 0o600),
		at("home", "n"):            dir(overflowID, 0o700),
		at("home", "b"):            dir(overflowID, 0o755),
		at("home", "b", "x"):       dir(meID, 0o700),
		at("hom"):                  dir(overflowID, 0o755),
		at("hom", "e"):             dir(meID, 0o700),
		at("srv"):                  dir(overflowID, 0o755),
		at("srv", "x"):             dir(meID, 0o700),
	})
	open := disk(map[string]node{top(): dir(overflowID, 0o777), at("home"): dir(overflowID, 0o755), home: dir(meID, 0o700)})
	group := disk(map[string]node{top(): dir(overflowID, 0o755), at("home"): dir(overflowID, 0o775), home: dir(meID, 0o700)})
	// /home its group may write, the overflow group, 65534 as Linux's is by default, which a Group
	// lets in that answers for this process's group where no gid_map maps it; and the same of root's.
	const overflowGID = 65534
	shared := disk(map[string]node{top(): dir(overflowID, 0o755), at("home"): {typ: fs.ModeDir, owner: overflowID, perm: 0o775, gid: overflowGID}, home: dir(meID, 0o700)})
	rootShared := disk(map[string]node{top(): dir(overflowID, 0o755), at("home"): {typ: fs.ModeDir, owner: rootID, perm: 0o775, gid: overflowGID}, home: dir(meID, 0o700)})
	asked := false
	theirs := func(g uint32) bool { asked = true; return g == overflowGID }
	sticky := disk(map[string]node{top(): dir(overflowID, 0o755), at("home"): dir(overflowID, fs.ModeSticky|0o777), home: dir(meID, 0o700)})
	same := aboveHost(f, mapsMe, nil)
	same.me = overflowID
	off := aboveHost(f, mapsMe, nil)
	off.overflow = ""
	for _, row := range []struct {
		name string
		h    host
		path string
		kind Kind
		who  Who
		want error
		// where is the name the refusal names.
		where string
	}{
		{"with no OverflowAbove, / is refused", aboveHost(f, mapsMe, nil), home, Folder, Who{}, ErrNotOwners, top()},
		{"1, 2: / and /home pass, and the home of this account", aboveHost(f, mapsMe, nil), home, Folder, Who{OverflowAbove: home}, nil, ""},
		{"1, 2: a file of this account's in the home", aboveHost(f, mapsMe, nil), at("home", "a", "mine"), File, Who{OverflowAbove: home}, nil, ""},
		{"1, 2: with RootOnly too, /home passes", aboveHost(f, mapsMe, nil), at("home"), Folder, Who{OverflowAbove: home, RootOnly: true}, nil, ""},
		{"3: the home named, the overflow account's", aboveHost(f, mapsMe, nil), at("home", "n"), Folder, Who{OverflowAbove: at("home", "n")}, ErrNotOwners, at("home", "n")},
		{"4: a file in the home, the overflow account's", aboveHost(f, mapsMe, nil), at("home", "a", "f"), File, Who{OverflowAbove: home}, ErrNotOwners, at("home", "a", "f")},
		{"4: a folder in the home, the overflow account's", aboveHost(f, mapsMe, nil), at("home", "a", "d", "in"), File, Who{OverflowAbove: home}, ErrNotOwners, at("home", "a", "d")},
		{"5: /home/b, off the way", aboveHost(f, mapsMe, nil), at("home", "b", "x"), Folder, Who{OverflowAbove: home}, ErrNotOwners, at("home", "b")},
		{"5: /srv, off the way", aboveHost(f, mapsMe, nil), at("srv", "x"), Folder, Who{OverflowAbove: home}, ErrNotOwners, at("srv")},
		{"5: /hom, a prefix of /home not by whole names", aboveHost(f, mapsMe, nil), at("hom", "e"), Folder, Who{OverflowAbove: home}, ErrNotOwners, at("hom")},
		{"5: / named, which no folder is above", aboveHost(f, mapsMe, nil), home, Folder, Who{OverflowAbove: top()}, ErrNotOwners, top()},
		{"6: / that others may write", aboveHost(open, mapsMe, nil), home, Folder, Who{OverflowAbove: home}, ErrOthersWrite, top()},
		{"6: /home that its group may write", aboveHost(group, mapsMe, nil), home, Folder, Who{OverflowAbove: home}, ErrOthersWrite, at("home")},
		{"6: /home sticky and open, the overflow account's, not root's", aboveHost(sticky, mapsMe, nil), home, Folder, Who{OverflowAbove: home}, ErrOthersWrite, at("home")},
		{"6: /home its group may write, the overflow group, which Group lets in", aboveHost(shared, mapsMe, nil), home, Folder, Who{OverflowAbove: home, Group: theirs}, ErrOthersWrite, at("home")},
		{"6: the same with Overflow too, which trusts the overflow account as root: Group decides, as ever", aboveHost(shared, mapsMe, nil), home, Folder, Who{Overflow: true, OverflowAbove: home, Group: theirs}, nil, ""},
		{"6: /home of root's that its group may write, which Group lets in, as ever", aboveHost(rootShared, mapsMe, nil), home, Folder, Who{OverflowAbove: home, Group: theirs}, nil, ""},
		{"7: a uid_map that maps root", aboveHost(f, "         0        501          1\n", nil), home, Folder, Who{OverflowAbove: home}, ErrNotOwners, top()},
		{"7: a uid_map that maps host root under another id", aboveHost(f, "      1000          0          1\n"+mapsMe, nil), home, Folder, Who{OverflowAbove: home}, ErrNotOwners, top()},
		{"7: a uid_map that maps the overflow account", aboveHost(f, mapsMe+"     65534      65534          1\n", nil), home, Folder, Who{OverflowAbove: home}, ErrNotOwners, top()},
		{"7: outside a namespace, the one line mapping every id", aboveHost(f, "         0          0 4294967295\n", nil), home, Folder, Who{OverflowAbove: home}, ErrNotOwners, top()},
		{"7: a uid_map that cannot be read", aboveHost(f, "", fs.ErrPermission), home, Folder, Who{OverflowAbove: home}, ErrNotOwners, top()},
		{"7: no /proc to read", func() host { h := aboveHost(f, mapsMe, nil); h.proc = nil; return h }(), home, Folder, Who{OverflowAbove: home}, ErrNotOwners, top()},
		{"7: off Linux, where no overflow account is read", off, home, Folder, Who{OverflowAbove: home}, ErrNotOwners, top()},
		// This account is the overflow account, so RootOnly keeps "/" from passing as its own.
		{"7: this account is the overflow account", same, at("home"), Folder, Who{OverflowAbove: home, RootOnly: true}, ErrNotOwners, top()},
		{"Overflow too: its wider rule stands, the folder in the home passes", aboveHost(f, mapsMe, nil), at("home", "a", "d", "in"), File, Who{Overflow: true, OverflowAbove: home}, nil, ""},
	} {
		_, err := walk(row.path, row.kind, row.who, row.h)
		if row.want == nil && err != nil || row.want != nil && !errors.Is(err, row.want) {
			t.Errorf("%s: %s with %+v: %v, and want %v", row.name, row.path, row.who, err, row.want)
		}
		if u, ok := errors.AsType[*Unsafe](err); ok && u.Path != row.where {
			t.Errorf("%s: %s with %+v: the refusal names %s, and want %s", row.name, row.path, row.who, u.Path, row.where)
		}
		if errors.Is(err, ErrOverflow) || errors.Is(err, fs.ErrInvalid) {
			t.Errorf("%s: %s with %+v: %v, and want no refusal of the setting", row.name, row.path, row.who, err)
		}
	}
	asked = false
	if _, err := walk(home, Folder, Who{OverflowAbove: home, Group: theirs}, aboveHost(shared, mapsMe, nil)); !errors.Is(err, ErrOthersWrite) || asked {
		t.Errorf("%s, which OverflowAbove alone passes, its group may write: %v, Group asked %t, and want ErrOthersWrite, Group not asked", at("home"), err, asked)
	}
}

// What it costs when this fails: an OverflowAbove that is not an absolute, clean folder is matched
// against names the walk spells otherwise, trusting what it never named, or is quietly ignored
// where the caller meant it, on any system.
func TestOverflowAboveThatIsNotAnAbsoluteCleanFolderIsRefusedBeforeAnyNameIsRead(t *testing.T) {
	t.Parallel()
	nothing := aboveHost(disk(nil), mapsMe, nil)
	nothing.look = func(p string) (node, error) {
		t.Errorf("a refused Who.OverflowAbove walked to %s", p)
		return node{}, fs.ErrNotExist
	}
	off := nothing
	off.overflow, off.proc = "", nil
	f := anyFile(t)
	for _, v := range []string{"home", filepath.Join("home", "a"), at("home", "a") + string(filepath.Separator), at("home") + string(filepath.Separator) + ".." + string(filepath.Separator) + "a"} {
		for name, h := range map[string]host{"in a namespace": nothing, "off Linux": off} {
			if _, err := walk(at("home", "a"), Folder, Who{OverflowAbove: v}, h); !errors.Is(err, fs.ErrInvalid) {
				t.Errorf("%s: OverflowAbove %q: %v, and want fs.ErrInvalid", name, v, err)
			}
		}
		if _, err := Path(at("home", "a"), Folder, Who{OverflowAbove: v}); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Path with OverflowAbove %q: %v, and want fs.ErrInvalid", v, err)
		}
		if err := Held(f, Folder, Who{OverflowAbove: v}); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Held with OverflowAbove %q: %v, and want fs.ErrInvalid", v, err)
		}
		if b, err := ReadOwned(f.Name(), meID, false, 1, Who{}, Who{OverflowAbove: v}); b != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("ReadOwned with OverflowAbove %q: %q, %v, and want fs.ErrInvalid", v, b, err)
		}
	}
}

// What it costs when this fails: ReadOwned walks the names above a folder of its mounts with the
// overflow account trusted on the way to one Who's OverflowAbove and not another's, or Held, which
// walks no folder above the file, takes it at all.
func TestReadOwnedTakesTheOverflowAboveOfEachWhoAndHeldNone(t *testing.T) {
	t.Parallel()
	h := overflowAbove(aboveHost(disk(nil), mapsMe, nil), "", at("home", "a"), "", at("home", "b"))
	if want := []string{at("home", "a"), at("home", "b")}; !slices.Equal(h.above, want) || h.broken != nil {
		t.Errorf("the folders taken are %q, broken by %v, and want %q", h.above, h.broken, want)
	}
	if !h.overflowAt(overflowID, at("home")) || h.overflowAt(overflowID, at("home", "a")) || h.overflowAt(otherID, at("home")) {
		t.Errorf("the overflow account is taken on %q, and want it on %s alone, by its own account", h.above, at("home"))
	}
	if got := overflowAbove(aboveHost(disk(nil), mapsMe, nil)); got.above != nil || got.broken != nil {
		t.Errorf("with no OverflowAbove, the folders taken are %q, broken by %v", got.above, got.broken)
	}
	// Held judges the folder it holds as the last name, where Path would take the overflow account
	// for a folder above OverflowAbove: Held takes it nowhere.
	f := anyFile(t)
	hh := aboveHost(disk(nil), mapsMe, nil)
	hh.stat = func(*os.File) (node, error) { return dir(overflowID, 0o755), nil }
	below := filepath.Join(f.Name(), "a")
	if !overflowAbove(hh, below).overflowAt(overflowID, f.Name()) {
		t.Fatalf("a walk would not take the overflow account at %s, above %s", f.Name(), below)
	}
	if err := held(f, Folder, Who{OverflowAbove: below}, hh); !errors.Is(err, ErrNotOwners) {
		t.Errorf("held of %s, the overflow account's, with OverflowAbove %s below it: %v, and want ErrNotOwners", f.Name(), below, err)
	}
}
