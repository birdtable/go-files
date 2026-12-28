//go:build !ios

package appdirs

// macOS, by this file's name and constraint: ios builds darwin's files, and PerSystem has no field for it.
const thisSystem = "darwin"
