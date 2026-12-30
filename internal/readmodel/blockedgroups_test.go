package readmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// blockedStanding is a standing whose line carries the entries given, with its
// problems and groups derived from them as a reading derives them.
func blockedStanding(entries ...Attention) Standing {
	standing := Standing{ObservedAt: moment, NeedsHuman: entries}
	standing.SetProblems(nil)
	return standing
}

func groupKeys(groups []BlockedGroup) []string {
	keys := make([]string, 0, len(groups))
	for _, group := range groups {
		keys = append(keys, group.Key)
	}
	return keys
}

func groupOf(t *testing.T, groups []BlockedGroup, key string) BlockedGroup {
	t.Helper()
	for _, group := range groups {
		if group.Key == key {
			return group
		}
	}
	t.Fatalf("no group %q among %v", key, groupKeys(groups))
	return BlockedGroup{}
}

func addressedTo(id string, role domain.AgentRole, item string) Attention {
	filed := filedReport(id, report.SeverityWarning, moment.Add(-3*time.Hour))
	filed.For = role
	filed.WorkItemID = item
	return addressedReportAttention(filed)
}

// What waits on the operator is the first group, and each of its entries says
// what he can do: the whole command and what it does, or every answer a
// question takes with the command that gives it and what it causes. An entry
// naming him that offers fewer answers than its question takes is a fault in
// the harness, not his.
func TestTheOperatorsGroupComesFirstAndSaysWhatHeCanDo(t *testing.T) {
	t.Parallel()
	hold := operatorHoldAttention(runstate.OperatorHold{HeldAt: moment.Add(-time.Hour)})
	question := concernAttention(ConcernWait{
		ConcernID: "c4.1", ConversationID: "chat-1", Agent: "product-manager", Role: domain.RoleProductManager,
		Kind: "judgement", Subject: "a billing page", Question: "Should hosted billing be built?", Options: []string{"yes", "no"},
	})
	onlyYes := operatorActionAttention(OperatorAction{
		Key: "report:report-00000000000000000000000000000031", Subject: "the meter readers' fix", ReportID: "report-00000000000000000000000000000031",
		Needs:  "Does the fix for the meter readers belong in the upkeep epic? `yoyo epic add ex-1 ex-2` puts it there.",
		Reason: ownership.OperatorFundamentalIntent, Since: moment.Add(-5 * time.Hour),
	})
	architect := carriedItemAttention("ex-7", domain.ConversationWith(domain.RoleArchitect))
	standing := blockedStanding(hold, question, onlyYes, architect)

	if keys := groupKeys(standing.BlockedGroups); !slices.Equal(keys, []string{BlockedYours, BlockedArchitect, BlockedHarnessFault}) {
		t.Fatalf("groups = %v, want the operator's first, then the architect's, then the harness's faults", keys)
	}
	yours := standing.BlockedGroups[0]
	if yours.Count != 2 || !yours.Counted || yours.Heading() != "Waiting on you: 2" {
		t.Fatalf("the operator's group = %+v, want his two entries counted", yours)
	}
	steps := map[string][]string{}
	for _, entry := range yours.Entries {
		if entry.Step == nil {
			t.Fatalf("entry %s in his group carries no step", entry.Identity)
		}
		steps[entry.Identity] = entry.Step.Lines()
	}
	if got := steps["blocked:"+attentionIdentity(hold)]; len(got) != 1 || got[0] != "Type `yoyo resume`: lifts your hold, so the harness starts work again" {
		t.Errorf("the hold's step = %q", got)
	}
	answers := steps["blocked:"+attentionIdentity(question)]
	if len(answers) != 3 || answers[0] != "It asks: Should hosted billing be built?" ||
		!strings.Contains(answers[1], `To answer "yes", type `+"`yoyo chat --message \"answer c4.1 yes\"`") ||
		!strings.Contains(answers[2], `To answer "no", type `+"`yoyo chat --message \"answer c4.1 no\"`") ||
		!strings.Contains(answers[2], "is told your answer") {
		t.Errorf("the question's step = %q, want both answers, each with its command and what it causes", answers)
	}
	fault := groupOf(t, standing.BlockedGroups, BlockedHarnessFault)
	if fault.Count != 1 || fault.Entries[0].Identity != "blocked:"+attentionIdentity(onlyYes) || fault.Entries[0].NoStep != BlockedNoStepSays || fault.Entries[0].Step != nil {
		t.Errorf("the harness's faults = %+v, want the question offering one answer, saying it offers no step", fault)
	}
	if BlockedCount(standing.BlockedGroups) != 4 {
		t.Errorf("BlockedCount = %d, want every entry counted with epic mode off", BlockedCount(standing.BlockedGroups))
	}

	// Nothing waiting on him is still said, first.
	empty := blockedStanding(architect)
	if keys := groupKeys(empty.BlockedGroups); !slices.Equal(keys, []string{BlockedYours, BlockedArchitect}) || empty.BlockedGroups[0].Heading() != "Nothing waits on you" {
		t.Errorf("groups = %v, heading %q, want his group first saying nothing waits on him", keys, empty.BlockedGroups[0].Heading())
	}
}

// An entry leaves the operator's group on the first reading after his answer
// is recorded: once he lifts his hold, nothing of it is left on the list.
func TestAnEntryLeavesTheOperatorsGroupOnceHisAnswerIsRecorded(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.OperatorHolds = fakeOperatorHolds{held: true, hold: runstate.OperatorHold{HeldAt: moment.Add(-time.Hour)}}
	before := ReadStanding(context.Background(), sources)
	if yours := before.BlockedGroups[0]; yours.Key != BlockedYours || yours.Count != 1 || yours.Entries[0].Step == nil || yours.Entries[0].Step.Command != "yoyo resume" {
		t.Fatalf("before = %+v, want his hold in his group with the command that lifts it", before.BlockedGroups)
	}
	sources.OperatorHolds = fakeOperatorHolds{}
	after := ReadStanding(context.Background(), sources)
	if yours := after.BlockedGroups[0]; yours.Key != BlockedYours || yours.Count != 0 {
		t.Fatalf("after = %+v, want his group empty once the hold is lifted", after.BlockedGroups)
	}
}

// memberRecords answers the start rule as the records would for one open epic,
// yoyodyne-ep, whose members are yoyodyne-ep.1 and yoyodyne-ep.2: every other
// item is outside.
type memberRecords struct{}

func (memberRecords) Named() (epicscope.Record, error)       { return epicscope.Record{}, nil }
func (memberRecords) NotStarted() (maystart.Refusals, error) { return maystart.Refusals{}, nil }
func (memberRecords) Progress(epicscope.Record) (epicprogress.View, string, error) {
	return epicprogress.View{}, "", nil
}
func (memberRecords) MayStart(start maystart.Start) maystart.Decision {
	inside := false
	for _, item := range []string{"yoyodyne-ep", "yoyodyne-ep.1", "yoyodyne-ep.2"} {
		if reflect.DeepEqual(start, maystart.Run(maystart.ContinueRun, item)) {
			inside = true
		}
	}
	return maystart.Decision{Outside: !inside}
}

// wokenScope is epic mode on with the working epic yoyodyne-ep open, as a
// reading builds its scope: the start rule says what is outside, and the list of
// epic events, worked out from the waits and reports given, says which role's
// pass starts for what. The grouping is handed that list, never a copy of it.
func wokenScope(t *testing.T, waits []EpicWait, reports []report.Report) EpicScope {
	t.Helper()
	record, view := wakeRecords(t)
	epics := wakeEpics(waits, true)
	epics.Mode = epicscope.ModeEpic
	epics.record, epics.view, epics.read = record, view, true
	return epicScopeOf(epics, memberRecords{}, reports, nil)
}

// A report not yet handled is never blocked work, whether epic mode is on or
// off: it is in its own list, with its own count, and the Blocked count and the
// summary's What is blocked leave it out. While epic mode is on, a report is
// under its role only where the list of epic events starts a pass for it, which
// a critical report always does; every other report is in the list's group
// outside the open epics, last and uncounted. With epic mode off every report is
// under its role and counted.
func TestReportsNotYetHandledAreListedApartAndNeverCountedAsBlocked(t *testing.T) {
	t.Parallel()
	member := addressedTo("report-00000000000000000000000000000051", domain.RoleDevelopmentManager, "yoyodyne-ep.1")
	noItem := addressedTo("report-00000000000000000000000000000052", domain.RoleDevelopmentManager, "")
	outsideWork := addressedTo("report-00000000000000000000000000000053", domain.RoleArchitect, "yoyodyne-out")
	criticalFiled := filedReport("report-00000000000000000000000000000054", report.SeverityCritical, moment.Add(-time.Hour))
	criticalFiled.For = domain.RoleDevelopmentManager
	critical := addressedReportAttention(criticalFiled)
	pile := reportsAttention(report.Pile{Collected: 9, Unhandled: 9, Oldest: moment.Add(-200 * time.Hour), Worst: report.SeverityWarning})
	standing := blockedStanding(member, noItem, outsideWork, critical, pile)
	var filed []report.Report
	for _, entry := range []Attention{member, noItem, outsideWork, critical} {
		filed = append(filed, *entry.Report)
	}
	scope := wokenScope(t, nil, filed)
	identity := func(entry Attention) string { return "blocked:" + attentionIdentity(entry) }

	for name, groups := range map[string][]BlockedGroup{"off": standing.BlockedGroups, "on": GroupBlocked(standing.Problems, scope)} {
		if BlockedCount(groups) != 0 {
			t.Errorf("with epic mode %s the Blocked count is %d, want no report counted as blocked", name, BlockedCount(groups))
		}
		if keys := groupKeys(groups); !slices.Equal(keys, []string{BlockedYours}) {
			t.Errorf("with epic mode %s the Blocked list's groups are %v, want only the operator's", name, keys)
		}
	}

	off := standing.ReportGroups
	if keys := groupKeys(off); !slices.Equal(keys, []string{BlockedProductManager, BlockedArchitect, BlockedDevelopmentManager}) {
		t.Fatalf("with epic mode off the reports' groups are %v, want each role's, the Lead Product Manager's first", keys)
	}
	if ReportsCount(off) != 5 || groupOf(t, off, BlockedProductManager).Name != "For the Lead Product Manager" {
		t.Errorf("with epic mode off = %+v, want all 5 counted, each under its role", off)
	}
	dm := groupOf(t, off, BlockedDevelopmentManager)
	if dm.Count != 3 || dm.Entries[0].Identity != identity(critical) || !dm.Entries[0].Critical {
		t.Errorf("the development manager's reports = %+v, want 3, the critical one first and marked", dm)
	}

	on := GroupReports(standing.Problems, scope)
	if keys := groupKeys(on); !slices.Equal(keys, []string{BlockedDevelopmentManager, BlockedOutside}) {
		t.Fatalf("with epic mode on the reports' groups are %v, want the development manager's, then outside", keys)
	}
	dm = groupOf(t, on, BlockedDevelopmentManager)
	if dm.Count != 2 || dm.Entries[0].Identity != identity(critical) || dm.Entries[1].Identity != identity(member) || !dm.Counted {
		t.Errorf("the development manager's reports with epic mode on = %+v, want the critical one and the one naming a member", dm)
	}
	outside := groupOf(t, on, BlockedOutside)
	if outside.Counted || outside.Count != 3 || outside.Says != ReportsOutsideSays || ReportsCount(on) != 2 {
		t.Errorf("outside = %+v, count %d, want the report naming no item, the one about outside work and the pile, uncounted", outside, ReportsCount(on))
	}
	for _, entry := range outside.Entries {
		if entry.Identity != identity(noItem) && entry.Identity != identity(outsideWork) && entry.Identity != identity(pile) {
			t.Errorf("outside carries %s", entry.Identity)
		}
	}

	// The summary's What is blocked says no report, and the needs-a-human
	// line counts the ones outside under nobody.
	standing.BlockedGroups, standing.ReportGroups = GroupBlocked(standing.Problems, scope), on
	standing.MarkOutsideEpics()
	blocked, _ := summarizeWaiting(SummaryInputs{Standing: &standing}, moment, summaryNames{})
	if len(blocked.Entries) != 0 {
		t.Errorf("the summary's Blocked = %+v, want no report in it", blocked.Entries)
	}
	if line := standing.renderNeedsHuman(); !strings.Contains(line, "Reports outside the open epics (3), not counted as waiting on anybody: "+ReportsOutsideSays) {
		t.Errorf("the needs-a-human line does not count the reports outside apart:\n%s", line)
	}
}

// While epic mode is on, an entry of the Blocked list is under a role only
// where the list of epic events starts that role's pass for it. Every other
// entry naming no member of an open epic is in the group outside the open
// epics, last and uncounted; one inside an open epic that its role will not be
// woken for is a fault in the harness, saying so. What waits on the operator
// stays his, and an open epic is never an entry of its own. With epic mode off
// the grouping is as before: every entry under the role its owner names, and
// counted.
func TestWhileEpicModeIsOnAnEntryIsUnderARoleOnlyWhenThatRoleWillBeWoken(t *testing.T) {
	t.Parallel()
	woken := carriedItemAttention("yoyodyne-ep.1", domain.ConversationWith(domain.RoleArchitect))
	notWoken := carriedItemAttention("yoyodyne-ep.2", domain.ConversationWith(domain.RoleDevelopmentManager))
	outsideItem := carriedItemAttention("yoyodyne-out", domain.ConversationWith(domain.RoleArchitect))
	noItem := heldWorkAttention(HeldAwaitingDecision, 2)
	epic := carriedItemAttention("yoyodyne-ep", domain.ConversationWith(domain.RoleProductManager))
	gate := humanGateAttention("yoyodyne-out-2", HumanGateWait{Gate: "signed-off", Statement: "sign the release"})
	standing := blockedStanding(woken, notWoken, outsideItem, noItem, epic, gate)
	scope := wokenScope(t, []EpicWait{{WorkItemID: "yoyodyne-ep.1", Owner: MoverArchitect, Says: "a design owed"}}, nil)
	identity := func(entry Attention) string { return "blocked:" + attentionIdentity(entry) }

	on := GroupBlocked(standing.Problems, scope)
	if keys := groupKeys(on); !slices.Equal(keys, []string{BlockedYours, BlockedArchitect, BlockedHarnessFault, BlockedOutside}) {
		t.Fatalf("groups = %v, want his, the architect's, the harness's faults, then outside", keys)
	}
	if yours := on[0]; yours.Count != 1 || yours.Entries[0].Identity != identity(gate) {
		t.Errorf("the operator's group = %+v, want his step on outside work kept in it", yours)
	}
	if architect := groupOf(t, on, BlockedArchitect); architect.Count != 1 || architect.Entries[0].Identity != identity(woken) {
		t.Errorf("the architect's group = %+v, want only the entry the architect is woken for", architect)
	}
	fault := groupOf(t, on, BlockedHarnessFault)
	want := "This waits on the development manager, but nothing will start the development manager's pass for it; the harness has to be fixed"
	if fault.Count != 1 || fault.Entries[0].Identity != identity(notWoken) || fault.Entries[0].NotWoken != want || !fault.Counted {
		t.Errorf("the harness's faults = %+v, want the member nothing wakes the development manager for, saying %q", fault, want)
	}
	outside := groupOf(t, on, BlockedOutside)
	if outside.Counted || outside.Count != 2 || outside.Says != BlockedOutsideSays {
		t.Errorf("outside = %+v, want the outside item and the entry naming no item, uncounted", outside)
	}
	for _, entry := range outside.Entries {
		if entry.Identity != identity(outsideItem) && entry.Identity != identity(noItem) {
			t.Errorf("outside carries %s", entry.Identity)
		}
	}
	for _, group := range on {
		for _, entry := range group.Entries {
			if entry.Identity == identity(epic) {
				t.Errorf("the open epic is an entry of its own, in %s", group.Key)
			}
		}
	}
	if BlockedCount(on) != 3 {
		t.Errorf("BlockedCount = %d with epic mode on, want the 3 entries that are not outside", BlockedCount(on))
	}

	off := standing.BlockedGroups
	if keys := groupKeys(off); !slices.Equal(keys, []string{BlockedYours, BlockedProductManager, BlockedArchitect, BlockedDevelopmentManager}) {
		t.Errorf("groups with epic mode off = %v, want each entry under the role its owner names", keys)
	}
	if BlockedCount(off) != 6 {
		t.Errorf("BlockedCount = %d with epic mode off, want all 6 counted", BlockedCount(off))
	}

	// A program manager is woken for nothing while epic mode is on: its entry is
	// the Lead Product Manager's where she is woken for it.
	pmScope := wokenScope(t, []EpicWait{{WorkItemID: "yoyodyne-ep.1", Owner: MoverProductManager, Says: "a decision owed"}}, nil)
	pm := Attention{Kind: AttentionCarriedItem, ID: "yoyodyne-ep.1", WorkItemID: "yoyodyne-ep.1", Mover: MoverProgramManager}
	grouped := GroupBlocked([]Problem{{Kind: ProblemBlocked, Identity: "blocked:pm", Entry: pm}}, pmScope)
	if lead := groupOf(t, grouped, BlockedProductManager); lead.Count != 1 || lead.Name != "Waiting on the Lead Product Manager" {
		t.Errorf("a program manager's entry the Lead Product Manager is woken for = %+v", grouped)
	}

	// The summary's What is blocked leaves out what is outside, as the count does.
	standing.BlockedGroups = on
	standing.MarkOutsideEpics()
	blocked, _ := summarizeWaiting(SummaryInputs{Standing: &standing}, moment, summaryNames{})
	for _, entry := range blocked.Entries {
		if strings.Contains(strings.Join(append([]string{entry.Says}, entry.Detail...), " "), "yoyodyne-out") {
			t.Errorf("the summary's Blocked says %q, which is outside the open epics", entry.Says)
		}
	}
}

// Each entry of the Blocked list's group for faults in the harness is one
// problem of kind broken on the list of what is broken, carrying the sentence
// its Blocked entry shows: work inside an open epic whose role nothing will
// wake, and an entry naming the operator with no step. The broken problem
// leaves on the first grouping after its entry leaves that group, is never
// listed twice by grouping again, and with epic mode off nothing outside the
// epics is counted as broken for want of a pass.
func TestEachHarnessFaultEntryIsABrokenProblem(t *testing.T) {
	t.Parallel()
	notWoken := carriedItemAttention("yoyodyne-ep.2", domain.ConversationWith(domain.RoleDevelopmentManager))
	woken := carriedItemAttention("yoyodyne-ep.1", domain.ConversationWith(domain.RoleArchitect))
	outsideItem := carriedItemAttention("yoyodyne-out", domain.ConversationWith(domain.RoleArchitect))
	noStep := operatorActionAttention(OperatorAction{
		Key: "report:report-00000000000000000000000000000061", Subject: "the meter readers' fix", ReportID: "report-00000000000000000000000000000061",
		Needs:  "Does the fix for the meter readers belong in the upkeep epic? `yoyo epic add yoyodyne-ep yoyodyne-out` puts it there.",
		Reason: ownership.OperatorFundamentalIntent, Since: moment.Add(-5 * time.Hour),
	})
	noStep.WorkItemID = "yoyodyne-out"
	brokenOf := func(standing Standing) map[string]Problem {
		broken := map[string]Problem{}
		for _, problem := range standing.Problems {
			if problem.Kind == ProblemBroken {
				broken[problem.Entry.WorkItemID+"/"+string(problem.Entry.Kind)] = problem
			}
		}
		return broken
	}
	key := func(entry Attention) string { return entry.WorkItemID + "/" + string(entry.Kind) }

	// Epic mode off: only the entry naming the operator with no step is broken.
	standing := blockedStanding(notWoken, woken, outsideItem, noStep)
	off := brokenOf(standing)
	if len(off) != 1 || off[key(noStep)].NoStep != BlockedNoStepSays {
		t.Fatalf("broken with epic mode off = %+v, want only the entry with no step", off)
	}

	// Epic mode on, the architect woken for yoyodyne-ep.1 and nobody for
	// yoyodyne-ep.2.
	scope := wokenScope(t, []EpicWait{{WorkItemID: "yoyodyne-ep.1", Owner: MoverArchitect, Says: "a design owed"}}, nil)
	standing.GroupUnderEpics(scope)
	on := brokenOf(standing)
	if len(on) != 2 {
		t.Fatalf("broken with epic mode on = %+v, want the member nobody wakes for and the entry with no step", on)
	}
	problem := on[key(notWoken)]
	fault := groupOf(t, standing.BlockedGroups, BlockedHarnessFault)
	var shown string
	for _, entry := range fault.Entries {
		if entry.Identity == "blocked:"+attentionIdentity(notWoken) {
			shown = entry.NotWoken
		}
	}
	if shown == "" || problem.NotWoken != shown || problem.Identity != "broken:"+attentionIdentity(notWoken) || problem.Entry.Mover != MoverDevelopmentManager {
		t.Errorf("the broken problem = %+v, want it carrying the sentence its Blocked entry shows, %q", problem, shown)
	}
	if on[key(noStep)].NoStep != BlockedNoStepSays {
		t.Errorf("the entry with no step = %+v, want it still broken with epic mode on", on[key(noStep)])
	}
	if _, found := on[key(outsideItem)]; found {
		t.Errorf("work outside the open epics is broken: %+v", on[key(outsideItem)])
	}
	if BlockedCount(standing.BlockedGroups) != 3 {
		t.Errorf("BlockedCount = %d, want the architect's, and the two faults; the broken problems add nothing to it", BlockedCount(standing.BlockedGroups))
	}
	for index := 1; index < len(standing.Problems); index++ {
		if standing.Problems[index].Kind == ProblemBroken && standing.Problems[index-1].Kind != ProblemBroken {
			t.Fatalf("problems are not in their order, broken first: %+v", standing.Problems)
		}
	}
	encoded, err := json.Marshal(problem)
	if err != nil || !strings.Contains(string(encoded), `"not_woken":"`+shown+`"`) {
		t.Errorf("the problem as the page and yoyo status --json read it = %s (%v), want its sentence", encoded, err)
	}

	// Grouping again under the same scope lists it once.
	standing.GroupUnderEpics(scope)
	if again := brokenOf(standing); len(again) != 2 {
		t.Errorf("broken after grouping again = %+v, want the same two", again)
	}

	// Once the development manager is woken for it, it leaves the group, and
	// the broken problem leaves with it.
	standing.GroupUnderEpics(wokenScope(t, []EpicWait{
		{WorkItemID: "yoyodyne-ep.1", Owner: MoverArchitect, Says: "a design owed"},
		{WorkItemID: "yoyodyne-ep.2", Owner: MoverDevelopmentManager, Says: "a stop to decide"},
	}, nil))
	if after := brokenOf(standing); len(after) != 1 || after[key(noStep)].NoStep == "" {
		t.Errorf("broken once the development manager is woken = %+v, want only the entry with no step", after)
	}

	// Turning epic mode off leaves no broken problem for want of a pass.
	standing.GroupUnderEpics(scope)
	standing.GroupUnderEpics(EpicScope{})
	if after := brokenOf(standing); len(after) != 1 {
		t.Errorf("broken with epic mode off again = %+v, want only the entry with no step", after)
	}
}

// pacedRecords are memberRecords that also answer the harness's record of
// pacing the epic events, as the state root's epicRecords do.
type pacedRecords struct {
	memberRecords
	kept []epicwake.Kept
}

func (p pacedRecords) Paced() ([]epicwake.Kept, error) { return p.kept, nil }

// While epic mode is on, an entry stays under a role only while that role's
// passes for it have not run out. Once the passes of the role an event is owed
// to end without settling it, the event moves up to the Lead Product Manager,
// and once hers do too it is put on status and wakes nobody: the entry whose
// owner names the role whose passes ran out is a fault in the harness, like an
// entry nobody is woken for, and an entry whose role will still be woken, with
// a pass already spent or not, stays under that role.
func TestWhileEpicModeIsOnAnEntryLeavesItsRoleOnceThatRolesPassesForItRunOut(t *testing.T) {
	t.Parallel()
	stillWoken := carriedItemAttention("yoyodyne-ep.1", domain.ConversationWith(domain.RoleArchitect))
	ranOut := carriedItemAttention("yoyodyne-ep.2", domain.ConversationWith(domain.RoleDevelopmentManager))
	standing := blockedStanding(stillWoken, ranOut)
	waits := []EpicWait{
		{WorkItemID: "yoyodyne-ep.1", Owner: MoverArchitect, Says: "a design owed"},
		{WorkItemID: "yoyodyne-ep.2", Owner: MoverDevelopmentManager, Says: "a stop to decide"},
	}
	identity := func(entry Attention) string { return "blocked:" + attentionIdentity(entry) }

	// The scope a reading builds, with the pacing record the state root holds.
	scopeWith := func(pace func(event epicwake.Event) epicwake.Kept) EpicScope {
		t.Helper()
		record, view := wakeRecords(t)
		epics := wakeEpics(waits, true)
		epics.Mode = epicscope.ModeEpic
		epics.record, epics.view, epics.read = record, view, true
		var kept []epicwake.Kept
		for _, event := range epicScopeOf(epics, memberRecords{}, nil, nil).Events {
			kept = append(kept, pace(event))
		}
		if !slices.ContainsFunc(kept, func(event epicwake.Kept) bool { return slices.Contains(event.Items, "yoyodyne-ep.2") }) {
			t.Fatalf("the list of epic events = %+v, want one about yoyodyne-ep.2", kept)
		}
		return epicScopeOf(epics, pacedRecords{kept: kept}, nil, nil)
	}
	aboutRanOut := func(event epicwake.Event) bool { return slices.Contains(event.Items, "yoyodyne-ep.2") }
	spent := moment.Add(-2 * time.Hour)
	movedUp := scopeWith(func(event epicwake.Event) epicwake.Kept {
		kept := epicwake.Kept{Event: event, Seen: spent, Woken: []time.Time{spent}}
		if aboutRanOut(event) {
			kept.From, kept.Role, kept.Woken = event.Role, domain.RoleProductManager, nil
		}
		return kept
	})
	raised := scopeWith(func(event epicwake.Event) epicwake.Kept {
		kept := epicwake.Kept{Event: event, Seen: spent}
		if aboutRanOut(event) {
			kept.From, kept.Role, kept.Raised = event.Role, domain.RoleProductManager, &spent
		}
		return kept
	})

	for name, scope := range map[string]EpicScope{"moved up to the Lead Product Manager": movedUp, "put on status": raised} {
		on := GroupBlocked(standing.Problems, scope)
		if keys := groupKeys(on); !slices.Equal(keys, []string{BlockedYours, BlockedArchitect, BlockedHarnessFault}) {
			t.Fatalf("%s: groups = %v, want his, the architect's, then the harness's faults", name, keys)
		}
		if architect := groupOf(t, on, BlockedArchitect); architect.Count != 1 || architect.Entries[0].Identity != identity(stillWoken) {
			t.Errorf("%s: the architect's group = %+v, want the member the architect will still be woken for", name, architect)
		}
		fault := groupOf(t, on, BlockedHarnessFault)
		if fault.Count != 1 || fault.Entries[0].Identity != identity(ranOut) || fault.Entries[0].NotWoken != NotWokenSays(MoverDevelopmentManager) {
			t.Errorf("%s: the harness's faults = %+v, want the member whose development manager's passes ran out", name, fault)
		}
		if BlockedCount(on) != 2 {
			t.Errorf("%s: BlockedCount = %d, want both entries counted", name, BlockedCount(on))
		}
	}

	// Moved up, the event wakes the Lead Product Manager; put on status, nobody.
	if !movedUp.Wakes(MoverProductManager, "yoyodyne-ep.2", "") {
		t.Error("an event that moved up to the Lead Product Manager does not wake her")
	}
	for _, role := range []Mover{MoverProductManager, MoverDevelopmentManager} {
		if raised.Wakes(role, "yoyodyne-ep.2", "") {
			t.Errorf("an event put on status wakes the %s", role)
		}
	}
}

// A document kept waiting for the epics wakes its writer about the document,
// not about the members its event lists for the pass to read.
func TestAHeldDocumentsEventWakesNoRoleForAnEntry(t *testing.T) {
	t.Parallel()
	scope := EpicScope{On: true, Events: []epicwake.Event{{Key: epicwake.HeldDocumentEvent + "d:1", Role: domain.RoleArchitect, Items: []string{"yoyodyne-ep.1"}}}}
	if scope.Wakes(MoverArchitect, "yoyodyne-ep.1", "") {
		t.Error("a held document's event woke the architect for a member it only lists")
	}
	if !(EpicScope{}).Wakes(MoverArchitect, "yoyodyne-ep.1", "") {
		t.Error("with epic mode off a role is not woken for its own entry")
	}
}

// `yoyo status` prints one line for each group with its name and count, every
// entry of the operator's group with its step, the outside group's sentence on
// its line, and the other groups' entries only with --blocked; and its words
// pass the project's word check.
func TestStatusPrintsTheGroupsAndTheOperatorsStepsInPlainWords(t *testing.T) {
	t.Parallel()
	hold := operatorHoldAttention(runstate.OperatorHold{HeldAt: moment.Add(-time.Hour)})
	outsideItem := carriedItemAttention("ex-out", domain.ConversationWith(domain.RoleArchitect))
	insideItem := carriedItemAttention("ex-in", domain.ConversationWith(domain.RoleArchitect))
	critical := filedReport("report-00000000000000000000000000000061", report.SeverityCritical, moment.Add(-time.Hour))
	critical.For = domain.RoleDevelopmentManager
	note := addressedTo("report-00000000000000000000000000000062", domain.RoleDevelopmentManager, "")
	standing := blockedStanding(hold, outsideItem, insideItem, addressedReportAttention(critical), note)
	scope := EpicScope{On: true, Outside: func(item string) bool { return item == "ex-out" },
		Events: []epicwake.Event{{Key: "step:ex", Role: domain.RoleArchitect, Items: []string{"ex-in"}}}}
	standing.BlockedGroups = GroupBlocked(standing.Problems, scope)
	standing.ReportGroups = GroupReports(standing.Problems, scope)

	short := standing.RenderBlocked(false)
	for _, want := range []string{
		"Blocked (2, not counting 1 outside the open epics):\n",
		"  >> Waiting on you: 1 <<\n",
		"      Type `yoyo resume`: lifts your hold, so the harness starts work again\n",
		"  Waiting on the architect: 1\n",
		"  Outside the open epics: 1 — " + BlockedOutsideSays + "\n",
		"Reports not yet handled: 1, not counting 1 outside the open epics\n",
		"  For the development manager: 1\n",
		"  Outside the open epics: 1 — " + ReportsOutsideSays + "\n",
	} {
		if !strings.Contains(short, want) {
			t.Errorf("RenderBlocked(false) lacks %q:\n%s", want, short)
		}
	}
	if strings.Contains(short, "ex-in") || strings.Contains(short, "ex-out") {
		t.Errorf("RenderBlocked(false) prints other groups' entries:\n%s", short)
	}
	if strings.Index(short, "Waiting on you") > strings.Index(short, "Waiting on the architect") || strings.Index(short, "Waiting on the architect") > strings.Index(short, "Outside the open epics") {
		t.Errorf("RenderBlocked(false) prints the groups out of order:\n%s", short)
	}
	if strings.Contains(strings.ToLower(short[strings.Index(short, "Reports not yet handled"):]), "blocked") {
		t.Errorf("RenderBlocked(false) calls a report blocked:\n%s", short)
	}
	all := standing.RenderBlocked(true)
	if !strings.Contains(all, "ex-in") || !strings.Contains(all, "ex-out") || !strings.Contains(all, "    - critical: ") {
		t.Errorf("RenderBlocked(true) does not print every entry, the critical report marked:\n%s", all)
	}
	words := ReadTextTerms("../..")
	for _, rendered := range []string{all, BlockedNoStepSays, blockedHarnessFaultSay, blockedOtherWorkSays, ReportsOutsideSays, NotWokenSays(MoverArchitect)} {
		if flagged := words.Render(rendered); flagged != rendered {
			t.Errorf("the word check flags the Blocked list's wording:\n%s", flagged)
		}
	}
}

// An entry that names the operator but offers fewer answers than its question
// takes is a fault in the harness: it is recorded as a broken problem as well
// as listed in the Blocked list's group for faults, and it is never counted as
// waiting on him. The count of what waits on him in `yoyo status`'s Needs a
// human line, and the summary's Needs your decision, agree with his group.
func TestAnEntryNamingYouWithNoStepIsBrokenAndNotCountedAsYours(t *testing.T) {
	t.Parallel()
	hold := operatorHoldAttention(runstate.OperatorHold{HeldAt: moment.Add(-time.Hour)})
	question := concernAttention(ConcernWait{
		ConcernID: "c4.1", ConversationID: "chat-1", Agent: "product-manager", Role: domain.RoleProductManager,
		Kind: "judgement", Subject: "a billing page", Question: "Should hosted billing be built?", Options: []string{"yes", "no"},
	})
	onlyYes := operatorActionAttention(OperatorAction{
		Key: "report:report-00000000000000000000000000000031", Subject: "the meter readers' fix", ReportID: "report-00000000000000000000000000000031",
		Needs:  "Does the fix for the meter readers belong in the upkeep epic? `yoyo epic add ex-1 ex-2` puts it there.",
		Reason: ownership.OperatorFundamentalIntent, Since: moment.Add(-5 * time.Hour),
	})
	if !onlyYes.NamesYouWithoutStep() || hold.NamesYouWithoutStep() || question.NamesYouWithoutStep() {
		t.Fatalf("NamesYouWithoutStep: question with one command %t, hold %t, question with both answers %t; want only the first",
			onlyYes.NamesYouWithoutStep(), hold.NamesYouWithoutStep(), question.NamesYouWithoutStep())
	}
	standing := blockedStanding(hold, question, onlyYes)

	var broken []Problem
	for _, problem := range standing.Problems {
		if problem.Kind == ProblemBroken {
			broken = append(broken, problem)
		}
	}
	if len(broken) != 1 || broken[0].Entry.ID != onlyYes.ID || broken[0].NoStep != BlockedNoStepSays {
		t.Fatalf("broken problems = %+v, want the question offering one command, saying it offers no step", broken)
	}

	yours := standing.BlockedGroups[0]
	rendered := standing.RenderLines()
	if want := fmt.Sprintf("Needs a human (%d):", yours.Count); yours.Count != 2 || !strings.Contains(rendered, want) {
		t.Errorf("his group counts %d and the Needs a human line reads:\n%s\nwant both to count his 2 steps", yours.Count, rendered)
	}
	if !strings.Contains(rendered, "Waiting on a fault in the harness (1), each naming you without a step you can take:") {
		t.Errorf("the Needs a human line does not say the entry with no step apart:\n%s", rendered)
	}
	blocked, decisions := summarizeWaiting(SummaryInputs{Standing: &standing}, moment, summaryNames{})
	if len(decisions.Entries) != yours.Count {
		t.Errorf("Needs your decision has %d entries, want his group's %d", len(decisions.Entries), yours.Count)
	}
	found := false
	for _, entry := range blocked.Entries {
		found = found || entry.WaitingOn == "a fault in the harness" && entry.Says == "1 thing names you but offers no step you can take"
	}
	if !found {
		t.Errorf("the summary's Blocked = %+v, want the entry with no step waiting on a fault in the harness", blocked.Entries)
	}

	// While epic mode is on, a fault on work outside the open epics is still a
	// fault, tested before the outside group, and counted.
	onlyYes.WorkItemID = "ex-out"
	standing = blockedStanding(onlyYes)
	on := GroupBlocked(standing.Problems, EpicScope{On: true, Outside: func(string) bool { return true }})
	if slices.Contains(groupKeys(on), BlockedOutside) {
		t.Fatalf("groups = %v, want the fault kept out of the outside group", groupKeys(on))
	}
	if fault := groupOf(t, on, BlockedHarnessFault); fault.Count != 1 || !fault.Counted || BlockedCount(on) != 1 {
		t.Errorf("the harness's faults = %+v, counted %d, want the fault counted", fault, BlockedCount(on))
	}
}

// An item held on unfinished work is an entry of the Blocked list's group for
// other work, naming the item it waits on, on the page's data and in `yoyo
// status --blocked`.
func TestEachEntryWaitingOnOtherWorkNamesThatWork(t *testing.T) {
	t.Parallel()
	waiting := workWaitAttention(backlog.Entry{ID: "ex-5", AwaitingWork: "ex-9"})
	standing := Standing{ObservedAt: moment, FactoryProblems: []Attention{waiting}}
	standing.SetProblems(nil)
	other := groupOf(t, standing.BlockedGroups, BlockedOtherWork)
	if other.Count != 1 || other.Entries[0].WaitsOn != "ex-9" {
		t.Fatalf("other work = %+v, want ex-5 naming ex-9", other)
	}
	if what := waiting.What(); !strings.Contains(what, "ex-5 waits on ex-9, which is not finished") {
		t.Errorf("What() = %q, want it to name the work it waits on", what)
	}
	if rendered := standing.RenderBlocked(true); !strings.Contains(rendered, "  Waiting on other work: 1\n") || !strings.Contains(rendered, "ex-5 waits on ex-9") {
		t.Errorf("RenderBlocked(true) does not name what the entry waits on:\n%s", rendered)
	}
}

// While epic mode is on, the needs-a-human line's heads by owner leave out the
// work the Blocked list put outside the open epics, and say its count once,
// beside the group's name and sentence; the summary leaves it out too.
func TestTheNeedsAHumanHeadsLeaveOutWorkOutsideTheOpenEpics(t *testing.T) {
	t.Parallel()
	outsideItem := carriedItemAttention("ex-out", domain.ConversationWith(domain.RoleArchitect))
	insideItem := carriedItemAttention("ex-in", domain.ConversationWith(domain.RoleArchitect))
	standing := blockedStanding(outsideItem, insideItem)
	if rendered := standing.RenderLines(); !strings.Contains(rendered, "Waiting on the architect (2):") || strings.Contains(rendered, blockedOutsideName) {
		t.Fatalf("with epic mode off the line reads:\n%s\nwant both entries under the architect and no outside count", rendered)
	}

	standing.BlockedGroups = GroupBlocked(standing.Problems, EpicScope{On: true, Outside: func(item string) bool { return item == "ex-out" }})
	standing.MarkOutsideEpics()
	rendered := standing.RenderLines()
	if !strings.Contains(rendered, "Waiting on the architect (1):") || strings.Contains(rendered, "ex-out") {
		t.Errorf("the architect's head still counts or names the work outside the epics:\n%s", rendered)
	}
	if want := "Outside the open epics (1), not counted as waiting on anybody: " + BlockedOutsideSays + "\n"; !strings.Contains(rendered, want) {
		t.Errorf("the line lacks %q:\n%s", want, rendered)
	}
	if !strings.Contains(standing.RenderBriefLines(), "Outside the open epics (1)") {
		t.Errorf("the brief rendering drops the outside count:\n%s", standing.RenderBriefLines())
	}
	if !standing.NeedsHuman[0].OutsideEpics || standing.NeedsHuman[1].OutsideEpics {
		t.Errorf("marks = %t, %t, want only the outside entry marked", standing.NeedsHuman[0].OutsideEpics, standing.NeedsHuman[1].OutsideEpics)
	}
	blocked, _ := summarizeWaiting(SummaryInputs{Standing: &standing}, moment, summaryNames{})
	for _, entry := range blocked.Entries {
		if strings.Contains(strings.Join(append([]string{entry.Says}, entry.Detail...), " "), "ex-out") {
			t.Errorf("the summary's Blocked says %q, which is outside the open epics", entry.Says)
		}
	}
}

// The harness's own question about whether a finding that did not join belongs
// in an epic takes yes or no, and offers a command for each with what it
// causes, so it is a step the operator can take and sits in his group: the case
// of the meter readers' fix (yoyodyne-95n3), which `yoyo status` once showed
// with only `yoyo epic add` to type.
func TestAnEpicQuestionOffersBothAnswersInTheOperatorsGroup(t *testing.T) {
	t.Parallel()
	epics := &Epics{Open: []OpenEpic{{WorkItemID: "ex-epic", EpicStanding: EpicStanding{Findings: []EpicFindingQuestion{{
		WorkItemID: "ex-fix", Report: "report-00000000000000000000000000000051", Question: "report-00000000000000000000000000000052",
		Why: "the epic does not ask for it", Add: "yoyo epic add ex-epic ex-fix",
	}}}}}}
	asked := epics.findingAttention()
	if len(asked) != 1 || !asked[0].Mover.IsOperator() {
		t.Fatalf("findingAttention() = %+v, want one entry naming the operator", asked)
	}
	if asked[0].NamesYouWithoutStep() {
		t.Fatalf("the question %q is offered as no step he can take", asked[0].OperatorAction.Needs)
	}
	step, ok := asked[0].OperatorStep()
	want := []StepAnswer{
		{Answer: "yes", Command: "yoyo epic add ex-epic ex-fix", Causes: findingAddCauses},
		{Answer: "no", Command: `yoyo epic remove ex-epic ex-fix --words "<why>"`, Causes: findingKeepOutCauses},
	}
	if !ok || !strings.Contains(step.Question, "Does ex-fix belong in epic ex-epic?") || !slices.Equal(step.Answers, want) {
		t.Fatalf("the step is %+v (%t), want both answers %+v", step, ok, want)
	}
	standing := blockedStanding(asked...)
	if yours := standing.BlockedGroups[0]; yours.Key != BlockedYours || yours.Count != 1 || yours.Entries[0].Step == nil {
		t.Errorf("the operator's group = %+v, want the question in it with its step", yours)
	}
	rendered := standing.RenderBlocked(false)
	for _, line := range []string{"To answer yes, type `yoyo epic add ex-epic ex-fix`: " + findingAddCauses,
		"To answer no, type `yoyo epic remove ex-epic ex-fix --words \"<why>\"`: " + findingKeepOutCauses} {
		if !strings.Contains(rendered, line) {
			t.Errorf("yoyo status lacks %q:\n%s", line, rendered)
		}
	}
}

// The count of work outside the open epics is the Blocked list's group's count
// wherever it is said. The list holds entries the needs-a-human line does not
// carry, such as one waiting on other work, and the line still says the
// group's number rather than counting its own entries.
func TestTheOutsideCountIsTheGroupsCountOnEveryLine(t *testing.T) {
	t.Parallel()
	outsideItem := carriedItemAttention("ex-out", domain.ConversationWith(domain.RoleArchitect))
	held := workWaitAttention(backlog.Entry{ID: "ex-out-2", AwaitingWork: "ex-9"})
	standing := Standing{ObservedAt: moment, NeedsHuman: []Attention{outsideItem}, FactoryProblems: []Attention{held}}
	standing.SetProblems(nil)
	standing.BlockedGroups = GroupBlocked(standing.Problems, EpicScope{On: true, Outside: func(item string) bool { return strings.HasPrefix(item, "ex-out") }})
	standing.MarkOutsideEpics()

	count := OutsideEpicsCount(standing.BlockedGroups)
	if count != 2 {
		t.Fatalf("the outside group counts %d, want both entries", count)
	}
	marked := 0
	for _, entry := range standing.NeedsHuman {
		if entry.OutsideEpics {
			marked++
		}
	}
	if marked == count {
		t.Fatalf("the line carries %d marked entries, as many as the group; the test needs the two to differ", marked)
	}
	head := fmt.Sprintf("Outside the open epics (%d), not counted as waiting on anybody", count)
	if rendered := standing.RenderLines(); !strings.Contains(rendered, head) {
		t.Errorf("the needs-a-human line does not say the group's count %d:\n%s", count, rendered)
	}
	if rendered := standing.RenderBlocked(false); !strings.Contains(rendered, fmt.Sprintf("  Outside the open epics: %d — ", count)) ||
		!strings.Contains(rendered, fmt.Sprintf("not counting %d outside the open epics", count)) {
		t.Errorf("the Blocked list does not say the group's count %d:\n%s", count, rendered)
	}
}

// What `yoyo status` and the dashboard show carries no word-check note, in a
// heading or on a line, even where a title or a role's words use a word the
// register replaced: the note belongs to the role that wrote the word, not to
// the operator reading where the harness stands.
func TestNoWordCheckNoteIsPrintedWhereTheHarnessStands(t *testing.T) {
	t.Parallel()
	const flagged = "the tranche posture changed"
	if words := ReadTextTerms("../.."); words.Render(flagged) == flagged {
		t.Fatal("the register flags neither word, so this test proves nothing")
	}
	sources := quietSources()
	sources.Repository = "../.."
	standing := ReadStanding(context.Background(), sources)
	standing.Paused = flagged
	standing.NeedsHuman = append(standing.NeedsHuman, operatorActionAttention(OperatorAction{
		Key: "report:report-00000000000000000000000000000061", Subject: "a tranche", ReportID: "report-00000000000000000000000000000061",
		Needs: flagged + ": type `yoyo resume`", Reason: ownership.OperatorOwnHold, Since: moment.Add(-time.Hour),
	}), carriedItemAttention("ex-out", domain.ConversationWith(domain.RoleArchitect)))
	standing.SetProblems(nil)
	standing.BlockedGroups = GroupBlocked(standing.Problems, EpicScope{On: true, Outside: func(item string) bool { return item == "ex-out" }})
	standing.MarkOutsideEpics()
	summary := Summarize(SummaryInputs{Standing: &standing, Now: moment})
	for name, rendered := range map[string]string{
		"Render": standing.Render(), "RenderBrief": standing.RenderBrief(), "RenderBlocked": standing.RenderBlocked(true),
		"summary": summary.Render(true),
	} {
		if !strings.Contains(rendered, "tranche") {
			t.Errorf("%s does not print the role's words, so this test proves nothing about it:\n%s", name, rendered)
		}
		if strings.Contains(rendered, "[wording:") {
			t.Errorf("%s carries a word-check note:\n%s", name, rendered)
		}
	}
	for _, entry := range standing.NeedsHuman {
		if strings.Contains(entry.CitedWhat()+entry.CitedWhose(), "[wording:") {
			t.Errorf("the entry the dashboard shows carries a word-check note: %q", entry.CitedWhat())
		}
	}
}

// Only an entry of the operator's names the passages its work item serves, the
// newest line for each.
func TestAnEntryWaitingOnTheOperatorNamesThePassagesItsWorkServes(t *testing.T) {
	t.Parallel()

	const line = "Serves passage: lending p1.1 at revision "
	standing := Standing{
		Problems: []Problem{{Identity: "mine", Entry: Attention{WorkItemID: "ex-1"}}, {Identity: "none", Entry: Attention{WorkItemID: "ex-2"}}, {Identity: "itemless"}, {Identity: "hers", Entry: Attention{WorkItemID: "ex-1"}}},
		BlockedGroups: []BlockedGroup{
			{Key: BlockedYours, Entries: []BlockedEntry{{Identity: "mine"}, {Identity: "none"}, {Identity: "itemless"}}},
			{Key: BlockedProductManager, Entries: []BlockedEntry{{Identity: "hers"}}},
		},
	}
	standing.NameServedPassages([]beads.WorkItem{{ID: "ex-1", Notes: line + "2\n" + line + "3"}, {ID: "ex-2", Notes: "Goal served: doors"}})
	yours := standing.BlockedGroups[0].Entries
	if len(yours[0].Serves) != 1 || yours[0].Serves[0] != (ServedPassage{Document: "lending", Passage: "p1.1", Revision: 3}) ||
		yours[1].Serves != nil || yours[2].Serves != nil || standing.BlockedGroups[1].Entries[0].Serves != nil {
		t.Fatalf("groups = %+v", standing.BlockedGroups)
	}
}

// An entry about one unfinished item is marked as on that item's row, and one
// that only names an item, about a finished one, or of the operator's is not.
// Nothing is marked while the list of items could not be read.
func TestOnlyAnEntryAboutAnUnfinishedItemIsLeftToItsRow(t *testing.T) {
	t.Parallel()
	carried := carriedItemAttention("ex-7", domain.ConversationWith(domain.RoleArchitect))
	finished := carriedItemAttention("ex-8", domain.ConversationWith(domain.RoleArchitect))
	names := resolved(Attention{Kind: AttentionConcern, ID: "c4.1", WorkItemID: "ex-7", Concern: &ConcernWait{ConcernID: "c4.1", Agent: "architect", Role: domain.RoleArchitect}})
	decided := productDecisionAttention(triage.Entry{RunID: "run-7", WorkItemID: "ex-7", ProductDecision: &triage.ProductDecision{}})
	human := resolved(Attention{Kind: AttentionLaneHumanBlock, ID: "ex-7", WorkItemID: "ex-7", LaneHumanBlock: &LaneHumanBlock{}})
	stopped := operatorActionAttention(OperatorAction{Key: "stopped", RunID: "run-7", WorkItemID: "ex-7"})
	reported := operatorActionAttention(OperatorAction{Key: "reported", ReportID: "report-7", WorkItemID: "ex-7"})
	groups := func(list *WorkItemList) map[string]bool {
		standing := blockedStanding(carried, finished, decided, human, stopped, reported)
		standing.Problems = append(standing.Problems, Problem{Kind: ProblemBlocked, Identity: "names", Entry: names})
		standing.BlockedGroups = append(standing.BlockedGroups, BlockedGroup{Key: BlockedOtherWork, Entries: []BlockedEntry{{Identity: "names"}}},
			BlockedGroup{Key: BlockedYours, Entries: []BlockedEntry{{Identity: standing.Problems[0].Identity}}})
		standing.WorkItems = list
		standing.MarkItemEntries()
		about := map[string]bool{}
		for _, group := range standing.BlockedGroups {
			for _, entry := range group.Entries {
				for _, problem := range standing.Problems {
					if problem.Identity == entry.Identity {
						about[group.Key+" "+string(problem.Entry.Kind)+" "+problem.Entry.ID] = entry.OnItemRow
					}
				}
			}
		}
		return about
	}
	list := &WorkItemList{States: WorkItemStates(), Items: []WorkItemRow{{ID: "ex-7", State: WorkItemHeldBack}, {ID: "ex-8", State: WorkItemMerged}}}
	marked := 0
	for entry, on := range groups(list) {
		if on {
			marked++
		}
		yours := strings.HasPrefix(entry, BlockedYours+" ")
		if want := !yours && (strings.HasSuffix(entry, " ex-7") || strings.HasSuffix(entry, " run-7") || strings.HasSuffix(entry, " stopped")); on != want {
			t.Errorf("%s is on its item's row: %t, want %t", entry, on, want)
		}
	}
	if marked != 4 {
		t.Errorf("%d entries are on a row, want four", marked)
	}
	for _, unread := range []*WorkItemList{nil, {Problem: "the tracker is locked"}} {
		for entry, on := range groups(unread) {
			if on {
				t.Errorf("with no list, %s is left to a row nobody can see", entry)
			}
		}
	}
}
