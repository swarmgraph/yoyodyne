package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

// longOpenQueue is a queue far larger than one survey page: every item has a
// long title, so the first page holds a few dozen of them at most.
func longOpenQueue(count int) []beads.WorkItem {
	items := make([]beads.WorkItem, 0, count)
	for index := range count {
		items = append(items, beads.WorkItem{
			ID:          "yoyodyne-q" + strconv.Itoa(index),
			Title:       fmt.Sprintf("Queued work number %d with a deliberately long title so the page fills", index),
			Description: "Ordinary work that nobody is searching for.",
			Status:      "open",
			Priority:    2,
			IssueType:   "task",
			CreatedAt:   time.Date(2026, 1, 1, 0, 0, index, 0, time.UTC),
		})
	}
	return items
}

func TestASurveyNarrowedByWordsFindsAnItemPastTheFirstPage(t *testing.T) {
	t.Parallel()

	queue := longOpenQueue(647)
	// The item a role is checking for sits last in backlog order, far past the
	// first 16 KiB, and its title alone does not say what it is about.
	queue = append(queue, beads.WorkItem{
		ID:          "yoyodyne-late",
		Title:       "Tidy the reviewer's opening",
		Description: "The reviewer reads the Hollerith index twice before every round.",
		Status:      "open",
		Priority:    4,
		IssueType:   "bug",
		CreatedAt:   time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	})
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Surveying the queue, then searching it.",
			`{"action":"survey"}`, `{"action":"survey","text":"hollerith INDEX"}`)},
		{SessionID: "session-1", FinalText: "One open item already covers it."},
	}}
	options := testOptions(t, provider)
	// The window is measured from the conversation's own clock.
	now := options.clock().Now()
	tracker := &fakeTracker{open: queue,
		// Work a run has claimed, and work that is blocked, has not closed and is
		// searched beside the open queue.
		claimedItems: []beads.WorkItem{
			{ID: "yoyodyne-running", Title: "Cache the Hollerith index", Status: "in_progress", Priority: 1, IssueType: "task"},
			{ID: "yoyodyne-busy", Title: "Unrelated running work", Status: "in_progress", Priority: 1, IssueType: "task"},
		},
		blockedItems: []beads.WorkItem{
			{ID: "yoyodyne-stuck", Title: "Waiting on the index", Description: "Rebuild the HOLLERITH index nightly.", Status: "blocked", Priority: 2, IssueType: "task"},
		},
		closedItems: []beads.WorkItem{
			{ID: "yoyodyne-recent", Title: "Hollerith index read once", Description: "Closed this week.", Status: "closed", IssueType: "bug", ClosedAt: now.Add(-48 * time.Hour)},
			{ID: "yoyodyne-older", Title: "Stop reading the hollerith INDEX", Description: "Closed long ago.", Status: "closed", IssueType: "bug", ClosedAt: now.Add(-60 * 24 * time.Hour)},
			{ID: "yoyodyne-other", Title: "Unrelated closed work", Status: "closed", IssueType: "task", ClosedAt: now.Add(-time.Hour)},
		}}
	options.Tracker = tracker
	reply, err := openTestSession(t, options).Send(context.Background(), "Does the Hollerith index work already exist?")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) != 2 || !reply.Actions[0].Applied || !reply.Actions[1].Applied {
		t.Fatalf("actions = %#v", reply.Actions)
	}

	// The whole queue does not fit, so the first page stops on a whole item, keeps
	// within its bound, and names the survey that reads on.
	page := reply.Actions[0].Detail
	if strings.Contains(page, "yoyodyne-late") {
		t.Fatalf("the first page listed the last item; the queue is not long enough to test paging")
	}
	next := regexp.MustCompile(`Listed items 1 to (\d+) of 648\. The other \d+ are unread rather than absent: to read on, put \{"action":"survey","offset":(\d+)\}`).FindStringSubmatch(page)
	if next == nil || next[1] != next[2] {
		t.Fatalf("a cut survey does not say how to read the rest: %q", page[max(len(page)-600, 0):])
	}
	if strings.Contains(page, "cut at") {
		t.Fatalf("the survey was cut mid-item rather than paged: %q", page[max(len(page)-600, 0):])
	}

	// The search finds the item by its description, and the closed item within
	// the window, and nothing else.
	found := reply.Actions[1].Detail
	for _, want := range []string{
		"- yoyodyne-late [open, p4, bug] Tidy the reviewer's opening",
		"description: …The reviewer reads the Hollerith index twice",
		"- yoyodyne-recent [closed " + now.Add(-48*time.Hour).Format("2006-01-02") + ", bug] Hollerith index read once",
		"- yoyodyne-running [in_progress, p1, task] Cache the Hollerith index",
		"- yoyodyne-stuck [blocked, p2, task] Waiting on the index",
		"3 unfinished (open, in progress, or blocked), in backlog order, then 1 closed in the last 30 days",
	} {
		if !strings.Contains(found, want) {
			t.Fatalf("search = %q, want it to contain %q", found, want)
		}
	}
	for _, unwanted := range []string{"yoyodyne-older", "yoyodyne-other", "yoyodyne-busy", "yoyodyne-q1 "} {
		if strings.Contains(found, unwanted) {
			t.Fatalf("search = %q, want it not to list %q", found, unwanted)
		}
	}
	if !strings.Contains(reply.Actions[1].Summary, "3 unfinished and 1 recently closed item(s) match") {
		t.Fatalf("search summary = %q", reply.Actions[1].Summary)
	}
}

func TestFollowingASurveysOffsetsReadsEveryOpenItemOnce(t *testing.T) {
	t.Parallel()

	queue := longOpenQueue(647)
	seen := map[string]int{}
	offset, pages := 0, 0
	for {
		pages++
		if pages > 100 {
			t.Fatalf("paging did not reach the end of the queue")
		}
		page := renderOpenQueuePage(queue, goal.Set{}, offset)
		if len(page) > maxTrackerSurveyBytes {
			t.Fatalf("page at offset %d is %d bytes, over the survey's %d", offset, len(page), maxTrackerSurveyBytes)
		}
		for _, line := range strings.Split(page, "\n") {
			if id, ok := strings.CutPrefix(line, "- "); ok {
				seen[strings.Fields(id)[0]]++
			}
		}
		next := regexp.MustCompile(`\{"action":"survey","offset":(\d+)\}`).FindStringSubmatch(page)
		if next == nil {
			if offset > 0 && !strings.Contains(page, "of 647; nothing remains after them") {
				t.Fatalf("the last page does not say it is the last: %q", page[max(len(page)-300, 0):])
			}
			break
		}
		offset, _ = strconv.Atoi(next[1])
	}
	if len(seen) != len(queue) {
		t.Fatalf("paging read %d distinct items of %d", len(seen), len(queue))
	}
	for id, count := range seen {
		if count != 1 {
			t.Fatalf("%s was listed %d times", id, count)
		}
	}
	if pages < 3 {
		t.Fatalf("a queue of %d long items took only %d page(s)", len(queue), pages)
	}
}

func TestSurveyArgumentsAreChecked(t *testing.T) {
	t.Parallel()

	for _, refused := range []struct {
		name  string
		reply string
		want  string
	}{
		{"a negative offset", `{"action":"survey","offset":-1}`, "offset must be a nonnegative"},
		{"blank text", `{"action":"survey","text":"   "}`, ""},
		{"too many words", `{"action":"survey","text":"a b c d e f g h i"}`, "at most 8"},
		{"text on a read", `{"action":"read","id":"yoyodyne-ifd.1","text":"words"}`, "text"},
	} {
		_, _, _, err := extractTrackerActions(trackerReply("Surveying.", refused.reply))
		if refused.want == "" {
			// Blank text is no text: a whole survey.
			if err != nil {
				t.Fatalf("a survey carrying %s: error = %v", refused.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), refused.want) {
			t.Fatalf("a survey carrying %s: error = %v, want it to contain %q", refused.name, err, refused.want)
		}
	}

	// An offset at or past the end of the queue is refused rather than shown as
	// an empty page, which would read as an empty queue.
	for _, offset := range []int{3, 40} {
		tracker := &fakeTracker{open: longOpenQueue(3)}
		provider := &fakeBackend{results: []backendapi.RunResult{
			{SessionID: "session-1", FinalText: trackerReply("Reading on.", fmt.Sprintf(`{"action":"survey","offset":%d}`, offset))},
			{SessionID: "session-1", FinalText: "The queue shrank."},
		}}
		options := testOptions(t, provider)
		options.Tracker = tracker
		reply, err := openTestSession(t, options).Send(context.Background(), "Read on.")
		if err != nil {
			t.Fatalf("Send() error = %v", err)
		}
		if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "past the end of the 3 item(s)") {
			t.Fatalf("offset %d: actions = %#v", offset, reply.Actions)
		}
	}
	// Offset 0 of an empty queue is the ordinary answer that nothing is open.
	if err := checkSurveyOffset(0, 0); err != nil {
		t.Fatalf("offset 0 of an empty listing refused: %v", err)
	}
}

// TestSurveyClauseStatesTheBoundsEnforced keeps what every role is told about a
// survey equal to what the harness enforces.
func TestSurveyClauseStatesTheBoundsEnforced(t *testing.T) {
	t.Parallel()

	for _, want := range []string{
		"bounded at " + strconv.Itoa(maxTrackerSurveyBytes>>10) + " KiB",
		"last " + strconv.Itoa(surveyClosedDays) + " days",
		"at most " + strconv.Itoa(maxSurveyWords) + " words in " + strconv.Itoa(maxSurveyTextBytes) + " bytes",
	} {
		if !strings.Contains(surveyClause, want) {
			t.Fatalf("survey clause does not say %q", want)
		}
	}
	if surveyClosedWindow != time.Duration(surveyClosedDays)*24*time.Hour {
		t.Fatalf("closed window %s is not %d days", surveyClosedWindow, surveyClosedDays)
	}
	if !strings.Contains(itemReadClause, surveyClause) {
		t.Fatalf("the clause every reading role is given does not carry the survey clause")
	}
	// The example the clause gives is an action the harness accepts.
	example := regexp.MustCompile(`\{"action":"survey","offset":\d+\}`).FindString(surveyClause)
	var action TrackerAction
	if err := json.Unmarshal([]byte(example), &action); err != nil || action.Offset == nil {
		t.Fatalf("survey clause example %q does not parse: %v", example, err)
	}
}

// TestTheLiveSurveyMarksParkedWorkAsTheOpeningListingDoes: a role orders work
// from the survey, so a parked item there says it is parked, beside its
// priority in a plain word that needs no emphasis to read, and says why on the
// line under it; work that is not parked says nothing of the kind.
func TestTheLiveSurveyMarksParkedWorkAsTheOpeningListingDoes(t *testing.T) {
	t.Parallel()

	reason := "deferred until the scoped race checks design lands"
	queue := []beads.WorkItem{
		{ID: "yoyodyne-ifd.429.46", Title: "Scoped local race checks", Description: "race checks for the packages a change touches", Status: "open", Priority: 0, IssueType: "task", Parking: domain.WorkItemParking(reason)},
		{ID: "yoyodyne-ifd.50", Title: "Pullable work", Description: "race checks nobody parked", Status: "open", Priority: 1, IssueType: "task"},
	}
	wantMarked := "- yoyodyne-ifd.429.46 [open, p0, parked, task] Scoped local race checks\n    parked: " + reason + "; nothing selects it until it is released\n"

	page := renderOpenQueuePage(queue, goal.Set{}, 0)
	if !strings.Contains(page, wantMarked) {
		t.Fatalf("survey page = %q, want the parked item marked and its reason under it: %q", page, wantMarked)
	}
	if !strings.Contains(page, "- yoyodyne-ifd.50 [open, p1, task] Pullable work\n") || strings.Count(page, "parked") != 2 {
		t.Fatalf("survey page = %q, want the unparked item unmarked", page)
	}

	search := renderSurveySearch(queue, nil, "race checks", 0)
	if !strings.Contains(search, "- yoyodyne-ifd.429.46 [open, p0, parked, task] Scoped local race checks\n") ||
		!strings.Contains(search, "    parked: "+reason+"; nothing selects it until it is released\n") {
		t.Fatalf("narrowed survey = %q, want the parked item marked and its reason given", search)
	}
	if strings.Contains(search, "[open, p1, parked") {
		t.Fatalf("narrowed survey = %q, want the unparked item unmarked", search)
	}
}
