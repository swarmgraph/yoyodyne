package readmodel

// The trial of the merge queue's review on another model
// (execution.reviewer_models.shadow_merge_queue; runstate/mergequeueshadow.go),
// as `yoyo model-trial merge-queue` reads it: for each merge queue candidate
// whose review was made a second time on the trial's model, both verdicts,
// whether they agree on approve, repair or escalate, and what each review cost.
//
// The cost of each review is read from the cost log by the provider sessions
// the candidate's record names: the counting review's lines name its session
// and are not marked as a comparison, and the shadow's name one of its sessions
// and are. A counting review asked again after a reply that could not be read
// resumes its own session, so its lines are all counted; an earlier asking set
// aside in a session of its own is not.

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ShadowReviewQueues is the part of the merge queue store the listing reads.
// It is satisfied by *runstate.MergeQueueStore.
type ShadowReviewQueues interface {
	Keys() ([]runstate.MergeQueueKey, error)
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	Generations(key runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error)
}

// ShadowReviewSources are the records the listing is read from, and the
// setting as the configuration names it: the model kind, empty while off.
type ShadowReviewSources struct {
	Queues ShadowReviewQueues
	Spend  AccomplishmentSpend
	Kind   string
}

// ShadowReviewEntry is one candidate's counting review and its shadow.
type ShadowReviewEntry struct {
	At           time.Time `json:"at"`
	TargetBranch string    `json:"target_branch"`
	EntryOrder   uint64    `json:"entry_order"`
	Generation   uint64    `json:"generation"`
	Candidate    string    `json:"candidate"`
	WorkItemID   string    `json:"work_item_id"`
	WorkItemName string    `json:"work_item_title,omitempty"`
	RunID        string    `json:"run_id"`

	CountingModel    string `json:"counting_model,omitempty"`
	CountingDecision string `json:"counting_decision,omitempty"`
	CountingFindings int    `json:"counting_findings"`
	ShadowModel      string `json:"shadow_model"`
	ShadowDecision   string `json:"shadow_decision,omitempty"`
	ShadowFindings   int    `json:"shadow_findings"`
	// Compared is set where both reviews reached a verdict, and Agree where the
	// two verdicts are the same decision.
	Compared bool `json:"compared"`
	Agree    bool `json:"agree"`
	// Problem says why the pair was not compared.
	Problem string `json:"problem,omitempty"`

	CountingCostUSD float64 `json:"counting_cost_usd"`
	ShadowCostUSD   float64 `json:"shadow_cost_usd"`
	// Unpriced is how many of the two reviews' provider calls carried no price,
	// so the costs above are at least what they say.
	Unpriced int `json:"unpriced,omitempty"`
}

// ShadowReviews is the listing as the read model carries it.
type ShadowReviews struct {
	ObservedAt time.Time `json:"observed_at"`
	// Kind is the model kind the trial is set to, and empty while it is off.
	Kind string `json:"kind,omitempty"`
	// Compared is how many candidates had both reviews reach a verdict, and
	// Agreements how many of those agree. ShadowSentBackApproved counts the
	// shadow sending back, for a repair or to escalate, a candidate the counting
	// review approved; ShadowApprovedRefused the shadow approving one the
	// counting review sent back, which is the one a cheaper reviewer must not do.
	Compared               int `json:"compared"`
	Agreements             int `json:"agreements"`
	ShadowSentBackApproved int `json:"shadow_sent_back_approved"`
	ShadowApprovedRefused  int `json:"shadow_approved_refused"`
	NotCompared            int `json:"not_compared"`

	CountingCostUSD float64             `json:"counting_cost_usd"`
	ShadowCostUSD   float64             `json:"shadow_cost_usd"`
	Unpriced        int                 `json:"unpriced,omitempty"`
	Entries         []ShadowReviewEntry `json:"entries"`
	Problem         string              `json:"problem,omitempty"`
}

// ReadShadowReviews reads every shadow review off the merge queues and what
// each pair cost off the cost log. A cost log that cannot be read leaves the
// verdicts listed and says so.
func ReadShadowReviews(sources ShadowReviewSources) ShadowReviews {
	listing := ShadowReviews{ObservedAt: time.Now(), Kind: strings.TrimSpace(sources.Kind), Entries: []ShadowReviewEntry{}}
	if sources.Queues == nil {
		listing.Problem = "nothing was wired to read the merge queues"
		return listing
	}
	var problems []string
	var lines []runstate.Spend
	if sources.Spend == nil {
		problems = append(problems, "nothing was wired to read the cost log, so no cost is shown")
	} else if read, err := sources.Spend.Read(); err != nil {
		problems = append(problems, fmt.Sprintf("the cost log could not be read, so no cost is shown: %v", err))
	} else {
		lines = read.Lines
		if skipped := read.SkippedText("the cost log"); skipped != "" {
			problems = append(problems, skipped)
		}
	}
	keys, err := sources.Queues.Keys()
	if err != nil {
		listing.Problem = fmt.Sprintf("the merge queues could not be read: %v", err)
		return listing
	}
	for _, key := range keys {
		entries, err := sources.Queues.Entries(key)
		if err != nil {
			problems = append(problems, fmt.Sprintf("the merge queue for %s could not be read: %v", key.TargetBranch, err))
			continue
		}
		for _, entry := range entries {
			generations, err := sources.Queues.Generations(key, entry.EntryID)
			if err != nil {
				problems = append(problems, fmt.Sprintf("the candidates of merge queue entry %d for %s could not be read: %v", entry.Order, key.TargetBranch, err))
				continue
			}
			for _, generation := range generations {
				if generation.ShadowReview == nil {
					continue
				}
				listing.Entries = append(listing.Entries, shadowReviewEntry(entry, generation, lines))
			}
		}
	}
	sort.SliceStable(listing.Entries, func(a, b int) bool { return listing.Entries[a].At.Before(listing.Entries[b].At) })
	for _, entry := range listing.Entries {
		listing.CountingCostUSD += entry.CountingCostUSD
		listing.ShadowCostUSD += entry.ShadowCostUSD
		listing.Unpriced += entry.Unpriced
		if !entry.Compared {
			listing.NotCompared++
			continue
		}
		listing.Compared++
		switch {
		case entry.Agree:
			listing.Agreements++
		case entry.CountingDecision == "approve":
			listing.ShadowSentBackApproved++
		case entry.ShadowDecision == "approve":
			listing.ShadowApprovedRefused++
		}
	}
	listing.Problem = strings.Join(problems, "; ")
	return listing
}

func shadowReviewEntry(entry runstate.MergeQueueEntry, generation runstate.MergeQueueGeneration, lines []runstate.Spend) ShadowReviewEntry {
	shadow := generation.ShadowReview
	listed := ShadowReviewEntry{
		At: shadow.StartedAt, TargetBranch: generation.TargetBranch, EntryOrder: entry.Order, Generation: generation.Number,
		Candidate: generation.Candidate, WorkItemID: entry.WorkItemID, WorkItemName: entry.WorkItemTitle, RunID: entry.RunID,
		ShadowModel: shadow.Model, ShadowDecision: shadow.Decision, ShadowFindings: len(shadow.Findings),
	}
	if shadow.FinishedAt != nil {
		listed.At = *shadow.FinishedAt
	}
	counting := generation.Review
	if counting != nil && counting.FinishedAt != nil && counting.Problem == "" {
		listed.CountingModel, listed.CountingDecision, listed.CountingFindings = counting.Model, counting.Decision, len(counting.Findings)
	}
	for _, line := range lines {
		switch {
		case line.Comparison && line.SessionID != "" && slices.Contains(shadow.Sessions, line.SessionID):
			listed.ShadowCostUSD += line.AmountUSD
		case !line.Comparison && counting != nil && line.SessionID != "" && line.SessionID == counting.SessionID:
			listed.CountingCostUSD += line.AmountUSD
		default:
			continue
		}
		if !line.Known() {
			listed.Unpriced++
		}
	}
	switch {
	case !shadow.Reached():
		listed.Problem = shadow.Problem
		if listed.Problem == "" {
			listed.Problem = "the shadow review has not finished"
		}
	case listed.CountingDecision == "":
		listed.Problem = "the counting review has not reached a verdict"
	default:
		listed.Compared = true
		listed.Agree = listed.CountingDecision == listed.ShadowDecision
	}
	return listed
}

// Render is the listing in ordinary words: the counts and costs, then one
// line for each candidate.
func (l ShadowReviews) Render() string {
	var out strings.Builder
	state := "off"
	if l.Kind != "" {
		state = "on, on the " + l.Kind + " model"
	}
	fmt.Fprintf(&out, "Merge queue reviews made a second time on another model, beside the review that counts: %s.\n", state)
	if l.Problem != "" {
		fmt.Fprintf(&out, "Not everything could be read: %s.\n", l.Problem)
	}
	fmt.Fprintf(&out, "%s compared: %d agree, %d disagree. The second review sent back %s the counting review approved, and approved %s the counting review sent back.\n",
		count(l.Compared, "candidate"), l.Agreements, l.Compared-l.Agreements, count(l.ShadowSentBackApproved, "candidate"), count(l.ShadowApprovedRefused, "candidate"))
	at := ""
	if l.Unpriced > 0 {
		at = "at least "
	}
	fmt.Fprintf(&out, "The counting reviews of these candidates cost %s$%.2f and the second reviews %s$%.2f. Only the counting review's verdict decides anything.\n", at, l.CountingCostUSD, at, l.ShadowCostUSD)
	if l.NotCompared > 0 {
		fmt.Fprintf(&out, "Left out of the counts: %s whose reviews reached one verdict or none.\n", count(l.NotCompared, "candidate"))
	}
	if len(l.Entries) == 0 {
		return strings.TrimRight(out.String(), "\n")
	}
	out.WriteString("\n")
	for _, entry := range l.Entries {
		counting := nonEmptyWord(entry.CountingDecision, "no verdict")
		shadow := nonEmptyWord(entry.ShadowDecision, "no verdict")
		agreement := "disagree"
		switch {
		case !entry.Compared:
			agreement = "not compared (" + entry.Problem + ")"
		case entry.Agree:
			agreement = "agree"
		}
		fmt.Fprintf(&out, "%s  %s (%s, run %s), candidate %d of entry %d on %s: counting %s %s ($%.2f), second %s %s ($%.2f): %s\n",
			entry.At.Local().Format("2006-01-02 15:04 MST"), nonEmptyWord(entry.WorkItemName, entry.WorkItemID), entry.WorkItemID, entry.RunID,
			entry.Generation, entry.EntryOrder, entry.TargetBranch,
			nonEmptyWord(entry.CountingModel, "the configured model"), counting, entry.CountingCostUSD,
			entry.ShadowModel, shadow, entry.ShadowCostUSD, agreement)
	}
	return strings.TrimRight(out.String(), "\n")
}

func nonEmptyWord(value, otherwise string) string {
	if strings.TrimSpace(value) == "" {
		return otherwise
	}
	return value
}
