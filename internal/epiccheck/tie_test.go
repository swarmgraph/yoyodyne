package epiccheck

import (
	"strings"
	"testing"
)

// The session is given a member counted done by its tie with the tied item, its
// landed change and the reason the closing role gave, as that member's change.
func TestTheSessionIsGivenATieAsTheMembersChange(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	named(t, root)
	given := givenAt(t, root)
	given.Members[0].Change = ""
	given.Members[0].Delivered = &Delivered{By: "yoyodyne-y7r2", Commit: "4c7ef195", Reason: "the split landed under yoyodyne-y7r2"}
	said := prompt(given, nil, nil, nil)
	for _, want := range []string{
		"## " + member + ", the first thing",
		"Change: delivered by yoyodyne-y7r2, whose own landed change is commit 4c7ef195. The role that closed it judged that change did this member's work, saying: the split landed under yoyodyne-y7r2",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("the session is given\n%s\nwant it to say %q", said, want)
		}
	}
}
