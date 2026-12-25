package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// treeDocument is one document of a placed tree as the store reads it.
func treeDocument(id, kind, parent string, covers []string, chain []string, text string) string {
	var header strings.Builder
	fmt.Fprintf(&header, "---\nid: %s\nkind: %s\ntitle: %s\n", id, kind, id)
	if len(covers) > 0 {
		header.WriteString("covers:\n")
		for _, cover := range covers {
			fmt.Fprintf(&header, "    - %s\n", cover)
		}
	}
	if kind == string(artifact.KindPart) {
		header.WriteString("built: built\n")
	}
	if parent != "" {
		fmt.Fprintf(&header, "parent: %s\n", parent)
	}
	header.WriteString("status: active\nrevisions:\n    - action: created\n      by: architect\n      at: 2026-12-01T00:00:00Z\n      reason: write it\n---\n")
	return header.String() + artifact.PlacePartOf("# "+id+"\n\n"+text, chain)
}

// partText is a part description's sections, each with a line of text.
func partText(extra string) string {
	var body strings.Builder
	for _, section := range artifact.PartSections() {
		fmt.Fprintf(&body, "## %s\n\nSome words.\n\n", section)
	}
	return body.String() + extra
}

// A document whose text passes every check but whose header puts the document
// tree out of shape — here a part under a part covering code its parent does
// not — failed `make doccheck` in the run landing it, after the harness had
// confirmed it and spent the run. It is now held to the tree check as it is
// confirmed and goes back to its writer naming the rule, with no run opened.
func TestAConfirmedDocumentThatBreaksTheDocumentTreeGoesBackToItsWriterWithNoRun(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		covers string
		sent   bool
	}{
		"covering code its parent does not": {covers: "internal/other", sent: false},
		"covering code inside its parent's":  {covers: "internal/queue/order.go", sent: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			provider := &fakeBackend{}
			options, repository := documentOptions(t, provider)
			options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
			options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalAutomatic}
			publisher := &sendingPublisher{standingPublisher: &standingPublisher{standings: map[string]runstate.DocumentStanding{}}}
			options.DocumentPublisher = publisher
			store := options.Documents.(artifact.Store)
			files := map[string]string{
				store.Overview: treeDocument("overview", "overview", "", nil, nil, "[The queue](parts/queue.md) lands changes.\n"),
				"docs/parts/queue.md": treeDocument("queue", "part", "overview", []string{"internal/queue"}, []string{"overview"},
					partText("[Inner](inner.md) is under it.\n")),
			}
			for relative, content := range files {
				location := filepath.Join(repository, filepath.FromSlash(relative))
				if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(location, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			session := openTestSession(t, options)

			covers := []string{test.covers}
			write := artifact.Write{Action: artifact.WriteCreate, ID: "inner", Kind: artifact.KindPart, Title: "Inner part",
				Directory: "docs/parts", Parent: "queue", Covers: &covers, Built: artifact.BuiltBuilt,
				Body: "# Inner part\n\n" + partText(""), Reason: "a part under the queue part"}
			block, err := json.Marshal(map[string][]artifact.Write{"documents": {write}})
			if err != nil {
				t.Fatal(err)
			}
			provider.results = []backendapi.RunResult{{SessionID: "session-1", ResolvedModel: "opus",
				FinalText: "Here is the part.\n\n" + artifact.WriteFence + "\n" + string(block) + "\n```\n"}}
			reply, err := session.Send(context.Background(), "Write the inner part.")
			if err != nil || len(reply.DocumentRefusals) != 0 {
				t.Fatalf("Send() = %#v, %v, want the document recorded", reply, err)
			}
			if !test.sent {
				if len(publisher.sent) != 0 {
					t.Fatalf("a document that breaks the tree was sent to a run: %+v", publisher.sent)
				}
				told := session.state.PendingTrackerResults
				for _, want := range []string{"no run was opened", "covers inside its parent's", "internal/other", "outside what its parent queue covers"} {
					if !strings.Contains(told, want) {
						t.Errorf("the architect was told %q, want it to say %q", told, want)
					}
				}
				return
			}
			if len(publisher.sent) != 1 {
				t.Fatalf("a document that keeps the tree whole was not sent: sent %d, told %q", len(publisher.sent), session.state.PendingTrackerResults)
			}
		})
	}
}
