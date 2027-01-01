package handoffs

import (
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// The entries' identifiers. One is never changed or used again for another
// handoff.
const (
	// To and from the operator.
	OperatorStates             ID = "operator-states-what-they-want"
	OperatorAsksForPass        ID = "operator-asks-for-a-pass"
	ConcernRaised              ID = "concern-raised"
	ProductDocumentWritten     ID = "product-document-written"
	DesignAsksQuestion         ID = "design-asks-a-question"
	DesignToApprove            ID = "design-to-approve"
	RunProposesIntent          ID = "run-proposes-a-change-of-intent"
	ConversationProposesIntent ID = "conversation-proposes-a-change-of-intent"
	WorkToApprove              ID = "work-to-approve"
	LaneWorkToApprove          ID = "lane-work-to-approve"
	StopNeedsPerson            ID = "stop-needs-a-person"
	ReportNeedsPerson          ID = "report-needs-a-person"
	AddressedReportNeedsPerson ID = "addressed-report-needs-a-person"
	StepForPerson              ID = "step-for-a-person"
	LaneStepForPerson          ID = "lane-step-for-a-person"
	LaneBlockedOnPerson        ID = "lane-blocked-on-a-person"
	MessageAsksOperator        ID = "message-asks-the-operator"

	// Between the roles.
	MessageAsksManager            ID = "message-asks-the-lead-product-manager"
	MessageStartsWork             ID = "message-starts-work"
	WorkCarriedByRole             ID = "work-carried-by-a-role"
	LaneWorkCarriedByRole         ID = "lane-work-carried-by-a-role"
	WorkFinished                  ID = "work-finished"
	ItemNeedsDesign               ID = "item-needs-a-design"
	LaneItemNeedsDesign           ID = "lane-item-needs-a-design"
	RunNeedsDesign                ID = "run-needs-a-design"
	DesignNamesPieces             ID = "design-names-pieces"
	GoalsReviewed                 ID = "goals-reviewed"
	ProposedWork                  ID = "proposed-work"
	WorkToBuild                   ID = "work-to-build"
	LaneWorkToBuild               ID = "lane-work-to-build"
	PassReported                  ID = "pass-reported"
	PassRequested                 ID = "pass-requested"
	ChangeToJudge                 ID = "change-to-judge"
	ChangeToFix                   ID = "change-to-fix"
	DocumentToJudge               ID = "document-to-judge"
	DocumentToRevise              ID = "document-to-revise"
	DocumentNotPublished          ID = "document-not-published"
	DocumentHeld                  ID = "document-held"
	HeldDocumentDecided           ID = "held-document-decided"
	DocumentRetried               ID = "document-retried"
	RunProposesAmendment          ID = "run-proposes-an-amendment"
	ConversationProposesAmendment ID = "conversation-proposes-an-amendment"
	RunStopped                    ID = "run-stopped"
	DeveloperCannotMeet           ID = "developer-cannot-meet-the-item"
	ReviewerCannotMeet            ID = "reviewer-cannot-meet-the-item"
	RepairDecided                 ID = "repair-decided"
	RerunDecided                  ID = "rerun-decided"
	ClaimGivenBack                ID = "claim-given-back"
	StartDecided                  ID = "start-decided"
	IntentQuestioned              ID = "intent-questioned"
	DesignQuestioned              ID = "design-questioned"
	AnsweredByUpdate              ID = "answered-by-update"
	AnsweredByRelease             ID = "answered-by-release"
	AnsweredByGrant               ID = "answered-by-grant"
	NoLongerWanted                ID = "no-longer-wanted"
	IntakeQuestioned              ID = "intake-questioned"

	// To and from how a change lands.
	TeamBranchToJudge     ID = "team-branch-to-judge"
	ApprovedToLand        ID = "approved-to-land"
	ApprovedForPerson     ID = "approved-for-a-person"
	PullRequestToMerge    ID = "pull-request-to-merge"
	BranchToMerge         ID = "branch-to-merge"
	LandingConflict       ID = "landing-conflict"
	MergeDropped          ID = "merge-dropped"
	MergeAskedAgain       ID = "merge-asked-again"
	DocumentConflict      ID = "document-conflict"
	QueueAsksReview       ID = "queue-asks-for-a-review"
	QueueSendsToManager   ID = "queue-sends-to-the-development-manager"
	QueueSendsToDeveloper ID = "queue-sends-to-the-developer"
	QueueSendsToOwner     ID = "queue-sends-to-the-document-owner"
	ChangesRequested      ID = "changes-requested"
	UpdateConflict        ID = "update-conflict"
	CommentMade           ID = "comment-made"
	UpdateRefused         ID = "update-refused"
	PullRequestClosed     ID = "pull-request-closed"
	FeedbackRepairDecided ID = "feedback-repair-decided"
	TeamCommented         ID = "team-commented"
	TeamPullRequestClosed ID = "team-pull-request-closed"
	TeamBranchRefused     ID = "team-branch-refused"
	TeamConflictDecided   ID = "team-conflict-decided"
)

// All is the list. Each call returns its own copy.
func All() []Entry {
	return []Entry{
		// To and from the operator.
		{ID: OperatorStates, Gives: By(Operator), Takes: to(Role(domain.RoleProductManager)),
			Words: "what they want", Paths: []Path{Delivery}},
		{ID: OperatorAsksForPass, Gives: By(Operator), Takes: to(Role(domain.RoleProgramManager)),
			Words: "a request to look at something now", Paths: []Path{Delivery}},
		{ID: ConcernRaised, Gives: Giver{Act: Concern}, Takes: asks(ownership.KindConcern, ownership.Record{}),
			Words: "a question only they can answer", Paths: []Path{ReachesOperator}},
		{ID: ProductDocumentWritten, Gives: Giver{Act: WriteDocuments, Scope: ProductDocuments}, Takes: asks(ownership.KindDocumentApproval, ownership.Record{FundamentalIntent: true}),
			Words: "a change to what the product is for, to approve", Paths: []Path{Documents, ReachesOperator}},
		{ID: DesignAsksQuestion, Gives: Giver{Act: WriteDocuments, Scope: DesignDocuments}, Takes: asks(ownership.KindDocumentApproval, ownership.Record{Question: "its change raises one"}),
			Words: "a question that a change to a design raises", Paths: []Path{Design, Documents, ReachesOperator}},
		{ID: DesignToApprove, Gives: Giver{Act: WriteDocuments, Scope: DesignDocuments}, Takes: Taker{Kind: ownership.KindDocumentApproval, Record: ownership.Record{Role: domain.RoleArchitect}, Hand: true},
			When: personApprovesDesigns, Words: "a design to approve", Paths: []Path{Design, Documents, ReachesOperator}},
		{ID: RunProposesIntent, Gives: By(Role(domain.RoleDeveloper)), Takes: asks(ownership.KindAmendment, ownership.Record{FundamentalIntent: true}),
			Words: "a proposed change to what the product is for, from a run", Paths: []Path{Documents, ReachesOperator}},
		{ID: ConversationProposesIntent, Gives: Giver{Act: Amendment}, Takes: asks(ownership.KindAmendment, ownership.Record{FundamentalIntent: true}),
			Words: "a proposed change to what the product is for", Paths: []Path{Documents, ReachesOperator}},
		{ID: WorkToApprove, Gives: Giver{Act: Proposal}, Takes: to(Operator),
			Words: "work to approve before it is admitted", Paths: []Path{Delivery, ReachesOperator}},
		{ID: LaneWorkToApprove, Gives: Giver{Act: Create, Scope: InLane}, Takes: to(Operator),
			Words: "work for its lane to approve before it is admitted", Paths: []Path{Delivery, ReachesOperator}},
		{ID: StopNeedsPerson, Gives: Giver{Act: Triage, Decision: "escalate"}, Takes: asks(ownership.KindOperatorAction, ownership.Record{FromEscalation: true, Reason: ownership.OperatorCredential}),
			Words: "a stopped item that needs a step only a person can take", Paths: []Path{StoppedWork, ReachesOperator}},
		{ID: ReportNeedsPerson, Gives: Giver{Act: Handle}, Takes: asks(ownership.KindOperatorAction, ownership.Record{FromReport: true, Reason: ownership.OperatorCredential}),
			Words: "a report that needs a step only a person can take", Paths: []Path{ReachesOperator}},
		{ID: AddressedReportNeedsPerson, Gives: Giver{Act: Handle, Scope: Addressed}, Takes: asks(ownership.KindOperatorAction, ownership.Record{FromReport: true, Reason: ownership.OperatorCredential}),
			Words: "a report addressed to it that needs a step only a person can take", Paths: []Path{ReachesOperator}},
		{ID: StepForPerson, Gives: Giver{Act: Create}, Takes: asks(ownership.KindHumanGate, ownership.Record{}),
			When: admitsUnasked, Words: "a step in a work item that only a person can take", Paths: []Path{Delivery, ReachesOperator}},
		{ID: LaneStepForPerson, Gives: Giver{Act: Create, Scope: InLane}, Takes: asks(ownership.KindHumanGate, ownership.Record{}),
			When: admitsUnasked, Words: "a step in its lane's work that only a person can take", Paths: []Path{Delivery, ReachesOperator}},
		{ID: LaneBlockedOnPerson, Gives: Giver{Act: LaneReport}, Takes: asks(ownership.KindLaneHumanBlock, ownership.Record{Reason: ownership.OperatorCredential}),
			Words: "work in its lane that only a person can move", Paths: []Path{ReachesOperator}},
		{ID: MessageAsksOperator, Gives: By(Reader), Takes: asks(ownership.KindIntakeQuestion, ownership.Record{QuestionsToPerson: true}),
			When: asksPerson, Words: "a message that no rule covers", Paths: []Path{ReachesOperator}},

		// Between the roles.
		{ID: MessageAsksManager, Gives: By(Reader), Takes: asks(ownership.KindIntakeQuestion, ownership.Record{}),
			When: asksManager, Words: "a message that no rule covers", Paths: []Path{Delivery}},
		{ID: MessageStartsWork, Gives: By(Reader), Takes: to(Role(domain.RoleDeveloper)),
			When: messagesRead, Words: "work that a rule admits from a message", Paths: []Path{Delivery}},
		{ID: WorkCarriedByRole, Gives: Giver{Act: Create}, Takes: asks(ownership.KindCarriedItem, ownership.Record{}),
			When: admitsUnasked, Words: "work to carry out in its own conversation", Paths: []Path{Delivery}},
		{ID: LaneWorkCarriedByRole, Gives: Giver{Act: Create, Scope: InLane}, Takes: asks(ownership.KindCarriedItem, ownership.Record{}),
			When: admitsUnasked, Words: "work from its lane to carry out in its own conversation", Paths: []Path{Delivery}},
		{ID: WorkFinished, Gives: Giver{Act: Finished}, Takes: asks(ownership.KindFollowUp, ownership.Record{RecordedOwner: ownership.MoverProductManager}),
			Words: "that work, finished", Paths: []Path{Delivery}},
		{ID: ItemNeedsDesign, Gives: Giver{Act: Label}, Takes: asks(ownership.KindHeldWork, ownership.Record{NeedsDesign: true}),
			Words: "an item that waits for a design", Paths: []Path{Design}},
		{ID: LaneItemNeedsDesign, Gives: Giver{Act: Label, Scope: InLane}, Takes: asks(ownership.KindHeldWork, ownership.Record{NeedsDesign: true}),
			Words: "an item in its lane that waits for a design", Paths: []Path{Design}},
		{ID: RunNeedsDesign, Gives: By(Role(domain.RoleDeveloper)), Takes: asks(ownership.KindHeldWork, ownership.Record{NeedsDesign: true}),
			Words: "a question the design has to answer", Paths: []Path{Design}},
		{ID: DesignNamesPieces, Gives: By(Role(domain.RoleArchitect)), Takes: to(Role(domain.RoleProductManager)),
			When: managerPasses, Words: "a landed design that names pieces to build", Paths: []Path{Design, Delivery}},
		{ID: GoalsReviewed, Gives: By(Role(domain.RoleArchitect)), Takes: to(Role(domain.RoleProductManager)),
			When: dailyReview, Words: "what holds back each goal not yet met", Paths: []Path{Design, Delivery}},
		{ID: ProposedWork, Gives: Giver{Act: Proposal}, Takes: to(Role(domain.RoleDeveloper)),
			Words: "work to build, once it is admitted", Paths: []Path{Delivery}},
		{ID: WorkToBuild, Gives: Giver{Act: Create}, Takes: to(Role(domain.RoleDeveloper)),
			When: admitsUnasked, Words: "work to build", Paths: []Path{Delivery}},
		{ID: LaneWorkToBuild, Gives: Giver{Act: Create, Scope: InLane}, Takes: to(Role(domain.RoleDeveloper)),
			When: admitsUnasked, Words: "work it admits inside its own lane", Paths: []Path{Delivery}},
		{ID: PassReported, Gives: Giver{Act: Report, Only: domain.RoleProgramManager}, Takes: asks(ownership.KindReports, ownership.Record{}),
			Words: "requests, and a summary of each pass", Paths: []Path{Delivery}},
		{ID: PassRequested, Gives: Giver{Act: PassRequest}, Takes: to(Role(domain.RoleProgramManager)),
			Words: "a request to look at something now", Paths: []Path{Delivery}},
		{ID: ChangeToJudge, Gives: By(Role(domain.RoleDeveloper)), Takes: to(Role(domain.RoleReviewer)),
			Words: "a change to judge", Paths: []Path{Delivery, Repair}},
		{ID: ChangeToFix, Gives: By(Role(domain.RoleReviewer)), Takes: to(Role(domain.RoleDeveloper)),
			Words: "what to fix", Paths: []Path{Delivery, Repair}},
		{ID: DocumentToJudge, Gives: By(DocumentOwner), Takes: to(Role(domain.RoleReviewer)),
			Words: "a document to judge", Paths: []Path{Design, Documents}},
		{ID: DocumentToRevise, Gives: By(Role(domain.RoleReviewer)), Takes: asks(ownership.KindStoppage, ownership.Record{DocumentRun: true}),
			Words: "a document to revise", Paths: []Path{Design, Documents}},
		{ID: DocumentNotPublished, Gives: By(DocumentOwner), Takes: asks(ownership.KindStoppage, ownership.Record{}),
			Words: "a document that could not be published and that nothing judged", Paths: []Path{Documents, StoppedWork}},
		{ID: DocumentHeld, Gives: By(DocumentOwner), Takes: to(Role(domain.RoleDevelopmentManager)),
			Words: "a new version of a document sent back too many times", Paths: []Path{Documents}},
		{ID: HeldDocumentDecided, Gives: Giver{Act: HeldDocument}, Takes: to(DocumentOwner),
			Words: "whether that version is sent", Paths: []Path{Documents}},
		{ID: DocumentRetried, Gives: Giver{Act: Triage, Decision: "retry"}, Takes: to(Role(domain.RoleReviewer)),
			Words: "a stopped document, to be published again", Paths: []Path{Documents, StoppedWork}},
		{ID: RunProposesAmendment, Gives: By(Role(domain.RoleDeveloper)), Takes: asks(ownership.KindAmendment, ownership.Record{}),
			Words: "a proposed change to a document, from a run", Paths: []Path{Documents}},
		{ID: ConversationProposesAmendment, Gives: Giver{Act: Amendment}, Takes: asks(ownership.KindAmendment, ownership.Record{}),
			Words: "a proposed change to a document", Paths: []Path{Documents}},
		{ID: RunStopped, Gives: By(Role(domain.RoleDeveloper)), Takes: asks(ownership.KindStoppage, ownership.Record{}),
			Words: "a run that stopped", Paths: []Path{Repair, StoppedWork}},
		{ID: DeveloperCannotMeet, Gives: By(Role(domain.RoleDeveloper)), Takes: asks(ownership.KindStoppage, ownership.Record{}),
			Words: "an item that cannot be met as it is written", Paths: []Path{StoppedWork}},
		{ID: ReviewerCannotMeet, Gives: By(Role(domain.RoleReviewer)), Takes: asks(ownership.KindStoppage, ownership.Record{}),
			Words: "an item that cannot be met as it is written", Paths: []Path{StoppedWork}},
		{ID: RepairDecided, Gives: Giver{Act: Triage, Decision: "repair"}, Takes: to(Role(domain.RoleDeveloper)),
			Words: "a decision to repair it", Paths: []Path{Repair, StoppedWork}},
		{ID: RerunDecided, Gives: Giver{Act: Triage, Decision: "rerun"}, Takes: to(Role(domain.RoleDeveloper)),
			Words: "a decision to run it again", Paths: []Path{StoppedWork}},
		{ID: ClaimGivenBack, Gives: Giver{Act: Triage, Decision: "give-back-claim"}, Takes: to(Role(domain.RoleDeveloper)),
			Words: "a run it decided again, to be tried once more", Paths: []Path{StoppedWork}},
		{ID: StartDecided, Gives: Giver{Act: Triage, Decision: "start"}, Takes: to(Role(domain.RoleDeveloper)),
			Words: "an item to start next", Paths: []Path{Delivery, StoppedWork}},
		{ID: IntentQuestioned, Gives: Giver{Act: Triage, Decision: "escalate"}, Takes: to(Role(domain.RoleProductManager)),
			Words: "a stopped item whose purpose is in question", Paths: []Path{StoppedWork}},
		{ID: DesignQuestioned, Gives: Giver{Act: Triage, Decision: "escalate"}, Takes: to(Role(domain.RoleArchitect)),
			Words: "a stopped item whose design is in question", Paths: []Path{Design, StoppedWork}},
		{ID: AnsweredByUpdate, Gives: Giver{Act: Update, Only: domain.RoleProductManager}, Takes: asks(ownership.KindStoppage, ownership.Record{}),
			Words: "what was decided about that item", Paths: []Path{StoppedWork}},
		{ID: AnsweredByRelease, Gives: Giver{Act: Unpark, Only: domain.RoleProductManager}, Takes: asks(ownership.KindStoppage, ownership.Record{}),
			Words: "what was decided about that item", Paths: []Path{StoppedWork}},
		{ID: AnsweredByGrant, Gives: Giver{Act: Grant, Only: domain.RoleProductManager}, Takes: asks(ownership.KindStoppage, ownership.Record{}),
			Words: "what was decided about that item", Paths: []Path{StoppedWork}},
		{ID: NoLongerWanted, Gives: Giver{Act: InFlight}, Takes: asks(ownership.KindProductDecision, ownership.Record{}),
			Words: "a decision that work under way is no longer wanted as it stands", Paths: []Path{StoppedWork}},
		{ID: IntakeQuestioned, Gives: Giver{Act: Brake, Decision: "escalate"}, Takes: asks(ownership.KindHold, ownership.Record{Hold: ownership.IntakeHold, Braked: true, BrakeEscalated: true}),
			When: brakeSet, Words: "whether new work may start again", Paths: []Path{StoppedWork}},

		// To and from how a change lands.
		{ID: ApprovedToLand, Gives: By(Role(domain.RoleReviewer)), Takes: to(Landing),
			When: byHarness, Words: "an approved change", Paths: []Path{Delivery}},
		{ID: ApprovedForPerson, Gives: By(Role(domain.RoleReviewer)), Takes: to(Landing),
			When: byPerson, Words: "an approved change for a person to merge", Paths: []Path{Delivery}},
		{ID: PullRequestToMerge, Gives: By(Landing), Takes: asks(ownership.KindPublication, ownership.Record{PullRequest: true, WaitingForPerson: true}),
			When: personMergesPR, Words: "a pull request to merge", Paths: []Path{Delivery, ReachesOperator}},
		{ID: BranchToMerge, Gives: By(Landing), Takes: to(Operator),
			When: personMerges, Words: "a branch to merge", Paths: []Path{Delivery, ReachesOperator}},
		{ID: LandingConflict, Gives: By(Landing), Takes: to(Role(domain.RoleDeveloper)),
			When: harnessLands, Words: "a change to bring up to date", Paths: []Path{Repair}},
		{ID: MergeDropped, Gives: By(Landing), Takes: asks(ownership.KindPublication, ownership.Record{PullRequest: true, MergeDropped: true}),
			When: harnessLandsPR, Words: "an approved change that GitHub did not merge", Paths: []Path{StoppedWork}},
		{ID: MergeAskedAgain, Gives: Giver{Act: Triage, Decision: "rearm"}, Takes: to(Landing),
			When: harnessLandsPR, Words: "a decision to ask GitHub again to merge it", Paths: []Path{StoppedWork}},
		{ID: DocumentConflict, Gives: By(Landing), Takes: asks(ownership.KindStoppage, ownership.Record{DocumentRun: true}),
			When: harnessLands, Words: "a document that no longer applies there", Paths: []Path{Documents}},
		{ID: QueueAsksReview, Gives: By(Landing), Takes: to(Role(domain.RoleReviewer)),
			When: queueLands, Words: "the change combined with the target branch, to judge", Paths: []Path{Delivery}},
		{ID: QueueSendsToManager, Gives: By(Landing), Takes: asks(ownership.KindStoppage, ownership.Record{}),
			When: queueLands, Words: "a change the queue sent back", Paths: []Path{StoppedWork}},
		{ID: QueueSendsToDeveloper, Gives: By(Landing), Takes: to(Role(domain.RoleDeveloper)),
			When: queueLands, Words: "a change to bring up to date", Paths: []Path{Repair}},
		{ID: QueueSendsToOwner, Gives: By(Landing), Takes: asks(ownership.KindStoppage, ownership.Record{DocumentRun: true}),
			When: queueLands, Words: "a document that was refused there", Paths: []Path{Documents}},
		{ID: ChangesRequested, Gives: By(Landing), Takes: to(Role(domain.RoleDeveloper)),
			When: personMergesPR, Words: "changes a person asked for on the pull request", Paths: []Path{Repair}},
		{ID: UpdateConflict, Gives: By(Landing), Takes: to(Role(domain.RoleDeveloper)),
			When: personMergesPR, Words: "a change to bring up to date", Paths: []Path{Repair}},
		{ID: CommentMade, Gives: By(Landing), Takes: asks(ownership.KindAddressedReport, ownership.Record{Role: domain.RoleDevelopmentManager}),
			When: personMergesPR, Words: "an ordinary comment on the pull request, a document's included", Paths: []Path{Repair, StoppedWork, Documents}},
		{ID: UpdateRefused, Gives: By(Landing), Takes: asks(ownership.KindPublication, ownership.Record{PullRequest: true, WaitingForPerson: true, UpdateRefused: true}),
			When: personMergesPR, Words: "a pull request that cannot be brought up to date", Paths: []Path{StoppedWork}},
		{ID: PullRequestClosed, Gives: By(Landing), Takes: asks(ownership.KindHeldWork, ownership.Record{Parked: true}),
			When: personMergesPR, Words: "a pull request closed without being merged", Paths: []Path{StoppedWork}},
		{ID: FeedbackRepairDecided, Gives: Giver{Act: Triage, Decision: "repair-from-feedback"}, Takes: to(Role(domain.RoleDeveloper)),
			When: feedbackRead, Words: "a repair of something said on a pull request", Paths: []Path{Repair}},
		{ID: TeamCommented, Gives: By(Landing), Takes: asks(ownership.KindAddressedReport, ownership.Record{Role: domain.RoleDevelopmentManager}),
			When: teamFollowed, Words: "what the team said on its pull request", Paths: []Path{Repair, StoppedWork}},
		{ID: TeamPullRequestClosed, Gives: By(Landing), Takes: asks(ownership.KindHeldWork, ownership.Record{Parked: true}),
			When: teamFollowed, Words: "a team's pull request closed without being merged", Paths: []Path{StoppedWork}},
		{ID: TeamBranchRefused, Gives: By(Landing), Takes: asks(ownership.KindAddressedReport, ownership.Record{Role: domain.RoleDevelopmentManager}),
			When: teamNamed, Words: "a target branch that cannot be brought up to date with the team's", Paths: []Path{StoppedWork}},
		{ID: TeamBranchToJudge, Gives: By(Landing), Takes: to(Role(domain.RoleReviewer)),
			When: teamNamed, Words: "the target branch combined with the team's, to judge", Paths: []Path{Delivery}},
		{ID: TeamConflictDecided, Gives: Giver{Act: TeamConflict}, Takes: to(Role(domain.RoleDeveloper)),
			When: teamNamed, Words: "a conflict with the team's branch to resolve", Paths: []Path{Repair}},
	}
}
