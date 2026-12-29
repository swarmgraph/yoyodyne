package chat

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/documentcheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/terms"
)

// documentReply is a turn that writes one document, in the shape the contract
// states. It is built here rather than pasted per test so a change to the block
// is a change in one place, exactly as it is for the role reading the contract.
func documentReply(action, id, kind, directory, body string) string {
	block := `{"documents":[{"action":"` + action + `","id":"` + id + `"`
	if kind != "" {
		block += `,"kind":"` + kind + `"`
		block += `,"title":"What v2 is for"`
	}
	if directory != "" {
		block += `,"directory":"` + directory + `"`
	}
	block += `,"body":"` + body + `","reason":"drafted with the operator"}]}`
	return "Here is the document.\n\n" + artifact.WriteFence + "\n" + block + "\n```\n"
}

// withOutcome is a documentReply whose document says the passage named changed
// in wording only.
func withOutcome(reply, passage string) string {
	return strings.Replace(reply, `"reason":`, `"outcomes":[{"passage":"`+passage+`","outcome":"wording-only"}],"reason":`, 1)
}

// documentOptions is a conversation with an artifact store behind it, over a
// repository that has the homes a generated project has.
func documentOptions(t *testing.T, provider Backend) (Options, string) {
	t.Helper()

	options := testOptions(t, provider)
	repository := t.TempDir()
	options.Repository = repository
	// The store a generated project gets, assembled the one way production
	// assembles it, so a test can never be reading a filing no project has.
	options.Documents = artifact.StoreFor(repository, config.Product{
		Specifications: config.DefaultSpecifications,
		Designs:        config.DefaultDesigns,
		Decisions:      config.DefaultDecisions,
		Invariants:     config.DefaultInvariants,
	})
	return options, repository
}

func TestADocumentIsRecordedAndNothingIsWrittenUntilTheOperatorApproves(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, repository := documentOptions(t, provider)
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Writes) != 1 || reply.DocumentsWritten != 1 {
		t.Fatalf("reply carried %d documents and counted %d recorded, want 1 of each", len(reply.Writes), reply.DocumentsWritten)
	}
	if strings.Contains(reply.Text, "documents") {
		t.Fatalf("the block was left in the prose: %q", reply.Text)
	}
	// The document is waiting on the operator and the repository is untouched.
	// That is the whole of what a reply carrying a document has changed.
	if _, err := os.Stat(filepath.Join(repository, "docs", "product", "v2-goals.md")); !os.IsNotExist(err) {
		t.Fatalf("a document was written before the operator approved it: %v", err)
	}

	written := reply.Writes[0]
	outcome, err := session.ApproveWrite(written.ID)
	if err != nil {
		t.Fatalf("ApproveWrite() error = %v", err)
	}
	if outcome.Path != "docs/product/v2-goals.md" || !outcome.Approval {
		t.Fatalf("outcome = %#v", outcome)
	}
	if waiting := session.Writes(); len(waiting) != 0 {
		t.Fatalf("a written document is still waiting: %#v", waiting)
	}
	// The write stops at the working tree, and the operator is told so as it
	// lands — in the words `yoyo artifact approve` uses, naming the checkout —
	// rather than meeting it later as a run that refuses to start.
	checkout := options.Documents.(artifact.Store).RepositoryRoot
	if want := artifact.PendingCommit(checkout, "docs/product/v2-goals.md"); outcome.PendingCommit != want ||
		!strings.Contains(outcome.Render(), want) {
		t.Fatalf("outcome says %q and renders %q, want it to say %q", outcome.PendingCommit, outcome.Render(), want)
	}

	// What landed is a document the store itself reads back: the frontmatter the
	// harness generated, the revision recorded under the role that wrote it, and
	// the operator's approval against that revision. None of it was transcribed.
	set, err := options.Documents.(artifact.Store).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	recorded, found := set.Find("v2-goals")
	if !found {
		t.Fatalf("the written document is not in the set: %#v", set)
	}
	if recorded.Kind != artifact.KindGoals || recorded.Title != "What v2 is for" {
		t.Fatalf("recorded document = %#v", recorded)
	}
	if changed, _ := recorded.ChangedRevision(); recorded.RevisionNumber() != 0 || changed.By != domain.RoleProductManager {
		t.Fatalf("recorded = %#v", recorded)
	}
	if recorded.ApprovalState() != artifact.ApprovalApproved {
		t.Fatalf("approval state = %q", recorded.ApprovalState())
	}
	approval, _ := recorded.LatestApproval()
	if approval.By != artifact.ApproverOperator || !strings.Contains(approval.Reason, session.Evidence().ConversationID) {
		t.Fatalf("recorded approval = %#v", approval)
	}
	// The product manager is told what the operator did with its document, the
	// same way it is told about an approved proposal.
	if !strings.Contains(strings.Join(session.notices, "\n"), "docs/product/v2-goals.md") {
		t.Fatalf("the role was not told the document was written: %v", session.notices)
	}
}

func TestADeclinedDocumentWritesNothingAndKeepsTheReason(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, repository := documentOptions(t, provider)
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if err := session.DeclineWrite(reply.Writes[0].ID, "the second goal is not what I meant"); err != nil {
		t.Fatalf("DeclineWrite() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(repository, "docs")); !os.IsNotExist(err) {
		t.Fatalf("a declined document reached the repository: %v", err)
	}
	if waiting := session.Writes(); len(waiting) != 0 {
		t.Fatalf("a declined document is still waiting: %#v", waiting)
	}
	// A decision is made once. Approving what was declined would be a second
	// answer quietly replacing the one somebody already acted on.
	if _, err := session.ApproveWrite(reply.Writes[0].ID); err == nil {
		t.Fatal("ApproveWrite() wrote a document that was already declined")
	}
}

func TestADocumentTheRoleMayNotWriteIsRefusedBeforeAnythingIsRecorded(t *testing.T) {
	t.Parallel()

	// The architect owns designs; the goals are the product manager's, and the
	// refusal is the ownership table rather than anything about this reply.
	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}, {SessionID: "session-1", FinalText: "I will leave the goals to their owner."}}}
	options, repository := documentOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil || len(reply.DocumentRefusals) != 1 || !strings.Contains(reply.DocumentRefusals[0], "owns") {
		t.Fatalf("Send() = %#v, %v, want an ownership refusal returned to the role", reply, err)
	}
	if len(reply.Writes) != 0 || len(session.Writes()) != 0 {
		t.Fatalf("a refused document was recorded: %#v", session.Writes())
	}
	if _, err := os.Stat(filepath.Join(repository, "docs")); !os.IsNotExist(err) {
		t.Fatalf("a refused document reached the repository: %v", err)
	}
	// The answer is still the operator's to read: the provider answered, and the
	// turn was paid for whichever way the block went.
	if !strings.Contains(reply.Text, "Here is the document.") {
		t.Fatalf("the reply was lost with the refusal: %q", reply.Text)
	}
}

func TestADocumentFiledOutsideTheArtifactHomesIsRefusedAtTheActionLayer(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "internal/chat", "# Goals"),
	}, {SessionID: "session-1", FinalText: "Understood."}}}
	options, repository := documentOptions(t, provider)
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil || len(reply.DocumentRefusals) != 1 {
		t.Fatalf("Send() = %#v, %v, want a returned refusal", reply, err)
	}
	if len(reply.Writes) != 0 || len(session.Writes()) != 0 {
		t.Fatalf("a document filed outside the homes was recorded: %#v", session.Writes())
	}
	if _, err := os.Stat(filepath.Join(repository, "internal")); !os.IsNotExist(err) {
		t.Fatalf("a refused document reached the repository: %v", err)
	}
}

// Inside an artifact home is not enough either, and this is the case the write
// contract used to steer a role into: the architect filing a design under the
// product manager's home, which loads and validates and is in the wrong role's
// directory.
func TestADocumentFiledInAnotherKindsHomeIsRefusedAtTheActionLayer(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v1-design", "design", config.DefaultSpecifications, "# Design"),
	}, {SessionID: "session-1", FinalText: "Understood."}}}
	options, repository := documentOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Write the design up.")
	if err != nil || len(reply.DocumentRefusals) != 1 {
		t.Fatalf("Send() = %#v, %v, want a returned refusal", reply, err)
	}
	if !strings.Contains(reply.DocumentRefusals[0], config.DefaultDesigns) {
		t.Fatalf("the refusal does not name where a design is filed: %v", err)
	}
	if len(reply.Writes) != 0 || len(session.Writes()) != 0 {
		t.Fatalf("a misfiled document was recorded: %#v", session.Writes())
	}
	if _, err := os.Stat(filepath.Join(repository, "docs")); !os.IsNotExist(err) {
		t.Fatalf("a refused document reached the repository: %v", err)
	}

	// And the contract this role is sent tells it the directory that is accepted,
	// rather than the first home the project happens to configure.
	contract := SystemPrompt(domain.RoleArchitect, testAdmission, session.artifactFiling(), "")
	if !strings.Contains(contract, `"directory":"`+config.DefaultDesigns+`"`) {
		t.Fatalf("the architect's contract does not file a design in %s", config.DefaultDesigns)
	}
	if strings.Contains(contract, `"directory":"`+config.DefaultSpecifications+`"`) {
		t.Fatalf("the architect's contract steers a document into the product manager's home")
	}
}

// A revision names an id rather than a kind, so the role's authority over it can
// only be settled by reading the document. It is settled before the operator is
// asked: an ownership refusal is permanent, and a document parked on one would
// hold a pending slot until somebody declined it.
func TestARevisionOfAnotherRolesDocumentIsRefusedBeforeTheOperatorIsAsked(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("revise", "v1-design", "", "", "# Design\\n\\nRevised."),
	}, {SessionID: "session-1", FinalText: "Understood."}}}
	options, repository := documentOptions(t, provider)
	store := options.Documents.(artifact.Store)
	design := artifact.Write{
		Action: artifact.WriteCreate, ID: "v1-design", Kind: artifact.KindDesign, Title: "How it is built",
		Directory: "docs/designs", Body: "# Design", Reason: "recorded with the operator",
	}
	if _, err := store.Create(domain.RoleArchitect, design.Draft(), fixedClock{}.Now()); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	before, err := os.ReadFile(filepath.Join(repository, "docs", "designs", "v1-design.md"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	// The product manager owns the goals, not the designs.
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Narrow the second design decision.")
	if err != nil || len(reply.DocumentRefusals) != 1 {
		t.Fatalf("Send() = %#v, %v, want a returned refusal", reply, err)
	}
	if len(reply.Writes) != 0 || len(session.Writes()) != 0 {
		t.Fatalf("a revision of another role's document was recorded: %#v", session.Writes())
	}
	after, err := os.ReadFile(filepath.Join(repository, "docs", "designs", "v1-design.md"))
	if err != nil || string(after) != string(before) {
		t.Fatalf("the design changed under a refused revision: %v", err)
	}
}

// The same refusal reached at the write rather than at the action layer — which
// is what a document that changed hands between the two would produce — decides
// the document rather than leaving it waiting on an approval that can never
// succeed.
func TestAWriteTheStoreRefusesOnOwnershipIsDecidedRatherThanLeftWaiting(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, _ := documentOptions(t, provider)
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	// The document was recorded under a role that owns it, and the store is then
	// asked under one that does not.
	session.state.Role = domain.RoleArchitect

	outcome, err := session.ApproveWrite(reply.Writes[0].ID)
	if err == nil {
		t.Fatal("ApproveWrite() wrote a document the store had no authority for")
	}
	if outcome.Undecided {
		t.Fatalf("a permanent refusal left the document waiting: %#v", outcome)
	}
	if waiting := session.Writes(); len(waiting) != 0 {
		t.Fatalf("a refused document still holds a pending slot: %#v", waiting)
	}
	if rendered := outcome.Render(); !strings.Contains(rendered, "refused") ||
		!strings.Contains(rendered, "not waiting on you") {
		t.Fatalf("the operator is told to try again: %q", rendered)
	}
}

func TestAConversationWithNoArtifactStoreOffersNoWriteAndRefusesOne(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}, {SessionID: "session-1", FinalText: "Understood."}}}
	session := openTestSession(t, testOptions(t, provider))

	// The role is not told about a mechanism nothing behind this conversation
	// could carry out, which is the same rule the tracker clause follows.
	if strings.Contains(SystemPrompt(domain.RoleProductManager, testAdmission, nil, ""), artifact.WriteFence) {
		t.Fatal("a conversation with no artifact store offered the write contract")
	}
	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil || len(reply.DocumentRefusals) != 1 {
		t.Fatalf("Send() = %#v, %v, want a returned refusal", reply, err)
	}
}

func TestADocumentSurvivesTheProcessThatWroteIt(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-9", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, repository := documentOptions(t, provider)
	options.Store = newTestStore(t, root)
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	writeID := reply.Writes[0].ID

	// A second process sees only what was written down. This is the case the
	// mechanism exists for: a document written by one `--message` invocation is
	// approved by another, and a document that did not survive would have to be
	// typed out again by whoever approved it.
	resumedOptions, _ := documentOptions(t, &fakeBackend{})
	resumedOptions.Store = newTestStore(t, root)
	resumedOptions.Repository = repository
	resumedOptions.Documents = options.Documents
	resumed := openTestSession(t, resumedOptions)
	waiting := resumed.Writes()
	if len(waiting) != 1 || waiting[0].ID != writeID {
		t.Fatalf("the document did not survive the process: %#v", waiting)
	}
	if !strings.Contains(waiting[0].Write.Body, "Ship the thing.") {
		t.Fatalf("the document came back without its prose: %#v", waiting[0].Write)
	}

	// And the operator's approval, sent as its own message, decides that document
	// rather than being said to the agent as speech.
	outcomes, decided, err := resumed.DecideWrites("approve " + writeID)
	if !decided || err != nil {
		t.Fatalf("DecideWrites() = %v, %v", decided, err)
	}
	if len(outcomes) != 1 || !outcomes[0].Approved || outcomes[0].Path == "" {
		t.Fatalf("outcomes = %#v", outcomes)
	}
	if _, err := os.Stat(filepath.Join(repository, "docs", "product", "v2-goals.md")); err != nil {
		t.Fatalf("the approved document is not in the repository: %v", err)
	}
	// Nothing is left listed as waiting once it has been written, in this process
	// or in the record a later one reads.
	recorded, err := newTestStore(t, root).Load(runstate.ConversationIdentity{
		Agent: string(domain.RoleProductManager), Role: domain.RoleProductManager,
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(recorded.PendingWrites) != 0 {
		t.Fatalf("a written document is still recorded as waiting: %#v", recorded.PendingWrites)
	}
}

func TestAMessageDecidesADocumentOnlyWhenItNamesOne(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, _ := documentOptions(t, provider)
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	// A message is not an answer to a question that was just asked: it may be
	// hours later, and reading loose prose as an approval would file a document
	// nobody meant to approve.
	for _, spoken := range []string{"yes", "y", "that reads well, thank you", "no, not yet"} {
		if _, decided, _ := session.DecideWrites(spoken); decided {
			t.Fatalf("%q was read as a decision about a document", spoken)
		}
	}
	// An answer naming a document the conversation no longer holds is refused out
	// loud rather than spent on a turn with the agent.
	if _, decided, err := session.DecideWrites("approve document-99.1"); !decided || err == nil {
		t.Fatalf("an approval naming nothing was passed on as speech: %v, %v", decided, err)
	}
	outcomes, decided, err := session.DecideWrites("decline " + reply.Writes[0].ID + " the second goal is not what I meant")
	if !decided || err != nil {
		t.Fatalf("DecideWrites() = %v, %v", decided, err)
	}
	if len(outcomes) != 1 || outcomes[0].Approved || !strings.Contains(outcomes[0].Reason, "not what I meant") {
		t.Fatalf("outcomes = %#v", outcomes)
	}
}

func TestADocumentTheHarnessAcceptsIsOneItCanAlsoRecord(t *testing.T) {
	t.Parallel()

	// The two bounds are declared in different packages — one is what a reply may
	// carry, the other is what the conversation's state file may hold — and a
	// document taken from a reply that could not then be written down would be
	// one the operator was shown and no later process could name.
	if artifact.MaxWriteBodyBytes != runstate.MaxPendingWriteBytes {
		t.Fatalf("a reply may carry %d bytes of document and the record holds %d",
			artifact.MaxWriteBodyBytes, runstate.MaxPendingWriteBytes)
	}
	if artifact.MaxWritesPerReply > runstate.MaxPendingWrites {
		t.Fatalf("a reply may carry %d documents and the record holds %d",
			artifact.MaxWritesPerReply, runstate.MaxPendingWrites)
	}
}

func TestTheOperatorIsShownTheDocumentAndItIsWrittenOnTheirYes(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, repository := documentOptions(t, provider)
	session := openTestSession(t, options)

	var out strings.Builder
	if err := session.Converse(context.Background(),
		testConsole(strings.NewReader("write the goals up\ny\n/exit\n"), &out)); err != nil {
		t.Fatalf("Converse() error = %v", err)
	}
	transcript := out.String()
	// The document itself is on the screen before the question, because a
	// document approved unread is the transcription problem with an extra step.
	for _, required := range []string{
		"Ship the thing.",
		"create v2-goals (goals) in docs/product (1 of 1)?",
		"records your approval in it",
		"docs/product/v2-goals.md",
	} {
		if !strings.Contains(transcript, required) {
			t.Fatalf("the transcript does not say %q:\n%s", required, transcript)
		}
	}
	if _, err := os.Stat(filepath.Join(repository, "docs", "product", "v2-goals.md")); err != nil {
		t.Fatalf("the approved document is not in the repository: %v", err)
	}
}

func TestAnAnswerNobodyCanBeSureOfLeavesTheDocumentWaiting(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, repository := documentOptions(t, provider)
	session := openTestSession(t, options)

	var out strings.Builder
	// An answer the harness does not recognise decides nothing: the document is
	// neither written nor declined, and is still waiting on the operator.
	if err := session.Converse(context.Background(),
		testConsole(strings.NewReader("write the goals up\nlet me think about it\n/exit\n"), &out)); err != nil {
		t.Fatalf("Converse() error = %v", err)
	}
	if !strings.Contains(out.String(), `"let me think about it" is not an answer the harness recognises, so document-1.1 is left undecided; nothing was approved or declined.`) {
		t.Fatalf("the transcript does not say the document was left undecided:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(repository, "docs")); !os.IsNotExist(err) {
		t.Fatalf("an unclear answer wrote a document: %v", err)
	}
	if waiting := session.Writes(); len(waiting) != 1 {
		t.Fatalf("documents waiting = %#v, want the document still waiting", waiting)
	}
}

// Asking about a document before deciding it sends the question to the role
// that wrote it and leaves the document undecided; it is put again after the
// answer, and decided then.
func TestAQuestionAboutADocumentGoesToItsWriterBeforeItIsDecided(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5",
			FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing.")},
		{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: "It covers only the next release."},
	}}
	options, repository := documentOptions(t, provider)
	session := openTestSession(t, options)

	var out strings.Builder
	if err := session.Converse(context.Background(),
		testConsole(strings.NewReader("write the goals up\nask does it cover v3?\ny\n/exit\n"), &out)); err != nil {
		t.Fatalf("Converse() error = %v", err)
	}
	if len(provider.requests) != 2 || !strings.Contains(provider.requests[1].Prompt, "A question about document-1.1 (create v2-goals (goals) in docs/product) before I decide it; it is still undecided: does it cover v3?") {
		t.Fatalf("the question did not reach the role as its own turn: %d turns", len(provider.requests))
	}
	transcript := out.String()
	if !strings.Contains(transcript, "document-1.1 stays undecided.") || strings.Count(transcript, "create v2-goals (goals) in docs/product (1 of 1)?") != 2 {
		t.Fatalf("the document was not left undecided and asked again:\n%s", transcript)
	}
	if _, err := os.Stat(filepath.Join(repository, "docs", "product", "v2-goals.md")); err != nil {
		t.Fatalf("the document approved after the answer is not in the repository: %v", err)
	}
}

func TestARevisionReplacesTheDocumentAndRecordsAFurtherApproval(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "s", ResolvedModel: "claude-opus-5",
			FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing.")},
		{SessionID: "s", ResolvedModel: "claude-opus-5",
			FinalText: withOutcome(documentReply("revise", "v2-goals", "", "", "# Goals\\n\\n- Ship the thing twice."), "p0.1")},
	}}
	options, _ := documentOptions(t, provider)
	session := openTestSession(t, options)

	first, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if _, err := session.ApproveWrite(first.Writes[0].ID); err != nil {
		t.Fatalf("ApproveWrite() error = %v", err)
	}
	second, err := session.Send(context.Background(), "Narrow the second goal.")
	if err != nil {
		t.Fatalf("Send() second error = %v", err)
	}
	if _, err := session.ApproveWrite(second.Writes[0].ID); err != nil {
		t.Fatalf("ApproveWrite() second error = %v", err)
	}

	set, err := options.Documents.(artifact.Store).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	recorded, _ := set.Find("v2-goals")
	if changed, _ := recorded.LatestRevision(); recorded.RevisionNumber() != 1 || changed.Action != artifact.ActionAmended {
		t.Fatalf("revisions = %#v", recorded.Revisions)
	}
	// The title the creation gave it is still there: a revision carries the
	// document, and what it does not mention it does not replace with nothing.
	if recorded.Title != "What v2 is for" {
		t.Fatalf("the revision lost the title: %#v", recorded)
	}
	// The header keeps the latest approval, of the revision; the earlier one
	// is in the file's Git history.
	if approval, _ := recorded.LatestApproval(); recorded.ApprovalState() != artifact.ApprovalApproved || approval.Revision != 1 {
		t.Fatalf("approval = %#v", approval)
	}
}

func TestARepeatedDocumentRefusalWaitsDurablyForTheNextTurn(t *testing.T) {
	t.Parallel()
	answer := documentReply("create", "v2-goals", "goals", "internal/chat", "# Goals")
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: answer},
		{SessionID: "session-1", FinalText: answer},
		{SessionID: "session-1", FinalText: "I will correct the directory."},
	}}
	options, _ := documentOptions(t, provider)
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Write the goals.")
	if err != nil || len(reply.DocumentRefusals) != 2 || len(provider.requests) != 2 {
		t.Fatalf("Send() = %#v, %v; requests = %d", reply, err, len(provider.requests))
	}
	state, err := options.Store.Load(runstate.ConversationIdentity{Agent: options.Agent, Role: options.Role})
	if err != nil || !strings.Contains(state.PendingTrackerResults, "Document submission refused") {
		t.Fatalf("durable results = %#v, %v", state, err)
	}
	if _, err := session.Send(context.Background(), "Continue."); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(provider.requests[2].Prompt, "Document submission refused") {
		t.Fatal("the next turn did not receive the repeated refusal")
	}
}

func TestARepeatedDocumentRefusalSurvivesALaterTrackerRound(t *testing.T) {
	t.Parallel()
	answer := documentReply("create", "v2-goals", "goals", "internal/chat", "# Goals")
	read := "\n```yoyodyne-tracker\n" + `{"actions":[{"action":"read","id":"example-1"}]}` + "\n```\n"
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: answer},
		{SessionID: "session-1", FinalText: answer + read},
		{SessionID: "session-1", FinalText: "I read the work item."},
		{SessionID: "session-1", FinalText: "I will correct the directory."},
	}}
	options, _ := documentOptions(t, provider)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{"example-1": {ID: "example-1", Title: "Inspect document recovery", Status: "open"}}}
	options.Tracker = tracker
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Write the goals.")
	if err != nil || len(reply.DocumentRefusals) != 2 || len(provider.requests) != 3 || len(tracker.shown) != 1 {
		t.Fatalf("Send() = %#v, %v; requests = %d; reads = %v", reply, err, len(provider.requests), tracker.shown)
	}
	if !strings.Contains(provider.requests[2].Prompt, "example-1") || strings.Contains(provider.requests[2].Prompt, "Document submission refused") {
		t.Fatalf("tracker continuation = %s", provider.requests[2].Prompt)
	}
	identity := runstate.ConversationIdentity{Agent: options.Agent, Role: options.Role}
	state, err := options.Store.Load(identity)
	if err != nil || !strings.Contains(state.PendingTrackerResults, "Document submission refused") {
		t.Fatalf("durable results = %#v, %v", state, err)
	}
	// A new process must still be able to deliver the deferred refusal.
	session = openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Continue."); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(provider.requests[3].Prompt, "Document submission refused") {
		t.Fatal("next message lost the repeated refusal")
	}
	state, err = options.Store.Load(identity)
	if err != nil || strings.Contains(state.PendingTrackerResults, "Document submission refused") {
		t.Fatalf("delivered refusal was not cleared: %#v, %v", state, err)
	}
}

func TestANewRevisionReplacesAWaitingOneWhoseRunHasNotStarted(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing.")},
		{SessionID: "session-1", FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the better thing.")},
		{SessionID: "session-1", FinalText: "Understood; the new revision stands."},
	}}
	options, _ := documentOptions(t, provider)
	session := openTestSession(t, options)

	first, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil || len(first.Writes) != 1 {
		t.Fatalf("Send() = %#v, %v", first, err)
	}
	replaced := first.Writes[0].ID
	again, err := session.Send(context.Background(), "Write them up again.")
	if err != nil {
		t.Fatal(err)
	}
	if len(again.DocumentRefusals) != 0 {
		t.Fatalf("refusals = %#v, want the new revision accepted", again.DocumentRefusals)
	}
	held := session.Writes()
	if len(held) != 1 || held[0].ID == replaced || !strings.Contains(held[0].Write.Body, "better thing") {
		t.Fatalf("waiting = %#v, want only the new revision", held)
	}
	if told := session.state.PendingTrackerResults + provider.requests[len(provider.requests)-1].Prompt; !strings.Contains(told, "it replaces "+replaced+", whose run had not started") {
		t.Fatalf("the role was not told what the revision replaced: %q", told)
	}
	if events := landedEvents(t, session, execution.EventDocumentReplaced); len(events) != 1 || !strings.Contains(string(events[0].Payload), held[0].ID) {
		t.Fatalf("replaced events = %#v", events)
	}
}

func TestAnEarlierRevisionAlreadyWaitingGivesItsPlaceBackAtTheNextTurn(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing."),
	}}}
	options, _ := documentOptions(t, provider)
	options.Store = newTestStore(t, root)
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil || len(reply.Writes) != 1 {
		t.Fatalf("Send() = %#v, %v", reply, err)
	}
	earlier := reply.Writes[0].ID

	// A conversation that waited from before a new revision replaced the one
	// waiting holds two.
	identity := runstate.ConversationIdentity{Agent: string(domain.RoleProductManager), Role: domain.RoleProductManager}
	recorded, err := options.Store.Load(identity)
	if err != nil {
		t.Fatal(err)
	}
	newer := recorded.PendingWrites[0]
	newer.ID, newer.Turn = "document-9.1", 9
	recorded.PendingWrites = append(recorded.PendingWrites, newer)
	if err := options.Store.Save(recorded); err != nil {
		t.Fatal(err)
	}

	resumed := openTestSession(t, options)
	if held := resumed.Writes(); len(held) != 2 {
		t.Fatalf("seeded waiting = %#v, want two", held)
	}
	if err := resumed.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if held := resumed.Writes(); len(held) != 1 || held[0].ID != "document-9.1" {
		t.Fatalf("waiting = %#v, want only document-9.1", held)
	}
	saved, err := newTestStore(t, root).Load(identity)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.PendingWrites) != 1 || saved.PendingWrites[0].ID != "document-9.1" {
		t.Fatalf("recorded waiting = %#v, want only document-9.1", saved.PendingWrites)
	}
	if !strings.Contains(saved.PendingTrackerResults, earlier+" (v2-goals) was an earlier revision of v2-goals, and the newer revision document-9.1 replaces it") {
		t.Fatalf("the role was not told: %q", saved.PendingTrackerResults)
	}
}

// A reply carries one document today, so a block writing one document twice is
// put to the gate directly: both copies are refused, and neither takes a place.
func TestOneDocumentWrittenTwiceInOneBlockIsRefused(t *testing.T) {
	t.Parallel()

	options, _ := documentOptions(t, &fakeBackend{})
	session := openTestSession(t, options)
	write := artifact.Write{Action: artifact.WriteCreate, ID: "v2-goals", Kind: artifact.KindGoals, Title: "What v2 is for", Directory: "docs/product", Body: "# Goals", Reason: "drafted with the operator"}
	err := session.refuseWrites(context.Background(), []artifact.Write{write, write})
	if err == nil || !strings.Contains(err.Error(), "written twice in one block") {
		t.Fatalf("refuseWrites() = %v, want the block refused", err)
	}
	if held := session.Writes(); len(held) != 0 {
		t.Fatalf("waiting = %#v, want none", held)
	}
}

// withRegister gives the repository a register of coined words naming none, so
// every word the terms check knows is refused in a document written there.
func withRegister(t *testing.T, repository string) {
	t.Helper()
	register := "# Terms\n\n" + terms.RegisterHeading + "\n\n| Term | In plain words | Where it is used |\n| --- | --- | --- |\n"
	if err := os.MkdirAll(filepath.Join(repository, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, filepath.FromSlash(terms.RegisterPath)), []byte(register), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The checks the run landing a document would fail it on are run when the role
// writes it, and what they find goes straight back to the role in the same
// message, naming the rule and the line, with nothing recorded.
func TestADocumentTheDocumentChecksWouldFailIsRefusedBackToTheRoleInTheSameTurn(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		body string
		want []string
	}{
		"coined word": {body: "# Goals\\n\\n- Ship it.\\n\\nNothing is wedged.", want: []string{`line 5, coined words: "wedged"`}},
		"broken link": {body: "# Goals\\n\\n- See [the brief](brief.md#nowhere).", want: []string{"line 3, links: ", "brief.md"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			provider := &fakeBackend{results: []backendapi.RunResult{{
				SessionID: "session-1", ResolvedModel: "claude-opus-5",
				FinalText: documentReply("create", "v2-goals", "goals", "docs/product", test.body),
			}, {SessionID: "session-1", FinalText: "I will reword it."}}}
			options, repository := documentOptions(t, provider)
			withRegister(t, repository)
			session := openTestSession(t, options)

			reply, err := session.Send(context.Background(), "Write the goals up.")
			if err != nil || len(reply.DocumentRefusals) != 1 {
				t.Fatalf("Send() = %#v, %v, want one refusal", reply, err)
			}
			for _, want := range append(test.want, "docs/product/v2-goals.md") {
				if !strings.Contains(reply.DocumentRefusals[0], want) {
					t.Errorf("refusal = %q, want it to say %q", reply.DocumentRefusals[0], want)
				}
			}
			if len(reply.Writes) != 0 || len(session.Writes()) != 0 {
				t.Fatalf("a refused document was recorded: %#v", session.Writes())
			}
			// Handed back in this message, not left for the run landing it.
			if len(provider.requests) != 2 || !strings.Contains(provider.requests[1].Prompt, test.want[0]) {
				t.Fatalf("the role was not handed the refusal in the same turn; requests = %d", len(provider.requests))
			}
			if _, err := os.Stat(filepath.Join(repository, "docs", "product")); !os.IsNotExist(err) {
				t.Fatalf("a refused document reached the repository: %v", err)
			}
		})
	}
}

func TestADocumentThatPassesTheDocumentChecksIsRecordedAsBefore(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{{
		SessionID: "session-1", ResolvedModel: "claude-opus-5",
		FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship it; see [the goals](#goals)."),
	}}}
	options, repository := documentOptions(t, provider)
	withRegister(t, repository)
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil || len(reply.DocumentRefusals) != 0 || len(reply.Writes) != 1 {
		t.Fatalf("Send() = %#v, %v, want the document recorded", reply, err)
	}
	if len(provider.requests) != 1 {
		t.Fatalf("a clean document cost the role another turn; requests = %d", len(provider.requests))
	}
}

// A section revision saved by one process and read back by another is still a
// section revision: put back on the table, it replaces that one section of the
// document and leaves the rest as it was, rather than the whole document being
// replaced by the text of one section.
// A document kept until there is room, or held for sending, is sent from the
// conversation's saved record, so every field the role wrote has to come back
// from it. Every field is set here, and a field added to artifact.Write that the
// record does not keep fails the check that each one is set.
func TestASavedWriteComesBackWithEveryFieldItWasWrittenWith(t *testing.T) {
	t.Parallel()

	covers := []string{"internal/chat"}
	scope := []string{"internal/runstate"}
	write := artifact.Write{
		Intent: artifact.IntentConsistent, Action: artifact.WriteCreate, ID: "kept-design", Kind: artifact.KindDesign,
		Title: "Kept design", Supports: []string{"v1-goals"}, Covers: &covers, Built: artifact.BuiltPartly, Parent: "documents", Directory: "docs/designs",
		Body: "# Kept design\n", Section: "Scope", Reason: "the header names the code it covers",
		Answers: []string{"yoyodyne-x"}, Hold: &artifact.SendingHold{UntilClosed: "yoyodyne-y", Reason: "after the fix"},
		EstablishedBy: []string{"yoyodyne-z"}, Scope: &scope,
		Carries:  []string{"amendment-0123456789abcdef0123456789abcdef"},
		Passages: []artifact.PassageClaim{{At: "scope/1", Continues: "p2.1"}},
		Outcomes: []artifact.PassageOutcome{{Passage: "p2.1", Outcome: artifact.OutcomeOpen, Names: "architect"}},
		Settle:   []artifact.SettledEdit{{Revision: 1, Passage: "p1.1", Outcome: artifact.OutcomeDeclined, Names: "not wanted"}},
		Impact: &artifact.Impact{
			Passages: []artifact.PassageImpact{{Passage: "p2.1", Answers: []artifact.ImpactAnswer{
				{Document: "queue", Passage: "p3.1", Reason: artifact.ImpactGoalsAdmit, Why: "the goals said no"}, {Item: "yoyodyne-x", Why: "nothing changes"}}}},
			Follows:  []string{"two may borrow"},
			Question: &artifact.ImpactQuestion{Asks: "May two borrow?", Reason: artifact.ImpactGoalsAdmit, Unblocks: "the queue"},
		},
		MadeAt: fixedClock{}.Now(),
		Evidence: []artifact.EvidenceChange{
			{EvidenceEntry: artifact.EvidenceEntry{Name: "lending check", Passage: "p2.1", Kind: artifact.EvidenceCheck, Names: "make race", Test: "TestLending"}},
			{EvidenceEntry: artifact.EvidenceEntry{Name: "old reading", Passage: "p1.1", Kind: artifact.EvidenceOutside, Names: "the forge", Reader: domain.RoleArchitect}, Remove: true},
		},
	}
	fields := reflect.ValueOf(write)
	for index := range fields.NumField() {
		if fields.Field(index).IsZero() {
			t.Fatalf("artifact.Write.%s is not set here; set it, and keep it in runstate.PendingWrite", fields.Type().Field(index).Name)
		}
	}
	encoded, err := json.Marshal(PendingWrite{ID: "document-3.1", Turn: 3, WrittenAt: write.MadeAt, Write: write}.recorded())
	if err != nil {
		t.Fatal(err)
	}
	var saved runstate.PendingWrite
	if err := json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	if restored := restoredWrite("conversation-1", saved).Write; !reflect.DeepEqual(restored, write) {
		t.Fatalf("read back as\n%#v\nwant\n%#v", restored, write)
	}
}

func TestASavedSectionRevisionIsStillASectionRevisionWhenReadBack(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	store := artifact.StoreFor(repository, config.Product{
		Specifications: config.DefaultSpecifications,
		Designs:        config.DefaultDesigns,
		Decisions:      config.DefaultDecisions,
		Invariants:     config.DefaultInvariants,
	})
	var long strings.Builder
	long.WriteString("# Long design\n")
	for index := 0; long.Len() <= 2*artifact.MaxWriteBodyBytes; index++ {
		long.WriteString("\n## Part " + strings.Repeat("x", index%7) + string(rune('a'+index%26)) + "\n\n" + strings.Repeat("Words nobody rewrites. ", 60) + "\n")
	}
	long.WriteString("\n## Scope\n\nOld scope.\n\n## After it\n\nUntouched.\n")
	if _, err := store.Create(domain.RoleArchitect, artifact.Draft{ID: "long-design", Kind: artifact.KindDesign, Title: "Long design", Directory: "docs/designs", Body: long.String(), Reason: "owner decision"}, fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(repository, "docs", "designs", "long-design.md"))
	if err != nil {
		t.Fatal(err)
	}

	written := PendingWrite{ID: "document-3.1", ConversationID: "conversation-1", Turn: 3, Write: artifact.Write{
		Action: artifact.WriteRevise, ID: "long-design", Section: "Scope", Body: "New scope.", Reason: "the scope narrows",
	}}
	if summary := written.recordedSummary(); summary["section"] != "Scope" {
		t.Fatalf("the record's summary does not name the section: %#v", summary)
	}
	// Through JSON, as the conversation's durable record carries it.
	encoded, err := json.Marshal(written.recorded())
	if err != nil {
		t.Fatal(err)
	}
	var saved runstate.PendingWrite
	if err := json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	restored := restoredWrite("conversation-1", saved)
	if restored.Write.Section != "Scope" {
		t.Fatalf("the section was lost when the record was read back: %#v", restored.Write)
	}
	if !strings.Contains(restored.Write.Describe(), `"Scope"`) {
		t.Fatalf("what the operator is shown does not name the section: %q", restored.Write.Describe())
	}

	candidate, automatic, err := store.PrepareConfirmation(domain.RoleArchitect, restored.Write, artifact.Policy{Designs: domain.ApprovalAutomatic}, "confirmed under policy", fixedClock{}.Now())
	if err != nil || !automatic {
		t.Fatalf("confirmation: %v, %v", automatic, err)
	}
	// The document below its frontmatter, with only that section's text changed.
	original := string(before)
	body := original[strings.Index(original, "\n---\n")+len("\n---\n"):]
	want := strings.Replace(body, "## Scope\n\nOld scope.\n", "## Scope\n\nNew scope.\n", 1)
	if want == body || !strings.HasSuffix(candidate.Content, "\n---\n"+want) {
		t.Fatal("the restored revision did not replace only that section")
	}
}

// A section revision is checked as the whole document it leaves: its new text
// may link to a heading elsewhere in that document, a link to a heading the
// document does not have is still refused on the line of the text the role
// wrote, and a link elsewhere in the document is not the revision's to answer.
func TestASectionRevisionIsCheckedAgainstTheWholeDocumentItLeaves(t *testing.T) {
	t.Parallel()

	options, _ := documentOptions(t, &fakeBackend{})
	store := options.Documents.(artifact.Store)
	body := "# Design\n\n## Scope\n\nOld scope.\n\n## Limits\n\nWhat it will not do. See [an old link](#nowhere-at-all).\n"
	if _, err := store.Create(domain.RoleArchitect, artifact.Draft{ID: "linked-design", Kind: artifact.KindDesign, Title: "Linked design", Directory: "docs/designs", Body: body, Reason: "owner decision"}, fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	session := openTestSession(t, options)
	revise := func(text string) artifact.Write {
		return artifact.Write{Action: artifact.WriteRevise, ID: "linked-design", Section: "Scope", Body: text, Reason: "the scope narrows"}
	}

	if err := session.checkDocument(revise("New scope, bounded by [the limits](#limits).")); err != nil {
		t.Fatalf("a link to a heading elsewhere in the document was refused: %v", err)
	}
	// Judged alone, the same text has no heading to link to, which is what a
	// whole-document check of the section's text would have refused.
	if err := session.checkDocument(artifact.Write{Action: artifact.WriteRevise, ID: "linked-design", Body: "New scope, bounded by [the limits](#limits).", Reason: "whole"}); err == nil {
		t.Fatal("the comparison is empty: a whole revision without the heading was accepted")
	}

	err := session.checkDocument(revise("New scope.\n\nSee [what is gone](#no-such-heading)."))
	var refused *documentcheck.Refusal
	if !errors.As(err, &refused) || len(refused.Problems) != 1 || refused.Problems[0].Line != 3 || !strings.Contains(refused.Problems[0].Reason, "no-such-heading") {
		t.Fatalf("a link to a missing heading in the section: %#v, %v", refused, err)
	}
}

// A document held until a work item closes is not refused at writing for a
// link that leads nowhere, which is kept to be said with the answer to its
// write; a coined word in it is still refused, and the same document not held
// is refused for the link as before.
func TestAHeldDocumentIsRefusedAtWritingForAWordButNotForALink(t *testing.T) {
	t.Parallel()

	options, repository := documentOptions(t, &fakeBackend{})
	withRegister(t, repository)
	session := openTestSession(t, options)
	hold := &artifact.SendingHold{UntilClosed: "yoyodyne-move", Reason: "the guide moves first"}
	write := func(body string, hold *artifact.SendingHold) artifact.Write {
		return artifact.Write{Action: artifact.WriteCreate, ID: "held-design", Kind: artifact.KindDesign, Title: "Held design", Directory: "docs/designs", Body: body, Reason: "drafted", Hold: hold}
	}
	const linked = "# Design\n\nSee [the guide](../guides/publishing.md)."

	if err := session.checkDocument(write(linked, hold)); err != nil {
		t.Fatalf("a held document was refused for a link: %v", err)
	}
	if links := session.heldLinks["held-design"]; links == nil || len(links.Problems) != 1 || links.Problems[0].Line != 3 || links.Problems[0].Rule != documentcheck.RuleLinks {
		t.Fatalf("held links = %#v, want the link and its line kept to be said", links)
	}
	said := session.heldLinksSaid(&writeRecord{pending: PendingWrite{ID: "document-1.1", Write: write(linked, hold)}})
	if !strings.Contains(said, "line 3:") || !strings.Contains(said, "held until yoyodyne-move closes") || !strings.Contains(said, "checked again against the target branch") {
		t.Fatalf("said = %q, want the link, its line, and when it is checked again", said)
	}

	err := session.checkDocument(write("# Design\n\nNothing is wedged; see [the guide](../guides/publishing.md).", hold))
	var refused *documentcheck.Refusal
	if !errors.As(err, &refused) || len(refused.Problems) != 1 || refused.Problems[0].Rule != documentcheck.RuleCoinedWords {
		t.Fatalf("a coined word in a held document: %#v, %v, want it refused for the word alone", refused, err)
	}

	err = session.checkDocument(write(linked, nil))
	if !errors.As(err, &refused) || len(refused.Problems) != 1 || refused.Problems[0].Rule != documentcheck.RuleLinks {
		t.Fatalf("a document not held: %#v, %v, want it refused for the link", refused, err)
	}
}

// A written document's record keeps when it was written, the work items it
// names, and the document it revises with the file it is read from, so a pass
// that looks for disagreement with admitted work needs nothing else.
func TestAWrittenRevisionsRecordKeepsWhatItNamesAndRevises(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "s", ResolvedModel: "claude-opus-5",
			FinalText: documentReply("create", "v2-goals", "goals", "docs/product", "# Goals\\n\\n- Ship the thing.")},
		{SessionID: "s", ResolvedModel: "claude-opus-5",
			FinalText: withOutcome(documentReply("revise", "v2-goals", "", "", "# Goals\\n\\n- Ship the thing.\\n\\nAnswers yoyodyne-ifd.78.9 and the plain-language goal."), "goals/2")},
	}}
	options, _ := documentOptions(t, provider)
	options.Store = newTestStore(t, root)
	session := openTestSession(t, options)

	first, err := session.Send(context.Background(), "Write the goals up.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if _, err := session.ApproveWrite(first.Writes[0].ID); err != nil {
		t.Fatalf("ApproveWrite() error = %v", err)
	}
	if _, err := session.Send(context.Background(), "Narrow the second goal."); err != nil {
		t.Fatalf("Send() second error = %v", err)
	}

	conversations, err := newTestStore(t, root).Recorded()
	if err != nil || len(conversations) != 1 || len(conversations[0].PendingWrites) != 1 {
		t.Fatalf("recorded = %#v, %v, want one waiting revision", conversations, err)
	}
	write := conversations[0].PendingWrites[0]
	if write.WrittenAt.IsZero() {
		t.Fatalf("the record keeps no time the document was written")
	}
	if want := []string{"yoyodyne-ifd.78.9"}; !reflect.DeepEqual(write.Names, want) {
		t.Fatalf("names = %v, want %v", write.Names, want)
	}
	if want := []runstate.DocumentRef{{ID: "v2-goals", Path: "docs/product/v2-goals.md"}}; !reflect.DeepEqual(write.Revises, want) {
		t.Fatalf("revises = %v, want %v", write.Revises, want)
	}
}
