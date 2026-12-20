package intake

// Starting the work a decision to start names
// (docs/designs/scheduled-message-intake.md, sections 2 and 5).
//
// A rule is the Lead Product Manager's standing decision to admit one kind of
// work, so a decision to start admits one item through the tracker's ordinary
// creation, as work the harness files itself under that standing order: its
// goal, priority, type, label, title, done criteria and workflow all come from
// the rule, and its origin names the rule, the commit of the rules and the
// message's number. Nothing the message says, and not the source's identifier
// or link, is written to the tracker, whose export is committed to the
// repository. The text reaches the run of the item from this machine's intake
// record instead (Evidence).
//
//   - While the intake hold or the intake brake is on, nothing is admitted from
//     a rule. The decision waits, and the next pass after the hold lifts starts
//     it; the scheduler then reads the hold again when it pulls the item.
//   - A query starts at most starts_per_day items a day. A decision past that
//     is kept, costs no further reading, and starts on a later day, oldest
//     first.
//   - An attempt is written down before the tracker is asked to create the
//     item. A restart that finds an attempt with no item recorded searches the
//     tracker for an item carrying the message's number, and creates one only
//     if there is none.
//   - A rule the rules no longer hold, or now refuse, starts nothing: the
//     message waits for the rule, and the Lead Product Manager is told once.
//   - An item the readiness checks refuse ends the message as could not start,
//     with one report for the Lead Product Manager that holds no message text.

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/intakerules"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// StartTracker is the tracker as starting work reaches it. beads.Client is
// the one the harness has.
type StartTracker interface {
	ListFromIntakeMessage(ctx context.Context, number string) ([]beads.WorkItem, error)
	Create(ctx context.Context, item beads.NewWorkItem) (beads.WorkItem, error)
}

// Readiness is the readiness checks as starting work asks them of the item a
// rule describes, before it is created: what they refuse, in words, or empty
// where the item may be admitted.
type Readiness func(candidate beads.WorkItem) string

// startDecided admits the item for each of the query's messages decided to
// start and not yet started, oldest first, within the holds and the day's
// limit.
func (p *readerPass) startDecided(ctx context.Context) error {
	if p.reader.Tracker == nil {
		return nil
	}
	pending := p.awaitingStart()
	if len(pending) == 0 {
		return nil
	}
	if _, held, err := p.reader.IntakeHold.Held(); held || err != nil {
		// A hold that cannot be read is taken as on, as the reading pass takes it.
		p.result.StartsWaiting = len(pending)
		p.result.Reason = fmt.Sprintf("new work is held, by the intake hold or the intake brake, so %d decided starts wait until it lifts", len(pending))
		return nil
	}
	startedToday := p.standing.StartsByDay[p.today]
	for index, message := range pending {
		if p.paused() {
			p.result.StartsWaiting = len(pending) - index
			p.result.Reason = "the operator paused the harness during the pass, so no further work was started"
			return nil
		}
		if message.StartAttempts > 0 {
			// An earlier attempt may have created the item and stopped before
			// recording it.
			found, err := p.reader.Tracker.ListFromIntakeMessage(ctx, message.Number)
			if err != nil {
				p.result.StartsWaiting = len(pending) - index
				p.result.Reason = oneline.Fold("the tracker could not be searched for an item already started from a message: "+err.Error(), 600)
				return nil
			}
			if len(found) > 0 {
				if err := p.endStarted(*message, found[0].ID); err != nil {
					return err
				}
				startedToday++
				continue
			}
		}
		if startedToday >= p.query.Limits.StartsPerDay {
			p.result.StartsWaiting = len(pending) - index
			if !p.standing.LimitedDays[p.today] {
				if err := p.append(Line{Kind: KindLimited, Messages: p.result.StartsWaiting}); err != nil {
					return err
				}
				p.standing.LimitedDays = withDay(p.standing.LimitedDays, p.today)
			}
			p.result.Reason = fmt.Sprintf("%d decided starts wait for a later day under the query's limit of %d a day", p.result.StartsWaiting, p.query.Limits.StartsPerDay)
			return nil
		}
		started, err := p.startOne(ctx, *message)
		if err != nil {
			return err
		}
		if started == startTrackerFailed {
			p.result.StartsWaiting = len(pending) - index
			return nil
		}
		if started == startAdmitted {
			startedToday++
		}
	}
	return nil
}

// startResult is what one start came to.
type startResult int

const (
	startAdmitted startResult = iota
	startEnded
	startWaiting
	startTrackerFailed
)

// startOne admits the item for one message.
func (p *readerPass) startOne(ctx context.Context, message Recorded) (startResult, error) {
	// The rule is the answer's, the reading again's or the reading's, in that
	// order (StartRule).
	id, _ := message.StartRule()
	rule, ok := p.rules.Rule(id)
	if !ok {
		if !message.StartReported {
			reason := ruleUnusable(p.rules, id)
			entry := report.Entry{Severity: report.SeverityWarning, For: domain.RoleProductManager, Message: fmt.Sprintf(
				"Intake message %s of query %s was decided to start under rule %s, but %s at commit %s %s. Nothing was started, and the message waits until the rule can be used; "+
					"its text stays only on this machine's intake record.", message.Number, p.name, id, p.rules.Path, shortCommit(p.rules.Commit), reason)}
			p.file(entry, "intake-start:"+message.Number)
			if err := p.append(Line{Kind: KindStartWaiting, Message: messageKeyOnly(message), Commit: p.rules.Commit, Reason: reason}); err != nil {
				return startWaiting, err
			}
		}
		p.result.StartsWaiting++
		return startWaiting, nil
	}
	item := StartedItem(p.name, p.rules, rule, message.Number)
	if p.reader.Readiness != nil {
		if refusal := strings.TrimSpace(p.reader.Readiness(candidateOf(item))); refusal != "" {
			return startEnded, p.endCouldNotStart(message, rule, refusal)
		}
	}
	if err := p.append(Line{Kind: KindStarting, Message: messageKeyOnly(message), Commit: p.rules.Commit}); err != nil {
		return startWaiting, err
	}
	created, err := p.reader.Tracker.Create(ctx, item)
	if err != nil {
		// The next pass searches before it tries again, so an item the tracker
		// made before failing to answer is not made twice.
		p.result.Reason = oneline.Fold("the tracker did not admit the item a decision to start names: "+err.Error(), 600)
		return startTrackerFailed, nil
	}
	return startAdmitted, p.endStarted(message, created.ID)
}

func (p *readerPass) endStarted(message Recorded, item string) error {
	line := messageKeyOnly(message)
	line.Ending = EndingStarted
	if err := p.append(Line{Kind: KindEnded, Message: line, Item: item}); err != nil {
		return err
	}
	p.result.Started++
	return nil
}

func (p *readerPass) endCouldNotStart(message Recorded, rule intakerules.Rule, refusal string) error {
	refusal = oneline.Fold(refusal, 1200)
	line := messageKeyOnly(message)
	line.Ending, line.EndingReason = EndingCouldNotStart, refusal
	if err := p.append(Line{Kind: KindEnded, Message: line}); err != nil {
		return err
	}
	p.result.CouldNotStart++
	entry := report.Entry{Severity: report.SeverityWarning, For: domain.RoleProductManager, Message: fmt.Sprintf(
		"Intake message %s of query %s could not start work under rule %s: the readiness checks refused the item the rule describes, because %s. "+
			"The message has ended as could not start, and its text stays only on this machine's intake record. The rule's wording in %s at commit %s is what to look at.",
		message.Number, p.name, rule.ID, refusal, p.rules.Path, shortCommit(p.rules.Commit))}
	p.file(entry, "intake-start:"+message.Number)
	return nil
}

// awaitingStart is the query's messages decided to start and not yet started,
// oldest first.
func (p *readerPass) awaitingStart() []*Recorded {
	var pending []*Recorded
	for _, message := range p.state.Messages {
		if message.Query == p.name && message.AwaitingStart() {
			pending = append(pending, message)
		}
	}
	sortOldestFirst(pending)
	return pending
}

func sortOldestFirst(messages []*Recorded) {
	sort.Slice(messages, func(i, j int) bool {
		a, b := messages[i], messages[j]
		if !a.SentAt.Equal(b.SentAt) {
			return a.SentAt.Before(b.SentAt)
		}
		if !a.RecordedAt.Equal(b.RecordedAt) {
			return a.RecordedAt.Before(b.RecordedAt)
		}
		return a.Number < b.Number
	})
}

// ruleUnusable says why the rules as read hold no usable rule with an id.
func ruleUnusable(rules intakerules.Rules, id string) string {
	for _, refused := range rules.Refused {
		if refused.ID == id {
			return "refuses that rule: " + oneline.Fold(refused.Reason, 400)
		}
	}
	return "holds no rule with that id"
}

func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// StartedItem is the item a decision to start admits under a rule. Every part
// of it comes from the rule, the rules it was read in, the query's name and the
// message's number: nothing the message said, and neither the source's
// identifier for it nor its link, is written into it.
func StartedItem(query string, rules intakerules.Rules, rule intakerules.Rule, number string) beads.NewWorkItem {
	priority := rule.Priority
	var description strings.Builder
	fmt.Fprintf(&description, "Started by the harness from intake message %s, which intake query %s recorded, under rule [%s] of %s at commit %s.\n\n",
		number, query, rule.ID, rules.Path, shortCommit(rules.Commit))
	fmt.Fprintf(&description, "The rule covers: %s\n\n", strings.TrimSpace(rule.Description))
	fmt.Fprintf(&description, "Done when: %s\n\n", strings.TrimSpace(rule.Done))
	fmt.Fprintf(&description, "Workflow: %s.", rule.Workflow)
	if from := strings.TrimSpace(rule.From); from != "" {
		fmt.Fprintf(&description, " The rule came from: %s.", strings.TrimSuffix(from, "."))
	}
	description.WriteString("\n\nThe message itself is not written in the tracker. A run of this item is given its text from this machine's intake record, marked as untrusted text from outside.")
	notes := rules.Goals.NoteFor(rule.Goal)
	var labels []string
	if label := strings.TrimSpace(rule.Label); label != "" {
		labels = []string{label}
	}
	return beads.NewWorkItem{
		Title:       strings.TrimSpace(rule.Title),
		Description: description.String(),
		Type:        string(rule.Type),
		Notes:       notes,
		Priority:    &priority,
		Labels:      labels,
		Origin: domain.WorkItemOrigin{
			Asker:             domain.AskerHarness,
			AdmittedBy:        domain.RoleProductManager,
			IntakeRule:        rule.ID,
			IntakeRulesCommit: rules.Commit,
			IntakeMessage:     number,
		},
	}
}

// candidateOf is the item as the readiness checks read one the tracker holds.
func candidateOf(item beads.NewWorkItem) beads.WorkItem {
	priority := 0
	if item.Priority != nil {
		priority = *item.Priority
	}
	return beads.WorkItem{
		Title:       item.Title,
		Description: item.Description,
		Notes:       item.Notes,
		IssueType:   item.Type,
		Priority:    priority,
		Labels:      item.Labels,
		Status:      "open",
		Origin:      item.Origin,
	}
}
