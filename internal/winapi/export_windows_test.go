package winapi

import "golang.org/x/sys/windows"

// ClientLevel is clientLevel, for package winapi_test, whose tests import packages that import
// winapi, which this package's own tests cannot.
func ClientLevel(server windows.Handle) (uint32, error) { return clientLevel(server) }

// Levels is levels, for package winapi_test.
func Levels(level uint32) string { return levels(level) }

// LongPath is longPath, for package winapi_test.
func LongPath(path string) string { return longPath(path) }
