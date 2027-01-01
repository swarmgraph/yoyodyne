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
// # What waits, and where that is read from
//
// A landing waits on her when an architect's document run landed a document
// naming pieces the revision before it did not, and no pass of hers that was
// woken for it has completed (runstate.State.DesignPiecesWaiting). It is read
// from the document run's own record, which already holds the document and its
// landing on either path a document lands by, and found through the run index,
// so no record of its own is kept and a pull with nothing waiting reads no
// record at all. Only runs started in the last DesignLandingWindow count, which
// keeps landings from before the wake existed out of it. The pieces are read
// from the document's text by internal/buildpieces.
//
// # The wake
//
// A landing waiting for her is delivered as a firing of her recurring task, as
// a critical report is, and in place of that task's own firing: the pass is
// hers, carries her task's prompt, and moves her cadence. It starts by the path
// of a prompted pass, which epic mode lets start for her, so it is woken
// whether or not epic mode is on. A pass that completed marks each run it named
// (runstate.DesignPiecesWokenRecorded), so each landing is put to her once; one
// that did not leaves them waiting, and the next is not taken sooner than the
// recurring minimum after her last firing, so a pass that keeps failing is not
// retried every pull.
//
// Before the pass is claimed the tracker is read for every item, and each piece
// is matched by its own words against the items' text (matchPieces). The wake
// lists the pieces no item matched and the items that matched the rest, and
// asks her to confirm each match: a match by wording can be wrong, so a landing
// whose pieces all seem matched still wakes her. A tracker that cannot be read
// leaves the match unknown, and the wake says it could not tell and lists every
// piece.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/buildpieces"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// DesignLandingRuns is the run records a landing waiting on the Lead Product
// Manager is read from and marked in. It is satisfied by *runstate.Store.
type DesignLandingRuns interface {
	DesignPiecesWaitingSince(since time.Time) ([]runstate.State, error)
	Update(ctx context.Context, runID string, update runstate.RunUpdate) (runstate.State, error)
}

// DesignLandingWindow is how long after its run started a landing can still
// wake her. It is long enough for a document to wait for its slot, its review
// and the merge queue, and it keeps every landing from before the wake existed
// from waking her at once.
const DesignLandingWindow = 7 * 24 * time.Hour

// maxDesignLandingsListed and maxPiecesListed bound what one wake lists; what
// is left over waits for the next.
const (
	maxDesignLandingsListed = 10
	maxPiecesListed         = 30
)

// DesignLanding is one landed architect's document naming build pieces, as
// the wake puts it to her.
type DesignLanding struct {
	RunID    string
	Document string
	Title    string
	Path     string
	// Answers are the work items the document says it answers.
	Answers []string
	// Pieces are the pieces the document names that its earlier revision did
	// not, each in the document's own words.
	Pieces []string
	// Landed says where it landed, naming the commit.
	Landed string
}

// designLandingOf is the landing a waiting run's record holds.
func designLandingOf(state runstate.State) DesignLanding {
	artifact := state.Document.Candidate.Artifact
	return DesignLanding{
		RunID:    state.RunID,
		Document: artifact.ID,
		Title:    strings.Join(strings.Fields(artifact.Title), " "),
		Path:     artifact.Path,
		Answers:  state.Document.AnsweredItems(),
		Pieces:   state.DesignPieces(),
		Landed:   fmt.Sprintf("on %s as commit %s", state.Integration.TargetBranch, state.Integration.TargetCommit),
	}
}

// designLandingsWaiting is the task the wake is a firing of, that of the role the
// list of handoffs says takes a landed design, and the run records of the
// landings waiting for that role, oldest first. It claims nothing, and finds
// nothing due sooner than the recurring minimum after the task last fired.
func (t Trigger) designLandingsWaiting() (string, config.RecurringTask, []runstate.State, error) {
	if t.DesignLandings == nil {
		return "", config.RecurringTask{}, nil, nil
	}
	name, task, found := t.taskForRole(handoffs.TakerRole(handoffs.DesignNamesPieces))
	if !found {
		return "", config.RecurringTask{}, nil, nil
	}
	now := t.now()
	waiting, err := t.DesignLandings.DesignPiecesWaitingSince(now.Add(-DesignLandingWindow))
	if err != nil {
		return "", config.RecurringTask{}, nil, fmt.Errorf("read which landed designs name build pieces the Lead Product Manager has not been woken for, so she is not woken for them until it can be: %w", err)
	}
	if len(waiting) == 0 {
		return "", config.RecurringTask{}, nil, nil
	}
	last, fired, err := t.Claims.Find(name)
	if err != nil {
		return "", config.RecurringTask{}, nil, fmt.Errorf("read when the Lead Product Manager's task %s last fired, so she is not woken for a landed design until it can be: %w", name, err)
	}
	if fired && now.Before(last.FiredAt.Add(config.MinRecurringInterval)) {
		return "", config.RecurringTask{}, nil, nil
	}
	sort.SliceStable(waiting, func(i, j int) bool { return waiting[i].UpdatedAt.Before(waiting[j].UpdatedAt) })
	return name, task, waiting, nil
}

// designLandingCandidate is the wake as a firing the pull may claim, due from
// the oldest landing waiting.
func (t Trigger) designLandingCandidate(name string, task config.RecurringTask, waiting []runstate.State, due time.Time) candidate {
	return candidate{
		name: name, role: task.Role, conversation: roleConversationKey(task.Role), kind: firingCritical,
		due: due, known: true,
		find: func(context.Context) (passDue, error) {
			return passDue{
				start: maystart.Pass(maystart.PromptedPass, task.Role).Due("design-landing", waiting[0].RunID),
				claim: func(ctx context.Context) (claimedFiring, bool, error) {
					return t.wakeForDesignLandings(ctx, name, task, waiting, due)
				},
			}, nil
		},
	}
}

// wakeForDesignLandings matches the waiting landings' pieces against the
// tracker and claims a firing of the Lead Product Manager's task for them.
func (t Trigger) wakeForDesignLandings(ctx context.Context, name string, task config.RecurringTask, waiting []runstate.State, due time.Time) (claimedFiring, bool, error) {
	if len(waiting) > maxDesignLandingsListed {
		waiting = waiting[:maxDesignLandingsListed]
	}
	var items []beads.WorkItem
	var unread error
	if t.OpenWork == nil {
		unread = errors.New("the harness was started without a way to read the tracker")
	} else if items, unread = t.OpenWork.List(ctx, ""); unread != nil {
		items = nil
	}
	woken := make([]designLandingMatch, 0, len(waiting))
	runs := make([]string, 0, len(waiting))
	documents := make([]string, 0, len(waiting))
	for _, state := range waiting {
		landing := designLandingOf(state)
		match := designLandingMatch{landing: landing, unread: unread}
		if unread == nil {
			match.unadmitted, match.admitted = matchPieces(landing, items)
		}
		woken = append(woken, match)
		runs = append(runs, landing.RunID)
		documents = append(documents, landing.Document)
	}
	now := t.now()
	claimed, err := t.Claims.Summon(ctx, name, now)
	if err != nil {
		return claimedFiring{}, false, fmt.Errorf("claim the firing of the recurring task %s for a landed design naming build pieces: %w", name, err)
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
				var unmarked []string
				for _, runID := range runs {
					write, stopWriting := recordContext(ctx)
					_, err := t.DesignLandings.Update(write, runID, runstate.DesignPiecesWokenRecorded{At: now})
					stopWriting()
					if err != nil {
						unmarked = append(unmarked, fmt.Sprintf("run %s: %v", runID, err))
					}
				}
				if len(unmarked) > 0 {
					return "the landed design(s) this pass named could not all be recorded as put to the Lead Product Manager, so she is woken for those again: " + strings.Join(unmarked, "; ")
				}
				return ""
			},
		})
	}}, true, nil
}

// designLandingMatch is one landing as the wake puts it: the pieces no item
// matched, and the items that matched the rest, or why that could not be told.
type designLandingMatch struct {
	landing    DesignLanding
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
func matchPieces(landing DesignLanding, items []beads.WorkItem) ([]string, map[string][]string) {
	answered := map[string]bool{}
	for _, id := range landing.Answers {
		answered[id] = true
	}
	var names []string
	for _, name := range append([]string{landing.Document, landing.Path}, landing.Answers...) {
		if normalized := buildpieces.Words(name); normalized != "" {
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
		text := " " + buildpieces.Words(strings.Join([]string{item.Title, item.Description, item.Design, item.AcceptanceCriteria, item.Notes}, " ")) + " "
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
		wording := buildpieces.Words(piece)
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
		if len(match.unadmitted) == 0 {
			lines = append(lines, "  Every piece has an item that matches it by the document's own words. A match by wording can be wrong, so confirm each item below covers its piece, and admit any piece none does.")
		} else {
			lines = append(lines, "  Pieces no work item matches by the document's own words:")
			lines = append(lines, pieceLines(match.unadmitted, nil)...)
		}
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
