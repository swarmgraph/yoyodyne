package chat

// Work naming the agreed passages it serves (docs/designs/delivery-made-real.md,
// rulings 2, 3, 7, 8 and 12). A creation names them in "passages", and "serves"
// names them on an item already admitted, and in "ended" the ones it no longer
// serves. Each passage served is checked against its
// document's header on the target branch and refused while a change to it waits
// on the operator's answer; then one line for each goes into the item's notes
// (internal/goal/passages.go). The other side of the link is the outcome a
// document's writer records, which editsettling.go holds to these lines.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ServedPassage is one agreed passage an action says the work serves, or no
// longer serves.
type ServedPassage struct {
	Document string `json:"document"`
	Passage  string `json:"passage"`
}

// servesClause is what the roles that may name a passage are told about it.
const servesClause = `"passages" on a "create" is optional and says which agreed passages of the product's documents the work serves, at most 10, each by its document's identifier and the passage's identity in that document's header, such as {"document":"v1-goals","passage":"p12.3"}. Name one where the work carries out what that passage says, so the owner can follow the passage to its work and back; the item's goal is already a link to that goal and needs no passage beside it. The harness checks each against the document on the target branch and adds one line for it to the item's notes, naming the document, the passage and the document's revision then. "serves" adds the same lines to an item already admitted and changes nothing else on it; use it for an item admitted without them, and again when the passage has been revised since and you have checked the work still holds against the new wording. Repeating it at the same revision adds nothing. "ended" on a "serves", in the same shape and also at most 10, names each passage the item no longer serves: use it when the work goes on and the document no longer has the passage, or its words have changed so that the work no longer carries them out. It adds one line for each to the item's notes and changes nothing earlier in them, and it ends the mark that names you as the one to move the item next. A "serves" never names one passage in both. A passage in "ended" is checked against what the item says it serves now and not against the document, so one the document no longer has can be ended; one the item does not serve now is refused, and one ended by mistake is named again in "passages". An item keeps the 10 passages named most recently. Naming a passage in "passages" is refused while a change to that passage asks the operator a question he has not answered; the refusal quotes the question, and work that names only its goal is never held up by it. These lines are written only this way: a "note" or a "reason" holding one is refused.`

// passageProblems is what is wrong with the passages an action names that the
// action alone shows. Whether each exists needs the documents (servedPassages).
func (a TrackerAction) passageProblems() []error {
	var problems []error
	if a.Action == actionServes && len(a.Passages)+len(a.Ended)+len(a.BuildsEnded) == 0 && a.Builds == nil && a.Epic == nil {
		problems = append(problems, errors.New(`serves requires "passages", naming each agreed passage the item serves by its document and its identity, "ended", naming each it no longer serves the same way, "builds", naming each document it builds, "builds_ended", naming each it no longer builds, or "epic", saying whether it counts as an epic`))
	}
	served, listed := passageListProblems("passages", a.Passages)
	problems = append(problems, listed...)
	ended, listed := passageListProblems("ended", a.Ended)
	problems = append(problems, listed...)
	for _, each := range a.Ended {
		if each = each.trimmed(); served[each] && ended[each] {
			problems = append(problems, fmt.Errorf(`%s of %s is in both "passages" and "ended"; an item serves a passage or no longer does, so name it in one`, each.Passage, each.Document))
			delete(ended, each)
		}
	}
	return problems
}

// passageListProblems is each complete entry one list names, and what is wrong
// with the list.
func passageListProblems(list string, passages []ServedPassage) (map[ServedPassage]bool, []error) {
	var problems []error
	if len(passages) > goal.MaxServedPassages {
		problems = append(problems, fmt.Errorf("%s names %d passages, limit is %d", list, len(passages), goal.MaxServedPassages))
	}
	named := map[ServedPassage]bool{}
	for index, each := range passages {
		each = each.trimmed()
		switch {
		case each.Document == "":
			problems = append(problems, fmt.Errorf(`%s[%d] requires "document", the document's identifier`, list, index))
		case each.Passage == "":
			problems = append(problems, fmt.Errorf(`%s[%d] requires "passage", the passage's identity in the document's header, such as p12.3`, list, index))
		case named[each]:
			problems = append(problems, fmt.Errorf("%s names %s of %s twice", list, each.Passage, each.Document))
		default:
			named[each] = true
		}
	}
	return named, problems
}

func (p ServedPassage) trimmed() ServedPassage {
	return ServedPassage{Document: strings.TrimSpace(p.Document), Passage: strings.TrimSpace(p.Passage)}
}

// refusePassages refuses a creation naming a passage from a role that may
// create work and may not link it to a passage, before any of the block runs.
func refusePassages(authority Authority, action TrackerAction) error {
	if len(action.Passages) == 0 || authority.MayAct(actionServes) {
		return nil
	}
	return &AuthorityError{
		Role:    authority.Role,
		Refused: fmt.Sprintf(`a %q naming "passages"`, action.Action),
		Reason:  "only the Lead Product Manager and the development manager say which agreed passages work serves",
	}
}

// servedPassages is each passage named, at the revision its document stands at
// on the target branch, or why one of them may not be named.
func (s *Session) servedPassages(ctx context.Context, named []ServedPassage) ([]goal.ServedPassage, string) {
	if len(named) == 0 {
		return nil, ""
	}
	if s.options.Documents == nil || s.options.DocumentLandings == nil {
		return nil, "nothing is wired to this conversation to read the documents on the target branch, so no passage could be checked and nothing was changed"
	}
	documents := map[string]artifact.Artifact{}
	var serving []goal.ServedPassage
	var problems []string
	for _, each := range named {
		each = each.trimmed()
		document, read := documents[each.Document]
		if !read {
			var err error
			if document, err = s.documentOnTarget(ctx, each.Document); err != nil {
				problems = append(problems, singleLine(err.Error(), maxTrackerFailureBytes))
				continue
			}
			documents[each.Document] = document
		}
		at := slices.IndexFunc(document.Passages, func(entry artifact.PassageEntry) bool { return entry.ID == each.Passage })
		if at < 0 {
			problems = append(problems, fmt.Sprintf(`%s has no agreed passage %q on the target branch; name one by its identity in the "passages" of that document's header`, each.Document, singleLine(each.Passage, maxTrackerFailureBytes)))
			continue
		}
		question, err := s.unansweredQuestion(each.Document, document.Passages[at])
		if err != nil {
			problems = append(problems, "whether a change to "+each.Passage+" of "+each.Document+" waits on the operator could not be read: "+singleLine(err.Error(), maxTrackerFailureBytes))
			continue
		}
		if question != "" {
			problems = append(problems, fmt.Sprintf(`the passage of %q that begins %q (%s of %s) has a change waiting that asks the operator a question he has not answered: %q. The work can be admitted as serving that passage once the owner has answered; work that names only its goal is not held up`,
				document.Title, document.Passages[at].Words, each.Passage, each.Document, singleLine(question, artifact.MaxReasonBytes)))
			continue
		}
		serving = append(serving, goal.ServedPassage{Document: each.Document, Passage: each.Passage, Revision: document.RevisionNumber()})
	}
	if len(problems) > 0 {
		return nil, "nothing was changed: " + strings.Join(problems, "; ")
	}
	return serving, ""
}

// documentOnTarget is a document as the target branch holds it.
func (s *Session) documentOnTarget(ctx context.Context, id string) (artifact.Artifact, error) {
	landed, err := s.landedDocument(ctx, id)
	return landed.document, err
}

// landedDocument is a document as the target branch holds it, with its path and
// the commit it was read at.
type landedDocument struct {
	document     artifact.Artifact
	path, commit string
}

// errNotLanded is a document the target branch does not hold.
var errNotLanded = errors.New("it has not landed")

func (s *Session) landedDocument(ctx context.Context, id string) (landedDocument, error) {
	id = strings.TrimSpace(id)
	path, err := s.options.Documents.WritePath(artifact.Write{Action: artifact.WriteRevise, ID: id})
	if err != nil {
		return landedDocument{}, fmt.Errorf("there is no document %q the harness knows: %w", id, err)
	}
	file, err := s.options.DocumentLandings.OnTarget(ctx, path)
	if err != nil {
		return landedDocument{}, fmt.Errorf("%s could not be read on the target branch: %w", path, err)
	}
	if !file.Found {
		return landedDocument{}, fmt.Errorf("document %q is not on the target branch %s, so %w", id, file.Branch, errNotLanded)
	}
	document, err := artifact.ParseDocument(file.Content)
	if err != nil {
		return landedDocument{}, fmt.Errorf("%s could not be read as a document on the target branch: %w", path, err)
	}
	return landedDocument{document: document, path: path, commit: file.Commit}, nil
}

// unansweredQuestion is the question a change to the passage asks the operator
// and he has not answered, and empty where there is none. A waiting revision's
// question is answered once the revision is confirmed. A proposed change's is
// answered by his own decision on it, or by his confirming the revision that
// carries it; its owner's approval alone leaves it to be asked with that
// revision.
//
// A revision names a passage the document already holds by its identity, and
// uses an address only for one it adds, which may be where another passage
// stands now. A proposal may name a passage either way.
func (s *Session) unansweredQuestion(document string, passage artifact.PassageEntry) (string, error) {
	conversations, err := s.options.Store.Recorded()
	if err != nil {
		return "", err
	}
	// This conversation's writes are read as they stand now, not as last saved.
	writes := s.undecidedWrites()
	for _, conversation := range conversations {
		if conversation.ConversationID != s.state.ConversationID {
			writes = append(writes, conversation.PendingWrites...)
		}
	}
	for _, write := range writes {
		if asked := write.Impact.Asked(); asked != nil && write.Publication == nil && strings.TrimSpace(write.Artifact) == document && changes(write.Impact, passage.ID) {
			return asked.Asks, nil
		}
	}
	if s.options.Amendments == nil {
		return "", nil
	}
	records, err := s.options.Amendments.List()
	if err != nil {
		return "", err
	}
	proposals := amendment.Pending(records)
	for _, approved := range amendment.Unlanded(records) {
		confirmed := len(approved.Carried) > 0 || slices.ContainsFunc(writes, func(write runstate.PendingWrite) bool {
			return write.Publication != nil && slices.Contains(write.Carries, approved.Proposal.ID)
		})
		if approved.Approval.Decider == amendment.DeciderOwner && !confirmed {
			proposals = append(proposals, approved.Proposal)
		}
	}
	for _, proposal := range proposals {
		if asked := proposal.Impact.Asked(); asked != nil && proposal.Artifact == document && changes(proposal.Impact, passage.ID, passage.At) {
			return asked.Asks, nil
		}
	}
	return "", nil
}

// changes reports whether an account says its change edits the passage known by
// any of these names.
func changes(impact *artifact.Impact, names ...string) bool {
	return slices.ContainsFunc(impact.Passages, func(entry artifact.PassageImpact) bool {
		return slices.Contains(names, strings.TrimSpace(entry.Passage))
	})
}

// passagesNote is the lines an item's notes gain for the passages it serves and
// the ones it no longer does, set apart from what stands before them, and empty
// where there are none.
func passagesNote(serving, ended []goal.ServedPassage) string {
	if len(serving)+len(ended) == 0 {
		return ""
	}
	lines := make([]string, 0, len(serving)+len(ended))
	for _, passage := range serving {
		lines = append(lines, passage.Note())
	}
	for _, passage := range ended {
		lines = append(lines, passage.EndedNote())
	}
	return "\n\n" + strings.Join(lines, "\n")
}

// endedPassages is each passage named as no longer served, as the item records
// it now, or why one may not be. The document is not asked: it may no longer have
// the passage, and a question about the passage holds back only new links.
func endedPassages(id string, held []goal.ServedPassage, named []ServedPassage) ([]goal.ServedPassage, string) {
	var ended []goal.ServedPassage
	var problems []string
	for _, each := range named {
		each = each.trimmed()
		at := slices.IndexFunc(held, goal.ServedPassage{Document: each.Document, Passage: each.Passage}.Same)
		if at < 0 {
			problems = append(problems, fmt.Sprintf("%s does not say it serves %s of %s now, so there is no link to end", id, singleLine(each.Passage, maxTrackerFailureBytes), singleLine(each.Document, maxTrackerFailureBytes)))
			continue
		}
		ended = append(ended, held[at])
	}
	if len(problems) > 0 {
		return nil, "nothing was changed: " + strings.Join(problems, "; ")
	}
	return ended, ""
}

// recordServedPassages carries out "serves": it adds a line for each passage
// the item does not already say it serves at the document's current revision,
// and one for each it no longer serves, does the same for the documents it
// builds and for whether it counts as an epic, and changes nothing else.
func (s *Session) recordServedPassages(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	id := strings.TrimSpace(action.ID)
	if outcome.target == nil {
		outcome.Failure = "the item could not be read, so what it already serves is not known and nothing was changed"
		return
	}
	notes := outcome.target.Notes
	held, built := goal.PassagesIn(notes), goal.BuildsIn(notes)
	if action.buildsNothing() && len(built) > 0 {
		outcome.Failure = fmt.Sprintf(`nothing was changed: %s says it builds %s, so an empty "builds" is not the answer; if it no longer does, end that by name in "builds_ended" and leave "builds" out`, id, describeBuilds(built))
		return
	}
	serving, refusal := s.servedPassages(ctx, action.Passages)
	var ended []goal.ServedPassage
	if refusal == "" {
		ended, refusal = endedPassages(id, held, action.Ended)
	}
	var building, unbuilt []goal.BuiltDocument
	if refusal == "" {
		building, refusal = s.builtDocuments(ctx, action.Builds)
	}
	if refusal == "" {
		unbuilt, refusal = endedBuilds(id, built, action.BuildsEnded)
	}
	if refusal != "" {
		outcome.Failure = refusal
		return
	}
	added := slices.DeleteFunc(slices.Clone(serving), func(passage goal.ServedPassage) bool { return slices.Contains(held, passage) })
	started := slices.DeleteFunc(slices.Clone(building), func(document goal.BuiltDocument) bool { return slices.Contains(built, document) })
	nothing := action.buildsNothing() && !goal.SaysBuildsNothing(notes)
	answer := action.Epic
	if epic, answered := goal.EpicAnswer(notes); answer != nil && answered && epic == *answer {
		answer = nil
	}
	if len(added)+len(ended)+len(started)+len(unbuilt) == 0 && !nothing && answer == nil {
		var already []string
		if len(serving) > 0 {
			already = append(already, "serves "+describePassages(serving))
		}
		if len(building) > 0 {
			already = append(already, "builds "+describeBuilds(building))
		}
		if action.buildsNothing() {
			already = append(already, "builds no document")
		}
		if action.Epic != nil {
			already = append(already, describeEpicAnswer(*action.Epic))
		}
		outcome.applied("%s already says it %s, so nothing was added", id, strings.Join(already, ", and "))
		return
	}
	what, recorded := "Linked to the agreed passages it serves", []string{}
	if len(added) > 0 {
		recorded = append(recorded, "serves "+describePassages(added))
	}
	if len(ended) > 0 {
		what = "Recorded which agreed passages it serves and no longer serves"
		if len(added) == 0 {
			what = "Recorded as no longer serving an agreed passage"
		}
		recorded = append(recorded, "no longer serves "+describeEnded(ended))
	}
	if len(started)+len(unbuilt) > 0 || nothing {
		if len(recorded) == 0 {
			what = "Recorded which documents it builds"
		} else {
			what += ", and which documents it builds"
		}
	}
	if len(started) > 0 {
		recorded = append(recorded, "builds "+describeBuilds(started))
	}
	if len(unbuilt) > 0 {
		names := make([]string, 0, len(unbuilt))
		for _, document := range unbuilt {
			names = append(names, document.Document)
		}
		recorded = append(recorded, "no longer builds "+strings.Join(names, ", "))
	}
	if nothing {
		recorded = append(recorded, "builds no document")
	}
	if answer != nil {
		if len(recorded) == 0 {
			what = "Recorded whether it counts as an epic"
		} else {
			what += ", and whether it counts as an epic"
		}
		recorded = append(recorded, describeEpicAnswer(*answer))
	}
	change := beads.WorkItemChange{AppendNotes: s.trackerProvenance(what, action.Reason) + passagesNote(added, ended) + buildsNote(started, unbuilt, nothing) + epicNote(answer)}
	if _, err := s.options.Tracker.Update(ctx, id, change); err != nil {
		outcome.fail(err)
		return
	}
	outcome.applied("recorded that %s %s", id, strings.Join(recorded, ", and "))
}

// describeEnded names passages for a person with no revision, as the line that
// ends a link has none.
func describeEnded(ended []goal.ServedPassage) string {
	named := make([]string, 0, len(ended))
	for _, passage := range ended {
		named = append(named, passage.Passage+" of "+passage.Document)
	}
	return strings.Join(named, ", ")
}

// describePassages names passages for a person, each at its revision.
func describePassages(serving []goal.ServedPassage) string {
	named := make([]string, 0, len(serving))
	for _, passage := range serving {
		named = append(named, fmt.Sprintf("%s of %s at revision %d", passage.Passage, passage.Document, passage.Revision))
	}
	return strings.Join(named, ", ")
}

// passageIdentities is the identity of each agreed passage of the document a
// revision writes, by its address, for an outcome that names one by address. A
// revision that cannot be prepared gives none; what is wrong with it is
// refused on its own account.
func (s *Session) passageIdentities(write artifact.Write) map[string]string {
	documents, ok := s.options.Documents.(editedDocuments)
	if !ok || write.Action != artifact.WriteRevise {
		return nil
	}
	edits, err := documents.WriteEdits(s.state.Role, write)
	if err != nil {
		return nil
	}
	identities := map[string]string{}
	for _, entry := range edits.Recorded.Passages {
		identities[entry.At] = entry.ID
	}
	return identities
}

// servesOtherPassages refuses an outcome naming work that says it serves other
// passages of the document and not the one edited: the two records of one link
// would disagree. Work that names no passage of the document disagrees with
// nothing.
func servesOtherPassages(label string, item beads.WorkItem, document, passage string, identities map[string]string) error {
	passage = strings.TrimSpace(passage)
	if identity := identities[passage]; identity != "" {
		passage = identity
	}
	serving := goal.PassagesIn(item.Notes)
	serving = slices.DeleteFunc(serving, func(each goal.ServedPassage) bool { return each.Document != document })
	if len(serving) == 0 || slices.ContainsFunc(serving, func(each goal.ServedPassage) bool { return each.Passage == passage }) {
		return nil
	}
	return fmt.Errorf(`%s names %s, and that item says it serves %s and not this passage; name work that serves this passage, or write "open" and settle the edit once the Lead Product Manager or the development manager has recorded with "serves" that the item serves it`,
		label, item.ID, describePassages(serving))
}
