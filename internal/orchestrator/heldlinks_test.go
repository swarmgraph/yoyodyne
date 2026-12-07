package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// heldLinkBody links, on its third line, to a guide that a pending move
// creates, which is what holding a document until that move closes is for.
const heldLinkBody = "# Callable contract addendum\n\nThe publishing steps are in [the guide](../guides/publishing.md)."

// heldLinkConversation is a conversation whose architect writes, on its first
// turn, a design held until the guide move closes, and answers every later turn
// with nothing new; architectTurns counts its turns.
func heldLinkConversation(t *testing.T) (string, chat.Options, *runstate.ConversationStore, *holdTracker, *runstate.Store, *int, *[]string) {
	t.Helper()
	repository, _, provider, pipeline, runs := automaticFixture(t)
	original := provider.Respond
	architectTurns := 0
	var prompts []string
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role != domain.RoleArchitect {
			return original(request)
		}
		architectTurns++
		prompts = append(prompts, request.Prompt)
		text := "Nothing new to rule on."
		if architectTurns == 1 {
			text = heldDesign("callable-contract-addendum", heldLinkBody, "yoyodyne-ab2", "yoyodyne-move")
		}
		return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: text}, nil
	}
	tracker := &holdTracker{status: map[string]string{"yoyodyne-ab2": "open", "yoyodyne-move": "in_progress"}}
	options, store := publicationConversation(t, pipeline, provider)
	options.Tracker = tracker
	return repository, options, store, tracker, runs, &architectTurns, &prompts
}

// writeHeldLinkDesign has the architect write the held design, and checks it is
// accepted and its writer told of the link that leads nowhere yet, and its line.
func writeHeldLinkDesign(t *testing.T, options chat.Options, store *runstate.ConversationStore, runs *runstate.Store) {
	t.Helper()
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := session.Send(context.Background(), "Rule on the work waiting in your conversation.")
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.DocumentRefusals) != 0 {
		t.Fatalf("a held document was refused at writing for a link its hold waits for: %v", reply.DocumentRefusals)
	}
	if held := session.HeldDocuments(); len(held) != 1 || held[0].UntilClosed != "yoyodyne-move" {
		t.Fatalf("held = %+v, want the design held until the move closes", held)
	}
	saved, err := store.Load(runstate.ConversationIdentity{Role: domain.RoleArchitect, Agent: "architect"})
	if err != nil {
		t.Fatal(err)
	}
	told := saved.PendingTrackerResults
	for _, want := range []string{"line 3:", "docs/guides/publishing.md is not in the repository", "checked again against the target branch when the hold lifts"} {
		if !strings.Contains(told, want) {
			t.Fatalf("the writer was not told %q of the link at writing: %q", want, told)
		}
	}
	if recorded, err := runs.Recorded(); err != nil || len(recorded) != 0 {
		t.Fatalf("runs = %+v, %v: a held document was sent", recorded, err)
	}
}

// A held document linking to a file its held item creates is accepted when it
// is written, and once the item closes with the file on the target branch it is
// sent without being written again.
func TestAHeldDocumentLinkingToWhatItsItemLandsIsSentOnceTheItemCloses(t *testing.T) {
	t.Parallel()

	repository, options, store, tracker, runs, architectTurns, _ := heldLinkConversation(t)
	writeHeldLinkDesign(t, options, store, runs)

	// The move lands on the target branch and its item closes.
	if err := os.MkdirAll(filepath.Join(repository, "docs", "guides"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "docs", "guides", "publishing.md"), []byte("# Publishing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	publicationGit(t, repository, "add", "docs/guides/publishing.md")
	publicationGit(t, repository, "commit", "-m", "move the publishing guide")
	tracker.status["yoyodyne-move"] = "closed"

	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Anything new?"); err != nil {
		t.Fatal(err)
	}
	recorded, err := runs.Recorded()
	if err != nil || len(recorded) != 1 || recorded[0].Status != runstate.StatusSucceeded || recorded[0].Document == nil {
		t.Fatalf("runs = %+v, %v: want the held document sent and landed", recorded, err)
	}
	if content := publicationGit(t, repository, "show", "main:docs/designs/callable-contract-addendum.md"); !strings.Contains(content, "../guides/publishing.md") {
		t.Fatalf("published = %q, want the kept text", content)
	}
	if *architectTurns != 2 {
		t.Fatalf("architect turns = %d, want two: the document was written again", *architectTurns)
	}
	saved, err := store.Load(runstate.ConversationIdentity{Role: domain.RoleArchitect, Agent: "architect"})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.DocumentReturns) != 0 {
		t.Fatalf("returns = %v, want none counted", saved.DocumentReturns)
	}
}

// A held document whose link still leads nowhere on the target branch when its
// item closes is not sent: no run is opened, the writer is told each broken
// link and its line, its place among the held documents is given back, and no
// return is counted against it. A file only on the checkout's disk does not
// count, because the target branch is what is read.
func TestAHeldDocumentWhoseLinkStillFailsWhenItsItemClosesGoesBackToItsWriter(t *testing.T) {
	t.Parallel()

	repository, options, store, tracker, runs, _, prompts := heldLinkConversation(t)
	writeHeldLinkDesign(t, options, store, runs)

	if err := os.MkdirAll(filepath.Join(repository, "docs", "guides"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "docs", "guides", "publishing.md"), []byte("# Publishing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tracker.status["yoyodyne-move"] = "closed"

	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Anything new?"); err != nil {
		t.Fatal(err)
	}
	if recorded, err := runs.Recorded(); err != nil || len(recorded) != 0 {
		t.Fatalf("runs = %+v, %v: a run was opened for a document whose link still fails", recorded, err)
	}
	if held := session.HeldDocuments(); len(held) != 0 {
		t.Fatalf("held = %+v, want its place given back", held)
	}
	if waiting := session.Writes(); len(waiting) != 0 {
		t.Fatalf("waiting = %+v, want nothing put to the operator", waiting)
	}
	saved, err := store.Load(runstate.ConversationIdentity{Role: domain.RoleArchitect, Agent: "architect"})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.PendingWrites) != 0 {
		t.Fatalf("pending writes = %+v, want the document handed back", saved.PendingWrites)
	}
	if len(saved.DocumentReturns) != 0 {
		t.Fatalf("returns = %v, want none counted: no run was opened", saved.DocumentReturns)
	}
	if len(saved.HandedBack) != 1 || saved.HandedBack[0].Artifact != "callable-contract-addendum" {
		t.Fatalf("handed back = %+v, want the document listed as handed back", saved.HandedBack)
	}
	// What the writer was told is on the record until a turn delivers it, and
	// in the prompt of the turn that did.
	told := saved.PendingTrackerResults + strings.Join(saved.PendingNotices, "\n") + strings.Join(*prompts, "\n")
	for _, want := range []string{"yoyodyne-move has closed", "no run was opened", "line 3:", "docs/guides/publishing.md is not in the repository", "none of the three returned runs"} {
		if !strings.Contains(told, want) {
			t.Fatalf("the writer was not told %q: %q", want, told)
		}
	}
}

// A document that is not held is refused at writing for a link that leads
// nowhere, as before.
func TestADocumentNotHeldIsStillRefusedAtWritingForABrokenLink(t *testing.T) {
	t.Parallel()

	_, _, provider, pipeline, runs := automaticFixture(t)
	original := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleArchitect {
			return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: submittedDesign("callable-contract-addendum", heldLinkBody)}, nil
		}
		return original(request)
	}
	options, _ := publicationConversation(t, pipeline, provider)
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := session.Send(context.Background(), "Write the design.")
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.DocumentRefusals) == 0 || !strings.Contains(reply.DocumentRefusals[0], "line 3, links:") {
		t.Fatalf("refusals = %v, want the broken link refused at writing", reply.DocumentRefusals)
	}
	if recorded, _ := runs.Recorded(); len(recorded) != 0 {
		t.Fatalf("runs = %+v", recorded)
	}
}

// Where the held item has closed but the local target branch does not yet hold
// the commit its change landed on, the document is not checked against the
// branch that is behind and is never handed back for it: it stays held, its
// writer is told why, and it is checked and sent once the branch holds the
// landing.
func TestAHeldDocumentWaitsWhileTheTargetBranchIsBehindTheItemsLanding(t *testing.T) {
	t.Parallel()

	repository, options, store, tracker, runs, architectTurns, prompts := heldLinkConversation(t)
	writeHeldLinkDesign(t, options, store, runs)

	// The move lands on a commit the local main does not hold yet.
	publicationGit(t, repository, "checkout", "--quiet", "-b", "move")
	if err := os.MkdirAll(filepath.Join(repository, "docs", "guides"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "docs", "guides", "publishing.md"), []byte("# Publishing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	publicationGit(t, repository, "add", "docs/guides/publishing.md")
	publicationGit(t, repository, "commit", "-m", "move the publishing guide")
	landed := publicationGit(t, repository, "rev-parse", "HEAD")
	publicationGit(t, repository, "checkout", "--quiet", "main")
	pipeline := options.DocumentPublisher.(Pipeline)
	pipeline.Store = landedItemRuns{StateStore: pipeline.Store, item: "yoyodyne-move", landing: runstate.Integration{TargetBranch: "main", SourceCommit: landed, TargetCommit: landed}}
	options.DocumentPublisher = pipeline
	tracker.status["yoyodyne-move"] = "closed"

	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Anything new?"); err != nil {
		t.Fatal(err)
	}
	if recorded, err := runs.Recorded(); err != nil || len(recorded) != 0 {
		t.Fatalf("runs = %+v, %v: want nothing sent while the branch is behind", recorded, err)
	}
	if held := session.HeldDocuments(); len(held) != 1 {
		t.Fatalf("held = %+v, want the document still held", held)
	}
	saved, err := store.Load(runstate.ConversationIdentity{Role: domain.RoleArchitect, Agent: "architect"})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.HandedBack) != 0 {
		t.Fatalf("handed back = %+v, want nothing handed back while the branch is behind", saved.HandedBack)
	}
	told := saved.PendingTrackerResults + strings.Join(*prompts, "\n")
	if !strings.Contains(told, "does not yet hold the commit its change landed on") {
		t.Fatalf("the writer was not told why it still waits: %q", told)
	}

	// The local branch catches up; the next message checks and sends it.
	publicationGit(t, repository, "merge", "--ff-only", "--quiet", "move")
	session, err = chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Anything new?"); err != nil {
		t.Fatal(err)
	}
	recorded, err := runs.Recorded()
	if err != nil {
		t.Fatal(err)
	}
	sent := 0
	for _, run := range recorded {
		if run.Document != nil && run.Status == runstate.StatusSucceeded {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("runs = %+v: want the held document sent once the branch holds the landing", recorded)
	}
	if *architectTurns != 3 {
		t.Fatalf("architect turns = %d, want three: the document was written again", *architectTurns)
	}
}

// landedItemRuns is a run store that also records one item's change as landed,
// as the merge queue records it on the item's run.
type landedItemRuns struct {
	StateStore
	item    string
	landing runstate.Integration
}

func (l landedItemRuns) Runs(workItemID string) ([]runstate.State, error) {
	if workItemID != l.item {
		return nil, nil
	}
	landing := l.landing
	return []runstate.State{{WorkItemID: l.item, Status: runstate.StatusSucceeded, Integration: &landing}}, nil
}
