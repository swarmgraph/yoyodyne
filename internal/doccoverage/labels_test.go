package doccoverage

import (
	"context"
	"strings"
	"testing"
	"time"
)

func said(labels []Label) string {
	var words []string
	for _, label := range labels {
		words = append(words, label.Says)
	}
	return strings.Join(words, " | ")
}

func TestLabelsSayHowMuchIsBuiltThenWhatIsWrong(t *testing.T) {
	t.Parallel()

	const moved = "The code it plans to change has moved since this was written."
	for name, each := range map[string]struct {
		kind, built       string
		disagrees, behind bool
		want              string
	}{
		"planned":                      {kind: "design", built: "proposed", want: "Planned, not built yet"},
		"planned is never behind":      {kind: "design", built: "proposed", disagrees: true, behind: true, want: "Planned, not built yet | Disagrees with another document"},
		"partly built":                 {kind: "part", built: "partly built", want: "Partly built"},
		"built":                        {kind: "guide", built: "built", want: "Built"},
		"no mark":                      {kind: "design", want: "Not stated"},
		"no mark, said":                {kind: "design", built: BuiltNotStated, want: "Not stated"},
		"a mark that is none of them":  {kind: "design", built: "half done", want: "How much is built could not be read"},
		"disagrees alone":              {kind: "part", built: "built", disagrees: true, want: "Built | Disagrees with another document"},
		"behind alone":                 {kind: "part", built: "built", behind: true, want: "Built | Behind the code"},
		"both":                         {kind: "part", built: "built", disagrees: true, behind: true, want: "Built | Disagrees with another document | Behind the code"},
		"a kind that states intent":    {kind: "goals", built: "built", disagrees: true, behind: true},
		"a kind that carries no value": {kind: "overview", disagrees: true, want: "Disagrees with another document"},
	} {
		labels := Labels(each.kind, each.built, each.disagrees, each.behind, moved)
		if got := said(labels); got != each.want {
			t.Errorf("%s: labels %q, want %q", name, got, each.want)
		}
	}
	if planned := Labels("design", "proposed", false, false, moved)[0]; planned.Short != "Planned" || planned.Detail != moved {
		t.Errorf("planned = %#v", planned)
	}
	if partly := Labels("design", "partly built", false, false, "")[0]; partly.Short != "Partly" || partly.Detail != "The document's own text says which parts are built." {
		t.Errorf("partly built = %#v", partly)
	}
	if missing := Labels("design", "partly built", false, false, "Nobody has started the page.")[0]; missing.Detail != "Nobody has started the page." {
		t.Errorf("partly built with a sentence on what is missing = %#v", missing)
	}
	if odd := Labels("design", "half done", false, false, "")[0]; !strings.Contains(odd.Detail, `"half done"`) {
		t.Errorf("a mark that cannot be read = %#v", odd)
	}
}

// The two reasons a document is due are kept apart, and neither changes which
// documents are listed or what state each is in.
func TestADisagreementIsKeptApartFromBeingBehindTheCode(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	head := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	documents := []Document{
		{ID: "above", Kind: "design", Built: "built"},
		{ID: "behind", Kind: "part", Built: "built", Covers: []string{"internal/queue"}, CheckedAt: head},
		{ID: "both", Kind: "part", Built: "built", Covers: []string{"internal/queue"}, CheckedAt: head},
		{ID: "disagrees", Kind: "part", Built: "built", Covers: []string{"internal/queue"}, CheckedAt: head},
		{ID: "no-code", Kind: "part", Built: "built"},
	}
	untrue := CheckResult{Commit: head, At: day.Add(time.Hour), Answer: AnswerUntrue, Reason: "the order moved"}
	against := func(id string, check CheckResult) CheckResult {
		check.Contradictions = []Contradiction{{Lower: id, Upper: "above", LowerPassage: "First.", UpperPassage: "Last.", Commit: head, At: day.Add(time.Hour)}}
		return check
	}
	standings, err := Stand(context.Background(), repo.reader(), documents, head, map[string]CheckResult{
		"behind": untrue, "both": against("both", untrue), "disagrees": against("disagrees", CheckResult{}), "no-code": against("no-code", CheckResult{}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(standings) != 4 {
		t.Fatalf("standings = %#v", standings)
	}
	for _, standing := range standings {
		id := standing.Document.ID
		if standing.State != StateNeedsUpdate {
			t.Errorf("%s: state %q, want it still due as needs update", id, standing.State)
		}
		if want := id == "behind" || id == "both"; standing.BehindTheCode() != want {
			t.Errorf("%s: behind the code %v, want %v (%q)", id, !want, want, standing.CodeFinding)
		}
		reasons := strings.Join(standing.DueReasons(""), "\n")
		if got, want := strings.Contains(reasons, "Behind the code: "), id == "behind" || id == "both"; got != want {
			t.Errorf("%s: reasons %q", id, reasons)
		}
		if got, want := strings.Contains(reasons, "Disagrees with another document: "), id != "behind"; got != want {
			t.Errorf("%s: reasons %q", id, reasons)
		}
	}
}

func TestAPlannedDocumentSaysItsCodeMovedOnlyWhereItChangedSince(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	head := repo.commit(day.Add(2*time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	planned := Document{ID: "plan", Kind: "design", Built: "proposed", Covers: []string{"internal/queue"}, Revised: day.Add(time.Hour)}
	said := func(change func(*Document)) string {
		document := planned
		change(&document)
		return MovedSinceWritten(context.Background(), repo.reader(), Standing{Document: document}, head)
	}
	if got := said(func(*Document) {}); got != "The code it plans to change has moved since this was written." {
		t.Errorf("code changed after it was written: %q", got)
	}
	for name, change := range map[string]func(*Document){
		"written after the change": func(d *Document) { d.Revised = day.Add(3 * time.Hour) },
		"built":                    func(d *Document) { d.Built = "built" },
		"covering no code":         func(d *Document) { d.Covers = nil },
		"with no revision":         func(d *Document) { d.Revised = time.Time{} },
	} {
		if got := said(change); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := MovedSinceWritten(context.Background(), repo.reader(), Standing{Document: planned}, "no-such-commit"); !strings.Contains(got, "could not be read") {
		t.Errorf("Git that cannot say: %q", got)
	}
}

// A planned document says why it is due in words about the plan, with the
// reason a check gave, and never that it is checked against the code.
func TestAPlannedDocumentGivesItsOwnReasonForBeingDue(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	first := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	head := repo.commit(day.Add(2*time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	const moved = "The code it plans to change has moved since this was written."
	const wrong = "Found wrong with the plan: it plans a queue that was dropped. Found "
	untrue := func(commit string, at time.Time) CheckResult {
		return CheckResult{Commit: commit, At: at, Answer: AnswerUntrue, Reason: "it plans a queue that was dropped"}
	}
	before, after := day.Add(time.Hour), day.Add(3*time.Hour)
	foundAt := after.Local().Format("Jan 2, 2006 15:04 MST") + "."
	for name, each := range map[string]struct {
		revised   time.Time
		checkedAt string
		check     CheckResult
		state     State
		want      []string
	}{
		"found untrue, code moved":     {before, "", untrue(head, after), StateNeedsUpdate, []string{wrong + foundAt, moved}},
		"found untrue, code not moved": {after, "", untrue(head, after), StateNeedsUpdate, []string{wrong + foundAt}},
		"never checked":                {after, "", CheckResult{}, StateNeedsReview, []string{"The plan has not been reviewed yet."}},
		"never checked, code moved":    {before, "", CheckResult{}, StateNeedsReview, []string{"The plan has not been reviewed yet.", moved}},
		"could not tell": {after, "", CheckResult{Commit: head, At: after, Answer: AnswerCannotTell, Reason: "it is unclear"}, StateNeedsReview,
			[]string{"Whether the plan is right could not be told by the check after the landing of " + short(head) + ": it is unclear."}},
		"code changed since its review": {after, first, CheckResult{}, StateNeedsReview, []string{"1 commit to the code it plans to change since the plan was last reviewed at " + short(first) + "."}},
	} {
		document := Document{ID: "plan", Kind: "design", Built: "proposed", Covers: []string{"internal/queue"}, Revised: each.revised, CheckedAt: each.checkedAt}
		standings, err := Stand(context.Background(), repo.reader(), []Document{document}, head, map[string]CheckResult{"plan": each.check})
		if err != nil || len(standings) != 1 || standings[0].State != each.state {
			t.Errorf("%s: standings %+v, %v", name, standings, err)
			continue
		}
		got := standings[0].DueReasons(MovedSinceWritten(context.Background(), repo.reader(), standings[0], head))
		if strings.Join(got, "|") != strings.Join(each.want, "|") {
			t.Errorf("%s: %q, want %q", name, got, each.want)
		}
	}
}

// The terminal names one section only where the part found untrue is one.
func TestWhatWasFoundNamesOneSectionOnlyWhereThePartIsOne(t *testing.T) {
	t.Parallel()

	for want, found := range map[string]Found{
		"It moved.": {Says: "It moved"},
		`It moved. It is about the section "Order".`:                {Says: "It moved", FirstSection: "Order", LastSection: "Order"},
		`It moved. It is about the part from "Order" to "Landing".`: {Says: "It moved", FirstSection: "Order", LastSection: "Landing"},
		`It moved. It is about the part from the top to "Landing".`: {Says: "It moved", LastSection: "Landing"},
	} {
		if got := found.said(); got != want {
			t.Errorf("%+v says %q, want %q", found, got, want)
		}
	}
}
