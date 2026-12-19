package publish

// A merge queue candidate's pull request is a draft until the harness merges
// it. GitHub refuses to merge a draft, so nobody can land a candidate before
// the harness's review and checks of it finish; the harness marks it ready only
// in the step that merges it, and returns it to draft before anything changes
// what it carries (the merge queue's design, "A candidate's pull request cannot
// be merged before the harness is done"). These are the three things that asks
// of GitHub: how a request stands as a draft and who merged it, marking it
// ready, and returning it to draft with GitHub's answer read back.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// DraftState is how one pull request stands as GitHub reports it, for the
// questions a draft candidate raises: whether it is still a draft, and, once it
// has merged, who GitHub says merged it.
type DraftState struct {
	Number int    `json:"number"`
	State  string `json:"state,omitempty"`
	Draft  bool   `json:"draft,omitempty"`
	Merged bool   `json:"merged,omitempty"`
	// MergedBy is the GitHub login GitHub names as having merged the request,
	// and empty where it has not merged or GitHub named nobody.
	MergedBy    string    `json:"merged_by,omitempty"`
	HeadCommit  string    `json:"head_commit,omitempty"`
	MergeCommit string    `json:"merge_commit,omitempty"`
	MergedAt    time.Time `json:"merged_at,omitzero"`
}

// Open reports a request GitHub still has open.
func (s DraftState) Open() bool { return strings.EqualFold(s.State, "OPEN") }

// DraftState reads how a pull request stands as a draft. A request GitHub
// cannot be asked about, or answers about under another number, is an error,
// never a reading.
func (g GitHub) DraftState(ctx context.Context, number int) (DraftState, error) {
	if number <= 0 {
		return DraftState{}, fmt.Errorf("pull request number %d is not a request", number)
	}
	scope, err := g.repoArgs(ctx)
	if err != nil {
		return DraftState{}, err
	}
	what := fmt.Sprintf("read whether pull request %d is a draft", number)
	result, err := g.exec(ctx, append([]string{"pr", "view", strconv.Itoa(number)}, append(scope,
		"--json", "number,state,isDraft,mergedAt,mergedBy,headRefOid,mergeCommit")...)...)
	if err != nil {
		return DraftState{}, fmt.Errorf("%s: %w", what, err)
	}
	if result.Status != execution.ProcessSucceeded {
		return DraftState{}, g.forgeFailure(what, result)
	}
	var reported struct {
		Number     int    `json:"number"`
		State      string `json:"state"`
		IsDraft    bool   `json:"isDraft"`
		MergedAt   string `json:"mergedAt"`
		HeadRefOid string `json:"headRefOid"`
		MergedBy   *struct {
			Login string `json:"login"`
		} `json:"mergedBy"`
		MergeCommit *struct {
			OID string `json:"oid"`
		} `json:"mergeCommit"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(result.Stdout)), &reported); err != nil {
		return DraftState{}, fmt.Errorf("decode GitHub's answer about pull request %d: %w", number, err)
	}
	if reported.Number != number {
		return DraftState{}, fmt.Errorf("asked about pull request %d, GitHub answered about %d", number, reported.Number)
	}
	state := DraftState{
		Number:     reported.Number,
		State:      strings.TrimSpace(reported.State),
		Draft:      reported.IsDraft,
		Merged:     strings.EqualFold(reported.State, "MERGED") || strings.TrimSpace(reported.MergedAt) != "",
		HeadCommit: strings.TrimSpace(reported.HeadRefOid),
		MergedAt:   forgeTime(reported.MergedAt),
	}
	if reported.MergedBy != nil {
		state.MergedBy = strings.TrimSpace(reported.MergedBy.Login)
	}
	if reported.MergeCommit != nil {
		state.MergeCommit = strings.TrimSpace(reported.MergeCommit.OID)
	}
	return state, nil
}

// MarkReady marks a pull request ready for review, which is what lets GitHub
// merge it. Asking for a request that is already ready changes nothing.
func (g GitHub) MarkReady(ctx context.Context, number int) error {
	return g.readyVerb(ctx, number, false)
}

// ReturnToDraft returns a branch's open pull request to draft and reads it back
// until GitHub shows it as a draft: nil means GitHub said so, and anything else
// is an error. A branch with no request, or whose request is closed or merged,
// has nothing to return; a request already a draft is left as it is.
func (g GitHub) ReturnToDraft(ctx context.Context, head string) error {
	if err := validateArgument("head branch", head); err != nil {
		return err
	}
	found, exists, err := g.find(ctx, head)
	if err != nil || !exists || !strings.EqualFold(found.State, "OPEN") {
		return err
	}
	before, err := g.DraftState(ctx, found.Number)
	if err != nil || before.Draft || !before.Open() {
		return err
	}
	if err := g.readyVerb(ctx, found.Number, true); err != nil {
		return err
	}
	after, err := g.DraftState(ctx, found.Number)
	if err != nil {
		return fmt.Errorf("confirm pull request %d went back to draft: %w", found.Number, err)
	}
	if !after.Draft && after.Open() {
		return fmt.Errorf("GitHub still shows pull request %d ready for review after it was asked to return it to draft", found.Number)
	}
	return nil
}

// readyVerb runs `gh pr ready`, or `gh pr ready --undo` to return a request to
// draft. The tool answers a request already in the state asked for with a note
// and success, so asking twice is safe.
func (g GitHub) readyVerb(ctx context.Context, number int, undo bool) error {
	if number <= 0 {
		return fmt.Errorf("pull request number %d is not a request", number)
	}
	scope, err := g.repoArgs(ctx)
	if err != nil {
		return err
	}
	what := fmt.Sprintf("mark pull request %d ready for review", number)
	args := append([]string{"pr", "ready", strconv.Itoa(number)}, scope...)
	if undo {
		what = fmt.Sprintf("return pull request %d to draft", number)
		args = append(args, "--undo")
	}
	result, err := g.exec(ctx, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if result.Status != execution.ProcessSucceeded {
		return g.forgeFailure(what, result)
	}
	return nil
}
