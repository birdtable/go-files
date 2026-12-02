package confine_test

// reuseNone is why no folder made takes a removed folder's file ID, for the reuse row: none on
// Linux, where ext4 gives a removed folder's inode to the next folder made in its group.
const reuseNone = ""
