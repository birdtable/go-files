//go:build !windows

package scratch

// removesOpen says the system removes a file a process has open, as a lock's holder has its file.
const removesOpen = true
