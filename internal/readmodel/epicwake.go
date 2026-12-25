package readmodel

// The events of the named epics that start a role's pass while epic mode is on:
// docs/designs/epic-mode-design.md, section 9, "When each role runs".
// internal/epicwake paces them; this says which are owed, from the same reading
// of where each epic stands that status shows.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/followup"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// EpicWakeEvents is each event owed now:
//
//   - every step status names as owed by the Lead Product Manager, the
//     development manager or the architect in an open epic, which is how each
//     step the design's list gives a role reaches it, those read from records of
//     their own among them (epicsteps.go);
//   - every unhandled report waiting on one of those roles that names an item of
//     an open epic, and one waiting on a program manager that does, which goes
//     to the Lead Product Manager, who may handle any report;
//   - every critical report waiting on the development manager or the architect,
//     whatever it names; one waiting on the Lead Product Manager or a program
//     manager is not an event, because it is delivered to her as a pass of its
//     own as every critical report is;
//   - every question about an intake message waiting on the Lead Product
//     Manager, while some epic is open, whatever it names (intakeQuestion);
//   - each comment left after an epic was delivered, for the Lead Product
//     Manager, while some epic is open and not delivered;
//   - a stall on parked epic work, for the Lead Product Manager, once for the
//     stretch of idleness and the parked items it names (epicparked.go);
//   - each document kept waiting because it serves none of the open epics whose
//     writer has not been woken about it, for that writer (heldDocumentEvents);
//   - each item of an open epic the Lead Product Manager named first for the
//     development manager's or the architect's next pass, for that role, and
//     each document revision held for the development manager that names an
//     item of an open epic, for her (epicwakeown.go). Nothing else has to happen
//     in any epic for either to wake its role.
//
// A step owed by the operator, the reviewer, the harness or something outside
// is no role's event, so an epic that waits only on those starts nobody. A
// report the harness filed about a paid call whose result cannot be known is
// the step status names for that call, and is not a second event.
func EpicWakeEvents(epics *Epics, record epicscope.Record, view epicprogress.View, reports []report.Report, handlings []report.Handling) []epicwake.Event {
	if epics == nil || !record.On() {
		return nil
	}
	var events []epicwake.Event
	working := false
	for _, open := range epics.Open {
		if !open.delivered() {
			working = true
		}
	}
	stepReports := map[string]bool{}
	for _, open := range epics.Open {
		epic, named := record.Named(open.WorkItemID)
		if !named || !epic.Open() {
			continue
		}
		naming := epicprogress.Of(epic)
		entry, _ := view.Entry(naming)
		for _, reserved := range entry.Reservations {
			if reserved.Result != nil && reserved.Result.Report != "" {
				stepReports[reserved.Result.Report] = true
			}
		}
		for _, wait := range open.Waits {
			role, owes := wakesRole(wait.Owner)
			if !owes {
				continue
			}
			step := epicwake.Event{
				Key:  stepEventKey(naming, role, wait),
				Role: role, Namings: []epicprogress.Naming{naming},
				Says:   fitTitles(fmt.Sprintf("epic %s: %s", epic.WorkItemID, wait.Says), wait.titled, epicwake.MaxSaysBytes),
				Report: wait.report,
			}
			if wait.WorkItemID != "" && wait.WorkItemID != epic.WorkItemID {
				step.Items = []string{wait.WorkItemID}
			}
			events = append(events, step)
		}
		if working {
			for _, feedback := range open.Feedback {
				events = append(events, epicwake.Event{
					Key:  "feedback:" + namingKey(naming) + ":" + feedback.Comment,
					Role: domain.RoleProductManager, Namings: []epicprogress.Naming{naming},
					Says: fmt.Sprintf("epic %s: feedback %s", epic.WorkItemID, feedback.Line(epic.WorkItemID)),
				})
			}
		}
	}
	events = append(events, parkedStallEvents(epics.ParkedStall, epics)...)
	events = append(events, heldDocumentEvents(epics.HeldDocuments, record, view)...)
	events = append(events, namedFirstEvents(epics.namedFirst, record, view)...)
	events = append(events, heldForDevelopmentManagerEvents(epics.documentsHeld, record, view, heldRevisionSteps(epics))...)
	for _, reported := range report.ByFiling(report.Unhandled(reports, handlings)) {
		if reported.PassFailureTask != "" || stepReports[reported.ID] {
			continue
		}
		role := reported.Addressee()
		holder, member := holdingEpic(record, view, reported.WorkItemID)
		critical := reported.Severity == report.SeverityCritical
		if critical && (role == domain.RoleProductManager || role == domain.RoleProgramManager) {
			// Delivered to the Lead Product Manager as every critical report is,
			// once, as a pass of its own (internal/orchestrator, criticalreports.go).
			continue
		}
		switch {
		case member && role == domain.RoleProgramManager:
			role = domain.RoleProductManager
		case member && slices.Contains(epicwake.Roles, role):
		case critical && (role == domain.RoleDevelopmentManager || role == domain.RoleArchitect):
		case role == domain.RoleProductManager && intakeQuestion(reported) && len(record.OpenEpics()) > 0:
		default:
			continue
		}
		event := epicwake.Event{Key: "report:" + reported.ID, Role: role, Report: reported.ID,
			Says: fmt.Sprintf("report %s (%s): %s", reported.ID, reported.Severity, reportSays(reported))}
		if member {
			event.Namings = []epicprogress.Naming{epicprogress.Of(holder)}
			if reported.WorkItemID != holder.WorkItemID {
				event.Items = []string{reported.WorkItemID}
			}
			event.Says = fmt.Sprintf("epic %s: %s, about %s", holder.WorkItemID, event.Says, reported.WorkItemID)
		}
		events = append(events, event)
	}
	return events
}

// intakeQuestion is a question the harness filed about one intake message.
// Reading a query the operator configured goes on while epic mode is on, and
// the item a message admits waits outside the epics, so the question has to
// reach her while an epic is open rather than wait until epic mode ends
// (docs/designs/epic-mode-design.md, section 2, rule 10). Its spend is
// intake's, so the event names no epic.
func intakeQuestion(reported report.Report) bool {
	return reported.Role == report.HarnessReporter && strings.HasPrefix(reported.RunID, report.IntakeQuestionRun)
}

// reportSays is a report's message as its event says it: one line, cut where it
// is long, and then saying so and naming the report, which keeps the whole of it.
// A report the harness files when a check of the whole epic could not tell is one
// of these, so its question never stops partway without saying where the rest is.
func reportSays(reported report.Report) string {
	whole := strings.Join(strings.Fields(reported.Message), " ")
	said := oneline.Bound(whole, maxEpicReasonBytes)
	if len(said) == len(whole) {
		return said
	}
	return fmt.Sprintf("%s… [cut here; report %s keeps the whole of it]", said, reported.ID)
}

// minFittedTitleBytes is the shortest fitTitles cuts a title to.
const minFittedTitleBytes = 40

// fitTitles is says, folded to one line, with the titles of the items it names
// shortened until it fits in limit bytes, the longest first and none below
// minFittedTitleBytes. Only a title is cut: each item's identifier, and every
// other word, is left whole, so where says still does not fit, what is cut later
// is the end of the line and never an identifier a title pushed past the limit.
func fitTitles(says string, titled []titledItem, limit int) string {
	folded := strings.Join(strings.Fields(says), " ")
	longest := 0
	for _, item := range titled {
		longest = max(longest, len(item.title))
	}
	for bound := longest - 1; len(folded) > limit && bound >= minFittedTitleBytes; bound-- {
		folded = strings.Join(strings.Fields(says), " ")
		for _, item := range titled {
			if len(item.title) > bound {
				suffix := " (" + item.id + ")"
				folded = strings.ReplaceAll(folded, item.title+suffix, singleLine(item.title, bound)+suffix)
			}
		}
	}
	return folded
}

// stepEventKey is the key of the event a step an open epic waits on is. A
// step that keeps its own name is the same event however its words change, so
// its count of passes is kept.
//
// A member's wait on a revision held for the development manager is keyed by the
// revision, as the event a held revision owes her on its own is, so one revision
// is one event however many members it answers, and her pass is given her list
// of held revisions for it.
func stepEventKey(naming epicprogress.Naming, role domain.AgentRole, wait EpicWait) string {
	if reference, found := strings.CutPrefix(wait.step, heldRevisionStep); found {
		return epicwake.HeldForDevelopmentManagerEvent + reference
	}
	says := wait.Says
	if wait.step != "" {
		says = wait.step
	}
	return "step:" + namingKey(naming) + ":" + digest(string(role), wait.WorkItemID, says)
}

// wakesRole is the role a step's owner is, where an event of it starts a pass.
func wakesRole(owner Mover) (domain.AgentRole, bool) {
	for _, role := range epicwake.Roles {
		if owner == MoverOf(role) {
			return role, true
		}
	}
	return "", false
}

// holdingEpic is the open epic an item is in, or is.
func holdingEpic(record epicscope.Record, view epicprogress.View, item string) (epicscope.Epic, bool) {
	if item == "" {
		return epicscope.Epic{}, false
	}
	for _, epic := range record.OpenEpics() {
		if epic.WorkItemID == item || slices.Contains(view.Items(epic), item) {
			return epic, true
		}
	}
	return epicscope.Epic{}, false
}

func namingKey(naming epicprogress.Naming) string {
	return naming.WorkItemID + "@" + naming.NamedAt.UTC().Format("20060102T150405.000000000Z")
}

func digest(parts ...string) string {
	sum := sha256.New()
	for _, part := range parts {
		sum.Write([]byte(part))
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil))[:16]
}

// followUpItems is every work item a follow-up is about or holds back.
func followUpItems(due followup.FollowUp) []string {
	items := slices.Clone(due.Blocks.Items)
	for _, subject := range due.About {
		if subject.Kind == followup.SubjectWorkItem && !slices.Contains(items, subject.ID) {
			items = append(items, subject.ID)
		}
	}
	return items
}

// maxHeldDocumentMembers bounds the members a held document's wake lists.
const maxHeldDocumentMembers = 20

// heldDocumentEvents wakes the writer of each document kept waiting for the
// epics, once: an event is owed only until the wake is recorded on the
// document's entry in the record of what epic mode did not start
// (maystart.DocumentsWoken), so a restart never repeats it. The event is for
// every open epic, so the pass is told each epic and the members it can name,
// at most maxHeldDocumentMembers of them, in the epics' order. A program
// manager's document wakes the Lead Product Manager, whom every event a program
// manager would owe goes to; a document whose writer is not recorded wakes
// nobody until the next refusal of it records one.
func heldDocumentEvents(held []HeldDocument, record epicscope.Record, view epicprogress.View) []epicwake.Event {
	var namings []epicprogress.Naming
	var members []string
	for _, epic := range record.OpenEpics() {
		namings = append(namings, epicprogress.Of(epic))
		for _, item := range view.Items(epic) {
			if len(members) < maxHeldDocumentMembers && !slices.Contains(members, item) {
				members = append(members, item)
			}
		}
	}
	var events []epicwake.Event
	for _, document := range held {
		// A document the operator answered to keep needs nothing of its writer.
		if document.Woken != nil || document.Kept != nil {
			continue
		}
		role := document.Writer
		if role == domain.RoleProgramManager {
			role = domain.RoleProductManager
		}
		if !slices.Contains(epicwake.Roles, role) {
			continue
		}
		confirmed := ""
		if !document.ConfirmedAt.IsZero() {
			confirmed = " on " + document.ConfirmedAt.Local().Format("2006-01-02")
		}
		events = append(events, epicwake.Event{
			Key:  epicwake.HeldDocumentEvent + document.DocumentID + ":" + document.WriteID,
			Role: role, Namings: slices.Clone(namings), Items: slices.Clone(members),
			Says: fmt.Sprintf("document %s (%s), written by the %s and confirmed%s, is kept waiting because it serves none of the open epics: tie it to the member it serves, withdraw it, or leave it",
				document.WriteID, singleLine(document.Title, maxCitedTitleBytes), document.Writer.Title(), confirmed),
		})
	}
	return events
}
