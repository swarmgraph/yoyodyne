package cli

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// yoyo document update is listed in yoyo help and in the document command's
// own usage, and takes exactly one document.
func TestDocumentUpdateIsListedAndTakesOneDocument(t *testing.T) {
	t.Parallel()

	stdout, _, code := runCLI(t, "help")
	if code != 0 || !strings.Contains(stdout, "and revise one") {
		t.Fatalf("yoyo help = %d:\n%s", code, stdout)
	}
	stdout, _, code = runCLI(t, "document", "help")
	if code != 0 || !strings.Contains(stdout, "update <document>") {
		t.Fatalf("yoyo document help = %d:\n%s", code, stdout)
	}
	_, stderr, code := runCLI(t, "document", "update")
	if code != 2 || !strings.Contains(stderr, "document update takes 1 argument") {
		t.Fatalf("yoyo document update with no document = %d: %s", code, stderr)
	}
}

// The upkeep conversation is kept under a name of its own beside the
// architect's, and a turn's reply is read for a document found still true.
func TestTheUpkeepConversationIsNamedApartAndItsReplyIsRead(t *testing.T) {
	t.Parallel()

	if name := UpkeepConversationName("architect"); name == "architect" || !strings.HasPrefix(name, "architect") {
		t.Fatalf("UpkeepConversationName() = %q", name)
	}
	if stillTrue, why := readUpkeepReply("I read the code.\nStill true: the queue still orders by age.\n"); !stillTrue || why != "the queue still orders by age." {
		t.Fatalf("readUpkeepReply() = %v, %q", stillTrue, why)
	}
	if stillTrue, why := readUpkeepReply("I could not tell from the code.\n\n```yoyodyne-repository\n{}\n```"); stillTrue || why != "I could not tell from the code." {
		t.Fatalf("readUpkeepReply() = %v, %q", stillTrue, why)
	}
	message := upkeepMessage(doccheck.WriteRequest{
		Document: doccoverage.Document{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}},
		Head:     "abc", Finding: "it says one; the code says two", Text: "# The queue\nIt orders by one.\n", Change: "+two\n",
	})
	for _, want := range []string{"Document upkeep: queue", "one revision of this document, and no other", "Still true:", "It orders by one.", "+two", "it says one; the code says two"} {
		if !strings.Contains(message, want) {
			t.Errorf("the message does not say %q:\n%s", want, message)
		}
	}
}
