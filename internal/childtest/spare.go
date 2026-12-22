package childtest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-testkit"
)

// HeldFile is the environment variable that names the file each excused hold's fixed line is
// appended to: a disk image that storagekitd alone holds past its cleanup's deadline on a hosted
// macOS runner (internal/imagetest). go-files' CI sets it on macOS and prints the file to the job
// log.
const HeldFile = "GO_FILES_HELD"

// HeldPrefix starts each excused hold's fixed line. The fields after it, each name=value, are the
// holder's pid, the disk's device node, the pid of the image's diskimages-helper (0 where none was
// read), the mark of the run whose test wrote it, and the test.
const HeldPrefix = "imagetest: held by storagekitd: "

// helperName is the executable each attached disk image's helper runs as on macOS.
const helperName = "diskimages-helper"

// RunMark is the run's mark while its tests run, the mark Var carries, and "" where the run has
// none: before or after its tests, or in a test binary whose TestMain is not Main.
func RunMark() string {
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.mark
}

// KeepHeld keeps for the tests the two variables held reads, GITHUB_ACTIONS and HeldFile, which
// testkit.Main clears unless it is told to keep them.
func KeepHeld() testkit.Option { return testkit.Keep("GITHUB_ACTIONS", HeldFile) }

// held is what spared reads of the environment: whether the run is a GitHub Actions job's, and the
// lines of the file HeldFile names, none where it names none or no file is there. A file that is
// there and cannot be read is an error, and spares nothing.
func held() (bool, []string, error) {
	hosted := os.Getenv("GITHUB_ACTIONS") == "true" //nolint:forbidigo // cli.config.3: a hosted runner's own variable, which TestMain keeps
	if !hosted {
		return false, nil, nil
	}
	name := os.Getenv(HeldFile) //nolint:forbidigo // cli.config.3: the file CI names for the excused holds' lines, which TestMain keeps
	if name == "" {
		return true, nil, nil
	}
	b, err := os.ReadFile(name) //nolint:gosec // G304: the file CI names for the lines
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil, nil
	}
	if err != nil {
		return true, nil, fmt.Errorf("childtest: reading %s: %w", HeldFile, err)
	}
	return true, strings.Split(string(b), "\n"), nil
}

// spared is the processes of found to end, and a line saying each one spared. A process is spared
// only on a GitHub Actions job's run (hosted), only where it runs diskimages-helper, only where one
// of lines is an excused hold's fixed line, written by a test of the run whose marks match takes,
// that names the process as the helper of its disk, and only where serves, the system's listing,
// says the process serves that disk now: a pid another process has since taken, or a helper whose
// image came off or that serves another disk, is ended. Any other process is ended, and on a
// developer's Mac every process is.
func spared(found []proc, hosted bool, lines []string, match func(string) bool, serves func(pid int) ([]string, error)) (end []proc, said []string) {
	if !hosted {
		return found, nil
	}
	helpers := heldHelpers(lines, match)
	for _, p := range found {
		if line, ok := servedLine(serves, p, helpers[p.pid]); ok {
			said = append(said, p.String()+", the helper of a disk storagekitd alone holds, spared: "+line)
			continue
		}
		end = append(end, p)
	}
	return end, said
}

// heldHelper is a disk an excused hold's line names for a helper, and the line.
type heldHelper struct{ disk, line string }

// servedLine is the line of held whose disk p serves now, as serves says, where p runs
// diskimages-helper. A listing that cannot be read is no such line.
func servedLine(serves func(pid int) ([]string, error), p proc, held []heldHelper) (string, bool) {
	if len(held) == 0 || filepath.Base(p.exe) != helperName {
		return "", false
	}
	disks, err := serves(p.pid)
	if err != nil {
		return "", false
	}
	for _, h := range held {
		if slices.Contains(disks, h.disk) {
			return h.line, true
		}
	}
	return "", false
}

// heldHelpers is each disk each of lines names for a helper, by the helper's pid, with the line:
// each line that is an excused hold's fixed line, names a disk's device node and a helper, and was
// written by a test of a run whose mark match takes. A field named twice is read where it is first.
func heldHelpers(lines []string, match func(string) bool) map[int][]heldHelper {
	helpers := map[int][]heldHelper{}
	for _, line := range lines {
		rest, ok := strings.CutPrefix(line, HeldPrefix)
		if !ok {
			continue
		}
		f := map[string]string{}
		for kv := range strings.FieldsSeq(rest) {
			if k, v, ok := strings.Cut(kv, "="); ok {
				if _, seen := f[k]; !seen {
					f[k] = v
				}
			}
		}
		pid, err := strconv.Atoi(f["helper"])
		if err != nil || pid <= 0 || !strings.HasPrefix(f["disk"], "/dev/disk") || f["run"] == "" || !match(f["run"]) {
			continue
		}
		helpers[pid] = append(helpers[pid], heldHelper{disk: f["disk"], line: line})
	}
	return helpers
}
