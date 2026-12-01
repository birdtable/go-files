// Package sockettest makes a folder for a test's Unix socket, where the socket's whole name fits
// sun_path: the one way lock's, confine's, treesum's and nowait's tests share, so the four cannot
// drift. It is the tests' alone, and no package's code imports it. It imports the standard library
// alone.
package sockettest
