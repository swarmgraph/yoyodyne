package readmodel

// How much of each agreed passage of a document partly built is built, for the
// word beside each and the counts under the title
// (docs/designs/what-is-built-and-what-is-wanted.md, rulings 8 and 9). It is
// worked out from what is recorded already, each time it is asked for, and kept
// nowhere. Whether a passage is verified is passageverification.go's to say, and
// nothing here changes it.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

// PassageWordState is how much of a passage is built, as a code a page chooses
// its colour and edge by.
type PassageWordState string

const (
	PassageBuilt       PassageWordState = "built"
	PassagePartlyBuilt PassageWordState = "partly-built"
	PassagePlanned     PassageWordState = "planned"
	PassageNotKnown    PassageWordState = "not-known"
)

// passageWords is the word of each state.
var passageWords = map[PassageWordState]string{
	PassageBuilt: "Built", PassagePartlyBuilt: "Partly built", PassagePlanned: "Planned", PassageNotKnown: "Not known yet",
}

// PassageWordStates lists every state, in the order they are counted.
func PassageWordStates() []PassageWordState {
	return []PassageWordState{PassageBuilt, PassagePartlyBuilt, PassagePlanned, PassageNotKnown}
}

// builtWord is the state of a built value a reading or the owner gave.
func builtWord(built string) PassageWordState {
	switch artifact.Built(built) {
	case artifact.BuiltBuilt:
		return PassageBuilt
	case artifact.BuiltPartly:
		return PassagePartlyBuilt
	case artifact.BuiltProposed:
		return PassagePlanned
	}
	return PassageNotKnown
}

// PassageWord is the word beside one agreed passage, and what it rests on.
type PassageWord struct {
	Address string           `json:"address"`
	ID      string           `json:"id,omitempty"`
	State   PassageWordState `json:"state"`
	Word    string           `json:"word"`
	Says    string           `json:"says"`
}

// DocumentWords is the words of one document's agreed passages at Commit. A
// document that is not partly built has none.
type DocumentWords struct {
	Commit   string        `json:"commit"`
	Passages []PassageWord `json:"passages"`
	// Counts is how many passages have each word, such as "4 built, 2 planned",
	// and empty where the document has no agreed passages.
	Counts string `json:"counts,omitempty"`
	// Problem is what could not be read, so the words may be out of date.
	Problem string `json:"problem,omitempty"`
}

// ReadDocumentWords is the words of the document id names at the commit the
// reading was taken at. landings and read are as for ReadPassageDelivery, and an
// id the tree does not hold is ErrNoSuchDocument.
func ReadDocumentWords(ctx context.Context, reading DesignDocuments, id string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records DeliveryRecords) (DocumentWords, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return DocumentWords{}, ErrNoSuchDocument
	}
	words := DocumentWords{Commit: reading.Commit, Passages: []PassageWord{}}
	if !slices.ContainsFunc(line.Labels, func(label doccoverage.Label) bool { return label.State == doccoverage.LabelPartly }) {
		return words, nil
	}
	d, err := newDeliveryReading(ctx, reading, id, landings, read, records)
	if err != nil {
		return DocumentWords{}, err
	}
	if !slices.ContainsFunc(d.now.passages, func(passage artifact.PassageReading) bool { return passage.Agreed }) {
		return words, nil
	}
	history, err := readHistory(ctx, reading.Commit, line, d.now, landings, d.read)
	if err != nil {
		return DocumentWords{}, err
	}
	w := &wording{delivery: d, mark: line.Mark,
		checks: verifying{commit: reading.Commit, line: line, now: d.now, landings: landings, read: d.read, records: records.Verification}.remembering()}
	if w.mark == nil {
		w.mark = &doccoverage.Mark{}
	}
	if reading.MarksProblem != "" {
		w.unread = append(w.unread, reading.MarksProblem)
	}
	changed := make([][]PassageEdit, len(d.now.passages))
	for at, passage := range d.now.passages {
		if passage.Agreed {
			history.identity = passage.ID
			changed[at] = history.edits(at)
		}
	}
	w.readWork(ctx, changed)
	counts := map[PassageWordState]int{}
	for at, passage := range d.now.passages {
		if !passage.Agreed {
			continue
		}
		state, says, err := w.word(ctx, passage, lastChanged(history, changed[at]), w.serving[at])
		if err != nil {
			return DocumentWords{}, fmt.Errorf("work out how much of the passage at %s is built: %w", passage.Address, err)
		}
		counts[state]++
		words.Passages = append(words.Passages, PassageWord{Address: passage.Address, ID: passage.ID, State: state, Word: passageWords[state], Says: says})
	}
	var said []string
	for _, state := range PassageWordStates() {
		if counts[state] > 0 {
			said = append(said, fmt.Sprintf("%d %s", counts[state], strings.ToLower(passageWords[state])))
		}
	}
	words.Counts = strings.Join(said, ", ")
	if unread := append(w.unread, d.unread...); len(unread) > 0 {
		words.Problem = "not everything that says how much of each passage is built could be read: " + strings.Join(unread, "; ")
	}
	return words, ctx.Err()
}

// wording is one reading of a document's words.
type wording struct {
	delivery *deliveryReading
	checks   *verifying
	mark     *doccoverage.Mark
	// serving is the work items that serve each passage, by the passage's index,
	// and landed what landed for each item.
	serving map[int][]string
	landed  map[string][]DeliveryLanding
	unread  []string
}

// readWork finds the work that serves each passage, by the item's own note or by
// an outcome of the passage's edits, unless the item has since recorded that it
// no longer does, and what landed for it.
func (w *wording) readWork(ctx context.Context, changed [][]PassageEdit) {
	d := w.delivery
	noted := map[string][]string{}
	for _, id := range d.order {
		for _, line := range goal.PassagesIn(d.items[id].WithText().Notes) {
			if line.Document == d.line.ID {
				noted[line.Passage] = append(noted[line.Passage], id)
			}
		}
	}
	w.serving = map[int][]string{}
	var items []DeliveryItem
	for at, passage := range d.now.passages {
		if !passage.Agreed {
			continue
		}
		var serving []string
		if passage.ID != "" {
			serving = slices.Clone(noted[passage.ID])
		}
		for _, edit := range changed[at] {
			named := edit.work()
			if named != "" && !slices.Contains(serving, named) && !goal.PassageEnded(d.items[named].WithText().Notes, d.line.ID, passage.ID) {
				serving = append(serving, named)
			}
		}
		w.serving[at] = serving
		for _, id := range serving {
			items = append(items, d.item(id))
		}
	}
	w.landed, _ = d.landedFor(ctx, items)
}

// wordPoint is the point a passage's word is counted from: the commit, when it
// was, and which of the three it is.
type wordPoint struct {
	commit string
	at     time.Time
	// untrue says a check found the document untrue there, and read is the
	// reading of the code made there. With neither, the passage was last changed
	// in more than wording, or first written, there.
	untrue bool
	read   *doccoverage.MarkReading
}

// lastChanged is where a passage was last changed in more than wording, given
// its edits, newest first. One with no such edit stands as the oldest version
// read had it.
func lastChanged(history passageHistory, edits []PassageEdit) wordPoint {
	for _, edit := range edits {
		if edit.Outcome == artifact.OutcomeWordingOnly || edit.landing == "" {
			continue
		}
		at := slices.IndexFunc(history.commits, func(commit doccoverage.Commit) bool { return commit.ID == edit.landing })
		return wordPoint{commit: edit.landing, at: history.commits[at].At}
	}
	if len(history.commits) == 0 {
		return wordPoint{}
	}
	oldest := history.commits[len(history.commits)-1]
	return wordPoint{commit: oldest.ID, at: oldest.At}
}

// since says a commit is the point's own or a later one, or, where either
// commit is not known, that at is no earlier.
func (w *wording) since(ctx context.Context, point wordPoint, commit string, at time.Time) (bool, error) {
	if point.commit == "" || commit == "" {
		return !at.Before(point.at), nil
	}
	return w.checks.records.AtOrAfter(ctx, point.commit, commit)
}

// word is one passage's word and what it rests on. Only what is recorded since
// the latest of the three points counts, and the first of the ruling's rules
// that applies decides. A reading of the same commit as another point saw what
// that one did, so it is the later of the two.
func (w *wording) word(ctx context.Context, passage artifact.PassageReading, point wordPoint, serving []string) (PassageWordState, string, error) {
	if found := w.mark.LastUntrue; found != nil {
		later, err := w.since(ctx, point, found.Commit, found.At)
		if err != nil {
			return "", "", err
		}
		if later {
			point = wordPoint{commit: found.Commit, at: found.At, untrue: true}
		}
	}
	if read := w.mark.Read; read != nil {
		later, err := w.since(ctx, point, read.Commit, read.At)
		if err != nil {
			return "", "", err
		}
		if later {
			point = wordPoint{commit: read.Commit, at: read.At, read: read}
		}
	}
	if says, err := w.verified(ctx, passage, point); err != nil || says != "" {
		return PassageBuilt, says, err
	}
	if state, says, err := w.worked(ctx, point, serving); err != nil || says != "" {
		return state, says, err
	}
	if point.read != nil {
		if state := builtWord(w.told(ctx, passage, *point.read)); state != PassageNotKnown {
			return state, "This rests on the code as it was read" + onDay(point.at) + ".", nil
		}
		return PassageNotKnown, "The code was read" + onDay(point.at) + ", and that did not say how much of this passage is built. Nothing recorded since says it either.", nil
	}
	if stated := w.mark.Stated; stated != nil {
		holds, err := w.since(ctx, point, stated.Commit, stated.At)
		if err != nil {
			return "", "", err
		}
		// A check of the revision that stated it found that revision untrue.
		holds = holds && !(point.untrue && stated.Commit == point.commit)
		state := builtWord(stated.Built)
		if holds && (state == PassageBuilt || state == PassagePlanned && !stated.LandedSince) {
			return state, "This rests on what the document's owner said of the whole document" + onDay(stated.At) + ".", nil
		}
	}
	if point.untrue {
		return PassageNotKnown, "A check found this document untrue" + onDay(point.at) + ", and nothing recorded since says how much of this passage is built.", nil
	}
	return PassageNotKnown, "Nothing recorded since this passage last changed" + onDay(point.at) + " says how much of it is built.", nil
}

// verified is what a passage whose evidence makes it verified rests on, where
// every result of it counts from the point, and empty otherwise.
func (w *wording) verified(ctx context.Context, passage artifact.PassageReading, point wordPoint) (string, error) {
	evidence := w.checks.evidence(ctx, passage)
	for _, each := range evidence {
		if says := strings.TrimSuffix(each.Says, "."); each.again && !slices.Contains(w.unread, says) {
			w.unread = append(w.unread, says)
		}
	}
	if w.checks.standing(evidence).State != PassageVerified {
		return "", nil
	}
	var said []string
	for _, each := range evidence {
		counts, err := w.since(ctx, point, each.Commit, each.At)
		if err != nil {
			return "", err
		}
		what := "a check that passed"
		if each.Kind != artifact.EvidenceCheck {
			counts = counts && !each.At.Before(point.at)
			what = "a judgment that it holds"
			if each.Kind == artifact.EvidenceOutside {
				what = "a role's reading of something outside the repository"
			}
		}
		if !counts {
			return "", nil
		}
		said = append(said, what+", “"+each.Name+"”"+onDay(each.At))
	}
	return "This rests on " + strings.Join(said, "; ") + ".", nil
}

// worked is the word of a passage that work serving it has landed for since the
// point, and what that rests on, which is empty where none has.
func (w *wording) worked(ctx context.Context, point wordPoint, serving []string) (PassageWordState, string, error) {
	d := w.delivery
	var landed, unfinished []string
	for _, id := range serving {
		item := d.item(id)
		if !item.closed {
			unfinished = append(unfinished, "“"+item.Title+"”")
		}
		for _, landing := range w.landed[id] {
			if landing.Commit != "" {
				reached, err := w.checks.records.AtOrAfter(ctx, landing.Commit, d.reading.Commit)
				if err != nil {
					return "", "", err
				}
				if !reached {
					continue
				}
			}
			since, err := w.landedSince(ctx, point, landing)
			if err != nil {
				return "", "", err
			}
			if since {
				landed = append(landed, "“"+item.Title+"”"+onDay(landing.At))
				break
			}
		}
	}
	if len(landed) == 0 {
		return "", "", nil
	}
	says := "This rests on work that landed: " + strings.Join(landed, "; ") + "."
	if len(unfinished) == 0 {
		return PassageBuilt, says, nil
	}
	return PassagePartlyBuilt, says + " Not finished yet: " + strings.Join(unfinished, "; ") + ".", nil
}

// landedSince says a landing was not yet on the target branch at the point.
func (w *wording) landedSince(ctx context.Context, point wordPoint, landing DeliveryLanding) (bool, error) {
	if point.commit == "" || landing.Commit == "" {
		return landing.At.After(point.at), nil
	}
	held, err := w.checks.records.AtOrAfter(ctx, landing.Commit, point.commit)
	return !held, err
}

// told is the built value a reading gave a passage, empty where it gave none.
// The reading names a passage by its identity, or by its address where the
// document it read recorded none, so the passage is found in that document.
func (w *wording) told(ctx context.Context, passage artifact.PassageReading, read doccoverage.MarkReading) string {
	if len(read.Passages) == 0 {
		return ""
	}
	if passage.ID != "" && read.Passages[passage.ID] != "" {
		return read.Passages[passage.ID]
	}
	then := w.checks.version(ctx, read.Commit).passages
	at := slices.IndexFunc(then, func(each artifact.PassageReading) bool {
		return each.ID == "" && each.Words == passage.Words && each.Address == passage.Address
	})
	if at < 0 {
		at = slices.IndexFunc(then, func(each artifact.PassageReading) bool {
			return each.ID == "" && each.Words == passage.Words
		})
	}
	if at < 0 {
		return ""
	}
	return read.Passages[then[at].Address]
}

// onDay is the day of a moment as the end of a sentence says it, and empty where
// none is known.
func onDay(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return " on " + at.Local().Format("Jan 2, 2006")
}
