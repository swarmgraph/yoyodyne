package runstate

// A provider call made for a merge queue candidate of several entries, such as
// its review: docs/designs/integration-through-a-merge-queue.md, "A candidate
// of several entries", the cost rule.
//
// Such a call keeps one line in the cost log, recorded under the run its
// candidate's calls are recorded under (MergeQueueGeneration.CallsRecordedUnder),
// with the amount the provider reported. The line also lists every entry's run
// with that run's share, one over the number of entries. Nothing is turned into
// dollars when the line is written, so nothing is left over and a later estimate
// of the call, which is folded onto the one line, moves every share together.
//
// What reads the lines follows two rules. A total over the whole log counts the
// line once and in full, as it counts every other line. What one run or one
// work item spent counts that run's share of the line (ShareFor, ItemShareFor).
// A line with no shares, which is every line written before shares were kept
// and every line of a candidate of one entry, counts wholly to the run it names.

import (
	"errors"
	"fmt"
	"strings"
)

// maxSpendShares bounds the shares one line lists. It is the most entries one
// candidate carries, so a candidate never has more entries than its lines can
// name.
const maxSpendShares = maxMergeQueueCandidateEntries

// SpendShare is one run's share of a call made for several runs: the run, the
// work item it served, and the share as a fraction, Numerator over Denominator.
type SpendShare struct {
	RunID       string `json:"run_id"`
	WorkItemID  string `json:"work_item_id"`
	Numerator   int    `json:"numerator"`
	Denominator int    `json:"denominator"`
}

// Fraction is the share as a number between 0 and 1.
func (s SpendShare) Fraction() float64 {
	if s.Denominator <= 0 {
		return 0
	}
	return float64(s.Numerator) / float64(s.Denominator)
}

// EqualSpendShares is one share each, of one over their number, for the runs
// of a candidate's entries in the order the candidate applies them. A candidate
// of one entry is charged whole and writes no shares, so fewer than two runs
// give none.
func EqualSpendShares(entries []MergeQueueCandidateEntry) []SpendShare {
	if len(entries) < 2 {
		return nil
	}
	shares := make([]SpendShare, 0, len(entries))
	for _, entry := range entries {
		shares = append(shares, SpendShare{RunID: entry.RunID, WorkItemID: entry.WorkItemID, Numerator: 1, Denominator: len(entries)})
	}
	return shares
}

// Shared reports a line that lists shares.
func (s Spend) Shared() bool { return len(s.Shares) > 0 }

// ShareFor is the part of this line that counts to one run: its share where the
// line lists shares, and the whole where the line names that run and lists
// none.
func (s Spend) ShareFor(runID string) float64 {
	run := strings.TrimSpace(runID)
	if run == "" {
		return 0
	}
	if !s.Shared() {
		if s.RunID == run {
			return 1
		}
		return 0
	}
	total := 0.0
	for _, share := range s.Shares {
		if share.RunID == run {
			total += share.Fraction()
		}
	}
	return total
}

// ItemShareFor is the part of this line that counts to one work item, by the
// same rule as ShareFor: two entries of one candidate serving the same item
// count both their shares to it.
func (s Spend) ItemShareFor(workItemID string) float64 {
	item := strings.TrimSpace(workItemID)
	if item == "" {
		return 0
	}
	if !s.Shared() {
		if s.WorkItemID == item {
			return 1
		}
		return 0
	}
	total := 0.0
	for _, share := range s.Shares {
		if share.WorkItemID == item {
			total += share.Fraction()
		}
	}
	return total
}

// ChargedItems is every work item this line counts to, each once, with the
// part it counts: the item it names, wholly, on a line with no shares.
func (s Spend) ChargedItems() []SpendCharge {
	if !s.Shared() {
		if strings.TrimSpace(s.WorkItemID) == "" {
			return nil
		}
		return []SpendCharge{{ID: s.WorkItemID, Fraction: 1}}
	}
	var charges []SpendCharge
	at := map[string]int{}
	for _, share := range s.Shares {
		if index, seen := at[share.WorkItemID]; seen {
			charges[index].Fraction += share.Fraction()
			continue
		}
		at[share.WorkItemID] = len(charges)
		charges = append(charges, SpendCharge{ID: share.WorkItemID, Fraction: share.Fraction()})
	}
	return charges
}

// SpendCharge is the part of one line counted to one run or work item.
type SpendCharge struct {
	ID       string
	Fraction float64
}

// namesInShares reports a line one of whose shares names id, as its run or
// its work item.
func (s Spend) namesInShares(id string) bool {
	for _, share := range s.Shares {
		if share.RunID == id || share.WorkItemID == id {
			return true
		}
	}
	return false
}

// sharesProblem reports shares that do not hold together with the line. Only a
// run's line lists shares, at least two of them, each a distinct run with the
// work item it served, all of one denominator and adding up to the whole; and
// the run the line names is one of them, with the same work item, so the line
// is still found under the run it was recorded under.
func (s Spend) sharesProblem() error {
	if !s.Shared() {
		return nil
	}
	if strings.TrimSpace(s.RunID) == "" {
		return errors.New("only a run's spend lists shares")
	}
	if len(s.Shares) < 2 {
		return errors.New("a spend that lists shares lists at least two; a call made for one run is charged to it whole")
	}
	if len(s.Shares) > maxSpendShares {
		return fmt.Errorf("a spend lists at most %d shares, and this lists %d", maxSpendShares, len(s.Shares))
	}
	var problems []error
	seen := map[string]bool{}
	sum, denominator, recordedUnder := 0, s.Shares[0].Denominator, false
	for index, share := range s.Shares {
		if !ValidRunID(share.RunID) {
			problems = append(problems, fmt.Errorf("share %d names no run", index+1))
		}
		if strings.TrimSpace(share.WorkItemID) == "" {
			problems = append(problems, fmt.Errorf("share %d names no work item", index+1))
		}
		if seen[share.RunID] {
			problems = append(problems, fmt.Errorf("run %s has two shares", share.RunID))
		}
		seen[share.RunID] = true
		if share.Numerator < 1 || share.Denominator != denominator {
			problems = append(problems, fmt.Errorf("share %d is %d/%d, and every share is a positive part of %d", index+1, share.Numerator, share.Denominator, denominator))
		}
		sum += share.Numerator
		if share.RunID == s.RunID {
			recordedUnder = true
			if share.WorkItemID != s.WorkItemID {
				problems = append(problems, fmt.Errorf("the share of run %s names work item %s, and the line names %s", share.RunID, share.WorkItemID, s.WorkItemID))
			}
		}
	}
	if denominator < 1 || sum != denominator {
		problems = append(problems, fmt.Errorf("the shares add up to %d/%d rather than the whole", sum, denominator))
	}
	if !recordedUnder {
		problems = append(problems, fmt.Errorf("the run the line is recorded under, %s, has no share", s.RunID))
	}
	return errors.Join(problems...)
}

// Part is how much of one line a query counts: nothing for a line it does not
// select, the whole where it names nothing or the line lists no shares, and,
// where it names one run or work item and the line lists shares, that run's
// or item's share of it. A query that names one entry's run is asking what that
// run spent, so it counts its share rather than the call in full; a query that
// names nothing is a total, and counts every line once and in full.
func (q SpendQuery) Part(line Spend) float64 {
	if !q.Covers(line) {
		return 0
	}
	match := strings.TrimSpace(q.Match)
	if match == "" || !line.Shared() {
		return 1
	}
	return max(line.ShareFor(match), line.ItemShareFor(match))
}

// KindsFor sums the lines a query selects, each at the part of it the query
// counts (Part).
func KindsFor(lines []Spend, query SpendQuery) CostKinds {
	var kinds CostKinds
	for _, line := range lines {
		kinds.AddPart(line, query.Part(line))
	}
	return kinds
}
