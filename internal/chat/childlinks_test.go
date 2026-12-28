package chat

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

const queueText = "The queue lands changes.\n\n- [Order](order.md): which change is first.\n\n## Why\n\nOne at a time.\n"

// linkedText is queueText with the lines for the children it is missing.
var linkedText = strings.Replace(queueText, "first.\n", "first.\n- [Retry](retry.md): what is tried again.\n- [Expiry](expiry.md): what is given up.\n", 1)

// heldFollowUps are the follow-ups a conversation reads.
type heldFollowUps []followup.FollowUp

func (h heldFollowUps) List() ([]followup.FollowUp, error) { return h, nil }

func openLink(owner domain.AgentRole, parent, child string) followup.FollowUp {
	return followup.FollowUp{State: followup.StateOpen, Owner: ownership.Mover(owner),
		Check: followup.Check{Name: followup.CheckChildLinked, Arguments: map[string]string{followup.ArgParent: parent, followup.ArgChild: child}}}
}

// treeOptions is an architect's conversation over a repository whose main
// branch holds a queue design linking to one of its three children.
func treeOptions(t *testing.T, provider Backend) Options {
	t.Helper()
	options, root := documentOptions(t, provider)
	options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
	options.DocumentPublisher = &refusingPublisher{}
	store := options.Documents.(artifact.Store)
	above := []string{"overview", "queue"}
	for path, content := range map[string]string{
		store.Overview:           treeDocument("overview", "overview", "", nil, nil, "[Queue](designs/queue.md)\n"),
		"docs/designs/queue.md":  treeDocument("queue", "design", "overview", nil, above[:1], queueText),
		"docs/designs/order.md":  treeDocument("order", "design", "queue", nil, above, "First come.\n"),
		"docs/designs/retry.md":  treeDocument("retry", "design", "queue", nil, above, "Twice.\n"),
		"docs/designs/expiry.md": treeDocument("expiry", "design", "queue", nil, above, "A day.\n"),
	} {
		location := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(location, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "documents"}} {
		command := exec.Command("git", args...)
		command.Dir = root
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	options.DocumentTree = doctree.AtCommit{Git: doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: root}, Root: root,
		Folders: []string{"docs/designs"}, Files: []string{store.Overview}}
	return options
}

func reviseQueue(text string) artifact.Write {
	return artifact.Write{Action: artifact.WriteRevise, ID: "queue", Body: "# queue\n\n" + text, Reason: "say what it covers"}
}

func TestAnAnswerToAWriteNamesTheChildrenItDoesNotLinkTo(t *testing.T) {
	t.Parallel()
	session := openTestSession(t, treeOptions(t, &fakeBackend{}))

	told := writeAgain(t, session, reviseQueue(strings.Replace(queueText, "One at a time.", "One change at a time.", 1)))
	want := "It does not link to 2 of its children: expiry (expiry, at docs/designs/expiry.md); retry (retry, at docs/designs/retry.md). The write is not refused for this; add a line for each"
	if !strings.Contains(told, "is recorded") || !strings.Contains(told, want) || strings.Contains(told, "order.md") {
		t.Fatalf("the architect was told %q, want it recorded and saying %q", told, want)
	}

	session.state.PendingTrackerResults = ""
	if told = writeAgain(t, session, reviseQueue(linkedText)); strings.Contains(told, "does not link") {
		t.Fatalf("a revision linking to every child was told %q", told)
	}
	session.state.PendingTrackerResults = ""
	section := artifact.Write{Action: artifact.WriteRevise, ID: "queue", Section: "Why", Body: "See [Retry](retry.md).", Reason: "say why"}
	if told = writeAgain(t, session, section); !strings.Contains(told, "It does not link to 1 of its children: expiry (expiry, at docs/designs/expiry.md)") {
		t.Fatalf("a revision of one section was told %q, want the whole document judged", told)
	}
}

// A settle changes no text, so its answer says nothing of the links in it.
func TestAnAnswerToASettleSaysNothingOfLinks(t *testing.T) {
	t.Parallel()
	session := openTestSession(t, treeOptions(t, &fakeBackend{}))
	settle := artifact.Write{Action: artifact.WriteSettle, ID: "queue", Reason: "decided since",
		Settle: []artifact.SettledEdit{{Revision: 1, Passage: "p0.1", Outcome: artifact.OutcomeDeclined, Names: "not wanted"}}}
	if said := session.linksSaid(settle); said != "" {
		t.Fatalf("the answer to a settle says %q", said)
	}
}

func TestAnAnswerToANewChildNamesTheParentThatDoesNotLinkToIt(t *testing.T) {
	t.Parallel()
	session := openTestSession(t, treeOptions(t, &fakeBackend{}))
	told := writeAgain(t, session, artifact.Write{Action: artifact.WriteCreate, ID: "drain", Kind: artifact.KindDesign, Title: "Draining the queue",
		Directory: "docs/designs", Parent: "queue", Built: artifact.BuiltProposed, Body: "# Draining the queue\n\nWait.\n", Reason: "a new design"})
	if !strings.Contains(told, "Its parent, queue (queue, at docs/designs/queue.md), does not link to it") || !strings.Contains(told, "the "+domain.RoleArchitect.Title()+", who owns that document, will be asked for the line once this one lands") {
		t.Fatalf("the architect was told %q", told)
	}
}

// unreadableTree is a target branch Git would not answer about.
type unreadableTree struct{ DocumentTree }

func (unreadableTree) CurrentBranch(context.Context) (string, error) {
	return "", errors.New("git did not answer")
}

func TestAWriteWhoseTreeCannotBeReadIsRecordedAndSaysSo(t *testing.T) {
	t.Parallel()
	options := treeOptions(t, &fakeBackend{})
	options.DocumentTree = unreadableTree{}
	told := writeAgain(t, openTestSession(t, options), reviseQueue(queueText))
	if !strings.Contains(told, "is recorded") || !strings.Contains(told, "could not be told, because the document tree on the target branch could not be read: git did not answer. The write is not refused") {
		t.Fatalf("the architect was told %q", told)
	}
}

// Epic mode lets through a revision that only adds lines linking to children an
// open follow-up of the writing role's names, and judges every other revision
// as it judges any write naming no open epic.
func TestEpicModeLetsThroughOnlyTheChildLinksOwed(t *testing.T) {
	t.Parallel()
	owed := heldFollowUps{openLink(domain.RoleArchitect, "queue", "retry"), openLink(domain.RoleArchitect, "queue", "expiry")}
	closed := slices.Clone(owed)
	closed[0].State, closed[1].State = followup.StateClosed, followup.StatePassed
	retitled := reviseQueue(linkedText)
	retitled.Title = "The merge queue"
	recovered := reviseQueue(linkedText)
	recovered.Covers = &[]string{"internal/queue"}
	settles := reviseQueue(linkedText)
	settles.Settle = []artifact.SettledEdit{{Revision: 1, Passage: "p0.1", Outcome: artifact.OutcomeDeclined, Names: "not wanted"}}
	restated := reviseQueue(linkedText)
	restated.Title, restated.Parent = "queue", "overview"
	partOf := reviseQueue(linkedText)
	partOf.Body = artifact.PlacePartOf(partOf.Body, []string{"overview"})
	fenced := strings.Replace(queueText, "## Why", "```\n[Retry](retry.md)\n```\n\n## Why", 1)
	for name, test := range map[string]struct {
		write     artifact.Write
		followUps heldFollowUps
		links     []string
		says      string
	}{
		"both links":                 {write: reviseQueue(linkedText), followUps: owed, links: []string{"retry", "expiry"}},
		"restating the header":       {write: restated, followUps: owed, links: []string{"retry", "expiry"}},
		"keeping the Part of line":   {write: partOf, followUps: owed, links: []string{"retry", "expiry"}},
		"one section":                {write: artifact.Write{Action: artifact.WriteRevise, ID: "queue", Section: "Why", Body: "One at a time.\n\n- [Retry](retry.md): again.", Reason: "link it"}, followUps: owed, links: []string{"retry"}},
		"a changed line too":         {write: reviseQueue(strings.Replace(linkedText, "One at a time.", "Two at a time.", 1)), followUps: owed, says: `"One at a time."`},
		"a removed line too":         {write: reviseQueue(strings.Replace(linkedText, "The queue lands changes.\n\n", "", 1)), followUps: owed, says: `"The queue lands changes."`},
		"an added line with no link": {write: reviseQueue(linkedText + "\nAnd more.\n"), followUps: owed, says: `"And more."`},
		"a child nobody is owed":     {write: reviseQueue(linkedText), followUps: owed[:1], says: "adds a line that links to none of them"},
		"a new title":                {write: retitled, followUps: owed, says: "it also sets its title"},
		"new covers":                 {write: recovered, followUps: owed, says: "it also sets the code it covers"},
		"an open edit settled too":   {write: settles, followUps: owed, says: "it also sets what became of its open edits"},
		"nothing added":              {write: reviseQueue(queueText), followUps: owed, says: "it adds no link to any of them"},
		"a link inside a code block": {write: reviseQueue(fenced), followUps: owed, says: "links to none of them"},
		"no follow-up":               {write: reviseQueue(linkedText)},
		"follow-ups that ended":      {write: reviseQueue(linkedText), followUps: closed},
		"another role's follow-ups":  {write: reviseQueue(linkedText), followUps: heldFollowUps{openLink(domain.RoleProductManager, "queue", "retry"), openLink(domain.RoleProductManager, "queue", "expiry")}},
		"another parent's":           {write: reviseQueue(linkedText), followUps: heldFollowUps{openLink(domain.RoleArchitect, "overview", "retry"), openLink(domain.RoleArchitect, "overview", "expiry")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			options := treeOptions(t, &fakeBackend{})
			options.EpicDocuments, options.FollowUps = fixedScope{openEpicScope()}, test.followUps
			session := openTestSession(t, options)
			err := session.refuseWrites(context.Background(), []artifact.Write{test.write})
			if len(test.links) == 0 {
				var outside *OutsideEpicsError
				if !errors.As(err, &outside) || !slices.Equal(outside.Documents, []string{"queue"}) || !strings.Contains(err.Error(), "names no open epic") {
					t.Fatalf("refuseWrites() = %v, want it refused as outside the epics", err)
				}
				if !strings.Contains(err.Error(), test.says) || (test.says == "") != (len(outside.ChildLinks) == 0) {
					t.Fatalf("the refusal says %q, want %q of the links", err, test.says)
				}
				return
			}
			if err != nil {
				t.Fatalf("refuseWrites() = %v, want it let through", err)
			}
			told := writeAgain(t, session, test.write)
			record := latestRecord(session)
			if !slices.Equal(record.pending.ForChildLinks, test.links) || !strings.Contains(told, "its reviewer is told so") {
				t.Fatalf("let through for %v, told %q, want %v", record.pending.ForChildLinks, told, test.links)
			}
			if restored := restoredWrite("c", record.pending.recorded()); !slices.Equal(restored.ForChildLinks, test.links) {
				t.Fatalf("the conversation's record keeps %v", restored.ForChildLinks)
			}
			if handoff := session.publicationFor(record, artifact.ConfirmedDocument{}); !handoff.LetThroughEpicMode() || !slices.Equal(handoff.ForChildLinks, test.links) {
				t.Fatalf("the handoff carries %v", handoff.ForChildLinks)
			}
		})
	}
}

// Through a whole message: the revision reaches its publisher marked.
func TestALinksOnlyRevisionIsSentToItsRunWhileEpicModeIsOn(t *testing.T) {
	t.Parallel()
	block, err := json.Marshal(map[string][]artifact.Write{"documents": {reviseQueue(linkedText)}})
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", ResolvedModel: "opus",
		FinalText: "Adding it.\n\n" + artifact.WriteFence + "\n" + string(block) + "\n```\n"}}}
	options := treeOptions(t, provider)
	options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalAutomatic}
	publisher := &sendingPublisher{standingPublisher: &standingPublisher{}}
	options.DocumentPublisher = publisher
	options.EpicDocuments = fixedScope{openEpicScope()}
	options.FollowUps = heldFollowUps{openLink(domain.RoleArchitect, "queue", "retry"), openLink(domain.RoleArchitect, "queue", "expiry")}
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "Add the missing links.")
	if err != nil || len(reply.EpicRefusals) != 0 || len(reply.DocumentRefusals) != 0 {
		t.Fatalf("Send() = %+v, %v", reply.DocumentRefusals, err)
	}
	if len(publisher.sent) != 1 || !slices.Equal(publisher.sent[0].ForChildLinks, []string{"retry", "expiry"}) {
		t.Fatalf("sent %+v, told %q", publisher.sent, session.state.PendingTrackerResults)
	}
}
