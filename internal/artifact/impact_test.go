package artifact

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The impact field as a short header writes it, on the changed line.
const impactHeader = "    impact:\n" +
	"        passages:\n" +
	"            - passage: p1.1\n" +
	"              answers:\n" +
	"                - document: queue\n" +
	"                  passage: p2.1\n" +
	"                  reason: dependent-weakened\n" +
	"                  why: The queue counts on one borrower.\n" +
	"                - item: yoyodyne-abc1\n" +
	"                  why: It builds the shelf and says nothing of lending.\n" +
	"        follows:\n" +
	"            - Two neighbours can borrow one tool.\n" +
	"        question:\n" +
	"            asks: May two neighbours hold one tool?\n" +
	"            reason: dependent-weakened\n" +
	"            unblocks: The work on the queue.\n"

func wantImpact() *Impact {
	return &Impact{
		Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{
			{Document: "queue", Passage: "p2.1", Reason: ImpactDependentWeakened, Why: "The queue counts on one borrower."},
			{Item: "yoyodyne-abc1", Why: "It builds the shelf and says nothing of lending."},
		}}},
		Follows:  []string{"Two neighbours can borrow one tool."},
		Question: &ImpactQuestion{Asks: "May two neighbours hold one tool?", Reason: ImpactDependentWeakened, Unblocks: "The work on the queue."},
	}
}

func requireImpact(t *testing.T, store Store, when string) {
	t.Helper()
	loaded := loadLending(t, store)
	header := headerOf(t, readFile(t, store, loaded.Path)) + "\n"
	changed, _ := loaded.ChangedRevision()
	if !strings.Contains(header, impactHeader) || !reflect.DeepEqual(changed.Impact, wantImpact()) {
		t.Errorf("%s: impact changed: %#v\n%s", when, changed.Impact, header)
	}
}

// A revision entry carrying the field is read, and written back as it was by
// every later write that keeps the entry: the fold of a long header, an
// approval, a placement, and the publication of one.
func TestARevisionEntryKeepsItsImpact(t *testing.T) {
	t.Parallel()

	entry := func(action, impact string) string {
		return "    - action: " + action + "\n      by: architect\n      at: 2026-08-17T12:00:00Z\n      reason: r\n" + impact
	}
	store, _ := outcomesStore(t, "revisions:\n"+entry("created", "")+entry("amended", "  "+strings.ReplaceAll(strings.TrimSuffix(impactHeader, "\n"), "\n", "\n  ")+"\n"))
	if _, err := store.Approve("lending", "approved in conversation", moment()); err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	requireImpact(t, store, "folded and approved")

	store, _ = outcomesStore(t, "revision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n"+impactHeader)
	built := BuiltProposed
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Built: &built, Reason: "placed"}, moment()); err != nil {
		t.Fatalf("Amend(built) error = %v", err)
	}
	requireImpact(t, store, "placed")
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, Write{Action: WriteRevise, ID: "lending", Body: outcomesBody, Built: BuiltPartly, Reason: "placed"},
		Policy{Designs: domain.ApprovalAutomatic}, "confirmed by the harness", moment())
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v", ok, err)
	}
	write(t, store, designsHome+"/lending.md", confirmed.Content)
	requireImpact(t, store, "published")
}

// No write carries the field: a role's document block that names it is refused
// as one with an unknown field, and a revision that replaces the changed line
// adds none of its own.
func TestNoDocumentWriteAddsAnImpact(t *testing.T) {
	t.Parallel()

	const block = `{"documents":[{"action":"revise","id":"lending","body":"# Lending\n","reason":"r"%s}]}`
	if _, err := DecodeWrites(fmt.Sprintf(block, "")); err != nil {
		t.Fatalf("the block without the field was refused: %v", err)
	}
	if _, err := DecodeWrites(fmt.Sprintf(block, `,"impact":{"follows":["x"]}`)); err == nil || !strings.Contains(err.Error(), "impact") {
		t.Fatalf("a document write naming impact was not refused by name: %v", err)
	}
	store, _ := outcomesStore(t, outcomesShortForm)
	body := "# Lending\n\nOther words.\n"
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Body: &body, Reason: "reworded"}, moment()); err != nil {
		t.Fatal(err)
	}
	if header := headerOf(t, readFile(t, store, designsHome+"/lending.md")); strings.Contains(header, "impact") {
		t.Fatalf("a revision added the field:\n%s", header)
	}
}

// An account outside its shape or size is refused, naming where it is wrong.
func TestAnUnusableImpactIsRefused(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("w", MaxReasonBytes+1)
	answers := func(count int) []PassageImpact {
		return []PassageImpact{{Passage: "p1.1", Answers: make([]ImpactAnswer, count)}}
	}
	full := answers(MaxImpactAnswers)
	for index := range full[0].Answers {
		full[0].Answers[index].Item = "yoyodyne-abc1"
	}
	if problems := (&Impact{Passages: full}).Problems(); len(problems) != 0 {
		t.Fatalf("an account at its bound was refused: %v", problems)
	}
	for want, account := range map[string]Impact{
		"passages[0].passage is required":               {Passages: []PassageImpact{{}}},
		"passages[0].answers[0] names no passage":       {Passages: answers(1)},
		`passages[0].answers[0].reason "other"`:         {Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Item: "x", Reason: "other"}}}}},
		"passages[0].answers[0].why is 1025 bytes":      {Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Item: "x", Why: long}}}}},
		"passages[0].answers[0].document is 1025 bytes": {Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Document: long}}}}},
		"answers for 51 passages and work items":        {Passages: answers(MaxImpactAnswers + 1)},
		"follows has 51 entries":                        {Follows: make([]string, MaxImpactAnswers+1)},
		"question.asks is required":                     {Question: &ImpactQuestion{Reason: ImpactGoalsAdmit}},
		`question.reason ""`:                            {Question: &ImpactQuestion{Asks: "May it?"}},
	} {
		if said := fmt.Sprint(account.Problems()); !strings.Contains(said, want) {
			t.Errorf("Problems() = %s, want it to say %s", said, want)
		}
	}
}
