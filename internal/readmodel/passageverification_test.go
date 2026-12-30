package readmodel

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checksWorld is a document's versions, newest first, and the records the
// evidence for its passage is read from. A run's commit is a version's place in
// the list, so a lower one is later on main.
type checksWorld struct {
	deliveryWorld
	main     RecordedMainChecks
	mainErr  error
	gitErr   error
	document map[string]doccoverage.CheckResult
	docErr   error
}

func (w *checksWorld) verification() VerificationRecords {
	return VerificationRecords{
		MainChecks: func() (RecordedMainChecks, error) { return w.main, w.mainErr },
		AtOrAfter: func(_ context.Context, given, commit string) (bool, error) {
			return commit <= given, w.gitErr
		},
		DocumentChecks: func() (map[string]doccoverage.CheckResult, error) { return w.document, w.docErr },
	}
}

func (w *checksWorld) verify(t *testing.T) PassageVerification {
	t.Helper()
	verification, err := ReadPassageVerification(context.Background(), lendingReading, "lending", "p1.1", w.landings, w.read, w.verification())
	if err != nil {
		t.Fatal(err)
	}
	return verification
}

// evidenceLines is a header's evidence, each given as kind:names.
func evidenceLines(entries ...string) string {
	lines := "evidence:\n"
	for i, entry := range entries {
		kind, names, _ := strings.Cut(entry, ":")
		lines += fmt.Sprintf("    - name: evidence %d\n      passage: p1.1\n      kind: %s\n      names: %s\n", i+1, kind, names)
		if kind == "outside" {
			lines += "      reader: development-manager\n"
		}
	}
	return lines
}

// checkedBy is a document whose passage was last reworded at revision 3, the
// middle of its three versions.
func checkedBy(entries ...string) *checksWorld {
	evidence := ""
	if len(entries) > 0 {
		evidence = evidenceLines(entries...)
	}
	return &checksWorld{deliveryWorld: deliveryWorld{versions: []string{
		agreedAt(4, 3, "three weeks", "", evidence), agreedAt(3, 3, "three weeks", "", evidence), agreedAt(2, 2, "two weeks", "", evidence),
	}}}
}

// checkRun is one run on main at the version commit names, days before the
// newest. Each check is named with how it ended.
func checkRun(from runstate.MainCheckSource, commit string, days int, checks ...runstate.MainCheckResult) runstate.MainCheckRun {
	at := changesDay.AddDate(0, 0, -days)
	return runstate.MainCheckRun{From: from, Branch: "main", Commit: commit, StartedAt: at, EndedAt: at, Checks: checks}
}

func endedCheck(name string, outcome runstate.MainCheckOutcome) runstate.MainCheckResult {
	return runstate.MainCheckResult{Command: name, Outcome: outcome}
}

const (
	checkPassed      = runstate.MainCheckPassed
	checkFailed      = runstate.MainCheckFailed
	checkCouldNotRun = runstate.MainCheckCouldNotRun
)

func TestAPassagesStateIsWorkedOutFromItsEvidence(t *testing.T) {
	t.Parallel()

	run := checkRun("", "0", 1, endedCheck("make a", checkPassed), endedCheck("make b", checkPassed), endedCheck("make bad", checkFailed), endedCheck("make worse", checkFailed))
	for _, each := range []struct {
		entries []string
		state   string
		says    string
	}{
		{nil, PassageNotChecked, "No evidence is named for this passage yet, so nothing has been checked for it."},
		{[]string{"check:make a"}, PassageVerified, "Of 1 piece of evidence named for this passage, 1 passed."},
		{[]string{"check:make a", "check:make b"}, PassageVerified, "Of 2 pieces of evidence named for this passage, 2 passed."},
		{[]string{"check:make a", "check:make bad"}, PassagePartlyMet, "Of 2 pieces of evidence named for this passage, 1 passed, 1 failed."},
		{[]string{"check:make a", "judgment:Whether it reads well"}, PassagePartlyMet, "Of 2 pieces of evidence named for this passage, 1 passed, 1 is not checked (no result yet)."},
		{[]string{"check:make bad", "check:make worse"}, PassageNotMet, "Of 2 pieces of evidence named for this passage, 2 failed."},
		{[]string{"check:make bad", "outside:The forge"}, PassageNotMet, "Of 2 pieces of evidence named for this passage, 1 failed, 1 is not checked (no result yet)."},
		{[]string{"check:make none", "judgment:Whether it reads well"}, PassageNotChecked, "Of 2 pieces of evidence named for this passage, 2 are not checked (no result yet)."},
	} {
		world := checkedBy(each.entries...)
		world.main.Runs = []runstate.MainCheckRun{run}
		found := world.verify(t)
		if found.Standing == nil || found.Standing.State != each.state || found.Standing.Says != each.says || len(found.Evidence) != len(each.entries) {
			t.Errorf("%v: %+v, want %s: %s", each.entries, found.Standing, each.state, each.says)
		}
		records := world.records()
		records.Verification = world.verification()
		delivery, err := ReadPassageDelivery(context.Background(), lendingReading, "lending", "p1.1", world.landings, world.read, records)
		if err != nil || delivery.Checks == nil || *delivery.Checks != *found.Standing {
			t.Errorf("%v: the delivery panel says %+v, %v", each.entries, delivery.Checks, err)
		}
	}
}

func TestEvidenceNotCheckedAlwaysSaysWhy(t *testing.T) {
	t.Parallel()

	skipped := endedCheck("race", checkCouldNotRun)
	skipped.Skipped, skipped.Detail = true, "the forge reports it skipped, after one request to run it again: asked"
	noMachine := endedCheck("race", checkCouldNotRun)
	noMachine.Detail = "no machine was free"
	unreadable := checkRun("forge", "0", 1)
	unreadable.Detail = "the forge could not be read: no answer"
	noCheckout := checkRun("", "0", 1)
	noCheckout.Detail = "its checkout could not be made"
	for name, each := range map[string]struct {
		change       func(*checksWorld)
		reason, says string
	}{
		"declared and never run": {func(w *checksWorld) { w.main.Forge = []string{"race"} }, ReasonNoResult, "It has not run on main since this wording was published."},
		"not declared":           {func(w *checksWorld) {}, ReasonNoResult, "The project declares no check by this name for its main branch, and none is recorded."},
		"older than the wording": {func(w *checksWorld) {
			w.main.Runs = []runstate.MainCheckRun{checkRun("forge", "2", 4, endedCheck("race", checkPassed))}
		}, ReasonOlder, "It passed, but revision 3 has changed this passage since, so that result does not count."},
		"could not run": {func(w *checksWorld) { w.main.Runs = []runstate.MainCheckRun{checkRun("", "0", 1, noMachine)} }, ReasonCouldNotRun, "It could not run: no machine was free."},
		"its run could not start": {func(w *checksWorld) {
			w.main.Here, w.main.Runs = []string{"race"}, []runstate.MainCheckRun{noCheckout}
		}, ReasonCouldNotRun, "It could not run: its checkout could not be made."},
		"skipped": {func(w *checksWorld) { w.main.Runs = []runstate.MainCheckRun{checkRun("forge", "0", 1, skipped)} }, ReasonSkipped, "The forge reports it skipped, after one request to run it again: asked."},
		"the forge could not be read": {func(w *checksWorld) {
			w.main.Forge, w.main.Runs = []string{"race"}, []runstate.MainCheckRun{unreadable}
		}, ReasonUnread, "The forge could not be read: no answer."},
		"the record could not be read": {func(w *checksWorld) { w.mainErr = errors.New("no such disk") }, ReasonUnread, "The record of the checks on main could not be read: no such disk."},
		"the record refused the read":  {func(w *checksWorld) { w.mainErr = fmt.Errorf("open it: %w", fs.ErrPermission) }, ReasonRefused, "The record of the checks on main refused the read: open it: permission denied."},
		"Git could not be asked": {func(w *checksWorld) {
			w.gitErr, w.main.Runs = errors.New("git stopped"), []runstate.MainCheckRun{checkRun("", "0", 1, endedCheck("race", checkPassed))}
		}, ReasonUnread, "The history of main could not be read: git stopped."},
		"the history does not reach the wording": {func(w *checksWorld) {
			w.versions = w.versions[:1]
			w.main.Runs = []runstate.MainCheckRun{checkRun("", "1", 2, endedCheck("race", checkPassed))}
		}, ReasonUnread, "Whether its latest result is newer than this passage's wording is not known, because the document's history, as far back as it is read, does not reach revision 3, which last changed this passage."},
	} {
		world := checkedBy("check:race")
		each.change(world)
		found := world.verify(t)
		if evidence := found.Evidence[0]; evidence.State != EvidenceNotChecked || evidence.Reason != each.reason || evidence.Says != each.says {
			t.Errorf("%s: %+v", name, evidence)
		}
		if found.Standing.State != PassageNotChecked || !strings.Contains(found.Standing.Says, each.reason) {
			t.Errorf("%s: %+v", name, found.Standing)
		}
	}
	for entry, says := range map[string]string{"judgment:It reads well": "No judgment of it is recorded.", "outside:The forge": "The development manager has recorded no reading of it."} {
		if evidence := checkedBy(entry).verify(t).Evidence[0]; evidence.State != EvidenceNotChecked || evidence.Reason != ReasonNoResult || evidence.Says != says {
			t.Errorf("%s: %+v", entry, evidence)
		}
	}
}

// A result on the commit that published the wording counts, and the one before
// it does not, whatever later revisions left the passage alone.
func TestAResultCountsFromTheCommitThatPublishedTheWording(t *testing.T) {
	t.Parallel()

	world := checkedBy("check:race")
	world.main.Runs = []runstate.MainCheckRun{checkRun("", "2", 4, endedCheck("race", checkFailed)), checkRun("forge", "1", 3, endedCheck("race", checkPassed))}
	found := world.verify(t)
	if evidence := found.Evidence[0]; found.Standing.State != PassageVerified || evidence.Commit != "1" || evidence.Of != "the main branch, on the forge" || !evidence.At.Equal(changesDay.AddDate(0, 0, -3)) {
		t.Fatalf("%+v, %+v", found.Standing, evidence)
	}
	world.main.Runs = world.main.Runs[:1]
	found = world.verify(t)
	if evidence := found.Evidence[0]; found.Standing.State != PassageNotChecked || evidence.Reason != ReasonOlder || evidence.Commit != "2" || !strings.Contains(evidence.Says, "It failed, but revision 3 has changed this passage since") {
		t.Fatalf("%+v, %+v", found.Standing, evidence)
	}
}

func TestTheLatestRunOfACheckIsTheOneRead(t *testing.T) {
	t.Parallel()

	unread := checkRun("forge", "0", 1)
	for name, each := range map[string]struct {
		runs  []runstate.MainCheckRun
		state string
	}{
		"a later failure":  {[]runstate.MainCheckRun{checkRun("", "1", 2, endedCheck("race", checkPassed)), checkRun("", "0", 1, endedCheck("race", checkFailed))}, PassageNotMet},
		"a later pass":     {[]runstate.MainCheckRun{checkRun("", "1", 2, endedCheck("race", checkFailed)), checkRun("", "0", 1, endedCheck("race", checkPassed))}, PassageVerified},
		"a run of others":  {[]runstate.MainCheckRun{checkRun("", "1", 2, endedCheck("race", checkPassed)), checkRun("", "0", 1, endedCheck("vet", checkFailed))}, PassageVerified},
		"another source":   {[]runstate.MainCheckRun{checkRun("", "1", 2, endedCheck("race", checkPassed)), unread}, PassageVerified},
		"a later trouble":  {[]runstate.MainCheckRun{checkRun("forge", "1", 2, endedCheck("race", checkPassed)), unread}, PassageNotChecked},
		"the same commit":  {[]runstate.MainCheckRun{checkRun("forge", "0", 2, endedCheck("race", checkPassed)), unread}, PassageVerified},
		"its second run":   {[]runstate.MainCheckRun{checkRun("", "0", 1, runstate.MainCheckResult{Command: "race", Outcome: checkPassed, FirstRun: &runstate.MainCheckFirstRun{}})}, PassageVerified},
		"a different name": {[]runstate.MainCheckRun{checkRun("", "0", 1, endedCheck("make race", checkPassed))}, PassageNotChecked},
	} {
		world := checkedBy("check:race")
		world.main.Runs = each.runs
		if found := world.verify(t); found.Standing.State != each.state {
			t.Errorf("%s: %+v, %+v", name, found.Standing, found.Evidence)
		}
	}
}

// A document's check against the code, a possible conflict and evidence given
// in words are each shown, and none of them changes the state.
func TestWhatIsNotEvidenceIsShownAndNeverCounted(t *testing.T) {
	t.Parallel()

	covers := "covers:\n    - internal/lending\n"
	world := &checksWorld{deliveryWorld: deliveryWorld{versions: []string{agreedAt(3, 3, "three weeks", outcomeLine("already-true", "the loan check passed"), covers)}}}
	world.document = map[string]doccoverage.CheckResult{"lending": {Commit: "abc", At: changesDay, Answer: doccoverage.AnswerStillTrue}}
	reading := lendingReading
	reading.Tree = append([]TreeDocument{{ID: "rules", Kind: "rules", Title: "Rules", Path: "docs/rules.md", Address: "/documents/rules"}}, reading.Tree...)
	reading.Unmarked = []doccoverage.Contradiction{{Lower: "lending", Upper: "rules", LowerPassage: "A tool is lent for three weeks.", UpperPassage: "A tool is lent for a day.", At: changesDay, Unmarked: true}}
	found, err := ReadPassageVerification(context.Background(), reading, "lending", "goals/1", world.landings, world.read, world.verification())
	if err != nil {
		t.Fatal(err)
	}
	if found.Standing.State != PassageNotChecked || found.Description == nil || found.Description.State != DescriptionChecked {
		t.Errorf("standing %+v, description %+v", found.Standing, found.Description)
	}
	if len(found.Conflicts) != 1 || !strings.Contains(found.Conflicts[0].Says, "may contradict") || !strings.Contains(found.Conflicts[0].Says, "A tool is lent for a day.") {
		t.Errorf("conflicts %+v", found.Conflicts)
	}
	if !strings.Contains(found.InWords, "“the loan check passed” Nothing checked that evidence") {
		t.Errorf("in words: %q", found.InWords)
	}
	for answer, state := range map[doccoverage.Answer]string{doccoverage.AnswerUntrue: DescriptionUntrue, doccoverage.AnswerCannotTell: DescriptionUncertain, "": EvidenceNotChecked} {
		world.document["lending"] = doccoverage.CheckResult{Answer: answer, Reason: "why"}
		if found := world.verify(t); found.Description.State != state || found.Standing.State != PassageNotChecked {
			t.Errorf("%q: %+v", answer, found.Description)
		}
	}
	// A plan nothing of which is built is never said to be checked against the
	// code, whatever is recorded of it.
	planned := &checksWorld{deliveryWorld: deliveryWorld{versions: []string{agreedAt(3, 3, "three weeks", "", covers+"built: proposed\n")}}, document: world.document}
	for _, answer := range []doccoverage.Answer{doccoverage.AnswerStillTrue, doccoverage.AnswerUntrue, ""} {
		planned.document["lending"] = doccoverage.CheckResult{Answer: answer, Reason: "why"}
		if found := planned.verify(t); found.Description != nil {
			t.Errorf("planned, %q: %+v", answer, found.Description)
		}
	}
	world.docErr = errors.New("no such disk")
	if found := world.verify(t); found.Description.Reason != ReasonUnread {
		t.Errorf("unread: %+v", found.Description)
	}
}

func TestTheImpactPanelSaysHowAPassageWithEvidenceStands(t *testing.T) {
	t.Parallel()

	world := checkedBy("check:race")
	impact := func() PassageImpact {
		found, err := ReadPassageImpact(context.Background(), lendingReading, "lending", "goals/1", world.read,
			func(context.Context, string) (WaitingOverlaps, error) { return WaitingOverlaps{}, nil }, noTitles, world.landings, world.verification())
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	last := func(found PassageImpact) string { return found.Notes[len(found.Notes)-1] }
	found := impact()
	if last(found) != "As it reads now, this passage is not checked. Of 1 piece of evidence named for this passage, 1 is not checked (no result yet)." ||
		found.Bearing[len(found.Bearing)-1].Says != "The passage as it reads now: not checked" {
		t.Errorf("%q, %+v", last(found), found.Bearing)
	}
	world.main.Runs = []runstate.MainCheckRun{checkRun("", "0", 1, endedCheck("race", checkPassed))}
	if found = impact(); !strings.HasPrefix(last(found), "As it reads now, this passage is verified.") || len(found.Bearing) != 0 {
		t.Errorf("%q, %+v", last(found), found.Bearing)
	}
	world = checkedBy()
	if found = impact(); last(found) != checksNotKnown {
		t.Errorf("with no evidence: %q", last(found))
	}
}
