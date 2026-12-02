//go:build !linux && !darwin && !windows

package confine_test

// reuseNone is why no folder made takes a removed folder's file ID, for the reuse row.
const reuseNone = "no folder made took the removed one's file ID within the tries on this system's file system"
