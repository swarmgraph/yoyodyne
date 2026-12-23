package runstate

// The recent lines of the cost log, read once and kept, so a reader that wants
// only the last few weeks does not decode every line the product has ever
// recorded.
//
// `yoyo status` reads the cost log for the spend windows, the weekly cost
// figures, the week's budget for document upkeep, and the cost of each named
// epic. Each wants only lines of the last few weeks, or the few charged to a
// branch review call, yet each decoded the whole log, tens of megabytes, on
// every call. The log is only ever appended to, so what Read answers of it up
// to the end of a line is fixed once that line is written: a later line can
// fold a later estimate onto an earlier one, and correct its own amount by the
// session's earlier lines, and nothing else. So a summary of Read's answer up
// to some point, with what correcting and folding the lines after it needs, is
// read on from that point by the next reader and answers as Read would.
//
// The summary holds the lines recorded at or after its horizon, five weeks
// back when it is made, and every line charged to a branch review call
// whenever it was recorded; for every other line only its invocation id, so a
// later estimate of it folds onto nothing, as it folds onto a line outside the
// window in Read. ReadSince answers from it for any moment from the horizon
// on, and a reader asking for earlier lines is answered by Read. The horizon
// moves forward when it falls a week behind, dropping the lines before it.
//
// It is kept in the product's spend index, beside what each finished event
// stream spent (streamspendindex.go), and taken up only where the log still
// begins with the bytes it was made from (streamProgress.holds). A summary that
// is missing, will not read, or fails that check is made again from the log,
// and nothing is lost. A last line with no newline may be a write still under
// way, so it is read for the answer that finds it and kept out of the summary,
// as KeptSpendLog keeps it out. One process also keeps the summary in memory
// between its readings, so the four readers of one status read the file once.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/pricing"
)

const (
	spendSummaryVersion = 1
	spendSummaryName    = "spend-log.json"
	// spendSummaryDays is how far back a new summary's horizon is, and
	// spendSummarySlack how far behind that it may fall before it is moved.
	spendSummaryDays  = 35
	spendSummarySlack = 7
	// spendSummaryRewrite is how many more bytes of the log must have been read
	// before the summary on disk is written again: reading on over fewer costs
	// the next process less than writing the summary would.
	spendSummaryRewrite = 1 << 20
	// maxEncodedSpendSummaryBytes bounds the summary; past it, it is not kept
	// and the next process reads the log again.
	maxEncodedSpendSummaryBytes = 256 << 20
)

// spendSummary is Read's answer up to Bytes of the log, narrowed to what it
// holds, and what reading on from there needs.
type spendSummary struct {
	Version int `json:"version"`
	// Horizon is the moment from which every line is held.
	Horizon time.Time `json:"horizon"`
	// Bytes is how far into the log it was read, every line of it ended by a
	// newline; Lines is how many lines those were; Head and Tail the digests
	// that say the log still begins with them.
	Bytes int64  `json:"bytes"`
	Lines int    `json:"lines"`
	Head  string `json:"head"`
	Tail  string `json:"tail"`
	// Held is the lines held, corrected and folded as Read leaves them, in
	// the log's order.
	Held []heldSpend `json:"held"`
	// Latest is, for each invocation id a line that is not a later estimate
	// was recorded under, where in Held the latest such line is, or -1 where
	// it is not held.
	Latest map[string]int `json:"latest,omitempty"`
	// Sessions is each session's last reported figure (SessionCosts).
	Sessions   map[string]float64 `json:"sessions,omitempty"`
	Unreadable []UnreadableSpend  `json:"unreadable,omitempty"`
	// Oldest is the earliest moment any line read was recorded at, which says
	// whether a narrowed answer left lines out before its window.
	Oldest time.Time `json:"oldest,omitzero"`
}

// heldSpend is one held line with the figures it was shown at before its
// latest, which a line's own encoding leaves out.
type heldSpend struct {
	Line    Spend            `json:"line"`
	Earlier []pricing.Figure `json:"earlier,omitempty"`
}

// keptSummaries is each cost log's summary as this process last read or made
// it, by the log's path, with how far into the log the copy on disk reaches.
var keptSummaries = struct {
	mu   sync.Mutex
	logs map[string]*keptSummary
}{logs: map[string]*keptSummary{}}

// ForgetKeptSummaries drops every cost log summary this process holds in
// memory, so a long-lived process that made them for others, as the supervisor
// does as a build starts, does not go on holding them. A later reading in the
// process reads the copy on disk again.
func ForgetKeptSummaries() {
	keptSummaries.mu.Lock()
	defer keptSummaries.mu.Unlock()
	keptSummaries.logs = map[string]*keptSummary{}
}

type keptSummary struct {
	summary spendSummary
	written int64
}

func (s *SpendStore) summaryPath() string {
	return filepath.Join(s.root, streamSpendDirectory, spendSummaryName)
}

// ReadSince is Read narrowed to the lines recorded at or after since, with
// every line Read could not read, and Earlier set where Read holds lines
// recorded before since. It reads only what was appended to the log since the
// summary was last read on, where since is no earlier than the summary's
// horizon.
func (s *SpendStore) ReadSince(since time.Time) (SpendLog, error) {
	// The answer is made while the lock is held: the summary's lines and maps
	// are the ones the next reading in this process reads on into, and what
	// leaves here is a copy that shares nothing a later reading changes.
	keptSummaries.mu.Lock()
	defer keptSummaries.mu.Unlock()
	summary, tail, err := s.readOnLocked(since)
	if err != nil {
		return SpendLog{}, err
	}
	answer := summary.answer(tail)
	narrowed := SpendLog{Unreadable: answer.Unreadable}
	for _, line := range answer.Lines {
		if !line.At.Before(since) {
			narrowed.Lines = append(narrowed.Lines, line)
		} else {
			narrowed.Earlier = true
		}
	}
	if !summary.Oldest.IsZero() && summary.Oldest.Before(since) {
		narrowed.Earlier = true
	}
	if tail != nil && tail.unreadable == nil && tail.line.At.Before(since) {
		narrowed.Earlier = true
	}
	return narrowed, nil
}

// readOnLocked is the summary read on to the end of the log, for an answer
// from since on, and the last line where it has no newline yet. The caller
// holds keptSummaries.mu, and holds it for as long as it reads what is
// returned, which shares its lines and maps with the summary kept for the
// next reading.
func (s *SpendStore) readOnLocked(since time.Time) (spendSummary, *spendTail, error) {
	path := s.Path()
	kept := keptSummaries.logs[path]
	if kept == nil {
		kept = &keptSummary{}
		var stored spendSummary
		if readBoundedSummary(s.summaryPath(), &stored) == nil && stored.Version == spendSummaryVersion {
			kept.summary, kept.written = stored, stored.Bytes
		}
	}

	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		delete(keptSummaries.logs, path)
		return spendSummary{Horizon: since}, nil, nil
	}
	if err != nil {
		return spendSummary{}, nil, fmt.Errorf("open spend log: %w", err)
	}
	defer file.Close()

	horizon := summaryHorizon(time.Now(), since)
	summary := kept.summary
	held := summary.Version == spendSummaryVersion && !since.Before(summary.Horizon) &&
		(summary.Bytes == 0 || streamProgress{Bytes: summary.Bytes, Head: summary.Head, Tail: summary.Tail}.holds(file))
	if !held {
		// A summary to build from the whole log is built by one process at a
		// time: the first reading after a new build, or after the summary was
		// lost, finds none, and every part of the product reads the log at
		// once then. The one holding the lock builds and writes it; each one
		// queued behind it reads what it wrote and reads on from there.
		if unlock, err := s.lockSummaryBuild(); err == nil {
			defer unlock()
			var stored spendSummary
			if readBoundedSummary(s.summaryPath(), &stored) == nil && stored.Version == spendSummaryVersion && !since.Before(stored.Horizon) &&
				(stored.Bytes == 0 || streamProgress{Bytes: stored.Bytes, Head: stored.Head, Tail: stored.Tail}.holds(file)) {
				summary, kept.written, held = stored, stored.Bytes, true
			}
		}
	}
	if !held {
		summary = spendSummary{Version: spendSummaryVersion, Horizon: horizon}
		kept.written = -1
	} else if summary.Horizon.Before(horizon.AddDate(0, 0, -spendSummarySlack)) {
		summary.moveHorizon(horizon)
		kept.written = -1
	}

	reading := keptLog{bytes: summary.Bytes, lines: summary.Lines}
	var tail *spendTail
	readErr := reading.appended(file, maxEncodedSpendBytes, func(text []byte, number int, overlong, complete bool) bool {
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
			costs := SessionCosts{reported: summary.Sessions}
			summary.add(correctSpend(&costs, line))
			summary.Sessions = costs.reported
		case complete && unreadable != nil:
			summary.Unreadable = append(summary.Unreadable, *unreadable)
		case decoded:
			// Corrected against the sessions as they stand, leaving them as
			// they stood, since it is read again.
			costs := SessionCosts{reported: maps(summary.Sessions)}
			tail = &spendTail{line: correctSpend(&costs, line)}
		case unreadable != nil:
			tail = &spendTail{unreadable: unreadable}
		}
		return true
	})
	if readErr != nil {
		// What was read on may have changed the kept summary's maps, so this
		// process starts again from the copy on disk.
		delete(keptSummaries.logs, path)
		return spendSummary{}, nil, fmt.Errorf("read spend log: %w", readErr)
	}
	summary.Bytes, summary.Lines = reading.bytes, reading.lines
	if head, tailDigest, err := progressDigests(file, summary.Bytes); err == nil {
		summary.Head, summary.Tail = head, tailDigest
	}
	kept.summary = summary
	keptSummaries.logs[path] = kept
	if kept.written < 0 || summary.Bytes-kept.written >= spendSummaryRewrite {
		if replaceIndexFile(filepath.Dir(s.summaryPath()), s.summaryPath(), "spend log summary", summary, maxEncodedSpendSummaryBytes, false) == nil {
			kept.written = summary.Bytes
		}
	}
	return summary, tail, nil
}

// lockSummaryBuild serializes building the summary from the whole log across
// processes.
func (s *SpendStore) lockSummaryBuild() (func(), error) {
	return lockBuilding(s.summaryPath(), "the spend log summary")
}

// lockBuilding takes the lock beside a kept summary at path, held while one
// process builds it from everything it is made from, so that the processes
// that find none at the same moment, as every part of the product does on the
// first reading after a new build, build it once between them. The lock is
// dropped by the operating system if its holder dies.
func lockBuilding(path, label string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create the directory for %s: %w", label, err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the lock of %s: %w", label, err)
	}
	// A holder that has hung without dying would otherwise hold every reader
	// behind it, so the wait is bounded: a reader that waited this long builds
	// what it needs itself, as it would with no lock at all.
	waiting, stop := context.WithTimeout(context.Background(), buildLockWait)
	defer stop()
	if err := lockStateFile(waiting, lock); err != nil {
		lock.Close()
		return nil, fmt.Errorf("lock %s: %w", label, err)
	}
	return func() { _ = releaseStateFile(lock) }, nil
}

// buildLockWait is the longest a reader waits for another process building a
// kept summary: past the time a build takes on a large product, which is under
// twenty seconds on one of twenty thousand runs, and short enough that a
// holder that hung costs a reader less than building it itself would twice.
var buildLockWait = 45 * time.Second

// spendTail is a last line with no newline yet: the spend it records, or why
// it could not be read.
type spendTail struct {
	line       Spend
	unreadable *UnreadableSpend
}

// summaryHorizon is the horizon a summary made now for an answer from since
// has: spendSummaryDays back at the start of that local day, or since where
// that is earlier.
func summaryHorizon(now, since time.Time) time.Time {
	local := now.Local()
	horizon := time.Date(local.Year(), local.Month(), local.Day()-spendSummaryDays, 0, 0, 0, 0, time.Local)
	if since.Before(horizon) {
		return since
	}
	return horizon
}

// holds reports a line the summary keeps: one recorded from its horizon on, or
// one charged to a branch review call, which a named epic's cost reads
// whenever it was recorded.
func (m *spendSummary) holds(line Spend) bool {
	return !line.At.Before(m.Horizon) || line.BranchReviewID != ""
}

// add folds one corrected line onto the summary, exactly as foldRevisions
// folds it among every line before it.
func (m *spendSummary) add(line Spend) {
	if m.Oldest.IsZero() || line.At.Before(m.Oldest) {
		m.Oldest = line.At
	}
	if line.Revision() {
		at, found := m.Latest[line.Revises]
		switch {
		case !found:
			if m.holds(line) {
				m.Held = append(m.Held, heldSpend{Line: line})
			}
		case at >= 0:
			original := &m.Held[at]
			original.Earlier = append(original.Earlier, original.Line.Figure())
			figure := *line.Cost
			original.Line.Cost = &figure
		}
		return
	}
	at := -1
	if m.holds(line) {
		at = len(m.Held)
		m.Held = append(m.Held, heldSpend{Line: line})
	}
	if id := strings.TrimSpace(line.InvocationID); id != "" {
		if m.Latest == nil {
			m.Latest = map[string]int{}
		}
		m.Latest[id] = at
	}
}

// moveHorizon drops the held lines recorded before horizon that are charged to
// no branch review call.
func (m *spendSummary) moveHorizon(horizon time.Time) {
	m.Horizon = horizon
	moved := make([]int, len(m.Held))
	kept := m.Held[:0:0]
	for index, held := range m.Held {
		moved[index] = -1
		if m.holds(held.Line) {
			moved[index] = len(kept)
			kept = append(kept, held)
		}
	}
	m.Held = kept
	for id, at := range m.Latest {
		if at >= 0 {
			m.Latest[id] = moved[at]
		}
	}
}

// answer is Read's answer of the lines the summary holds, with a last line
// with no newline yet folded on, sharing nothing the summary changes later.
func (m spendSummary) answer(tail *spendTail) SpendLog {
	lines := make([]Spend, len(m.Held))
	for index, held := range m.Held {
		lines[index] = held.Line
		lines[index].Earlier = slices.Clip(held.Earlier)
	}
	unreadable := slices.Clone(m.Unreadable)
	if tail != nil && tail.unreadable != nil {
		unreadable = append(unreadable, *tail.unreadable)
	}
	if tail != nil && tail.unreadable == nil {
		line := tail.line
		at, found := -1, false
		if line.Revision() {
			at, found = m.Latest[line.Revises]
		}
		switch {
		case line.Revision() && found && at >= 0:
			original := &lines[at]
			original.Earlier = append(slices.Clip(original.Earlier), original.Figure())
			figure := *line.Cost
			original.Cost = &figure
		case line.Revision() && found:
		case m.holds(line):
			lines = append(lines, line)
		}
	}
	return SpendLog{Lines: lines, Unreadable: unreadable}
}

func maps(sessions map[string]float64) map[string]float64 {
	copied := make(map[string]float64, len(sessions))
	for session, reported := range sessions {
		copied[session] = reported
	}
	return copied
}

// readBoundedSummary decodes the summary, refusing one past its bound.
func readBoundedSummary(path string, into *spendSummary) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() > maxEncodedSpendSummaryBytes {
		return fmt.Errorf("%s is %d bytes, limit is %d", path, info.Size(), maxEncodedSpendSummaryBytes)
	}
	encoded, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, into)
}

// seedBranchReviews starts kept, which has read nothing yet, from the summary
// this process holds or the copy on disk, where it was made from file as it
// begins now: the lines charged to a branch review call, which the summary
// holds whenever they were recorded, and what reading on needs. It reports
// whether it did; where it did not, kept reads the log from its start.
func (s *SpendStore) seedBranchReviews(kept *KeptSpendLog, file *os.File, info os.FileInfo) bool {
	// The summary this process holds is read on into by every ReadSince, so
	// it is copied from while the lock is held, and what kept is given is a
	// copy sharing nothing a later reading changes.
	keptSummaries.mu.Lock()
	defer keptSummaries.mu.Unlock()
	var summary spendSummary
	if memo := keptSummaries.logs[s.Path()]; memo != nil {
		summary = memo.summary
	}
	if summary.Version != spendSummaryVersion {
		summary = spendSummary{}
		if readBoundedSummary(s.summaryPath(), &summary) != nil || summary.Version != spendSummaryVersion {
			return false
		}
	}
	if summary.Bytes == 0 || !(streamProgress{Bytes: summary.Bytes, Head: summary.Head, Tail: summary.Tail}).holds(file) {
		return false
	}
	moved := make([]int, len(summary.Held))
	var lines []Spend
	for index, held := range summary.Held {
		moved[index] = -1
		if held.Line.BranchReviewID == "" {
			continue
		}
		moved[index] = len(lines)
		line := held.Line
		line.Earlier = slices.Clip(held.Earlier)
		lines = append(lines, line)
	}
	latest := make(map[string]int, len(summary.Latest))
	for id, at := range summary.Latest {
		latest[id] = -1
		if at >= 0 {
			latest[id] = moved[at]
		}
	}
	kept.kept = keptLog{file: info, bytes: summary.Bytes, lines: summary.Lines, decoded: kept.kept.decoded}
	kept.lines, kept.latest = lines, latest
	kept.costs = SessionCosts{reported: maps(summary.Sessions)}
	kept.unreadable = slices.Clone(summary.Unreadable)
	return true
}
