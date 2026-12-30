package runstate

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
)

// The sweep log and the cost log read again by a reader that builds the same
// picture every few seconds, decoding only what was appended since the last
// reading.
//
// Both logs are only ever appended to (SweepStore.Append, SpendStore.Append),
// so a log that is still the same file and has grown holds every line the last
// reading decoded, unchanged, followed by what was added. Only lines ended by
// a newline are kept: a last line with no newline may be a write still under
// way, so it is decoded for the reading that finds it and read again next
// time. A log that is a different file, or is shorter than what was kept, is
// read again from its start. Each reading answers exactly what List would have
// answered over the same bytes, or, of the cost log, exactly what Read would
// have answered of the lines the reader needs.
//
// A cost log cut back and grown past where it was between two readings is the
// same file and no shorter, so for that log the bytes at the start and just
// before where the last reading stopped are checked too (KeptSpendLog.holds),
// because an epic's spending limit is judged on what it answers.
//
// What is kept is what the status picture reads of each log
// (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md). Of the
// cost log that is the few lines charged to a branch review call. The sweep
// log is kept whole, every recorded pass, because the picture reads every
// entry of it: eleven parts of the picture each look through the whole
// log for something different, such as each task's latest pass, the owners'
// latest recommendations on proposed changes still waiting however old
// (readmodel.RecommendedAmendments), and the reports passes keep passing over.

// KeptSweepLog is what readings of one sweep log decoded, kept between them
// (SweepStore.ListKept): every line, since the status picture reads every
// entry of the log. It is safe for concurrent use.
type KeptSweepLog struct {
	mu         sync.Mutex
	kept       keptLog
	recorded   []Sweep
	unreadable []UnreadableSweep
}

// KeptSpendLog is what readings of one cost log keep between them
// (SpendStore.ReadBranchReviewsKept): the lines charged to a branch review
// call, which are the only lines the status picture reads of the log, and
// what folding and correcting the lines after them needs, rather than every
// line. It is safe for concurrent use.
type KeptSpendLog struct {
	mu   sync.Mutex
	kept keptLog
	// head and tail are the digests of the bytes kept read at the start of the
	// log and just before where it stopped (progressDigests), and empty where
	// they could not be taken.
	head, tail string
	// lines are the lines charged to a branch review call, as Read answers
	// them: corrected for their session, with every later estimate of the same
	// call folded on (foldRevisions).
	lines []Spend
	// latest is, for each invocation id a line that is not a later estimate
	// was recorded under, where the latest such line is in lines, or -1 where
	// it is charged to no branch review call and so is not kept: a later
	// estimate folds onto that line and no other.
	latest map[string]int
	// costs is where correcting the lines for their sessions had got to after
	// the last line kept.
	costs      SessionCosts
	unreadable []UnreadableSpend
}

// keptLog is where a kept reading of one log stopped: the file it read, how
// many bytes of it ended in a newline, and how many lines those were.
type keptLog struct {
	file  os.FileInfo
	bytes int64
	lines int
	// decoded is how many bytes readings have decoded from the file, which is
	// what a test reads to see a reading decode only what was appended.
	decoded int64
}

// carriesOn reports whether info is the file this kept reading read, still
// holding everything it kept.
func (k keptLog) carriesOn(info os.FileInfo) bool {
	return k.file != nil && os.SameFile(k.file, info) && info.Size() >= k.bytes
}

// DecodedBytes is how many bytes of the log readings through k have decoded
// since it was made.
func (k *KeptSweepLog) DecodedBytes() int64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.kept.decoded
}

// DecodedBytes is how many bytes of the log readings through k have decoded
// since it was made.
func (k *KeptSpendLog) DecodedBytes() int64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.kept.decoded
}

// ListKept is List, decoding only the lines appended since kept last read the
// log. The sweeps it returns are a copy the caller may reorder, sharing what
// each sweep holds with kept, so a caller must not change a sweep's contents.
func (s *SweepStore) ListKept(kept *KeptSweepLog) ([]Sweep, []UnreadableSweep, error) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		kept.kept = keptLog{decoded: kept.kept.decoded}
		kept.recorded, kept.unreadable = nil, nil
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open the sweep log: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("open the sweep log: %w", err)
	}
	if !kept.kept.carriesOn(info) {
		kept.kept = keptLog{file: info, decoded: kept.kept.decoded}
		kept.recorded, kept.unreadable = nil, nil
	}
	var tail []Sweep
	var tailUnreadable []UnreadableSweep
	readErr := kept.kept.appended(file, maxEncodedSweepBytes, func(text []byte, line int, overlong, complete bool) bool {
		if overlong {
			// List's scanner stops at a line it cannot hold, and so does this.
			return false
		}
		entry, unreadable, ok := s.decodeLine(strings.TrimSpace(string(text)), line)
		switch {
		case complete && ok:
			kept.recorded = append(kept.recorded, entry)
		case complete && unreadable != nil:
			kept.unreadable = append(kept.unreadable, *unreadable)
		case ok:
			tail = append(tail, entry)
		case unreadable != nil:
			tailUnreadable = append(tailUnreadable, *unreadable)
		}
		return true
	})
	recorded := make([]Sweep, 0, len(kept.recorded)+len(tail))
	recorded = append(append(recorded, kept.recorded...), tail...)
	unreadable := append(append([]UnreadableSweep(nil), kept.unreadable...), tailUnreadable...)
	if readErr != nil {
		return recorded, unreadable, fmt.Errorf("read the sweep log: %w", readErr)
	}
	return recorded, unreadable, nil
}

// ReadBranchReviewsKept is what Read answers of the lines charged to a branch
// review call (Spend.BranchReviewID), in Read's order and folded and corrected
// as Read folds and corrects them, with every line Read could not read,
// decoding only the lines appended since kept last read the log. A named
// epic's cost reads nothing else of the log (epiccost.SpendPrices), so that is
// all kept holds, however long the log grows. What it returns shares what each
// line holds with kept, so a caller must not change a line's contents.
func (s *SpendStore) ReadBranchReviewsKept(kept *KeptSpendLog) (SpendLog, error) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		kept.forget(keptLog{decoded: kept.kept.decoded})
		return SpendLog{}, nil
	}
	if err != nil {
		return SpendLog{}, fmt.Errorf("open spend log: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return SpendLog{}, fmt.Errorf("open spend log: %w", err)
	}
	if !kept.kept.carriesOn(info) || !kept.holds(file) {
		kept.forget(keptLog{file: info, decoded: kept.kept.decoded})
		// A reading starting from nothing starts from the summary of the
		// log's recent lines where there is one (spendsummary.go), which
		// holds every line charged to a branch review call.
		s.seedBranchReviews(kept, file, info)
	}
	var tail *Spend
	var tailUnreadable []UnreadableSpend
	readErr := kept.kept.appended(file, maxEncodedSpendBytes, func(text []byte, number int, overlong, complete bool) bool {
		var unreadable *UnreadableSpend
		var line Spend
		decoded := false
		if overlong {
			unreadable = &UnreadableSpend{
				Line:    number,
				Problem: fmt.Sprintf("the line is longer than the %d bytes a spend is written in", maxEncodedSpendBytes),
			}
		} else {
			line, unreadable, decoded = s.decodeLine(text, number)
		}
		switch {
		case complete && decoded:
			kept.add(correctSpend(&kept.costs, line))
		case complete && unreadable != nil:
			kept.unreadable = append(kept.unreadable, *unreadable)
		case decoded:
			// A line not yet ended is corrected against the sessions as they
			// stand and leaves them as they stood, since it is read again.
			session := strings.TrimSpace(line.SessionID)
			previous, seen := kept.costs.reported[session]
			corrected := correctSpend(&kept.costs, line)
			tail = &corrected
			if seen {
				kept.costs.reported[session] = previous
			} else {
				delete(kept.costs.reported, session)
			}
		case unreadable != nil:
			tailUnreadable = append(tailUnreadable, *unreadable)
		}
		return true
	})
	if readErr != nil {
		return SpendLog{}, fmt.Errorf("read spend log: %w", readErr)
	}
	// Digests that cannot be taken match nothing, so the next reading starts again.
	kept.head, kept.tail, _ = progressDigests(file, kept.kept.bytes)
	lines := slices.Clone(kept.lines)
	if tail != nil {
		lines = kept.folded(lines, *tail)
	}
	return SpendLog{
		Lines:      lines,
		Unreadable: append(append([]UnreadableSpend(nil), kept.unreadable...), tailUnreadable...),
	}, nil
}

// holds reports a log that still begins with the bytes k read of it.
func (k *KeptSpendLog) holds(file *os.File) bool {
	head, tail, err := progressDigests(file, k.kept.bytes)
	return err == nil && head == k.head && tail == k.tail
}

// Held is how many lines of the cost log k holds between readings.
func (k *KeptSpendLog) Held() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.lines)
}

// forget starts the kept reading again from where reading is.
func (k *KeptSpendLog) forget(reading keptLog) {
	k.kept = reading
	k.lines, k.latest, k.costs, k.unreadable = nil, nil, SessionCosts{}, nil
}

// add folds one corrected line onto what is kept, exactly as foldRevisions
// folds it among every line before it, keeping it only where it is charged to
// a branch review call.
func (k *KeptSpendLog) add(line Spend) {
	if line.Revision() {
		k.lines = k.folded(k.lines, line)
		return
	}
	at := -1
	if line.BranchReviewID != "" {
		at = len(k.lines)
		k.lines = append(k.lines, line)
	}
	if id := strings.TrimSpace(line.InvocationID); id != "" {
		if k.latest == nil {
			k.latest = map[string]int{}
		}
		k.latest[id] = at
	}
}

// folded is lines with one more line folded on as foldRevisions folds it,
// where nothing after it can be folded onto it: a later estimate changes the
// line it estimates, or stands as a line of its own where that line is not in
// the log. It changes no line lines already shares with an earlier answer.
func (k *KeptSpendLog) folded(lines []Spend, line Spend) []Spend {
	if !line.Revision() {
		if line.BranchReviewID != "" {
			lines = append(lines, line)
		}
		return lines
	}
	at, found := k.latest[line.Revises]
	switch {
	case !found:
		if line.BranchReviewID != "" {
			lines = append(lines, line)
		}
	case at >= 0:
		original := &lines[at]
		original.Earlier = append(slices.Clip(original.Earlier), original.Figure())
		figure := *line.Cost
		original.Cost = &figure
	}
	return lines
}

// appended hands each line after what k kept to each, numbered on from the
// lines k kept, and keeps every line ended by a newline. A line longer than
// limit is handed over as overlong with none of its text, and each stops the
// reading by returning false, keeping nothing from that line on. A last line
// with no newline is handed over as not complete, and is not kept.
func (k *keptLog) appended(file *os.File, limit int, each func(text []byte, line int, overlong, complete bool) bool) error {
	if _, err := file.Seek(k.bytes, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(file, 64<<10)
	var line []byte
	var size int64
	overlong := false
	for {
		chunk, err := reader.ReadSlice('\n')
		size += int64(len(chunk))
		complete := err == nil
		if !overlong {
			line = append(line, bytes.TrimSuffix(chunk, []byte{'\n'})...)
			if len(line) >= limit {
				line, overlong = nil, true
			}
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case err != nil && !errors.Is(err, io.EOF):
			return err
		case !complete && size == 0:
			return nil
		}
		k.decoded += size
		if !each(line, k.lines+1, overlong, complete) {
			return errors.New("a line is longer than any the writer makes")
		}
		if !complete {
			return nil
		}
		k.bytes += size
		k.lines++
		line, size, overlong = nil, 0, false
	}
}
