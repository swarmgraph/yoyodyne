package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// A survey is paged and can be narrowed by words. A queue of several hundred
// open items does not fit in one survey's bytes, so a survey lists from
// "offset" (a position in the listing, counting from zero) for as many whole
// items as fit and ends by naming the survey that reads on. "text" narrows the
// survey to the items whose title or description contains every word given,
// across the open queue and the work closed within surveyClosedWindow, which is
// what a role checks before admitting an item that may already exist.
const (
	// maxSurveyTextBytes and maxSurveyWords bound the words a survey is narrowed
	// by: a few distinctive words find an item, and a pasted paragraph matches
	// nothing.
	maxSurveyTextBytes = 200
	maxSurveyWords     = 8
	// surveyClosedWindow is how far back a narrowed survey reads closed work. A
	// duplicate admitted beside work that closed within the last month is the
	// case the search exists for; older closed work is what "distinct_from" and
	// the duplicate check at admission already answer.
	surveyClosedWindow = surveyClosedDays * 24 * time.Hour
	// maxSurveyHeaderBytes is what the account above the listing may take of a
	// page, so a page always has room to list items and to say how to read on.
	// Only the first page carries that account.
	maxSurveyHeaderBytes = maxTrackerSurveyBytes / 2
	// surveyTrailerReserve is kept free of items for the lines that say what the
	// page listed and which survey reads the rest.
	surveyTrailerReserve = 1 << 10
	// maxSurveyExcerptBytes bounds the piece of a description a narrowed survey
	// quotes where the title alone does not show why the item matched.
	maxSurveyExcerptBytes = 200
	// surveyClosedDays is surveyClosedWindow in the days surveyClause states; a
	// test keeps the clause and the constants equal.
	surveyClosedDays = 30
)

// surveyClause is what every role that may survey is told about paging and
// narrowing. It is carried inside itemReadClause, which every role with tracker
// read authority is given.
const surveyClause = `A survey is bounded at 16 KiB too. It lists whole items from "offset", a position in the listing counting from 0, and where items remain it ends by naming the next survey action, such as {"action":"survey","offset":60}; follow those offsets until nothing remains before concluding an item is not in the queue. To check whether an item already exists before admitting one, survey with "text": a few words, every one of which must appear in an item's title or description, ignoring case. A survey with "text" lists the matching unfinished items — open, in progress, or blocked, each with its status — in backlog order and then the matching items closed in the last 30 days, newest first, and pages with "offset" the same way. "text" takes at most 8 words in 200 bytes.`

// surveyWords is the lowercased words a survey's "text" names.
func surveyWords(text string) []string {
	return strings.Fields(strings.ToLower(text))
}

// validateSurveyText checks the words a survey is narrowed by, where it names
// any.
func validateSurveyText(text string) error {
	if text == "" {
		return nil
	}
	if len(text) > maxSurveyTextBytes {
		return fmt.Errorf("text is %d bytes; a survey is narrowed by at most %d bytes of words", len(text), maxSurveyTextBytes)
	}
	words := surveyWords(text)
	if len(words) == 0 {
		return errors.New("text names no words; leave it out to survey the whole open queue")
	}
	if len(words) > maxSurveyWords {
		return fmt.Errorf("text names %d words; a survey is narrowed by at most %d, every one of which must match", len(words), maxSurveyWords)
	}
	return nil
}

// surveyMatches reports an item whose title or description contains every word.
func surveyMatches(item beads.WorkItem, words []string) bool {
	haystack := strings.ToLower(item.Title + "\n" + item.Description)
	for _, word := range words {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

// surveyOffset is where a survey's listing starts.
func surveyOffset(action TrackerAction) int {
	if action.Offset == nil {
		return 0
	}
	return *action.Offset
}

// checkSurveyOffset refuses a position at or past the end of what the survey
// lists,
// so a role following an offset from a queue that has since shrunk is told so
// rather than shown an empty page that reads as an empty queue.
func checkSurveyOffset(offset, total int) error {
	if offset > 0 && offset >= total {
		return fmt.Errorf("offset %d is at or past the end of the %d item(s) this survey lists now; survey again from offset 0", offset, total)
	}
	return nil
}

// survey carries out one survey: the open queue from an offset, or the
// unfinished (open, in progress, or blocked) and recently closed items whose
// title or description contains the words given.
func (s *Session) survey(ctx context.Context, action TrackerAction, outcome *TrackerOutcome) {
	items, err := s.options.Tracker.List(ctx, openWorkItemStatus)
	if err != nil {
		outcome.fail(err)
		return
	}
	offset := surveyOffset(action)
	text := strings.TrimSpace(action.Text)
	if text == "" {
		if err := checkSurveyOffset(offset, len(items)); err != nil {
			outcome.fail(err)
			return
		}
		detail := renderOpenQueuePage(items, s.options.Goals, offset)
		// The stale state goes with the first page of the survey rather than into
		// a listing of its own, because the pass that corrects it is the pass that
		// takes a survey: a status left over from a stoppage that ended is
		// invisible in a listing of open work, since that status is exactly what
		// keeps the item out of it. A later page is about the listing only.
		if offset == 0 {
			detail += s.renderStaleBacklogState(ctx, items)
		}
		outcome.Detail = detail
		outcome.applied("surveyed the queue: %d open item(s) as the tracker holds it now", len(items))
		return
	}
	// Work a run has claimed or that is blocked has not closed either, and is
	// among the likeliest duplicates of what a role is about to admit, so the
	// search reads it beside the open queue.
	unfinished := append([]beads.WorkItem(nil), items...)
	for _, status := range []string{claimedWorkItemStatus, blockedWorkItemStatus} {
		listed, err := s.options.Tracker.List(ctx, status)
		if err != nil {
			outcome.fail(fmt.Errorf("list the %s work items to search them: %w", status, err))
			return
		}
		unfinished = append(unfinished, listed...)
	}
	closed, err := s.options.Tracker.List(ctx, closedWorkItemStatus)
	if err != nil {
		outcome.fail(fmt.Errorf("list the closed work items to search them: %w", err))
		return
	}
	open, recent := surveySearch(unfinished, closed, surveyWords(text), s.options.clock().Now())
	if err := checkSurveyOffset(offset, len(open)+len(recent)); err != nil {
		outcome.fail(err)
		return
	}
	outcome.Detail = renderSurveySearch(open, recent, text, offset)
	outcome.applied("searched the tracker for %q: %d unfinished and %d recently closed item(s) match", text, len(open), len(recent))
}

// surveySearch is the unfinished items, in backlog order, and the items closed
// within surveyClosedWindow of now, newest first, whose title or description
// contains every word.
func surveySearch(open, closed []beads.WorkItem, words []string, now time.Time) ([]beads.WorkItem, []beads.WorkItem) {
	var matchedOpen []beads.WorkItem
	for _, item := range open {
		if surveyMatches(item, words) {
			matchedOpen = append(matchedOpen, item)
		}
	}
	backlog.Sort(matchedOpen)
	since := now.Add(-surveyClosedWindow)
	var matchedClosed []beads.WorkItem
	for _, item := range closed {
		if item.ClosedAt.IsZero() || item.ClosedAt.Before(since) {
			continue
		}
		if surveyMatches(item, words) {
			matchedClosed = append(matchedClosed, item)
		}
	}
	slices.SortStableFunc(matchedClosed, func(a, b beads.WorkItem) int {
		return b.ClosedAt.Compare(a.ClosedAt)
	})
	return matchedOpen, matchedClosed
}

// renderOpenQueueEvidence is the first page of the open queue.
func renderOpenQueueEvidence(items []beads.WorkItem, goals goal.Set) string {
	return renderOpenQueuePage(items, goals, 0)
}

// renderOpenQueuePage is the open work the tracker holds now, from offset, which
// is what the product manager asked to survey. It is the same listing, in the
// same order, that the product context carries, so a survey taken
// mid-conversation can be read against the picture the conversation opened with
// rather than as a second, differently shaped account of the same queue.
func renderOpenQueuePage(items []beads.WorkItem, goals goal.Set, offset int) string {
	if len(items) == 0 {
		return "The tracker holds no open work items. That is an answer about the queue, not a tracker that could not be read.\n"
	}
	ordered := append([]beads.WorkItem(nil), items...)
	backlog.Sort(ordered)
	var header strings.Builder
	fmt.Fprintf(&header, "%d open work item(s), in backlog order: highest priority first, which is the order work is pulled in. Within one priority, items the Lead Product Manager placed first come first, earliest placement first, and each says so; the rest are oldest-admitted first, which is the harness's tie-break: nothing has decided which of those comes first.\n", len(items))
	if offset == 0 {
		// What the queue is for goes above the listing rather than after it,
		// because a survey of a long queue is paged: an account of the queue's
		// traceability that only a last page carried would be missed by a role
		// that read one page.
		header.WriteString(renderQueueAttribution(ordered, goals))
		var missingRelevant []string
		for _, item := range ordered {
			if len(item.RelevantGoals) == 0 {
				missingRelevant = append(missingRelevant, singleLine(item.Title, maxSurveyTitleBytes)+" ("+item.ID+")")
			}
		}
		if len(missingRelevant) > 0 {
			fmt.Fprintf(&header, "\nAdmitted items with no relevant goals recorded: %s.\n", namedItems(missingRelevant))
		}
		if untyped := untypedItems(ordered); len(untyped) > 0 {
			fmt.Fprintf(&header, "\nOpen items with no kind recorded, so the rework rate cannot count them as a bug fix or a feature: %s. Give each one with an update naming its kind, or the bug label.\n", namedItems(untyped))
		}
	} else {
		header.WriteString("What the queue is for, and which items lack a goal or a kind, is said on the first page, at offset 0.\n")
	}
	entries := make([]string, len(ordered))
	for index, item := range ordered {
		var entry strings.Builder
		// Parked work is marked beside its priority and says why under it, in the
		// words the opening listing uses (domain.WorkItemParking), because roles
		// order work from this survey and parked work is work no priority pulls.
		fmt.Fprintf(&entry, "- %s [%s, p%d%s, %s%s%s%s] %s\n",
			item.ID, item.Status, item.Priority, item.Parking.PriorityMarker(), item.IssueType, executorLabel(item.Executor), labelsLabel(item.Labels), originLabel(item.Origin),
			singleLine(item.Title, maxTrackerTitleBytes))
		if line := item.Parking.ListingLine(); line != "" {
			fmt.Fprintf(&entry, "    %s\n", line)
		}
		if placement := item.PlacedFirst(); placement != nil {
			fmt.Fprintf(&entry, "    %s\n", placement.Line())
		}
		fmt.Fprintf(&entry, "    relevant goals: %s\n", goals.DescribeRelevant(item.RelevantGoals))
		entries[index] = entry.String()
	}
	// The account is bounded on its own, and the listing starts on a line of
	// its own whether or not the account was cut.
	return renderSurveyPage(strings.TrimRight(boundText(header.String(), maxSurveyHeaderBytes), "\n")+"\n\n", entries, offset, surveyAgain(""))
}

// renderSurveySearch is the open and recently closed items that matched a
// narrowed survey, from offset.
func renderSurveySearch(open, closed []beads.WorkItem, text string, offset int) string {
	words := surveyWords(text)
	var header strings.Builder
	fmt.Fprintf(&header, "Items whose title or description contains every word of %q: %d unfinished (open, in progress, or blocked), in backlog order, then %d closed in the last %d days, newest first. Closed work older than that is not searched.\n\n", text, len(open), len(closed), surveyClosedDays)
	if len(open)+len(closed) == 0 {
		header.WriteString("Nothing matches. That is an answer about the tracker, not a tracker that could not be read; try fewer or different words before concluding the work is not there.\n")
		return header.String()
	}
	entries := make([]string, 0, len(open)+len(closed))
	for _, item := range open {
		entry := surveySearchEntry(item, fmt.Sprintf("%s, p%d%s, %s%s", item.Status, item.Priority, item.Parking.PriorityMarker(), item.IssueType, labelsLabel(item.Labels)), words)
		if line := item.Parking.ListingLine(); line != "" {
			entry += "    " + line + "\n"
		}
		entries = append(entries, entry)
	}
	for _, item := range closed {
		entries = append(entries, surveySearchEntry(item, fmt.Sprintf("closed %s, %s", item.ClosedAt.Format("2006-01-02"), item.IssueType), words))
	}
	return renderSurveyPage(header.String(), entries, offset, surveyAgain(text))
}

// surveySearchEntry is one matched item. Where its title does not carry every
// word, a piece of its description around the first word the title lacks is
// quoted, so the role can see why it matched without reading it.
func surveySearchEntry(item beads.WorkItem, state string, words []string) string {
	entry := fmt.Sprintf("- %s [%s] %s\n", item.ID, state, singleLine(item.Title, maxTrackerTitleBytes))
	title := strings.ToLower(item.Title)
	for _, word := range words {
		if strings.Contains(title, word) {
			continue
		}
		if excerpt := descriptionExcerpt(item.Description, word); excerpt != "" {
			entry += "    description: …" + excerpt + "…\n"
		}
		break
	}
	return entry
}

// descriptionExcerpt is up to maxSurveyExcerptBytes of description on one line,
// around the first place word appears in it.
func descriptionExcerpt(description, word string) string {
	flat := oneline.Bound(description, len(description))
	// Lowercasing can change a non-ASCII character's length, so the position is
	// kept inside the text it is used on.
	at := min(strings.Index(strings.ToLower(flat), word), len(flat))
	if at < 0 {
		return ""
	}
	start := max(at-maxSurveyExcerptBytes/2, 0)
	for start > 0 && !utf8.RuneStart(flat[start]) {
		start--
	}
	return oneline.Bound(flat[start:], maxSurveyExcerptBytes)
}

// surveyAgain is the survey action that reads on from a position, with the same
// words where the survey was narrowed by some.
func surveyAgain(text string) func(offset int) string {
	return func(offset int) string {
		if text == "" {
			return fmt.Sprintf(`{"action":"survey","offset":%d}`, offset)
		}
		quoted, _ := json.Marshal(text)
		return fmt.Sprintf(`{"action":"survey","text":%s,"offset":%d}`, quoted, offset)
	}
}

// renderSurveyPage lists whole entries from offset for as many as fit under the
// survey's bound and the item count, at least one so that following the offsets
// always reaches the end, and says what it listed and how to read the rest.
func renderSurveyPage(header string, entries []string, offset int, next func(int) string) string {
	var rendered strings.Builder
	rendered.WriteString(header)
	budget := maxTrackerSurveyBytes - surveyTrailerReserve
	end := offset
	for end < len(entries) && end-offset < maxTrackerSurveyItems {
		if end > offset && rendered.Len()+len(entries[end]) > budget {
			break
		}
		rendered.WriteString(entries[end])
		end++
	}
	switch {
	case end < len(entries):
		fmt.Fprintf(&rendered, "\nListed items %d to %d of %d. The other %d are unread rather than absent: to read on, put %s in your next yoyodyne-tracker block.\n",
			offset+1, end, len(entries), len(entries)-(end-offset), next(end))
	case offset > 0:
		fmt.Fprintf(&rendered, "\nListed items %d to %d of %d; nothing remains after them.\n", offset+1, end, len(entries))
	}
	return rendered.String()
}
