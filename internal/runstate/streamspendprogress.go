package runstate

// Where pricing a stream still going got to in its log, kept so the next
// report reads only what was appended since.
//
// What is kept for a finished stream (streamspendindex.go) is never used for
// one still going, so a conversation a role is still in was read whole by
// every spend report: the management conversations' logs run to hundreds of
// megabytes each, and reading them was a third of what `yoyo status` spent.
// An event log is only ever appended to, so where a pass over it stopped at
// the end of a line it can be taken up again from there by the next pass, and
// read on to the end, with the same answer a pass from the start would give.
//
// What is kept is the pass itself as it stood after the last line it read
// that ended in a newline: what it had counted, the priced calls it had read,
// what pricing the next terminal needs, and how many lines of cost evidence
// could not be read and why the first could not (streamScanner), so a log
// whose total is a floor is still said to be one. A last line with no newline
// may be a write still under way, so it is read for the report that finds it
// and read again by the next one.
//
// It is taken up only where the log still begins with the bytes it was made
// from and has not been cut back: the length it reached, and the first and
// last few kilobytes before that point, are checked against the log as it
// stands. A log that fails the check, or progress that is missing or will not
// read, is the log read from its start, and nothing is lost.
//
// Only conversations and side conversations are kept this way: they are the
// streams that stay open for days and grow large, there are few of them, and
// so what is kept stays bounded. A run's or a branch review's log is a few
// megabytes at most and is read whole while it is going, as before.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/cost/costevent"
)

const (
	// streamProgressVersion is 2 from when a terminal writing model_usage as a
	// list is read rather than counted as unreadable: a pass kept before then
	// holds none of those calls, so it is not taken up (streamSpendIndexVersion).
	streamProgressVersion   = 2
	streamProgressDirectory = "progress"
	// streamProgressCheckBytes is how much of the log, at its start and just
	// before where a pass stopped, is checked before the pass is taken up.
	streamProgressCheckBytes = 4 << 10
	// streamProgressFrom is the shortest log whose progress is worth keeping:
	// a shorter one is read whole in less time than its progress takes to
	// write.
	streamProgressFrom = 1 << 20
)

// streamProgress is one stream's kept pass.
type streamProgress struct {
	Version int `json:"version"`
	// Bytes is how far into the log the pass read, every line of it ended by
	// a newline, and Head and Tail the digests of the first and last
	// streamProgressCheckBytes of those bytes.
	Bytes int64  `json:"bytes"`
	Head  string `json:"head"`
	Tail  string `json:"tail"`

	Events      int          `json:"events"`
	First       time.Time    `json:"first,omitzero"`
	Reviewed    bool         `json:"reviewed,omitempty"`
	Invocations []Invocation `json:"invocations"`
	// Sessions is each session's last reported figure, which the session's
	// next terminal is priced against (SessionCosts).
	Sessions  map[string]float64 `json:"sessions,omitempty"`
	Reviewing bool               `json:"reviewing,omitempty"`
	Session   string             `json:"session,omitempty"`
	// Unreadable is how many lines of cost evidence could not be read, and
	// Problem why the first could not (costevent.Reader).
	Unreadable int    `json:"unreadable,omitempty"`
	Problem    string `json:"problem,omitempty"`
}

// progressKept reports a kind of stream whose pass is kept between reports.
func progressKept(kind StreamKind) bool {
	return kind == StreamConversation || kind == StreamSide
}

func (s *StreamStore) progressPath(kind StreamKind, id string) string {
	return filepath.Join(s.streamSpendRoot(), streamProgressDirectory, string(kind), id+".json")
}

// scanResuming is a priced scanStreamLog that takes up the pass kept for the
// stream where it can, and keeps the pass it ends on where that read further.
// Failing to keep it costs the next report a longer read, not this one its
// answer.
func (s *StreamStore) scanResuming(entry streamEntry) (streamScan, error) {
	path := s.progressPath(entry.kind, entry.id)
	var kept streamProgress
	if readBoundedJSON(path, &kept) != nil || kept.Version != streamProgressVersion {
		kept = streamProgress{}
	}
	scanned, reached, err := scanStreamLogFrom(entry.path, entry.kind, kept)
	if err != nil {
		return streamScan{}, err
	}
	if reached != nil && reached.Bytes > kept.Bytes && reached.Bytes >= streamProgressFrom {
		_ = replaceIndexFile(filepath.Dir(path), path, "stream spend progress", reached, maxEncodedStreamSpendBytes, false)
	}
	return scanned, nil
}

// scanStreamLogFrom is scanStreamLog priced, taking up from where kept stopped
// where the log still holds what kept was made from, and otherwise from the
// start. It returns the pass as it stood after the last line ended by a
// newline, which is nil where the log could not be read back to make the
// check. Lines are split exactly as scanStreamLog splits them.
func scanStreamLogFrom(path string, kind StreamKind, kept streamProgress) (streamScan, *streamProgress, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return streamScan{}, nil, nil
	}
	if err != nil {
		return streamScan{}, nil, fmt.Errorf("open event log: %w", err)
	}
	defer file.Close()

	reading := streamScanner{kind: kind, priced: true}
	offset := int64(0)
	if kept.Bytes > 0 && kept.holds(file) {
		if _, err := file.Seek(kept.Bytes, io.SeekStart); err != nil {
			return streamScan{}, nil, fmt.Errorf("read event log: %w", err)
		}
		reading.takeUp(kept)
		offset = kept.Bytes
	}

	// ended says whether the line the scanner last returned ended in a
	// newline, and advanced how many bytes of the log it took.
	var advanced int
	ended := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), maxEncodedEventBytes)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		advance, token, err := bufio.ScanLines(data, atEOF)
		if advance > 0 {
			advanced, ended = advance, data[advance-1] == '\n'
		}
		return advance, token, err
	})
	var reached *streamProgress
	for scanner.Scan() {
		if !ended {
			// A last line with no newline is read for this answer and kept
			// out of the pass the next report takes up.
			reached = reading.progress(file, offset)
		}
		reading.read(scanner.Bytes())
		if ended {
			offset += int64(advanced)
		}
	}
	if err := scanner.Err(); err != nil {
		return streamScan{}, nil, fmt.Errorf("read event log: %w", err)
	}
	if reached == nil {
		reached = reading.progress(file, offset)
	}
	return reading.done(), reached, nil
}

// takeUp starts the pass where kept stopped.
func (r *streamScanner) takeUp(kept streamProgress) {
	r.scanned = streamScan{
		events:      kept.Events,
		first:       kept.First,
		reviewed:    kept.Reviewed,
		invocations: append([]Invocation(nil), kept.Invocations...),
	}
	r.costs = SessionCosts{}
	for session, reported := range kept.Sessions {
		if r.costs.reported == nil {
			r.costs.reported = make(map[string]float64, len(kept.Sessions))
		}
		r.costs.reported[session] = reported
	}
	r.reviewing, r.session = kept.Reviewing, kept.Session
	r.evidence = costevent.ResumeReader(kept.Unreadable, kept.Problem)
}

// progress is the pass as it stands, having read the first offset bytes of
// file, copied so the lines read after it change none of it. It is nil where
// the log could not be read back to make the check.
func (r *streamScanner) progress(file *os.File, offset int64) *streamProgress {
	head, tail, err := progressDigests(file, offset)
	if err != nil {
		return nil
	}
	reached := &streamProgress{
		Version:     streamProgressVersion,
		Bytes:       offset,
		Head:        head,
		Tail:        tail,
		Events:      r.scanned.events,
		First:       r.scanned.first,
		Reviewed:    r.scanned.reviewed,
		Invocations: append([]Invocation{}, r.scanned.invocations...),
		Reviewing:   r.reviewing,
		Session:     r.session,
		Unreadable:  r.evidence.Unreadable(),
		Problem:     r.evidence.FirstProblem(),
	}
	if len(r.costs.reported) > 0 {
		reached.Sessions = make(map[string]float64, len(r.costs.reported))
		for session, reported := range r.costs.reported {
			reached.Sessions[session] = reported
		}
	}
	return reached
}

// holds reports a log that still begins with the bytes kept was made from.
func (k streamProgress) holds(file *os.File) bool {
	info, err := file.Stat()
	if err != nil || info.Size() < k.Bytes {
		return false
	}
	head, tail, err := progressDigests(file, k.Bytes)
	return err == nil && head == k.Head && tail == k.Tail
}

// progressDigests are the digests of the first and the last
// streamProgressCheckBytes of the first offset bytes of file.
func progressDigests(file *os.File, offset int64) (string, string, error) {
	digest := func(from int64) (string, error) {
		size := min(int64(streamProgressCheckBytes), offset-from)
		buffer := make([]byte, size)
		if _, err := file.ReadAt(buffer, from); err != nil && !(errors.Is(err, io.EOF) && size == 0) {
			return "", err
		}
		sum := sha256.Sum256(buffer)
		return hex.EncodeToString(sum[:]), nil
	}
	head, err := digest(0)
	if err != nil {
		return "", "", err
	}
	tail, err := digest(max(0, offset-streamProgressCheckBytes))
	if err != nil {
		return "", "", err
	}
	return head, tail, nil
}
