package releasecut

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The release test is one test wherever it is asked: a recognised release owes
// its tag and is neither refused nor flagged; one titled any other way, or
// admitted by anyone but the Lead Product Manager, owes none, and admission
// says the title and origin it needs.
func TestTheReleaseTestAtAdmissionAndOnTheItem(t *testing.T) {
	t.Parallel()

	byLead := domain.RoleProductManager
	for _, test := range []struct {
		name        string
		candidate   Candidate
		owed        string
		refused     bool
		flagged     bool
		notOwedSays []string
	}{
		{name: "a recognised release", candidate: Candidate{Title: "Cut v0.9.0: the first release with the director", Labels: []string{"release"}, AdmittedBy: byLead}, owed: "v0.9.0"},
		{name: "a recognised release by its longer title", candidate: Candidate{Title: "Cut release v0.2.0: survives interruptions", AdmittedBy: byLead}, owed: "v0.2.0"},
		{name: "a release titled another way", candidate: Candidate{Title: "Release v0.8.0: notes for everything since v0.7.0", Labels: []string{"release"}, AdmittedBy: byLead},
			refused: true, notOwedSays: []string{"its title names v0.8.0 to release", `does not begin "Cut vX.Y.Z"`, `titled "Cut v0.8.0: …"`, "the Lead Product Manager admitted"}},
		{name: "a lower-case cut", candidate: Candidate{Title: "cut v1.0.0", AdmittedBy: byLead}, refused: true, notOwedSays: []string{"v1.0.0"}},
		{name: "a release whose origin fails", candidate: Candidate{Title: "Cut v0.8.0: the release", AdmittedBy: domain.RoleProgramManager},
			refused: true, notOwedSays: []string{"admitted by the", "only a release the Lead Product Manager admitted is cut"}},
		{name: "a release whose record names nobody", candidate: Candidate{Title: "Cut v0.8.0: the release"},
			refused: true, notOwedSays: []string{"names no role that admitted it"}},
		{name: "a bug labelled release", candidate: Candidate{Title: "A release item whose title the harness does not recognise is closed", Labels: []string{"bug", "release"}, AdmittedBy: byLead},
			flagged: true, notOwedSays: []string{"it is labelled release", "Cut vX.Y.Z: …"}},
		{name: "a description asking for a release", candidate: Candidate{Title: "Ship the notes", Description: "Write the notes, then cut v1.2.0 from main.", AdmittedBy: byLead},
			flagged: true, notOwedSays: []string{"its description asks for v1.2.0 to be released", "Cut v1.2.0: …"}},
		{name: "ordinary work about releases", candidate: Candidate{Title: "A release cut by hand with make release tags the commit the notes on main name", AdmittedBy: byLead}},
		{name: "ordinary work", candidate: Candidate{Title: "Fix the dashboard", Description: "It shows v0.8.0 twice.", AdmittedBy: byLead}},
	} {
		recognition := Recognise(test.candidate)
		if recognition.Owed != test.owed {
			t.Errorf("%s: owed = %q, want %q", test.name, recognition.Owed, test.owed)
		}
		refusal, flag := AdmissionProblem(test.candidate)
		if (refusal != "") != test.refused || (flag != "") != test.flagged {
			t.Errorf("%s: refusal = %q, flag = %q; want refused %t, flagged %t", test.name, refusal, flag, test.refused, test.flagged)
		}
		notOwed := recognition.NotOwed()
		if (notOwed != "") != (test.refused || test.flagged) {
			t.Errorf("%s: not owed = %q", test.name, notOwed)
		}
		for _, want := range test.notOwedSays {
			if !strings.Contains(notOwed, want) || !strings.Contains(refusal+flag, want) {
				t.Errorf("%s: want %q in both\nnot owed: %s\nadmission: %s", test.name, want, notOwed, refusal+flag)
			}
		}
	}
}

// The item a landing reads gives the same answer: the v0.8.0 item, and a
// closed release, owe no tag.
func TestNotOwedForReadsTheItemsOwnRecord(t *testing.T) {
	t.Parallel()

	origin := domain.WorkItemOrigin{Asker: domain.AskerOperator, AdmittedBy: domain.RoleProductManager}
	decided := beads.WorkItem{ID: "a", Title: "Cut v0.9.0: notes", Status: "in_progress", Labels: []string{"release"}, Origin: origin}
	if said := NotOwedFor(decided); said != "" {
		t.Errorf("a decided release: %q", said)
	}
	if version, ok := ItemVersion(decided); !ok || version != "v0.9.0" {
		t.Errorf("ItemVersion = %q, %t", version, ok)
	}
	misnamed := beads.WorkItem{ID: "b", Title: "Release v0.8.0: notes", Status: "in_progress", Labels: []string{"release"}, Origin: origin}
	if said := NotOwedFor(misnamed); !strings.HasPrefix(said, "No release tag is owed for this item") {
		t.Errorf("the misnamed release: %q", said)
	}
}

// A retitle refuses only a title it could mend; an origin no update can change
// is said instead.
func TestARetitleRefusesOnlyTheTitle(t *testing.T) {
	t.Parallel()

	if refusal, _ := RetitleProblem(Candidate{Title: "Release v0.8.0: notes", AdmittedBy: domain.RoleProductManager}); refusal == "" {
		t.Error("a retitle to an unread release title was not refused")
	}
	refusal, flag := RetitleProblem(Candidate{Title: "Cut v0.8.0: notes", AdmittedBy: domain.RoleProgramManager})
	if refusal != "" || !strings.Contains(flag, "Lead Product Manager") {
		t.Errorf("a retitle of an item whose origin fails: refusal = %q, flag = %q", refusal, flag)
	}
	if refusal, flag := RetitleProblem(Candidate{Title: "Cut v0.8.0: notes", AdmittedBy: domain.RoleProductManager}); refusal != "" || flag != "" {
		t.Errorf("a retitle into the release form: refusal = %q, flag = %q", refusal, flag)
	}
}
