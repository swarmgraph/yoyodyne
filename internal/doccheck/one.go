package doccheck

// The quick check of one document a person asks for with `yoyo document
// check` (docs/designs/design-document-upkeep.md, section 8), for a project
// run by hand with no scheduler. It checks the one document named against the
// target branch as it stands now, on the lightest model, records the answer in
// the record of document checks, and spends against the week's budget for
// document upkeep. It does nothing else: it checks no other document, writes
// nothing in the repository, and is not asked of the decision on what may
// start, because a person's own command is not something the harness starts
// and epic mode never refuses it.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// ErrBudgetSpent is the week's budget for document upkeep having nothing left,
// so a person's check spends nothing until the next week begins.
var ErrBudgetSpent = errors.New("the week's budget for document upkeep is spent")

// ErrWaitsForRound is a person's check that sent nothing and recorded nothing,
// because the change was larger than it sends in one call: the document waits
// for a round of checks, which cuts a change into parts.
var ErrWaitsForRound = errors.New("the change is too large for a person's check, so the document waits for a round of checks")

// roundsAtLeastEvery is how often a round of checks is made while nothing
// lands (watch.go), which is roughly when one takes a document a person's
// check could not.
const roundsAtLeastEvery = time.Hour

// waitsForRound is what a person's check says when the change is too large to
// send in one call: that nothing was recorded, and that a round checks it in
// parts, and roughly when, in local time with the zone named. last is the
// document's latest check, which may already be a round's that found it too
// large even in parts; a round tries such a document again only once the code
// it covers changes (round.go).
func waitsForRound(id string, size int, now time.Time, last doccoverage.CheckResult) error {
	said := fmt.Sprintf("the code %s covers, or the change to it since its starting point, is %d KiB, more than the %d KiB a person's check sends in one call, so nothing was sent and nothing was recorded",
		id, size>>10, MaxPersonChangeBytes>>10)
	if last.SentNothing && last.TooLarge && !last.ByPerson {
		return fmt.Errorf("%w: %s. A round of checks already found it too large to send in parts on %s, so a round checks it again once the code it covers changes",
			ErrWaitsForRound, said, last.At.Local().Format("Jan 2 15:04 MST"))
	}
	by := now.Add(roundsAtLeastEvery).Local().Format("Jan 2 15:04 MST")
	return fmt.Errorf("%w: %s. A round of checks, made when the target branch moves and at least once an hour, checks it in parts, so expect one by about %s; where it is not behind the code, the daily document pass takes it instead",
		ErrWaitsForRound, said, by)
}

// CheckOne makes the quick check of the document named id against the target
// branch now, and returns what it recorded. The document is handed the change
// to the code it covers since its starting point, or that code whole where it
// was never checked, and the check records which. A document larger than one
// check is sent is checked section by section (sections.go); one too large even
// for that is recorded as cannot tell, marked too large, and nothing is spent.
// A change larger than MaxPersonChangeBytes records nothing and returns
// ErrWaitsForRound, saying when a round checks it in parts.
func (c Checker) CheckOne(ctx context.Context, id string) (Check, error) {
	documents, _, err := c.Documents()
	if err != nil {
		return Check{}, err
	}
	var document doccoverage.Document
	found := false
	for _, candidate := range documents {
		if candidate.ID == id {
			document, found = candidate, true
			break
		}
	}
	if !found {
		return Check{}, fmt.Errorf("no document in force is named %q", id)
	}
	if !document.DescribesCode() {
		return Check{}, fmt.Errorf("%s names no code it covers, so there is no code to check it against", id)
	}
	if c.Budget != nil {
		week, err := c.Budget()
		if err != nil {
			return Check{}, fmt.Errorf("read the week's budget for document upkeep, so nothing is checked: %w", err)
		}
		if week.Spent() {
			return Check{}, fmt.Errorf("%w, so %s is not checked: %s", ErrBudgetSpent, id, week.Line())
		}
	}
	head, err := c.Git.Head(ctx)
	if err != nil {
		return Check{}, fmt.Errorf("read where the target branch stands: %w", err)
	}
	latest, err := c.Record.Latest()
	if err != nil {
		return Check{}, err
	}
	standings, err := doccoverage.Stand(ctx, c.Git, []doccoverage.Document{document}, head, latest)
	if err != nil {
		return Check{}, err
	}
	if len(standings) != 1 {
		return Check{}, fmt.Errorf("where %s stands could not be worked out", id)
	}
	standing := standings[0]
	checkID, err := NewCheckID()
	if err != nil {
		return Check{}, err
	}
	check := Check{ID: checkID, DocumentID: document.ID, Path: document.Path, Commit: head, ByPerson: true}
	record := func() (Check, error) { return check, c.Record.Append(check) }
	text, err := c.Git.Show(ctx, head, document.Path)
	if err != nil {
		return Check{}, fmt.Errorf("read %s as %s holds it: %w", document.Path, short(head), err)
	}
	change, from, whole, err := evidence(ctx, c.Git, head, standing, MaxPersonChangeBytes)
	if err != nil {
		return Check{}, fmt.Errorf("read the code %s covers: %w", id, err)
	}
	check.From, check.Whole = from, whole
	parts, tooLarge := splitDocument(string(text), MaxDocumentBytes)
	if tooLarge != "" {
		// Marked too large, with where it would have started, so it leaves the
		// document's starting point where it was.
		check.Answer, check.Reason, check.At, check.TooLarge = doccoverage.AnswerCannotTell, tooLarge, c.now(), true
		return record()
	}
	if len(change) > MaxPersonChangeBytes {
		// Nothing new is recorded, so the starting point stays where it was
		// (docs/designs/checking-documents-too-large-to-check.md, point 4).
		return Check{}, waitsForRound(id, len(change), c.now(), latest[document.ID])
	}
	// A person's check is one document, so it may take one call for each of
	// its parts and no more.
	permit := func(calls int) (budget.Permission, bool) {
		decision := budget.Decide(budget.Spent{Turns: calls}, budget.Limits{Turns: len(parts)})
		return decision.Permission, decision.Permission.Granted()
	}
	message := func(part documentPart) string { return passPrompt(standing, head, part, change) }
	got := askDocument(ctx, c.Asker, checkID, passSystemPrompt, parts, message, permit, "the check could not be made: ")
	if got.Paused != nil {
		// Refused by the operator's pause: nothing is recorded, so the document
		// stands as it did.
		return Check{}, *got.Paused
	}
	check.Spent, check.Model, check.CostUSD, check.CostKnown = true, got.Model, got.CostUSD, got.CostKnown
	check.At = c.now()
	check.Answer, check.Reason, check.Part = got.Answer, got.Reason, got.Part
	return record()
}
