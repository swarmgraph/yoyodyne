package readmodel

// The agreed passages that were missed: work was named for an edit to one, all
// of that work has closed, and a day later the passage is still not met or not
// checked (docs/designs/verification-made-real.md, ruling 7). The harness
// reports each to the Lead Product Manager once for each wording of it, and
// what is reported is worked out afresh on every reading.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// MissedAfter is how long after the last of a passage's work closed it counts
// as missed.
const MissedAfter = 24 * time.Hour

// MissedPassage is one agreed passage that was missed. Changed is the revision
// that last changed its words, and Says what a report of it says.
type MissedPassage struct {
	Document, Passage string
	Changed           int
	Says              string
}

// PassagesWithWork is the agreed passages of each document whose newest
// outcome names work, kept between readings by one process: a document's
// history is followed again only once the document has changed.
type PassagesWithWork struct {
	held map[string]documentWork
}

type documentWork struct {
	sum    [sha256.Size]byte
	worked []workedPassage
}

type workedPassage struct {
	identity string
	edit     PassageEdit
}

// MissedPassageSources is what missed passages are read from. Files answers
// many files at a commit, as for PassagesOfChecks.
type MissedPassageSources struct {
	Tree         []TreeDocument
	Commit       string
	Files        func(ctx context.Context, commit string, paths []string) (map[string][]byte, error)
	Landings     func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error)
	Read         func(ctx context.Context, commit, path string) ([]byte, error)
	Items        func(ctx context.Context) ([]beads.WorkItem, error)
	Verification VerificationRecords
	Now          time.Time
}

// Missed is every missed passage at the sources' commit. A document, or a
// result, that could not be read this time costs its own passages, which the
// error says beside the rest: whether they were missed is not known, and the
// next reading asks again.
func (p *PassagesWithWork) Missed(ctx context.Context, sources MissedPassageSources) ([]MissedPassage, error) {
	paths := make([]string, len(sources.Tree))
	for i, line := range sources.Tree {
		paths[i] = line.Path
	}
	files, err := sources.Files(ctx, sources.Commit, paths)
	if err != nil {
		return nil, fmt.Errorf("the documents at %s: %w", shortCommit(sources.Commit), err)
	}
	if p.held == nil {
		p.held = map[string]documentWork{}
	}
	var missed []MissedPassage
	var problems []error
	var items map[string]beads.WorkItem
	shared := verifying{commit: sources.Commit, landings: sources.Landings, read: sources.Read, records: sources.Verification}.remembering()
	for _, line := range sources.Tree {
		content, exists := files[line.Path]
		if !exists {
			continue
		}
		now := readVersion(ctx, sources.Commit, line, func(context.Context, string, string) ([]byte, error) { return content, nil })
		if now.headerProblem != "" {
			problems = append(problems, fmt.Errorf("the header of %s: %s", line.Path, now.headerProblem))
			continue
		}
		worked, err := p.worked(ctx, line, content, now, sources)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		for _, each := range worked {
			if items == nil {
				listed, err := sources.Items(ctx)
				if err != nil {
					return nil, errors.Join(append(problems, fmt.Errorf("the work items: %w", err))...)
				}
				items = make(map[string]beads.WorkItem, len(listed))
				for _, item := range listed {
					items[item.ID] = item
				}
			}
			work, due, err := closedWork(artifact.EvidenceNamed(each.edit.Names), items, sources.Now)
			if err != nil {
				problems = append(problems, fmt.Errorf("passage %s of %s: %w", each.identity, line.Path, err))
			}
			if !due {
				continue
			}
			passage, found := now.passageNamed(each.identity)
			if !found {
				continue
			}
			v := shared.of(line, now)
			evidence := v.evidence(ctx, passage)
			standing := v.standing(evidence)
			if standing.State != PassageNotMet && standing.State != PassageNotChecked {
				continue
			}
			if unread := slices.IndexFunc(evidence, func(one PassageEvidence) bool { return one.again }); unread >= 0 {
				problems = append(problems, fmt.Errorf("passage %s of %s: %s", each.identity, line.Path, evidence[unread].Says))
				continue
			}
			missed = append(missed, MissedPassage{Document: line.ID, Passage: each.identity, Changed: passage.Changed,
				Says: missedSays(line, passage, each.edit, work, standing, evidence)})
		}
	}
	return missed, errors.Join(append(problems, ctx.Err())...)
}

// worked is the passages of one document whose newest outcome names work. An
// edit since with no outcome recorded leaves nothing to say of the older one. A
// version whose header cannot be read is passed over, as the outcome panel
// passes over it; one whose text could not be read is asked for again.
func (p *PassagesWithWork) worked(ctx context.Context, line TreeDocument, content []byte, now *documentVersion, sources MissedPassageSources) ([]workedPassage, error) {
	sum := sha256.Sum256(content)
	if held, known := p.held[line.Path]; known && held.sum == sum {
		return held.worked, nil
	}
	var worked []workedPassage
	keep := true
	// A document's first revision edits nothing agreed.
	if now.revision > 0 && slices.ContainsFunc(now.passages, func(passage artifact.PassageReading) bool { return passage.Agreed && passage.ID != "" }) {
		history, err := readHistory(ctx, sources.Commit, line, now, sources.Landings, sources.Read)
		if err != nil {
			return nil, err
		}
		keep = !history.textUnread
		for at, passage := range now.passages {
			if !passage.Agreed || passage.ID == "" {
				continue
			}
			history.identity = passage.ID
			edits := history.edits(at)
			newest := slices.IndexFunc(edits, func(edit PassageEdit) bool { return edit.Outcome != artifact.OutcomeWordingOnly })
			if newest < 0 {
				continue
			}
			if edit := edits[newest]; edit.Outcome == artifact.OutcomeExistingWork || edit.Outcome == artifact.OutcomeNewWork {
				worked = append(worked, workedPassage{identity: passage.ID, edit: edit})
			}
		}
	}
	if keep {
		p.held[line.Path] = documentWork{sum: sum, worked: worked}
	}
	return worked, nil
}

// closedWork is the named items, and whether every one of them closed at least
// MissedAfter ago. An item the tracker does not hold, or that records no time
// it closed, leaves that not known.
func closedWork(named []string, items map[string]beads.WorkItem, now time.Time) ([]beads.WorkItem, bool, error) {
	var work []beads.WorkItem
	for _, id := range named {
		item, held := items[id]
		if !held {
			return nil, false, fmt.Errorf("its outcome names work item %s, which the tracker does not hold", id)
		}
		if item.Status != "closed" {
			return nil, false, nil
		}
		if item.ClosedAt.IsZero() {
			return nil, false, fmt.Errorf("the tracker does not say when work item %s closed", id)
		}
		if now.Sub(item.ClosedAt) < MissedAfter {
			return nil, false, nil
		}
		work = append(work, item)
	}
	return work, len(work) > 0, nil
}

func missedSays(line TreeDocument, passage artifact.PassageReading, edit PassageEdit, work []beads.WorkItem, standing PassageStanding, evidence []PassageEvidence) string {
	was := "work that already existed"
	if edit.Outcome == artifact.OutcomeNewWork {
		was = "new work"
	}
	var closed []string
	for _, item := range work {
		closed = append(closed, fmt.Sprintf("“%s” (%s), closed at %s", singleLine(item.Title, 160), item.ID, localMoment(item.ClosedAt)))
	}
	says := fmt.Sprintf("An agreed passage was missed. It is in %s. The outcome of the edit revision %d made to it was %s: %s. More than a day later its state is %s. %s",
		passageName(line, passage), edit.Revision, was, strings.Join(closed, "; "), strings.ToLower(standing.State), standing.Says)
	for _, each := range evidence {
		says += fmt.Sprintf(" “%s”: %s", each.Name, strings.ToLower(each.State))
		if each.Reason != "" {
			says += " (" + each.Reason + ")"
		}
		says += ". " + singleLine(each.Says, 400)
	}
	return says
}
