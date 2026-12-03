package cli

// A confirmed document epic mode keeps waiting because it serves none of the
// open epics wakes its writer once, and if that role's pass ends with it still
// waiting, the operator is asked one question about it
// (docs/designs/design-document-upkeep.md, section 7, "A document already
// confirmed and kept waiting"). The read model says which documents are kept
// waiting and owes the wake (readmodel.EpicWakeEvents); this records the wake
// and its end on the document's entry in the record of what epic mode did not
// start, and files the question.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// heldDocumentsWoken records the pass on each document kept waiting that it
// was started to tell the writer about.
func (e epicWakes) heldDocumentsWoken(pass string, events []epicwake.Kept) error {
	var documents []maystart.DocumentKey
	for _, event := range events {
		if key, held := heldDocumentKey(event.Key); held {
			documents = append(documents, key)
		}
	}
	if len(documents) == 0 {
		return nil
	}
	return maystart.DocumentsWoken(e.parts.stateRoot, e.parts.config.Product.ID, pass, documents, time.Now())
}

// heldDocumentKey reads the document and write out of a held document's event
// key, which ends with the write's identifier after the last colon.
func heldDocumentKey(key string) (maystart.DocumentKey, bool) {
	rest, held := strings.CutPrefix(key, epicwake.HeldDocumentEvent)
	if !held {
		return maystart.DocumentKey{}, false
	}
	at := strings.LastIndex(rest, ":")
	if at <= 0 || at == len(rest)-1 {
		return maystart.DocumentKey{}, false
	}
	return maystart.DocumentKey{DocumentID: rest[:at], WriteID: rest[at+1:]}, true
}

// askHeldDocuments files the one question owed the operator about each
// document whose writer's pass ended with it still waiting. The question's
// identifier is kept on the document first, so a stop between the two writes
// files that same question at the next pull and no second one.
func (e epicWakes) askHeldDocuments(held []readmodel.HeldDocument, filed []report.Report) error {
	if e.parts.reports == nil {
		return errors.New("the reports are not wired")
	}
	var problems []error
	for _, document := range held {
		if !document.Answer.Owner.IsOperator() {
			continue
		}
		id := document.Asked
		if id == "" {
			fresh, err := report.NewID()
			if err != nil {
				return err
			}
			if id, err = maystart.DocumentAsked(e.parts.stateRoot, e.parts.config.Product.ID, document.Key(), fresh, time.Now()); err != nil {
				problems = append(problems, fmt.Errorf("keep the question about document %s: %w", document.WriteID, err))
				continue
			}
			if id == "" {
				continue
			}
		}
		if slices.ContainsFunc(filed, func(reported report.Report) bool { return reported.ID == id }) {
			continue
		}
		if err := e.parts.reports.Append(heldDocumentQuestion(id, document, string(e.parts.config.Product.ID), string(e.parts.config.Product.RepositoryID), time.Now())); err != nil {
			problems = append(problems, fmt.Errorf("file the question about document %s: %w", document.WriteID, err))
		}
	}
	return errors.Join(problems...)
}

// documentOwners tells every conversation of the role that owns a document
// something it has not been told yet (runstate.ConversationStore).
type documentOwners interface {
	TellDocumentOwner(role domain.AgentRole, text string) error
}

// tellAnswers tells the conversation that wrote each document the operator
// answered about which answer he gave, once: the telling is recorded in the
// record of his answers after it is made, and one that could not be made, such
// as while that conversation is mid-turn, is made at the next look. A document
// whose writer the record does not name has nobody to tell.
func tellAnswers(stateRoot string, product domain.ProductID, record epicscope.Record, owners documentOwners, now time.Time) error {
	var problems []error
	for _, answer := range record.Documents {
		if answer.Told != nil || !answer.Writer.Valid() {
			continue
		}
		if err := owners.TellDocumentOwner(answer.Writer, answerTold(answer)); err != nil {
			problems = append(problems, fmt.Errorf("tell the %s about document %s: %w", answer.Writer.Title(), answer.DocumentID, err))
			continue
		}
		if err := epicscope.RecordTold(stateRoot, product, answer.Write(), now); err != nil {
			problems = append(problems, fmt.Errorf("record that the %s was told about document %s: %w", answer.Writer.Title(), answer.DocumentID, err))
		}
	}
	return errors.Join(problems...)
}

// answerTold is what the writer's conversation is told about the operator's
// answer.
func answerTold(answer epicscope.DocumentAnswer) string {
	title := oneline.Fold(answer.Title, 200)
	if title == "" {
		title = "a document with no title recorded"
	}
	next := "Its publishing run starts with the text as you confirmed it, so there is nothing to write again."
	if answer.Choice == epicscope.DocumentKeep {
		next = "It stays waiting until epic mode ends and is then sent as every waiting document is; you may still tie it to the member it serves, or withdraw it."
	}
	return fmt.Sprintf("# The operator's answer about your document kept waiting for the epics\n\n"+
		"The operator answered the question about document %s (%s, write %s), which epic mode kept waiting because it serves none of the open epics: %s, at %s. %s\n\n",
		answer.DocumentID, title, answer.WriteID, answer.Says(), answer.At.Local().Format("2006-01-02 15:04 MST"), next)
}

// heldDocumentQuestion is the report that asks the operator about one document
// kept waiting, put the way the question about an item that did not join an
// epic is: addressed to the Lead Product Manager, who handles every report, and
// said to the operators directly, once.
func heldDocumentQuestion(id string, document readmodel.HeldDocument, product, repository string, at time.Time) report.Report {
	writer := "a role the record does not name"
	if document.Writer.Valid() {
		writer = "the " + document.Writer.Title()
	}
	confirmed := ""
	if !document.ConfirmedAt.IsZero() {
		confirmed = " on " + document.ConfirmedAt.Local().Format("2006-01-02")
	}
	message := fmt.Sprintf("A question for the operator about a document kept waiting for the epics, for the reason %s: "+
		"%s (%s, %s), written by %s and confirmed%s, serves none of the open epics, so epic mode keeps it from landing. "+
		"%s was told about it, and the pass that followed ended with it still waiting. "+
		"Should it land now, which lifts epic mode's hold for this one document, or wait until epic mode ends? "+
		"To let it land now, run %s; to keep it until epic mode ends, run %s. No answer keeps it waiting, and you are not asked about it again.",
		ownership.OperatorOwnHold, oneline.Fold(document.Title, 200), document.DocumentID, document.WriteID, writer, confirmed, capitalized(writer),
		readmodel.HeldDocumentCommand(epicscope.DocumentLand, document.DocumentID), readmodel.HeldDocumentCommand(epicscope.DocumentKeep, document.DocumentID))
	return report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, RunID: report.HeldDocumentQuestionRun + document.DocumentID,
		Build: buildinfo.Commit(), ProductID: domain.ProductID(product), RepositoryID: repository,
		Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: at.UTC(),
	}
}
