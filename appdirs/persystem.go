package appdirs

// PerSystem is one path for each system a caller has one for, as where another program keeps a
// file at a fixed path of its own on each: a field left out is a system with none. Each field is
// that system alone: Darwin is macOS and not iOS, Linux is not Android, and no field is FreeBSD's.
// The paths are taken as written: none is checked, cleaned or looked up on the disk, so that they
// are right is the caller's to test. Experimental.
type PerSystem struct{ Darwin, Linux, Windows string }

// Here is the path for the system it runs on, which the persystem_*.go files give by their build
// constraints, and "" and false where none was given for it or it has no field. That is no error:
// a program says there what it does without the path. "" is not one to join a name to, as that is a
// path below the working folder. Experimental.
func (p PerSystem) Here() (string, bool) { return p.on(thisSystem) }

// on is Here on the system goos.
func (p PerSystem) on(goos string) (string, bool) {
	given := ""
	switch goos {
	case "darwin":
		given = p.Darwin
	case "linux":
		given = p.Linux
	case "windows":
		given = p.Windows
	}
	return given, given != ""
}
