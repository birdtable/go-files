//go:build !android

package appdirs

// Linux, by this file's name and constraint: android builds linux's files, and PerSystem has no field for it.
const thisSystem = "linux"
