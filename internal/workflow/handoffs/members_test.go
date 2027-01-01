package handoffs_test

import (
	"slices"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

const (
	takenUpAgain = "the harness takes a run of its own up again, and nobody is handed it"
	harnessFound = "the harness found it about its own running, and no role hands it over"
	itsOwnList   = "a count over entries that are each handed over by themselves"
	reads        = "it reads, and hands nothing over"
	ownRecord    = "it changes a record of the giver's own or of the item, and nobody is given work by it"
	asked        = "a question to an agent, which would draw a line between almost every pair and is said about the roles instead"
	harnessOnly  = "the harness's own act, which no role asks for"
)

// startPaths is every way the harness starts work.
var startPaths = map[string]crossing.Member{
	string(maystart.ReadyWork):        crossing.By(handoffs.WorkToBuild, handoffs.LaneWorkToBuild, handoffs.ProposedWork, handoffs.MessageStartsWork),
	string(maystart.NamedRun):         crossing.Nothing("a person's own command names the item, and the item was handed over when it was admitted"),
	string(maystart.HoldTest):         crossing.Nothing("one item of the queue is tried to see whether a hold can lift"),
	string(maystart.DecidedRerun):     crossing.By(handoffs.RerunDecided, handoffs.ClaimGivenBack),
	string(maystart.DecidedRepair):    crossing.By(handoffs.RepairDecided),
	string(maystart.DecidedStart):     crossing.By(handoffs.StartDecided),
	string(maystart.FinishMerge):      crossing.By(handoffs.MergeAskedAgain),
	string(maystart.ContinueRun):      crossing.Nothing(takenUpAgain),
	string(maystart.PickUpRun):        crossing.Nothing(takenUpAgain),
	string(maystart.AfterLogin):       crossing.Nothing(takenUpAgain),
	string(maystart.FeedbackRepair):   crossing.By(handoffs.ChangesRequested, handoffs.FeedbackRepairDecided),
	string(maystart.PublishDocument):  crossing.By(handoffs.DocumentToJudge, handoffs.DocumentRetried),
	string(maystart.BringUpToDate):    crossing.By(handoffs.QueueSendsToDeveloper),
	string(maystart.ResolveConflict):  crossing.By(handoffs.TeamConflictDecided),
	string(maystart.BringInFile):      crossing.Nothing("the harness brings the file in itself, with no developer"),
	string(maystart.UpdateQueued):     crossing.By(handoffs.LandingConflict),
	string(maystart.UpdateForPerson):  crossing.By(handoffs.UpdateConflict),
	string(maystart.RecurringPass):    crossing.Nothing(ownSchedule),
	string(maystart.PromptedPass):     crossing.By(handoffs.PassRequested, handoffs.OperatorAsksForPass, handoffs.DesignNamesPieces),
	string(maystart.NeedsDesignPass):  crossing.By(handoffs.ItemNeedsDesign, handoffs.LaneItemNeedsDesign, handoffs.RunNeedsDesign),
	string(maystart.UnmetGoalReview):  crossing.By(handoffs.GoalsReviewed),
	string(maystart.MessagesForWork):  crossing.By(handoffs.MessageAsksManager, handoffs.MessageAsksOperator, handoffs.MessageStartsWork),
	string(maystart.TeamBranchUpdate): crossing.By(handoffs.TeamBranchToJudge, handoffs.TeamBranchRefused),
	string(maystart.JoiningJudgment):  crossing.Nothing(epicNamed),
	string(maystart.WholeEpicCheck):   crossing.Nothing(epicNamed),
	string(maystart.CommentJudgment):  crossing.Nothing(epicNamed),
	string(maystart.DocumentCheck):    crossing.Nothing("a short session of the harness's own, which takes no work from a role"),
	string(maystart.DocumentWriting):  crossing.Nothing("a short session of the harness's own, which takes no work from a role"),
	string(maystart.OperatorReview):   crossing.Nothing(commandReview),
}

// listedClasses is every kind of entry on the development manager's list.
var listedClasses = map[string]crossing.Member{
	string(triage.ClassStoppedRun):       crossing.By(handoffs.RunStopped, handoffs.DocumentNotPublished, handoffs.QueueSendsToManager),
	string(triage.ClassUnstartedRun):     crossing.Nothing(neverStarted),
	string(triage.ClassUnstartedAttempt): crossing.Nothing(neverStarted),
	string(triage.ClassUnreadyItem):      crossing.Nothing(neverStarted),
	string(triage.ClassEscalation):       crossing.By(handoffs.DeveloperCannotMeet, handoffs.ReviewerCannotMeet),
	string(triage.ClassPublication):      crossing.By(handoffs.MergeDropped, handoffs.UpdateRefused),
	string(triage.ClassProductDecision):  crossing.By(handoffs.NoLongerWanted),
}

// kinds is every kind of waiting entry that has an owner.
var kinds = map[ownership.Kind]crossing.Member{
	ownership.KindAmendment:       crossing.By(handoffs.RunProposesIntent, handoffs.ConversationProposesIntent, handoffs.RunProposesAmendment, handoffs.ConversationProposesAmendment),
	ownership.KindCarriedItem:     crossing.By(handoffs.WorkCarriedByRole, handoffs.LaneWorkCarriedByRole),
	ownership.KindReports:         crossing.By(handoffs.PassReported),
	ownership.KindPublication:     crossing.By(handoffs.PullRequestToMerge, handoffs.MergeDropped, handoffs.UpdateRefused),
	ownership.KindHold:            crossing.By(handoffs.IntakeQuestioned),
	ownership.KindHeldWork:        crossing.By(handoffs.ItemNeedsDesign, handoffs.LaneItemNeedsDesign, handoffs.RunNeedsDesign, handoffs.PullRequestClosed, handoffs.TeamPullRequestClosed),
	ownership.KindOperatorAction:  crossing.By(handoffs.StopNeedsPerson, handoffs.ReportNeedsPerson, handoffs.AddressedReportNeedsPerson),
	ownership.KindAddressedReport: crossing.By(handoffs.CommentMade, handoffs.TeamCommented, handoffs.TeamBranchRefused),
	ownership.KindProductDecision: crossing.By(handoffs.NoLongerWanted),
	ownership.KindHumanGate:       crossing.By(handoffs.StepForPerson, handoffs.LaneStepForPerson),
	ownership.KindLaneHumanBlock:  crossing.By(handoffs.LaneBlockedOnPerson),
	ownership.KindDocumentApproval: crossing.By(handoffs.ProductDocumentWritten, handoffs.DesignAsksQuestion,
		handoffs.DesignToApprove),
	ownership.KindConcern:        crossing.By(handoffs.ConcernRaised),
	ownership.KindFollowUp:       crossing.By(handoffs.WorkFinished),
	ownership.KindIntakeQuestion: crossing.By(handoffs.MessageAsksManager, handoffs.MessageAsksOperator),
	ownership.KindStoppage: crossing.By(handoffs.RunStopped, handoffs.DeveloperCannotMeet, handoffs.ReviewerCannotMeet, handoffs.DocumentToRevise,
		handoffs.DocumentNotPublished, handoffs.DocumentConflict, handoffs.QueueSendsToManager, handoffs.QueueSendsToOwner,
		handoffs.AnsweredByUpdate, handoffs.AnsweredByRelease, handoffs.AnsweredByGrant),

	ownership.KindAmendmentQueue:           crossing.Nothing(itsOwnList),
	ownership.KindDirective:                crossing.Nothing("the operator's directive stands for every role, and no work passes with it"),
	ownership.KindHeldDocument:             crossing.Nothing(epicNamed),
	ownership.KindEpicStepNotTaken:         crossing.Nothing(epicNamed),
	ownership.KindOwedStep:                 crossing.Nothing(harnessFound),
	ownership.KindDegradedService:          crossing.Nothing(harnessFound),
	ownership.KindFailingTask:              crossing.Nothing(harnessFound),
	ownership.KindConfigMismatch:           crossing.Nothing(harnessFound),
	ownership.KindServiceCopies:            crossing.Nothing(harnessFound),
	ownership.KindOutage:                   crossing.Nothing(harnessFound),
	ownership.KindStall:                    crossing.Nothing(harnessFound),
	ownership.KindUntracedPass:             crossing.Nothing(harnessFound),
	ownership.KindFactoryStall:             crossing.Nothing(harnessFound),
	ownership.KindTrackerUnanswered:        crossing.Nothing(harnessFound),
	ownership.KindForgeCertificate:         crossing.Nothing(harnessFound),
	ownership.KindUnrunCheck:               crossing.Nothing(harnessFound),
	ownership.KindCapacityDegraded:         crossing.Nothing(harnessFound),
	ownership.KindKeptHeavyCheck:           crossing.Nothing(harnessFound),
	ownership.KindUnreadableRun:            crossing.Nothing(harnessFound),
	ownership.KindCapacityBlocked:          crossing.Nothing(harnessFound),
	ownership.KindMergeQueueOverdue:        crossing.Nothing(harnessFound),
	ownership.KindConversationTurnTooLarge: crossing.Nothing(harnessFound),
	ownership.KindUnpublishedTag:           crossing.Nothing(harnessFound),
	ownership.KindLowDiskSpace:             crossing.Nothing(harnessFound),
	ownership.KindRerunPassedTest:          crossing.Nothing(harnessFound),
	ownership.KindEmptySlot:                crossing.Nothing(harnessFound),
	ownership.KindStaleBuild:               crossing.Nothing(harnessFound),
}

const laddersRest = "what it takes up the ladder is a question, asked in a conversation, or a report, which are said about the roles and not drawn"

// ladder is the roles each role escalates to, as "from to".
var ladder = map[string]crossing.Member{
	"developer development-manager":       crossing.By(handoffs.DeveloperCannotMeet, handoffs.RunStopped),
	"reviewer development-manager":        crossing.By(handoffs.ReviewerCannotMeet),
	"development-manager product-manager": crossing.By(handoffs.IntentQuestioned),
	"development-manager architect":       crossing.By(handoffs.DesignQuestioned),
	"program-manager product-manager":     crossing.By(handoffs.PassReported),
	"architect product-manager":           crossing.Nothing(laddersRest),
}

// leavesQueue is every way a change leaves the merge queue without landing.
var leavesQueue = map[string]crossing.Member{
	string(runstate.MergeQueueContinueRepair):      crossing.By(handoffs.QueueSendsToDeveloper, handoffs.QueueSendsToManager, handoffs.QueueSendsToOwner),
	string(runstate.MergeQueueBudgetExhausted):     crossing.By(handoffs.QueueSendsToManager),
	string(runstate.MergeQueueMissingPrerequisite): crossing.By(handoffs.QueueSendsToManager),
	string(runstate.MergeQueueUnattributed):        crossing.By(handoffs.QueueSendsToManager),
	string(runstate.MergeQueueReleased):            crossing.By(handoffs.QueueSendsToManager),
	string(runstate.MergeQueueLandedOutside):       crossing.Nothing("the change has landed"),
}

// becomes is what can become of a change the queue sent back.
var becomes = map[string]crossing.Member{
	string(runstate.HandbackToDeveloper):          crossing.By(handoffs.QueueSendsToDeveloper),
	string(runstate.HandbackToDevelopmentManager): crossing.By(handoffs.QueueSendsToManager),
	string(runstate.HandbackToDocumentOwner):      crossing.By(handoffs.QueueSendsToOwner),
	string(runstate.HandbackBackInQueue):          crossing.Nothing("the change merges again as it is, and nobody is handed it"),
	string(runstate.HandbackTakenUpByHarness):     crossing.Nothing(takenUpAgain),
	string(runstate.HandbackItemClosed):           crossing.Nothing("the work item was already closed, so nobody is given the change"),
}

// permissions is every permission there is, with the handoffs made by holding it.
var permissions = map[capability.Capability]crossing.Member{
	capability.WorkItemMutate:            crossing.By(handoffs.ItemNeedsDesign, handoffs.AnsweredByUpdate),
	capability.BacklogAdmit:              crossing.By(handoffs.ReportNeedsPerson, handoffs.NoLongerWanted, handoffs.AnsweredByGrant),
	capability.BacklogOrder:              crossing.By(handoffs.AnsweredByRelease),
	capability.WorkDecompose:             crossing.By(handoffs.WorkToBuild, handoffs.WorkCarriedByRole, handoffs.StepForPerson),
	capability.WorkTriage:                crossing.By(handoffs.RepairDecided, handoffs.RerunDecided, handoffs.ClaimGivenBack, handoffs.StartDecided, handoffs.MergeAskedAgain, handoffs.FeedbackRepairDecided, handoffs.TeamConflictDecided, handoffs.DocumentRetried, handoffs.HeldDocumentDecided, handoffs.IntentQuestioned, handoffs.DesignQuestioned, handoffs.StopNeedsPerson, handoffs.IntakeQuestioned),
	capability.ArtifactProductMutate:     crossing.By(handoffs.ProductDocumentWritten, handoffs.DocumentToJudge),
	capability.ArtifactDesignMutate:      crossing.By(handoffs.DesignAsksQuestion, handoffs.DesignToApprove, handoffs.DocumentToJudge),
	capability.ProposalRaise:             crossing.By(handoffs.ProposedWork, handoffs.WorkToApprove),
	capability.ConcernRaise:              crossing.By(handoffs.ConcernRaised),
	capability.WorkItemAdmit:             crossing.By(handoffs.LaneWorkToBuild, handoffs.LaneWorkToApprove, handoffs.LaneWorkCarriedByRole, handoffs.LaneStepForPerson),
	capability.WorkItemLabel:             crossing.By(handoffs.LaneItemNeedsDesign),
	capability.WorkItemFinishedNote:      crossing.By(handoffs.WorkFinished),
	capability.LaneReportWrite:           crossing.By(handoffs.LaneBlockedOnPerson),
	capability.ReportFile:                crossing.By(handoffs.PassReported),
	capability.ReportHandleAddressed:     crossing.By(handoffs.AddressedReportNeedsPerson),
	capability.AmendmentPropose:          crossing.By(handoffs.ConversationProposesAmendment, handoffs.ConversationProposesIntent),
	capability.PassRequest:               crossing.By(handoffs.PassRequested),
	capability.ReviewVerdict:             crossing.By(handoffs.ChangeToFix, handoffs.DocumentToRevise, handoffs.ApprovedToLand, handoffs.ApprovedForPerson),
	capability.WorktreeMutate:            crossing.By(handoffs.ChangeToJudge),
	capability.AmendmentDecide:           crossing.Nothing("it answers a proposal, and the approved change is written by the same role"),
	capability.ExchangeAsk:               crossing.Nothing(asked),
	capability.ExchangeAnswer:            crossing.Nothing(asked),
	capability.RepositoryAsk:             crossing.Nothing(asked),
	capability.WorkItemRead:              crossing.Nothing(reads),
	capability.RepositoryRead:            crossing.Nothing(reads),
	capability.RepositoryList:            crossing.Nothing(reads),
	capability.RepositorySearch:          crossing.Nothing(reads),
	capability.LogRead:                   crossing.Nothing(reads),
	capability.RunInspect:                crossing.Nothing(reads),
	capability.RunVerify:                 crossing.Nothing(reads),
	capability.HealthObserve:             crossing.Nothing(reads),
	capability.HealthFollow:              crossing.Nothing(reads),
	capability.ResearchCommission:        crossing.Nothing(reads),
	capability.ReadModelRead:             crossing.Nothing(reads),
	capability.ForgeSettingsRead:         crossing.Nothing(reads),
	capability.MCPRead:                   crossing.Nothing(reads),
	capability.WorkItemRepairState:       crossing.Nothing(ownRecord),
	capability.EvaluationRecord:          crossing.Nothing(ownRecord),
	capability.AgentContextMutate:        crossing.Nothing(ownRecord),
	capability.WorkItemAttribute:         crossing.Nothing(ownRecord),
	capability.WorkItemUpdate:            crossing.Nothing(ownRecord),
	capability.WorkItemReprioritize:      crossing.Nothing(ownRecord),
	capability.WorkItemPark:              crossing.Nothing(ownRecord),
	capability.WorkItemUnpark:            crossing.Nothing(ownRecord),
	capability.WorkItemLink:              crossing.Nothing(ownRecord),
	capability.WorkItemUnlink:            crossing.Nothing(ownRecord),
	capability.WorkItemReparent:          crossing.Nothing(ownRecord),
	capability.WorkItemAgreementNote:     crossing.Nothing(ownRecord),
	capability.OutsideObserve:            crossing.Nothing(ownRecord),
	capability.StopCauseRecord:           crossing.Nothing(ownRecord),
	capability.RunRecordLandedDefect:     crossing.Nothing(ownRecord),
	capability.TargetBranchMutate:        crossing.Nothing(harnessOnly),
	capability.PromotionLease:            crossing.Nothing(harnessOnly),
	capability.ProviderInvoke:            crossing.Nothing(harnessOnly),
	capability.ChecksExecute:             crossing.Nothing(harnessOnly),
	capability.ForgePublish:              crossing.Nothing(harnessOnly),
	capability.RunStateMutate:            crossing.Nothing(harnessOnly),
	capability.InvariantMutate:           crossing.Nothing(harnessOnly),
	capability.RunRecover:                crossing.Nothing("it has the harness carry a recovery out, and no role is given work by it"),
	capability.ServiceRequestRestart:     crossing.Nothing("it asks the harness to start one of its parts again"),
	capability.ConfigurationWriteRoleKey: crossing.Nothing("the harness lands the setting itself, and no role is given work by it"),
	capability.MCPAct:                    crossing.Nothing("it acts through an outside tool, and not on a role of the harness's"),
}

func TestEveryMemberOfTheCodesOwnListsIsNamed(t *testing.T) {
	t.Parallel()
	var starts, classes, rungs, ways []string
	for _, path := range maystart.Paths() {
		starts = append(starts, string(path.Path))
	}
	for _, class := range triage.Classes() {
		classes = append(classes, string(class))
	}
	for _, role := range domain.Roles() {
		for _, to := range ownership.EscalatesTo(role) {
			rungs = append(rungs, string(role)+" "+string(to))
		}
	}
	for _, way := range runstate.MergeQueueContinuations() {
		ways = append(ways, string(way))
	}
	for name, list := range map[string]struct {
		members []string
		table   map[string]crossing.Member
	}{
		"the ways work starts":                                 {starts, startPaths},
		"the kinds of entry on the development manager's list": {classes, listedClasses},
		"the kinds of waiting entry":                           {plain(ownership.Kinds()), plainTable(kinds)},
		"the roles each role escalates to":                     {rungs, ladder},
		"the ways out of the merge queue":                      {ways, leavesQueue},
		"what becomes of a change the queue sent back":         {plain(runstate.MergeQueueHandbackAnswers()), becomes},
		"the permissions":                                      {plain(capability.All()), plainTable(permissions)},
	} {
		if len(list.members) == 0 {
			t.Errorf("%s: the list is empty, so this proves nothing", name)
		}
		for _, problem := range crossing.MemberProblems(list.members, list.table) {
			t.Errorf("%s: %s", name, problem)
		}
	}
}

// An entry and the table of kinds say the same of each other, so an entry named
// beside a kind cannot state a role in the registry's place.
func TestAnEntryBesideAKindTakesItsTakerFromTheRegistry(t *testing.T) {
	t.Parallel()
	for kind, says := range kinds {
		for _, id := range says.Entries {
			if got := handoffs.Find(id).Takes.Kind; got != kind {
				t.Errorf("%q is named beside the registry's kind %q, and its entry names %q", id, kind, got)
			}
		}
	}
	for _, entry := range handoffs.All() {
		if kind := entry.Takes.Kind; kind != "" && !slices.Contains(kinds[kind].Entries, entry.ID) {
			t.Errorf("%q names kind %q, and the table of kinds does not name it there", entry.ID, kind)
		}
	}
}

func TestTheLaddersRungsAreTheEntriesTakers(t *testing.T) {
	t.Parallel()
	for id, want := range map[handoffs.ID]domain.AgentRole{handoffs.IntentQuestioned: domain.RoleProductManager, handoffs.DesignQuestioned: domain.RoleArchitect} {
		if got := handoffs.TakerRole(id); got != want || !slices.Contains(ownership.EscalatesTo(domain.RoleDevelopmentManager), got) {
			t.Errorf("%q goes to %q, which is not the rung of the ladder it stands for", id, got)
		}
	}
}

func TestAMemberInNeitherPlaceFails(t *testing.T) {
	t.Parallel()
	table := map[string]crossing.Member{"a": crossing.By(handoffs.RunStopped), "b": crossing.Nothing(reads)}
	if problems := crossing.MemberProblems([]string{"a", "b"}, table); len(problems) != 0 {
		t.Errorf("a whole table fails: %q", problems)
	}
	for name, test := range map[string]struct {
		members []string
		table   map[string]crossing.Member
	}{
		"a new member":                    {[]string{"a", "b", "c"}, table},
		"a member that is gone":           {[]string{"a"}, table},
		"neither a handoff nor a reason":  {[]string{"a"}, map[string]crossing.Member{"a": {}}},
		"a handoff that is not on a list": {[]string{"a"}, map[string]crossing.Member{"a": crossing.By("no-such")}},
	} {
		if len(crossing.MemberProblems(test.members, test.table)) != 1 {
			t.Errorf("%s passes", name)
		}
	}
}

func plain[T ~string](members []T) []string {
	var words []string
	for _, member := range members {
		words = append(words, string(member))
	}
	return words
}

func plainTable[T ~string](table map[T]crossing.Member) map[string]crossing.Member {
	words := map[string]crossing.Member{}
	for member, says := range table {
		words[string(member)] = says
	}
	return words
}
