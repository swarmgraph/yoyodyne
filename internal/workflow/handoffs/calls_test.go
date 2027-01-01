package handoffs_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// deliveries is every place in the module that makes a call that delivers work,
// each as its file, its function and the call. Starting a developer, and making
// a run live again, is not here: internal/maystart's launches_test.go ties every
// such place to a way work starts, and startPaths ties each of those to its
// handoffs.
var deliveries = map[string]crossing.Member{
	// Asking a reviewer.
	"internal/orchestrator/pipeline.go activeRun.attemptReview Review":                    crossing.By(handoffs.ChangeToJudge, handoffs.DocumentToJudge, handoffs.DocumentRetried),
	"internal/orchestrator/mergequeueworker.go MergeQueueWorker.ask Review":               crossing.By(handoffs.QueueAsksReview),
	"internal/orchestrator/teambranchupdate.go teamBranchRun.review ReviewCandidate":      crossing.By(handoffs.TeamBranchToJudge),
	"internal/orchestrator/reviewcomparison.go activeRun.compareDocumentReview Review":    crossing.Nothing(secondReading),
	"internal/orchestrator/mergequeueshadow.go MergeQueueWorker.beginShadowReview Review": crossing.Nothing(secondReading),
	"internal/orchestrator/branchreview.go BranchReviewer.conduct Review":                 crossing.Nothing(commandReview),
	"internal/cli/review.go reviewBranch Review":                                          crossing.Nothing(commandReview),
	// Starting a role's pass.
	"internal/orchestrator/designlandingwake.go Trigger.wakeForDesignLandings Claims.Summon": crossing.By(handoffs.DesignNamesPieces),
	"internal/orchestrator/goalreview.go Trigger.goalReviewLeadPass Claims.Summon":           crossing.By(handoffs.GoalsReviewed),
	"internal/orchestrator/goalreview.go Trigger.goalReviewArchitectPass Claims.Summon":      crossing.Nothing("begins the daily review, which the harness does by the clock; what the architect then hands on is the lead pass"),
	"internal/orchestrator/needsdesignwake.go Trigger.claimNeedsDesignWake Claims.Claim":     crossing.By(handoffs.ItemNeedsDesign, handoffs.LaneItemNeedsDesign, handoffs.RunNeedsDesign),
	"internal/orchestrator/needsdesignwake.go Trigger.claimNeedsDesignWake Claims.Summon":    crossing.By(handoffs.ItemNeedsDesign, handoffs.LaneItemNeedsDesign, handoffs.RunNeedsDesign),
	"internal/orchestrator/programmanagerpass.go Trigger.claimRequestedPass Claims.Summon":   crossing.By(handoffs.PassRequested, handoffs.OperatorAsksForPass),
	"internal/orchestrator/programmanagerpass.go Trigger.claimPass Claims.Claim":             crossing.Nothing(ownSchedule),
	"internal/orchestrator/programmanagerpass.go Trigger.claimPass Claims.Summon":            crossing.Nothing(ownSchedule),
	"internal/orchestrator/recurringfirings.go Trigger.claimTask Claims.Claim":               crossing.Nothing(ownSchedule),
	"internal/orchestrator/quickstart.go Trigger.quickTask Claims.Summon":                    crossing.Nothing(ownSchedule),
	"internal/orchestrator/recurring.go Trigger.Summon Claims.Summon":                        crossing.Nothing("the brake tripped by itself, and no role hands it to the development manager"),
	"internal/orchestrator/criticalreports.go Trigger.deliverCriticals Claims.Summon":        crossing.Nothing(anyReport),
	"internal/orchestrator/epicwakes.go Trigger.wakeForEpics Claims.Summon":                  crossing.Nothing(epicNamed),
	"internal/orchestrator/childlinkwake.go Trigger.wakeForChildLinks Claims.Summon":         crossing.Nothing(missingLink),
	"internal/maintain/maintain.go Pass.Look Claims.Claim":                                   crossing.Nothing(upkeep),
	"internal/maintain/buildcache.go BuildCache.Look Claims.Claim":                           crossing.Nothing(upkeep),
	"internal/maintain/buildcache.go BuildCache.warn Claims.Claim":                           crossing.Nothing(upkeep),
	// Putting an entry on the development manager's list.
	"internal/orchestrator/pipeline.go activeRun.fail RecordStoppedRun":                                                crossing.By(handoffs.RunStopped, handoffs.DeveloperCannotMeet, handoffs.ReviewerCannotMeet),
	"internal/orchestrator/pipeline.go activeRun.complete RecordStoppedRun":                                            crossing.Nothing("a landed change with environments still to be checked: nothing stopped, and the harness lists what is left"),
	"internal/orchestrator/reconcile.go Reconciler.docketStoppedRun RecordStoppedRun":                                  crossing.By(handoffs.RunStopped),
	"internal/orchestrator/forgefeedback.go Reconciler.takeUpFeedback RecordStoppedRun":                                crossing.By(handoffs.RunStopped),
	"internal/orchestrator/documentpublication.go Pipeline.handOverDocument RecordStoppedRun":                          crossing.By(handoffs.DocumentNotPublished),
	"internal/orchestrator/mergequeuerecovery.go MergeQueueRunHandback.docket RecordStoppedRun":                        crossing.By(handoffs.QueueSendsToManager),
	"internal/orchestrator/mergequeuerecovery.go MergeQueueRunHandback.reportSetAside RecordSetAsideRun":               crossing.By(handoffs.QueueSendsToManager),
	"internal/orchestrator/mergequeuerecovery.go MergeQueueRunHandback.Report RecordUnstartedAttempt":                  crossing.By(handoffs.QueueSendsToManager),
	"internal/orchestrator/schedule.go Pull.route RecordUnreadyItem":                                                   crossing.Nothing(neverStarted),
	"internal/orchestrator/schedule.go recordAttempt RecordUnstartedAttempt":                                           crossing.Nothing(neverStarted),
	"internal/cli/ground.go conversationInFlightDecisions.Docket RecordProductDecision":                                crossing.By(handoffs.NoLongerWanted),
	"internal/orchestrator/forgefeedback.go Reconciler.listComment report for the development manager":                 crossing.By(handoffs.CommentMade),
	"internal/orchestrator/teampullrequestfeedback.go Reconciler.listTeamFeedback report for the development manager":  crossing.By(handoffs.TeamCommented),
	"internal/orchestrator/teambranchupdate.go teamBranchRun.tell report for the development manager":                  crossing.By(handoffs.TeamBranchRefused),
	"internal/cli/forgetrust.go reportForgeTrust report for the development manager":                                   crossing.Nothing(ownTrouble),
	"internal/cli/reconcileunread.go reportUnreadClosedItems report for the development manager":                       crossing.Nothing(ownTrouble),
	"internal/exchange/conduct.go Conductor.reportUnreadable report for the development manager":                       crossing.Nothing(ownTrouble),
	"internal/intake/newest.go queryRun.readNewest report for the development manager":                                 crossing.Nothing(ownTrouble),
	"internal/intake/newest.go queryRun.skipNewest report for the development manager":                                 crossing.Nothing(ownTrouble),
	"internal/intake/run.go queryRun.failingEntry report for the development manager":                                  crossing.Nothing(ownTrouble),
	"internal/intake/run.go queryRun.skip report for the development manager":                                          crossing.Nothing(ownTrouble),
	"internal/maintain/buildcache.go BuildCache.warn report for the development manager":                               crossing.Nothing(ownTrouble),
	"internal/maintain/leftovers.go Leftovers.report report for the development manager":                               crossing.Nothing(ownTrouble),
	"internal/maintain/sandboxchecks.go Pass.reportSandbox report for the development manager":                         crossing.Nothing(ownTrouble),
	"internal/maintain/trackerlimits.go Pass.checkTrackerLimits report for the development manager":                    crossing.Nothing(ownTrouble),
	"internal/maintain/trackerrebuild.go Pass.warn report for the development manager":                                 crossing.Nothing(ownTrouble),
	"internal/mcpcall/path.go doing.noteListing report for the development manager":                                    crossing.Nothing(ownTrouble),
	"internal/runstate/homemove.go fileHomeMoveReport report for the development manager":                              crossing.Nothing(ownTrouble),
	"internal/orchestrator/cichecks.go activeRun.reportUnreadCILogs report for the development manager":                crossing.Nothing(ownTrouble),
	"internal/orchestrator/maintenancetasks.go MaintenanceTasks.handOff report for the development manager":            crossing.Nothing(ownTrouble),
	"internal/orchestrator/mergequeuedrafts.go queuePromotion.reportUnreadyMerge report for the development manager":   crossing.Nothing(ownTrouble),
	"internal/orchestrator/mergequeuegithubwait.go reportQueueGitHubWait report for the development manager":           crossing.Nothing(ownTrouble),
	"internal/orchestrator/mergequeuemachine.go MergeQueueWorker.reportMachine report for the development manager":     crossing.Nothing(ownTrouble),
	"internal/orchestrator/outsidefilelanding.go Pipeline.reportStoppedOutsideFile report for the development manager": crossing.Nothing(ownTrouble),
	"internal/orchestrator/trackershare.go TrackerShare.tell report for the development manager":                       crossing.Nothing(ownTrouble),
	"internal/orchestrator/untouchedbase.go activeRun.reportBaseFailing report for the development manager":            crossing.Nothing(ownTrouble),
	"internal/orchestrator/mergequeueadmission.go activeRun.reportMergeQueueHeld report for the development manager":   crossing.Nothing(queueHeld),
	// Filing a report for another role, or for one the code works out.
	"internal/maintain/itemmoves.go Pass.fileItemMoves report for the architect":                              crossing.Nothing(ownTrouble),
	"internal/cli/docupkeep.go refusedUpkeepReport report for the architect":                                  crossing.Nothing(epicNamed),
	"internal/epicjoin/unknown.go Joiner.unknownReport report for a role worked out there":                    crossing.Nothing(epicNamed),
	"internal/followup/checkrun/tell.go Teller.tell report for a role worked out there":                       crossing.Nothing("tells a role that what it was already waiting for has happened, and the work was that role's before"),
	"internal/orchestrator/designconflict.go Pipeline.flagDesignConflicts report for a role worked out there": crossing.Nothing("the harness found a design and a work item disagreeing, and tells the owner of each; no role hands it over"),
	"internal/releasecut/unpublished.go Cutter.fileTagReport report for a role worked out there":              crossing.Nothing("the harness found a release tag with no release, and no role's work is handed on"),
	"internal/chat/triage.go unreportedEscalations report for a role worked out there":                        crossing.Nothing("an error saying an escalation came with no report, which files nothing"),
	"internal/epicprogress/store.go Store.Point report for a role worked out there":                           crossing.Nothing(reservedFor),
	"internal/epicprogress/store.go Store.ReserveRunOf report for a role worked out there":                    crossing.Nothing(reservedFor),
	"internal/epicprogress/store.go Store.CallWhileOpen report for a role worked out there":                   crossing.Nothing(reservedFor),
	// Telling a document's owner.
	"internal/orchestrator/documentpublication.go Pipeline.PublishDocument documentDelivery":  crossing.By(handoffs.DocumentToRevise, handoffs.DocumentConflict, handoffs.QueueSendsToOwner),
	"internal/orchestrator/documentpublication.go Pipeline.DocumentStanding documentDelivery": crossing.By(handoffs.DocumentToRevise, handoffs.DocumentConflict, handoffs.QueueSendsToOwner),
	"internal/orchestrator/documentpublication.go Pipeline.handOverDocument documentDelivery": crossing.By(handoffs.DocumentNotPublished),
	// Opening a follow-up.
	"internal/finishedwork/finishedwork.go Record Add":                           crossing.By(handoffs.WorkFinished),
	"internal/orchestrator/childlinks.go ChildLinkFollowUps.write AddUnanswered": crossing.Nothing(missingLink),
	"internal/followup/checkrun/runner.go Runner.Attach Add":                     crossing.Nothing(upkeep),
}

const (
	secondReading = "a second reading kept for comparison, which decides nothing"
	commandReview = "a review a person asks for with a command and reads themselves"
	ownSchedule   = "the role's own set times and events start it, and nobody hands it over"
	anyReport     = "any role's report reaches the Lead Product Manager, which is said about the roles and not drawn"
	epicNamed     = "only while the operator has named an epic, which is not a setting"
	missingLink   = "the harness found a link missing between documents, and no role hands it over"
	upkeep        = "the harness looks after its own folders and checks, and no role's work is handed on"
	neverStarted  = "the harness could not start the item, and no role had it to hand over"
	queueHeld     = "the harness could not read the merge queue's settings, and it still has the change and admits it by itself"
	reservedFor   = "says what a paid call is reserved for, in a field of the same name, and files no report"
	ownTrouble    = "the harness says something about its own running, and no role's work is handed on"
)

func TestEveryCallThatDeliversWorkIsNamed(t *testing.T) {
	t.Parallel()
	var found []string
	eachFile(t, func(name string) bool { return !strings.HasSuffix(name, "_test.go") }, func(name string, source []byte) {
		found = append(found, deliveriesIn(t, name, source)...)
	})
	for _, problem := range crossing.MemberProblems(found, deliveries) {
		t.Error(problem)
	}
}

const reports = "import \"x/internal/report\"\n"

func TestTheSearchSeesEachCallThatDeliversWork(t *testing.T) {
	t.Parallel()
	for source, want := range map[string]string{
		`func f() { a.reviewer.Review(ctx, request) }`:                                  "x.go f Review",
		`func (t Trigger) wake() { t.Claims.Summon(ctx, name, now) }`:                   "x.go Trigger.wake Claims.Summon",
		`func (t Trigger) fire() { t.Claims.Claim(ctx, name, every, now) }`:             "x.go Trigger.fire Claims.Claim",
		`func f() { docket.RecordStoppedRun(state) }`:                                   "x.go f RecordStoppedRun",
		reports + `func f() { file(report.Entry{For: domain.RoleDevelopmentManager}) }`: "x.go f report for the development manager",
		reports + `func f() { entry.For = domain.RoleDevelopmentManager }`:              "x.go f report for the development manager",
		reports + `func f() { entry.Message, entry.For = says, to }`:                    "x.go f report for a role worked out there",
		reports + `func f() { file([]report.Entry{{For: to}}) }`:                        "x.go f report for a role worked out there",
		reports + `func f() { file(report.Entry{For: whoever(item)}) }`:                 "x.go f report for a role worked out there",
		reports + `func f() { file(report.Entry{For: domain.RoleArchitect}) }`:          "x.go f report for the architect",
		// The Lead Product Manager handles every report, and a copy is addressed
		// where the report it copies was.
		reports + `func f() { file(report.Entry{For: domain.RoleProductManager}) }`:        "",
		reports + `func f() { kept.For = entry.For; keep(report.Report{For: entry.For}) }`: "",
		`func f() { return documentDelivery(saved) }`:                                      "x.go f documentDelivery",
		"import \"x/internal/followup\"\nfunc f() { s.Store.Add(written) }":                "x.go f Add",
		`func f() { r.Items.Claim(ctx, id); file(report.Entry{For: domain.RoleWriter}) }`:  "",
	} {
		found := deliveriesIn(t, "x.go", []byte("package planted\n"+source+"\n"))
		if got := strings.Join(found, "; "); got != want {
			t.Errorf("%s: found %q, want %q", source, got, want)
		}
		if want != "" && len(crossing.MemberProblems(found, nil)) != 1 {
			t.Errorf("%s: a call that is not named passes", source)
		}
	}
}

// deliveryCalls are the functions that deliver work, by name: asking a reviewer,
// putting an entry on the development manager's list, telling a document's owner,
// and opening several follow-ups. It reads names and not types, so a new one is added here.
var deliveryCalls = []string{
	"Review", "ReviewCandidate", "AddUnanswered",
	"RecordStoppedRun", "RecordSetAsideRun", "RecordUnreadyItem", "RecordUnstartedAttempt", "RecordProductDecision",
	"documentDelivery",
}

// storeCalls start a role's pass. Other things share their names, so they are
// known by the store they are called on.
var storeCalls = []string{"Claims.Summon", "Claims.Claim"}

// reportFor says whom a report is filed for, from the value given to its For
// field, and nothing where the report is no delivery to name. One for the Lead
// Product Manager is none, because every report reaches that role and anyReport
// says why that is not drawn. Nor is one that copies the For of another record,
// because the place that set that one is found itself. Any other value is
// found, a variable or a call included.
func reportFor(value ast.Expr) string {
	if copied, ok := value.(*ast.SelectorExpr); ok && copied.Sel.Name == "For" {
		return ""
	}
	switch qualified(value) {
	case "domain.RoleProductManager":
		return ""
	case "domain.RoleDevelopmentManager":
		return "report for the development manager"
	case "domain.RoleArchitect":
		return "report for the architect"
	}
	return "report for a role worked out there"
}

func deliveriesIn(t *testing.T, name string, source []byte) []string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	// Other records have a field called For, so it is read only in a file that
	// knows reports.
	knowsReports := strings.Contains(string(source), `internal/report"`) || strings.HasPrefix(name, "internal/report/")
	var found []string
	for _, declared := range parsed.Decls {
		function, ok := declared.(*ast.FuncDecl)
		within := ""
		if ok {
			within = function.Name.Name
			if function.Recv != nil && len(function.Recv.List) == 1 {
				within = qualified(function.Recv.List[0].Type) + "." + within
			}
		}
		add := func(what string) {
			place := fmt.Sprintf("%s %s %s", name, within, what)
			if !slices.Contains(found, place) {
				found = append(found, place)
			}
		}
		addressed := func(field string, value ast.Expr) {
			if field != "For" || !knowsReports {
				return
			}
			if whom := reportFor(value); whom != "" {
				add(whom)
			}
		}
		ast.Inspect(declared, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CallExpr:
				called := qualified(node.Fun)
				last := called[strings.LastIndex(called, ".")+1:]
				if slices.Contains(deliveryCalls, last) {
					add(last)
				}
				if slices.Contains(storeCalls, called) {
					add(called)
				}
				// Opening one follow-up is "Add" on a store, in a file that knows
				// follow-ups.
				if last == "Add" && strings.HasSuffix(strings.ToLower(called), "store.add") && strings.Contains(string(source), `internal/followup"`) {
					add(last)
				}
			case *ast.KeyValueExpr:
				addressed(qualified(node.Key), node.Value)
			case *ast.AssignStmt:
				for at, set := range node.Lhs {
					field, ok := set.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					// One call may set several, and then the call is what is read.
					addressed(field.Sel.Name, node.Rhs[min(at, len(node.Rhs)-1)])
				}
			}
			return true
		})
	}
	return found
}
