package readmodel

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// resultOf is one result for the first entry evidenceLines writes, recorded at
// a revision of the document, days before the newest.
func resultOf(kind artifact.EvidenceKind, names string, revision, days int, held bool) doccheck.EvidenceResult {
	result := doccheck.EvidenceResult{DocumentID: "lending", Passage: "p1.1", Entry: "evidence 1", Revision: revision, Commit: "abc",
		At: changesDay.AddDate(0, 0, -days), Held: held, Words: "I read it", Of: artifact.EvidenceEntry{Name: "evidence 1", Passage: "p1.1", Kind: kind, Names: names}}
	if kind == artifact.EvidenceOutside {
		result.Of.Reader, result.Role, result.Read = domain.RoleDevelopmentManager, domain.RoleDevelopmentManager, "t4.2"
	}
	return result
}

// approvalAt is a reviewer's approval of the commit a version has, for work
// serving the passage at a revision.
func approvalAt(commit string, revision, days int) PassageApproval {
	return PassageApproval{WorkItemID: "yoyodyne-lend1", RunID: "run-7", Commit: commit, At: changesDay.AddDate(0, 0, -days),
		Serves: []goal.ServedPassage{{Document: "lending", Passage: "p1.1", Revision: revision}}}
}

// Each result that is not a check gives the passage its state, the newest one
// counts, and one older than the wording does not.
func TestJudgmentsObservationsAndApprovalsGiveAPassageItsState(t *testing.T) {
	t.Parallel()

	const judgment, outside = "judgment:Reads well", "outside:The forge"
	judged := func(revision, days int, held bool) doccheck.EvidenceResult {
		return resultOf(artifact.EvidenceJudgment, "Reads well", revision, days, held)
	}
	observed := func(revision, days int, held bool) doccheck.EvidenceResult {
		return resultOf(artifact.EvidenceOutside, "The forge", revision, days, held)
	}
	type results = []doccheck.EvidenceResult
	type approvals = []PassageApproval
	for name, each := range map[string]struct {
		entry         string
		results       results
		approved      approvals
		state, reason string
		says          string
	}{
		"the owner judged that it holds":    {judgment, results{judged(3, 1, true)}, nil, PassageVerified, "", "The owner judged that it holds: “I read it”"},
		"the owner judged that it does not": {judgment, results{judged(4, 1, false)}, nil, PassageNotMet, "", "The owner judged that it does not hold"},
		"a judgment changed since":          {judgment, results{judged(3, 2, true), judged(3, 1, false)}, nil, PassageNotMet, "", "does not hold"},
		"an older judgment":                 {judgment, results{judged(2, 5, true)}, nil, PassageNotChecked, ReasonOlder, "Revision 3 has changed this passage since, so that result does not count."},
		"it held outside":                   {outside, results{observed(3, 1, true)}, nil, PassageVerified, "", "The development manager observed that it held: “I read it” This rests on the read t4.2"},
		"it did not hold outside":           {outside, results{observed(3, 1, false)}, nil, PassageNotMet, "", "it did not hold"},
		"an older observation":              {outside, results{observed(2, 5, true)}, nil, PassageNotChecked, ReasonOlder, "Revision 3 has changed"},
		"the reviewer approved":             {judgment, nil, approvals{approvalAt("0", 3, 1)}, PassageVerified, "", "approved the change made for work item yoyodyne-lend1, which serves this passage, in run-7."},
		"approved for the older wording":    {judgment, nil, approvals{approvalAt("0", 2, 1)}, PassageNotChecked, ReasonOlder, "Revision 3 has changed"},
		"approved before the wording":       {judgment, nil, approvals{approvalAt("2", 3, 4)}, PassageNotChecked, ReasonOlder, "Revision 3 has changed"},
		"judged after the approval":         {judgment, results{judged(3, 1, false)}, approvals{approvalAt("0", 3, 2)}, PassageNotMet, "", "does not hold"},
		"an approval is no observation":     {outside, nil, approvals{approvalAt("0", 3, 1)}, PassageNotChecked, ReasonNoResult, "has recorded no reading of it"},
		"what the entry names has changed":  {judgment, results{resultOf(artifact.EvidenceJudgment, "Something else", 3, 1, true)}, nil, PassageNotChecked, ReasonNoResult, "for what this evidence named before"},
	} {
		world := checkedBy(each.entry)
		records := world.verification()
		records.Results = func() ([]doccheck.EvidenceResult, error) { return each.results, nil }
		records.Approvals = func(context.Context, goal.ServedPassage) ([]PassageApproval, error) { return each.approved, nil }
		found, err := ReadPassageVerification(context.Background(), lendingReading, "lending", "p1.1", world.landings, world.read, records)
		if err != nil {
			t.Fatal(err)
		}
		if evidence := found.Evidence[0]; found.Standing.State != each.state || evidence.Reason != each.reason || !strings.Contains(evidence.Says, each.says) || found.Changed != 3 {
			t.Errorf("%s: %+v, %+v, changed at %d", name, found.Standing, evidence, found.Changed)
		}
	}
	world := checkedBy(judgment)
	records := world.verification()
	records.Results = func() ([]doccheck.EvidenceResult, error) { return nil, errors.New("no such disk") }
	found, err := ReadPassageVerification(context.Background(), lendingReading, "lending", "p1.1", world.landings, world.read, records)
	if err != nil || found.Evidence[0].Reason != ReasonUnread {
		t.Errorf("an unread record: %+v, %v", found.Evidence, err)
	}
}

// Only an approval of a change that landed for work serving the passage judges
// anything, and only that work's runs are read.
func TestAnApprovalIsReadOnlyFromALandedChangeForServingWork(t *testing.T) {
	t.Parallel()

	items := []beads.WorkItem{{ID: "serves", Notes: "Serves passage: lending p1.1 at revision 3"}, {ID: "other"},
		{ID: "elsewhere", Notes: "Serves passage: lending p2.1 at revision 3"}}
	run := func(item string, change func(*runstate.State)) runstate.State {
		state := runstate.State{RunID: "run-" + item, WorkItemID: item, Status: runstate.StatusSucceeded, ReviewDecision: runstate.ReviewApprove, ReviewHeadCommit: "abc",
			Integration: &runstate.Integration{TargetBranch: "main"}}
		if change != nil {
			change(&state)
		}
		return state
	}
	approved := func(change func(*runstate.State)) []PassageApproval {
		t.Helper()
		found, err := PassageApprovals(items, goal.ServedPassage{Document: "lending", Passage: "p1.1"}, func(id string) ([]runstate.State, error) {
			if id != "serves" {
				t.Errorf("the runs of %s were read, which does not serve the passage", id)
			}
			return []runstate.State{run(id, change)}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	if found := approved(nil); len(found) != 1 || found[0].Commit != "abc" || found[0].Serves[0].Revision != 3 {
		t.Fatalf("%+v", found)
	}
	for name, change := range map[string]func(*runstate.State){
		"changes requested": func(s *runstate.State) { s.ReviewDecision = runstate.ReviewRepair },
		"not landed":        func(s *runstate.State) { s.Integration = nil },
		"no commit read":    func(s *runstate.State) { s.ReviewHeadCommit = "" },
	} {
		if found := approved(change); len(found) != 0 {
			t.Errorf("%s: %+v", name, found)
		}
	}
}

// An already-true outcome naming entries of its passage says nothing in words,
// and one recorded before entries could be named keeps its words, said to be
// not checked.
func TestAnAlreadyTrueOutcomeNamesEntriesOrKeepsItsWords(t *testing.T) {
	t.Parallel()

	for names, want := range map[string]struct {
		inWords bool
		held    []string
	}{
		"evidence 1":            {false, []string{"evidence 1"}},
		"the loan check passed": {true, []string{"the loan check passed"}},
	} {
		world := &checksWorld{deliveryWorld: deliveryWorld{versions: []string{agreedAt(3, 3, "three weeks", outcomeLine("already-true", names), evidenceLines("judgment:Reads well"))}}}
		found := world.verify(t)
		if (found.InWords != "") != want.inWords || want.inWords && !strings.Contains(found.InWords, "“"+names+"” Nothing checked that evidence") {
			t.Errorf("%s: in words %q", names, found.InWords)
		}
		held, err := AlreadyTrueNames(context.Background(), lendingReading.Tree[0], "head", "p1.1", world.landings, world.read)
		if err != nil || !slices.Equal(held, want.held) {
			t.Errorf("%s: the outcome names %q, %v", names, held, err)
		}
	}
	world := &checksWorld{deliveryWorld: deliveryWorld{versions: []string{
		agreedAt(4, 4, "a month", outcomeLine("declined", "not wanted"), ""), agreedAt(3, 3, "three weeks", outcomeLine("already-true", "evidence 1"), ""),
	}}}
	if held, err := AlreadyTrueNames(context.Background(), lendingReading.Tree[0], "head", "p1.1", world.landings, world.read); err != nil || len(held) != 0 {
		t.Errorf("an outcome replaced since still names %q, %v", held, err)
	}
}

// A contradiction says none is named only of the side whose passage has none,
// and links to how the other is checked.
func TestAConflictSaysNoEvidenceIsNamedOnlyWhereNoneIs(t *testing.T) {
	t.Parallel()

	const neither = "What the product does: no test, check or review is named against either passage."
	const rulesText = "---\nid: rules\nkind: rules\ntitle: Rules\nstatus: active\n---\n# Rules\n\nA tool is lent for a day.\n"
	reading := lendingReading
	reading.Tree = append([]TreeDocument{{ID: "rules", Kind: "rules", Title: "Rules", Path: "docs/rules.md", Address: "/documents/rules"}}, reading.Tree...)
	reading.Unmarked = []doccoverage.Contradiction{{Lower: "lending", Upper: "rules", LowerPassage: "A tool is lent for three weeks.", UpperPassage: "A tool is lent for a day.", At: changesDay, Unmarked: true}}
	pageOf := func(id, evidence, rules string) DocumentPage {
		t.Helper()
		page, err := ReadDocumentPage(context.Background(), reading, id, func(_ context.Context, _, path string) ([]byte, error) {
			if path == "docs/rules.md" {
				return []byte(rules), nil
			}
			return []byte(agreedAt(3, 3, "three weeks", "", evidence)), nil
		})
		if err != nil || len(page.Conflicts) != 1 {
			t.Fatalf("%s: %+v, %v", id, page.Conflicts, err)
		}
		return page
	}
	for _, id := range []string{"lending", "rules"} {
		page := pageOf(id, "", rulesText)
		if conflict := page.Conflicts[0]; !slices.Contains(conflict.Unknown, neither) || len(conflict.Evidence) != 0 || len(page.Evidenced) != 0 {
			t.Errorf("%s with no evidence: %+v", id, conflict)
		}
	}
	const onlyRules = "What the product does about the passage in Rules (rules): no test, check or review is named against it."
	want := ConflictEvidence{Says: "Evidence is named for the passage in Lending goals (goals).", Passage: "p1.1"}
	here := pageOf("lending", evidenceLines("check:race"), rulesText)
	if conflict := here.Conflicts[0]; !slices.Contains(conflict.Unknown, onlyRules) || slices.Contains(conflict.Unknown, neither) || !slices.Equal(conflict.Evidence, []ConflictEvidence{want}) || !slices.Equal(here.Evidenced, []string{"p1.1"}) {
		t.Errorf("from the side with evidence: %+v, evidenced %q", conflict, here.Evidenced)
	}
	want.Passage, want.Address = "", "/documents/lending?panel=verification#p1.1"
	if conflict := pageOf("rules", evidenceLines("check:race"), rulesText).Conflicts[0]; !slices.Contains(conflict.Unknown, onlyRules) || !slices.Equal(conflict.Evidence, []ConflictEvidence{want}) {
		t.Errorf("from the side without: %+v", conflict)
	}
	unread := pageOf("lending", evidenceLines("check:race"), strings.Replace(rulesText, "status: active", "status: active\nrevision: 3", 1))
	if conflict := unread.Conflicts[0]; !slices.Contains(conflict.Unknown, "Whether a test, check or review is named against the passage in Rules (rules): its header could not be read.") {
		t.Errorf("a header that cannot be read: %+v", conflict)
	}
}
