package readmodel

// The Design Documents page's reading: every document that covers code, where
// it stands against the target branch, and the links the page offers for it.
// It is worked out by internal/doccoverage from document headers, the target
// branch's history, the record of document checks and the work recorded as
// building each document, so it makes no provider call and spends nothing. Beside them it reads the harness's record of the documents epic
// mode keeps waiting, which it lists as a group of their own. The one thing it
// writes is the reading copy of the documents the Open links point at, in the
// harness's state folder, never the project's checkout.

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// DesignDocumentSources is what the reading is taken from.
type DesignDocumentSources struct {
	// Documents lists the documents in force with their headers.
	Documents func() ([]doccoverage.Document, error)
	// Checks is the latest quick check of each document after a landing, from
	// the record of document checks (internal/doccheck). Nil reads none.
	Checks func() (map[string]doccoverage.CheckResult, error)
	// Git reads the target branch: the primary checkout, whose HEAD is it.
	Git doccoverage.Git
	// CodeFolders is product.code_folders and DocumentHomes the document
	// homes: together they say which tracked files are code, for the count of
	// code no part description covers (doccoverage.Uncovered).
	CodeFolders   []string
	DocumentHomes []string
	// StateRoot is the harness's state folder, where the reading copy of the
	// documents is kept. Empty, the page offers no Open links.
	StateRoot string
	// Editor is the editor kind an Open link is made for.
	Editor string
	// Remote is the Git remote whose web pages the comparison links point at.
	Remote string
	// Held lists the documents epic mode keeps waiting because they serve none
	// of the open epics (ReadHeldDocuments). Nil lists none.
	Held func() ([]HeldDocument, error)
	// Budget reads the week's budget for document upkeep, which the quick
	// check and the scheduled document pass spend against. Nil reads none.
	Budget func() (doccheck.Budget, error)
	// UpkeepRoom reads how many places for waiting documents the architect's
	// document upkeep conversation has free. Nil reads none.
	UpkeepRoom func() (int, error)
	// Rounds reads the lines the rounds of checks added to the record of
	// document checks (doccheck.RoundRecord), for the line on checks missed.
	// Nil reads none, and the reading has no such line.
	Rounds func() ([]doccheck.RoundRecord, error)
	// Tree asks for the document tree the Design Documents page draws: every
	// document in it with its level and its size at the reading's commit.
	// `yoyo status` leaves it off, since it shows none of it.
	Tree bool
	// MarkRefused are documents whose header holds a built value that is none
	// it may hold, which Documents leaves out. The tree shows each with that
	// said, and nothing counts one due.
	MarkRefused []doccoverage.Document
	// Conversations reads every role's conversation record, for each tree
	// document's stage (documentStages), and Landed is the target branch's copy
	// of a document, so a revision it has already taken is not counted. Nil
	// Conversations says every document is merged.
	Conversations func() ([]runstate.Conversation, error)
	Landed        runstate.LandedDocument
	// Confirmations says which of those revisions the harness confirms by
	// itself, so a revision is said to be the operator's to approve only where
	// what waits on him says so (readDocumentApprovals).
	Confirmations DocumentConfirmations
	// Scope reads the open epics and the code their members touch while epic
	// mode is on, the same reading `yoyo document due` marks documents by, so
	// the page can say which documents due can be worked now. Nil, or a scope
	// that is off, makes every document due one that can.
	Scope func(context.Context) (maystart.Scope, error)
	// MarksProblem is what could not be read for the documents' marks.
	MarksProblem string
	Now          func() time.Time
}

// DesignDocuments is the reading.
type DesignDocuments struct {
	ObservedAt time.Time `json:"observed_at"`
	// Commit is the target branch's commit the reading was taken at.
	Commit string `json:"commit"`
	// Due is how many documents need an update or a review, the number the
	// main page shows beside its link to the page.
	Due         int `json:"due"`
	NeedsUpdate int `json:"needs_update"`
	NeedsReview int `json:"needs_review"`
	Current     int `json:"current"`
	// UncoveredCode is how many code files no part description covers. Each
	// is due a part description, and `yoyo document uncovered` lists them.
	UncoveredCode int `json:"uncovered_code"`
	// Contradicted is how many documents were found, after a landing, to
	// contradict another document, and so need an update
	// (docs/designs/documents-pass.md, decision 15). They are counted among
	// NeedsUpdate too.
	Contradicted int `json:"contradicted"`
	// Unmarked is each standing contradiction between two product documents,
	// which marks neither and so is on no document below and in no count. The
	// page of each of the two shows it. One is left out once either document
	// has been revised since and no longer holds the words quoted from it. It
	// is read where the tree is.
	Unmarked []doccoverage.Contradiction `json:"unmarked,omitempty"`
	// Documents is every document that covers code, or that a check or the
	// review of every design put on the list: needs update first, then needs
	// review, then current, the latest first within each.
	Documents []DesignDocument `json:"documents"`
	// Oldest is the document due that has waited longest, nil where none is.
	Oldest *DesignDocument `json:"oldest,omitempty"`
	// Editor is the editor kind the Open links are made for.
	Editor string `json:"editor"`
	// LinkProblem says why the Open links are missing, empty where they are
	// there.
	LinkProblem string `json:"link_problem,omitempty"`
	// Held is each document epic mode keeps waiting because it serves none of
	// the open epics, with who has to act next: the group the page shows above
	// needs update, as status lists it. HeldProblem says why it could not be
	// read, empty where it was.
	Held        []HeldDocument `json:"held"`
	HeldProblem string         `json:"held_problem,omitempty"`
	// Budget is the week's budget for document upkeep, nil where it was not
	// read, and BudgetProblem why it could not be.
	Budget        *doccheck.Budget `json:"budget,omitempty"`
	BudgetProblem string           `json:"budget_problem,omitempty"`
	// UpkeepFull says the architect's document upkeep conversation has no
	// place left for a waiting document, so the scheduled pass writes no
	// revision until one is settled, and UpkeepProblem why that could not be
	// read.
	UpkeepFull    bool   `json:"upkeep_full,omitempty"`
	UpkeepProblem string `json:"upkeep_problem,omitempty"`
	// MissedChecks is what the rounds of checks missed (doccheck.MissedChecks),
	// nil where the rounds were not asked for or could not be read, which
	// MissedChecksProblem then says.
	MissedChecks        *doccheck.MissedChecks `json:"missed_checks,omitempty"`
	MissedChecksProblem string                 `json:"missed_checks_problem,omitempty"`
	// Tree is every document in the document tree, for the page's tree, and
	// Overview the id at its top, empty where none is recorded. Both are empty
	// where the tree was not asked for.
	Tree     []TreeDocument `json:"tree,omitempty"`
	Overview string         `json:"overview,omitempty"`
	// EpicMode says epic mode is on, so a document due outside the open epics
	// is held until it ends (decision 16). WorkableNow counts the documents due
	// that can be worked now and WaitingForEpics those held; ScopeProblem says
	// why the open epics could not be read, in which case every document due
	// is counted as one that can be worked now.
	EpicMode        bool   `json:"epic_mode,omitempty"`
	WorkableNow     int    `json:"workable_now"`
	WaitingForEpics int    `json:"waiting_for_epics"`
	ScopeProblem    string `json:"scope_problem,omitempty"`
	// MarksProblem says why the marks may not be up to date, empty where they
	// are.
	MarksProblem string `json:"marks_problem,omitempty"`
	// WorkableBytes and HeldBytes are the sizes, below their headers, of the
	// documents due that can be worked now and of those held, added up from
	// the tree's sizes; both are zero where the tree was not asked for, and a
	// document whose size could not be read adds nothing.
	WorkableBytes int `json:"workable_bytes"`
	HeldBytes     int `json:"held_bytes"`
	// HeldRelease says how a held document is released, set where any is
	// held, so the page's summary uses the words status does.
	HeldRelease string `json:"held_release,omitempty"`
	// UnplacedHeld is how many held documents sit in the tree's branch of
	// documents not placed yet; each tree line carries its own (HeldBelow).
	UnplacedHeld int `json:"unplaced_held"`
	// UnplacedUnderSays is how many documents sit directly under that branch,
	// in the words each tree line's DirectlyUnderSays has.
	UnplacedUnderSays string `json:"unplaced_under_says,omitempty"`
	// texts is each tree document's text below its header at Commit, by id,
	// kept in memory with the reading so search looks through every document
	// without reading Git again (SearchDocuments). It is never served whole.
	texts map[string]string
	// invariants is each active architectural invariant, which the tree leaves
	// out, so a conflict with one can name it (documentconflicts.go). It is
	// kept where the tree is, and is never served.
	invariants []TreeDocument
	// graph is what the documents connect to, worked out from texts the first
	// time a page asks and kept with the reading (documentlinks.go).
	graph *keptGraph
}

// DesignDocument is one document on the page.
type DesignDocument struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	// Built is the document's built value, "built not stated" where its
	// header should say and does not, or empty for a kind that carries none.
	// The page shows it first.
	Built string            `json:"built,omitempty"`
	State doccoverage.State `json:"state"`
	// StandsSays is State in the words `yoyo document behind` prints
	// (doccoverage.Standing.StandsSays), for the line Line says.
	StandsSays string `json:"-"`
	// LateDays is how many whole days it has been behind the code.
	LateDays int `json:"late_days"`
	// DueSince is when it came to need an update or a review, the zero time
	// for a current document, and for one due whose time is not known.
	DueSince time.Time `json:"due_since,omitzero"`
	// NeverChecked says no check has ever compared it with the code it covers
	// (doccoverage.Standing).
	NeverChecked bool `json:"never_checked,omitempty"`
	// Finding is what the last check found.
	Finding string `json:"finding"`
	// CodeState and CodeFinding are where it stands against the code alone and
	// what the last check of that found, apart from any contradiction with
	// another document (doccoverage.Standing). Both are empty where only a
	// contradiction put it here.
	CodeState   doccoverage.State `json:"code_state,omitempty"`
	CodeFinding string            `json:"code_finding,omitempty"`
	// PlanFinding is why a planned document is due, which the pages say in
	// place of CodeFinding.
	PlanFinding string `json:"plan_finding,omitempty"`
	// Found is what the check that found it untrue recorded, nil where none
	// did.
	Found *FoundUntrue `json:"found,omitempty"`
	// MarkQuestion is why its mark, how much of it is built, is in question or
	// left for its owner, in a sentence; it is no result of a check against the
	// code. UntrueByReading is what the daily reading of what is built found
	// untrue of a document that covers no code.
	MarkQuestion    string `json:"mark_question,omitempty"`
	UntrueByReading string `json:"untrue_by_reading,omitempty"`
	// Changes is how many commits to the code it covers have landed since it
	// was last checked.
	Changes int `json:"changes"`
	// CompareURL is the forge's comparison of those commits, empty where
	// there are none or the forge's pages cannot be named.
	CompareURL string `json:"compare_url,omitempty"`
	// OpenURL opens the document's reading copy in the configured editor.
	OpenURL string `json:"open_url,omitempty"`
	// WorkableNow says a document due can be worked now: epic mode is off, or
	// the document is inside an open epic. It is false for a current one.
	WorkableNow bool `json:"workable_now,omitempty"`
	// HeldSays is set on a document due that epic mode holds: the label shown
	// beside its state and how it is released (doccoverage.HeldSays). It is
	// empty for every other document.
	HeldSays string `json:"held_says,omitempty"`
	// Contradictions are what the document was found to contradict, each with
	// both passages and the commit they were read at; empty for most.
	Contradictions []doccoverage.Contradiction `json:"contradictions,omitempty"`
}

// FoundUntrue is what a check that found a document untrue recorded, as a page
// says it: the reason in a sentence, or that none was recorded, when, and a link
// to the part of the document it is about, its words and its address both empty
// where no part was recorded.
type FoundUntrue struct {
	Says    string    `json:"says"`
	At      time.Time `json:"at,omitzero"`
	Link    string    `json:"link,omitempty"`
	Address string    `json:"address,omitempty"`
}

// foundUntrue is found for the page of the document id names.
func foundUntrue(id string, found *doccoverage.Found) *FoundUntrue {
	if found == nil {
		return nil
	}
	page := &FoundUntrue{Says: found.Reason(), At: found.At}
	switch {
	case found.OneSection():
		page.Link = "Open the section it is about, “" + found.FirstSection + "”"
	case found.FirstSection != "":
		page.Link = "Open where the part it is about begins: it runs from “" + found.FirstSection + "” to “" + found.LastSection + "”"
	case found.LastSection != "":
		page.Link = "Open where the part it is about begins: it runs from the top to “" + found.LastSection + "”"
	default:
		return page
	}
	page.Address = DocumentAddress(id)
	if found.FirstSection != "" {
		page.Address += "#" + url.PathEscape(artifact.HeadingAnchor(found.FirstSection))
	}
	return page
}

// ReadDesignDocuments takes the reading. An error is the documents or the
// target branch not being readable at all; a reading copy that could not be
// refreshed costs the Open links only, and LinkProblem says why.
func ReadDesignDocuments(ctx context.Context, sources DesignDocumentSources) (DesignDocuments, error) {
	now := time.Now
	if sources.Now != nil {
		now = sources.Now
	}
	Step(ctx, "reading the document tree")
	documents, err := sources.Documents()
	if err != nil {
		return DesignDocuments{}, err
	}
	head, err := sources.Git.Head(ctx)
	if err != nil {
		return DesignDocuments{}, err
	}
	var checks map[string]doccoverage.CheckResult
	if sources.Checks != nil {
		if checks, err = sources.Checks(); err != nil {
			return DesignDocuments{}, err
		}
	}
	Step(ctx, "comparing each document with the code it covers on the target branch")
	standings, err := doccoverage.Stand(ctx, sources.Git, documents, head, checks)
	if err != nil {
		return DesignDocuments{}, err
	}
	files, err := sources.Git.TrackedFiles(ctx, head)
	if err != nil {
		return DesignDocuments{}, err
	}
	uncovered := len(doccoverage.Uncovered(documents, files, sources.CodeFolders, sources.DocumentHomes))
	editor := sources.Editor
	if editor == "" {
		editor = doccoverage.DefaultEditor
	}
	reading := DesignDocuments{ObservedAt: now(), Commit: head, Editor: editor, MarksProblem: sources.MarksProblem, UncoveredCode: uncovered, Documents: []DesignDocument{}, Held: []HeldDocument{}}
	// The documents kept waiting are read from the harness's own records rather
	// than the documents' headers; one that cannot be read costs that group
	// only, and the reading says why.
	if sources.Held != nil {
		if held, err := sources.Held(); err != nil {
			reading.HeldProblem = err.Error()
		} else if held != nil {
			reading.Held = held
		}
	}
	copyFolder := ""
	if sources.StateRoot == "" {
		reading.LinkProblem = "no state folder is configured, so there is no reading copy to open"
	} else {
		paths := make([]string, 0, len(standings))
		for _, standing := range standings {
			paths = append(paths, standing.Document.Path)
		}
		Step(ctx, "refreshing the harness's copy of the documents")
		copyFolder, err = doccoverage.RefreshReadingCopy(ctx, sources.Git, sources.StateRoot, head, paths)
		if err != nil {
			reading.LinkProblem = "the reading copy of the documents could not be refreshed: " + err.Error()
		}
	}
	if sources.Tree {
		shown := slices.Concat(documents, sources.MarkRefused)
		readable := copyFolder
		if reading.LinkProblem != "" {
			readable = ""
		}
		// The tree's sizes are read from the same copy, so each document in it
		// is copied once for each commit rather than read from Git on every
		// reading. Each is copied on its own, so one the branch does not hold
		// costs its own size and not the Open links.
		if readable != "" {
			for _, document := range shown {
				if inTree(document) {
					_, _ = doccoverage.RefreshReadingCopy(ctx, sources.Git, sources.StateRoot, head, []string{document.Path})
				}
			}
		}
		reading.Tree, reading.Overview, reading.texts = readTree(ctx, sources.Git, shown, head, readable)
		reading.invariants = activeInvariants(documents)
		reading.Unmarked = unmarkedShown(documents, checks, reading.texts)
		reading.graph = &keptGraph{}
		Step(ctx, "reading each document's stage from the conversations' waiting revisions")
		stageTree(reading.Tree, head, sources)
	}
	var scope maystart.Scope
	if sources.Scope != nil {
		if scope, err = sources.Scope(ctx); err != nil {
			reading.ScopeProblem = "which documents are inside the open epics could not be read, so every document due is counted as one that can be worked now: " + err.Error()
			scope = maystart.Scope{}
		}
	}
	reading.EpicMode = scope.On
	web := ""
	if sources.Remote != "" {
		web = doccoverage.WebRepository(sources.Git.RemoteURL(ctx, sources.Remote))
	}
	moved := map[string]string{}
	for _, standing := range standings {
		if sources.Tree {
			moved[standing.Document.ID] = doccoverage.MovedSinceWritten(ctx, sources.Git, standing, head)
		}
		document := DesignDocument{
			ID:           standing.Document.ID,
			Title:        standing.Document.Title,
			Kind:         standing.Document.Kind,
			Path:         standing.Document.Path,
			Built:        standing.Document.BuiltLabel(),
			State:        standing.State,
			StandsSays:   standing.StandsSays(),
			LateDays:     standing.LateDays(reading.ObservedAt),
			DueSince:     standing.DueSince,
			NeverChecked: standing.NeverChecked,
			Finding:      standing.Finding,
			CodeState:    standing.CodeState,
			CodeFinding:  standing.CodeFinding,
			PlanFinding:  standing.PlanFinding,
			MarkQuestion: standing.MarkQuestion,
			Found:        foundUntrue(standing.Document.ID, standing.Found),
			Changes:      len(standing.Changes),
			// What the document contradicts is shown beside it.
			Contradictions: standing.Contradictions,
		}
		if standing.UntrueByReading && standing.CodeState == "" {
			document.UntrueByReading, document.Found = standing.Found.Reason(), nil
		}
		if len(standing.Contradictions) > 0 {
			reading.Contradicted++
		}
		if standing.Behind() {
			document.CompareURL = doccoverage.CompareURL(web, standing.CheckedAt, head)
		}
		if copyFolder != "" && reading.LinkProblem == "" {
			document.OpenURL = doccoverage.OpenURL(editor, filepath.Join(copyFolder, filepath.FromSlash(standing.Document.Path)))
		}
		switch standing.State {
		case doccoverage.StateNeedsUpdate:
			reading.NeedsUpdate++
		case doccoverage.StateNeedsReview:
			reading.NeedsReview++
		default:
			reading.Current++
		}
		if standing.State != doccoverage.StateCurrent {
			// The inside test of decision 16, as `yoyo document due` applies it.
			// A document waiting only for a reading of the code waits for no epic.
			_, inside := scope.Inside(standing.Document.Answers, standing.Document.Covers)
			document.WorkableNow = inside || standing.WaitsOnlyForReading()
			if document.WorkableNow {
				reading.WorkableNow++
			} else {
				reading.WaitingForEpics++
				document.HeldSays = doccoverage.HeldSays(document.ID, standing.Document.Covers)
			}
		}
		reading.Documents = append(reading.Documents, document)
	}
	for at := range reading.Tree {
		reading.Tree[at].Moved = moved[reading.Tree[at].ID]
	}
	reading.LabelTree()
	reading.Due = reading.NeedsUpdate + reading.NeedsReview
	reading.WorkableBytes, reading.HeldBytes = dueSizes(reading.Documents, reading.Tree)
	held := map[string]bool{}
	for _, document := range reading.Documents {
		if document.HeldSays != "" {
			held[document.ID] = true
		}
	}
	reading.UnplacedHeld = countHeldBelow(reading.Tree, reading.Overview, held)
	due := map[string]bool{}
	for _, document := range reading.Documents {
		if document.State == doccoverage.StateNeedsUpdate || document.State == doccoverage.StateNeedsReview {
			due[document.ID] = true
		}
	}
	// A contradiction that marks neither of two is still unsettled in both.
	for _, found := range reading.Unmarked {
		due[found.Lower], due[found.Upper] = true, true
	}
	countUnsettledBelow(reading.Tree, reading.Overview, due)
	reading.UnplacedUnderSays = countDirectlyUnder(reading.Tree, reading.Overview)
	if reading.WaitingForEpics > 0 {
		reading.HeldRelease = doccoverage.HeldReleaseAny
	}
	if sources.Budget != nil {
		if budget, err := sources.Budget(); err != nil {
			reading.BudgetProblem = "the week's budget for document upkeep could not be read: " + err.Error()
		} else {
			reading.Budget = &budget
		}
	}
	if sources.UpkeepRoom != nil {
		if free, err := sources.UpkeepRoom(); err != nil {
			reading.UpkeepProblem = "the places for waiting documents in the architect's document upkeep conversation could not be read: " + err.Error()
		} else {
			reading.UpkeepFull = free <= 0
		}
	}
	if sources.Rounds != nil {
		if rounds, err := sources.Rounds(); err != nil {
			reading.MissedChecksProblem = "the rounds of document checks could not be read: " + err.Error()
		} else {
			nextWeek := time.Time{}
			if reading.Budget != nil {
				nextWeek = reading.Budget.NextWeek
			}
			missed := doccheck.MissedChecksOf(standings, rounds, reading.ObservedAt, nextWeek)
			reading.MissedChecks = &missed
		}
	}
	if oldest, found := doccoverage.Oldest(standings); found {
		for _, document := range reading.Documents {
			if document.ID == oldest.Document.ID {
				reading.Oldest = &document
				break
			}
		}
	}
	order := map[doccoverage.State]int{}
	for index, state := range doccoverage.States() {
		order[state] = index
	}
	sort.SliceStable(reading.Documents, func(i, j int) bool {
		first, second := reading.Documents[i], reading.Documents[j]
		if order[first.State] != order[second.State] {
			return order[first.State] < order[second.State]
		}
		if first.LateDays != second.LateDays {
			return first.LateDays > second.LateDays
		}
		return first.ID < second.ID
	})
	return reading, nil
}

// LabelTree sets each tree line's labels from its own mark, where the document
// stands in Documents, and the revision of it on its way, if any. A mark whose
// document could not be read at the reading's commit says so.
func (d *DesignDocuments) LabelTree() {
	standing := make(map[string]DesignDocument, len(d.Documents))
	for _, document := range d.Documents {
		standing[document.ID] = document
	}
	for at := range d.Tree {
		line := &d.Tree[at]
		stands := standing[line.ID]
		detail := line.Moved
		if line.Mark != nil {
			detail = cmp.Or(detail, line.Mark.NotBuilt)
		}
		line.Labels = doccoverage.Labels(line.Kind, line.Built, len(stands.Contradictions) > 0, stands.CodeState == doccoverage.StateNeedsUpdate, detail)
		if line.SizeProblem != "" {
			line.Labels = markNotRead(line.Labels, line.SizeProblem)
		}
		if step := newVersionSteps[line.Stage.Stage]; step != "" || line.Stage.Yours {
			line.Labels = append(line.Labels, doccoverage.NewVersion(step, line.Stage.Yours))
		}
	}
}

// markNotRead is labels with how much is built said to be unreadable, for the
// reason why; labels that do not say how much is built are left as they are.
func markNotRead(labels []doccoverage.Label, why string) []doccoverage.Label {
	if len(labels) == 0 || labels[0].Short == "" {
		return labels
	}
	return append([]doccoverage.Label{doccoverage.MarkNotRead(why)}, labels[1:]...)
}

// stageTree sets each tree line's stage: the furthest along of the revisions
// the conversations hold for it, or merged where they hold none. Records that
// cannot be read leave every stage unknown, saying why, rather than merged.
// A document with a revision the operator has to approve says so whatever the
// furthest along is.
func stageTree(tree []TreeDocument, head string, sources DesignDocumentSources) {
	stages := map[string]DocumentStage{}
	yours := map[string]bool{}
	problem := ""
	if sources.Conversations != nil {
		if recorded, err := sources.Conversations(); err != nil {
			problem = err.Error()
		} else {
			stages = documentStages(recorded, sources.Landed)
			yours = documentsToApprove(recorded, sources.Confirmations)
		}
	}
	for i := range tree {
		stage, found := stages[tree[i].ID]
		switch {
		case problem != "":
			stage = unknownStage(head, problem)
		case !found:
			stage = mergedStage(head)
		}
		stage.Yours = yours[tree[i].ID]
		tree[i].Stage = stage
	}
}

// dueSizes adds up the sizes of the documents due that can be worked now and
// of those held, from the tree's sizes at the reading's commit.
func dueSizes(documents []DesignDocument, tree []TreeDocument) (workable, held int) {
	sizes := make(map[string]int, len(tree))
	for _, each := range tree {
		if each.Bytes > 0 {
			sizes[each.ID] = each.Bytes
		}
	}
	for _, document := range documents {
		switch {
		case document.State == doccoverage.StateCurrent:
		case document.WorkableNow:
			workable += sizes[document.ID]
		default:
			held += sizes[document.ID]
		}
	}
	return workable, held
}

// BudgetLine is the week's budget for document upkeep in one line for `yoyo
// status`: what is left, or, once it is spent, that the documents due wait
// until the next week begins. It is empty where the budget was not asked for.
func (d DesignDocuments) BudgetLine() string {
	switch {
	case d.BudgetProblem != "":
		return d.BudgetProblem
	case d.Budget == nil:
		return ""
	case d.Budget.Spent() && d.Due > 0:
		return d.Budget.Line() + fmt.Sprintf("; %d document(s) due wait for it", d.Due)
	}
	return d.Budget.Line()
}

// MissedChecksLine is the line on checks missed for `yoyo status`
// (doccheck.MissedChecks.Line), empty where the rounds were not asked for.
func (d DesignDocuments) MissedChecksLine() string {
	switch {
	case d.MissedChecksProblem != "":
		return d.MissedChecksProblem
	case d.MissedChecks == nil:
		return ""
	}
	return d.MissedChecks.Line()
}

// UpkeepLine says, for `yoyo status`, that the architect's document upkeep
// conversation has every place for a waiting document taken, so the
// scheduled pass writes no revision but still checks, and the documents due
// stay listed. It is empty otherwise.
func (d DesignDocuments) UpkeepLine() string {
	switch {
	case d.UpkeepProblem != "":
		return d.UpkeepProblem
	case d.UpkeepFull:
		return fmt.Sprintf("The architect's document upkeep conversation has all %d places for waiting documents taken, so the scheduled document pass writes no revision until one of them lands or is settled; it still checks the documents that need review, and %d document(s) due stay listed.", runstate.MaxPendingWrites, d.Due)
	}
	return ""
}

// Line is the reading in one line for `yoyo status`: how many documents were
// found wrong and how many need a review, in the words `yoyo document behind`
// uses, the one that has waited longest, how many
// are held until epic mode ends and where each is named, how many contradict
// another document, and how many code files no part description
// covers.
func (d DesignDocuments) Line() string {
	var said string
	switch {
	case d.Due == 0 && d.Current == 0:
		said = "documents due: none; no document records the code it covers yet"
	case d.Due == 0:
		said = fmt.Sprintf("documents due: none; all %d that cover code are current", d.Current)
	default:
		said = "documents due: " + doccoverage.FoundWrongSays(d.NeedsUpdate) + ", " + doccoverage.NeedReviewSays(d.NeedsReview)
		if d.Oldest != nil {
			since := "with no record of when it was last true"
			if !d.Oldest.DueSince.IsZero() {
				since = "since " + d.Oldest.DueSince.Local().Format("Jan 2, 2006 15:04 MST")
			}
			said += fmt.Sprintf("; the longest waiting is %s, %s (%s)", d.Oldest.ID, d.Oldest.StandsSays, since)
		}
		said += "; `yoyo document behind` lists them"
	}
	if d.EpicMode && d.WaitingForEpics > 0 {
		said += fmt.Sprintf("; %d can be worked now and %d %s %s, because no open epic covers %s: %s; `yoyo document due` names %s with why, and the Design Documents page marks %s",
			d.WorkableNow, d.WaitingForEpics, plural(d.WaitingForEpics, "is", "are"), doccoverage.HeldLabel,
			plural(d.WaitingForEpics, "it", "them"), doccoverage.HeldReleaseAny,
			plural(d.WaitingForEpics, "it", "each"), plural(d.WaitingForEpics, "it", "them"))
	}
	if d.ScopeProblem != "" {
		said += "; " + d.ScopeProblem
	}
	if d.MarksProblem != "" {
		said += "; " + d.MarksProblem
	}
	if d.Contradicted > 0 {
		said += fmt.Sprintf("; %d of them contradict another document, which nothing refuses", d.Contradicted)
	}
	switch d.UncoveredCode {
	case 0:
		return said
	case 1:
		return said + "; 1 code file has no part description, which `yoyo document uncovered` names"
	}
	return said + fmt.Sprintf("; %d code files have no part description, which `yoyo document uncovered` lists", d.UncoveredCode)
}
