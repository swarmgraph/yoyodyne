package report

// A report that says again what a report already handled says.
//
// A run that finds something a role has already decided about files it again,
// and before this each copy was a new report the Lead Product Manager had to
// handle again, saying again that work was needed when the work had already
// been admitted. So a report a run files on a work item is compared with the
// reports already handled for that item, and for the items those handlings
// named, before it is filed:
//
//   - one that says the same thing, at the same severity or lower, is kept as a
//     repeat of the handled report (Repeat.Answered) and is not offered to
//     anybody as new; the run's closing lines, and the role's next turn on the
//     item, say which item answers it;
//   - one that says the same thing and more, or the same thing at a higher
//     severity, is filed as a new report naming the handled one (Report.Earlier),
//     and every listing shows the earlier handling beside it;
//   - anything else is filed as it always was.
//
// "The same thing" is Match's plain form, and "the same thing and more" is a
// message whose plain form holds the handled one's whole and adds to it. Both
// are decided by the words alone, for the reason the design for repeats gives
// for refusing a judged or approximate match (docs/designs/reports-nobody-reads.md,
// "Alternatives rejected").

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// HandledMatch is a handled report a filing was found to say again.
type HandledMatch struct {
	// ReportID is the handled report.
	ReportID string
	// Handling is what became of it, the latest handling recorded.
	Handling Handling
	// Adds says the filing says more than the handled report, or says it at a
	// higher severity, so it is filed as a new report naming this one rather
	// than counted on it.
	Adds bool
	// Named says the run named the handled report as the one it repeats.
	Named bool
}

// Found says a handled report was matched.
func (m HandledMatch) Found() bool { return m.ReportID != "" }

// MatchHandled compares a report a run is filing with the reports already
// handled in the same project, for the same addressee, about the filing's work
// item or one their handling named. named is the report the run said it
// repeats, which counts only where it is one of those and was on the run's
// list. A filing with no work item, and a digest, are matched with nothing.
func MatchHandled(filing Report, named string, in Matching) HandledMatch {
	if filing.Digest != nil || strings.TrimSpace(filing.WorkItemID) == "" {
		return HandledMatch{}
	}
	handled := Handled(in.Handlings)
	var related []Report
	// Newest first, so a fact handled twice over is matched to its latest copy.
	for index := len(in.Reports) - 1; index >= 0; index-- {
		candidate := in.Reports[index]
		handling, done := handled[candidate.ID]
		if !done || candidate.Digest != nil || candidate.ID == filing.ID ||
			candidate.ProductID != filing.ProductID || candidate.For != filing.For ||
			!slices.Contains(itemsAbout(candidate, handling), filing.WorkItemID) {
			continue
		}
		related = append(related, candidate)
	}
	matched := func(candidate Report, adds, byName bool) HandledMatch {
		return HandledMatch{ReportID: candidate.ID, Handling: handled[candidate.ID], Adds: adds, Named: byName}
	}
	moreSevere := func(candidate Report) bool { return filing.Severity.rank() < candidate.Severity.rank() }
	if named = strings.TrimSpace(named); named != "" && slices.Contains(in.Offered, named) {
		for _, candidate := range related {
			if candidate.ID == named {
				return matched(candidate, moreSevere(candidate), true)
			}
		}
	}
	plain := PlainForm(filing.Message)
	for _, candidate := range related {
		if PlainForm(candidate.Message) == plain {
			return matched(candidate, moreSevere(candidate), false)
		}
	}
	for _, candidate := range related {
		if earlier := PlainForm(candidate.Message); earlier != "" && len(plain) > len(earlier) && strings.Contains(plain, earlier) {
			return matched(candidate, true, false)
		}
	}
	return HandledMatch{}
}

// itemsAbout is the work items a handled report is about: the item it was filed
// on, and every item its handling named, as answering one of its requests or in
// its reason.
func itemsAbout(reported Report, handling Handling) []string {
	var items []string
	add := func(item string) {
		if item = strings.TrimSpace(item); item != "" && !slices.Contains(items, item) {
			items = append(items, item)
		}
	}
	add(reported.WorkItemID)
	for _, item := range AnsweredBy(handling) {
		add(item)
	}
	return items
}

// AnsweredBy is the work items a handling names as answering its report: those
// it mapped a request to, and, where it mapped none, those its reason names.
func AnsweredBy(handling Handling) []string {
	items, _ := Covering(handling.Requests)
	if len(items) > 0 {
		return items
	}
	for _, reference := range handling.References {
		if !slices.Contains(items, reference.ID) {
			items = append(items, reference.ID)
		}
	}
	return items
}

// maxAnswerReasonBytes bounds how much of a handling's reason a line saying
// what answers a report quotes.
const maxAnswerReasonBytes = 240

// AnswerSays says what already answers a handled report: the items its
// handling named, who handled it and when, in the reader's local time, and the
// start of the reason it gave.
func AnswerSays(handling Handling, location *time.Location) string {
	if location == nil {
		location = time.Local
	}
	by := fmt.Sprintf("handled by the %s at %s", handling.Role.Title(), handling.RecordedAt.In(location).Format("15:04 MST on Jan 2, 2006"))
	if handling.Role == HarnessReporter {
		by = fmt.Sprintf("handled by the harness at %s", handling.RecordedAt.In(location).Format("15:04 MST on Jan 2, 2006"))
	}
	reason := oneline.Fold(handling.Reason, maxAnswerReasonBytes)
	if items := AnsweredBy(handling); len(items) > 0 {
		return fmt.Sprintf("answered by %s, %s: %s", strings.Join(items, ", "), by, reason)
	}
	return fmt.Sprintf("%s, naming no item: %s", by, reason)
}

// EarlierLine is the line a listing puts under a report that says more than a
// report already handled: which report, and what became of it. It is empty for
// a report that names none, or whose earlier handling cannot be found.
func EarlierLine(reported Report, handled map[string]Handling, location *time.Location) string {
	if reported.Earlier == "" {
		return ""
	}
	handling, done := handled[reported.Earlier]
	if !done {
		return fmt.Sprintf("      adds to %s, whose handling could not be found\n", reported.Earlier)
	}
	return fmt.Sprintf("      adds to %s, already %s\n", reported.Earlier, AnswerSays(handling, location))
}

// The list of a role's own reports already answered, handed to it at the start
// of its next turn on the item: at most MaxAnsweredListed, each message cut to
// OfferedMessageBytes, and the whole held to MaxAnsweredListBytes.
const (
	MaxAnsweredListed    = 5
	MaxAnsweredListBytes = 2 << 10
)

// AnsweredFor lists, for a role starting a turn on a work item, the handled
// reports its earlier filings on that item said again, newest repeat first,
// each with what answers it. It is empty where there are none.
func AnsweredFor(role domain.AgentRole, workItem string, reports []Report, handlings []Handling, repeats []Repeat, location *time.Location) string {
	if strings.TrimSpace(workItem) == "" {
		return ""
	}
	handled := Handled(handlings)
	byID := make(map[string]Report, len(reports))
	for _, reported := range reports {
		byID[reported.ID] = reported
	}
	var listed []string
	var lines []string
	for index := len(repeats) - 1; index >= 0; index-- {
		repeat := repeats[index]
		if !repeat.Answered || repeat.Role != role || repeat.WorkItemID != workItem || slices.Contains(listed, repeat.ReportID) {
			continue
		}
		handling, done := handled[repeat.ReportID]
		if !done {
			continue
		}
		message := repeat.Message
		if earlier, ok := byID[repeat.ReportID]; ok {
			message = earlier.Message
		}
		listed = append(listed, repeat.ReportID)
		lines = append(lines, fmt.Sprintf("- %s: %s\n  %s\n", repeat.ReportID, oneline.Fold(message, OfferedMessageBytes), AnswerSays(handling, location)))
	}
	if len(lines) == 0 {
		return ""
	}
	var text strings.Builder
	text.WriteString(answeredHeading)
	shown := 0
	for _, line := range lines {
		if shown == MaxAnsweredListed || text.Len()+len(line) > MaxAnsweredListBytes {
			break
		}
		text.WriteString(line)
		shown++
	}
	if more := len(lines) - shown; more > 0 {
		fmt.Fprintf(&text, "%d more not listed.\n", more)
	}
	return text.String()
}

const answeredHeading = "# Reports you filed on this item that were already answered\n\n" +
	"A report filed earlier on this work item said again what a report somebody had already handled says, so it was counted on that report rather than offered as new. Each is below with what answers it. Do not file it again; a report that adds something to it is still filed, and is shown with the earlier handling beside it.\n\n"
