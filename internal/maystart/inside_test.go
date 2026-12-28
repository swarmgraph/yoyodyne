package maystart

import (
	"fmt"
	"strings"
	"testing"
)

func insideScope() Scope {
	return Scope{On: true, Epics: []ScopeEpic{{ID: "yoyodyne-epic", Title: "Upkeep", Members: []ScopeMember{
		{ID: "yoyodyne-m1", Title: "Refuse writes", Touches: []string{"internal/chat/document.go"}},
		{ID: "yoyodyne-m2", Title: "Tie documents", ForWriter: true, Touches: []string{"internal/maystart"}},
	}}}}
}

func TestEveryDocumentIsInsideWhileEpicModeIsOff(t *testing.T) {
	t.Parallel()
	if inside, ok := (Scope{}).Inside(nil, nil); !ok || inside.Holds() {
		t.Fatalf("Inside() = %+v, %v; want inside, naming nothing", inside, ok)
	}
	if line := (Scope{}).Line(); line != "" {
		t.Fatalf("Line() = %q; want none while epic mode is off", line)
	}
}

func TestTheLineSaysARevisionOnlyAddingOwedChildLinksIsLetThrough(t *testing.T) {
	t.Parallel()
	for name, scope := range map[string]Scope{"an epic is open": insideScope(), "no epic is open": {On: true}} {
		if line := scope.Line(); !strings.Contains(line, "a revision that only adds links to the document's children that open follow-ups of yours ask for") {
			t.Errorf("%s: Line() = %q; want it to name the revision that is let through", name, line)
		}
	}
}

func TestADocumentIsInsideByWhatItAnswersOrTheCodeItCovers(t *testing.T) {
	t.Parallel()
	scope := insideScope()
	for name, test := range map[string]struct {
		answers, covers   []string
		answered, covered string
	}{
		"a member answered":            {answers: []string{"yoyodyne-m1"}, answered: "yoyodyne-m1"},
		"the epic itself answered":     {answers: []string{"yoyodyne-epic"}, answered: "yoyodyne-epic"},
		"a file a member touches":      {covers: []string{"internal/chat/document.go"}, covered: "yoyodyne-m1"},
		"a folder holding member code": {covers: []string{"internal/chat/"}, covered: "yoyodyne-m1"},
		"a file inside member folder":  {covers: []string{"internal/maystart/inside.go"}, covered: "yoyodyne-m2"},
	} {
		inside, ok := scope.Inside(test.answers, test.covers)
		if !ok {
			t.Errorf("%s: refused, want inside", name)
			continue
		}
		if got := strings.Join(inside.Answered, ","); got != test.answered {
			t.Errorf("%s: answered %q, want %q", name, got, test.answered)
		}
		if got := strings.Join(inside.Covered, ","); got != test.covered {
			t.Errorf("%s: covered %q, want %q", name, got, test.covered)
		}
	}
}

func TestADocumentNamingNothingInsideIsOutside(t *testing.T) {
	t.Parallel()
	inside, ok := insideScope().Inside([]string{"yoyodyne-elsewhere"}, []string{"internal/cli", "internal/chatter.go"})
	if ok || inside.Holds() {
		t.Fatalf("Inside() = %+v, %v; want outside", inside, ok)
	}
}

func TestTheListingNamesTheWritersMembersFirstAndAtMostTwenty(t *testing.T) {
	t.Parallel()
	scope := insideScope()
	listing := scope.Members()
	if !strings.Contains(listing, "Upkeep (yoyodyne-epic), 2 open members") {
		t.Fatalf("the listing does not name the epic: %q", listing)
	}
	if first, second := strings.Index(listing, "yoyodyne-m2"), strings.Index(listing, "yoyodyne-m1"); first < 0 || second < 0 || first > second {
		t.Fatalf("the member waiting on the writer is not listed first: %q", listing)
	}
	for i := range 25 {
		scope.Epics[0].Members = append(scope.Epics[0].Members, ScopeMember{ID: fmt.Sprintf("yoyodyne-x%d", i), Title: "more"})
	}
	listing = scope.Members()
	if strings.Count(listing, "in epic yoyodyne-epic") != MaxListedMembers || !strings.Contains(listing, "and 7 more not listed") {
		t.Fatalf("the listing is not bounded at %d with the rest counted: %q", MaxListedMembers, listing)
	}
}
