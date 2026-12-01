//go:build unix && (!darwin || ios)

package appdirs

// accountsOutsidePasswd is whether this system keeps its accounts outside /etc/passwd. On the
// Unix systems but darwin and ios, it is false: their accounts are in /etc/passwd.
const accountsOutsidePasswd = false
