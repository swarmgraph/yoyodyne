package report

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/workref"
)

const thirdID = "report-00000000000000000000000000000003"

func handledAs(reportID, reason string, requests ...Request) Handling {
	return Handling{
		SchemaVersion: HandlingSchemaVersion, ReportID: reportID, Role: domain.RoleProductManager,
		RunID: "chat-1", ProductID: "yoyodyne", RepositoryID: "yoyodyne", Reason: reason,
		Requests: requests, RecordedAt: repeatClock.Add(30 * time.Minute),
	}
}

// One handled report on the item, answered by an admitted item, and three
// filings on the same item: one saying the same thing in other numbers, one
// saying it and more, and one about something else.
func TestMatchHandledTellsARepeatFromAnAdditionAndFromSomethingElse(t *testing.T) {
	t.Parallel()
	handledReport := standingReport(standingID, SeverityWarning, "the tracker stalled for 41 seconds on run run-1111", repeatClock)
	in := Matching{
		Reports:   []Report{handledReport},
		Handlings: []Handling{handledAs(standingID, "admitted as work", Request{Request: "fix the stall", Admitted: "yoyodyne-stall"})},
	}

	repeat := standingReport(otherID, SeverityNote, "the tracker stalled for 93 seconds on run run-2222", repeatClock.Add(time.Hour))
	if got := MatchHandled(repeat, "", in); got.ReportID != standingID || got.Adds || got.Named {
		t.Fatalf("a repeat of a handled report = %#v", got)
	}

	adds := standingReport(otherID, SeverityWarning, "the tracker stalled for 93 seconds on run run-2222, and the next pull timed out", repeatClock.Add(time.Hour))
	if got := MatchHandled(adds, "", in); got.ReportID != standingID || !got.Adds {
		t.Fatalf("a report adding to a handled report = %#v", got)
	}
	louder := repeat
	louder.Severity = SeverityCritical
	if got := MatchHandled(louder, "", in); got.ReportID != standingID || !got.Adds {
		t.Fatalf("the same report at a higher severity = %#v", got)
	}

	unrelated := standingReport(otherID, SeverityWarning, "a test server was left running", repeatClock.Add(time.Hour))
	if got := MatchHandled(unrelated, "", in); got.Found() {
		t.Fatalf("an unrelated report on the same item = %#v", got)
	}
}

func TestMatchHandledLooksOnlyAtTheItemAndTheItemsItsHandlingNamed(t *testing.T) {
	t.Parallel()
	handledReport := standingReport(standingID, SeverityWarning, "the check stage limit is too short", repeatClock)
	in := Matching{
		Reports:   []Report{handledReport},
		Handlings: []Handling{handledAs(standingID, "covered", Request{Request: "raise the limit", CoveredBy: "yoyodyne-limit"})},
	}
	elsewhere := standingReport(otherID, SeverityWarning, "the check stage limit is too short", repeatClock.Add(time.Hour))
	elsewhere.WorkItemID = "yoyodyne-unrelated"
	if got := MatchHandled(elsewhere, "", in); got.Found() {
		t.Fatalf("a report on an unrelated item was matched: %#v", got)
	}
	// The item the handling named is about the same fact.
	elsewhere.WorkItemID = "yoyodyne-limit"
	if got := MatchHandled(elsewhere, "", in); got.ReportID != standingID || got.Adds {
		t.Fatalf("a report on the item the handling named = %#v", got)
	}
	// A reason naming an item counts where no request was mapped.
	referenced := Matching{Reports: in.Reports, Handlings: []Handling{handledAs(standingID, "already fixed by yoyodyne-fix")}}
	referenced.Handlings[0].References = []workref.Reference{{ID: "yoyodyne-fix", Start: 17, End: 29}}
	elsewhere.WorkItemID = "yoyodyne-fix"
	if got := MatchHandled(elsewhere, "", referenced); got.ReportID != standingID {
		t.Fatalf("a report on the item the reason named = %#v", got)
	}
	// Another addressee, an unhandled report, and a filing with no item match nothing.
	other := elsewhere
	other.For = domain.RoleArchitect
	if got := MatchHandled(other, "", referenced); got.Found() {
		t.Fatalf("a report for another addressee = %#v", got)
	}
	if got := MatchHandled(elsewhere, "", Matching{Reports: in.Reports}); got.Found() {
		t.Fatalf("an unhandled report = %#v", got)
	}
	noItem := elsewhere
	noItem.WorkItemID = ""
	if got := MatchHandled(noItem, "", referenced); got.Found() {
		t.Fatalf("a filing with no item = %#v", got)
	}
}

func TestMatchHandledAcceptsANamedReportOnlyFromTheRunsList(t *testing.T) {
	t.Parallel()
	handledReport := standingReport(standingID, SeverityWarning, "the tracker stalled", repeatClock)
	in := Matching{Reports: []Report{handledReport}, Handlings: []Handling{handledAs(standingID, "admitted")}}
	worded := standingReport(otherID, SeverityWarning, "in other words, the store would not answer", repeatClock.Add(time.Hour))
	if got := MatchHandled(worded, standingID, in); got.Found() {
		t.Fatalf("a name not on the run's list = %#v", got)
	}
	in.Offered = []string{standingID}
	if got := MatchHandled(worded, standingID, in); got.ReportID != standingID || !got.Named || got.Adds {
		t.Fatalf("a named handled report = %#v", got)
	}
}

func TestAnswerSaysNamesTheItemThatAnswersTheReport(t *testing.T) {
	t.Parallel()
	handling := handledAs(standingID, "admitted as work", Request{Request: "fix the stall", Admitted: "yoyodyne-stall"})
	if says := AnswerSays(handling, time.UTC); !strings.HasPrefix(says, "answered by yoyodyne-stall, handled by the Lead Product Manager at 22:32 UTC on Nov 27, 2026: admitted as work") {
		t.Fatalf("AnswerSays = %q", says)
	}
	if says := AnswerSays(handledAs(standingID, "not worth doing"), time.UTC); !strings.Contains(says, "naming no item: not worth doing") {
		t.Fatalf("AnswerSays with no item = %q", says)
	}
	added := standingReport(otherID, SeverityWarning, "more", repeatClock)
	added.Earlier = standingID
	line := EarlierLine(added, Handled([]Handling{handling}), time.UTC)
	if !strings.Contains(line, "adds to "+standingID+", already answered by yoyodyne-stall") {
		t.Fatalf("EarlierLine = %q", line)
	}
	if EarlierLine(standingReport(otherID, SeverityWarning, "more", repeatClock), nil, time.UTC) != "" {
		t.Fatal("a report adding to nothing has an earlier line")
	}
}

func TestAnsweredForListsTheRolesOwnAnsweredRepeatsOnTheItem(t *testing.T) {
	t.Parallel()
	handledReport := standingReport(standingID, SeverityWarning, "the tracker stalled", repeatClock)
	waiting := standingReport(thirdID, SeverityWarning, "a server was left running", repeatClock)
	handlings := []Handling{handledAs(standingID, "admitted", Request{Request: "fix it", Admitted: "yoyodyne-stall"})}
	answered := RepeatOf(standingReport(otherID, SeverityWarning, "the tracker stalled", repeatClock.Add(time.Hour)), standingID, false)
	answered.Answered = true
	unanswered := RepeatOf(standingReport(otherID, SeverityWarning, "a server was left running", repeatClock.Add(time.Hour)), thirdID, false)
	repeats := []Repeat{answered, answered, unanswered}

	text := AnsweredFor(domain.RoleDeveloper, "yoyodyne-one", []Report{handledReport, waiting}, handlings, repeats, time.UTC)
	if !strings.HasPrefix(text, "# Reports you filed on this item that were already answered") ||
		strings.Count(text, "- "+standingID+": the tracker stalled") != 1 || !strings.Contains(text, "answered by yoyodyne-stall") || strings.Contains(text, thirdID) {
		t.Fatalf("AnsweredFor = %q", text)
	}
	if AnsweredFor(domain.RoleReviewer, "yoyodyne-one", []Report{handledReport}, handlings, repeats, time.UTC) != "" {
		t.Fatal("another role was told of the developer's repeats")
	}
	if AnsweredFor(domain.RoleDeveloper, "yoyodyne-two", []Report{handledReport}, handlings, repeats, time.UTC) != "" {
		t.Fatal("a run on another item was told of this item's repeats")
	}
	line := RepeatLine([]Repeat{answered, unanswered}, time.UTC)
	if !strings.Contains(line, "repeated 2 times, 1 of them after it was handled") {
		t.Fatalf("RepeatLine = %q", line)
	}
}
