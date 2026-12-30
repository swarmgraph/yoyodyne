package readmodel

// The results of evidence no check gives (docs/designs/verification-made-real.md,
// ruling 3): judgments and observations are lines of the record of document
// checks (doccheck.EvidenceResult), and a reviewer's approval is read from the
// run that carries it.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// PassageApproval is the independent reviewer's approval of a change that
// landed for a work item, with the agreed passages the item says it serves.
type PassageApproval struct {
	WorkItemID, RunID string
	// Commit is the change's commit the reviewer read, and At when its run
	// ended.
	Commit string
	At     time.Time
	Serves []goal.ServedPassage
}

// PassageApprovals is every such approval for work serving one passage, at
// whatever revision. runs lists the runs of one work item, and is asked only
// for the items that serve it. An approval of a change as only evidence about
// its item, or of one that did not land, judges nothing about the product.
func PassageApprovals(items []beads.WorkItem, passage goal.ServedPassage, runs func(workItemID string) ([]runstate.State, error)) ([]PassageApproval, error) {
	var approvals []PassageApproval
	for _, item := range items {
		serves := goal.PassagesIn(item.WithText().Notes)
		if !slices.ContainsFunc(serves, passage.Same) {
			continue
		}
		recorded, err := runs(item.ID)
		if err != nil {
			return nil, fmt.Errorf("the runs of work item %s: %w", item.ID, err)
		}
		for _, run := range recorded {
			if run.ReviewDecision != runstate.ReviewApprove || run.ReviewHeadCommit == "" || !landed(run) {
				continue
			}
			at := run.UpdatedAt
			if run.CompletedAt != nil {
				at = *run.CompletedAt
			}
			approvals = append(approvals, PassageApproval{WorkItemID: item.ID, RunID: run.RunID, Commit: run.ReviewHeadCommit, At: at, Serves: serves})
		}
	}
	slices.SortStableFunc(approvals, func(a, b PassageApproval) int { return a.At.Compare(b.At) })
	return approvals, nil
}

// PassageJudgment is the owner's judgment of what one judgment entry names.
// Changed is the revision whose wording of the passage he was shown, and nil
// where a command showed him none. Person is who acted on the page.
type PassageJudgment struct {
	Document, Entry string
	Changed         *int
	Holds           bool
	Words, Person   string
}

// recorded is one result of an entry, whichever record it comes from.
type recorded struct {
	at     time.Time
	commit string
	held   bool
	says   string
	older  bool
}

// readOnceFor holds what one read gave, so a reading asks each record once.
type readOnceFor[T any] struct {
	asked bool
	held  []T
	err   error
}

func (o *readOnceFor[T]) get(read func() ([]T, error)) ([]T, error) {
	if !o.asked {
		o.asked = true
		o.held, o.err = read()
	}
	return o.held, o.err
}

// recordedResult reads the newest result of a judgment or outside entry. One
// recorded at a revision before the passage's wording was published does not
// count (ruling 4), and nor does one given to an entry that has since come to
// name something else.
func (v *verifying) recordedResult(ctx context.Context, entry artifact.EvidenceEntry, published publishedWording, each *PassageEvidence) {
	var results []doccheck.EvidenceResult
	var err error
	if v.records.Results != nil {
		results, err = v.results.get(v.records.Results)
	}
	if err != nil {
		each.notRead("The record of judgments and observations", err)
		return
	}
	var all []recorded
	changed := false
	for _, result := range results {
		if result.DocumentID != v.line.ID || result.Passage != entry.Passage || result.Entry != entry.Name || result.Of.Kind != entry.Kind {
			continue
		}
		if result.Of.Names != entry.Names || result.Of.Reader != entry.Reader {
			changed = true
			continue
		}
		all = append(all, recorded{at: result.At, commit: result.Commit, held: result.Held, says: resultSays(result), older: result.Revision < published.revision})
	}
	if entry.Kind == artifact.EvidenceJudgment && v.records.Approvals != nil {
		approved, err := v.approvedResults(ctx, entry, published)
		if err != nil {
			each.notRead("The reviewer's approvals", err)
			each.again = published.problem == ""
			return
		}
		all = append(all, approved...)
	}
	slices.SortStableFunc(all, func(a, b recorded) int { return a.at.Compare(b.at) })
	counted := slices.DeleteFunc(slices.Clone(all), func(result recorded) bool { return result.older })
	switch {
	case len(counted) > 0:
		newest := counted[len(counted)-1]
		each.State, each.Reason, each.Says, each.At, each.Commit, each.Of = EvidenceFailed, "", newest.says, newest.at, newest.commit, "the main branch"
		if newest.held {
			each.State = EvidencePassed
		}
	case len(all) > 0:
		newest := all[len(all)-1]
		each.Reason, each.At, each.Commit, each.Of = ReasonOlder, newest.at, newest.commit, "the main branch"
		each.Says = fmt.Sprintf("%s Revision %d has changed this passage since, so that result does not count.", newest.says, published.revision)
	case changed:
		each.Says += " A result was recorded for what this evidence named before, and does not count for what it names now."
	}
}

// approvedResults is the reviewer's approvals of the changes made for work that
// serves the passage. One counts where the item served the passage as it is now
// worded, and the commit the reviewer read holds that wording.
func (v *verifying) approvedResults(ctx context.Context, entry artifact.EvidenceEntry, published publishedWording) ([]recorded, error) {
	passage := goal.ServedPassage{Document: v.line.ID, Passage: entry.Passage}
	approvals, err := v.approved.get(func() ([]PassageApproval, error) { return v.records.Approvals(ctx, passage) })
	if err != nil {
		return nil, err
	}
	var results []recorded
	for _, approval := range approvals {
		at := slices.IndexFunc(approval.Serves, passage.Same)
		if at < 0 {
			continue
		}
		older := approval.Serves[at].Revision < published.revision
		if !older && published.commit == "" {
			return nil, errors.New(published.problem)
		}
		if !older {
			after, err := v.records.AtOrAfter(ctx, published.commit, approval.Commit)
			if err != nil {
				return nil, err
			}
			older = !after
		}
		results = append(results, recorded{at: approval.At, commit: approval.Commit, held: true, older: older,
			says: fmt.Sprintf("The independent reviewer approved the change made for work item %s, which serves this passage, in %s.", approval.WorkItemID, approval.RunID)})
	}
	return results, nil
}

func resultSays(result doccheck.EvidenceResult) string {
	words := "“" + strings.TrimSpace(result.Words) + "”"
	if result.Of.Kind == artifact.EvidenceJudgment {
		if result.Held {
			return "The owner judged that it holds: " + words
		}
		return "The owner judged that it does not hold: " + words
	}
	said := "it held"
	if !result.Held {
		said = "it did not hold"
	}
	return fmt.Sprintf("The %s observed that %s: %s This rests on the read %s in their conversation.", result.Role.Title(), said, words, result.Read)
}

// AlreadyTrueNames is the evidence entries the newest outcome of a passage's
// edits names where that outcome is already-true, and none where it is any
// other. A version of the document whose header cannot be read is passed over:
// it was written before entries could be named. line is the document, and
// landings and read are as ReadPassageOutcomes takes them.
func AlreadyTrueNames(ctx context.Context, line TreeDocument, commit, passage string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error)) ([]string, error) {
	outcomes, err := ReadPassageOutcomes(ctx, DesignDocuments{Commit: commit, Tree: []TreeDocument{line}}, line.ID, passage, landings, read,
		func(context.Context) (*WorkItemTitles, error) { return &WorkItemTitles{unreadable: true}, nil })
	if errors.Is(err, ErrNoSuchPassage) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, edit := range outcomes.Edits {
		if edit.Outcome == artifact.OutcomeWordingOnly {
			continue
		}
		if edit.Outcome == artifact.OutcomeAlreadyTrue {
			return artifact.EvidenceNamed(edit.Names), nil
		}
		break
	}
	return nil, nil
}
