package appdirs

// KnownPrograms is the account's, the native and the 32-bit Program Files as the system answers
// them, each "" where its call fails, for the tests of package appdirs_test, which may import no
// winapi. It is built into the test binary only.
func KnownPrograms() []string { k := knownFolders(); return []string{k.user, k.x64, k.x86} }
