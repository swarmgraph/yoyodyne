package orchestrator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// submittedRules is the Lead Product Manager writing the operating rules, with
// the intent mark she gives it.
func submittedRules(intent artifact.Intent) string {
	mark := ""
	if intent != "" {
		mark = fmt.Sprintf(",\"intent\":%q", intent)
	}
	return fmt.Sprintf("Recorded.\n%s\n{\"documents\":[{\"action\":\"create\",\"id\":\"operating-rules\",\"kind\":\"rules\",\"title\":\"Operating rules\",\"directory\":\"docs/product\",\"body\":%q,\"reason\":\"yoyodyne-ifd.433.17 - the standing rules the operator already gave\"%s}]}\n```",
		artifact.WriteFence, "# Operating rules\n\n## Rules\n\n- A work item's notes are append-only.", mark)
}

func rulesConversation(t *testing.T, pipeline Pipeline, provider chat.Backend) chat.Options {
	t.Helper()
	options, _ := publicationConversation(t, pipeline, provider)
	options.Role, options.Agent = domain.RoleProductManager, "product-manager"
	options.DocumentPolicy = artifact.Policy{Brief: domain.ApprovalHuman, Goals: domain.ApprovalHuman, Designs: domain.ApprovalAutomatic, SpecificationsHome: pipeline.Config.Product.Specifications}
	return options
}

// Recording rules the operator already gave is the Lead Product Manager's to
// approve. A rules document she writes marked consistent with intent, naming the
// item that directed it, is not put to the operator although approvals.goals is
// human: it lands through a reviewed run, carrying an approval recorded as hers
// that names her and that item.
func TestARulesDocumentMarkedConsistentIsNotPutToTheOperator(t *testing.T) {
	t.Parallel()

	repository, _, provider, pipeline, runs := automaticFixture(t)
	pipeline.Config.Approvals.Goals = domain.ApprovalHuman
	original := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleProductManager {
			return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: submittedRules(artifact.IntentConsistent)}, nil
		}
		return original(request)
	}
	session, err := chat.Open(rulesConversation(t, pipeline, provider))
	if err != nil {
		t.Fatal(err)
	}
	reply, err := session.Send(context.Background(), "Record the operating rules.")
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.Writes) != 0 || len(session.Writes()) != 0 {
		t.Fatalf("the rules were put to the operator: %+v", session.Writes())
	}
	recorded, err := runs.Recorded()
	if err != nil || len(recorded) != 1 {
		t.Fatalf("runs = %+v, %v", recorded, err)
	}
	state := recorded[0]
	if state.Status != runstate.StatusSucceeded || state.Document == nil || state.ReviewSessionID == "" {
		t.Fatalf("run = %+v", state)
	}
	if state.Selection == nil || !strings.Contains(state.Selection.Reason, "approved by the Lead Product Manager") {
		t.Fatalf("selection does not say whose approval it carries: %+v", state.Selection)
	}
	// Her mark is why the operator was not asked, so the reviewer is told to
	// test it and to refuse the change where it is wrong.
	reviews := provider.RequestsForRole(domain.RoleReviewer)
	if len(reviews) == 0 {
		t.Fatal("no review was asked for")
	}
	for _, want := range []string{"its last revision is marked consistent with intent", "so test the mark against the change", "adding or removing a goal always is one", "Where the mark is wrong, refuse the change"} {
		if !strings.Contains(reviews[len(reviews)-1].Prompt, want) {
			t.Errorf("the reviewer was not told %q", want)
		}
	}
	content := publicationGit(t, repository, "show", "main:docs/product/operating-rules.md")
	if !strings.Contains(content, "by: product-manager") || strings.Contains(content, "by: operator") || strings.Contains(content, "by: harness") ||
		!strings.Contains(content, "reason: yoyodyne-ifd.433.17 - approved by the Lead Product Manager") || !strings.Contains(content, "intent: consistent") {
		t.Fatalf("the landed rules do not carry the Lead Product Manager's approval:\n%s", content)
	}
	set, err := artifact.StoreFor(repository, pipeline.Config.Product).Load()
	if err != nil {
		t.Fatal(err)
	}
	if rules, found := set.Find("operating-rules"); !found || rules.ApprovalState() != artifact.ApprovalApproved {
		t.Fatalf("rules = %+v, found %v", rules, found)
	}
}

// Where the project does not integrate automatically her approval still goes
// through a reviewed run, left on its branch for the operator to merge as every
// change there is, rather than being put to him as an approval.
func TestTheLeadProductManagersApprovalIsReviewedAndHeldForMergeWhereIntegrationIsNotAutomatic(t *testing.T) {
	t.Parallel()

	repository, _, provider, pipeline, runs := automaticFixture(t)
	pipeline.Config.Approvals.Integration = domain.ApprovalHuman
	original := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleProductManager {
			return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: submittedRules(artifact.IntentConsistent)}, nil
		}
		return original(request)
	}
	session, err := chat.Open(rulesConversation(t, pipeline, provider))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Record the operating rules."); err != nil {
		t.Fatal(err)
	}
	if len(session.Writes()) != 0 {
		t.Fatalf("the rules were put to the operator: %+v", session.Writes())
	}
	recorded, err := runs.Recorded()
	if err != nil || len(recorded) != 1 {
		t.Fatalf("runs = %+v, %v", recorded, err)
	}
	state := recorded[0]
	if state.Status != runstate.StatusSucceeded || state.Integration != nil || state.Branch == "" {
		t.Fatalf("run = %+v", state)
	}
	if content := publicationGit(t, repository, "show", state.Branch+":docs/product/operating-rules.md"); !strings.Contains(content, "by: product-manager") {
		t.Fatalf("the branch does not carry her approval:\n%s", content)
	}
}

// A creation that says nothing about intent, or says it is fundamental, is new
// product intent and the operator's, whatever approvals.goals says.
func TestARulesDocumentNotMarkedConsistentWaitsForTheOperator(t *testing.T) {
	t.Parallel()

	for _, intent := range []artifact.Intent{"", artifact.IntentFundamental} {
		t.Run(string(intent), func(t *testing.T) {
			_, _, provider, pipeline, runs := automaticFixture(t)
			pipeline.Config.Approvals.Goals = domain.ApprovalAutomatic
			provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
				return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: submittedRules(intent)}, nil
			}
			options := rulesConversation(t, pipeline, provider)
			options.DocumentPolicy.Goals, options.DocumentPolicy.Brief = domain.ApprovalAutomatic, domain.ApprovalAutomatic
			session, err := chat.Open(options)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := session.Send(context.Background(), "Record the operating rules."); err != nil {
				t.Fatal(err)
			}
			if len(session.Writes()) != 1 {
				t.Fatalf("the rules were not put to the operator: %+v", session.Writes())
			}
			if records, err := runs.Recorded(); err != nil || len(records) != 0 {
				t.Fatalf("runs = %v, %v", records, err)
			}
		})
	}
}

// A goals document is the operator's to approve however the Lead Product
// Manager marks it: every goal it states is new. Created marked consistent, it
// waits for him under an automatic approvals.goals, no run is opened for it, and
// she is told why so she can tell him it is his to decide.
func TestAGoalsDocumentCreatedConsistentWaitsForTheOperator(t *testing.T) {
	t.Parallel()

	_, _, provider, pipeline, runs := automaticFixture(t)
	pipeline.Config.Approvals.Goals = domain.ApprovalAutomatic
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: fmt.Sprintf("Recorded.\n%s\n{\"documents\":[{\"action\":\"create\",\"id\":\"v2-goals\",\"kind\":\"goals\",\"title\":\"V2 goals\",\"directory\":\"docs/product\",\"body\":%q,\"reason\":\"yoyodyne-ifd.500 - the goals the operator described\",\"intent\":\"consistent\"}]}\n```",
			artifact.WriteFence, "# V2 goals\n\n## Goals\n\n- Ship on Fridays.")}, nil
	}
	options, store := publicationConversation(t, pipeline, provider)
	options.Role, options.Agent = domain.RoleProductManager, "product-manager"
	options.DocumentPolicy = artifact.Policy{Brief: domain.ApprovalAutomatic, Goals: domain.ApprovalAutomatic, Designs: domain.ApprovalAutomatic, SpecificationsHome: pipeline.Config.Product.Specifications}
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Write the v2 goals."); err != nil {
		t.Fatal(err)
	}
	if len(session.Writes()) != 1 {
		t.Fatalf("the goals were not put to the operator: %+v", session.Writes())
	}
	if records, err := runs.Recorded(); err != nil || len(records) != 0 {
		t.Fatalf("runs = %v, %v", records, err)
	}
	saved, err := store.Load(runstate.ConversationIdentity{Agent: "product-manager", Role: domain.RoleProductManager})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"(v2-goals) is marked consistent with intent and waits for the operator's approval all the same", "it creates a goals document"} {
		if !strings.Contains(saved.PendingTrackerResults, want) {
			t.Errorf("the Lead Product Manager was told %q, want it to say %q", saved.PendingTrackerResults, want)
		}
	}
}

// The reviewer is told to test the mark only where the mark is why the operator
// was not asked: a design is not product intent, and a revision the operator
// approved himself, or one not marked consistent, is his already.
func TestTheReviewerTestsTheConsistentMarkOnlyWhereItStandsInForTheOperator(t *testing.T) {
	t.Parallel()

	marked := artifact.Artifact{Kind: artifact.KindGoals, Revisions: []artifact.Revision{{Action: artifact.ActionAmended, Intent: artifact.IntentConsistent}}}
	approval := func(by artifact.Approver) []artifact.Approval {
		return []artifact.Approval{{Revision: 0, By: by}}
	}
	for name, test := range map[string]struct {
		candidate artifact.ConfirmedDocument
		told      bool
	}{
		"goals approved as hers":      {artifact.ConfirmedDocument{Artifact: withApprovals(marked, approval(artifact.ApproverProductManager))}, true},
		"goals the operator approved": {artifact.ConfirmedDocument{Artifact: withApprovals(marked, approval(artifact.ApproverOperator))}, false},
		"goals marked fundamental":    {artifact.ConfirmedDocument{Artifact: artifact.Artifact{Kind: artifact.KindGoals, Revisions: []artifact.Revision{{Action: artifact.ActionAmended, Intent: artifact.IntentFundamental}}}}, false},
		"a design":                    {artifact.ConfirmedDocument{Artifact: artifact.Artifact{Kind: artifact.KindDesign, Revisions: marked.Revisions}}, false},
	} {
		if told := consistentMarkReview(test.candidate) != ""; told != test.told {
			t.Errorf("%s: told = %v, want %v", name, told, test.told)
		}
	}
}

// The reviewer of a revision let through epic mode for its child links is told
// why it was and what to refuse, and the reviewer of any other is told nothing.
func TestTheReviewerIsToldARevisionWasLetThroughForItsChildLinks(t *testing.T) {
	t.Parallel()
	document := runstate.DocumentPublication{Candidate: artifact.ConfirmedDocument{Artifact: artifact.Artifact{ID: "queue", Kind: artifact.KindDesign, Path: "docs/designs/queue.md"}}}
	if said := documentItem(document, 0).Description; strings.Contains(said, "let through") {
		t.Fatalf("an ordinary revision's reviewer is told %q", said)
	}
	document.ForChildLinks = []string{"retry", "expiry"}
	said := documentItem(document, 0).Description
	for _, want := range []string{"let through because all it does is add links", "retry, expiry", "Where it adds, changes or removes anything else, refuse it"} {
		if !strings.Contains(said, want) {
			t.Errorf("the reviewer is told %q, want it to say %q", said, want)
		}
	}
}

func withApprovals(recorded artifact.Artifact, approvals []artifact.Approval) artifact.Artifact {
	recorded.Approvals = approvals
	return recorded
}

// approvedMilestoneGoals is a goals document the operator approved as it
// stands, written the way the milestone goals were before the Lead Product
// Manager took the blank line out from above each Supports line.
const approvedMilestoneGoals = `---
id: milestone-goals
kind: goals
title: Milestone goals
status: active
revisions:
    - action: created
      by: product-manager
      at: 2026-10-25T15:16:34Z
      reason: 'yoyodyne-ifd.437.59: a new goals document, so it waits for the operator'
approvals:
    - revision: 0
      by: operator
      at: 2026-10-25T15:16:34Z
      reason: approved by the operator in conversation
---
# Milestone goals

## Goals

- [owner-attention-measure] Yoyodyne is measured by useful software delivered per hour of the owner's attention.

  *Supports: the human's attention goes only where it is needed.*

- [internal-week-bar] Yoyodyne runs one week on its own repository with no slot idle.

  *Supports: the human's attention goes only where it is needed.*

## What is tracked

- the owner's intervention time.
`

// The milestone goals' blank-line fix: a revision of an approved goals
// document, marked consistent with intent and opening its reason with the work
// item that directed it, whose identifier holds no digit, that changes only how
// the Supports lines sit and adds or removes no goal. It is approved as the Lead
// Product Manager's and lands through a reviewed run, whether she writes the
// document whole or only its Goals section, and the operator is not asked.
func TestAConsistentGoalsRevisionDirectedByADigitFreeItemIsNotPutToTheOperator(t *testing.T) {
	t.Parallel()

	whole := strings.SplitN(approvedMilestoneGoals, "---\n", 3)[2]
	whole = strings.ReplaceAll(whole, ".\n\n  *Supports", ".\n  *Supports")
	section := whole[strings.Index(whole, "## Goals\n")+len("## Goals\n") : strings.Index(whole, "## What is tracked")]
	for name, write := range map[string]string{
		"whole":      fmt.Sprintf(`"body":%q`, whole),
		"by section": fmt.Sprintf(`"section":"Goals","body":%q`, section),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repository, _, provider, pipeline, runs := automaticFixture(t)
			pipeline.Config.Approvals.Goals = domain.ApprovalHuman
			if err := os.MkdirAll(filepath.Join(repository, "docs", "product"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repository, "docs", "product", "milestone-goals.md"), []byte(approvedMilestoneGoals), 0o600); err != nil {
				t.Fatal(err)
			}
			publicationGit(t, repository, "add", ".")
			publicationGit(t, repository, "commit", "-m", "approved milestone goals")
			original := provider.Respond
			provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
				if request.Role == domain.RoleProductManager {
					return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: fmt.Sprintf("Recorded.\n%s\n{\"documents\":[{\"action\":\"revise\",\"id\":\"milestone-goals\",%s,\"reason\":\"yoyodyne-utbi: removes the blank line above each goal's Supports line; no goal is added or removed\",\"intent\":\"consistent\",\"outcomes\":[{\"passage\":\"goals/1\",\"outcome\":\"wording-only\"},{\"passage\":\"goals/2\",\"outcome\":\"wording-only\"}]}]}\n```",
						artifact.WriteFence, write)}, nil
				}
				return original(request)
			}
			session, err := chat.Open(rulesConversation(t, pipeline, provider))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := session.Send(context.Background(), "Take the blank lines out of the milestone goals."); err != nil {
				t.Fatal(err)
			}
			if len(session.Writes()) != 0 {
				t.Fatalf("the revision was put to the operator: %+v", session.Writes())
			}
			recorded, err := runs.Recorded()
			if err != nil || len(recorded) != 1 {
				t.Fatalf("runs = %+v, %v", recorded, err)
			}
			if state := recorded[0]; state.Status != runstate.StatusSucceeded || state.Document == nil || state.ReviewSessionID == "" || state.Integration == nil {
				t.Fatalf("run = %+v", state)
			}
			content := publicationGit(t, repository, "show", "main:docs/product/milestone-goals.md")
			if !strings.Contains(content, "reason: yoyodyne-utbi - approved by the Lead Product Manager") || !strings.Contains(content, ".\n  *Supports: the human's") {
				t.Fatalf("the landed goals do not carry the revision and her approval:\n%s", content)
			}
			set, err := artifact.StoreFor(repository, pipeline.Config.Product).Load()
			if err != nil {
				t.Fatal(err)
			}
			if goals, found := set.Find("milestone-goals"); !found || goals.ApprovalState() != artifact.ApprovalApproved || goals.Base == nil || goals.Base.Approved == nil || goals.Base.Approved.By != artifact.ApproverProductManager || goals.Base.Approved.Revision != goals.RevisionNumber() {
				t.Fatalf("goals = %+v, found %v, problems %v", goals, found, set.Problems)
			}
		})
	}
}

// A document marked consistent whose reason names no work item is handed back
// to the Lead Product Manager in the reply that wrote it, and does not wait for
// the operator: the gap is in her own record and is hers to put right, so she
// is told what it lacks and not told to take it to him.
func TestAConsistentMarkShortOfADirectingItemIsNotSentToTheOperator(t *testing.T) {
	t.Parallel()

	_, _, provider, pipeline, runs := automaticFixture(t)
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: fmt.Sprintf("Recorded.\n%s\n{\"documents\":[{\"action\":\"create\",\"id\":\"operating-rules\",\"kind\":\"rules\",\"title\":\"Operating rules\",\"directory\":\"docs/product\",\"body\":%q,\"reason\":\"the standing rules the operator already gave\",\"intent\":\"consistent\"}]}\n```",
			artifact.WriteFence, "# Operating rules\n\n## Rules\n\n- A work item's notes are append-only.")}, nil
	}
	options, store := publicationConversation(t, pipeline, provider)
	options.Role, options.Agent = domain.RoleProductManager, "product-manager"
	options.DocumentPolicy = artifact.Policy{Brief: domain.ApprovalHuman, Goals: domain.ApprovalHuman, Designs: domain.ApprovalAutomatic, SpecificationsHome: pipeline.Config.Product.Specifications}
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Record the operating rules."); err != nil {
		t.Fatal(err)
	}
	if len(session.Writes()) != 0 {
		t.Fatalf("a revision handed back to its writer waits for the operator: %+v", session.Writes())
	}
	if records, err := runs.Recorded(); err != nil || len(records) != 0 {
		t.Fatalf("runs = %v, %v", records, err)
	}
	if len(provider.Requests) < 2 || !strings.Contains(provider.Requests[1].Prompt, "must open with the identifier of the work item that directed it") {
		t.Fatalf("the Lead Product Manager was not told in the same reply what her record lacks: %d turns", len(provider.Requests))
	}
	saved, err := store.Load(runstate.ConversationIdentity{Agent: "product-manager", Role: domain.RoleProductManager})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(saved.PendingTrackerResults, "Tell the operator") || strings.Contains(saved.PendingTrackerResults, "all the same") {
		t.Fatalf("the Lead Product Manager was told to take her own gap to the operator: %q", saved.PendingTrackerResults)
	}
}

// approvedRules is an operating-rules document every revision so far was
// approved as the Lead Product Manager's.
const approvedRules = `---
id: operating-rules
kind: rules
title: Operating rules
status: active
revisions:
    - action: created
      by: product-manager
      at: 2026-09-29T00:00:00Z
      reason: 'yoyodyne-ifd.433.17: the standing rules the operator gave'
      intent: consistent
approvals:
    - revision: 0
      by: product-manager
      at: 2026-09-29T00:00:00Z
      reason: yoyodyne-ifd.433.17 - approved by the Lead Product Manager, who recorded this creation as consistent with intent
---
# Operating rules

## Rules

- A work item's notes are append-only.
`

// The operating-rules revisions held for the operator: a revision the Lead
// Product Manager marks consistent, naming the item that directed it, written
// while an earlier copy of the same document is still being published. The
// harness holds it back until that copy is settled, and that wait is nobody's
// decision, so it is not put to the operator while it lasts, however long the
// copy ahead takes. Once the copy ahead is handed back, the revision is
// approved as hers and lands through one reviewed run.
func TestAConsistentRulesRevisionHeldBehindAnEarlierCopyIsNotPutToTheOperator(t *testing.T) {
	t.Parallel()

	repository, _, provider, pipeline, store := documentPipeline(t)
	pipeline.Config.Execution.DocumentLandings = 2
	pipeline.Config.Approvals.Goals = domain.ApprovalHuman
	if err := os.MkdirAll(filepath.Join(repository, "docs", "product"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "docs", "product", "operating-rules.md"), []byte(approvedRules), 0o600); err != nil {
		t.Fatal(err)
	}
	publicationGit(t, repository, "add", ".")
	publicationGit(t, repository, "commit", "-m", "approved operating rules")
	policy := artifact.Policy{Brief: domain.ApprovalHuman, Goals: domain.ApprovalHuman, Designs: domain.ApprovalAutomatic, SpecificationsHome: pipeline.Config.Product.Specifications}

	// An earlier revision, from another conversation, passed and waits in the
	// merge queue.
	candidate, approved, err := artifact.StoreFor(repository, pipeline.Config.Product).PrepareConfirmation(domain.RoleProductManager, artifact.Write{Action: artifact.WriteRevise, ID: "operating-rules", Body: "# Operating rules\n\n## Rules\n\n- A work item's notes are append-only.\n- A bug is priority 0 only if it degrades usability.", Reason: "yoyodyne-q2l: records the operator's rule for priority 0 bugs", Intent: artifact.IntentConsistent,
		Outcomes: []artifact.PassageOutcome{{Passage: "rules/2", Outcome: artifact.OutcomeDeclined, Names: "bugs are ranked so already"}}}, policy, "", time.Now())
	if err != nil || !approved || !candidate.ProductManagerApproved() {
		t.Fatalf("the earlier revision: %v, %v", approved, err)
	}
	earlier := runstate.DocumentPublication{ConversationID: "chat-earlier", WriteID: "document-5632.1", Turn: 5632, Owner: domain.RoleProductManager, AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus", Candidate: candidate}
	now := newScheduleHarness().now
	admitted := now.Add(time.Minute)
	state := runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: earlier.RunID(), ProductID: pipeline.Config.Product.ID, RepositoryID: string(pipeline.Config.Product.RepositoryID), WorkItemID: earlier.RunID(), WorkItemTitle: "Publishing Operating rules", Backend: domain.BackendClaudeCode, Status: runstate.StatusSucceeded, Phase: runstate.PhaseCleaningUp, Document: &earlier, StartedAt: now, UpdatedAt: admitted, CompletedAt: &admitted,
		MergeQueue:  &runstate.MergeQueueAdmissionRecord{EntryID: earlierEntry, Order: 1, Repository: "yoyodyne", TargetBranch: "main", Mode: runstate.MergeQueueHarness, ApprovedHead: strings.Repeat("a", 40), AdmittedAt: admitted},
		PullRequest: &runstate.PullRequest{Remote: "origin", Branch: "yoyodyne/earlier", Number: 2158, URL: "https://example.invalid/pull/2158", HeadCommit: strings.Repeat("a", 40)}}
	pending := state
	pending.Status, pending.Phase, pending.CompletedAt, pending.MergeQueue, pending.PullRequest, pending.UpdatedAt = runstate.StatusPending, "", nil, nil, nil, now
	lease, err := store.ReserveDocumentLanding(context.Background(), pending, pipeline.Config.Execution.DocumentLandingLimit())
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}

	original := provider.Respond
	wrote := false
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleProductManager && wrote {
			return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: "Noted."}, nil
		}
		if request.Role == domain.RoleProductManager {
			wrote = true
			return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: fmt.Sprintf("Recorded.\n%s\n{\"documents\":[{\"action\":\"revise\",\"id\":\"operating-rules\",\"body\":%q,\"reason\":\"yoyodyne-ifd.434.53: records the operator's slot direction; no goal changes\",\"intent\":\"consistent\",\"outcomes\":[{\"passage\":\"rules/2\",\"outcome\":\"declined\",\"names\":\"the seat is dedicated already\"}],\"impact\":{\"passages\":[{\"passage\":\"rules/2\"}]}}]}\n```",
				artifact.WriteFence, "# Operating rules\n\n## Rules\n\n- A work item's notes are append-only.\n- One developer seat is dedicated to reliability work.")}, nil
		}
		return original(request)
	}
	options, conversations := publicationConversation(t, pipeline, provider)
	options.Role, options.Agent, options.DocumentPolicy = domain.RoleProductManager, "product-manager", policy
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Record the slot direction."); err != nil {
		t.Fatal(err)
	}
	if writes := session.Writes(); len(writes) != 0 {
		t.Fatalf("the revision was put to the operator while it waited behind the earlier copy: %+v", writes)
	}
	identity := runstate.ConversationIdentity{Agent: "product-manager", Role: domain.RoleProductManager}
	heldBack(t, conversations, identity, "document-5632.1")
	saved, err := conversations.Load(identity)
	if err != nil {
		t.Fatal(err)
	}
	if kind := saved.PendingWrites[0].DocumentKind; kind != string(artifact.KindRules) {
		t.Fatalf("recorded kind = %q, want the kind of the document the revision changes", kind)
	}
	if runs := rulesRunsOf(t, store, state.RunID); len(runs) != 0 {
		t.Fatalf("runs = %+v, want none while the earlier copy waits", runs)
	}

	if _, err := store.Update(context.Background(), state.RunID, runstate.MergeQueueEntryLost{Blocker: "the merge queue handed the earlier copy back", Failure: "its group check failed", At: admitted.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Carry on."); err != nil {
		t.Fatal(err)
	}
	if writes := session.Writes(); len(writes) != 0 {
		t.Fatalf("the revision was put to the operator once the earlier copy was settled: %+v", writes)
	}
	landed := rulesRunsOf(t, store, state.RunID)
	if len(landed) != 1 || landed[0].Status != runstate.StatusSucceeded || landed[0].Integration == nil {
		t.Fatalf("runs = %+v, want the revision landed through one reviewed run", landed)
	}
	content := publicationGit(t, repository, "show", "main:docs/product/operating-rules.md")
	if !strings.Contains(content, "reason: yoyodyne-ifd.434.53 - approved by the Lead Product Manager") || strings.Contains(content, "by: operator") || !strings.Contains(content, "dedicated to reliability work") {
		t.Fatalf("the landed rules do not carry the revision and her approval:\n%s", content)
	}
}

// rulesRunsOf is every run recorded for the operating rules except skip.
func rulesRunsOf(t *testing.T, store *runstate.Store, skip string) []runstate.State {
	t.Helper()
	recorded, err := store.Recorded()
	if err != nil {
		t.Fatal(err)
	}
	var runs []runstate.State
	for _, each := range recorded {
		if each.Document != nil && each.Document.Candidate.Artifact.ID == "operating-rules" && each.RunID != skip {
			runs = append(runs, each)
		}
	}
	return runs
}
