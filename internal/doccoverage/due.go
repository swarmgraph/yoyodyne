package doccoverage

import (
	"context"
	"fmt"
	"time"
)

// State is where a document stands against the code it covers, always said as
// words so it survives a screen that shows no colour.
type State string

const (
	// StateNeedsUpdate is a document the last check found untrue.
	StateNeedsUpdate State = "needs update"
	// StateNeedsReview is a document behind the code with no check since, or
	// one never checked against it at all.
	StateNeedsReview State = "needs review"
	// StateCurrent is a document with no change to its code since its last
	// check.
	StateCurrent State = "current"
)

// States lists the states in the order a list of documents is grouped in.
func States() []State { return []State{StateNeedsUpdate, StateNeedsReview, StateCurrent} }

// Standing is one document that covers code, and where it stands.
type Standing struct {
	Document Document `json:"document"`
	State    State    `json:"state"`
	// Finding says what the last check found, or why there is nothing to say.
	Finding string `json:"finding"`
	// Changes are the commits to the covered code since the last check,
	// newest first. They are empty for a document never checked, whose
	// changes cannot be counted from any point.
	Changes []Commit `json:"changes,omitempty"`
	// BehindSince is when the first of those commits landed, the zero time
	// for a document that is not behind.
	BehindSince time.Time `json:"behind_since,omitzero"`
}

// LateDays is how many whole days the document has been behind the code at
// now.
func (s Standing) LateDays(now time.Time) int {
	if s.BehindSince.IsZero() || now.Before(s.BehindSince) {
		return 0
	}
	return int(now.Sub(s.BehindSince) / (24 * time.Hour))
}

// Behind reports a document a commit after its last check changed code it
// covers.
func (s Standing) Behind() bool { return len(s.Changes) > 0 }

// Stand works out where each document that covers code stands against head,
// in the order given. Documents that describe no code are left out.
//
// The last check is the header's checked_at. A document never checked is
// listed as needs review, because nothing says it was ever true of the code.
// No document is listed as needs update yet: only a check that found it untrue
// puts it there, and no such check is recorded by this package.
func Stand(ctx context.Context, git Git, documents []Document, head string) ([]Standing, error) {
	var standings []Standing
	for _, document := range documents {
		if !document.DescribesCode() {
			continue
		}
		standing := Standing{Document: document}
		if document.CheckedAt == "" {
			standing.State = StateNeedsReview
			standing.Finding = "no check of it against the code is recorded"
			standings = append(standings, standing)
			continue
		}
		onBranch, err := git.OnBranch(ctx, document.CheckedAt, head)
		if err != nil {
			return nil, fmt.Errorf("read where %s was last checked: %w", document.ID, err)
		}
		if !onBranch {
			standing.State = StateNeedsReview
			standing.Finding = fmt.Sprintf("it was last checked at %s, which is not a commit on the target branch", short(document.CheckedAt))
			standings = append(standings, standing)
			continue
		}
		changes, err := git.ChangesSince(ctx, document.CheckedAt, head, document.Covers)
		if err != nil {
			return nil, fmt.Errorf("read what changed under %s: %w", document.ID, err)
		}
		standing.Changes = changes
		if len(changes) == 0 {
			standing.State = StateCurrent
			standing.Finding = fmt.Sprintf("nothing it covers has changed since it was last checked at %s", short(document.CheckedAt))
		} else {
			standing.State = StateNeedsReview
			standing.BehindSince = changes[len(changes)-1].At
			standing.Finding = fmt.Sprintf("%s to the code it covers since it was last checked at %s, and no check since", countCommits(len(changes)), short(document.CheckedAt))
		}
		standings = append(standings, standing)
	}
	return standings, nil
}

// Count is how many of the standings are in each state.
func Count(standings []Standing) map[State]int {
	counts := map[State]int{}
	for _, state := range States() {
		counts[state] = 0
	}
	for _, standing := range standings {
		counts[standing.State]++
	}
	return counts
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func countCommits(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", n)
}
