package readmodel

// One thing waiting on a person, carried as the record it is about.
//
// Until yoyodyne-ifd.432.5 an attention entry was two sentences: what is
// waiting, and whose move it is. A sentence can be printed and nothing else — a
// surface that wants to show a proposed change in full, count the entries by
// who has to move, or act on one has nothing to open, nothing to group by, and
// nothing to name in the act. So an entry now carries the thing: its kind, from
// a closed vocabulary; the identifier of the record it is about; who moves
// next, from a second closed vocabulary; and the record itself, whole, where
// there is one — an amendment's target document, proposer, change, and reason
// among them.
//
// The two sentences are still what a terminal prints, and they are derived
// here from those fields rather than stored beside them. That is what makes
// the record and the line one thing: nothing can carry a sentence that says
// one thing over fields that say another, because the sentence is never
// written down. The JSON a script or a page reads carries both, the fields and
// the sentences computed from them at the moment of writing, so a reader that
// only wants the line still has it.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/directive"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// AttentionKind is what sort of record one attention entry is about. The
// vocabulary is the ownership registry's (ownership.Kind), because the
// registry's table is kept by it and a kind with no rule there is a test
// failure; it is aliased here so the read model's entries name it as before.
type AttentionKind = ownership.Kind

const (
	AttentionAmendment         = ownership.KindAmendment
	AttentionCarriedItem       = ownership.KindCarriedItem
	AttentionReports           = ownership.KindReports
	AttentionAmendmentQueue    = ownership.KindAmendmentQueue
	AttentionOwedStep          = ownership.KindOwedStep
	AttentionPublication       = ownership.KindPublication
	AttentionDegradedService   = ownership.KindDegradedService
	AttentionFailingTask       = ownership.KindFailingTask
	AttentionConfigMismatch    = ownership.KindConfigMismatch
	AttentionServiceCopies     = ownership.KindServiceCopies
	AttentionHold              = ownership.KindHold
	AttentionDirective         = ownership.KindDirective
	AttentionOutage            = ownership.KindOutage
	AttentionStall             = ownership.KindStall
	AttentionHeldWork          = ownership.KindHeldWork
	AttentionOperatorAction    = ownership.KindOperatorAction
	AttentionAddressedReport   = ownership.KindAddressedReport
	AttentionProductDecision   = ownership.KindProductDecision
	AttentionHumanGate         = ownership.KindHumanGate
	AttentionUntracedPass      = ownership.KindUntracedPass
	AttentionFactoryStall      = ownership.KindFactoryStall
	AttentionTrackerUnanswered = ownership.KindTrackerUnanswered
	AttentionForgeCertificate  = ownership.KindForgeCertificate
	AttentionUnrunCheck        = ownership.KindUnrunCheck
	AttentionCapacityDegraded  = ownership.KindCapacityDegraded
	AttentionKeptHeavyCheck    = ownership.KindKeptHeavyCheck
	AttentionLaneHumanBlock    = ownership.KindLaneHumanBlock
	AttentionDocumentApproval  = ownership.KindDocumentApproval
	AttentionUnreadableRun     = ownership.KindUnreadableRun
	AttentionCapacityBlocked   = ownership.KindCapacityBlocked
	AttentionMergeQueueOverdue = ownership.KindMergeQueueOverdue
	AttentionConcern           = ownership.KindConcern
	AttentionEpicStepNotTaken  = ownership.KindEpicStepNotTaken
	AttentionTurnTooLarge      = ownership.KindConversationTurnTooLarge
	AttentionUnpublishedTag    = ownership.KindUnpublishedTag
	AttentionLowDiskSpace      = ownership.KindLowDiskSpace
	AttentionRerunPassedTest   = ownership.KindRerunPassedTest
)

// AttentionKinds is the whole vocabulary, so a test that has to cover every
// kind reads it from here rather than repeating the list.
func AttentionKinds() []AttentionKind { return ownership.AttentionKinds() }

// Label is the plain wording every surface uses for an attention entry.
// The machine-facing kind stays unchanged.
func (a Attention) Label() string {
	if a.Kind == AttentionOwedStep {
		if pr := a.OwedStep.queuedMerge(); pr != nil {
			if pr.Checks != nil && pr.Checks.Red() {
				return "merge stuck"
			}
			return "merge waiting"
		}
		return "run not finished"
	}
	if a.Kind == AttentionPublication {
		if p := a.Publication; p != nil && ((p.MergeDrop != nil && (p.PullRequest == nil || !p.PullRequest.MergeQueued)) || (p.PullRequest != nil && p.PullRequest.Checks != nil && p.PullRequest.Checks.Red())) {
			return "merge stuck"
		}
		return "merge waiting"
	}
	if a.Kind == AttentionHeldWork && a.HeldWork != nil && a.HeldWork.Awaiting == HeldAwaitingDesign {
		return "waiting on design"
	}
	if a.Kind == AttentionHeldWork && a.HeldWork != nil && a.HeldWork.Awaiting == HeldAwaitingRelease {
		return "factory stalled on parked work"
	}
	if a.Kind == AttentionDocumentApproval && a.DocumentApproval != nil && a.DocumentApproval.Placement != nil {
		return "document waiting to be put in place"
	}
	if a.Kind == AttentionOperatorAction && a.OperatorAction != nil && a.OperatorAction.Returned {
		return "report to handle again"
	}
	if a.Kind == AttentionDocumentApproval && a.DocumentApproval != nil && a.DocumentApproval.HarnessConfirms {
		return "document waiting to be published"
	}
	return map[AttentionKind]string{
		AttentionAmendment:         "proposed document change",
		AttentionCarriedItem:       "work in conversation",
		AttentionReports:           "reports waiting",
		AttentionAmendmentQueue:    "document changes waiting",
		AttentionDegradedService:   "service down",
		AttentionFailingTask:       "scheduled task failing",
		AttentionConfigMismatch:    "service cannot read configuration",
		AttentionServiceCopies:     "more than one copy running",
		AttentionHold:              "work paused",
		AttentionDirective:         "direction unresolved",
		AttentionOutage:            "provider unavailable",
		AttentionStall:             "work not starting",
		AttentionHeldWork:          "work waiting",
		AttentionOperatorAction:    "person needed",
		AttentionAddressedReport:   "report for a role",
		AttentionProductDecision:   "work decision waiting",
		AttentionHumanGate:         "person's step waiting",
		AttentionUntracedPass:      "findings not recorded",
		AttentionFactoryStall:      "nothing completing",
		AttentionTrackerUnanswered: "tracker not answering",
		AttentionForgeCertificate:  "GitHub unreachable from the supervisor's shell",
		AttentionUnrunCheck:        "check not running",
		AttentionCapacityDegraded:  "provider capacity degraded",
		AttentionKeptHeavyCheck:    "check place kept",
		AttentionLaneHumanBlock:    "blocked on a human",
		AttentionDocumentApproval:  "document waiting for approval",
		AttentionUnreadableRun:     "unreadable run",
		AttentionCapacityBlocked:   "held on provider capacity",
		AttentionMergeQueueOverdue: "merge queue not moving",
		AttentionEpicStepNotTaken:  "epic step not taken",
		AttentionTurnTooLarge:      "conversation stopped: turn too large",
		AttentionConcern:           "question waiting for your answer",
		AttentionUnpublishedTag:    "release not published",
		AttentionLowDiskSpace:      "low disk space",
		AttentionRerunPassedTest:   "test passing only on its rerun",
	}[a.Kind]
}

// The switches an AttentionHold entry can be about, as its ID names them.
// None of them is a record with an identifier of its own — each is one file
// under the product, present or absent — so the name of the switch is what
// identifies it. HoldLaunchSettings is developers held on their provider's
// launch settings, and HoldReadingGuard reviewers and reading architects held
// on their provider's guard (providerhold.go).
const (
	HoldOperator       = "operator"
	HoldIntake         = "intake"
	HoldCapacity       = "capacity"
	HoldLaunchSettings = "launch-settings"
	HoldReadingGuard   = "reading-guard"
)

// Mover is who has to act next on one thing waiting: the operator, one of the
// harness's roles, the harness itself, the forge, or nobody. It is the
// vocabulary a surface counts the attention line by, so it is a closed set of
// tokens rather than the possessive a sentence prints — the possessive is
// derived from it, below, and is the one wording every sentence on the line
// opens with.
type Mover = ownership.Mover

const (
	MoverHarness            = ownership.MoverHarness
	MoverForge              = ownership.MoverForge
	MoverProvider           = ownership.MoverProvider
	MoverNobody             = ownership.MoverNobody
	MoverUnnamed            = ownership.MoverUnnamed
	MoverProductManager     = ownership.MoverProductManager
	MoverArchitect          = ownership.MoverArchitect
	MoverDevelopmentManager = ownership.MoverDevelopmentManager
	MoverProgramManager     = ownership.MoverProgramManager
)

func MoverOf(role domain.AgentRole) Mover { return ownership.MoverOf(role) }

func Movers() []Mover { return ownership.Movers() }

// LaneReportMovers is the part of this vocabulary a program manager's lane
// report may name as what a blocker is waiting on: the roles and parts of the
// line a lane can be held up by. It is declared here, beside the vocabulary it
// narrows, so the lane report and the attention line cannot come to disagree
// about what a mover is called. The operator is not among them: what waits on
// him is a Blocked on a human entry, which carries a reason from the ownership
// registry's closed list, and a blocker naming him is refused.
func LaneReportMovers() []Mover {
	return []Mover{
		MoverProductManager,
		MoverDevelopmentManager,
		MoverArchitect,
		MoverHarness,
		MoverForge,
		MoverProvider,
	}
}

// CheckLaneReportMover refuses a token that is not one of LaneReportMovers. It
// is the one conversion from a lane report's stored token to this vocabulary,
// and it is what the lane report store and the lane report block are checked
// with.
func CheckLaneReportMover(token string) error {
	allowed := LaneReportMovers()
	for _, mover := range allowed {
		if Mover(token) == mover {
			return nil
		}
	}
	names := make([]string, 0, len(allowed))
	for _, mover := range allowed {
		names = append(names, string(mover))
	}
	return fmt.Errorf("waiting_on %q is not a mover a blocker may wait on; the movers are %s", token, strings.Join(names, ", "))
}

// Attention is one thing waiting on somebody: what kind of thing, which one,
// whose move it is, and the record itself where there is one. Whose move it is
// is never set by the code that builds an entry: every constructor passes the
// entry through resolved, which asks the ownership registry once and carries
// its whole answer, so the line, the dashboard, and the channel print one
// owner. The move is half
// the fact — a thread that says something is waiting without saying who on is
// the silence this whole surface exists to end — and the record is the other
// half a surface needs to show the thing or act on it.
//
// Exactly one of the record fields is set, the one the kind names; the rest
// are absent from the JSON. What and Whose are not fields: they are the two
// sentences derived from these, and the JSON carries them computed.
type Attention struct {
	Kind AttentionKind `json:"kind"`
	// ID is the identifier of the record the entry is about: an amendment's
	// id, a directive's, a run's, a work item's, a service's name, a recurring
	// task's name, or the
	// switch an AttentionHold entry names. It is empty on the two entries that
	// are about a set rather than a record — the report pile and held work —
	// and on the stall and the outage it is the stall's reason and the
	// outage's cause, which is what identifies each of those — save a diverged
	// target's stall, keyed to its branch as `diverged-target:<branch>`, since
	// two branches can be diverged at once.
	ID string `json:"id,omitempty"`
	// Mover is the owner the ownership registry resolved, kept as its own field
	// because it is what every surface counts the line by.
	Mover Mover `json:"mover"`
	// Ownership is the registry's whole answer: the owner, the closed-list
	// reason where the owner is the operator, the act that ends the entry, and
	// what that act needs.
	Ownership ownership.Answer `json:"ownership"`
	// WorkItemID is the admitted work item the entry is about, where it is
	// about one: the carried item itself, the item a run was carrying, the
	// item an amendment's proposer was working on.
	WorkItemID string `json:"work_item_id,omitempty"`

	// Amendment is the proposed change whole, on an AttentionAmendment entry:
	// the target document, its kind and owner, the proposer's role, agent,
	// where it was proposed, and work item, the change, and why.
	Amendment *amendment.Proposal `json:"amendment,omitempty"`
	// ProposedInConversation is the conversation an AttentionAmendment entry's
	// change was proposed in, and empty where it was proposed in a run: the
	// proposal's own run_id holds either (amendment.Proposal.RaisedIn), and no
	// surface tells the two apart for itself.
	ProposedInConversation string `json:"proposed_in_conversation,omitempty"`
	// Directive is the unresolved directive whole, on an AttentionDirective
	// entry.
	Directive *directive.Directive `json:"directive,omitempty"`
	// OperatorHold, IntakeHold, and CapacityHold are the switch an
	// AttentionHold entry is about, one of them set to match the ID.
	OperatorHold *runstate.OperatorHold `json:"operator_hold,omitempty"`
	IntakeHold   *runstate.IntakeHold   `json:"intake_hold,omitempty"`
	CapacityHold *CapacityHold          `json:"capacity_hold,omitempty"`
	// ProviderHold is the hold on one provider's developers, or on its
	// reviewers and reading architects, on an AttentionHold entry whose ID is
	// HoldLaunchSettings or HoldReadingGuard; the ID says which.
	ProviderHold *runstate.LaunchSettingsHold `json:"provider_hold,omitempty"`
	// Outage is the provider's outage record, on an AttentionOutage entry.
	Outage *runstate.ProviderOutage `json:"outage,omitempty"`
	// LoginCommand is the command that logs the refused account in again, on
	// an AttentionOutage entry about a lapsed login, where the reading could
	// name one.
	LoginCommand string `json:"login_command,omitempty"`
	// Stall is the stall as the not-startable line derived it, on an
	// AttentionStall entry.
	Stall *Stall `json:"stall,omitempty"`
	// Reports is how the pile stands, on an AttentionReports entry.
	Reports *report.Pile `json:"reports,omitempty"`
	// UnreadReports says an AttentionReports entry is on the line because some
	// of the pile's reports reach no pass at all, the Lead Product Manager's
	// included, rather than because its oldest has waited a week; it is put
	// there at once (docs/designs/reports-nobody-reads.md, Decision 3).
	UnreadReports bool `json:"unread_reports,omitempty"`
	// AmendmentQueue is how the queue of proposed changes stands, on an
	// AttentionAmendmentQueue entry, and OldestProposal the undecided proposal
	// that has waited longest, whose decider is whose move the queue is.
	AmendmentQueue *amendment.Queue    `json:"amendment_queue,omitempty"`
	OldestProposal *amendment.Proposal `json:"oldest_proposal,omitempty"`
	// Service is the supervisor's record of the part it left down, on an
	// AttentionDegradedService entry.
	Service *runstate.SupervisedChild `json:"service,omitempty"`
	// FailingTask is the task, its cause, and how many firings in a row, on an
	// AttentionFailingTask entry; the task is the ID.
	FailingTask *FailingTask `json:"failing_task,omitempty"`
	// ConfigMismatch is the part, its build, and the keys it cannot read, on an
	// AttentionConfigMismatch entry; the running instance is the ID.
	ConfigMismatch *runstate.ConfigMismatch `json:"config_mismatch,omitempty"`
	// ServiceCopies is every running copy of the part, each with its process,
	// build, and start, on an AttentionServiceCopies entry; the part is the ID.
	ServiceCopies *ServiceCopies `json:"service_copies,omitempty"`
	// OwedStep is where the run stopped, on an AttentionOwedStep entry; the
	// run is the ID and its item is WorkItemID.
	OwedStep *OwedStep `json:"owed_step,omitempty"`
	// Publication is the promotion and what the forge holds of it, on an
	// AttentionPublication entry; the run is the ID and its item is
	// WorkItemID.
	Publication *Publication `json:"publication,omitempty"`
	// HeldWork is which wait and how many items are in it, on an
	// AttentionHeldWork entry.
	HeldWork *HeldWork `json:"held_work,omitempty"`
	// Executor is the marker that hands the item to a conversation, on an
	// AttentionCarriedItem entry; the item is WorkItemID.
	Executor domain.WorkItemExecutor `json:"executor,omitempty"`
	// OperatorAction is the finding whole, on an AttentionOperatorAction entry;
	// its key is the ID.
	OperatorAction *OperatorAction `json:"operator_action,omitempty"`
	// Report is the report whole, on an AttentionAddressedReport entry; its
	// identifier is the ID.
	Report *report.Report `json:"report,omitempty"`
	// PassedOver is how many of the role's passes were shown the report and
	// said nothing about it, on an AttentionAddressedReport entry, where enough
	// did for the entry to say so.
	PassedOver *PassedOver `json:"passed_over,omitempty"`
	// ProductDecision is the Lead Product Manager's decision whole, on an
	// AttentionProductDecision entry; the run it is about is the ID and its item
	// is WorkItemID.
	ProductDecision *triage.ProductDecision `json:"product_decision,omitempty"`
	// HumanGate is the step the item reserves for a person, on an
	// AttentionHumanGate entry; the item is WorkItemID.
	HumanGate *HumanGateWait `json:"human_gate,omitempty"`
	// UntracedPass is the pass and the findings it left no trace of, on an
	// AttentionUntracedPass entry; the task is the ID.
	UntracedPass *UntracedPass `json:"untraced_pass,omitempty"`
	// FactoryStall is how long the factory has done nothing, its last success,
	// and what each pass failed on, on an AttentionFactoryStall entry.
	FactoryStall *FactoryStall `json:"factory_stall,omitempty"`
	// TrackerListings is how the tracker's listings stand, on an
	// AttentionTrackerUnanswered entry: since when they have failed, how many,
	// and what the latest said.
	TrackerListings *runstate.TrackerListings `json:"tracker_listings,omitempty"`
	// ForgeCertificate is the supervisor whose forge checks all fail on the
	// system certificate store, since when, how many, and what the latest said,
	// on an AttentionForgeCertificate entry.
	ForgeCertificate *runstate.ForgeCertificateFailure `json:"forge_certificate,omitempty"`
	// UnpublishedTag is the release tag with no published release, how its
	// release run ended, and what the harness asked of GitHub, on an
	// AttentionUnpublishedTag entry; the tag is the ID.
	UnpublishedTag *runstate.UnpublishedReleaseTag `json:"unpublished_tag,omitempty"`
	// LowDiskSpace is the disk under the warning level, its free space, and the
	// factory's latest figures, on an AttentionLowDiskSpace entry; the disk,
	// named by the folders it holds, is the ID.
	LowDiskSpace *LowDiskSpace `json:"low_disk_space,omitempty"`
	// RerunPassedTest is the test, its file, how many times it failed and then
	// passed on its rerun, and when it last did, on an AttentionRerunPassedTest
	// entry; the test's name and file are the ID.
	RerunPassedTest *RerunPassedTest `json:"rerun_passed_test,omitempty"`
	// UnrunCheck is the check, how many changes in a row it could not run on,
	// since when, and its latest reason, on an AttentionUnrunCheck entry; the
	// check's command is the ID.
	UnrunCheck *UnrunCheck `json:"unrun_check,omitempty"`
	// DegradedCapacity is the account, the window as the provider last reported
	// it, and the threshold it is past, on an AttentionCapacityDegraded entry.
	DegradedCapacity *DegradedCapacity `json:"degraded_capacity,omitempty"`
	// KeptHeavyCheck is the place and the permit holding it, on an
	// AttentionKeptHeavyCheck entry; the permit is the ID.
	KeptHeavyCheck *KeptHeavyCheck `json:"kept_heavy_check,omitempty"`
	// QueueOverdue is the merge queue entry, its step and since when, and
	// what it waits on, on an AttentionMergeQueueOverdue entry; the entry is
	// the ID.
	QueueOverdue *QueueEntryOverdue `json:"merge_queue_overdue,omitempty"`
	// EpicStep is the step an open epic waits on that its role's passes ran
	// out on, on an AttentionEpicStepNotTaken entry; the event's key is the ID.
	EpicStep *EpicStepNotTaken `json:"epic_step_not_taken,omitempty"`
	// TurnTooLarge is the conversation and its refused turns, on an
	// AttentionTurnTooLarge entry; the conversation is the ID.
	TurnTooLarge *ConversationTurnTooLarge `json:"turn_too_large,omitempty"`
	// LaneHumanBlock is the program manager's entry and the instance that wrote
	// it, on an AttentionLaneHumanBlock entry.
	LaneHumanBlock *LaneHumanBlock `json:"blocked_on_a_human,omitempty"`
	// DocumentApproval is the waiting document, the role and conversation that
	// wrote it, and since when, on an AttentionDocumentApproval entry; the
	// conversation and the document's identifier there are the ID.
	DocumentApproval *DocumentApproval `json:"document_approval,omitempty"`
	// Concern is the unanswered concern, the role and conversation that raised
	// it, and the answers it offered, on an AttentionConcern entry; the
	// conversation and the concern's identifier there are the ID.
	Concern *ConcernWait `json:"concern,omitempty"`
	// UnreadableRun is the run record that would not read, its file, and what
	// refused it, on an AttentionUnreadableRun entry; the run is the ID.
	UnreadableRun *UnreadableRun `json:"unreadable_run,omitempty"`
	// CapacityBlocked is the run or the conversation parked or held on the
	// provider's capacity, on an AttentionCapacityBlocked entry; the run or the
	// conversation is the ID, and a run's item is WorkItemID.
	CapacityBlocked *CapacityBlockedEntry `json:"capacity_blocked,omitempty"`

	// OutsideEpics marks an entry the Blocked list put in its group for work
	// outside every open epic while epic mode is on (blockedgroups.go). Such
	// work is not counted as waiting on anybody: every surface leaves it out
	// of the counts by owner and says its count once, beside that group's name.
	OutsideEpics bool `json:"outside_epics,omitempty"`

	// titles is what the tracker calls each item, set by the reading that
	// assembled the entry, so the line a person reads names every item beside
	// its title. It is not a field of the record: What and Whose are derived
	// from the fields alone, and the titled sentences are carried beside them.
	titles *WorkItemTitles
}

// CitedWhat is What with every work item it names shown beside its priority,
// labels, and title.
func (a Attention) CitedWhat() string {
	return a.titles.CiteKnowing(a.What(), a.WorkItemID)
}

// CitedWhose is Whose with every work item it names shown with its priority, labels, and title.
func (a Attention) CitedWhose() string {
	return a.titles.CiteKnowing(a.Whose(), a.WorkItemID)
}

// HandSays is a role's decision that needs the operator's hand as the line
// under its head says it — the role that decided, what to type, and the item
// that ends the need — and empty on every other entry.
func (a Attention) HandSays() string {
	if !a.Ownership.NeedsHand() {
		return ""
	}
	return a.Ownership.Hand.Says(a.Mover)
}

// CitedHand is HandSays with the item that ends the need, and every other
// work item it names, shown with its priority, labels, and title.
func (a Attention) CitedHand() string {
	says := a.HandSays()
	if says == "" {
		return ""
	}
	return a.titles.CiteKnowing(says, a.WorkItemID, a.Ownership.Hand.ClosedBy)
}

// HandEnds is the item whose landing ends the need, named in the operator's
// form, and empty where the entry carries no hand or no item closes the gap.
func (a Attention) HandEnds() string {
	if !a.Ownership.NeedsHand() || a.Ownership.Hand.ClosedBy == "" {
		return ""
	}
	return a.titles.Name(a.Ownership.Hand.ClosedBy)
}

// LacksClosingItem reports a role's decision that needs the operator's hand
// where no work item is admitted to give the harness the capability it lacks.
// A hand the project's approval setting makes is not one: no item would end
// it, and changing the setting does. Such an entry is also the Lead Product Manager's to admit a defect for, as
// the ownership design says, because nothing else would ever take it off his
// line (orchestrator/missingcapability.go).
func (a Attention) LacksClosingItem() bool {
	return a.Ownership.NeedsHand() && a.Ownership.Hand.ClosedBy == "" && a.Ownership.Hand.Setting == ""
}

// HandKey identifies a role's decision that needs the operator's hand by the
// entry and the capability it lacks, and is empty on every other entry. It is
// what the Lead Product Manager's report about a missing capability is filed
// under, so one entry is reported once however many passes read it.
func (a Attention) HandKey() string {
	if !a.Ownership.NeedsHand() {
		return ""
	}
	return string(a.Kind) + ":" + a.ID + ":" + string(a.Ownership.Hand.Need)
}

// Named reports an entry the attention line prints by name wherever it falls
// and never counts into "and N things not named here": a finding only the
// operator can act on, a critical report waiting on a role, a repeatedly
// failing product pass, a hold the brake placed, and the provider answering
// nobody. A line that folds those into a remainder has told him nothing, and
// nothing telling him is the month
// one class of finding once waited and the two hours the brake once stood.
func (a Attention) Named() bool {
	switch a.Kind {
	case AttentionOperatorAction, AttentionLaneHumanBlock, AttentionOutage:
		return true
	case AttentionAddressedReport:
		return a.Report != nil && a.Report.Severity == report.SeverityCritical
	case AttentionFailingTask:
		return a.FailingTask != nil && a.FailingTask.ProductPass
	case AttentionHold:
		return a.IntakeHold != nil && a.IntakeHold.HeldBy == runstate.IntakeHolderBrake || a.ProviderHold != nil
	}
	return false
}

// OwedStep carries the finished run's remaining cleanup or merge settlement,
// including the last recorded check reading. The run and item are on the entry.
type OwedStep struct {
	ReconcileFindings []runstate.ReconcileFinding `json:"reconcile_findings,omitempty"`
	Status            runstate.Status             `json:"status"`
	Phase             runstate.Phase              `json:"phase,omitempty"`
	// SchedulingWaitClearFailure is the clearing of the scheduler's kept reason
	// for the item, which the run's start could not write and reconcile retries.
	SchedulingWaitClearFailure string `json:"scheduling_wait_clear_failure,omitempty"`
	// MergeQueueNoteOwed is the note recording the merge queue admission, which
	// the run could not write on its item and reconcile writes; the change waits
	// in the queue meanwhile.
	MergeQueueNoteOwed *runstate.MergeQueueNoteOwed `json:"merge_queue_note_owed,omitempty"`
	// EndedAt is when the run ended, which is when the step began to be owed.
	// It is absent on a record that names no ending.
	EndedAt                    time.Time                  `json:"ended_at,omitzero"`
	PullRequest                *runstate.PullRequest      `json:"pull_request,omitempty"`
	MergeDrop                  *runstate.MergeDrop        `json:"merge_drop,omitempty"`
	TargetBranch               string                     `json:"target_branch,omitempty"`
	CleanupFailure             string                     `json:"cleanup_failure,omitempty"`
	LandingChecks              *runstate.LandingChecks    `json:"landing_checks,omitempty"`
	CompletionRecordingFailure string                     `json:"completion_recording_failure,omitempty"`
	ConfigComparison           *runstate.ConfigComparison `json:"config_comparison,omitempty"`
	// CleanupHandedOn says a clean-up of this run was handed to the development
	// manager after failing the same way on three maintenance passes in a row,
	// and she has not stopped it, which makes the entry hers (problems.go).
	CleanupHandedOn bool `json:"cleanup_handed_on,omitempty"`
}

// queuedMerge excludes an obsolete publication without discarding the run's
// independent landing or cleanup obligations or the publication's history.
func (s *OwedStep) queuedMerge() *runstate.PullRequest {
	if s == nil || s.PullRequest == nil || !s.PullRequest.MergeQueued || s.PullRequest.Superseded != "" || s.PullRequest.HandedBack != nil {
		return nil
	}
	return s.PullRequest
}

// Publication is a promotion the forge has not published: where it was
// promoted to, the branch that carries it, the pull request the forge holds
// for it where the record holds one, and the drop where the forge dropped its
// merge. Which of the four movers it waits on is read off these.
type Publication struct {
	ReconcileFindings []runstate.ReconcileFinding `json:"reconcile_findings,omitempty"`
	// TargetBranch is empty where the record holds no integration to read it
	// from; the sentence says so rather than the field carrying a placeholder.
	TargetBranch string                `json:"target_branch,omitempty"`
	Branch       string                `json:"branch"`
	PullRequest  *runstate.PullRequest `json:"pull_request,omitempty"`
	MergeDrop    *runstate.MergeDrop   `json:"merge_drop,omitempty"`
	// Unarmed is a request nothing ever asked the forge to merge
	// (runstate.State.PublicationUnasked), which is the development manager's to
	// decide rather than a person's to merge by hand. One the forge has closed
	// is offered only the re-run.
	Unarmed bool `json:"unarmed,omitempty"`
	// EndedAt is when the run that promoted it ended, which is when the
	// publication was left outstanding: the run ends with it unsettled. It is
	// absent on a record that names no ending.
	EndedAt time.Time `json:"ended_at,omitzero"`
	// PersonMerge is set on a change published for a person to merge, which
	// the project's merge setting leaves to that person rather than the forge
	// or the harness (runstate.State.WaitingForPersonMerge).
	PersonMerge *runstate.PersonMerge `json:"person_merge,omitempty"`
	// CleanupHandedOn is the owed step's field of the same name.
	CleanupHandedOn bool `json:"cleanup_handed_on,omitempty"`
}

// HumanGateWait is one step an admitted item reserves for a person: the gate's
// name and what the person has to do, as the item's author declared them — or,
// where nothing could read the declaration, why not. Exactly one of the two
// shapes is set.
type HumanGateWait struct {
	Gate       string `json:"gate,omitempty"`
	Statement  string `json:"statement,omitempty"`
	Unreadable string `json:"unreadable,omitempty"`
}

// GateRecordCommand is the whole command a person types to record that they
// took the step named step on subject, with every flag `yoyo gate record`
// requires, so a surface that names the act names one the command accepts.
func GateRecordCommand(step, subject string) string {
	return fmt.Sprintf("yoyo gate record %s --for %s --by <you> --did \"<what you did>\"", step, subject)
}

// HeldWait is which of the two waits held work is in.
type HeldWait string

const (
	// HeldAwaitingDecision is a stoppage the development manager has still to
	// decide about.
	HeldAwaitingDecision HeldWait = "decision"
	// HeldAwaitingCarryOut is a decision she recorded that the harness has
	// still to act on.
	HeldAwaitingCarryOut HeldWait = "carry-out"
	// HeldAwaitingWork is a stoppage she decided to wait on unfinished admitted
	// work for, which comes back to her once that work is closed.
	HeldAwaitingWork HeldWait = "work"
	// HeldAwaitingTime is a stoppage the development manager decided to leave
	// until a set time, which comes back to them once that time has come.
	HeldAwaitingTime HeldWait = "time"
	// HeldAwaitingNamedEpics is a decision she recorded that the harness carries
	// out once the epics the operator named let its item start.
	HeldAwaitingNamedEpics HeldWait = "named-epics"
	// HeldAwaitingDesign is one item carrying the needs-design label, waiting on
	// the architect's design (docs/designs/needs-design-gate.md, "Showing the
	// wait"). Unlike the other waits it is one entry per item, with since when
	// and the item's priority, because how long each has waited is the point.
	HeldAwaitingDesign HeldWait = "design"
	// HeldAwaitingRelease is the work in the named epics held only by parked
	// items while developer slots have had nothing to start past the idle
	// limit: a stall the Lead Product Manager ends by releasing them
	// (epicparked.go). The entry carries the stall.
	HeldAwaitingRelease HeldWait = "release"
)

// HeldWork is how many admitted items are in one of the waits. On a design
// wait it is the one item the entry's WorkItemID names, with Since, Waited, and
// Priority set; on a wait for other work it is the one item, with WaitsOn.
type HeldWork struct {
	Awaiting HeldWait `json:"awaiting"`
	Count    int      `json:"count"`
	// WaitsOn is the unfinished item the development manager decided the
	// stopped item waits for, on a one-item wait for other work.
	WaitsOn string `json:"waits_on,omitempty"`
	// Since is when the harness first saw the item carrying the label, and
	// Waited how long before the reading that was; both are absent where the
	// harness has no record of when.
	Since  *time.Time    `json:"since,omitempty"`
	Waited time.Duration `json:"waited,omitempty"`
	// Priority is the item's priority as the tracker holds it.
	Priority *int `json:"priority,omitempty"`
	// ParkedStall is the stall on a release wait, naming each parked item.
	ParkedStall *EpicParkedStall `json:"parked_stall,omitempty"`
}

// parkedStall is the stall on parked epic work an entry is, or nil.
func (a Attention) parkedStall() *EpicParkedStall {
	if a.Kind != AttentionHeldWork || a.HeldWork == nil || a.HeldWork.Awaiting != HeldAwaitingRelease {
		return nil
	}
	return a.HeldWork.ParkedStall
}

// What is the thing waiting, as the terminal prints it: derived from the
// entry's record, never stored.
func (a Attention) What() string {
	switch a.Kind {
	case AttentionHold:
		switch {
		case a.OperatorHold != nil:
			return fmt.Sprintf("all harness activity is held, since %s",
				localMoment(a.OperatorHold.HeldAt))
		case a.IntakeHold != nil:
			what := fmt.Sprintf("intake is held, since %s: %s",
				localMoment(a.IntakeHold.HeldAt), singleLine(intakeClause(*a.IntakeHold), maxRefusalBytes))
			// The brake's hold names the runs that tripped it, each with its item
			// and what stopped it: on 2026-09-19 the line said only that intake
			// was held, and finding which three runs had stopped it was the
			// operator's to do.
			if a.IntakeHold.Brake != nil && len(a.IntakeHold.Brake.Blocked) > 0 {
				what += "; tripped by " + singleLine(strings.Join(a.IntakeHold.Brake.Entries(), "; "), maxBrakeEntriesBytes)
			}
			return what
		case a.CapacityHold != nil:
			what := "every role is held by the provider's usage limit, since " + localMoment(a.CapacityHold.Since)
			if !a.CapacityHold.ResetsAt.IsZero() {
				what += ", until " + localMoment(a.CapacityHold.ResetsAt)
			}
			return what
		case a.ProviderHold != nil:
			return providerHoldWhat(a.ID, *a.ProviderHold)
		}
	case AttentionDirective:
		if a.Directive != nil {
			return fmt.Sprintf("directive %s is unresolved: %s",
				a.Directive.ID, singleLine(a.Directive.Unresolved, maxRefusalBytes))
		}
	case AttentionAmendment:
		if a.Amendment != nil {
			return fmt.Sprintf("a change to %s is proposed and undecided (%s)", a.Amendment.Artifact, a.Amendment.ID)
		}
	case AttentionOwedStep:
		if step := a.OwedStep; step != nil {
			if step.SchedulingWaitClearFailure != "" {
				return fmt.Sprintf("the old scheduling reason for %s could not be cleared: %s", a.WorkItemID, step.SchedulingWaitClearFailure)
			}
			if owed := step.MergeQueueNoteOwed; owed != nil {
				return fmt.Sprintf("the approved change for %s waits in the merge queue, but %s", a.WorkItemID, owed.Describe())
			}
			if len(step.ReconcileFindings) > 0 {
				return reconcileFindingWhat(a.WorkItemID, step.ReconcileFindings)
			}
			if pr := step.queuedMerge(); pr != nil {
				what := fmt.Sprintf("merge of pull request %d for %s is queued", pr.Number, a.WorkItemID)
				if pr.Merged {
					what = fmt.Sprintf("merge of pull request %d for %s needs confirmation", pr.Number, a.WorkItemID)
				}
				if pr.Checks != nil {
					what += "; " + pr.Checks.Describe(step.TargetBranch)
				}
				return what
			}
			// A dropped merge is a separate publication decision; this entry
			// describes only the run's remaining cleanup or completion.
			if step.LandingChecks != nil && !step.LandingChecks.Finished() {
				return fmt.Sprintf("landing checks for %s ended without a recorded result; their checkout needs cleanup", a.WorkItemID)
			}
			if c := step.ConfigComparison; c != nil && c.Pending {
				what := fmt.Sprintf("the configuration comparison for %s has not reached its work item", a.WorkItemID)
				if c.DeliveryFailure != "" {
					what += ": " + c.DeliveryFailure
				}
				return what
			}
			if step.Phase != runstate.PhaseCleaningUp && step.Phase != runstate.PhaseComplete {
				return fmt.Sprintf("completion of %s is not recorded; its work item needs settlement and its branch and worktree need cleanup", a.WorkItemID)
			}
			if step.CompletionRecordingFailure != "" {
				return fmt.Sprintf("completion of %s could not be recorded: %s", a.WorkItemID, step.CompletionRecordingFailure)
			}
			what := fmt.Sprintf("cleanup of the branch and worktree for %s is not finished", a.WorkItemID)
			if step.CleanupFailure != "" {
				what += ": " + step.CleanupFailure
			}
			return what
		}
	case AttentionPublication:
		if a.Publication != nil {
			if len(a.Publication.ReconcileFindings) > 0 {
				return reconcileFindingWhat(a.WorkItemID, a.Publication.ReconcileFindings)
			}
			if wait := a.Publication.PersonMerge; wait != nil {
				what := a.WorkItemID + " is " + wait.Says()
				if a.Publication.PullRequest != nil && a.Publication.PullRequest.URL != "" {
					what += " " + a.Publication.PullRequest.URL
				}
				if wait.UpdateRefused != "" {
					what += "; " + wait.UpdateRefused
				}
				return what
			}
			target := a.Publication.TargetBranch
			if target == "" {
				target = "an unrecorded target"
			}
			if a.Publication.PullRequest == nil {
				return fmt.Sprintf("run %s promoted %s into %s and its record holds no pull request for branch %s, so nothing has asked the forge to merge it",
					a.ID, a.WorkItemID, target, a.Publication.Branch)
			}
			if a.Publication.MergeDrop != nil && !a.Publication.PullRequest.MergeQueued {
				return fmt.Sprintf("merge of pull request %d for %s was dropped by the forge: %s", a.Publication.PullRequest.Number, a.WorkItemID, a.Publication.MergeDrop.Reason)
			}
			what := fmt.Sprintf("run %s promoted %s into %s and the forge has not published it: pull request #%d %s",
				a.ID, a.WorkItemID, target, a.Publication.PullRequest.Number, a.Publication.PullRequest.URL)
			// The checks the last sweep read ride on the line, because a merge the
			// forge is holding says nothing about whether it will land.
			if checks := a.Publication.PullRequest.Checks; checks != nil {
				what += "; " + checks.Describe(a.Publication.TargetBranch)
			}
			if waiting := a.Publication.PullRequest.TargetRed; waiting != nil && !a.Publication.PullRequest.MergeQueued {
				what += "; it " + waiting.Describe()
			}
			return what
		}
	case AttentionOutage:
		if a.Outage != nil {
			return a.Outage.Says()
		}
	case AttentionReports:
		if a.Reports != nil && a.UnreadReports {
			if says := a.Reports.UnreachedSays(); says != "" {
				return says
			}
		}
		if a.Reports != nil {
			return a.Reports.Describe()
		}
	case AttentionAmendmentQueue:
		if a.AmendmentQueue != nil {
			return a.AmendmentQueue.Describe()
		}
	case AttentionStall:
		if a.Stall != nil {
			what := a.Stall.Says
			// The provider answering nobody, a diverged target, and a session
			// draining past its bound already say since when in their own
			// sentences; the two session states do not, and how
			// long a queue has been unpulled is half of what makes it worth acting
			// on.
			if a.Stall.Reason != ReasonProviderAway && a.Stall.Reason != ReasonDivergedTarget && a.Stall.Reason != ReasonDrainOverrun && !a.Stall.Since.IsZero() {
				what += ", since " + localMoment(a.Stall.Since)
			}
			return what
		}
	case AttentionDegradedService:
		if a.Service != nil {
			return fmt.Sprintf("the %s service is degraded: %s", a.Service.Service, singleLine(a.Service.Reason, maxRefusalBytes))
		}
	case AttentionConfigMismatch:
		if a.ConfigMismatch != nil {
			return a.ConfigMismatch.Says()
		}
	case AttentionServiceCopies:
		if a.ServiceCopies != nil {
			return a.ServiceCopies.Says()
		}
	case AttentionFailingTask:
		if a.FailingTask != nil {
			return a.FailingTask.Says()
		}
	case AttentionHeldWork:
		if stall := a.parkedStall(); stall != nil {
			return stall.Says()
		}
		if a.HeldWork != nil && a.HeldWork.Awaiting == HeldAwaitingDesign {
			return a.HeldWork.designWaitSays(a.WorkItemID)
		}
		if a.HeldWork != nil && a.HeldWork.Awaiting == HeldAwaitingWork && a.HeldWork.WaitsOn != "" {
			return fmt.Sprintf("%s waits on %s, which is not finished; the development manager decided its stopped run waits for it", a.WorkItemID, a.HeldWork.WaitsOn)
		}
		if a.HeldWork != nil {
			counted := count(a.HeldWork.Count, "admitted item")
			if a.HeldWork.Awaiting == HeldAwaitingCarryOut {
				return fmt.Sprintf("%s %s carry-out of a decision already recorded", counted, awaits(a.HeldWork.Count))
			}
			return fmt.Sprintf("%s %s the development manager's decision", counted, awaits(a.HeldWork.Count))
		}
	case AttentionCarriedItem:
		return fmt.Sprintf("%s is admitted for %q rather than a developer run", a.WorkItemID, a.Executor)
	case AttentionOperatorAction:
		if a.OperatorAction != nil {
			return a.OperatorAction.Says()
		}
	case AttentionAddressedReport:
		if a.Report != nil {
			return addressedAttentionSays(a)
		}
	case AttentionHumanGate:
		if a.HumanGate != nil {
			if a.HumanGate.Unreadable != "" {
				return fmt.Sprintf("%s declares a step only a person can take that nothing could read: %s",
					a.WorkItemID, singleLine(a.HumanGate.Unreadable, maxRefusalBytes))
			}
			return fmt.Sprintf("%s waits on the step %q, which only a person can take: %s", a.WorkItemID, a.HumanGate.Gate,
				singleLine(a.HumanGate.Statement, maxRefusalBytes))
		}
	case AttentionProductDecision:
		if a.ProductDecision != nil {
			return fmt.Sprintf("%s while run %s is in flight, decided by %s: %s",
				a.ProductDecision.Says(a.WorkItemID), a.ID, a.ProductDecision.DecidedBy, singleLine(a.ProductDecision.Reason, maxRefusalBytes))
		}
	case AttentionUntracedPass:
		if a.UntracedPass != nil {
			return a.UntracedPass.Says()
		}
	case AttentionFactoryStall:
		if a.FactoryStall != nil {
			return a.FactoryStall.Says()
		}
	case AttentionTrackerUnanswered:
		if a.TrackerListings != nil {
			// What the latest listing said is cut to a line; the record carries it
			// whole.
			said := *a.TrackerListings
			said.Latest = singleLine(said.Latest, maxRefusalBytes)
			return said.Says()
		}
	case AttentionForgeCertificate:
		if a.ForgeCertificate != nil {
			return a.ForgeCertificate.Says()
		}
	case AttentionUnpublishedTag:
		if a.UnpublishedTag != nil {
			return a.UnpublishedTag.Says()
		}
	case AttentionLowDiskSpace:
		if a.LowDiskSpace != nil {
			return a.LowDiskSpace.Says()
		}
	case AttentionUnrunCheck:
		if a.UnrunCheck != nil {
			return a.UnrunCheck.Says()
		}
	case AttentionRerunPassedTest:
		if a.RerunPassedTest != nil {
			return a.RerunPassedTest.Says()
		}
	case AttentionCapacityDegraded:
		if a.DegradedCapacity != nil {
			return a.DegradedCapacity.Says()
		}
	case AttentionKeptHeavyCheck:
		if a.KeptHeavyCheck != nil {
			return a.KeptHeavyCheck.Says()
		}
	case AttentionMergeQueueOverdue:
		if a.QueueOverdue != nil {
			return a.QueueOverdue.Says()
		}
	case AttentionEpicStepNotTaken:
		if a.EpicStep != nil {
			return a.EpicStep.Says()
		}
	case AttentionTurnTooLarge:
		if a.TurnTooLarge != nil {
			return a.TurnTooLarge.Says()
		}
	case AttentionLaneHumanBlock:
		if a.LaneHumanBlock != nil {
			return a.LaneHumanBlock.Says()
		}
	case AttentionDocumentApproval:
		if a.DocumentApproval != nil {
			return a.DocumentApproval.Says()
		}
	case AttentionConcern:
		if a.Concern != nil {
			return a.Concern.Says()
		}
	case AttentionUnreadableRun:
		if a.UnreadableRun != nil {
			return a.UnreadableRun.Says()
		}
	case AttentionCapacityBlocked:
		if a.CapacityBlocked != nil {
			return a.CapacityBlocked.Says()
		}
	}
	// An entry whose record is missing is still said rather than printed
	// blank: a blank line on the attention line is the confident emptiness
	// this package refuses everywhere else.
	return strings.TrimSpace(string(a.Kind)+" "+a.ID) + " is waiting and its record was not carried"
}

// Whose is whose move it is and what settles it, as the terminal prints it. It
// opens with the mover's possessive on every kind, so a surface counting the
// line by Mover and a reader of the sentence agree on who has to act; a test
// holds every kind to that.
func (a Attention) Whose() string {
	switch a.Kind {
	case AttentionHold:
		switch {
		case a.OperatorHold != nil:
			return Stall{Reason: ReasonOperatorHold}.Whose()
		case a.IntakeHold != nil:
			return intakeHoldWhose(*a.IntakeHold, a.Ownership)
		case a.CapacityHold != nil:
			return a.CapacityHold.whose(a.Mover)
		case a.ProviderHold != nil:
			return providerHoldWhose(a.ID, a.Mover)
		}
	case AttentionDirective:
		return a.Mover.Possessive() + " — the work it affects waits until `yoyo directive resolve` settles it"
	case AttentionAmendment:
		if a.Mover.IsOperator() {
			return a.Mover.Possessive() + " — a change of fundamental intent; `yoyo amendment approve|decline` decides it, and nothing reaches the document until he does"
		}
		return a.Mover.Possessive() + " — decided from its conversation with the amendment action, and the operator is told afterwards; nothing reaches the document until it is decided"
	case AttentionOwedStep:
		if step := a.OwedStep; step != nil {
			if step.CleanupHandedOn && a.Mover == MoverDevelopmentManager {
				return handedOnCleanupWhose(a.Mover)
			}
			if step.SchedulingWaitClearFailure != "" {
				return a.Mover.Possessive() + " — the old reason this item had not started could not be removed; the run went ahead and `yoyo reconcile` will remove it"
			}
			if step.MergeQueueNoteOwed != nil {
				return a.Mover.Possessive() + " — nothing is stopped: the queue lands the change or hands it back as it would have, and `yoyo reconcile` writes the note on the item"
			}
			if len(step.ReconcileFindings) > 0 {
				return reconcileFindingWhose(a.Mover, step.ReconcileFindings)
			}
			if pr := step.queuedMerge(); pr != nil {
				if pr.Checks != nil && pr.Checks.Red() {
					checks := pr.Checks
					if checks.AwaitingRerun() {
						return a.Mover.Possessive() + " — the forge has not yet started the job rerun the harness requested; `yoyo reconcile` leaves the merge queued and reads the jobs again, without spending another rerun"
					}
					if checks.FailedInTheJob() && checks.Reruns < runstate.MaxCheckReruns {
						return fmt.Sprintf("%s — `yoyo reconcile` asks the forge to run the jobs it cancelled, timed out, or could not start again (%d of %d reruns on this head), leaving the merge queued; if the forge refuses, the harness withdraws the merge to update its head or return it for repair", a.Mover.Possessive(), checks.Reruns+1, runstate.MaxCheckReruns)
					}
					if checks.FailedInTheJob() {
						return a.Mover.Possessive() + " — the job rerun limit on this head is spent; `yoyo reconcile` withdraws the merge to update a head behind its target or return the change to the development manager"
					}
					return a.Mover.Possessive() + " — `yoyo reconcile` reads the failed checks and withdraws the merge to update its head, wait for a target fix, or return the change for repair"
				}
				return a.Mover.Possessive() + " — `yoyo reconcile` confirms the forge's merge and finishes the run's cleanup once it lands"
			}
			if step.LandingChecks != nil && !step.LandingChecks.Finished() {
				return a.Mover.Possessive() + " — `yoyo reconcile` records the interrupted landing as unverified and removes its checkout"
			}
			if step.ConfigComparison != nil && step.ConfigComparison.Pending {
				return a.Mover.Possessive() + " — `yoyo reconcile` delivers the saved configuration comparison to the work item and finishes any remaining cleanup"
			}
			if step.Phase != runstate.PhaseCleaningUp && step.Phase != runstate.PhaseComplete || step.CompletionRecordingFailure != "" {
				return a.Mover.Possessive() + " — `yoyo reconcile` settles the work item, finishes cleanup, and records completion"
			}
			return a.Mover.Possessive() + " — `yoyo reconcile` finishes the run's cleanup and records it"
		}
	case AttentionPublication:
		if a.Publication != nil {
			if a.Publication.CleanupHandedOn && a.Mover == MoverDevelopmentManager {
				return handedOnCleanupWhose(a.Mover)
			}
			if len(a.Publication.ReconcileFindings) > 0 {
				return reconcileFindingWhose(a.Mover, a.Publication.ReconcileFindings)
			}
			// Four cases, and all four are settled by the same sweep once the forge
			// records the merge; each says so,
			// because that is what stops a reader going looking for a lever that
			// is not there.
			switch {
			case a.Publication.PersonMerge != nil && a.Publication.PersonMerge.UpdateRefused != "":
				return a.Mover.Possessive() + " — decide what becomes of it: a re-run of the item onto the moved target, or leaving it to the person to merge; `yoyo reconcile` still closes the item if the request merges"
			case a.Publication.PersonMerge != nil:
				return a.Mover.Possessive() + " — the project's merge setting leaves the merge to a person, and the harness never merges it; the run holds no developer slot meanwhile, and `yoyo reconcile` closes the item once the request merges, or gives it back to the Lead Product Manager with the work kept if it is closed without merging"
			case a.Publication.PullRequest == nil:
				return a.Mover.Possessive() + " — `yoyo reconcile` looks the request up on the forge by that branch, records it, and arms its merge; a forge that holds none is said on every sweep"
			case a.Publication.PullRequest.MergeQueued && a.Publication.PullRequest.Checks != nil && a.Publication.PullRequest.Checks.ReadError != "":
				return a.Mover.Possessive() + " — the next `yoyo reconcile` sweep reads the checks again; the merge stays queued while its check state is unread"
			case a.Publication.PullRequest.MergeQueued:
				if a.Publication.PullRequest.Checks != nil && a.Publication.PullRequest.Checks.Red() {
					return (Attention{Kind: AttentionOwedStep, Mover: a.Mover, OwedStep: &OwedStep{PullRequest: a.Publication.PullRequest}}).Whose()
				}
				return a.Mover.Possessive() + " — it merges once the base branch's requirements are met, and `yoyo reconcile` settles the run when it does"
			case a.Publication.PullRequest.TargetRed != nil:
				return a.Mover.Possessive() + " — the checks fail on the target itself rather than on this change, so the failure is filed as the target's and the merge waits on " + strings.Join(a.Publication.PullRequest.TargetRed.WaitingOn(), ", ") + "; once that closes the watch re-arms it on a level head that passes, or `yoyo reconcile` brings a head the fix left behind up to date, and nothing here needs a person"
			case a.Publication.MergeDrop != nil:
				return a.Mover.Possessive() + " — the forge dropped the merge: " + a.Publication.MergeDrop.Reason + "; she decides a repair, re-run, or re-arm, which the harness carries out; `yoyo reconcile` settles it once the forge records the merge" + keptChangeIfClosed
			case a.Publication.Unarmed && a.Publication.PullRequest.Closed():
				return a.Mover.Possessive() + " — nothing ever asked the forge to merge the request and the forge has closed it, so there is nothing left to arm: it is on her docket, and a re-run hands the change back for a fresh run"
			case a.Publication.Unarmed:
				return a.Mover.Possessive() + " — nothing ever asked the forge to merge the request, and it is on her docket: a re-arm has the harness arm it under the same landing checks the run's merge makes, a re-run hands the change back for a fresh run, and `yoyo reconcile` settles it once the forge records the merge" + keptChangeIfClosed
			default:
				return a.Mover.Possessive() + " — the request is on the forge unmerged and nothing is merging it: she decides a re-arm or a re-run, which the harness carries out, and `yoyo reconcile` settles it once the forge records the merge" + keptChangeIfClosed
			}
		}
	case AttentionOutage:
		if command := strings.TrimSpace(a.LoginCommand); command != "" {
			return a.Mover.Possessive() + " — log in to the provider by running `" + command + "` on the machine the harness runs on; the harness resumes on its own once it answers, and nothing is released or restarted"
		}
		if a.Outage != nil {
			return Stall{Reason: ReasonProviderAway, Cause: a.Outage.Cause}.Whose()
		}
	case AttentionReports:
		if a.UnreadReports {
			return a.Mover.Possessive() + " — reports are decided in conversation, and no recurring pass reads these here, hers included, so they wait until somebody reads them; enabling a pass for the role that handles them sends them to it"
		}
		return a.Mover.Possessive() + " — reports are decided in conversation, and a pile this old says the schedule that works it is not keeping up"
	case AttentionAmendmentQueue:
		if a.Mover.IsOperator() {
			return a.Mover.Possessive() + " — the oldest is a change of fundamental intent, decided with `yoyo amendment`; a queue this old says it has waited on him longer than any regular pass would leave it"
		}
		return a.Mover.Possessive() + " — the owning role decides proposals from its conversation, and a queue this old says the recurring pass that puts them to it is not keeping up, or none is enabled"
	case AttentionStall:
		if a.Stall != nil {
			return a.Stall.Whose()
		}
	case AttentionDegradedService:
		return a.Mover.Possessive() + " — the supervisor has stopped restarting it; fix the cause, then `yoyo stop` and `yoyo start` bring it back, or start the part by hand and the supervisor takes it back"
	case AttentionConfigMismatch:
		if a.ConfigMismatch != nil {
			return a.Mover.Possessive() + " — " + runstate.ConfigMismatchRemedy(a.ConfigMismatch.Service) + "; the entry clears once the part runs a build that reads every key"
		}
	case AttentionServiceCopies:
		return a.Mover.Possessive() + " — the supervisor collects every copy it stopped, and leaves a running copy it did not start rather than stopping a process nobody can account for; what started each extra copy is found and fixed, and the entry clears once only the supervisor's own copy runs"
	case AttentionFailingTask:
		if a.FailingTask != nil && a.FailingTask.Ownership != nil {
			return a.Mover.Possessive() + " — " + runstate.PassFailureOwnersSays(*a.FailingTask.Ownership) + "; the affected pass succeeding clears this finding"
		}
		if a.FailingTask != nil && a.FailingTask.RefusedStart {
			return a.Mover.Possessive() + " — until it starts, the documents due are not checked by it and no document header is brought up to date; the supervisor tries it again each day and after a restart, and the first pass that starts clears this"
		}
		if a.FailingTask != nil && a.FailingTask.RefusedLanding {
			return a.Mover.Possessive() + " — the documents due are still checked and revised, but no document header is brought up to date until the landing is made; each day's pass tries it again, and the first pass whose landing is not refused clears this"
		}
		if a.FailingTask != nil && a.FailingTask.Cause == runstate.PreTurnConversationUnopened {
			return a.Mover.Possessive() + " — nothing is asked of the role until its conversation opens; what stops it opening is a role no agent fills, a record that will not load, or a session somebody else holds, and the first firing that takes a turn clears this"
		}
		return a.Mover.Possessive() + " — the harness refuses what it composed for the pass, which is a defect in the harness rather than anything waiting it out will end; every firing meets the same refusal until the harness is fixed, and the first firing that takes a turn clears this"
	case AttentionHeldWork:
		if a.parkedStall() != nil {
			return a.Mover.Possessive() + " — release each parked item once what it was parked for is settled, or say why it stays parked; her pass is woken for it, and the stall clears when a developer run starts or the items are released"
		}
		if a.HeldWork != nil && a.HeldWork.Awaiting == HeldAwaitingCarryOut {
			return a.Mover.Possessive() + " — the decision is made, and what is outstanding is the harness acting on it"
		}
		if a.HeldWork != nil && a.HeldWork.Awaiting == HeldAwaitingWork && a.HeldWork.WaitsOn != "" {
			return a.Mover.Possessive() + " — once " + a.HeldWork.WaitsOn + " is closed, the harness puts the stoppage back on the development manager's list for a decision"
		}
		if a.HeldWork != nil && a.HeldWork.Awaiting == HeldAwaitingDesign {
			return a.Mover.Possessive() + " — no developer run starts the item until a document in docs/designs naming the item among the items it answers lands and the development manager, for now, removes the " + domain.NeedsDesignLabel + " label; the entry clears when the label comes off"
		}
		return a.Mover.Possessive() + " — nothing pulls a stopped item until she decides what happens to it"
	case AttentionCarriedItem:
		return a.Mover.Possessive() + " — in conversation; no run will ever be started for it"
	case AttentionOperatorAction:
		if a.OperatorAction != nil {
			if hand := a.Ownership.Hand; a.Ownership.NeedsHand() {
				return a.Mover.Possessive() + " — the decision is made and is not the operator's; the harness has no way yet of " + hand.Missing + ", so his hand carries it out: `" + hand.Types + "`; " + a.OperatorAction.Ends
			}
			if !a.Mover.IsOperator() && a.OperatorAction.ReturnedWhy != "" {
				return a.Mover.Possessive() + " — the finding names the operator, but the step it asks of him failed its check while it waited, so it is not his: " + a.OperatorAction.ReturnedWhy + "; " + a.OperatorAction.Ends
			}
			if !a.Mover.IsOperator() {
				return a.Mover.Possessive() + " — the finding names the operator, but it was handled before a handling had to say why a person must act, and it gives no such reason, so it is not his: " + a.Ownership.Remedy + "; " + a.OperatorAction.Ends
			}
			if says := a.Ownership.ReasonSays(); says != "" {
				return a.Mover.Possessive() + " — only a person can act on this, for " + says + "; " + a.OperatorAction.Ends
			}
			return a.Mover.Possessive() + " — only a person can act on this; " + a.OperatorAction.Ends
		}
	case AttentionAddressedReport:
		if a.Report != nil {
			return AddressedReportWhose(*a.Report)
		}
	case AttentionHumanGate:
		if a.HumanGate != nil {
			if a.HumanGate.Unreadable != "" {
				return a.Mover.Possessive() + " — no act records this one; the item's author has to correct the declaration on it before anything pulls it"
			}
			return fmt.Sprintf("%s — nothing machinery does passes it, closing an item included; `%s` is the act",
				a.Mover.Possessive(), GateRecordCommand(a.HumanGate.Gate, a.WorkItemID))
		}
	case AttentionProductDecision:
		return a.Mover.Possessive() + " — it is on her docket: \"stop\" stops the run with its change preserved and \"proceed\" lets it finish, and the run goes on until she records one"
	case AttentionUntracedPass:
		return a.Mover.Possessive() + " — its next pass is told which findings they were, and a pass of the task that takes a turn clears this; nothing here needs a person"
	case AttentionFactoryStall:
		return a.Mover.Possessive() + " — every pass it attempts is failing, so no role is looking at anything; the critical report filed when it began names the failures, and the first pull or successful pass clears this and files the recovery"
	case AttentionTrackerUnanswered:
		return a.Mover.Possessive() + " — each listing its time limit killed is asked again, twice, before it is given up on, a pass carries on with what it could read and names what it could not, and the first listing that answers clears this"
	case AttentionForgeCertificate:
		return a.Mover.Possessive() + " — " + runstate.ForgeCertificateRemedy
	case AttentionLowDiskSpace:
		return a.Mover.Possessive() + " — " + a.Ownership.Remedy + "; it clears by itself once the disk has the warning level free again"
	case AttentionUnpublishedTag:
		if a.Mover.IsOperator() {
			return a.Mover.Possessive() + " — only a person can act on this, for " + a.Ownership.ReasonSays() + ": " + a.Ownership.Remedy
		}
		return a.Mover.Possessive() + " — " + a.Ownership.Remedy + "; the notice clears by itself once the release is published or the tag is withdrawn"
	case AttentionUnrunCheck:
		return a.Mover.Possessive() + " — nothing the check would catch is being caught; give it what it lacks where the harness runs its checks, or change the check, and the first change it runs on clears this"
	case AttentionRerunPassedTest:
		return a.Mover.Possessive() + " — each time, the check counted as passed and nothing stopped, so whatever makes the test fail is hidden rather than fixed; have it made to pass on its first run, and seven days without it failing this way clears this"
	case AttentionMergeQueueOverdue:
		if a.QueueOverdue != nil && a.QueueOverdue.StoppedPasses > 0 {
			if a.Mover.IsOperator() {
				return a.Mover.Possessive() + " — only a person can act on this, for " + a.Ownership.ReasonSays() + "; the queue lands its entries in order, so nothing behind this one lands until it moves, and once the step is taken the next pass goes on by itself"
			}
			return a.Mover.Possessive() + " — the queue lands its entries in order, so nothing behind this one lands until it moves, and its worker meets the same stop on every pass, so waiting will not move it; find and clear what stops it, and the next pass goes on, or `yoyo queue hand-back " + a.ID + " --reason <why>` sends it back to its run so the entries behind it go on, which can be done from her conversation as well"
		}
		return a.Mover.Possessive() + " — the queue lands its entries in order, so nothing behind this one lands until it moves; find what holds it, then `yoyo queue retry " + a.ID + " --reason <why>` takes it up again on the same checked and reviewed candidate, or `yoyo queue hand-back " + a.ID + " --reason <why>` sends it back to its run so the entries behind it go on, and either can be done from her conversation as well"
	case AttentionEpicStepNotTaken:
		if a.EpicStep != nil {
			return a.EpicStep.whose(a.Mover)
		}
	case AttentionTurnTooLarge:
		return a.Mover.Possessive() + " — the role's instructions, the picture's fixed sections and the turn's own message and evidence never give way, and they alone are past the limit, so every later turn of the conversation meets the same refusal until the harness is fixed; the first turn the provider serves clears this"
	case AttentionKeptHeavyCheck:
		return a.Mover.Possessive() + " — the place is given back by itself once the last of those processes goes; if it is a hang, `yoyo heavy-checks release " + a.ID + " --by <name> --reason <why>` gives it back now and records who and why"
	case AttentionLaneHumanBlock:
		if a.LaneHumanBlock != nil {
			if !a.Mover.IsOperator() {
				return a.Mover.Possessive() + " — the entry gives no reason only a person can act on, so it is a mistake in the program manager's report rather than something waiting on the operator; the program manager's next report corrects it"
			}
			return a.Mover.Possessive() + " — only a person can act on this; it stays on the program manager's report, pass after pass, until the act that clears it is recorded on " + a.LaneHumanBlock.Entry.Cites
		}
	case AttentionDocumentApproval:
		if a.DocumentApproval != nil {
			return a.DocumentApproval.whose(a.Mover)
		}
	case AttentionConcern:
		if a.Concern != nil {
			return a.Concern.whose(a.Mover)
		}
	case AttentionUnreadableRun:
		return a.Mover.Possessive() + " — " + unreadableRunWhose
	case AttentionCapacityDegraded:
		return a.Mover.Possessive() + " — the limit lifts on the provider's clock at its reset; work carries on until the provider refuses it, the harness waits out a refusal by itself, and a reading below the threshold or the reset passing clears this"
	case AttentionCapacityBlocked:
		if a.CapacityBlocked != nil {
			return a.Mover.Possessive() + " — " + a.CapacityBlocked.Remedy()
		}
	}
	return a.Mover.Possessive() + " — the entry's record was not carried, so what settles it cannot be said"
}

// attentionFields is the entry's fields without its methods, so the wire shape
// can embed them without inheriting the JSON methods it is implementing.
type attentionFields Attention

// attentionWire is the entry as the JSON carries it: the fields, and the two
// sentences computed from them.
type attentionWire struct {
	attentionFields
	Label string `json:"label"`
	What  string `json:"what"`
	Whose string `json:"whose"`
	// SaidWhat and SaidWhose are the two sentences as a person reads them, with
	// each work item with its priority, labels, and title, and absent where that changes nothing.
	// They are what the dashboard shows; What and Whose stay the derivation, so
	// a document read back is still held to its fields.
	SaidWhat  string `json:"said_what,omitempty"`
	SaidWhose string `json:"said_whose,omitempty"`
	// OwnerReason is the closed-list reason the entry is the operator's, in
	// words, and absent where it is not his.
	OwnerReason string `json:"owner_reason,omitempty"`
	// HandSays is a role's decision that needs the operator's hand, in the words
	// the needs-a-human line prints under its head for them, and absent on every
	// other entry.
	HandSays string `json:"hand_says,omitempty"`
	// SaidHand is the same sentence with the item that ends the need shown with
	// its priority, labels, and title, and HandEnds that item in the operator's
	// form; both are absent where they change nothing. The dashboard shows them.
	SaidHand string `json:"said_hand,omitempty"`
	HandEnds string `json:"hand_ends,omitempty"`
	// NoStep marks an entry that names the operator and offers him no step
	// he can take (Attention.NamesYouWithoutStep), derived like the sentences.
	NoStep bool `json:"no_step,omitempty"`
}

// MarshalJSON writes the fields and, beside them, the two sentences derived
// from them at this moment. A reader that only wants the line has it; a
// reader that wants the record has that; and neither can be handed one that
// disagrees with the other, because the sentences are never taken from
// anywhere but the fields.
func (a Attention) MarshalJSON() ([]byte, error) {
	wire := attentionWire{attentionFields: attentionFields(a), Label: a.Label(), What: a.What(), Whose: a.Whose(), OwnerReason: a.Ownership.ReasonSays(), NoStep: a.NamesYouWithoutStep()}
	if wire.HandSays = a.HandSays(); wire.HandSays != "" {
		if said := a.CitedHand(); said != wire.HandSays {
			wire.SaidHand = said
		}
		if ends := a.HandEnds(); ends != a.Ownership.Hand.ClosedBy {
			wire.HandEnds = ends
		}
	}
	if said := a.CitedWhat(); said != wire.What {
		wire.SaidWhat = said
	}
	if said := a.CitedWhose(); said != wire.Whose {
		wire.SaidWhose = said
	}
	return json.Marshal(wire)
}

// UnmarshalJSON reads the fields back and refuses an entry outside the shape:
// a kind or a mover that is not in its vocabulary, an unknown field, or a
// sentence that disagrees with the fields. The sentences are derived, so a
// document may leave them out; one that carries them is held to the
// derivation, because a hand-written fixture whose line says one thing over
// fields that say another is the disagreement this shape exists to make
// impossible. The vocabularies are held for the same reason: an entry whose
// mover nobody named would print as nobody's move in particular, which is the
// silence the line exists to end. Nothing in the harness stores a standing
// document and reads it back — the only readers are the dashboard's fixtures
// and a script reading `yoyo status --json` — so the refusal costs no stored
// record its readability when a sentence is reworded.
func (a *Attention) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var wire attentionWire
	if err := decoder.Decode(&wire); err != nil {
		return err
	}
	decoded := Attention(wire.attentionFields)
	if wire.Label != "" && wire.Label != decoded.Label() {
		return fmt.Errorf("attention entry %s: label %q disagrees with its record", decoded.ID, wire.Label)
	}
	if !decoded.Kind.Valid() {
		return fmt.Errorf("attention entry %s: its kind %q is not one of %v", decoded.ID, decoded.Kind, AttentionKinds())
	}
	if !decoded.Mover.Valid() {
		return fmt.Errorf("attention entry %s %s: its mover %q is not one of %v", decoded.Kind, decoded.ID, decoded.Mover, Movers())
	}
	if strings.TrimSpace(wire.What) != "" && wire.What != decoded.What() {
		return fmt.Errorf("attention entry %s %s: its what %q disagrees with its record, which says %q", decoded.Kind, decoded.ID, wire.What, decoded.What())
	}
	if strings.TrimSpace(wire.Whose) != "" && wire.Whose != decoded.Whose() {
		return fmt.Errorf("attention entry %s %s: its whose %q disagrees with its record, which says %q", decoded.Kind, decoded.ID, wire.Whose, decoded.Whose())
	}
	// An entry that carries the registry's answer is held to it, as its
	// sentences are: the answer and the mover are the registry's for the record
	// beside them, and the reason in words is that answer's.
	if !decoded.Ownership.IsZero() {
		answer := ownership.Resolve(decoded.Kind, decoded.ownershipRecord())
		if !decoded.Ownership.Equal(answer) || decoded.Mover != answer.Owner {
			return fmt.Errorf("attention entry %s %s: its owner %q and answer %+v disagree with the ownership registry, which answers %+v", decoded.Kind, decoded.ID, decoded.Mover, decoded.Ownership, answer)
		}
	}
	if wire.HandSays != "" && (!decoded.Ownership.NeedsHand() || wire.HandSays != decoded.Ownership.Hand.Says(decoded.Mover)) {
		return fmt.Errorf("attention entry %s %s: its hand %q disagrees with its answer", decoded.Kind, decoded.ID, wire.HandSays)
	}
	if wire.OwnerReason != "" && wire.OwnerReason != decoded.Ownership.ReasonSays() {
		return fmt.Errorf("attention entry %s %s: its owner reason %q disagrees with its answer, which says %q", decoded.Kind, decoded.ID, wire.OwnerReason, decoded.Ownership.ReasonSays())
	}
	if wire.NoStep && !decoded.NamesYouWithoutStep() {
		return fmt.Errorf("attention entry %s %s: it is marked as offering the operator no step, and its record offers one", decoded.Kind, decoded.ID)
	}
	*a = decoded
	return nil
}

// operatorHoldAttention is the operator's hold as the attention line carries it.
func operatorHoldAttention(hold runstate.OperatorHold) Attention {
	return resolved(Attention{Kind: AttentionHold, ID: HoldOperator, OperatorHold: &hold})
}

// intakeHoldAttention is the intake hold as the attention line carries it.
// Whose move it is is the registry's, read off the hold's own record: the
// operator's for a hold he placed, and for one the brake placed the development
// manager's while she decides, the harness's while a probe runs or a decision
// waits to be carried out, and the Lead Product Manager's once it is escalated,
// with the operator told. The record's own Whose words the same cases in the
// same order, and a test holds the two together.
func intakeHoldAttention(hold runstate.IntakeHold) Attention {
	return resolved(Attention{Kind: AttentionHold, ID: HoldIntake, IntakeHold: &hold})
}

// IntakeHoldWhose is whose move a held intake is and what ends it, as the
// attention line says it, for a surface that says a held intake outside that
// line: the channel's message about the hold and its hourly line over a stopped
// queue. It is the registry's answer, so no surface words an owner of its own.
func IntakeHoldWhose(hold runstate.IntakeHold) string {
	return intakeHoldAttention(hold).Whose()
}

// IntakeHoldOwner is the registry's whole answer for a held intake: who moves
// it, and why where that is the operator.
func IntakeHoldOwner(hold runstate.IntakeHold) ownership.Answer {
	return intakeHoldAttention(hold).Ownership
}

// intakeHoldWhose is whose move a held intake is, and what ends it. The hold's
// own record words it (runstate.IntakeHold.Whose), because the same switch is
// placed by the operator and by the brake and only the record says which. Where
// that sentence names somebody other than the registry's owner — a brake hold
// escalated past the development manager, which the registry gives the Lead
// Product Manager with the operator told, and a brake hold from before the brake
// kept a record of its own, which it gives the development manager — the
// sentence is the registry's owner and remedy instead, so the line never names
// one owner and counts the entry under another.
func intakeHoldWhose(hold runstate.IntakeHold, answer ownership.Answer) string {
	owner := answer.Owner.Possessive()
	if whose := hold.Whose(); strings.HasPrefix(whose, owner+" — ") {
		return whose
	}
	var how string
	switch {
	case hold.Brake != nil && hold.Brake.Decision == runstate.BrakeDecisionEscalate:
		how = "the development manager escalated it, and "
	case hold.Brake != nil && hold.Brake.EscalatedByHarness():
		how = fmt.Sprintf("the harness escalated it after %d summons-and-probe cycle(s) with the development manager not escalating it, and ", hold.Brake.Escalation.Cycles)
	case hold.Brake == nil && hold.HeldBy == runstate.IntakeHolderBrake:
		how = "the brake placed it before it kept a record of its own, and "
	}
	return fmt.Sprintf("%s — %swhat ends it is to %s; nothing new is chosen until `yoyo release` lifts it", owner, how, answer.Remedy)
}

// directiveAttention is an unresolved directive as the attention line carries
// it.
func directiveAttention(paused directive.Directive) Attention {
	return resolved(Attention{Kind: AttentionDirective, ID: paused.ID, Directive: &paused})
}

// amendmentAttention is an undecided proposal as the attention line carries
// it: whose move it is is the document's owner, which decides it from its
// conversation, or the operator for a change of fundamental intent; and the
// proposal is carried whole so a surface can show what was proposed and why,
// and act on it by id.
func amendmentAttention(proposal amendment.Proposal) Attention {
	_, conversation := proposal.RaisedIn()
	return resolved(Attention{
		Kind:                   AttentionAmendment,
		ID:                     proposal.ID,
		WorkItemID:             proposal.WorkItemID,
		Amendment:              &proposal,
		ProposedInConversation: conversation,
	})
}

// owedStepAttention is a run that ended still owing a step, as the attention
// line carries it.
func owedStepAttention(state runstate.State) Attention {
	step := &OwedStep{SchedulingWaitClearFailure: state.SchedulingWaitClearFailure, ReconcileFindings: state.ReconcileFindings, Status: state.Status, Phase: state.Phase, EndedAt: runEnded(state), PullRequest: state.PullRequest, MergeDrop: state.MergeDrop, CleanupFailure: state.CleanupFailure, LandingChecks: state.LandingChecks, CompletionRecordingFailure: state.CompletionRecordingFailure, ConfigComparison: state.ConfigComparison}
	if state.Integration != nil {
		step.TargetBranch = state.Integration.TargetBranch
	} else {
		// Once the change lands its landing note says the same, so the note is
		// owed only before then (runstate.State.Outstanding).
		step.MergeQueueNoteOwed = state.MergeQueueNoteOwed
	}
	return resolved(Attention{
		Kind:       AttentionOwedStep,
		ID:         state.RunID,
		WorkItemID: state.WorkItemID,
		OwedStep:   step,
	})
}

// runEnded is when a finished run ended, and zero on a record that names no
// ending.
func runEnded(state runstate.State) time.Time {
	if state.CompletedAt == nil {
		return time.Time{}
	}
	return *state.CompletedAt
}

// OutageAttention is the provider answering nobody, as the attention line
// carries it, with the command that logs the account in again where the
// refusal was a lapsed login and the reading can name one. It is exported
// because the channel and the operators' direct messages say the outage from
// this entry too, so the command is the same wherever it is read.
func (s Sources) OutageAttention(outage runstate.ProviderOutage) Attention {
	attention := Attention{Kind: AttentionOutage, ID: string(outage.Cause), Outage: &outage}
	if outage.Cause == domain.ProviderUnauthenticated && s.LoginCommand != nil {
		attention.LoginCommand = strings.TrimSpace(s.LoginCommand(outage.Provider, outage.AccountAlias))
	}
	return resolved(attention)
}

// reportsAttention is a pile whose oldest undecided report has waited too
// long, as the attention line carries it.
func reportsAttention(pile report.Pile) Attention {
	return resolved(Attention{Kind: AttentionReports, Reports: &pile})
}

// unreadReportsAttention is a pile holding reports no pass reads, the Lead
// Product Manager's included, as the attention line carries it at once: how
// many, for whom, and the command that reads them.
func unreadReportsAttention(pile report.Pile) Attention {
	return resolved(Attention{Kind: AttentionReports, Reports: &pile, UnreadReports: true})
}

// amendmentQueueAttention is a queue of proposed changes whose oldest
// undecided one has waited too long, as the attention line carries it. It is
// the move of whoever decides that oldest one: its owner, which works the queue
// from its conversation, or the operator where that one is a change of
// fundamental intent.
func amendmentQueueAttention(queue amendment.Queue, oldest amendment.Proposal) Attention {
	return resolved(Attention{
		Kind:           AttentionAmendmentQueue,
		AmendmentQueue: &queue,
		OldestProposal: &oldest,
	})
}

// degradedServiceAttention is a part the supervisor has left down, as the
// attention line carries it.
func degradedServiceAttention(child runstate.SupervisedChild) Attention {
	return resolved(Attention{Kind: AttentionDegradedService, ID: string(child.Service), Service: &child})
}

// configMismatchAttention is a running part whose build cannot read the
// configuration, as the attention line carries it. It is the harness's move
// whichever part it is: a part running a stale build is the harness's own
// state, and under the operator's rule of 2026-09-26 only a change to the
// fundamental goals is his. The whose sentence says what brings each part
// onto a build that reads the file, the restart included where nothing does
// it yet.
func configMismatchAttention(mismatch runstate.ConfigMismatch) Attention {
	return resolved(Attention{Kind: AttentionConfigMismatch, ID: mismatch.InstanceID(), ConfigMismatch: &mismatch})
}

// heldWorkAttention is one of the two waits held work is in, with how many
// items are in it: the development manager's where a decision is owed, and the
// harness's where one is recorded and not yet carried out.
func heldWorkAttention(awaiting HeldWait, items int) Attention {
	return resolved(Attention{Kind: AttentionHeldWork, HeldWork: &HeldWork{Awaiting: awaiting, Count: items}})
}

// productDecisionAttention is a product decision about a run in flight nobody
// has answered, as the attention line carries it.
func productDecisionAttention(entry triage.Entry) Attention {
	decided := *entry.ProductDecision
	return resolved(Attention{
		Kind:            AttentionProductDecision,
		ID:              entry.RunID,
		WorkItemID:      entry.WorkItemID,
		ProductDecision: &decided,
	})
}

// carriedItemAttention is an admitted item marked for a conversation, as the
// attention line carries it: whose move it is is the role the marker names,
// and the unnamed mover where it names none the harness recognizes.
func carriedItemAttention(workItemID string, executor domain.WorkItemExecutor) Attention {
	return resolved(Attention{
		Kind:       AttentionCarriedItem,
		ID:         workItemID,
		WorkItemID: workItemID,
		Executor:   executor,
	})
}

// operatorActionAttention is a finding raised as the operator's, as the
// attention line carries it. It is his only where the finding carries a reason
// from his closed list; the registry gives one that does not back to the role
// that raised it.
func operatorActionAttention(action OperatorAction) Attention {
	return resolved(Attention{
		Kind:           AttentionOperatorAction,
		ID:             action.Key,
		WorkItemID:     action.WorkItemID,
		OperatorAction: &action,
	})
}

// maxBrakeEntriesBytes bounds the runs a brake's hold names on the attention
// line. Three stops with a line each fit; a storm longer than that is cut, and
// the hold's own record carries the whole.
const maxBrakeEntriesBytes = 1 << 10

// ReconcileFindingAttention uses the ordinary settlement attention surface for
// a refusal, including one found before the run itself could be settled.
func ReconcileFindingAttention(state runstate.State) Attention {
	attention := owedStepAttention(state)
	attention.titles = RecordedWorkItemTitle(state.WorkItemID, state.WorkItemTitle)
	return attention
}

// keptChangeClears is how a closed item's kept change clears, said on every
// entry that can be one (docs/designs/clearing-leftovers-of-finished-work.md,
// section 1): the harness closes the pull request and keeps its branch.
// keptChangeIfClosed is keptChangeClears as a clause on a publication entry,
// which is read without the item's status: where the item is closed, that is
// how the entry clears.
const keptChangeIfClosed = "; if its item is closed, " + keptChangeClears + ", or sooner on her \"retire-kept-change\" decision"

const keptChangeClears = "the harness closes this pull request and keeps its branch at its next maintenance pass once the item's closing names a commit on the target branch or another item that has landed, or once the item has been closed a week with no run going on it"

func reconcileFindingWhat(item string, findings []runstate.ReconcileFinding) string {
	problems := make([]string, 0, len(findings))
	for _, finding := range findings {
		if !finding.Resolved {
			problems = append(problems, finding.Problem)
		}
	}
	if len(problems) == 0 {
		return fmt.Sprintf("settlement of %s finished; its finding still needs delivery or clearing", item)
	}
	what := fmt.Sprintf("reconcile could not settle %s: %s", item, strings.Join(problems, "; "))
	if len(problems) < len(findings) {
		what += "; findings from completed settlements still need delivery or clearing"
	}
	return what
}

func reconcileFindingWhose(mover Mover, findings []runstate.ReconcileFinding) string {
	if !slices.ContainsFunc(findings, func(f runstate.ReconcileFinding) bool { return !f.Resolved }) {
		return mover.Possessive() + " — the next `yoyo reconcile` delivers any pending finding note and clears the resolved finding"
	}
	problem := reconcileFindingWhat("", findings)
	remedy := "the next `yoyo reconcile` retries this item's settlement once the named refusal is resolved"
	switch {
	case strings.Contains(problem, ownership.PublicationNeedsForgeHand):
		return mover.Possessive() + " — give the harness's forge account the right to close pull requests on the repository, or close the pull request named by hand; the next `yoyo reconcile` sees it closed and clears this"
	case strings.Contains(problem, ownership.PublicationKeptForDecision) && strings.Contains(problem, "retired without being done"):
		return mover.Possessive() + " — the next `yoyo reconcile` closes this pull request, saying the item was retired, and keeps its branch; to keep the change instead, reopen the item before then"
	case strings.Contains(problem, ownership.PublicationKeptForDecision):
		return mover.Possessive() + " — " + keptChangeClears + "; she can clear it sooner by recording \"retire-kept-change\" on this run, and to let the change land instead the item is reopened"
	case strings.Contains(problem, ownership.PublicationBranchKeptForDecision):
		return mover.Possessive() + " — decide whether the work on the kept branch is wanted, and if it is, have it landed through a run of its item; the harness never deletes the branch while its tip is not on the target, and each `yoyo reconcile` clears this once the branch is gone or its tip is on the target"
	case strings.Contains(problem, ownership.PublicationNotClosed):
		return mover.Possessive() + " — the next `yoyo reconcile` tries the close again; if the cause named persists, close the pull request on the forge by hand"
	}
	if mover == MoverDevelopmentManager {
		if strings.Contains(problem, "closed but has no later confirmed merged publication") {
			remedy = "decide what becomes of the closed item's preserved run; closed status alone does not authorize retirement or reopening"
		} else {
			remedy = "decide how to preserve any branch work outside the target before removing the leftover remote branch; the next `yoyo reconcile` retries the deletion and clears the outstanding publication"
		}
	} else if strings.Contains(problem, "delete the merged remote branch") {
		remedy += "; restore access to the remote so the consumed branch can be removed"
	} else if strings.Contains(problem, "forge") {
		remedy += "; restore forge access so its answer can be read"
	}
	return mover.Possessive() + " — " + remedy
}

// handedOnCleanupWhose is whose move an ended run's entry is once a clean-up of
// it was handed to the development manager, and what moves it.
func handedOnCleanupWhose(mover Mover) string {
	return mover.Possessive() + " — a clean-up of this run failed the same way on three maintenance passes in a row and was handed to her; her `retry-cleanup` has the next pass try it again and her `stop-cleanup` has the harness never try it again, and until it succeeds or she stops it, the harness goes on trying it, as the line beside it says when"
}

// resolved is the entry with the ownership registry's answer on it: the one
// place an entry's owner is set. Every constructor returns through it.
func resolved(a Attention) Attention {
	a.Ownership = ownership.Resolve(a.Kind, a.ownershipRecord())
	a.Mover = a.Ownership.Owner
	return a
}

// ownershipRecord is what the registry's rule for the entry's kind reads of
// its record: facts, never an owner. A kind whose record is missing reads as
// an empty record, which the rule classifies or gives back as unclassified.
func (a Attention) ownershipRecord() ownership.Record {
	var record ownership.Record
	switch a.Kind {
	case AttentionAmendment:
		if a.Amendment != nil {
			record.Role, record.FundamentalIntent = a.Amendment.Owner, a.Amendment.ReservedForOperator()
			record.Command = amendmentCommand(a.Amendment.ID)
		}
	case AttentionAmendmentQueue:
		if a.OldestProposal != nil {
			record.Role, record.FundamentalIntent = a.OldestProposal.Owner, a.OldestProposal.ReservedForOperator()
			record.Command = amendmentCommand(a.OldestProposal.ID)
		}
	case AttentionCarriedItem:
		record.Role = a.Executor.Role()
	case AttentionAddressedReport:
		if a.Report != nil {
			record.Role = a.Report.Addressee()
		}
	case AttentionUntracedPass:
		if a.UntracedPass != nil {
			record.Role = a.UntracedPass.Role
		}
	case AttentionOwedStep:
		if a.OwedStep != nil {
			record.UnresolvedFindings = unresolvedFindings(a.OwedStep.ReconcileFindings)
			record.CleanupHandedOn = a.OwedStep.CleanupHandedOn
		}
	case AttentionPublication:
		if p := a.Publication; p != nil {
			record.UnresolvedFindings = unresolvedFindings(p.ReconcileFindings)
			record.CleanupHandedOn = p.CleanupHandedOn
			record.MergeDropped, record.Unarmed = p.MergeDrop != nil, p.Unarmed
			record.WaitingForPerson = p.PersonMerge != nil
			record.UpdateRefused = p.PersonMerge != nil && p.PersonMerge.UpdateRefused != ""
			if pr := p.PullRequest; pr != nil {
				record.PullRequest, record.MergeQueued = true, pr.MergeQueued
				record.ChecksUnread = pr.Checks != nil && pr.Checks.ReadError != ""
				record.ChecksRed = pr.Checks != nil && pr.Checks.Red()
				record.WaitingOnRedTarget = pr.TargetRed != nil && !pr.Merged && pr.HandedBack == nil
			}
		}
	case AttentionUnpublishedTag:
		if a.UnpublishedTag != nil {
			record.UnpublishedTag = a.UnpublishedTag.Cause
		}
	case AttentionFailingTask:
		if a.FailingTask != nil {
			record.PassFailure = a.FailingTask.Ownership
			record.PassStartRefused = a.FailingTask.RefusedStart
			record.HeaderLandingRefused = a.FailingTask.RefusedLanding
			record.ConversationUnopened = a.FailingTask.Cause == runstate.PreTurnConversationUnopened
		}
	case AttentionHold:
		switch {
		case a.OperatorHold != nil:
			record.Hold = ownership.OperatorHold
		case a.CapacityHold != nil:
			record.Hold = ownership.CapacityHold
		case a.ProviderHold != nil:
			record.Hold = providerHoldSwitch(a.ID)
		case a.IntakeHold != nil:
			record = intakeHoldRecord(*a.IntakeHold)
		}
	case AttentionOutage:
		if a.Outage != nil {
			record.OutageCause = a.Outage.Cause
		}
	case AttentionStall:
		if a.Stall != nil {
			record = a.Stall.ownershipRecord()
		}
	case AttentionHeldWork:
		if a.HeldWork != nil {
			record.AwaitingCarryOut = a.HeldWork.Awaiting == HeldAwaitingCarryOut
			record.AwaitingWork = a.HeldWork.Awaiting == HeldAwaitingWork
			record.NeedsDesign = a.HeldWork.Awaiting == HeldAwaitingDesign
			record.Parked = a.HeldWork.Awaiting == HeldAwaitingRelease
		}
	case AttentionOperatorAction:
		if action := a.OperatorAction; action != nil {
			record.Reason = action.Reason
			if action.Returned {
				// A handling whose step failed its check again gave a reason that no
				// longer holds, so the registry reads it as giving none and puts it
				// back with the role that recorded it.
				record.Reason = ""
			}
			record.FromReport, record.FromEscalation = action.ReportID != "", action.RunID != ""
			record.Hand, record.Role = action.Hand, action.DecidedBy
		}
	case AttentionHumanGate:
		if a.HumanGate != nil {
			record.GateUnreadable = a.HumanGate.Unreadable != ""
		}
	case AttentionLaneHumanBlock:
		if a.LaneHumanBlock != nil {
			record.Reason = a.LaneHumanBlock.Entry.Reason
		}
	case AttentionDocumentApproval:
		if a.DocumentApproval != nil {
			record.Role, record.FundamentalIntent = a.DocumentApproval.Owner, a.DocumentApproval.ProductIntent
			record.DocumentKind = a.DocumentApproval.DocumentKind
			record.HarnessConfirms = a.DocumentApproval.HarnessConfirms
			if asked := a.DocumentApproval.Question; asked != nil {
				record.Question = asked.Because
			}
			record.Command = a.DocumentApproval.approveCommand()
			if a.DocumentApproval.Placement != nil {
				record.Hand, record.Command = ownership.HandDocumentPlacement, a.DocumentApproval.placementCommand()
			}
		}
	case AttentionConcern:
		if a.Concern != nil {
			record.Role = a.Concern.Role
		}
	case AttentionCapacityBlocked:
		if a.CapacityBlocked != nil {
			record.Capacity = a.CapacityBlocked.Stand()
		}
	case AttentionMergeQueueOverdue:
		if a.QueueOverdue != nil {
			record.Reason = ownership.OperatorReason(a.QueueOverdue.PersonOnly)
		}
	case AttentionEpicStepNotTaken:
		if a.EpicStep != nil {
			record.Role = a.EpicStep.Role
		}
	}
	return record
}

// amendmentCommand is what a person types to record a decision on one
// proposed change.
func amendmentCommand(id string) string {
	return "yoyo amendment approve|decline " + id + " --reason \"<why>\""
}

// intakeHoldRecord is what the registry's hold rule reads of the intake hold.
func intakeHoldRecord(hold runstate.IntakeHold) ownership.Record {
	record := ownership.Record{Hold: ownership.IntakeHold, HeldByOperator: hold.HeldBy == runstate.IntakeHolderOperator, HeldByBrake: hold.HeldBy == runstate.IntakeHolderBrake}
	if hold.Braked() {
		brake := hold.Brake
		record.Braked = true
		record.BrakeReleased = brake.Decision == runstate.BrakeDecisionRelease
		record.BrakeEscalated = brake.Escalated()
		record.BrakeProbing = brake.Decision == runstate.BrakeDecisionProbe || brake.Probing()
	}
	return record
}

// unresolvedFindings is what reconcile could not settle, in its own words.
func unresolvedFindings(findings []runstate.ReconcileFinding) []string {
	var problems []string
	for _, finding := range findings {
		if !finding.Resolved {
			problems = append(problems, finding.Problem)
		}
	}
	return problems
}
