//go:build !ios

package appdirs

// accountsOutsidePasswd is whether this system keeps its accounts outside /etc/passwd, where a
// build that does not ask the system cannot read them. It is true on darwin and on ios, which
// builds darwin's files, and whose accounts are in Directory Services.
const accountsOutsidePasswd = true
