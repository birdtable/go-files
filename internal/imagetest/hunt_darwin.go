package imagetest

// A throwaway probe, on a branch that never merges: who has an image's disk open right after each
// detach that failed. It changes no try and adds none; it reads, and writes what it read, with the
// times, to go-files-hunt.log beside HeldFile, which cleanup.sh prints. Off CI it does nothing.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// huntStamp is the time as the system log writes it, in UTC as a hosted runner is.
const huntStamp = "2006-01-02 15:04:05.000000"

func huntPath() string {
	held := os.Getenv(HeldFile)
	if held == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(held), "go-files-hunt.log")
}

// huntf appends one record to the hunt's log.
func huntf(format string, args ...any) {
	path := huntPath()
	if path == "" {
		return
	}
	said := strings.ReplaceAll(strings.TrimSpace(fmt.Sprintf(format, args...)), "\n", "\n    ")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(f, "%s [%d] %s\n", time.Now().UTC().Format(huntStamp), os.Getpid(), said)
	_ = f.Close()
}

// huntRun runs a read-only command and records when it ended and how long it took.
func huntRun(what string, argv ...string) []byte {
	began := time.Now()
	out, err := exec.Command(argv[0], argv[1:]...).Output()
	huntf("%s: took %s, %v", what, time.Since(began).Round(time.Millisecond), err)
	return out
}

// lastInfo is the last listing hdiutil info gave this process, so the nodes to ask about are known
// with no command between the failed try and the read.
var lastInfo struct {
	sync.Mutex
	images plist
}

func keepInfo(images plist) {
	lastInfo.Lock()
	defer lastInfo.Unlock()
	lastInfo.images = images
}

// listedDisks is each whole disk the last listing names for img.
func listedDisks(img string) (disks, entries []string) {
	lastInfo.Lock()
	defer lastInfo.Unlock()
	for _, image := range lastInfo.images.Items {
		if path, _ := image.get("image-path"); path.Text != img {
			continue
		}
		entities, _ := image.get("system-entities")
		for _, e := range entities.Items {
			dev, ok := e.get("dev-entry")
			if !ok || dev.Text == "" {
				continue
			}
			entries = append(entries, dev.Text)
			if d := "/dev/" + wholeDisk.FindString(strings.TrimPrefix(dev.Text, "/dev/")); d == dev.Text && !slices.Contains(disks, d) {
				disks = append(disks, d)
			}
		}
	}
	return disks, entries
}

// huntLsof is root's lsof on the nodes of disks, as printed, a process's lines on one.
func huntLsof(what string, disks []string) string {
	if len(disks) == 0 {
		huntf("%s: no disk to ask lsof about", what)
		return "NOT ASKED"
	}
	argv := append([]string{"/usr/bin/sudo", "-n", "/usr/sbin/lsof", "-n", "-P", "+c", "0", "-F", "pcufan", "--"}, deviceNodes(disks)...)
	began := time.Now()
	out, err := exec.Command(argv[0], argv[1:]...).Output()
	said := ""
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		said = strings.TrimSpace(string(exit.Stderr))
	}
	got := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(string(out)), "\np", "\x00p"), "\n", " ")
	got = strings.ReplaceAll(got, "\x00", "\n")
	if got == "" {
		got = "NOBODY"
	}
	huntf("%s: root's lsof on %s: began %s, took %s, %v %s:\n%s", what, strings.Join(disks, " "),
		began.UTC().Format(huntStamp), time.Since(began).Round(time.Millisecond), err, said, got)
	return got
}

// huntDaemons records the disk daemons that run now, with when each started.
func huntDaemons(what string) {
	var on []string
	for line := range strings.Lines(string(huntRun(what+": ps", "/bin/ps", "-axo", "pid=,uid=,lstart=,comm="))) {
		for _, name := range []string{storageKit, "diskarbitrationd", "diskimages", "diskutil"} {
			if strings.Contains(line, name) {
				on = append(on, strings.TrimSpace(line))
				break
			}
		}
	}
	huntf("%s: daemons:\n%s", what, strings.Join(on, "\n"))
}

// medium is an object of the I/O registry: where it hangs, and the properties read of it.
type medium struct {
	col                  int
	class, bsd, open, id string
	in                   bool
}

// huntRegistry records each medium of disks in the kernel's registry, and each beneath one, an APFS
// container among them, with whether the kernel has it open. It answers the whole disks it found.
func huntRegistry(what string, disks []string) []string {
	var all []*medium
	for line := range strings.Lines(string(huntRun(what+": ioreg", "/usr/sbin/ioreg", "-r", "-c", "IOMedia", "-l", "-w", "0"))) {
		if at := strings.Index(line, "+-o "); at >= 0 {
			name, rest, _ := strings.Cut(strings.TrimSpace(line[at+4:]), "<class ")
			class, _, _ := strings.Cut(rest, ",")
			all = append(all, &medium{col: at, class: class, id: strings.TrimSpace(name)})
			continue
		}
		if len(all) == 0 {
			continue
		}
		m := all[len(all)-1]
		if _, v, ok := strings.Cut(line, `"BSD Name" = `); ok {
			m.bsd = strings.Trim(strings.TrimSpace(v), `"`)
		}
		if _, v, ok := strings.Cut(line, `"Open" = `); ok {
			m.open = strings.TrimSpace(v)
		}
	}
	var above []*medium
	var said, whole []string
	for _, m := range all {
		for len(above) > 0 && above[len(above)-1].col >= m.col {
			above = above[:len(above)-1]
		}
		m.in = m.bsd != "" && slices.Contains(disks, "/dev/"+m.bsd) || len(above) > 0 && above[len(above)-1].in
		above = append(above, m)
		if !m.in {
			continue
		}
		said = append(said, fmt.Sprintf("%s %q bsd=%s open=%s", m.class, m.id, m.bsd, m.open))
		if d := "/dev/" + m.bsd; m.bsd != "" && wholeDisk.FindString(m.bsd) == m.bsd && !slices.Contains(whole, d) {
			whole = append(whole, d)
		}
	}
	huntf("%s: the kernel's media of %s:\n%s", what, strings.Join(disks, " "), strings.Join(said, "\n"))
	return whole
}

// hunted is h with each failed try of hdiutil's followed at once by the reads, and with each command
// after the first failed try timed. The returned func ends the record.
func hunted(h host, img string) (host, func()) {
	if huntPath() == "" {
		return h, func() {}
	}
	base := filepath.Base(img)
	began, failed, tries := time.Now(), 0, 0
	run, disk, mounted, holding, holders, helper := h.run, h.disk, h.mounted, h.holding, h.holders, h.helper
	h.run = func(way []string, on string) ([]byte, error) {
		disks, entries := listedDisks(img)
		if !slices.Contains(disks, on) {
			disks = append(disks, on)
		}
		from := time.Now()
		out, err := run(way, on)
		to := time.Now()
		tries++
		if err == nil || way[0] != "/usr/bin/hdiutil" {
			return out, err
		}
		failed++
		what := fmt.Sprintf("TRY %d of %s", tries, base)
		first := huntLsof(what, disks)
		huntf("%s: FAILED: %s %s: began %s, ended %s, took %s: %v: %s\nthe listing named %q; the read at once: %s", what, strings.Join(way, " "), on,
			from.UTC().Format(huntStamp), to.UTC().Format(huntStamp), to.Sub(from).Round(time.Millisecond), err, strings.TrimSpace(string(out)), entries, first)
		huntDaemons(what)
		if more := huntRegistry(what, disks); len(more) > 0 {
			huntLsof(what+", second read, the registry's disks", more)
		}
		huntf("WINDOW %s %s", from.UTC().Add(-time.Second).Format(huntStamp), time.Now().UTC().Format(huntStamp))
		return out, err
	}
	timed := func(name string, from time.Time) {
		if failed > 0 {
			huntf("%s of %s: took %s", name, base, time.Since(from).Round(time.Millisecond))
		}
	}
	h.disk = func() (string, error) { defer timed("hdiutil info", time.Now()); return disk() }
	h.helper = func() (int, error) { defer timed("hdiutil info for the helper", time.Now()); return helper() }
	h.mounted = func() ([]string, error) { defer timed("getfsstat", time.Now()); return mounted() }
	h.holding = func(d string) ([]Holder, error) {
		from := time.Now()
		hs, err := holding(d)
		huntf("THE EXCUSE'S READ of %s on %s: took %s: %+v, %v", base, d, time.Since(from).Round(time.Millisecond), hs, err)
		return hs, err
	}
	h.holders = func(d string) string {
		from := time.Now()
		said := holders(d)
		huntf("THE RED'S READ of %s on %s: took %s", base, d, time.Since(from).Round(time.Millisecond))
		return said
	}
	return h, func() {
		huntf("DETACH of %s ended: %d tries, %d failed, %s", base, tries, failed, time.Since(began).Round(time.Millisecond))
		huntDaemons("after the detach of " + base)
	}
}
