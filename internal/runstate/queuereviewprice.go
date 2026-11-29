package runstate

// What the merge queue's review of a run's change cost, added to the run's
// price.
//
// The queue reviews a candidate after the run that made the change has ended,
// so the review's events go to the generation's own event log
// (MergeQueueGeneration.EventStream) rather than to the run's, and pricing a
// run from its own log leaves the review out. This reads every generation the
// product's queues have recorded, finds the runs whose changes each candidate
// carried, and charges each of those runs its part of what the generation's log
// says the provider reported: the whole for a candidate of one entry, and one
// over the number of entries for a candidate of several, by the same rule the
// cost log shares such a call by (spendshares.go).
//
// The money is shared and the invocation is not: each run counts the review as
// one invocation made for it, as the cost log counts a shared call once to each
// item it has a share of. The token figures are shared with the money, so a sum
// across the runs adds back up to what the review was billed for.
//
// A review that recorded a session and whose log cannot say what it cost makes
// the run's price a floor, never a figure that reads as all of it, and a
// generations record that cannot be read does the same to every run admitted
// to that queue.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// queueDirectoryPattern is a queue's directory under the product's merge
// queues (MergeQueueKey.directory); the events directory beside them is not
// one.
var queueDirectoryPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

// queueReviewShare is one generation's review as one run is charged for it.
type queueReviewShare struct {
	entryID    string
	generation uint64
	// log is the generation's event log, and fraction the part of what it
	// holds that counts to the run.
	log      string
	fraction float64
	// sessioned reports a review session recorded on the generation, so a log
	// holding no invocation lost one rather than never had one.
	sessioned bool
}

// queueReviews is every merge queue review the product has recorded, by the
// run each is charged to.
type queueReviews struct {
	byRun map[string][]queueReviewShare
	// unreadable says, by queue directory, why some of that queue's record
	// could not be read; every run admitted to that queue may be missing a
	// review from its price.
	unreadable map[string]string
	// unlisted says why the queues could not be listed at all, which leaves
	// every run admitted to any queue possibly missing one.
	unlisted string
	cache    *queueReviewCache
}

// queueReviewCache keeps what the queues' records and the generations' logs
// were read as, by file, for as long as each file keeps the size and
// modification time it was read at. A product's queues hold thousands of
// generations records, and a surface prices one item after another, so
// reading every record again for each item would make every price wait on all
// of them. A file that changes is read again; nothing kept is ever used for a
// file that has.
type queueReviewCache struct {
	mu      sync.Mutex
	records map[string]keptGenerations
	queues  map[string]keptQueueRuns
	logs    map[string]keptQueueLog
}

func newQueueReviewCache() *queueReviewCache {
	return &queueReviewCache{records: map[string]keptGenerations{}, queues: map[string]keptQueueRuns{}, logs: map[string]keptQueueLog{}}
}

// fileStamp is what a kept reading is checked against.
type fileStamp struct {
	size     int64
	modified time.Time
}

func stampOf(info fs.FileInfo) fileStamp {
	return fileStamp{size: info.Size(), modified: info.ModTime()}
}

// reviewedCandidate is one generation's review, as one generations record
// says it: the entries its candidate carried, a run named for each where the
// generation names them.
type reviewedCandidate struct {
	entryID    string
	generation uint64
	stream     string
	sessioned  bool
	entries    []MergeQueueCandidateEntry
}

type keptGenerations struct {
	stamp      fileStamp
	key        MergeQueueKey
	candidates []reviewedCandidate
	problems   []string
}

type keptQueueRuns struct {
	stamp fileStamp
	runs  map[string]string
	err   error
}

type keptQueueLog struct {
	stamp fileStamp
	spend eventSpend
}

// queueReviews reads every generation of every queue of the product. It never
// fails, for the reason pricing a run never fails: what cannot be read is said
// beside the price it leaves short.
func (s *Store) queueReviews() *queueReviews {
	cache := s.queueReviewCache
	if cache == nil {
		cache = newQueueReviewCache()
	}
	reviews := &queueReviews{byRun: map[string][]queueReviewShare{}, unreadable: map[string]string{}, cache: cache}
	if s.stateRoot == "" {
		return reviews
	}
	queues, err := NewMergeQueueStore(s.stateRoot, s.productID)
	if err != nil {
		reviews.unlisted = err.Error()
		return reviews
	}
	root, err := pinStateRoot(queues.stateRoot, queues.anchor)
	if err != nil {
		reviews.unlisted = fmt.Sprintf("pin the merge queue state root: %v", err)
		return reviews
	}
	defer root.Close()
	base := filepath.ToSlash(queues.directory())
	listed, err := root.ReadDirectory(base)
	if errors.Is(err, fs.ErrNotExist) {
		return reviews
	}
	if err != nil {
		reviews.unlisted = fmt.Sprintf("list the merge queues: %v", err)
		return reviews
	}
	events := filepath.Join(queues.Root(), mergeQueueEventsDirectory)
	cache.mu.Lock()
	defer cache.mu.Unlock()
	for _, entry := range listed {
		if !entry.IsDir() || !queueDirectoryPattern.MatchString(entry.Name()) {
			continue
		}
		if problem := reviews.readQueue(queues, root, path.Join(base, entry.Name()), events); problem != "" {
			reviews.unreadable[entry.Name()] = problem
		}
	}
	return reviews
}

// readQueue adds every review one queue recorded, and says what part of the
// queue's record could not be read. The cache's lock is held.
func (r *queueReviews) readQueue(queues *MergeQueueStore, root *repowrite.PinnedRoot, directory, events string) string {
	queueRoot, err := root.OpenDirectory(directory)
	if err != nil {
		return fmt.Sprintf("open the queue: %v", err)
	}
	defer queueRoot.Close()
	files, err := queueRoot.ReadDirectory(".")
	if err != nil {
		return fmt.Sprintf("list the queue's records: %v", err)
	}
	var problems []string
	var record fs.DirEntry
	for _, file := range files {
		if file.Name() == mergeQueueRecordName {
			record = file
		}
	}
	var runs map[string]string
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || !strings.HasPrefix(name, "generations-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		kept := r.cache.generations(queues, queueRoot, path.Join(directory, name), file)
		problems = append(problems, kept.problems...)
		for _, candidate := range kept.candidates {
			entries := candidate.entries
			// A generation recorded before a generation named its entries' runs is
			// a candidate of one, whose run is the queue's own record of its entry.
			if len(entries) == 1 && entries[0].RunID == "" {
				if runs == nil {
					if runs, err = r.cache.queueRuns(queues, queueRoot, path.Join(directory, mergeQueueRecordName), record, kept.key); err != nil {
						problems = append(problems, err.Error())
						runs = map[string]string{}
					}
				}
				entries = []MergeQueueCandidateEntry{entries[0]}
				entries[0].RunID = runs[entries[0].EntryID]
			}
			r.add(candidate, entries, filepath.Join(events, mergeQueueEventLogName(candidate.stream)))
		}
	}
	return strings.Join(problems, "; ")
}

// generations is what one generations record says of its reviews, read again
// only where the file has changed since it was last read.
func (c *queueReviewCache) generations(queues *MergeQueueStore, queueRoot *repowrite.PinnedRoot, at string, file fs.DirEntry) keptGenerations {
	name := file.Name()
	entryID := strings.TrimSuffix(strings.TrimPrefix(name, "generations-"), ".json")
	// The file is looked at through the queue's own directory: before Go 1.26,
	// an entry of a listing made through a confined root looked itself up by
	// its relative name from the process's working directory, and found nothing.
	info, err := queueRoot.Lstat(name)
	if err != nil {
		return keptGenerations{problems: []string{fmt.Sprintf("entry %s: %v", entryID, err)}}
	}
	if kept, found := c.records[at]; found && kept.stamp == stampOf(info) {
		return kept
	}
	kept := keptGenerations{stamp: stampOf(info)}
	encoded, err := readGenerations(queueRoot, name)
	if err != nil {
		kept.problems = []string{fmt.Sprintf("entry %s: %v", entryID, err)}
		return kept
	}
	if err := json.Unmarshal(encoded, &kept.key); err != nil {
		kept.problems = []string{fmt.Sprintf("entry %s: %v", entryID, err)}
		c.records[at] = kept
		return kept
	}
	recorded, err := queues.decodeGenerations(encoded, kept.key, entryID, false)
	if err != nil {
		kept.problems = []string{err.Error()}
		c.records[at] = kept
		return kept
	}
	for _, generation := range recorded.Generations {
		if generation.Review == nil || generation.Review.Identical != nil {
			// No review was begun, or none was run: the candidate stood on the
			// run's own review, which is in the run's own log.
			continue
		}
		entries, err := generation.CandidateEntries()
		if err != nil {
			kept.problems = append(kept.problems, err.Error())
			continue
		}
		kept.candidates = append(kept.candidates, reviewedCandidate{
			entryID: generation.EntryID, generation: generation.Number, stream: generation.EventStream(),
			sessioned: strings.TrimSpace(generation.Review.SessionID) != "", entries: entries,
		})
	}
	c.records[at] = kept
	return kept
}

// queueRuns is the run of every entry a queue admitted, by entry.
func (c *queueReviewCache) queueRuns(queues *MergeQueueStore, queueRoot *repowrite.PinnedRoot, at string, record fs.DirEntry, key MergeQueueKey) (map[string]string, error) {
	if record == nil {
		return nil, fmt.Errorf("the merge queue for %s has no record of its entries", key.TargetBranch)
	}
	info, err := queueRoot.Lstat(mergeQueueRecordName)
	if err != nil {
		return nil, fmt.Errorf("read the merge queue for %s: %w", key.TargetBranch, err)
	}
	if kept, found := c.queues[at]; found && kept.stamp == stampOf(info) {
		return kept.runs, kept.err
	}
	kept := keptQueueRuns{stamp: stampOf(info)}
	queue, err := queues.load(queueRoot, key, false)
	if err != nil {
		kept.err = err
	} else {
		kept.runs = make(map[string]string, len(queue.Entries))
		for _, entry := range queue.Entries {
			kept.runs[entry.EntryID] = entry.RunID
		}
	}
	c.queues[at] = kept
	return kept.runs, kept.err
}

// add charges one generation's review to the run of every entry its candidate
// carried, an equal part each.
func (r *queueReviews) add(candidate reviewedCandidate, entries []MergeQueueCandidateEntry, log string) {
	part := 1 / float64(len(entries))
	charged := map[string]int{}
	for _, entry := range entries {
		if entry.RunID == "" {
			continue
		}
		// Two entries of one candidate made by the same run count both their
		// parts to it, as one charge.
		if at, seen := charged[entry.RunID]; seen {
			r.byRun[entry.RunID][at].fraction += part
			continue
		}
		charged[entry.RunID] = len(r.byRun[entry.RunID])
		r.byRun[entry.RunID] = append(r.byRun[entry.RunID], queueReviewShare{
			entryID: candidate.entryID, generation: candidate.generation, log: log, fraction: part, sessioned: candidate.sessioned,
		})
	}
}

// scan reads one generation's log, again only where it has changed since it
// was last read.
func (r *queueReviews) scan(log string) (eventSpend, error) {
	info, err := os.Stat(log)
	if err != nil {
		return scanEventSpend(log)
	}
	r.cache.mu.Lock()
	kept, found := r.cache.logs[log]
	r.cache.mu.Unlock()
	if found && kept.stamp == stampOf(info) {
		return kept.spend, nil
	}
	spend, err := scanEventSpend(log)
	if err != nil {
		return spend, err
	}
	r.cache.mu.Lock()
	r.cache.logs[log] = keptQueueLog{stamp: stampOf(info), spend: spend}
	r.cache.mu.Unlock()
	return spend, nil
}

// charge adds to one run's price its part of every queue review of its
// change. A run its own log cannot price stays unknown: a share of a review
// added to nothing would read as all the run cost.
func (r *queueReviews) charge(run *RunPrice, state State) {
	if r == nil || !run.Known() {
		return
	}
	var missing []string
	if state.MergeQueue != nil {
		if r.unlisted != "" {
			missing = append(missing, "the merge queues could not be read, so the queue's review of this run's change may be missing: "+r.unlisted)
		} else if problem, found := r.unreadable[state.MergeQueue.Key().directory()]; found {
			missing = append(missing, "part of the merge queue's record could not be read, so the queue's review of this run's change may be missing: "+problem)
		}
	}
	for _, share := range r.byRun[state.RunID] {
		scanned, err := r.scan(share.log)
		if err != nil || scanned.spend.Invocations() == 0 {
			if share.sessioned {
				reason := "its event log holds no invocation to price"
				if err != nil {
					reason = err.Error()
				}
				missing = append(missing, fmt.Sprintf("the merge queue's review of generation %d of entry %s recorded a session, and what it cost cannot be read: %s", share.generation, share.entryID, reason))
			}
			continue
		}
		if scanned.missing != "" {
			missing = append(missing, fmt.Sprintf("the merge queue's review of generation %d of entry %s: %s", share.generation, share.entryID, scanned.missing))
		}
		part := scanned.spend.part(share.fraction)
		run.Phases.Merge(part)
		run.CostUSD += part.TotalUSD()
		run.Invocations += part.Invocations()
		run.Tokens.Merge(scanned.tokens.part(share.fraction))
	}
	if len(missing) == 0 {
		return
	}
	if run.Incomplete != "" {
		missing = append([]string{run.Incomplete}, missing...)
	}
	run.Incomplete = strings.Join(missing, "; ")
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
