package confine_test

import "testing"

// On Windows a junction is taken as a link: a junction into a tree, and one in the tree back out
// of it reached through a junction outside, hand out the same folders hatch's rows of links do.
//
// What it costs when this fails: a junction, which any account makes with no privilege, is the
// one way into or out of a tree whose folder is never handed out.
func TestOnWindowsResolveViaTakesAJunctionAsALink(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	hatchTree(t, base)
	plantJunction(t, at(base, "repo", "sub1"), at(base, "outside", "j1"))
	plantJunction(t, at(base, "repo", "sub2"), at(base, "outside", "j2"))
	plantJunction(t, at(base, "outside", "far"), at(base, "repo", "sub2", "jback"))
	hatchRows(t, base, "j1", "j2", "jback")
}
