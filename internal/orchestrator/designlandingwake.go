package orchestrator

// Waking the Lead Product Manager when an architect's document lands naming
// build pieces.
//
// A design or ruling that names pieces to build reaches the backlog only when
// the Lead Product Manager admits its pieces, and before this nothing put a
// landing in front of her: her passes came by the clock, and while epic mode is
// on only for events of an open epic, which a landing is not. So twice a
// landed design's pieces went unadmitted until somebody noticed they were
// missing.
//
// # What is recorded, and when
//
// When an architect's document lands on the target branch, on either path a
// document lands by (settledDocumentAttempt, and HarnessRunItems.Complete for a
// document the merge queue landed), its text is read for a section of pieces:
// a heading that opens "Build pieces", "Pieces" or "Fixes", "The" and a
// section number aside, and the numbered or bulleted lines under it
// (BuildPieces). A document that names some is recorded as waiting for her
// (runstate.DesignLandings), with each piece in the document's own words. A
// revision whose pieces were all named by the revision before it is not: those
// pieces were put to her when that revision landed.
//
// # The wake
//
// A landing waiting for her is delivered as a firing of her recurring task, as
// a critical report is, and in place of that task's own firing: the pass is
// hers, carries her task's prompt, and moves her cadence. It starts by the path
// of a prompted pass, which epic mode lets start for her, so it is woken
// whether or not epic mode is on. Each landing is put to her once: a pass that
// named it and completed settles it, and one that did not leaves it waiting for
// the next pull.
//
// Before the pass is claimed the tracker is read for every item, and each piece
// is matched by its own words against the items' text (matchPieces). The wake
// lists the pieces no item matched and the items that matched the rest. A
// landing every piece of which already has an item is settled without a pass,
// because there is nothing for her to admit. A tracker that cannot be read
// leaves the match unknown, and the wake says it could not tell and lists every
// piece.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// DesignLandingRecord is the architect's documents that landed naming build
// pieces and have not yet been put to the Lead Product Manager. It is satisfied
// by *runstate.DesignLandingStore.
type DesignLandingRecord interface {
	Load() (runstate.DesignLandings, bool, error)
	Settle(ctx context.Context, writes []string, at time.Time) (runstate.DesignLandings, error)
}

// designLandingsHolder is a run store that keeps the record, which
// *runstate.Store does. A store without it records no landing.
type designLandingsHolder interface {
	DesignLandings() *runstate.DesignLandingStore
}

// maxDesignLandingsListed and maxPiecesListed bound what one wake lists; what
// is left over waits for the next.
const (
	maxDesignLandingsListed = 10
	maxPiecesListed         = 30
)

var (
	headingLine   = regexp.MustCompile(`^(#{2,6})\s+(.+?)\s*#*\s*$`)
	sectionNumber = regexp.MustCompile(`^\d+(\.\d+)*[.)]?\s+`)
	pieceLine     = regexp.MustCompile(`^(?:\d+[.)]|[-*+])\s+(.+)$`)
	trailingAside = regexp.MustCompile(`\s*\([^()]*\)[\s.:;,]*$`)
)

// BuildPieces is the pieces a document names, each in the document's own
// words, in the order it names them, and none where it has no section of
// pieces. A section of pieces is one whose heading opens "Build pieces",
// "Pieces" or "Fixes", after any section number and a leading "The"; it runs to
// the next heading of the same level or higher, and its pieces are the lines in
// it that open a numbered or bulleted list item without indentation.
func BuildPieces(content string) []string {
	var pieces []string
	inSection, level, fenced := false, 0, false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		if strings.HasPrefix(strings.TrimSpace(trimmed), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if heading := headingLine.FindStringSubmatch(trimmed); heading != nil {
			depth := len(heading[1])
			if inSection && depth <= level {
				inSection = false
			}
			if !inSection && piecesHeading(heading[2]) {
				inSection, level = true, depth
			}
			continue
		}
		if !inSection {
			continue
		}
		if item := pieceLine.FindStringSubmatch(trimmed); item != nil {
			if name := pieceName(item[1]); name != "" {
				pieces = append(pieces, name)
			}
		}
	}
	return pieces
}

// piecesHeading reports a heading that opens a section of pieces.
func piecesHeading(text string) bool {
	text = strings.ToLower(sectionNumber.ReplaceAllString(strings.TrimSpace(text), ""))
	text = strings.TrimPrefix(text, "the ")
	for _, opening := range []string{"build pieces", "pieces", "fixes"} {
		if text == opening || strings.HasPrefix(text, opening+" ") || strings.HasPrefix(text, opening+",") || strings.HasPrefix(text, opening+":") {
			return true
		}
	}
	return false
}

// pieceName is what a piece is called: its bold opening where it has one, and
// otherwise its first sentence, without a closing aside such as an expected
// size.
func pieceName(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "**") {
		if end := strings.Index(text[2:], "**"); end > 0 {
			text = text[2 : 2+end]
		}
	} else {
		for _, stop := range []string{". ", ": ", " — "} {
			if at := strings.Index(text, stop); at > 0 {
				text = text[:at]
			}
		}
	}
	text = trailingAside.ReplaceAllString(text, "")
	text = strings.TrimRight(strings.TrimSpace(text), ".:;,")
	return truncateLine(strings.Join(strings.Fields(text), " "), maxPassEventLineBytes)
}

// recordDesignLanding records a landed architect's document that names build
// pieces, so the Lead Product Manager is woken for them. store is the run store
// the landing path holds, and a store that keeps no such record records
// nothing. landed says where the document landed, naming the commit.
//
// Like the other writes a landing makes on the side, it is bounded and never
// stops the landing: a record that could not be written costs the wake, and her
// scheduled pass still reads the design.
func recordDesignLanding(ctx context.Context, store any, document runstate.DocumentPublication, landed string, at time.Time) {
	holder, keeps := store.(designLandingsHolder)
	if !keeps || document.Owner != domain.RoleArchitect {
		return
	}
	pieces := newPieces(document.Candidate.Content, document.Candidate.Before)
	if len(pieces) == 0 {
		return
	}
	artifact := document.Candidate.Artifact
	bounded, cancel := trackerRecordContext(ctx)
	defer cancel()
	_, _ = holder.DesignLandings().Add(bounded, runstate.DesignLanding{
		WriteID:  document.WriteID,
		Document: artifact.ID,
		Title:    strings.Join(strings.Fields(artifact.Title), " "),
		Path:     artifact.Path,
		Answers:  document.AnsweredItems(),
		Pieces:   pieces,
		Landed:   strings.TrimSuffix(strings.TrimSpace(landed), "."),
		LandedAt: at,
	})
}

// newPieces is the pieces content names that before, the revision it replaces,
// did not. A new document's pieces are all new.
func newPieces(content, before string) []string {
	earlier := map[string]bool{}
	for _, piece := range BuildPieces(before) {
		earlier[normalizedWords(piece)] = true
	}
	var pieces []string
	for _, piece := range BuildPieces(content) {
		if !earlier[normalizedWords(piece)] {
			pieces = append(pieces, piece)
		}
	}
	return pieces
}

// designLandingWakeWired reports a trigger that wakes the Lead Product Manager
// for landed designs.
func (t Trigger) designLandingWakeWired() bool {
	return t.DesignLandings != nil
}

// designLandingsWaiting is the Lead Product Manager's task the wake is a firing
// of, and the landings waiting for her, oldest first. It claims nothing.
func (t Trigger) designLandingsWaiting() (string, config.RecurringTask, []runstate.DesignLanding, error) {
	if !t.designLandingWakeWired() {
		return "", config.RecurringTask{}, nil, nil
	}
	name, task, found := t.productManagerTask()
	if !found {
		return "", config.RecurringTask{}, nil, nil
	}
	record, _, err := t.DesignLandings.Load()
	if err != nil {
		return "", config.RecurringTask{}, nil, fmt.Errorf("read which landed designs name build pieces the Lead Product Manager has not been woken for, so she is not woken for them until it can be: %w", err)
	}
	return name, task, record.Pending, nil
}

// designLandingCandidate is the wake as a firing the pull may claim, due from
// the oldest landing waiting.
func (t Trigger) designLandingCandidate(name string, task config.RecurringTask, pending []runstate.DesignLanding, due time.Time) candidate {
	return candidate{
		name: name, role: task.Role, conversation: roleConversationKey(task.Role), kind: firingCritical,
		due: due, known: true,
		find: func(context.Context) (passDue, error) {
			return passDue{
				start: maystart.Pass(maystart.PromptedPass, task.Role).Due("design-landing", pending[0].WriteID),
				claim: func(ctx context.Context) (claimedFiring, bool, error) {
					return t.wakeForDesignLandings(ctx, name, task, pending, due)
				},
			}, nil
		},
	}
}

// wakeForDesignLandings matches the waiting landings' pieces against the
// tracker, settles those with nothing left to admit, and claims a firing of the
// Lead Product Manager's task for the rest.
func (t Trigger) wakeForDesignLandings(ctx context.Context, name string, task config.RecurringTask, pending []runstate.DesignLanding, due time.Time) (claimedFiring, bool, error) {
	if len(pending) > maxDesignLandingsListed {
		pending = pending[:maxDesignLandingsListed]
	}
	var items []beads.WorkItem
	var unread error
	if t.OpenWork == nil {
		unread = errors.New("the harness was started without a way to read the tracker")
	} else if items, unread = t.OpenWork.List(ctx, ""); unread != nil {
		items = nil
	}
	var woken []designLandingMatch
	var settled []string
	for _, landing := range pending {
		match := designLandingMatch{landing: landing, unread: unread}
		if unread == nil {
			match.unadmitted, match.admitted = matchPieces(landing, items)
			if len(match.unadmitted) == 0 {
				settled = append(settled, landing.WriteID)
				continue
			}
		}
		woken = append(woken, match)
	}
	now := t.now()
	var problems []error
	if len(settled) > 0 {
		write, stopWriting := recordContext(ctx)
		_, err := t.DesignLandings.Settle(write, settled, now)
		stopWriting()
		if err != nil {
			problems = append(problems, fmt.Errorf("record the landed designs whose pieces all have items as settled: %w", err))
		}
	}
	if len(woken) == 0 {
		return claimedFiring{}, false, errors.Join(problems...)
	}
	claimed, err := t.Claims.Summon(ctx, name, now)
	if err != nil {
		return claimedFiring{}, false, errors.Join(append(problems, fmt.Errorf("claim the firing of the recurring task %s for a landed design naming build pieces: %w", name, err))...)
	}
	writes := make([]string, 0, len(woken))
	documents := make([]string, 0, len(woken))
	for _, match := range woken {
		writes = append(writes, match.landing.WriteID)
		documents = append(documents, match.landing.Document)
	}
	return claimedFiring{take: func(ctx context.Context) Fired {
		return t.run(ctx, firing{
			name:     name,
			pass:     passName(claimed),
			task:     task,
			trigger:  runstate.PassTriggerSummons,
			message:  designLandingMessage(name, task, woken),
			summoned: boundedProblem([]string{"a landed design naming build pieces, " + strings.Join(documents, ", ")}),
			due:      due,
			finish: func(answered bool) string {
				if !answered {
					return fmt.Sprintf("the pass did not complete, so the landed design(s) %s are not recorded as put to the Lead Product Manager, and she is woken for them again", strings.Join(documents, ", "))
				}
				write, stopWriting := recordContext(ctx)
				defer stopWriting()
				if _, err := t.DesignLandings.Settle(write, writes, now); err != nil {
					return fmt.Sprintf("the landed design(s) this pass named could not be recorded as put to the Lead Product Manager, so she is woken for them again: %v", err)
				}
				return ""
			},
		})
	}}, true, errors.Join(problems...)
}

// designLandingMatch is one landing as the wake puts it: the pieces no item
// matched, and the items that matched the rest, or why that could not be told.
type designLandingMatch struct {
	landing    runstate.DesignLanding
	unadmitted []string
	admitted   map[string][]string
	unread     error
}

// matchPieces splits a landing's pieces into those no work item matches and
// those some do, with the items. A piece is matched by an item whose text
// carries the piece's own words, or which names the document, its path, or an
// item it answers, and carries at least two thirds of the piece's longer words.
// The items the document answers are left out: they asked for the design, not
// for its pieces.
func matchPieces(landing runstate.DesignLanding, items []beads.WorkItem) ([]string, map[string][]string) {
	answered := map[string]bool{}
	for _, id := range landing.Answers {
		answered[id] = true
	}
	var names []string
	for _, name := range append([]string{landing.Document, landing.Path}, landing.Answers...) {
		if normalized := normalizedWords(name); normalized != "" {
			names = append(names, " "+normalized+" ")
		}
	}
	type itemText struct {
		id       string
		text     string
		words    map[string]bool
		mentions bool
	}
	var texts []itemText
	for _, item := range items {
		if answered[item.ID] {
			continue
		}
		text := " " + normalizedWords(strings.Join([]string{item.Title, item.Description, item.Design, item.AcceptanceCriteria, item.Notes}, " ")) + " "
		words := map[string]bool{}
		for _, word := range strings.Fields(text) {
			words[word] = true
		}
		mentions := slices.ContainsFunc(names, func(name string) bool { return strings.Contains(text, name) })
		texts = append(texts, itemText{id: item.ID, text: text, words: words, mentions: mentions})
	}
	var unadmitted []string
	admitted := map[string][]string{}
	for _, piece := range landing.Pieces {
		wording := normalizedWords(piece)
		var longer []string
		for _, word := range strings.Fields(wording) {
			if len(word) >= 4 {
				longer = append(longer, word)
			}
		}
		for _, item := range texts {
			if wording != "" && strings.Contains(item.text, " "+wording+" ") {
				admitted[piece] = append(admitted[piece], item.id)
				continue
			}
			if !item.mentions || len(longer) < 2 {
				continue
			}
			found := 0
			for _, word := range longer {
				if item.words[word] {
					found++
				}
			}
			if 3*found >= 2*len(longer) {
				admitted[piece] = append(admitted[piece], item.id)
			}
		}
		if len(admitted[piece]) == 0 {
			unadmitted = append(unadmitted, piece)
		}
	}
	return unadmitted, admitted
}

// normalizedWords is text in lower case with everything but letters and digits
// read as a space, so wording is compared whatever its punctuation and spacing.
func normalizedWords(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// designLandingMessage is what the harness says when it wakes the Lead Product
// Manager for landed designs: why she was woken, each document with the item it
// answers, its pieces with no admitted item and those that have one, and her
// task's own prompt, because the pass stands in for her task's firing.
func designLandingMessage(name string, task config.RecurringTask, woken []designLandingMatch) string {
	lines := []string{
		fmt.Sprintf("The harness woke you because the architect's document(s) below landed on the target branch naming pieces to build, and a piece reaches the backlog only when you admit it. This pass is the firing of %q, taken now rather than at its schedule. Nobody is waiting at a terminal for this: what you produce is recorded and read later.", name),
		"Your authority here is exactly the authority your role already holds — this turn grants you nothing extra.",
		"",
	}
	for _, match := range woken {
		landing := match.landing
		heading := "- " + landing.Document
		if landing.Title != "" {
			heading += " (" + landing.Title + ")"
		}
		if landing.Path != "" {
			heading += " at " + landing.Path
		}
		if landing.Landed != "" {
			heading += ", landed " + landing.Landed
		}
		answers := "It names no work item it answers."
		if len(landing.Answers) > 0 {
			answers = "It answers " + strings.Join(landing.Answers, ", ") + "."
		}
		lines = append(lines, heading+". "+answers)
		if match.unread != nil {
			lines = append(lines, fmt.Sprintf("  The harness could not tell which of its pieces already have an admitted item, because the tracker could not be read (%v). Its pieces:", match.unread))
			lines = append(lines, pieceLines(landing.Pieces, nil)...)
			continue
		}
		lines = append(lines, "  Pieces no work item matches by the document's own words:")
		lines = append(lines, pieceLines(match.unadmitted, nil)...)
		var matched []string
		for _, piece := range landing.Pieces {
			if len(match.admitted[piece]) > 0 {
				matched = append(matched, piece)
			}
		}
		if len(matched) > 0 {
			lines = append(lines, "  Pieces an item already matches:")
			lines = append(lines, pieceLines(matched, match.admitted)...)
		}
	}
	lines = append(lines,
		"",
		"Read each document's section of pieces in full. Admit each piece no item covers, sized as the operating rules say, combining or splitting where they say to, and name the goal it serves; for a piece you leave out, say why in your account. The match is by wording only, so check the backlog before admitting a piece listed as unmatched, and check that an item listed as matching a piece really covers it.",
		"",
		strings.TrimSpace(task.Prompt),
		"",
		sweep.Contract(),
	)
	return strings.Join(lines, "\n")
}

// pieceLines lists pieces one a line, up to a bound, with the items matching
// each where admitted is given.
func pieceLines(pieces []string, admitted map[string][]string) []string {
	var lines []string
	for index, piece := range pieces {
		if index >= maxPiecesListed {
			lines = append(lines, fmt.Sprintf("    - and %d more not listed here", len(pieces)-index))
			break
		}
		line := "    - " + piece
		if ids := admitted[piece]; len(ids) > 0 {
			line += ": " + strings.Join(ids, ", ")
		}
		lines = append(lines, truncateLine(line, maxPassEventLineBytes))
	}
	return lines
}
