//go:build !windows

package childtest

func probe(int) string { return "" }
