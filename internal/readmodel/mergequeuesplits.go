package readmodel

// A failed code candidate cut into parts, as status and the dashboard show it
// (section 10, "What a person sees, and the figures", in
// docs/designs/merge-queue-design.md):
// for each entry in a part, the candidate the split came from, why it was
// split, and the parts still to try; and for each queue, its figures for the
// last day — entries per landed candidate, splits, and failures that did not
// repeat on any part. Everything is read from the queue's own records: the
// split written on the failed candidate's generation, the mark on each entry's
// landing record, and the landings.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// QueueSplitStanding is the split an entry is in a part of.
type QueueSplitStanding struct {
	// FromEntry, FromOrder and FromGeneration name the candidate that failed
	// and was split.
	FromEntry      string `json:"from_entry"`
	FromOrder      uint64 `json:"from_order"`
	FromGeneration uint64 `json:"from_generation"`
	// Why is why it was split, naming the check that failed or the review's
	// refusal.
	Why string `json:"why"`
	// Part is the part the entry is in, from 1, of Parts; PartsLeft are the
	// parts with an entry neither landed nor handed back, in the order they
	// are tried.
	Part      int   `json:"part"`
	Parts     int   `json:"parts"`
	PartsLeft []int `json:"parts_left,omitempty"`
	// Says is all of it in one line, as every surface prints it.
	Says string `json:"says"`
}

// QueueFigures is what the queue did in the day before the read.
type QueueFigures struct {
	// Candidates is the candidates that landed, and Entries the changes they
	// landed between them.
	Candidates int `json:"candidates"`
	Entries    int `json:"entries"`
	// Splits is the failed code candidates of several entries cut into parts,
	// and NotRepeated those whose failure repeated on no part, so that every
	// entry landed; NotRepeatedSays names each with its check.
	Splits          int      `json:"splits"`
	NotRepeated     int      `json:"not_repeated"`
	NotRepeatedSays []string `json:"not_repeated_says,omitempty"`
	Says            string   `json:"says"`
}

// queueFiguresWindow is how far back the queue's figures look.
const queueFiguresWindow = 24 * time.Hour

// splitInvalidationWords is why a candidate that was split, or that entries
// left, stopped being one that could land.
func splitInvalidationWords(generation runstate.MergeQueueGeneration) string {
	if split := generation.Split; split != nil {
		parts := make([]string, 0, len(split.Parts))
		for index, part := range split.Parts {
			parts = append(parts, fmt.Sprintf("part %d (%s)", index+1, strings.Join(part, ", ")))
		}
		return fmt.Sprintf("it was split because %s, into %s; each part is built, checked and reviewed as a candidate of its own, and only an entry that fails on a candidate of its own is handed back", split.Says(), strings.Join(parts, " and "))
	}
	if left := generation.Invalidated.Left; len(left) > 0 {
		return fmt.Sprintf("entries %s left the queue before it landed, so it is built again without them and nothing is charged", strings.Join(left, ", "))
	}
	return invalidationWords(generation.Invalidated.Reason)
}

// saySplits gives each open entry marked as in a part of a split that split,
// and the parts still to try. A split that cannot be read is said as such.
func saySplits(queues MergeQueues, key runstate.MergeQueueKey, open []QueueEntryStanding) []string {
	state := map[string]QueueEntryState{}
	for _, entry := range open {
		state[entry.EntryID] = entry.State
	}
	var problems []string
	for index := range open {
		entry := &open[index]
		mark := entry.splitMark
		if mark == nil || entry.State == QueueEntryHandedBack {
			continue
		}
		generations, err := queues.Generations(key, mark.EntryID)
		if err != nil || mark.Generation == 0 || int(mark.Generation) > len(generations) || generations[mark.Generation-1].Split == nil {
			entry.Why += fmt.Sprintf("; it is marked as in a part of candidate %d of entry %d, whose split could not be read, so it waits in the order as any entry does", mark.Generation, mark.EntryOrder)
			if err != nil {
				problems = append(problems, fmt.Sprintf("the split of candidate %d of entry %d could not be read: %v", mark.Generation, mark.EntryOrder, err))
			}
			continue
		}
		split := *generations[mark.Generation-1].Split
		part := slices.IndexFunc(split.Parts, func(ids []string) bool { return slices.Contains(ids, entry.EntryID) })
		if part < 0 {
			continue
		}
		standing := QueueSplitStanding{FromEntry: mark.EntryID, FromOrder: mark.EntryOrder, FromGeneration: mark.Generation,
			Why: split.Says(), Part: part + 1, Parts: len(split.Parts)}
		for number, ids := range split.Parts {
			if slices.ContainsFunc(ids, func(id string) bool {
				at, listed := state[id]
				return listed && at != QueueEntryHandedBack
			}) {
				standing.PartsLeft = append(standing.PartsLeft, number+1)
			}
		}
		left := make([]string, 0, len(standing.PartsLeft))
		for _, number := range standing.PartsLeft {
			left = append(left, fmt.Sprint(number))
		}
		standing.Says = fmt.Sprintf("in part %d of %d of candidate %d of entry %d, which was split because %s; parts still to try: %s",
			standing.Part, standing.Parts, standing.FromGeneration, standing.FromOrder, standing.Why, strings.Join(left, ", "))
		entry.Split = &standing
	}
	return problems
}

// queueFigures is the queue's figures for the day before now, from the
// entries read: the candidates that landed, and the splits made and how each
// came out. A zero now has no figures.
func queueFigures(queues MergeQueues, key runstate.MergeQueueKey, read []QueueEntryStanding, now time.Time) *QueueFigures {
	if now.IsZero() {
		return nil
	}
	since := now.Add(-queueFiguresWindow)
	figures := QueueFigures{}
	landed := map[string]bool{}
	for _, entry := range read {
		if entry.State == QueueEntryLanded || entry.State == QueueEntryRecording {
			landed[entry.EntryID] = true
		}
		if entry.landedHere && entry.left.After(since) {
			figures.Candidates++
			figures.Entries += 1 + entry.landedWith
		}
	}
	type made struct {
		holder runstate.MergeQueueSplitMark
		split  runstate.MergeQueueSplit
	}
	var splits []made
	for _, entry := range read {
		if entry.Finished() && !entry.left.After(since) {
			continue
		}
		generations, err := queues.Generations(key, entry.EntryID)
		if err != nil {
			continue
		}
		for _, generation := range generations {
			if split := generation.Split; split != nil {
				splits = append(splits, made{runstate.MergeQueueSplitMark{EntryID: generation.EntryID, EntryOrder: generation.EntryOrder, Generation: generation.Number}, *split})
			}
		}
	}
	for _, s := range splits {
		if s.split.Kind == runstate.MergeQueueSplitRefusedEntries || !s.split.At.After(since) {
			continue
		}
		figures.Splits++
		// The failure repeated where a part was split again; it did not where
		// no part was and every entry of every part landed.
		repeated := slices.ContainsFunc(splits, func(other made) bool {
			return other.split.From != nil && other.split.From.Names(s.holder.EntryID, s.holder.Generation)
		})
		all := true
		for _, part := range s.split.Parts {
			for _, id := range part {
				all = all && landed[id]
			}
		}
		if !repeated && all {
			figures.NotRepeated++
			figures.NotRepeatedSays = append(figures.NotRepeatedSays, fmt.Sprintf("candidate %d of entry %d was split because %s, the failure did not repeat on any part, and every entry landed", s.holder.Generation, s.holder.EntryOrder, s.split.Says()))
		}
	}
	perCandidate := "none landed"
	if figures.Candidates > 0 {
		perCandidate = fmt.Sprintf("%.1f entries per landed candidate", float64(figures.Entries)/float64(figures.Candidates))
	}
	figures.Says = fmt.Sprintf("in the last day %d candidates landed %d entries (%s); %d failed candidates were split, and %d of those failures did not repeat on any part",
		figures.Candidates, figures.Entries, perCandidate, figures.Splits, figures.NotRepeated)
	if len(figures.NotRepeatedSays) > 0 {
		figures.Says += ": " + strings.Join(figures.NotRepeatedSays, "; ")
	}
	return &figures
}
