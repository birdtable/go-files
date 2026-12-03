package appdirs

import (
	"encoding/json"
	"go/build"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test asks the go command which files each target builds; the module has no runner
	"slices"
	"strings"
	"testing"
)

// For every target the go command knows, `go tool dist list`, with cgo on and off, and with and
// without the osusergo tag, exactly one of account_system.go, account_passwd.go and
// account_notunix.go is built: the split os/user's own build files make, which AccountHome
// follows. A build line that gains or loses a target builds two of them there, or none.
//
// What it costs when this fails: on that target appdirs does not compile, as two files give
// byUID or none gives account, or AccountHome takes the other lookup than os/user does, and reads
// /etc/passwd where os/user asks the system, or asks os/user where it answers HOME.
func TestEveryTargetBuildsOneAccountLookup(t *testing.T) {
	t.Parallel()
	// The files that give account or byUID, one of which each build takes: account_system.go asks
	// os/user, account_passwd.go reads /etc/passwd, and account_notunix.go is every system but Unix.
	accountFiles := []string{"account_system.go", "account_passwd.go", "account_notunix.go"}
	for _, f := range accountFiles {
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
	}
	targets := distList(t)
	if len(targets) < 40 || !slices.ContainsFunc(targets, func(x target) bool { return x.GOOS == "ios" }) {
		t.Fatalf("go tool dist list gives %d targets, without ios among them, want every target the go command knows", len(targets))
	}
	for _, x := range targets {
		for _, cgo := range []bool{false, true} {
			for _, tags := range [][]string{nil, {"osusergo"}} {
				ctx := build.Default
				ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled, ctx.BuildTags = x.GOOS, x.GOARCH, cgo, tags
				var built []string
				for _, f := range accountFiles {
					ok, err := ctx.MatchFile(".", f)
					if err != nil {
						t.Fatal(err)
					}
					if ok {
						built = append(built, f)
					}
				}
				if len(built) != 1 {
					t.Errorf("%s/%s with cgo %t and tags %v builds %v, want exactly one of %v", x.GOOS, x.GOARCH, cgo, tags, built, accountFiles)
				}
			}
		}
	}
}

// ios built with osusergo, as the go command lists its files with cgo on and off, takes
// account_passwd.go and not account_system.go, and account_passwd.go refuses there as it does on
// darwin, by the accountsOutsidePasswd of passwd_outside_darwin.go: ios's accounts are in Directory Services, as macOS's are, and not in /etc/passwd. The
// other Unix systems read /etc/passwd.
//
// What it costs when this fails: an iOS program built with osusergo answers a home from an
// /etc/passwd that does not hold its account, or that a sandbox planted, where macOS's refuses.
func TestIOSWithOsusergoTakesDarwinsRefusal(t *testing.T) {
	t.Parallel()
	for _, cgo := range []string{"0", "1"} {
		cmd := exec.CommandContext(t.Context(), "go", "list", "-tags", "osusergo", "-f", "{{join .GoFiles \" \"}}", ".")
		// The environment is testkit's, as accountProgram's build is, with the target moved to ios.
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOOS=ios", "GOARCH=arm64", "CGO_ENABLED="+cgo) //nolint:forbidigo // cli.config.3: the go command reads the environment the tests were started in
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go list for ios, CGO_ENABLED=%s: %v: %s", cgo, err, out)
		}
		files := strings.Fields(string(out))
		if !slices.Contains(files, "account_passwd.go") || slices.Contains(files, "account_system.go") {
			t.Errorf("ios with osusergo and CGO_ENABLED=%s builds %v, want account_passwd.go and not account_system.go", cgo, files)
		}
	}
	// accountsOutsidePasswd, which account_passwd.go refuses by, is true in passwd_outside_darwin.go,
	// which darwin and ios build, and false in passwd_outside_other.go, which the other Unix systems
	// build.
	for goos, darwin := range map[string]bool{"darwin": true, "ios": true, "linux": false, "android": false, "freebsd": false, "openbsd": false, "solaris": false, "illumos": false} {
		ctx := build.Default
		ctx.GOOS = goos
		for f, want := range map[string]bool{"passwd_outside_darwin.go": darwin, "passwd_outside_other.go": !darwin} {
			got, err := ctx.MatchFile(".", f)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("%s builds %s: %t, want %t", goos, f, got, want)
			}
		}
	}
}

// target is one line of `go tool dist list -json`.
type target struct{ GOOS, GOARCH string }

// distList is every target the go command knows.
func distList(t *testing.T) []target {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "tool", "dist", "list", "-json")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off") //nolint:forbidigo // cli.config.3: the go command reads the environment the tests were started in
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go tool dist list: %v", err)
	}
	var targets []target
	if err := json.Unmarshal(out, &targets); err != nil {
		t.Fatal(err)
	}
	return targets
}
