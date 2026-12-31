package chat

// Work saying which documents it builds
// (docs/designs/what-is-built-and-what-is-wanted.md, rulings 1, 2 and 15). A
// creation says it in "builds", and "serves" says it of an item already admitted
// and ends it in "builds_ended". Each answer is a line in the item's notes
// (internal/goal/builds.go). A creation whose text names a document not wholly
// built, and that gives no "builds", is refused back; every item that comes to
// be another way is on the Lead Product Manager's list instead
// (internal/readmodel/unansweredbuilds.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// buildsClause is what every role that may create work is told about saying
// which document it builds.
const buildsClause = `"builds" on a "create" says which documents the work builds, at most 3, each by its document's identifier, such as "builds":["lending-tools"]. A work item builds a document when its change makes something true that the document says is wanted; naming the document in passing is not building it, and "builds":[] says the work builds none. Give it, with the document or with the empty list, wherever the title or description names a document marked proposed or partly built, by its path, its file name, or an identifier of three or more words or with a digit in it: a creation that names one and gives no "builds" is refused back, naming the document and both answers. Each document must be on the target branch and be a design, specification, decision, part description or guide. The harness adds one line for each to the item's notes, or one saying it builds no document. These lines are written only this way: other text holding one is refused.`

// servesBuildsClause is what the roles that hold "serves" are told besides.
const servesBuildsClause = `"serves" takes "builds" too, for an item already admitted, open or closed, and "builds_ended" in the same shape, naming each document the item no longer builds. A "serves" gives at least one of "passages", "ended", "builds", "builds_ended" and "epic", so it may name a document and no passage, and never one document in both. An empty "builds" is refused on an item that says it builds a document: end that link by name in "builds_ended".`

// buildsProblems is what is wrong with the documents an action says the work
// builds, or no longer builds, that the action alone shows.
func (a TrackerAction) buildsProblems() []error {
	problems := append(buildsListProblems("builds", a.Builds), buildsListProblems("builds_ended", a.BuildsEnded)...)
	for _, document := range trimmedItems(a.BuildsEnded) {
		if slices.Contains(trimmedItems(a.Builds), document) {
			problems = append(problems, fmt.Errorf(`%s is in both "builds" and "builds_ended"; an item builds a document or no longer does, so name it in one`, document))
		}
	}
	return problems
}

func buildsListProblems(list string, documents []string) []error {
	var problems []error
	if len(documents) > goal.MaxBuiltDocuments {
		problems = append(problems, fmt.Errorf("%s names %d documents, limit is %d", list, len(documents), goal.MaxBuiltDocuments))
	}
	var named []string
	for index, document := range documents {
		switch document = strings.TrimSpace(document); {
		case document == "" || strings.ContainsAny(document, " \t\r\n"):
			problems = append(problems, fmt.Errorf("%s[%d] is %q, and has to be a document's identifier", list, index, document))
		case slices.Contains(named, document):
			problems = append(problems, fmt.Errorf("%s names %s twice", list, document))
		}
		named = append(named, document)
	}
	return problems
}

// writtenLineProblem refuses text a role wrote for an item's notes that holds a
// line only the harness writes there, where nothing would have checked it.
func writtenLineProblem(text string) error {
	if goal.HoldsPassageLine(text) {
		return fmt.Errorf(`the text holds a line opening %q or %q, which only the harness writes, once it has checked the passage; name the passage in "passages", on a "create" or a "serves", or in "ended", on a "serves"`, goal.PassagePrefix, goal.EndedPrefix)
	}
	if goal.HoldsBuildsLine(text) {
		return fmt.Errorf(`the text holds a line opening %q or %q, or the line %q, which only the harness writes, once it has checked the document; name the document in "builds", on a "create" or a "serves", or in "builds_ended", on a "serves"`, goal.BuildsPrefix, goal.BuildsEndedPrefix, goal.BuildsNothing)
	}
	if _, answered := goal.EpicAnswer(text); answered {
		return fmt.Errorf(`the text holds the line %q or %q, which only the harness writes; say whether the item counts as an epic in "epic", on a "create" or a "serves"`, goal.CountsAsEpic, goal.NotAnEpic)
	}
	return nil
}

// refuseWrittenLines refuses a document that answers items where anything the
// role wrote that goes into their notes (rulingNote) holds one of those lines:
// its title, its reason, its hold's reason or its text. It is asked once settles
// are joined, because a settle can name items a waiting document did not answer.
func refuseWrittenLines(writes []artifact.Write) error {
	for _, write := range writes {
		if len(trimmedItems(write.Answers)) == 0 {
			continue
		}
		texts := []struct{ field, text string }{{"title", write.Title}, {"reason", write.Reason}, {"body", write.Body}}
		if write.Hold != nil {
			texts = append(texts, struct{ field, text string }{"hold.reason", write.Hold.Reason})
		}
		for _, each := range texts {
			if err := writtenLineProblem(each.text); err != nil {
				return fmt.Errorf("the %s of document %s goes into the notes of the items it answers: %w", each.field, strings.TrimSpace(write.ID), err)
			}
		}
	}
	return nil
}

// builtDocuments is each document named, at the revision it stands at on the
// target branch, or why one of them may not be named.
func (s *Session) builtDocuments(ctx context.Context, named []string) ([]goal.BuiltDocument, string) {
	if len(named) == 0 {
		return nil, ""
	}
	if s.options.Documents == nil || s.options.DocumentLandings == nil {
		return nil, "nothing is wired to this conversation to read the documents on the target branch, so no document could be checked and nothing was changed"
	}
	var building []goal.BuiltDocument
	var problems []string
	for _, id := range named {
		id = strings.TrimSpace(id)
		document, err := s.documentOnTarget(ctx, id)
		switch {
		case err != nil:
			problems = append(problems, singleLine(err.Error(), maxTrackerFailureBytes))
		case !artifact.CarriesBuilt(document.Kind):
			problems = append(problems, fmt.Sprintf("%s is a %s document, which nothing builds; a work item builds a design, specification, decision, part description or guide", id, document.Kind))
		default:
			building = append(building, goal.BuiltDocument{Document: id, Revision: document.RevisionNumber()})
		}
	}
	if len(problems) > 0 {
		return nil, "nothing was changed: " + strings.Join(problems, "; ")
	}
	return building, ""
}

// endedBuilds is each document named as no longer built, as the item records it
// now, or why one may not be. The document is not asked, because it may be gone.
func endedBuilds(id string, held []goal.BuiltDocument, named []string) ([]goal.BuiltDocument, string) {
	var ended []goal.BuiltDocument
	var problems []string
	for _, document := range trimmedItems(named) {
		at := slices.IndexFunc(held, func(each goal.BuiltDocument) bool { return each.Document == document })
		if at < 0 {
			problems = append(problems, fmt.Sprintf("%s does not say it builds %s now, so there is no link to end", id, singleLine(document, maxTrackerFailureBytes)))
			continue
		}
		ended = append(ended, held[at])
	}
	if len(problems) > 0 {
		return nil, "nothing was changed: " + strings.Join(problems, "; ")
	}
	return ended, ""
}

// buildsNote is the lines an item's notes gain for the documents it builds, the
// ones it no longer does, and its building none, and empty where there are none.
func buildsNote(building, ended []goal.BuiltDocument, nothing bool) string {
	var lines []string
	for _, document := range building {
		lines = append(lines, document.Note())
	}
	for _, document := range ended {
		lines = append(lines, document.EndedNote())
	}
	if nothing {
		lines = append(lines, goal.BuildsNothing)
	}
	if len(lines) == 0 {
		return ""
	}
	return "\n\n" + strings.Join(lines, "\n")
}

// buildsNothing reports an action answering that the item builds no document:
// its list is there and empty.
func (a TrackerAction) buildsNothing() bool { return a.Builds != nil && len(a.Builds) == 0 }

// describeBuilds names documents for a person, each at its revision.
func describeBuilds(building []goal.BuiltDocument) string {
	named := make([]string, 0, len(building))
	for _, document := range building {
		named = append(named, fmt.Sprintf("%s at revision %d", document.Document, document.Revision))
	}
	return strings.Join(named, ", ")
}

// unbuiltNamed is each document the text names that is marked proposed or partly
// built on the target branch. A document that has not landed is not one a
// creation could answer with, and one the target branch cannot be read for is
// taken as the checkout holds it.
func (s *Session) unbuiltNamed(ctx context.Context, text string) []artifact.Artifact {
	documents, ok := s.options.Documents.(readmodel.WrittenDocuments)
	if !ok {
		return nil
	}
	// Documents that cannot be read ask nothing here. The item is then on the
	// Lead Product Manager's list, whose own reading says what is wrong.
	set, err := documents.Load()
	if err != nil {
		return nil
	}
	var unbuilt []artifact.Artifact
	var marks map[string]string
	for _, document := range set.InForce() {
		if !artifact.CarriesBuilt(document.Kind) || !document.NamedIn(text) {
			continue
		}
		if s.options.DocumentLandings != nil {
			landed, err := s.documentOnTarget(ctx, document.ID)
			if errors.Is(err, errNotLanded) {
				continue
			}
			if err == nil {
				landed.Path = document.Path
				document = landed
			}
		}
		if marks == nil && s.options.DocumentMarks != nil {
			if marks, err = s.options.DocumentMarks(ctx); err != nil || marks == nil {
				marks = map[string]string{}
			}
		}
		document = readmodel.Marked([]artifact.Artifact{document}, marks)[0]
		if readmodel.NotWhollyBuilt(document) {
			unbuilt = append(unbuilt, document)
		}
	}
	return unbuilt
}

// unansweredBuild refuses a creation whose text names a document not wholly
// built and that does not say whether the work builds it, giving both answers
// whole so that either can be sent as it stands.
func (s *Session) unansweredBuild(ctx context.Context, action TrackerAction) string {
	if action.Builds != nil {
		return ""
	}
	unbuilt := s.unbuiltNamed(ctx, action.Title+"\n"+action.Description)
	if len(unbuilt) == 0 {
		return ""
	}
	var named, ids []string
	for _, document := range unbuilt {
		named = append(named, fmt.Sprintf("%q (%s), marked %q", singleLine(document.Title, maxSurveyTitleBytes), document.Path, readmodel.BuiltSays(document)))
		ids = append(ids, document.ID)
	}
	choose := ""
	if len(ids) > 1 {
		choose = fmt.Sprintf(", leaving out any it only names and giving at most %d", goal.MaxBuiltDocuments)
	}
	answer, err := json.Marshal(ids[:min(len(ids), goal.MaxBuiltDocuments)])
	if err != nil {
		return "nothing was created: " + err.Error()
	}
	return fmt.Sprintf(`nothing was created: its text names %s, and the action does not say whether the work builds what that says. Send the same "create" again with one of these two answers. If the work builds it, add "builds":%s%s. If the work only names it and builds no document, add "builds":[]`,
		strings.Join(named, " and "), answer, choose)
}

// uncarriedBuilds says of a creation put to the operator as a proposal that its
// answer was not carried, and is empty where it gave none.
func (s *Session) uncarriedBuilds(ctx context.Context, action TrackerAction) string {
	if action.Builds == nil {
		return ""
	}
	const uncarried = `; a proposal does not carry "builds" either`
	if len(s.unbuiltNamed(ctx, action.Title+"\n"+action.Description)) > 0 {
		return uncarried + ", and the Lead Product Manager will be asked which document the item builds once it is admitted"
	}
	if action.buildsNothing() {
		return uncarried + ", and nothing is lost by it, because the item names no document still to be built"
	}
	return uncarried + ", and because the item's text names no document still to be built, nothing will ask the Lead Product Manager for it: tell the Lead Product Manager which document it builds once it is admitted"
}
