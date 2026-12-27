package cli

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/report"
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
	if strings.Contains(message, "Epic mode") {
		t.Errorf("the message speaks of epic mode while it is off:\n%s", message)
	}
	if strings.Contains(message, "The other is wrong:") || strings.Contains(message, "They agree:") {
		t.Errorf("a turn handed no contradiction is offered the answer that the other document is wrong:\n%s", message)
	}
}

// A turn taken because its document contradicts another is told its three
// answers, and that still true answers none of them; its reply is read for
// the first of its answer lines.
func TestAnUpkeepTurnOnAContradictionIsToldItsThreeAnswers(t *testing.T) {
	t.Parallel()

	message := upkeepMessage(doccheck.WriteRequest{
		Document: doccoverage.Document{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}},
		Head:     "abc", Finding: "it contradicts another document", Text: "# The queue\nNo queue.\n",
		Contradictions: []doccoverage.Contradiction{{Lower: "queue", Upper: "overview", LowerPassage: "No queue.", UpperPassage: "Every run is queued."}},
	})
	for _, want := range []string{"contradicts overview", "one of these three answers", "do not really disagree", `"They agree:"`, `"The other is wrong:"`, "marked as needing an update", `"Still true:" answers none of these`, "the contradiction stays"} {
		if !strings.Contains(message, want) {
			t.Errorf("the message does not say %q:\n%s", want, message)
		}
	}
	for _, tc := range []struct {
		reply, answer, why string
	}{
		{"I read both.\nThey agree: one speaks of runs, the other of documents.\n", upkeepAgree, "one speaks of runs, the other of documents."},
		{"I read both.\nThe other is wrong: the overview still names the old queue.\n", upkeepOtherWrong, "the overview still names the old queue."},
		{"Still true: the supervisor part is out of date.\n", upkeepStillTrue, "the supervisor part is out of date."},
		{"Still true: it is right.\nThe other is wrong: no.\n", upkeepStillTrue, "it is right."},
		{"I could not tell.", "", ""},
	} {
		if answer, why := readUpkeepContradictionAnswer(tc.reply); answer != tc.answer || why != tc.why {
			t.Errorf("readUpkeepContradictionAnswer(%q) = %q, %q; want %q, %q", tc.reply, answer, why, tc.answer, tc.why)
		}
	}
}

// What a contradicted turn's reply comes to: only "They agree:" settles the
// contradiction, and a still true answer whose words blame the other document
// stays a plain still true, which settles nothing.
func TestAContradictedUpkeepReplyIsReadForItsAnswer(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, reply                  string
		stillTrue, agree, otherWrong bool
	}{
		{"they agree", "They agree: one speaks of runs, the other of documents.\n", true, true, false},
		{"the other is wrong", "The other is wrong: the overview names the old queue.\n", false, false, true},
		{"still true blaming the other", "Still true: the supervisor part is out of date, not this guide.\n", true, false, false},
		{"no answer", "I could not settle it.\n", false, false, false},
	} {
		var written doccheck.Written
		written.StillTrue, written.Reason = readUpkeepReply(tc.reply)
		readUpkeepContradictionReply(&written, tc.reply)
		if written.StillTrue != tc.stillTrue || written.Agree != tc.agree || written.OtherWrong != tc.otherWrong {
			t.Errorf("%s: read %+v; want still true %v, agree %v, other wrong %v", tc.name, written, tc.stillTrue, tc.agree, tc.otherWrong)
		}
	}
}

// A turn on a document too large to hand whole is handed the part found
// untrue instead, and told to revise one section of it by heading.
func TestAnUpkeepTurnOnALargeDocumentIsHandedOnePart(t *testing.T) {
	t.Parallel()

	document := doccoverage.Document{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}
	whole := "---\nid: queue\nkind: design\n---\n# The queue\n\n" + strings.Repeat("Ordering text.\n", 6000) + "## Recovery\n\nIt retries.\n"
	message := upkeepMessage(doccheck.WriteRequest{
		Document: document, Head: "abc", Finding: "recovery no longer retries", Text: whole, Change: "+two\n",
		Part: &doccheck.WritePart{Index: 2, Count: 2, First: "Recovery", Last: "Recovery", Text: "## Recovery\n\nIt retries.\n", Sections: []string{"Recovery"}},
	})
	for _, want := range []string{"Document upkeep: queue", "part 2 of 2, the section \"Recovery\"", `in "section"`, `these headings, whose whole section is in the part below: "Recovery"`, "It retries.", "+two", "recovery no longer retries", "Still true:", "Size of queue:"} {
		if !strings.Contains(message, want) {
			t.Errorf("the message does not say %q:\n%.3000s", want, message)
		}
	}
	if strings.Contains(message, "Ordering text.") || strings.Contains(message, "The document, whole") {
		t.Errorf("the message hands the whole document rather than the part:\n%.3000s", message)
	}
}

// The upkeep turn is handed its document with the document's level, its size
// against its limit, the room left and the chain above it, and is told to split
// rather than add where less than a tenth of the limit is left.
func TestAnUpkeepTurnIsHandedItsDocumentsSize(t *testing.T) {
	t.Parallel()

	document := doccoverage.Document{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}
	text := "---\nid: queue\nkind: design\nparent: merge-queue\n---\n# The queue\n\nPart of: overview > merge-queue\n\nIt orders by one.\n"
	message := upkeepMessage(doccheck.WriteRequest{Document: document, Text: text})
	want := "Size of queue: level 2, 63 of its 61,440 byte limit below the header, 61,377 bytes left. Above it: overview > merge-queue."
	if !strings.Contains(message, want) || strings.Index(message, want) > strings.Index(message, "It orders by one.") {
		t.Errorf("the message does not hand the document with its size line %q ahead of it:\n%s", want, message)
	}
	if strings.Contains(message, "split rather than add") {
		t.Errorf("a document with room was told to split:\n%s", message)
	}
	crowded := upkeepMessage(doccheck.WriteRequest{Document: document, Text: "---\nid: queue\nkind: design\n---\n# The queue\n\n" + strings.Repeat("a", 58<<10) + "\n"})
	if !strings.Contains(crowded, "split rather than add") {
		t.Errorf("a document within a tenth of its limit was not told to split rather than add:\n%.600s", crowded)
	}
}

// While epic mode is on, a writing turn is told what keeps its document inside
// the open epics: the member to name in "answers", or that the covers it keeps
// already reach a member's code.
func TestAnUpkeepTurnIsToldWhatKeepsItsDocumentInsideTheEpics(t *testing.T) {
	t.Parallel()

	document := doccoverage.Document{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}
	answered := upkeepMessage(doccheck.WriteRequest{Document: document, Inside: maystart.Inside{Answered: []string{"yoyodyne-e1.1"}}})
	if !strings.Contains(answered, `Put yoyodyne-e1.1 in "answers"`) {
		t.Errorf("a document inside by what it answers was not told to name it:\n%s", answered)
	}
	covered := upkeepMessage(doccheck.WriteRequest{Document: document, Inside: maystart.Inside{Answered: []string{"yoyodyne-e1.1"}, Covered: []string{"yoyodyne-e1.2"}}})
	if strings.Contains(covered, `in "answers"`) || !strings.Contains(covered, `code yoyodyne-e1.2 changes. Leave "covers" out`) {
		t.Errorf("a document inside by its covered code was not told to keep its covers:\n%s", covered)
	}
	person := upkeepMessage(doccheck.WriteRequest{Document: document, ForPerson: true})
	if !strings.Contains(person, "A person asked for this revision with yoyo document update") || strings.Contains(person, "or the revision is refused") {
		t.Errorf("a turn a person's command asked for was not told epic mode does not refuse it:\n%s", person)
	}
}

// A revision epic mode refused, of a document the scheduled pass chose as
// inside, is reported to the architect at warning as a fault in that choosing,
// naming the document, the member it was chosen for and the refusal's words.
func TestARefusedUpkeepRevisionIsReportedToTheArchitect(t *testing.T) {
	t.Parallel()

	refused := doccheck.RefusedWrite{
		Document:  doccoverage.Document{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md"},
		ChosenFor: []string{"yoyodyne-e1.1"},
		Refusal:   "Epic mode is on, and queue names no open epic or member of one in \"answers\".",
		Check:     doccheck.Check{ID: "document-check-1"},
	}
	reported, err := refusedUpkeepReport(refused, "yoyodyne", "yoyodyne", time.Now())
	if err != nil {
		t.Fatalf("refusedUpkeepReport() error = %v", err)
	}
	if err := reported.Validate(); err != nil {
		t.Fatalf("the report is not one the record accepts: %v", err)
	}
	if reported.For != domain.RoleArchitect || reported.Severity != report.SeverityWarning || reported.Role != report.HarnessReporter || reported.RunID != "document-upkeep-refused:document-check-1" {
		t.Fatalf("report = %+v; want a warning from the harness for the architect", reported)
	}
	for _, want := range []string{"queue (The queue, docs/designs/queue.md)", "for yoyodyne-e1.1", "fault in how it chose the document", "stays due", refused.Refusal} {
		if !strings.Contains(reported.Message, want) {
			t.Errorf("the report does not say %q:\n%s", want, reported.Message)
		}
	}
}

// A writing turn on a document whose header does not say whether it is built
// is told to set built in its revision, or to give it on a line of its own
// where it finds the document still true, and that line is read.
func TestAnUpkeepTurnIsToldToSayWhetherItsDocumentIsBuilt(t *testing.T) {
	t.Parallel()

	document := doccoverage.Document{ID: "queue", Title: "The queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}
	message := upkeepMessage(doccheck.WriteRequest{Document: document})
	if !strings.Contains(message, `Set "built" in the revision you write`) || !strings.Contains(message, `beginning "Built:"`) {
		t.Errorf("a document missing built was not told to set it:\n%s", message)
	}
	document.Built = "built"
	if message := upkeepMessage(doccheck.WriteRequest{Document: document}); strings.Contains(message, `"built"`) {
		t.Errorf("a document whose header says was told to set built:\n%s", message)
	}
	if built := readUpkeepBuilt("I read the code.\nStill true: it orders by age.\nBuilt: Partly built\n"); built != "partly built" {
		t.Fatalf("readUpkeepBuilt() = %q", built)
	}
	if built := readUpkeepBuilt("Still true: it orders by age.\n"); built != "" {
		t.Fatalf("readUpkeepBuilt() = %q with no built line", built)
	}
}

// A writing turn the provider declined for a closed usage limit carries the
// refusal the scheduled pass stops at, with the limit and when it lifts; any
// other failure carries none.
func TestAnUpkeepTurnDeclinedForAUsageLimitCarriesTheRefusal(t *testing.T) {
	t.Parallel()

	resets := time.Date(2026, 12, 27, 6, 0, 0, 0, time.UTC)
	declined := errors.Join(fmt.Errorf("Architect backend failed: weekly limit"), &chat.CapacityRefusal{Limit: backend.UsageLimit{Kind: "seven_day", ResetsAt: resets}})
	if !errors.Is(declined, chat.ErrProviderCapacity) {
		t.Fatal("a capacity refusal is not read as chat.ErrProviderCapacity")
	}
	var closed *doccheck.UsageLimitClosed
	if !errors.As(upkeepLimitClosed(declined), &closed) || closed.Kind != "seven_day" || !closed.ResetsAt.Equal(resets) {
		t.Fatalf("upkeepLimitClosed() = %+v; want the seven_day limit lifting at %s", closed, resets)
	}
	if got := upkeepLimitClosed(errors.New("Architect backend failed: exit status 1")); got != nil {
		t.Fatalf("upkeepLimitClosed() of an ordinary failure = %v; want nil", got)
	}
}
