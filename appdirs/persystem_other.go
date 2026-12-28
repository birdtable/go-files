//go:build (!darwin && !linux && !windows) || android || ios

package appdirs

// Each system PerSystem has no field for, by this file's constraint.
const thisSystem = ""
