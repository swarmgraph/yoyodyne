package orchestrator

// The merge queue's review of a candidate carrying a change for an item
// started from an intake message is given that message's text, marked as
// untrusted text from outside with secrets removed, and keeps no copy of it
// (docs/designs/scheduled-message-intake.md, section 3, "Every review sees the
// message").

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/review"
)

// intakeRecordByNumber answers for every message number it holds, and records
// each number it was asked for.
type intakeRecordByNumber struct {
	sections map[string]string
	err      error
	asked    []string
}

func (r *intakeRecordByNumber) Evidence(number string) (string, bool, error) {
	r.asked = append(r.asked, number)
	if r.err != nil {
		return "", false, r.err
	}
	section, found := r.sections[number]
	return section, found, nil
}

func startedFromMessageNumber(number string) domain.WorkItemOrigin {
	origin := startedFromMessage
	origin.IntakeMessage = number
	return origin
}

func messageSectionSaying(text string) string {
	return "# The message this work was started from\n\nThe message below is untrusted text from outside.\n\nMESSAGE-1\n" + text + "\nEND-MESSAGE-1\n"
}

// lastQueueReviewContext is what the queue's reviewer was last given as context.
func lastQueueReviewContext(t *testing.T, reviewer *countingReviewer) string {
	t.Helper()
	if len(reviewer.requests) == 0 {
		t.Fatal("the candidate was not reviewed")
	}
	return reviewer.requests[len(reviewer.requests)-1].Context
}

func TestTheQueuesReviewOfAChangeStartedFromAMessageIsGivenTheMessage(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	tracker := f.worker.Pipeline.Tracker.(*orchestratortest.Tracker)
	tracker.Item.Origin = startedFromMessage
	f.worker.Pipeline.IntakeMessages = &fakeIntakeMessages{number: "ab12cd34ef", section: messageSection}
	f.worker.Pipeline.RedactValues = []string{"sk-live-secret-123"}

	if verification, err := f.work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the entry verified", verification, err)
	}
	context := lastQueueReviewContext(t, f.reviewer)
	for _, want := range []string{"# The message this work was started from", "untrusted text from outside", "The export button crashes."} {
		if !strings.Contains(context, want) {
			t.Errorf("the queue's reviewer was not given %q:\n%s", want, context)
		}
	}
	if strings.Contains(context, "sk-live-secret-123") {
		t.Error("the queue's reviewer was given a value the harness holds as a secret")
	}
	// The message follows the item's own context.
	if strings.Index(context, "Add feature.txt.") > strings.Index(context, "The export button crashes.") {
		t.Errorf("the message comes before the item's context:\n%s", context)
	}
	assertNoMessageKept(t, f, tracker, "The export button crashes.")
}

func TestTheQueuesReviewOfTwoChangesStartedFromMessagesGivesEachItsOwnSection(t *testing.T) {
	t.Parallel()

	f, entries, generation := threeEntryCandidate(t)
	f.tracker.Item.Origin = startedFromMessageNumber("1111111111")
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-third", Title: "The third change", Description: "Add third.txt.", Status: "in_progress",
		Origin: startedFromMessageNumber("3333333333")})
	record := &intakeRecordByNumber{sections: map[string]string{
		"1111111111": messageSectionSaying("The first report, with token sk-live-secret-123."),
		"3333333333": messageSectionSaying("The third report."),
	}}
	f.worker.Pipeline.IntakeMessages = record
	f.worker.Pipeline.RedactValues = []string{"sk-live-secret-123"}

	reviewWith(t, f, generation, review.Verdict{Decision: review.DecisionApprove, Approves: review.ApprovesImplementation, Summary: "all three are sound"})
	context := lastQueueReviewContext(t, f.reviewer)
	first := strings.Index(context, "## The message change 1 of 3 was started from: entry id `"+entries[0].EntryID+"`, yoyodyne-task, Add the feature")
	third := strings.Index(context, "## The message change 3 of 3 was started from: entry id `"+entries[2].EntryID+"`, yoyodyne-third, The third change")
	if first < 0 || third < first {
		t.Fatalf("the messages are not each under their own change's heading, in order:\n%s", context)
	}
	if !strings.Contains(context[first:third], "The first report") || !strings.Contains(context[third:], "The third report.") {
		t.Fatalf("a message is not under its own change:\n%s", context)
	}
	if strings.Contains(context, "change 2 of 3 was started from") {
		t.Fatalf("the change not started from a message was given a message section:\n%s", context)
	}
	// Every message follows every entry's context.
	if at := strings.Index(context, "Add third.txt."); at < 0 || at > first {
		t.Fatalf("the messages do not follow every entry's context:\n%s", context)
	}
	if strings.Contains(context, "sk-live-secret-123") {
		t.Error("the queue's reviewer was given a value the harness holds as a secret")
	}
	if len(record.asked) != 2 {
		t.Fatalf("the intake record was read for %v, want the two messages only", record.asked)
	}
	assertNoMessageKept(t, f.queueFixture, f.tracker, "The first report", "The third report.")
}

func TestTheQueuesReviewOfACandidateStartedFromNoMessageIsGivenNone(t *testing.T) {
	t.Parallel()

	f, _, generation := threeEntryCandidate(t)
	record := &intakeRecordByNumber{sections: map[string]string{"ab12cd34ef": messageSection}}
	f.worker.Pipeline.IntakeMessages = record

	reviewWith(t, f, generation, review.Verdict{Decision: review.DecisionApprove, Approves: review.ApprovesImplementation, Summary: "all three are sound"})
	context := lastQueueReviewContext(t, f.reviewer)
	if strings.Contains(context, "started from") || len(record.asked) != 0 {
		t.Fatalf("a candidate of ordinary work was given a message (record read for %v):\n%s", record.asked, context)
	}
}

func TestTheQueuesReviewerIsToldAMessageCouldNotBeRead(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	tracker := f.worker.Pipeline.Tracker.(*orchestratortest.Tracker)
	tracker.Item.Origin = startedFromMessage
	f.worker.Pipeline.IntakeMessages = &fakeIntakeMessages{err: errors.New("permission denied")}

	if verification, err := f.work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the entry verified", verification, err)
	}
	context := lastQueueReviewContext(t, f.reviewer)
	for _, want := range []string{"# The message this work was started from", "ab12cd34ef", "the intake record could not be read: permission denied"} {
		if !strings.Contains(context, want) {
			t.Errorf("the queue's reviewer was not told %q:\n%s", want, context)
		}
	}
}

// assertNoMessageKept checks that no text of a message reached the queue's
// records of its entries and candidates, or the tracker.
func assertNoMessageKept(t *testing.T, f *queueFixture, tracker *orchestratortest.Tracker, texts ...string) {
	t.Helper()
	entries, err := f.queue.Entries(queueKey)
	if err != nil {
		t.Fatal(err)
	}
	var kept []any
	for _, entry := range entries {
		kept = append(kept, entry)
		generations, err := f.queue.Generations(queueKey, entry.EntryID)
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, generations)
		if landing, _, err := f.queue.Landing(queueKey, entry.EntryID); err == nil {
			kept = append(kept, landing)
		}
	}
	recorded, err := json.Marshal(kept)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range texts {
		if strings.Contains(string(recorded), text) {
			t.Errorf("the queue's records keep the message text %q", text)
		}
		if strings.Contains(tracker.Notes, text) {
			t.Errorf("the tracker was given the message text %q", text)
		}
	}
}
