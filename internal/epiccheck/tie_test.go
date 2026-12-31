package epiccheck

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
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

// The session is given a member whose work changes no file as that, with what the
// role that finished it said and the reason recorded with the close.
func TestTheSessionIsGivenAMemberThatChangesNoFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	named(t, root)
	given := givenAt(t, root)
	given.Members[0].Change = ""
	given.Members[0].NoFile = &NoFile{FinishedBy: domain.RoleDevelopmentManager, Finished: "the closing note is on the epic", ClosedBy: domain.RoleProductManager, Reason: "it names all ten criteria"}
	said := prompt(given, nil, nil, nil)
	for _, want := range []string{
		"## " + member + ", the first thing",
		"This member's work changes no file, so no commit holds it: it was done in the development manager's own conversation, and that role recorded it finished, saying: the closing note is on the epic",
		"The Lead Product Manager closed it as done and recorded that it changes no file, saying: it names all ten criteria",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("the session is given\n%s\nwant it to say %q", said, want)
		}
	}
}
