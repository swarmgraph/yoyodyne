package readmodel

// What a change to one passage would affect, for the lines under the editor
// and the impact panel on the page for one document
// (docs/designs/impact-before-work.md, ruling 2). It is worked out each time it
// is asked, from the links the graph is drawn from and from the check of
// waiting documents against admitted work, and is kept nowhere.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// MaxImpactLines is the most a change's list holds; what is left out is
// counted and said.
const MaxImpactLines = 50

// ImpactLine is one thing the change affects, in words: an agreed passage,
// whose Address is where it is read, or admitted work, which has none. The
// address is what the page links to and is never shown.
type ImpactLine struct {
	Name    string `json:"name"`
	Why     string `json:"why"`
	Address string `json:"address,omitempty"`
}

// PassageImpact is what a change to one passage would affect, at Commit. Says
// counts what is listed, or says nothing is; LeftOut says how many more there
// are; and Notes is what is not known, or not in the list.
type PassageImpact struct {
	Commit  string       `json:"commit"`
	Says    string       `json:"says"`
	Affects []ImpactLine `json:"affects"`
	LeftOut string       `json:"left_out,omitempty"`
	Notes   []string     `json:"notes"`
	// Bearing is the notes that bear on a question a waiting change asks: those
	// of what could not be read or is not known, which could change the answer.
	Bearing []BearingNote `json:"bearing,omitempty"`
	// Waiting is the account of each change to the passage still waiting.
	Waiting []WaitingAccount `json:"waiting"`
	// WaitingUnread says some of the changes still waiting could not be read,
	// so Waiting may lack some.
	WaitingUnread bool `json:"waiting_unread,omitempty"`
	// Changing is each change still waiting that alters the passage, with the
	// words it would put there, whether or not it carries an account.
	Changing PassageWaiting `json:"changing"`
}

// BearingNote names, in a few words to stand beside a question, the note at
// index Note of a passage's impact.
type BearingNote struct {
	Note int    `json:"note"`
	Says string `json:"says"`
}

// noteBearing adds a note of what could not be read or is not known, and the
// few words that name it beside a question.
func (impact *PassageImpact) noteBearing(says, note string) {
	impact.Bearing = append(impact.Bearing, BearingNote{Note: len(impact.Notes), Says: says})
	impact.Notes = append(impact.Notes, note)
}

// OverlappedWork is one admitted work item a waiting change to a document
// overlaps, and why.
type OverlappedWork struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Why   string `json:"why"`
}

// ImpactQuestion is the question a change asks the operator, as a person reads
// it: Because is its reason in words.
type ImpactQuestion struct {
	Asks     string `json:"asks"`
	Because  string `json:"because"`
	Unblocks string `json:"unblocks,omitempty"`
}

func impactQuestion(account *artifact.Impact) *ImpactQuestion {
	asked := account.Asked()
	if asked == nil {
		return nil
	}
	return &ImpactQuestion{Asks: asked.Asks, Because: asked.Reason.Says(), Unblocks: asked.Unblocks}
}

// WaitingOverlaps is how many changes to one document wait to be published, and
// the admitted work they overlap. Changes is each of them, and each proposed
// change to the document not written into it yet, and ChangesProblem why the
// proposed ones could not be read.
type WaitingOverlaps struct {
	Waiting int              `json:"waiting"`
	Work    []OverlappedWork `json:"work"`
	Changes []WaitingChange  `json:"changes,omitempty"`

	ChangesProblem string `json:"changes_problem,omitempty"`
}

// How a passage depends on another, strongest first.
const (
	dependsBySupport = iota
	dependsByLink
	dependsByPlace
)

var dependsWhy = [...]string{
	dependsBySupport: "It names this passage as what it supports.",
	dependsByLink:    "It links to the section this passage is in.",
	dependsByPlace:   "It sits under this passage, which leads to its document in the tree.",
}

// passageDependent is an agreed passage that depends on another.
type passageDependent struct {
	key string
	how int
}

// depend records that the passage source names depends on the one target names.
// Only an agreed passage is a dependent, and only a passage has them.
func (g *documentGraph) depend(target, source string, how int) {
	if target != source && g.agreed[source] && strings.HasPrefix(target, "passage:") {
		g.dependents[target] = append(g.dependents[target], passageDependent{key: source, how: how})
	}
}

// dependentsOf is what depends on the passage key names, each once in the
// strongest way it does, strongest first.
func (g *documentGraph) dependentsOf(key string) []passageDependent {
	dependents := slices.Clone(g.dependents[key])
	slices.SortStableFunc(dependents, func(a, b passageDependent) int { return cmp.Compare(a.how, b.how) })
	seen := map[string]bool{}
	return slices.DeleteFunc(dependents, func(dependent passageDependent) bool {
		again := seen[dependent.key]
		seen[dependent.key] = true
		return again
	})
}

// nameWhole records that a document names another as a whole, by its header or
// by a link to no passage of it.
func (g *documentGraph) nameWhole(target, source string) {
	if target == source {
		return
	}
	if g.wholeNamedBy[target] == nil {
		g.wholeNamedBy[target] = map[string]bool{}
	}
	g.wholeNamedBy[target][source] = true
}

// ReadPassageImpact is what a change to the passage at address in the document
// id names would affect. overlaps reads the document's waiting changes and the
// work they overlap; one that fails costs that work and is said. titles reads
// the titles of other work an account names, and landings and records are what
// the passage's state is read from (ReadPassageVerification).
func ReadPassageImpact(ctx context.Context, reading DesignDocuments, id, address string,
	read func(ctx context.Context, commit, path string) ([]byte, error),
	overlaps func(ctx context.Context, document string) (WaitingOverlaps, error),
	titles func(ctx context.Context) (*WorkItemTitles, error),
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	records VerificationRecords) (PassageImpact, error) {
	// overlaps and titles each read the tracker, for this one answer.
	ctx = beads.ForPageRefresh(ctx)
	graph := graphOf(ctx, reading, read)
	key := passageKey(id, address)
	if _, found := graph.nodes[key]; !found {
		return PassageImpact{}, ErrNoSuchLinkNode
	}
	impact := PassageImpact{Commit: reading.Commit, Affects: []ImpactLine{}, Notes: []string{}}
	for _, dependent := range graph.dependentsOf(key) {
		node := graph.nodes[dependent.key]
		impact.Affects = append(impact.Affects, ImpactLine{Name: "Agreed passage: " + node.Name, Why: dependsWhy[dependent.how], Address: node.Address})
	}
	passages := len(impact.Affects)

	waiting, err := overlaps(ctx, id)
	names := &impactNames{reading: reading, read: read, work: waiting.Work, titles: titles}
	impact.Waiting = names.waitingAccounts(ctx, id, address, waiting.Changes)
	impact.WaitingUnread = waiting.ChangesProblem != "" || (err != nil && waiting.Waiting == 0)
	unread := waiting.ChangesProblem
	if unread == "" && impact.WaitingUnread {
		unread = err.Error()
	}
	impact.Changing = names.waitingWords(ctx, id, address, waiting.Changes, unread)
	listed := map[string]bool{}
	for _, work := range waiting.Work {
		if !listed[work.ID] {
			listed[work.ID] = true
			impact.Affects = append(impact.Affects, ImpactLine{Name: "Work already admitted: " + work.Title + " (" + work.ID + ")",
				Why: "The change to this document waiting to be published overlaps it: " + work.Why + "."})
		}
	}
	work := len(impact.Affects) - passages
	impact.Says = "No agreed passage is recorded as depending on this one."
	if len(impact.Affects) > 0 {
		impact.Says = "A change to this passage would affect " + passagesAndWork(passages, work) + "."
	}
	if len(impact.Affects) > MaxImpactLines {
		impact.Affects = impact.Affects[:MaxImpactLines]
		kept := min(passages, MaxImpactLines)
		impact.LeftOut = fmt.Sprintf("The first %d are listed; %s left out.", MaxImpactLines, passagesAndWork(passages-kept, work-(MaxImpactLines-kept)))
	}

	switch {
	case err != nil:
		impact.noteBearing("Not read: admitted work it overlaps", "The admitted work that a waiting change to this document overlaps could not be read: "+err.Error()+".")
	case waiting.Waiting == 0:
		impact.Notes = append(impact.Notes, "No change to this document is waiting to be published, so there is none to compare with admitted work yet.")
	case work == 0:
		impact.Notes = append(impact.Notes, "The change to this document waiting to be published overlaps no admitted work.")
	}
	if waiting.ChangesProblem != "" {
		impact.noteBearing("Not read: other proposed changes", "The proposed changes to this document could not be read, so an account one gives may be missing: "+waiting.ChangesProblem+".")
	}
	if naming := len(graph.wholeNamedBy[documentKey(id)]); naming > 0 {
		impact.Notes = append(impact.Notes, counted(naming, "other document names", "other documents name")+
			" this document as a whole rather than this passage, and so "+plural(naming, "is", "are")+" not listed. What it connects to, for the whole document, shows "+plural(naming, "it", "them")+".")
	}
	if graph.unread > 0 {
		impact.noteBearing("Not read: the text of "+counted(graph.unread, "document", "documents"), "The text of "+counted(graph.unread, "document", "documents")+" could not be read, so agreed passages there may be missing.")
	}
	impact.noteChecked(ctx, reading, id, address, landings, read, records)
	return impact, nil
}

// noteChecked says how the passage stands where evidence is named for it, and
// otherwise that whether the product already does what a new wording says is not
// known.
func (impact *PassageImpact) noteChecked(ctx context.Context, reading DesignDocuments, id, address string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records VerificationRecords) {
	why := "no evidence is named for this passage"
	line, _ := reading.FindTreeDocument(id)
	now := readVersion(ctx, reading.Commit, line, read)
	here, _ := now.passageNamed(address)
	switch {
	case now.problem != "" || now.headerProblem != "":
		why = "the document's header, which names the evidence for its passages, could not be read"
	case len(now.header.EvidenceFor(here.ID)) > 0:
		v := verifying{commit: reading.Commit, line: line, now: now, landings: landings, read: read, records: records}
		standing := v.passageStanding(ctx, here)
		says := "As it reads now, this passage is " + strings.ToLower(standing.State) + ". " + standing.Says
		if standing.State == PassageVerified {
			impact.Notes = append(impact.Notes, says)
			return
		}
		impact.noteBearing("The passage as it reads now: "+strings.ToLower(standing.State), says)
		return
	}
	impact.noteBearing("Not known: if it is already built", "It is not known whether the running product already does what the new wording says, because "+why+".")
}

// passagesAndWork counts both kinds, leaving out one there is none of.
func passagesAndWork(passages, work int) string {
	said := []string{}
	if passages > 0 {
		said = append(said, counted(passages, "agreed passage", "agreed passages"))
	}
	if work > 0 {
		said = append(said, counted(work, "admitted work item", "admitted work items"))
	}
	return strings.Join(said, " and ")
}
