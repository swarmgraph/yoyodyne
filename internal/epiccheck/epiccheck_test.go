package epiccheck

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	product = "yoyodyne"
	epic    = "yoyodyne-ep"
	member  = "yoyodyne-ep.1"
	removed = "yoyodyne-ep.2"
	commit  = "0f35eeff1e4a"

	stoppedRoot = "EPICCHECK_TEST_STOPPED_ROOT"
)

var namedAt = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func operatorAt(t *testing.T, root string) *epicscope.Operator {
	t.Helper()
	operator, err := epicscope.ForOperator(root, product)
	must(t, err)
	return operator
}

// named is a state root with the epic named, and one of its two members taken out
// by the operator.
func named(t *testing.T, root string) epicprogress.Naming {
	t.Helper()
	operator := operatorAt(t, root)
	started, err := operator.Start(epicscope.Naming{Epic: epic, From: "terminal", Description: "Do both things.", Members: []string{member, removed}}, namedAt)
	must(t, err)
	_, err = operator.Remove(epic, removed, "not needed now", namedAt.Add(time.Minute))
	must(t, err)
	return epicprogress.Of(started.Epic)
}

// checker answers what is given, and counts each call and look-up.
type checker struct {
	Checker
	sent, looked int
}

func checkerAt(t *testing.T, root string, answer string) *checker {
	t.Helper()
	store, err := epicprogress.Open(root, product)
	must(t, err)
	c := &checker{}
	c.Checker = Checker{
		Progress: store,
		MayStart: func(start maystart.Start) maystart.Decision { return maystart.Decide(root, product, start) },
		LookUp: func(string) (string, epicprogress.Looked, error) {
			c.looked++
			return "", epicprogress.NotSent, nil
		},
		Judge: func(context.Context, Request) (string, error) {
			c.sent++
			return answer, nil
		},
		Holds: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	return c
}

// A check handed a commit older than one member's landed change judges nothing:
// it runs no checks, reserves nothing and sends nothing, and says which member's
// change the commit lacks. Handed the commit that holds it, the same check is made.
func TestACheckOfACommitLackingAMembersChangeJudgesNothing(t *testing.T) {
	t.Parallel()
	const (
		older  = "efe9e3bfadcc"
		landed = "1aaa81272aaa"
	)
	root := t.TempDir()
	naming := named(t, root)
	c := checkerAt(t, root, answering(met, takenOut))
	ran := 0
	c.Commands = []string{"make test"}
	c.RunChecks = func(context.Context, string, []string) ([]runstate.MainCheckResult, error) {
		ran++
		return []runstate.MainCheckResult{{Command: "make test", Outcome: runstate.MainCheckPassed}}, nil
	}
	// The newer commit holds both members' changes; the older holds only the first.
	c.Holds = func(_ context.Context, change, head string) (bool, error) {
		return head == landed || change == commit, nil
	}
	given := givenAt(t, root)
	given.Members = append(given.Members, Member{WorkItemID: "yoyodyne-ep.3", Title: "the third thing", Change: landed, Review: "approve: it does the third thing"})
	given.Members = append(given.Members, Member{WorkItemID: "yoyodyne-ep.4", Title: "done with no change", Review: "approve"})
	given.Commits = []string{older}
	_, decision, err := c.Check(context.Background(), naming, "check-1", given)
	if !errors.Is(err, ErrChangesMissing) || !decision.MayStart() {
		t.Fatalf("error %v, decision %+v, want the missing change named", err, decision)
	}
	for _, want := range []string{"commit " + older + " does not hold the landed change of yoyodyne-ep.3, commit " + landed} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), member) || strings.Contains(err.Error(), "yoyodyne-ep.4") {
		t.Fatalf("error %q names a member whose change the commit holds, or one with no change", err)
	}
	entry := entryOf(t, root, naming)
	if c.sent != 0 || c.looked != 0 || ran != 0 || len(entry.Reservations)+len(entry.Checks) != 0 {
		t.Fatalf("sent %d, looked up %d, checks run %d, kept %+v", c.sent, c.looked, ran, entry)
	}
	if _, underway := entry.CheckUnderway(); underway {
		t.Fatal("a check not made is left under way")
	}
	given.Commits = []string{landed}
	check, _, err := c.Check(context.Background(), naming, "check-1", given)
	if err != nil || c.sent != 1 || ran != 1 || check.Commit != landed {
		t.Fatalf("on the commit holding every change: %v, sent %d, checks run %d, check %+v", err, c.sent, ran, check)
	}
}

// Where nothing can tell whether the commit holds a member's change, the check
// is not made; where changes were handed over, each head read is a member's own
// and nothing is asked.
func TestAbsentNeedsSomethingToAskUnlessChangesWereHandedOver(t *testing.T) {
	t.Parallel()
	given := Given{Members: []Member{{WorkItemID: member, Change: commit}}, Commits: []string{"later"}}
	if _, err := Absent(context.Background(), nil, given); err == nil {
		t.Fatal("nothing to ask confirmed the commit")
	}
	given.HandedOver = true
	if missing, err := Absent(context.Background(), nil, given); err != nil || len(missing) != 0 {
		t.Fatalf("handed over: %+v, %v", missing, err)
	}
	given.HandedOver = false
	given.Members[0].Delivered = &Delivered{By: "yoyodyne-other", Commit: "tied"}
	missing, err := Absent(context.Background(), func(_ context.Context, change, _ string) (bool, error) { return change == commit, nil }, given)
	if err != nil || len(missing) != 1 || missing[0].Change != "tied" {
		t.Fatalf("a tied member is read by the tied item's change: %+v, %v", missing, err)
	}
}

func answering(findings ...epicprogress.Finding) string {
	encoded, err := json.Marshal(recorded{Findings: findings, Session: "session-check"})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

// givenAt is what a check reads of the naming: the epic, with one member done and
// the target branch at commit.
func givenAt(t *testing.T, root string) Given {
	t.Helper()
	record, err := epicscope.Read(root, product)
	must(t, err)
	named, _ := record.Named(epic)
	return Given{Epic: named, Members: []Member{{WorkItemID: member, Title: "the first thing", Change: commit, Review: "approve: it does the first thing", Sessions: []string{"session-developer", "session-reviewer"}}},
		Commits: []string{commit}, Titles: map[string]string{removed: "the second thing"}}
}

func entryOf(t *testing.T, root string, naming epicprogress.Naming) epicprogress.Entry {
	t.Helper()
	record, err := epicscope.Read(root, product)
	must(t, err)
	view, err := epicprogress.Read(root, product, record)
	must(t, err)
	entry, _ := view.Entry(naming)
	return entry
}

var (
	met        = epicprogress.Finding{Asks: "the first thing", Answer: epicprogress.Met, Says: "internal/a.go and its test"}
	takenOut   = epicprogress.Finding{Asks: "the second thing", Answer: epicprogress.TakenOut, Removal: removed}
	notMet     = epicprogress.Finding{Asks: "the second thing", Answer: epicprogress.NotMet, Says: "nothing reads the new file"}
	cannotTell = epicprogress.Finding{Asks: "the second thing", Answer: epicprogress.CannotBeTold, Says: "no check covers it"}
	personStep = epicprogress.Finding{Asks: "the second thing", Answer: epicprogress.CannotBeTold, Says: "a person signs the release", ForAPerson: true}
)

// Each answer is kept with the commit the check read, and only met and taken out
// together write the delivered entry.
func TestEachAnswerIsKeptAndOnlyMetOrTakenOutDelivers(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		findings  []epicprogress.Finding
		found     string
		delivered bool
	}{
		"met":                   {[]epicprogress.Finding{met, {Asks: "again", Answer: epicprogress.Met, Says: "the test"}}, epicprogress.FoundAllMet, true},
		"met and taken out":     {[]epicprogress.Finding{met, takenOut}, epicprogress.FoundAllMet, true},
		"not met":               {[]epicprogress.Finding{met, notMet, cannotTell}, epicprogress.FoundNotMet, false},
		"cannot be told":        {[]epicprogress.Finding{met, personStep, cannotTell}, epicprogress.FoundCannotTell, false},
		"a step for a person":   {[]epicprogress.Finding{takenOut, personStep}, epicprogress.FoundPersonsStep, false},
		"only cannot be told":   {[]epicprogress.Finding{cannotTell}, epicprogress.FoundCannotTell, false},
		"taken out and not met": {[]epicprogress.Finding{takenOut, notMet}, epicprogress.FoundNotMet, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			c := checkerAt(t, root, answering(test.findings...))
			check, decision, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root))
			must(t, err)
			if !decision.MayStart() || c.sent != 1 || c.looked != 0 {
				t.Fatalf("decision %+v, sent %d, looked up %d", decision, c.sent, c.looked)
			}
			entry := entryOf(t, root, naming)
			if len(entry.Checks) != 1 || entry.Checks[0].Commit != commit || entry.Checks[0].Found != test.found || len(entry.Checks[0].Findings) != len(test.findings) || check.Found != test.found {
				t.Fatalf("kept %+v, want one check of %s that found %q", entry.Checks, commit, test.found)
			}
			if got := len(entry.Deliveries) == 1; got != test.delivered || len(entry.Deliveries) > 1 {
				t.Fatalf("deliveries %+v, want delivered %t", entry.Deliveries, test.delivered)
			}
			if test.delivered {
				delivery := entry.Deliveries[0]
				if !delivery.At.Equal(entry.Checks[0].At) || !strings.Contains(delivery.Evidence, "check-1") || !strings.Contains(delivery.Evidence, commit) {
					t.Fatalf("the delivery %+v does not say when and on what evidence", delivery)
				}
			}
			// Made again under the same identifier, it is answered from what was kept.
			if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil || c.sent != 1 || len(entryOf(t, root, naming).Checks) != 1 {
				t.Fatalf("made again: %v, sent %d", err, c.sent)
			}
		})
	}
}

// An answer that is not whole, and taken out naming no removal in the operator's
// record, are refused, and nothing is kept of the check.
func TestAnAnswerOfTakenOutThatNamesNoRemovalIsRefused(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		finding epicprogress.Finding
		says    string
	}{
		"a member":            {epicprogress.Finding{Asks: "the first thing", Answer: epicprogress.TakenOut, Removal: member}, "holds no removal of " + member},
		"an item never in it": {epicprogress.Finding{Asks: "the first thing", Answer: epicprogress.TakenOut, Removal: "yoyodyne-other"}, "holds no removal of yoyodyne-other"},
		"no item":             {epicprogress.Finding{Asks: "the first thing", Answer: epicprogress.TakenOut}, "is not met, taken out"},
		"met saying nothing":  {epicprogress.Finding{Asks: "the first thing", Answer: epicprogress.Met}, "is not met, taken out"},
		"no answer":           {epicprogress.Finding{Asks: "the first thing", Says: "looked"}, "is not met, taken out"},
		"nothing asked":       {epicprogress.Finding{Answer: epicprogress.Met, Says: "looked"}, "is not met, taken out"},
		"a person's step met": {epicprogress.Finding{Asks: "the first thing", Answer: epicprogress.Met, Says: "looked", ForAPerson: true}, "is not met, taken out"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			_, _, err := checkerAt(t, root, answering(met, test.finding)).Check(context.Background(), naming, "check-1", givenAt(t, root))
			if err == nil || !strings.Contains(err.Error(), test.says) {
				t.Fatalf("error %v, want one saying %q", err, test.says)
			}
			entry := entryOf(t, root, naming)
			if len(entry.Checks)+len(entry.Deliveries) != 0 {
				t.Fatalf("kept %+v", entry)
			}
			refusedAndWaiting(t, err, entry, test.says)
		})
	}
	root := t.TempDir()
	naming := named(t, root)
	_, _, err := checkerAt(t, root, answering()).Check(context.Background(), naming, "check-1", givenAt(t, root))
	if err == nil || !strings.Contains(err.Error(), "no answer for any thing") {
		t.Fatalf("a check with no answer: %v", err)
	}
	refusedAndWaiting(t, err, entryOf(t, root, naming), "no answer for any thing")
}

// refusedAndWaiting is a refused answer kept as the call's result, with why, so
// the check waits for the report about it and is neither under way nor owed
// afresh under a new identifier.
func refusedAndWaiting(t *testing.T, err error, entry epicprogress.Entry, says string) {
	t.Helper()
	if !errors.Is(err, epicprogress.ErrAnswerRefused) {
		t.Fatalf("error %v is not a refused answer", err)
	}
	waiting, found := entry.CheckWaiting()
	why, refused := waiting.Result.Refusal()
	if !found || waiting.ID != "check-1" || !refused || !strings.Contains(why, says) {
		t.Fatalf("the refusal is not kept as the call's result: %+v", entry.Reservations)
	}
	if _, underway := entry.CheckUnderway(); underway {
		t.Fatal("a refused check is shown as under way, so it would be made again")
	}
	if waiting.UnknownReportFor() != domain.RoleDevelopmentManager {
		t.Fatalf("the report about it is for %s", waiting.UnknownReportFor())
	}
}

// An answer of taken out may give the identifier of the item alone, or begin with
// it and go on with its title, as the check of the design document upkeep epic
// (yoyodyne-ihd7) did; the identifier alone is kept. An identifier that only
// begins like the removed one names another item, and is refused.
func TestAnAnswerOfTakenOutMayNameTheItemWithItsTitle(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		removal string
		kept    bool
	}{
		"the identifier alone":         {removed, true},
		"the identifier and its title": {removed + ", The second thing ...", true},
		"after a colon":                {" " + removed + ": the second thing", true},
		"ending a sentence":            {removed + ".", true},
		"a longer identifier":          {removed + "0, The second thing", false},
		"a member and its title":       {member + ", the first thing", false},
		"the title alone":              {"The second thing", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			finding := epicprogress.Finding{Asks: "the second thing", Answer: epicprogress.TakenOut, Removal: test.removal}
			_, _, err := checkerAt(t, root, answering(met, finding)).Check(context.Background(), naming, "check-1", givenAt(t, root))
			entry := entryOf(t, root, naming)
			if !test.kept {
				if len(entry.Checks) != 0 {
					t.Fatalf("kept %+v", entry.Checks)
				}
				refusedAndWaiting(t, err, entry, "the answer to")
				return
			}
			must(t, err)
			if len(entry.Checks) != 1 || entry.Checks[0].Findings[1].Removal != removed || len(entry.Deliveries) != 1 {
				t.Fatalf("kept %+v, deliveries %+v, want the removal kept as %s and the epic delivered", entry.Checks, entry.Deliveries, removed)
			}
			if _, waiting := entry.CheckWaiting(); waiting {
				t.Fatal("a kept check is shown as waiting")
			}
		})
	}
}

// A refused answer sends nothing more for the check until the report about it is
// handled; then the check is made once more under the same identifier, and an
// answer that can be kept is kept.
func TestARefusedCheckIsMadeOnceMoreOnlyAfterItsReportIsHandled(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c := checkerAt(t, root, answering(met, epicprogress.Finding{Asks: "the second thing", Answer: epicprogress.TakenOut, Removal: "yoyodyne-other"}))
	if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); !errors.Is(err, epicprogress.ErrAnswerRefused) {
		t.Fatalf("the first answer: %v", err)
	}
	if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); !errors.Is(err, epicprogress.ErrResultUnknown) || c.sent != 1 {
		t.Fatalf("asked again before the report is handled: %v, sent %d", err, c.sent)
	}
	store, err := epicprogress.Open(root, product)
	must(t, err)
	must(t, store.UnknownReported(naming, "check-1", "report-refused"))
	must(t, store.UnknownHandled(naming, "check-1", "report-refused"))
	c.Judge = func(context.Context, Request) (string, error) {
		c.sent++
		return answering(met, takenOut), nil
	}
	if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil || c.sent != 2 {
		t.Fatalf("after the report is handled: %v, sent %d", err, c.sent)
	}
	entry := entryOf(t, root, naming)
	reserved, _ := entry.Reservation("check-1")
	if len(entry.Checks) != 1 || len(entry.Deliveries) != 1 || len(reserved.Unknowns) != 1 {
		t.Fatalf("kept %+v, reservation %+v", entry.Checks, reserved)
	}
	if _, refused := reserved.Unknowns[0].Refusal(); !refused {
		t.Fatalf("the earlier refusal is not kept: %+v", reserved.Unknowns)
	}
}

// An answer given by a session that did some of the epic's work is refused and
// kept as refused, so the check is not made again on its own.
func TestAnAnswerFromASessionThatWorkedIsKeptAsRefused(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	encoded, err := json.Marshal(recorded{Findings: []epicprogress.Finding{met, takenOut}, Session: "session-reviewer"})
	must(t, err)
	_, _, err = checkerAt(t, root, string(encoded)).Check(context.Background(), naming, "check-1", givenAt(t, root))
	refusedAndWaiting(t, err, entryOf(t, root, naming), "did none of the epic's work")
}

func progressFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(home.ProductDirectory(root, product), "*"))
	must(t, err)
	files := map[string]string{}
	for _, path := range found {
		if strings.HasSuffix(path, ".lock") {
			continue
		}
		content, err := os.ReadFile(path)
		must(t, err)
		files[filepath.Base(path)] = string(content)
	}
	return files
}

// The check may start for a naming that has not ended and whose progress can be
// read. For an ended naming it may not, and where the progress cannot be read the
// decision could not tell; in both no call is made and nothing is kept, whether
// epic mode is on or off.
func TestTheCheckStartsOnlyForAnOpenNamingWhoseProgressCanBeRead(t *testing.T) {
	t.Parallel()
	ended := func(t *testing.T, root string, naming epicprogress.Naming) {
		_, err := operatorAt(t, root).End(epic, "", namedAt.Add(time.Hour))
		must(t, err)
	}
	unreadable := func(t *testing.T, root string, naming epicprogress.Naming) {
		store, err := epicprogress.Open(root, product)
		must(t, err)
		must(t, store.Begin(naming))
		must(t, os.Remove(filepath.Join(home.ProductDirectory(root, product), "epic-progress.json")))
	}
	for name, test := range map[string]struct {
		setUp func(*testing.T, string, epicprogress.Naming)
		on    maystart.Answer
	}{
		"ended":      {ended, maystart.MayNot},
		"unreadable": {unreadable, maystart.CouldNotTell},
	} {
		for _, mode := range []string{"on", "off"} {
			t.Run(name+" with epic mode "+mode, func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				naming := named(t, root)
				test.setUp(t, root, naming)
				want := test.on
				if mode == "off" {
					_, err := operatorAt(t, root).TurnOff()
					must(t, err)
					want = maystart.May // the second rule answers first
				}
				before := progressFiles(t, root)
				c := checkerAt(t, root, answering(met))
				_, decision, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root))
				if decision.Answer != want || c.sent+c.looked != 0 || (err == nil) != (mode == "on") {
					t.Fatalf("decision %+v, error %v, sent %d, looked up %d", decision, err, c.sent, c.looked)
				}
				after := progressFiles(t, root)
				if len(after) != len(before) {
					t.Fatalf("files %v, were %v", after, before)
				}
				for file, content := range before {
					if after[file] != content {
						t.Errorf("%s changed", file)
					}
				}
			})
		}
	}
	root := t.TempDir()
	naming := named(t, root)
	c := checkerAt(t, root, answering(met))
	if _, decision, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil || !decision.MayStart() || c.sent != 1 {
		t.Fatalf("an open naming: %+v, %v, sent %d", decision, err, c.sent)
	}
}

// TestStoppedChecker is the process that a test stops in the middle of a call:
// the call is reserved, and the process ends before any answer is kept.
func TestStoppedChecker(t *testing.T) {
	root := os.Getenv(stoppedRoot)
	if root == "" {
		t.Skip("run by the test that stops a check partway")
	}
	record, err := epicscope.Read(root, product)
	must(t, err)
	opened, _ := record.Named(epic)
	c := checkerAt(t, root, "")
	c.Judge = func(context.Context, Request) (string, error) {
		os.Exit(3)
		return "", nil
	}
	_, _, _ = c.Check(context.Background(), epicprogress.Of(opened), "check-1", givenAt(t, root))
	t.Fatal("the call returned")
}

// The harness stops between the reservation and the answer. Started again, it
// looks the first call up before it sends anything, and sends nothing where the
// look-up found the answer.
func TestACheckStoppedBetweenItsReservationAndItsAnswerIsLookedUpFirst(t *testing.T) {
	t.Parallel()
	for name, looked := range map[string]epicprogress.Looked{"found": epicprogress.Found, "never sent": epicprogress.NotSent} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			command := exec.Command(os.Args[0], "-test.run=^TestStoppedChecker$")
			command.Env = append(os.Environ(), stoppedRoot+"="+root)
			if output, err := command.CombinedOutput(); err == nil || command.ProcessState.ExitCode() != 3 {
				t.Fatalf("the process was not stopped in the call: %v\n%s", err, output)
			}
			entry := entryOf(t, root, naming)
			if len(entry.Reservations) != 1 || entry.Reservations[0].ID != "check-1" || entry.Reservations[0].Result != nil || len(entry.Checks) != 0 {
				t.Fatalf("after the stop the entry is %+v, want the call reserved and nothing answered", entry)
			}
			c := checkerAt(t, root, answering(met, takenOut))
			var order []string
			c.LookUp = func(id string) (string, epicprogress.Looked, error) {
				order = append(order, "look up "+id)
				if looked == epicprogress.Found {
					return answering(met, takenOut), looked, nil
				}
				return "", looked, nil
			}
			judge := c.Judge
			c.Judge = func(ctx context.Context, request Request) (string, error) {
				order = append(order, "send "+request.ID)
				return judge(ctx, request)
			}
			check, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root))
			must(t, err)
			want := "look up check-1"
			if looked == epicprogress.NotSent {
				want += ", send check-1"
			}
			if got := strings.Join(order, ", "); got != want || !check.Passed() {
				t.Fatalf("started again it did %q and found %q, want %q and all met", got, check.Found, want)
			}
			if entry := entryOf(t, root, naming); len(entry.Checks) != 1 || len(entry.Deliveries) != 1 {
				t.Fatalf("kept %+v", entry)
			}
		})
	}
}

// A check made again after a change handed over was repaired is kept as made
// again, so what it finds missing is not a round of correction.
func TestACheckMadeAgainAfterARepairIsKeptAsMadeAgain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c := checkerAt(t, root, answering(epicprogress.Finding{Asks: "the first thing", Answer: epicprogress.NotMet, Says: "the repair took it out"}))
	given := givenAt(t, root)
	given.HandedOver, given.Again = true, true
	check, _, err := c.Check(context.Background(), naming, "check-again", given)
	must(t, err)
	entry := entryOf(t, root, naming)
	if !check.Again || len(entry.Checks) != 1 || !entry.Checks[0].Again || entry.Rounds(given.Epic) != 0 || entry.Checks[0].Owed == nil {
		t.Fatalf("the check is kept as %+v, %d rounds; want it made again, owing a correction, and no round", entry.Checks, entry.Rounds(given.Epic))
	}
}
