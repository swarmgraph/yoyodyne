package ownership

// The one place that decides who owns a waiting entry.
//
// Every surface used to work out on its own who moves an entry, and a case its
// rules did not cover fell to the operator. This is a table keyed by entry
// kind, one rule per kind, following the table in the ownership design
// (`docs/designs/ownership-and-the-operator.md`, "The rule for each kind"). The
// read model resolves each entry here once, as it builds the standing, and
// carries the answer on the entry; `yoyo status`, the dashboard, and the Slack
// sink print the answer it carries and derive no owner of their own.
//
// The operator is an answer only a rule here gives, and only with a reason on
// the closed list (OperatorReasons). Resolve refuses a rule's answer that names
// him without one, and an entry no rule can classify is the Lead Product
// Manager's to classify, never his.

import (
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Answer is the registry's answer for one waiting entry.
type Answer struct {
	// Owner is who moves the entry next.
	Owner Mover `json:"owner"`
	// Reason is why the owner is the operator, from the closed list, and empty
	// whenever the owner is anybody else.
	Reason OperatorReason `json:"reason,omitempty"`
	// ReasonDetail is the reason in words particular to this entry, where its
	// rule can say more than the reason's own words: which of the product's
	// documents a waiting change would change, and why it waits. It is empty
	// wherever the reason's own words say it all, and never present without a
	// reason.
	ReasonDetail string `json:"reason_detail,omitempty"`
	// Remedy is the one act that ends the entry, in the words a surface prints.
	Remedy string `json:"remedy"`
	// Capability is the command, registered action, or tool the remedy needs,
	// and empty where the entry ends by itself.
	Capability string `json:"capability,omitempty"`
	// Hand is present only where the owner is a role whose decision the harness
	// cannot yet carry out for it, so the operator has to type it (hand.go). It
	// never makes the entry his: the owner stays the role.
	Hand *Hand `json:"hand,omitempty"`
}

// ReasonSays is why the entry is the operator's, in words, and empty where it
// is not his.
func (a Answer) ReasonSays() string {
	if !a.Owner.IsOperator() {
		return ""
	}
	if a.ReasonDetail != "" {
		return a.ReasonDetail
	}
	return a.Reason.Says()
}

// RemedyUnclassified is the remedy of an entry no rule could classify.
const RemedyUnclassified = "classify this entry"

// Record is what a rule reads of one entry's record: the facts its kind is
// classified by. A caller fills the facts its kind's rule reads and leaves the
// rest zero. Every field is a fact read off the entry's own record, never an
// owner: the owner is the rule's to give.
type Record struct {
	// Role is the role the record names: the owner of the document an amendment
	// or the oldest queued proposal is against, the role a carried item's marker
	// names, the role a report is addressed to, the role whose pass left no
	// trace, or the owner of a document a stopped run was writing.
	Role domain.AgentRole
	// FundamentalIntent is an amendment, or the oldest of the queue, recorded as
	// a change of fundamental intent or as one that does not say which kind it
	// is (amendment.Proposal.ReservedForOperator).
	FundamentalIntent bool
	// DocumentKind is the kind of the document a waiting document approval
	// would change — "brief", "goals", "non-goals", "rules" — and empty where
	// its record does not say.
	DocumentKind string
	// Question is why a waiting document's own question is the operator's, in
	// words, and empty where the document asks none.
	Question string
	// Reason is the closed-list reason the record itself carries: a report
	// handling's, a development manager's escalation's, or a lane report entry's.
	Reason OperatorReason

	// Hold says which switch a hold is: OperatorHold, IntakeHold, or
	// CapacityHold. The intake hold's facts follow: placed by the operator, or by
	// the brake, and where the brake has it, what was decided about it.
	Hold           HoldSwitch
	HeldByOperator bool
	HeldByBrake    bool
	Braked         bool
	BrakeReleased  bool
	BrakeProbing   bool
	BrakeEscalated bool

	// Stall is the stall's reason, on a stall or a held group that is one.
	Stall StallReason
	// EmptySlot is why the scheduler left a developer slot empty while ready
	// work waited, on an empty slot. Where it is a hold, the hold's facts above
	// say whose hold it is.
	EmptySlot EmptySlotCause
	// StaleBuild is why the watch session is on an older build than what has
	// landed, on a stale build.
	StaleBuild StaleBuildCause
	// UnpublishedTag is why a release tag has no published release, on an
	// unpublished tag.
	UnpublishedTag UnpublishedTagCause
	// OutageCause is why the provider answers nobody, on an outage or a stall
	// that is one.
	OutageCause domain.ProviderOutageCause

	// UnresolvedFindings is what reconcile could not settle, in its own words, on
	// an owed step or a publication.
	UnresolvedFindings []string
	// CleanupHandedOn says a clean-up of the run, on an owed step or a
	// publication, failed the same way on three maintenance passes in a row and
	// was handed to the development manager, who has not stopped it.
	CleanupHandedOn bool
	// The publication's facts: whether its record holds a pull request, whether
	// the forge has the merge queued, whether the checks are unread or red, and
	// whether it waits on a red target, was dropped by the forge, or was never
	// asked to merge.
	PullRequest        bool
	MergeQueued        bool
	ChecksUnread       bool
	ChecksRed          bool
	WaitingOnRedTarget bool
	MergeDropped       bool
	Unarmed            bool
	// WaitingForPerson is a published change the project's merge setting leaves
	// for a person to merge (runstate.State.WaitingForPersonMerge).
	WaitingForPerson bool
	// UpdateRefused is such a change whose request the target moved past and
	// the harness cannot bring up to date (runstate.PersonMerge.UpdateRefused).
	UpdateRefused bool

	// PassFailure is the factory's ownership of a repeatedly failing product
	// pass, where one is recorded (ResolvePassFailureForRole), and
	// ConversationUnopened a recurring task whose conversation will not open.
	PassFailure          *PassFailure
	ConversationUnopened bool
	// PassStartRefused is the scheduled document pass refused its start on two or
	// more tries in a row (readmodel.ReadRefusedDocumentPass).
	PassStartRefused bool
	// HeaderLandingRefused is that pass's weekly header landing refused on two
	// or more passes in a row (readmodel.ReadRefusedHeaderLanding).
	HeaderLandingRefused bool

	// Held work: awaiting the harness carrying out a recorded decision, or
	// admitted work or a time the development manager decided to wait for, and
	// otherwise her decision. The groups of not-startable work add what else an item can be
	// held behind: a parking, the needs-design label, other work landing, a
	// reason nothing could read, the epics the operator named keeping ready
	// work outside them out while nothing in them may start, or a named epic's
	// budget, which the operator set, refusing its ready members.
	AwaitingCarryOut  bool
	AwaitingWork      bool
	AwaitingTime      bool
	Parked            bool
	NeedsDesign       bool
	WaitsOnWork       bool
	Unread            bool
	OutsideNamedEpics bool
	HeldByEpicBudget  bool

	// GateUnreadable is a human gate whose declaration nothing could read.
	GateUnreadable bool
	// FromReport is a finding raised by a report's handling, and FromEscalation
	// one raised by the development manager escalating a stopped run.
	FromReport     bool
	FromEscalation bool

	// A stopped run's facts: an approved change the environment stopped that the
	// harness can resume, and a check stage or a first silent-stream stall the
	// harness continues by itself.
	IntegrationResumable bool
	HarnessContinues     bool
	// NeverRan is an item marked in progress that the harness has no run of, so
	// nothing stopped and nobody owes a decision.
	NeverRan bool
	// DocumentRun is a stopped run that was writing a document; Role is the
	// document's owner.
	DocumentRun bool
	// HarnessConfirms is a waiting document the harness confirms itself, under
	// its kind's automatic approval setting or as the Lead Product Manager's
	// consistent change, and has not yet sent to be published.
	HarnessConfirms bool

	// Hand is the capability the harness lacks that the record itself names: a
	// report handling's or a development manager's escalation's, recorded for a
	// decision of a role's that needs the operator's hand, or a waiting
	// document's that only a person can put in place. Command is what a
	// person types to carry that decision out, where the record names it more
	// exactly than the gap's own words do.
	Hand    HandNeed
	Command string

	// A follow-up's facts: the owner it recorded when it was written, which the
	// rule for what it is about resolved then, and whether the operator or his
	// assistant wrote it. Reason is why the recorded owner is the operator.
	RecordedOwner      Mover
	RecordedByOperator bool

	// Capacity is where a run or conversation parked or held on the provider's
	// capacity stands, on a capacity-blocked entry.
	Capacity CapacityStand

	// WriterPassEnded is a document epic mode keeps waiting whose writer's
	// first pass after the harness woke it about the document has ended with
	// the document still waiting.
	WriterPassEnded bool

	// QuestionsToPerson is an intake question whose query reserves its
	// questions for the operator (questions: person).
	QuestionsToPerson bool
	// KeptByOperator is such a document the operator answered to keep until
	// epic mode ends.
	KeptByOperator bool
}

// HoldSwitch is which switch a hold entry is about.
type HoldSwitch string

const (
	OperatorHold HoldSwitch = "operator"
	IntakeHold   HoldSwitch = "intake"
	CapacityHold HoldSwitch = "capacity"
	// LaunchSettingsHold is developers held on a provider whose CLI did not
	// apply what a developer is launched with, and ReadingGuardHold reviewers
	// and reading architects held on one whose CLI would not run their guard
	// (runstate.LaunchSettingsHold).
	LaunchSettingsHold HoldSwitch = "launch-settings"
	ReadingGuardHold   HoldSwitch = "reading-guard"
	// DiskSpaceHold is new work held because the disk holding one of the
	// factory's folders has less free than execution.disk_hold_free_gib. The
	// harness lifts it when its follow-up's check passes; freeing space is the
	// development manager's (docs/designs/low-disk-space.md, section 4).
	DiskSpaceHold HoldSwitch = "disk-space"
)

// Rule is the registry's rule for one kind: it reads the entry's record and
// answers, or reports that it cannot classify it.
type Rule func(Record) (Answer, bool)

// registry is the table: one rule per kind. A test fails on a kind in Kinds
// with no rule here.
var registry = map[Kind]Rule{
	KindAmendment:                amendmentRule,
	KindCarriedItem:              carriedItemRule,
	KindReports:                  reportsRule,
	KindAmendmentQueue:           amendmentQueueRule,
	KindOwedStep:                 owedStepRule,
	KindPublication:              publicationRule,
	KindDegradedService:          degradedServiceRule,
	KindFailingTask:              failingTaskRule,
	KindConfigMismatch:           configMismatchRule,
	KindServiceCopies:            serviceCopiesRule,
	KindHold:                     holdRule,
	KindDirective:                directiveRule,
	KindOutage:                   outageRule,
	KindStall:                    stallRule,
	KindHeldWork:                 heldWorkRule,
	KindOperatorAction:           operatorActionRule,
	KindAddressedReport:          addressedReportRule,
	KindProductDecision:          productDecisionRule,
	KindHumanGate:                humanGateRule,
	KindUntracedPass:             untracedPassRule,
	KindFactoryStall:             factoryStallRule,
	KindTrackerUnanswered:        trackerUnansweredRule,
	KindForgeCertificate:         forgeCertificateRule,
	KindUnrunCheck:               unrunCheckRule,
	KindCapacityDegraded:         capacityDegradedRule,
	KindKeptHeavyCheck:           keptHeavyCheckRule,
	KindLaneHumanBlock:           laneHumanBlockRule,
	KindDocumentApproval:         documentApprovalRule,
	KindUnreadableRun:            unreadableRunRule,
	KindCapacityBlocked:          capacityBlockedRule,
	KindMergeQueueOverdue:        mergeQueueOverdueRule,
	KindConcern:                  concernRule,
	KindEpicStepNotTaken:         epicStepNotTakenRule,
	KindConversationTurnTooLarge: conversationTurnTooLargeRule,
	KindUnpublishedTag:           unpublishedTagRule,
	KindLowDiskSpace:             lowDiskSpaceRule,
	KindRerunPassedTest:          rerunPassedTestRule,
	KindStoppage:                 stoppageRule,
	KindFollowUp:                 followUpRule,
	KindEmptySlot:                emptySlotRule,
	KindStaleBuild:               staleBuildRule,
	KindHeldDocument:             heldDocumentRule,
	KindIntakeQuestion:           intakeQuestionRule,
}

// HasRule reports whether the registry keeps a rule for a kind.
func HasRule(kind Kind) bool {
	_, ok := registry[kind]
	return ok
}

// Resolve is the owner, reason, remedy, and capability of one entry. An entry
// whose kind has no rule, or whose rule cannot classify its record, is the Lead
// Product Manager's with the remedy "classify this entry": an unowned entry is
// a defect in the registry, and she files it. A rule's answer naming the
// operator without a reason from the closed list is treated the same way,
// because naming him for any other reason is the defect this registry exists
// to end; a reason on an answer naming anybody else is dropped. A hand is kept
// only on an answer naming a role: an entry the operator owns is his to decide
// rather than a role's needing his hand, and one the harness, the forge, or
// nobody moves needs no person at all.
func Resolve(kind Kind, record Record) Answer {
	rule, ok := registry[kind]
	if !ok {
		return unclassified()
	}
	answer, ok := rule(record)
	if !ok || !answer.Owner.Valid() {
		return unclassified()
	}
	if answer.Owner.IsOperator() {
		if !answer.Reason.Valid() {
			return unclassified()
		}
		answer.Hand = nil
		return answer
	}
	answer.Reason = ""
	if answer.Hand != nil && (!domain.AgentRole(answer.Owner).Valid() || !answer.Hand.Need.Valid()) {
		answer.Hand = nil
	}
	return answer
}

func unclassified() Answer {
	return Answer{Owner: MoverProductManager, Remedy: RemedyUnclassified, Capability: "report handling"}
}

// operator is the one constructor of an answer naming the operator, so every
// rule that names him gives a reason.
func operator(reason OperatorReason, remedy, capability string) (Answer, bool) {
	return Answer{Owner: MoverOperator, Reason: reason, Remedy: remedy, Capability: capability}, true
}

func owned(owner Mover, remedy, capability string) (Answer, bool) {
	return Answer{Owner: owner, Remedy: remedy, Capability: capability}, true
}

// roleOwned is a role named on the record, and no answer where the record names
// none the harness recognizes.
func roleOwned(role domain.AgentRole, remedy, capability string) (Answer, bool) {
	if !role.Valid() {
		return Answer{}, false
	}
	return owned(MoverOf(role), remedy, capability)
}

// withHand is a role's answer carrying the operator's hand for one gap.
func withHand(answer Answer, ok bool, need HandNeed, command string) (Answer, bool) {
	if ok {
		answer.Hand = handFor(need, command)
	}
	return answer, ok
}

// amendmentRule is the owning role, which decides the change from its
// conversation. Where the owner holds no capability to decide it, the decision
// is still the owner's, and the operator's command is the hand that carries it
// out until the role is given one.
func amendmentRule(r Record) (Answer, bool) {
	if r.FundamentalIntent {
		return operator(OperatorFundamentalIntent, "approve or decline the change", "yoyo amendment approve|decline")
	}
	if r.Role.Valid() && !decidesAmendments(r.Role) {
		answer, ok := roleOwned(r.Role, "decide the proposed change and have the operator record it", "yoyo amendment approve|decline")
		return withHand(answer, ok, HandAmendmentDecision, r.Command)
	}
	return roleOwned(r.Role, "decide the proposed change from its conversation", "amendment action")
}

func amendmentQueueRule(r Record) (Answer, bool) {
	if r.FundamentalIntent {
		return operator(OperatorFundamentalIntent, "decide the oldest proposed change", "yoyo amendment approve|decline")
	}
	if r.Role.Valid() && !decidesAmendments(r.Role) {
		answer, ok := roleOwned(r.Role, "decide the queue of proposed changes and have the operator record each decision", "yoyo amendment approve|decline")
		return withHand(answer, ok, HandAmendmentDecision, r.Command)
	}
	return roleOwned(r.Role, "work the queue of proposed changes from its conversation", "amendment action")
}

func carriedItemRule(r Record) (Answer, bool) {
	if !r.Role.Valid() {
		// A marker naming no role the harness recognizes is still that marker's;
		// the unnamed mover is what a surface counts it under.
		return owned(MoverUnnamed, "do the work in the conversation the marker names", "conversation")
	}
	return roleOwned(r.Role, "do the work in its conversation", "conversation")
}

func reportsRule(Record) (Answer, bool) {
	return owned(MoverProductManager, "handle the oldest undecided reports", "report handling")
}

func addressedReportRule(r Record) (Answer, bool) {
	return roleOwned(r.Role, "handle the report", "report handling")
}

// reconcileNeedsDevelopmentManager is a finding reconcile cannot settle without
// the development manager deciding what becomes of a run's work: a closed item
// with no confirmed merged publication, or a merged branch whose deletion would
// lose commits somebody may want.
// The words the clean-up of earlier runs' pull requests puts in a finding
// (internal/orchestrator's closeditems.go), so this registry and that code
// agree on whose a finding is. PublicationKeptForDecision is a pull request
// kept open with its branch and checkout because nothing showed its work
// landed; PublicationNotClosed is a close the forge refused. Both are the
// development manager's. PublicationBranchKeptForDecision is a superseded pull
// request that was closed while its branch was kept, because somebody moved the
// branch to a tip the target does not contain (supersession.go); deciding what
// becomes of that work is hers too. PublicationNeedsForgeHand is a refusal only
// somebody with rights on the repository can lift, which is the operator's.
const (
	PublicationKeptForDecision       = "is kept open with its branch and checkout for the development manager"
	PublicationNotClosed             = "could not be closed"
	PublicationBranchKeptForDecision = "was kept rather than deleted, for the development manager to decide what becomes of the work on it"
	PublicationNeedsForgeHand        = "needs a person with rights on the repository"
)

// reconcileNeedsForgeHand reports a finding only a person acting on the forge
// can settle.
func reconcileNeedsForgeHand(findings []string) bool {
	for _, problem := range findings {
		if strings.Contains(problem, PublicationNeedsForgeHand) {
			return true
		}
	}
	return false
}

func reconcileNeedsDevelopmentManager(findings []string) bool {
	for _, problem := range findings {
		if strings.Contains(problem, PublicationKeptForDecision) || strings.Contains(problem, PublicationNotClosed) || strings.Contains(problem, PublicationBranchKeptForDecision) {
			return true
		}
		if strings.Contains(problem, "closed but has no later confirmed merged publication") {
			return true
		}
		if strings.Contains(problem, "delete the merged remote branch") && strings.Contains(problem, "want the published commit") {
			return true
		}
	}
	return false
}

func owedStepRule(r Record) (Answer, bool) {
	if reconcileNeedsForgeHand(r.UnresolvedFindings) {
		return operator(OperatorRepositorySetting, "give the harness's forge account the right to close pull requests on the repository, or close the pull request named by hand", "")
	}
	// A clean-up the maintenance pass handed on is hers until it succeeds or she
	// stops it: she decides whether it is tried again now or never again
	// (docs/designs/clearing-leftovers-of-finished-work.md, sections 2 and 3).
	if r.CleanupHandedOn {
		return owned(MoverDevelopmentManager, "decide the clean-up handed to her: try it again at the next pass, or stop trying it", "triage decision")
	}
	if reconcileNeedsDevelopmentManager(r.UnresolvedFindings) {
		return owned(MoverDevelopmentManager, "decide what becomes of the run's preserved work", "triage decision")
	}
	return owned(MoverHarness, "settle the run", "yoyo reconcile")
}

func publicationRule(r Record) (Answer, bool) {
	// A request a person merges stays theirs whatever its clean-up does.
	if len(r.UnresolvedFindings) > 0 || r.CleanupHandedOn && !r.WaitingForPerson {
		return owedStepRule(r)
	}
	switch {
	// The project's merge setting reserves the merge for a person, and the
	// harness never merges such a request, so only a person can move it.
	// A waiting request the harness cannot bring up to date may be unmergeable
	// where branches must be up to date, and what becomes of it is hers.
	case r.WaitingForPerson && r.UpdateRefused:
		return owned(MoverDevelopmentManager, "decide what becomes of a waiting pull request the harness cannot bring up to date", "triage decision")
	case r.WaitingForPerson:
		return operator(OperatorHumanGate, "merge the pull request on the forge, or close it", "")
	case !r.PullRequest:
		return owned(MoverHarness, "look the request up on the forge and arm its merge", "yoyo reconcile")
	case r.MergeQueued && r.ChecksUnread:
		return owned(MoverHarness, "read the checks again", "yoyo reconcile")
	case r.MergeQueued && r.ChecksRed:
		return owned(MoverHarness, "rerun or withdraw the failing merge", "yoyo reconcile")
	case r.MergeQueued:
		return owned(MoverForge, "merge once the base branch's requirements are met", "")
	case r.WaitingOnRedTarget:
		return owned(MoverHarness, "re-arm the merge once the target's fix lands", "yoyo reconcile")
	case r.MergeDropped, r.Unarmed:
		return owned(MoverDevelopmentManager, "decide a repair, re-run, or re-arm", "triage decision")
	}
	// A request on the forge that nothing is merging and nothing explains is
	// hers to decide what happens to, as a dropped one is; only a forge refusing
	// the harness's token is a person's, and the record does not say that.
	return owned(MoverDevelopmentManager, "decide a re-arm or a re-run", "triage decision")
}

func degradedServiceRule(Record) (Answer, bool) {
	return owned(MoverHarness, "bring the part back once its cause is fixed", "yoyo stop and yoyo start")
}

func failingTaskRule(r Record) (Answer, bool) {
	if pf := r.PassFailure; pf != nil {
		if reason := OperatorReason(pf.PersonReason); pf.Mover.IsOperator() && reason.Valid() {
			return operator(reason, pf.PersonStep, "the recorded person-only step")
		}
		// A stored ownership naming the operator for a reason off the list, or
		// naming nobody the registry knows, is the role that resolves the pass's
		// failures, as ResolvePassFailureForRole names it.
		if pf.Mover.Valid() && !pf.Mover.IsOperator() {
			return owned(pf.Mover, "find and fix why the pass keeps failing", "triage decision")
		}
		if pf.Resolver.Valid() {
			return roleOwned(pf.Resolver, "find and fix why the pass keeps failing", "triage decision")
		}
		return owned(MoverDevelopmentManager, "find and fix why the pass keeps failing", "triage decision")
	}
	if r.PassStartRefused {
		return owned(MoverDevelopmentManager, "find and fix why the pass is refused its start", "triage decision")
	}
	if r.HeaderLandingRefused {
		return owned(MoverDevelopmentManager, "find and fix why the weekly header landing is refused", "triage decision")
	}
	if r.ConversationUnopened {
		return owned(MoverHarness, "fix what stops the conversation opening", "harness fix")
	}
	return owned(MoverHarness, "fix the harness's refusal of what it composed", "harness fix")
}

func configMismatchRule(Record) (Answer, bool) {
	return owned(MoverHarness, "restart the part on a build that reads the configuration", "yoyo stop and yoyo start")
}

func serviceCopiesRule(Record) (Answer, bool) {
	return owned(MoverDevelopmentManager, "find and stop what started the extra copy", "")
}

func holdRule(r Record) (Answer, bool) {
	switch r.Hold {
	case OperatorHold:
		return operator(OperatorOwnHold, "lift the hold", "yoyo resume")
	case CapacityHold:
		return owned(MoverHarness, "resume the roles when the provider's usage limit resets", "")
	case LaunchSettingsHold, ReadingGuardHold:
		// The harness checks the installed CLI again by itself and lifts the hold
		// once the check passes; what a person does is fix the installation, which
		// is no decision, so the operator is not its owner.
		return owned(MoverHarness, "check the provider's CLI again and lift the hold once it passes", "")
	case DiskSpaceHold:
		return owned(MoverDevelopmentManager, "free space on the disk, or close the hold's follow-up with a reason; the harness lifts the hold once the disk has the warning level free", "")
	case IntakeHold:
		if !r.Braked {
			if r.HeldByOperator {
				return operator(OperatorOwnHold, "release intake", "yoyo release")
			}
			if r.HeldByBrake {
				// A brake hold from before the brake kept a record of its own.
				return owned(MoverDevelopmentManager, "decide whether intake reopens", "brake decision")
			}
			// A hold whose record says nobody placed it is nobody's to lift
			// by right; it is an entry for her to classify.
			return Answer{}, false
		}
		// Her release is read ahead of an escalation, because the two can stand
		// together on a hold the harness escalated and her release is what the
		// session acts on.
		switch {
		case r.BrakeReleased:
			return owned(MoverHarness, "lift the hold the development manager released", "watch session")
		case r.BrakeEscalated:
			// The architect's ruling of 2026-10-17 and the operating rule that the
			// brake never summons the operator: an escalated brake is the Lead
			// Product Manager's, and the operator is told and may release it.
			return owned(MoverProductManager, "decide whether intake reopens; the operator is told and may release it", "yoyo release")
		case r.BrakeProbing:
			return owned(MoverHarness, "run the probe the development manager decided on", "watch session")
		}
		return owned(MoverDevelopmentManager, "decide what happens to the brake's hold", "brake decision")
	}
	return Answer{}, false
}

func directiveRule(Record) (Answer, bool) {
	// She ends it, or carries it into a document or an item; where settling it
	// would change what the goals admit, what reaches the operator is her drafted
	// change to the goals as an amendment, which that rule names him for.
	return owned(MoverProductManager, "end the directive, or carry it into a document or a work item", "yoyo directive resolve")
}

func outageRule(r Record) (Answer, bool) {
	// A record that names no cause is read as the login, as the outage's own
	// sentence reads it (runstate.ProviderOutage.Says).
	switch r.OutageCause {
	case domain.ProviderUnreachable:
		return owned(MoverNobody, "nothing: the harness resumes once the provider answers", "")
	case domain.ProviderProgramMissing:
		// Installing a program into the operator's own account on the machine
		// the harness runs on is something only the holder of that account can
		// do; the harness already looks in the usual install folders, so what is
		// left is a program that is not installed anywhere it can find.
		return operator(OperatorCredential, "install the provider's program again, or set providers.<provider>.binary to its full path", "the provider's installation in the operator's account")
	}
	return operator(OperatorCredential, "log in to the provider again", "the provider's login")
}

func stallRule(r Record) (Answer, bool) {
	switch r.Stall {
	case StallOperatorHold:
		return holdRule(Record{Hold: OperatorHold})
	case StallIntakeHold:
		held := r
		held.Hold = IntakeHold
		return holdRule(held)
	case StallProviderAway:
		return outageRule(r)
	case StallDivergedTarget:
		return operator(OperatorDivergedHistory, "say which history is right, following \"Unwedging a target branch that diverged from the forge\" in docs/guides/git-maintenance-and-a-diverged-target.md", "rights on the protected branch")
	case StallNoCapacity, StallProviderWindow, StallTrackerWait, StallClearingReasons, StallRedeploying, StallUnwatched:
		return owned(MoverNobody, "nothing: it clears by itself", "")
	case StallStoreUnreadable:
		return owned(MoverHarness, "read the queue again until it answers", "watch session")
	case StallSessionBlocked:
		return owned(MoverHarness, "retry the runs once the refusing condition clears", "watch session")
	case StallDrainOverrun:
		return owned(MoverHarness, "restart the watch session into the deployed build", "watch session")
	case StallSessionIdle, StallNoWatchSession:
		// The parts of the product are started and restarted by the product, not
		// by a person (operating rule 6de828a8).
		return owned(MoverHarness, "start a watch session to pull the queue", "yoyo start")
	}
	return Answer{}, false
}

func heldWorkRule(r Record) (Answer, bool) {
	switch {
	case r.AwaitingCarryOut:
		return owned(MoverHarness, "carry out the decision already recorded", "watch session")
	case r.AwaitingWork:
		return owned(MoverHarness, "put the stoppage back on the development manager's docket once the work it waits on closes", "watch session")
	case r.AwaitingTime:
		return owned(MoverHarness, "put the stoppage back on the development manager's docket once the time they set has come", "watch session")
	case r.Parked:
		return owned(MoverProductManager, "release each item once what it was parked for is settled", "tracker")
	case r.NeedsDesign:
		// docs/designs/needs-design-gate.md: the architect writes the design and
		// the harness takes the label off when it lands.
		return owned(MoverArchitect, "write the design each item waits on, naming the item, and let it land", "design")
	case r.WaitsOnWork:
		return owned(MoverHarness, "pull each item once the work it waits on lands", "watch session")
	case r.Unread:
		return owned(MoverNobody, "nothing here can say; the refusal beside each item says what could not be read", "")
	case r.OutsideNamedEpics:
		// Epic mode doing what the operator asked: nothing waits on anybody,
		// and the work starts once it joins an open epic or epic mode ends.
		return owned(MoverNobody, "nothing: each starts once it is added to an open epic, or epic mode is turned off", "")
	case r.HeldByEpicBudget:
		// A limit the operator set doing what he set it for, like an epic that
		// is out of budget: nothing waits on anybody, and the item starts once
		// the epic's budget allows it.
		return owned(MoverNobody, "nothing: each starts once its epic's budget allows it, which `yoyo epic budget` raises", "")
	}
	return owned(MoverDevelopmentManager, "decide what becomes of each stopped run", "triage decision")
}

func stoppageRule(r Record) (Answer, bool) {
	switch {
	case r.NeverRan:
		return owned(MoverNobody, "nothing: the mark clears when the item is closed or put back to open, or when a run takes it", "")
	case r.DocumentRun:
		return roleOwned(r.Role, "decide what becomes of the document run", "conversation")
	case r.IntegrationResumable, r.AwaitingCarryOut, r.HarnessContinues:
		return owned(MoverHarness, "continue the run", "watch session")
	}
	return owned(MoverDevelopmentManager, "decide what becomes of the stopped run", "triage decision")
}

func operatorActionRule(r Record) (Answer, bool) {
	if r.Reason.Valid() {
		return operator(r.Reason, "do what the finding asks", "the step the finding names")
	}
	// A raise of an item's cap past the development manager's five was once a
	// hand on the operator's keyboard. It is the Lead Product Manager's to grant
	// now, and the harness carries her grant out, so a record written before
	// names her as the one deciding and carries nothing for him to type.
	if r.Hand == HandCapCrossing && (r.FromEscalation || r.FromReport) {
		return owned(MoverProductManager, "decide whether to grant the item another raise of its limit, up to five past the development manager's and never past ten", "grant action")
	}
	// A finding recorded as a role's decision needing the operator's hand stays
	// with the role that decided it: the development manager for her escalation,
	// and the role that handled the report, or the Lead Product Manager where the
	// handling names none, for a handling.
	if r.Hand.Valid() {
		switch {
		case r.FromEscalation:
			return withHand(Answer{Owner: MoverDevelopmentManager, Remedy: "have the operator carry out her decision", Capability: "the command the hand names"}, true, r.Hand, r.Command)
		case r.FromReport:
			role := r.Role
			if !role.Valid() {
				role = domain.RoleProductManager
			}
			answer, ok := roleOwned(role, "have the operator carry out the decision the handling records", "the command the hand names")
			return withHand(answer, ok, r.Hand, r.Command)
		}
	}
	switch {
	case r.FromEscalation:
		// An escalation naming the operator for no reason on the list goes back
		// to the development manager who decided it.
		return owned(MoverDevelopmentManager, "decide the stopped run again", "triage decision")
	case r.FromReport:
		// A handling naming him for no reason on the list goes back to the role
		// that handled it, or to the Lead Product Manager, who handles the pile,
		// where the handling names none.
		role := r.Role
		if !role.Valid() {
			role = domain.RoleProductManager
		}
		return roleOwned(role, "handle the report again", "report handling")
	}
	return Answer{}, false
}

func productDecisionRule(Record) (Answer, bool) {
	return owned(MoverDevelopmentManager, "stop the run or let it finish", "triage decision")
}

func humanGateRule(r Record) (Answer, bool) {
	if r.GateUnreadable {
		// No act records a declaration nothing could read; the item's text is the
		// Lead Product Manager's to correct.
		return owned(MoverProductManager, "correct the item's declaration of the gate", "tracker")
	}
	return operator(OperatorHumanGate, "take the step and record it", "yoyo gate record")
}

func untracedPassRule(r Record) (Answer, bool) {
	return roleOwned(r.Role, "record the pass's findings at its next pass", "")
}

func factoryStallRule(Record) (Answer, bool) {
	return owned(MoverHarness, "get a pass or a pull to succeed", "")
}

func trackerUnansweredRule(Record) (Answer, bool) {
	return owned(MoverHarness, "ask the tracker again until it answers", "")
}

func forgeCertificateRule(Record) (Answer, bool) {
	return owned(MoverHarness, "start the supervisor again outside the shell that cannot read the certificate store", "yoyo stop and yoyo start, from an ordinary terminal")
}

func unrunCheckRule(Record) (Answer, bool) {
	return owned(MoverDevelopmentManager, "give the check what it lacks, or change the check", "")
}

func capacityDegradedRule(Record) (Answer, bool) {
	return owned(MoverNobody, "nothing: the limit lifts on the provider's clock", "")
}

// unreadableRunRule is a run record that will not read. Nothing acts on the
// run meanwhile, so whether it is a run still going and what becomes of its
// work is the development manager's to find out; the harness reads it again as
// soon as its file changes.
// capacityBlockedRule is a run or conversation parked or held on the
// provider's capacity. A run asleep on a reset asks again by itself, and one the
// usage window stopped is pulled again once the window resets, so both are the
// harness's. A run the refusal stopped handed its item to the development
// manager, whose decision it is. A refused turn is served by asking again once
// the limit lifts, which waits on nobody.
func capacityBlockedRule(r Record) (Answer, bool) {
	switch r.Capacity {
	case CapacityRunWaiting:
		return owned(MoverHarness, "ask the provider again at the run's next probe", "")
	case CapacityRunRequeued:
		return owned(MoverHarness, "pull the item again once the usage window resets", "")
	case CapacityRunStopped:
		return owned(MoverDevelopmentManager, "decide what becomes of the stopped run", "triage decision")
	case CapacityTurnRefused:
		return owned(MoverNobody, "nothing: the turn is served by asking again once the limit lifts", "")
	}
	return Answer{}, false
}

func unreadableRunRule(Record) (Answer, bool) {
	return owned(MoverDevelopmentManager, "find out why the run record does not read and settle the run", "")
}

func keptHeavyCheckRule(Record) (Answer, bool) {
	return owned(MoverDevelopmentManager, "give the place back if it is a hang", "yoyo heavy-checks release")
}

// mergeQueueOverdueRule is a merge queue entry stuck at one step. Whether the
// step is a hang to clear or something to let finish, and whether the entry is
// taken up again or handed back so the entries behind it go on, is a judgement
// about run reliability, which is the development manager's, and both are
// commands she has. The same holds of an entry the queue's worker stopped on
// the same way pass after pass. The one exception is such a stop whose error
// established, by its type, an act only a person can take — a credential the
// forge refused, a repository setting, a protected file — which is the
// operator's for that reason, carried on the record.
func mergeQueueOverdueRule(r Record) (Answer, bool) {
	switch r.Reason {
	case OperatorCredential, OperatorRepositorySetting, OperatorProtectedFile:
		return operator(r.Reason, "take the step only a person can take that the queue's stop names, and the next pass goes on by itself", "the step the entry cites")
	}
	return owned(MoverDevelopmentManager, "find what holds the entry, then take it up again or hand it back so the entries behind it go on", "yoyo queue retry|hand-back")
}

func laneHumanBlockRule(r Record) (Answer, bool) {
	if r.Reason.Valid() {
		return operator(r.Reason, "take the step the program manager's report names", "the step the entry cites")
	}
	return owned(MoverProductManager, "correct the program manager's report, which names the operator but gives no reason only a person can act on", "report handling")
}

// documentApprovalRule is a document waiting for the operator's approval. One
// stating the product's intent is his for a change of fundamental intent: the
// Lead Product Manager approves a consistent rewording of her own, so one
// still waiting is a change she could not approve. One that asks the operator a
// question is the operator's whatever its kind. Any other is waiting on him
// because the project's approval setting for its kind asks for a person, which
// is no reason on his closed list, so it stays its owning role's, as the
// ownership design's "A role's decision that needs the operator's hand" says,
// and the remedy names his act. One the harness confirms itself waits on
// nobody's decision, only on the harness confirming and sending it, so it is
// the harness's whatever its kind.
//
// A document already confirmed or approved that waits only for a person to put
// it in a repository the harness cannot reach is no decision of his at all: the
// owning role finished it, and his hand carries the placement out. That holds
// for a document stating the product's intent too, since somebody already
// decided it.
func documentApprovalRule(r Record) (Answer, bool) {
	if r.Hand == HandDocumentPlacement {
		answer, ok := roleOwned(r.Role, "put the finished document in the repository it is kept in; the entry clears once it is found there", "document placement")
		return withHand(answer, ok, HandDocumentPlacement, r.Command)
	}
	if r.HarnessConfirms {
		return owned(MoverHarness, "confirm the document under its kind's approval setting and send it to be published", "document publication")
	}
	if r.Question != "" {
		answer, ok := operator(OperatorFundamentalIntent, "answer the document's question by approving or declining it", documentDecisionCommand)
		answer.ReasonDetail = "a change that asks a question only the operator answers, because " + r.Question
		return answer, ok
	}
	if r.FundamentalIntent {
		answer, ok := operator(OperatorFundamentalIntent, "approve or decline the document", documentDecisionCommand)
		answer.ReasonDetail = intentDocumentReason(r.DocumentKind)
		return answer, ok
	}
	answer, ok := roleOwned(r.Role, "have the operator approve or decline the document, as the project's approval setting for its kind asks", documentDecisionCommand)
	return withHand(answer, ok, HandDocumentConfirmation, r.Command)
}

// documentDecisionCommand is how the operator decides a document a role wrote:
// a message to the conversation that wrote it, naming the document as that
// conversation lists it. No command of its own approves one; `yoyo chat` is the
// same as `yoyo agent chat product-manager`, and the entry's own account names
// the exact conversation and document.
const documentDecisionCommand = `yoyo agent chat <agent> --message "approve <document>" or --message "decline <document> <reason>"`

// intentDocumentReason is why a waiting change to one of the product's
// documents is the operator's, naming the document's kind: only a change the
// Lead Product Manager recorded as consistent with intent, naming the work item
// that directed it, is approved as hers, and one that adds or removes a goal or
// creates the goals or the brief never is; anything still waiting is one of
// those, so it waits for him.
func intentDocumentReason(kind string) string {
	what := "a document of the product's intent"
	switch kind {
	case "brief":
		what = "the brief"
	case "goals":
		what = "the goals"
	case "non-goals":
		what = "the non-goals"
	case "rules":
		what = "the operating rules"
	}
	return "a change to " + what + " that the Lead Product Manager could not approve as consistent with intent, so it waits for the operator to decide"
}

// concernRule is a role's question about work it would not propose because of
// what the goals admit: work that serves no goal it can find, work that would
// cut against one, or work that fits them and that it judges against the
// product's intent. Each answer decides what the goals admit or refuse, so it
// is the operator's for a change of fundamental intent, whichever role asked.
// concernAnswerCommand is how the operator answers a concern: a message to the
// conversation that raised it, naming the concern, which records the answer
// rather than starting a turn about it.
const concernAnswerCommand = `yoyo agent chat <agent> --message "answer <concern> <your answer>"`

func concernRule(Record) (Answer, bool) {
	return operator(OperatorFundamentalIntent, "answer the concern in the conversation that raised it", concernAnswerCommand)
}

// epicStepNotTakenRule is the role a step of an open epic is with after its
// passes ran out without taking it. The step is still that role's: nothing
// moved it to anybody else, and no pass starts for it on its own any more, so
// the role takes it when asked in its conversation, or it is sent back to the
// role it moved up from, which is woken for it again.
func epicStepNotTakenRule(r Record) (Answer, bool) {
	return roleOwned(r.Role, "take the step the epic waits on, or send it back to the role it moved up from; no pass starts for it on its own", "yoyo epic send-back")
}

// conversationTurnTooLargeRule is the harness's: the parts of the turn that
// never give way are the role's instructions, the picture's fixed sections and
// the turn's own message and evidence, all of which the harness composed or
// bounded, so a turn they alone make too large is a defect in the harness that
// waiting will not end. The first turn the provider serves clears it.
func conversationTurnTooLargeRule(Record) (Answer, bool) {
	return owned(MoverHarness, "fix what makes the conversation's turn too large to send", "harness fix")
}

// followUpRule is the owner the follow-up recorded. The operator is that owner
// only with a reason from his closed list, and never on a follow-up he or his
// assistant recorded, which is the Lead Product Manager's unless it names
// another role (docs/designs/ownership-and-the-operator.md, the follow-up row).
// A recorded owner the registry does not name is an entry to classify.
func followUpRule(r Record) (Answer, bool) {
	const remedy, capability = "do what the follow-up's check waits on, or close it with a reason", "follow-up"
	if r.RecordedOwner.IsOperator() {
		if r.RecordedByOperator {
			return owned(MoverProductManager, remedy, capability)
		}
		if !r.Reason.Valid() {
			return Answer{}, false
		}
		return operator(r.Reason, remedy, capability)
	}
	if !r.RecordedOwner.Valid() || r.RecordedOwner == MoverUnnamed {
		return Answer{}, false
	}
	return owned(r.RecordedOwner, remedy, capability)
}
