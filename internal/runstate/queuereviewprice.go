package runstate

// What the merge queue's review of a run's change cost, added to the run's
// price.
//
// The queue reviews a candidate after the run that made the change has ended,
// so the review's events go to the generation's own event log
// (MergeQueueGeneration.EventStream) rather than to the run's, and pricing a
// run from its own log leaves the review out. Each run whose change a reviewed
// candidate carried is charged its part of what that log says the provider
// reported: the whole for a candidate of one entry, and one over the number of
// entries for a candidate of several, by the same rule the cost log shares such
// a call by (spendshares.go).
//
// Which reviews charge a run is kept beside the queue, one small record per run
// (reviews-<run>.json in the queue's directory), so pricing a run reads that
// record and the logs it names and never the queue's whole history. The record
// is written by the queue's own worker in the same act as saving a reviewed
// generation (RecordGeneration). A queue whose records predate it is indexed
// once, by the first price that needs it, and a marker says the queue has been;
// a write of the index that fails removes the marker, so the next price builds
// it again rather than trusting an index that may be short.
//
// The money is shared and the invocation is not: each run counts the review as
// one invocation made for it, as the cost log counts a shared call once to each
// item it has a share of. The token figures are shared with the money, so a sum
// across the runs adds back up to what the review was billed for.
//
// A review that recorded a session and whose log cannot say what it cost makes
// the run's price a floor, never a figure that reads as all of it, and so does
// an index that could not be read or built.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

const (
	queueReviewIndexVersion = 1
	// queueReviewIndexMarker says every generations record the queue held when
	// it was written has been indexed, and what could not be read of them.
	queueReviewIndexMarker = "reviews-index.json"
	queueReviewIndexLock   = "reviews.lock"
)

func queueReviewIndexName(runID string) string { return "reviews-" + runID + ".json" }

// queueReviewCharge is one generation's review as one run is charged for it:
// Numerator over Denominator of what the generation's log holds.
type queueReviewCharge struct {
	EntryID     string `json:"entry_id"`
	Generation  uint64 `json:"generation"`
	Stream      string `json:"stream"`
	Sessioned   bool   `json:"sessioned,omitempty"`
	Numerator   int    `json:"numerator"`
	Denominator int    `json:"denominator"`
}

func (c queueReviewCharge) fraction() float64 {
	if c.Denominator <= 0 {
		return 0
	}
	return float64(c.Numerator) / float64(c.Denominator)
}

// queueReviewRecord is every review charged to one run.
type queueReviewRecord struct {
	Version int                 `json:"version"`
	RunID   string              `json:"run_id"`
	Reviews []queueReviewCharge `json:"reviews"`
}

type queueReviewMarker struct {
	Version  int      `json:"version"`
	Problems []string `json:"problems,omitempty"`
}

// reviewCharges is what one generation's review charges each run whose change
// its candidate carried. A generation with no review begun, or whose review
// stood on the run's own approval of identical files, charges nothing: that
// review is in the run's own log. runs resolves the run of an entry a
// generation recorded before generations named their entries' runs.
func reviewCharges(generation MergeQueueGeneration, runs func() (map[string]string, error)) (map[string]queueReviewCharge, error) {
	if generation.Review == nil || generation.Review.Identical != nil {
		return nil, nil
	}
	entries, err := generation.CandidateEntries()
	if err != nil {
		return nil, err
	}
	charges := map[string]queueReviewCharge{}
	for _, entry := range entries {
		run := entry.RunID
		if run == "" {
			known, err := runs()
			if err != nil {
				return nil, err
			}
			run = known[entry.EntryID]
		}
		if run == "" {
			continue
		}
		charge := charges[run]
		if charge.Denominator == 0 {
			charge = queueReviewCharge{
				EntryID: generation.EntryID, Generation: generation.Number, Stream: generation.EventStream(),
				Sessioned: strings.TrimSpace(generation.Review.SessionID) != "", Denominator: len(entries),
			}
		}
		// Two entries of one candidate made by the same run count both their
		// parts to it.
		charge.Numerator++
		charges[run] = charge
	}
	return charges, nil
}

// queueRunsOnce is the run of every entry a queue admitted, read the first
// time it is asked for.
func (s *MergeQueueStore) queueRunsOnce(queueRoot *repowrite.PinnedRoot, key MergeQueueKey) func() (map[string]string, error) {
	var runs map[string]string
	var err error
	read := false
	return func() (map[string]string, error) {
		if !read {
			read = true
			var queue MergeQueue
			if queue, err = s.load(queueRoot, key, false); err == nil {
				runs = make(map[string]string, len(queue.Entries))
				for _, entry := range queue.Entries {
					runs[entry.EntryID] = entry.RunID
				}
			}
		}
		return runs, err
	}
}

// indexReview records which runs a saved generation's review charges. It is
// called once the generation is saved, and a failure to record it removes the
// queue's marker, so the next price indexes the queue again from its records.
func (s *MergeQueueStore) indexReview(queueRoot *repowrite.PinnedRoot, key MergeQueueKey, generation MergeQueueGeneration) {
	charges, err := reviewCharges(generation, s.queueRunsOnce(queueRoot, key))
	if err == nil && len(charges) == 0 {
		return
	}
	if err == nil {
		err = withReviewIndexLock(queueRoot, func() error { return writeReviewCharges(queueRoot, charges) })
	}
	if err != nil {
		_ = queueRoot.Remove(queueReviewIndexMarker)
	}
}

// withReviewIndexLock holds the queue's index lock, which only an index write
// takes, for the length of one.
func withReviewIndexLock(queueRoot *repowrite.PinnedRoot, work func() error) error {
	file, err := queueRoot.OpenLock(queueReviewIndexLock, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := lockStateFile(context.Background(), file); err != nil {
		return err
	}
	defer func() { _ = releaseStateFile(file) }()
	return work()
}

// writeReviewCharges adds each run's charge to its record, replacing a charge
// for the same generation and writing nothing for a record that already says
// it. The index lock is held.
func writeReviewCharges(queueRoot *repowrite.PinnedRoot, charges map[string]queueReviewCharge) error {
	var problems []error
	for run, charge := range charges {
		if !ValidRunID(run) {
			continue
		}
		record, err := readReviewCharges(queueRoot, run)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		replaced, same := false, false
		for index, kept := range record.Reviews {
			if kept.EntryID == charge.EntryID && kept.Generation == charge.Generation {
				same, replaced = kept == charge, true
				record.Reviews[index] = charge
			}
		}
		if same {
			continue
		}
		if !replaced {
			record.Reviews = append(record.Reviews, charge)
		}
		record.Version, record.RunID = queueReviewIndexVersion, run
		encoded, err := encodeRecord("merge queue review index", record)
		if err == nil {
			err = queueRoot.WriteFile(queueReviewIndexName(run), encoded, 0o600, false)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("record the merge queue's reviews of run %s: %w", run, err))
		}
	}
	return errors.Join(problems...)
}

// readReviewCharges is one run's record, empty where none was written.
func readReviewCharges(queueRoot *repowrite.PinnedRoot, run string) (queueReviewRecord, error) {
	encoded, err := queueRoot.ReadFile(queueReviewIndexName(run))
	if errors.Is(err, fs.ErrNotExist) {
		return queueReviewRecord{}, nil
	}
	if err != nil {
		return queueReviewRecord{}, fmt.Errorf("read the merge queue's reviews of run %s: %w", run, err)
	}
	var record queueReviewRecord
	if _, err := decodeTolerating(encoded, &record); err != nil {
		return queueReviewRecord{}, fmt.Errorf("decode the merge queue's reviews of run %s: %w", run, err)
	}
	return record, nil
}

// readReviewMarker is the queue's marker, and false where the queue has not
// been indexed.
func readReviewMarker(queueRoot *repowrite.PinnedRoot) (queueReviewMarker, bool, error) {
	encoded, err := queueRoot.ReadFile(queueReviewIndexMarker)
	if errors.Is(err, fs.ErrNotExist) {
		return queueReviewMarker{}, false, nil
	}
	if err != nil {
		return queueReviewMarker{}, false, err
	}
	var marker queueReviewMarker
	if _, err := decodeTolerating(encoded, &marker); err != nil {
		return queueReviewMarker{}, false, err
	}
	return marker, marker.Version == queueReviewIndexVersion, nil
}

// buildReviewIndex indexes every generations record a queue holds, once, and
// writes the marker saying it has. A record that cannot be read is named in the
// marker, and every run of that queue is priced as a floor while it stands.
func (s *MergeQueueStore) buildReviewIndex(queueRoot *repowrite.PinnedRoot, key MergeQueueKey) (queueReviewMarker, error) {
	var marker queueReviewMarker
	err := withReviewIndexLock(queueRoot, func() error {
		// Another process may have built it while this one waited.
		if kept, built, err := readReviewMarker(queueRoot); err == nil && built {
			marker = kept
			return nil
		}
		files, err := queueRoot.ReadDirectory(".")
		if err != nil {
			return err
		}
		runs := s.queueRunsOnce(queueRoot, key)
		marker = queueReviewMarker{Version: queueReviewIndexVersion}
		for _, file := range files {
			name := file.Name()
			if file.IsDir() || !strings.HasPrefix(name, "generations-") || !strings.HasSuffix(name, ".json") {
				continue
			}
			entryID := strings.TrimSuffix(strings.TrimPrefix(name, "generations-"), ".json")
			record, err := s.loadGenerations(queueRoot, key, entryID, false)
			if err != nil {
				marker.Problems = append(marker.Problems, err.Error())
				continue
			}
			for _, generation := range record.Generations {
				charges, err := reviewCharges(generation, runs)
				if err == nil {
					err = writeReviewCharges(queueRoot, charges)
				}
				if err != nil {
					marker.Problems = append(marker.Problems, err.Error())
				}
			}
		}
		encoded, err := encodeRecord("merge queue review index marker", marker)
		if err != nil {
			return err
		}
		return queueRoot.WriteFile(queueReviewIndexMarker, encoded, 0o600, false)
	})
	return marker, err
}

// queueReviewsOf is every merge queue review charged to one run, where the
// run's change was admitted to a queue, the directory their logs are kept in,
// and what makes that list possibly short.
func (s *Store) queueReviewsOf(state State) ([]queueReviewCharge, string, string) {
	if state.MergeQueue == nil || s.stateRoot == "" {
		return nil, "", ""
	}
	key := state.MergeQueue.Key()
	short := func(err error) string {
		return "the merge queue's record of its reviews could not be read, so the queue's review of this run's change may be missing: " + err.Error()
	}
	queues, err := NewMergeQueueStore(s.stateRoot, s.productID)
	if err != nil {
		return nil, "", short(err)
	}
	root, err := pinStateRoot(queues.stateRoot, queues.anchor)
	if err != nil {
		return nil, "", short(err)
	}
	defer root.Close()
	queueRoot, err := root.OpenDirectory(path.Join(filepath.ToSlash(queues.directory()), key.directory()))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", ""
	}
	if err != nil {
		return nil, "", short(err)
	}
	defer queueRoot.Close()
	marker, built, err := readReviewMarker(queueRoot)
	if err == nil && !built {
		marker, err = queues.buildReviewIndex(queueRoot, key)
	}
	if err != nil {
		return nil, "", short(err)
	}
	record, err := readReviewCharges(queueRoot, state.RunID)
	if err != nil {
		return nil, "", short(err)
	}
	problem := ""
	if len(marker.Problems) > 0 {
		problem = short(errors.New(strings.Join(marker.Problems, "; ")))
	}
	return record.Reviews, filepath.Join(queues.Root(), mergeQueueEventsDirectory), problem
}

// chargeQueueReviews adds to one run's price its part of every queue review of
// its change. A run its own log cannot price stays unknown: a share of a review
// added to nothing would read as all the run cost. It returns the review logs
// it priced from, which is what a price kept between readings is checked
// against (RecordMemo.keptPrice).
func (s *Store) chargeQueueReviews(run *RunPrice, state State) (logs []string) {
	if !run.Known() {
		return nil
	}
	charges, events, problem := s.queueReviewsOf(state)
	var missing []string
	if problem != "" {
		missing = append(missing, problem)
	}
	for _, charge := range charges {
		log := filepath.Join(events, mergeQueueEventLogName(charge.Stream))
		logs = append(logs, log)
		scanned, err := s.memo.eventSpend(log)
		if err != nil || scanned.spend.Invocations() == 0 {
			if charge.Sessioned {
				reason := "its event log holds no invocation to price"
				if err != nil {
					reason = err.Error()
				}
				missing = append(missing, fmt.Sprintf("the merge queue's review of generation %d of entry %s recorded a session, and what it cost cannot be read: %s", charge.Generation, charge.EntryID, reason))
			}
			continue
		}
		if scanned.missing != "" {
			missing = append(missing, fmt.Sprintf("the merge queue's review of generation %d of entry %s: %s", charge.Generation, charge.EntryID, scanned.missing))
		}
		part := scanned.spend.part(charge.fraction())
		run.Phases.Merge(part)
		run.CostUSD += part.TotalUSD()
		run.Invocations += part.Invocations()
		run.Tokens.Merge(scanned.tokens.part(charge.fraction()))
	}
	if len(missing) == 0 {
		return logs
	}
	if run.Incomplete != "" {
		missing = append([]string{run.Incomplete}, missing...)
	}
	run.Incomplete = strings.Join(missing, "; ")
	return logs
}

// queueReviewFiles is the merge queue's files a run's share of its reviews is
// read from: the queue's index marker and the run's own record of its charges.
// None where the run's change was never admitted to a queue.
func (s *Store) queueReviewFiles(state State) []string {
	if state.MergeQueue == nil || s.stateRoot == "" {
		return nil
	}
	queues, err := NewMergeQueueStore(s.stateRoot, s.productID)
	if err != nil {
		return nil
	}
	queue := filepath.Join(queues.Root(), state.MergeQueue.Key().directory())
	return []string{filepath.Join(queue, queueReviewIndexMarker), filepath.Join(queue, queueReviewIndexName(state.RunID))}
}

// part is the split with its money and tokens taken at fraction and its
// invocation counts whole, which is how a run is charged its share of a call
// made for several. It carries no waits: a wait is the run's own.
func (p PhaseSpend) part(fraction float64) PhaseSpend {
	cost := func(phase PhaseCost) PhaseCost {
		return PhaseCost{CostUSD: phase.CostUSD * fraction, Invocations: phase.Invocations, Tokens: phase.Tokens.part(fraction)}
	}
	return PhaseSpend{Development: cost(p.Development), Review: cost(p.Review), Repair: cost(p.Repair), Unattributed: cost(p.Unattributed)}
}

// part is the usage with its token figures taken at fraction, rounded to
// whole tokens, and its invocation counts whole.
func (t TokenUsage) part(fraction float64) TokenUsage {
	if fraction == 1 {
		return t
	}
	share := func(tokens int64) int64 { return int64(math.Round(float64(tokens) * fraction)) }
	scaled := t
	scaled.InputTokens = share(t.InputTokens)
	scaled.CacheReadTokens = share(t.CacheReadTokens)
	scaled.CacheCreationTokens = share(t.CacheCreationTokens)
	scaled.CacheWrite5mTokens = share(t.CacheWrite5mTokens)
	scaled.CacheWrite1hTokens = share(t.CacheWrite1hTokens)
	scaled.OutputTokens = share(t.OutputTokens)
	return scaled
}
