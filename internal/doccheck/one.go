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

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// ErrBudgetSpent is the week's budget for document upkeep having nothing left,
// so a person's check spends nothing until the next week begins.
var ErrBudgetSpent = errors.New("the week's budget for document upkeep is spent")

// CheckOne makes the quick check of the document named id against the target
// branch now, and returns what it recorded. The document is handed the change
// to the code it covers since its last check, or that code whole where it was
// never checked; a document or change too large to send is recorded as cannot
// tell, and nothing is spent.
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
	cannotTell := func(reason string) (Check, error) {
		check.Answer, check.Reason, check.At = doccoverage.AnswerCannotTell, reason, c.now()
		return record()
	}
	text, err := c.Git.Show(ctx, head, document.Path)
	if err != nil {
		return Check{}, fmt.Errorf("read %s as %s holds it: %w", document.Path, short(head), err)
	}
	if len(text) > MaxDocumentBytes {
		return cannotTell(fmt.Sprintf("the document is %d KiB, more than the %d KiB a quick check is sent, so nothing was sent", len(text)>>10, MaxDocumentBytes>>10))
	}
	change, err := evidence(ctx, c.Git, head, standing, MaxChangeBytes)
	if err != nil {
		return Check{}, fmt.Errorf("read the code %s covers: %w", id, err)
	}
	if len(change) > MaxChangeBytes {
		return cannotTell(fmt.Sprintf("the code it covers, or the change to it since its last check, is %d KiB, more than the %d KiB a quick check is sent, so nothing was sent", len(change)>>10, MaxChangeBytes>>10))
	}
	decision := budget.Decide(budget.Spent{}, budget.Limits{Turns: 1})
	reply, err := c.Asker.Ask(ctx, decision.Permission, Request{ID: checkID, System: passSystemPrompt, Prompt: passPrompt(standing, head, string(text), change)})
	check.Spent, check.Model, check.CostUSD, check.CostKnown = true, reply.Model, reply.CostUSD, reply.CostKnown
	check.At = c.now()
	if err != nil {
		check.Answer, check.Reason = doccoverage.AnswerCannotTell, "the check could not be made: "+oneLine(err.Error())
		return record()
	}
	answer, reason, err := readReply(reply.Text)
	if err != nil {
		check.Answer, check.Reason = doccoverage.AnswerCannotTell, err.Error()
		return record()
	}
	check.Answer, check.Reason = answer, reason
	return record()
}
