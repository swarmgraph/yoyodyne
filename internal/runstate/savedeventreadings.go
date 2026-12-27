package runstate

// A conversation log's reading of some event types, kept on disk as well as in
// memory, so a process that has never read the log reads only what was
// appended since some process last kept it.
//
// The kept readings in eventsoftype.go live only as long as the process that
// made them, and `yoyo status` is a new process every time it is called. The
// epic lines ask every conversation's log for the documents and the questions
// put to the operator, a few megabytes among the gigabyte the logs hold on a
// busy product, so every call read the whole gigabyte to find them: six of the
// twenty-six seconds of processor time one status call spent on this
// repository's own factory, and most of its system time. A log is only ever
// appended to, so the reading as it stood at the end of a whole line is kept
// beside the product's other kept summaries and taken up by the next process
// exactly as the reading in memory is taken up by the next call in the same
// process.
//
// What is kept is each event found, encoded as an event line is, and the lines
// that named a wanted type and would not decode; the events are decoded and
// checked again when the reading is taken up. It is taken up only where the log still begins
// with the bytes it was read from (streamProgress.holds), and is otherwise
// ignored and replaced: a missing, unreadable or stale file costs a longer read
// and never a different answer.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

const (
	savedEventReadingVersion = 1
	// savedEventReadingRewrite is how many more bytes of the log must have been
	// read before the kept file is written again.
	savedEventReadingRewrite = 1 << 20
	// maxSavedEventReadingBytes bounds a kept file; past it the reading is not
	// kept on disk and the next process reads the log from its start.
	maxSavedEventReadingBytes = 64 << 20
)

// savedEventReading is one log's reading as it stood after its last whole line.
type savedEventReading struct {
	Version  int      `json:"version"`
	StreamID string   `json:"stream_id"`
	Types    []string `json:"types"`
	Bytes    int64    `json:"bytes"`
	Line     int      `json:"line"`
	Position int      `json:"position"`
	Head     string   `json:"head"`
	Tail     string   `json:"tail"`
	// Events is the line of each event found, in the log's order.
	Events  []json.RawMessage `json:"events,omitempty"`
	Skipped []SkippedLine     `json:"skipped,omitempty"`
	// OpenAsked and OpenReply are the turn a reading of turns had not yet seen
	// end (turnsasked.go): whether it held a message the reading keeps, and
	// the latest reply in it.
	OpenAsked bool            `json:"open_asked,omitempty"`
	OpenReply json.RawMessage `json:"open_reply,omitempty"`
}

// savedReadingPath is where the reading of the log at path for the types named
// by key is kept under directory: the log's name and a digest of the types, so
// two readers asking for different types keep two files.
func savedReadingPath(directory, path, key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(directory, filepath.Base(path)+"."+hex.EncodeToString(sum[:8])+".json")
}

// takeUpSaved starts an empty reading from what is kept on disk for it, where
// that was read from the file as it begins now. It reports whether it did.
// identity is the event types the reading asked for, sorted, or the name of a
// reading of turns.
func (r *keptEventReading) takeUpSaved(saved string, file *os.File, streamID string, identity []string) bool {
	var kept savedEventReading
	if readBoundedJSON(saved, &kept) != nil || kept.Version != savedEventReadingVersion || kept.StreamID != streamID ||
		strings.Join(kept.Types, "\x00") != strings.Join(identity, "\x00") || kept.Bytes <= 0 ||
		!(streamProgress{Bytes: kept.Bytes, Head: kept.Head, Tail: kept.Tail}).holds(file) {
		return false
	}
	events := make([]execution.Event, 0, len(kept.Events))
	var lineBytes int64
	for _, line := range kept.Events {
		event, err := execution.DecodeEvent(line)
		if err != nil || event.RunID != streamID {
			return false
		}
		events = append(events, event)
		lineBytes += int64(len(line))
	}
	open := openTurn{Asked: kept.OpenAsked}
	if len(kept.OpenReply) > 0 {
		reply, err := execution.DecodeEvent(kept.OpenReply)
		if err != nil || reply.RunID != streamID {
			return false
		}
		open.Reply, open.ReplyBytes = &reply, int64(len(kept.OpenReply))
	}
	r.at = logCursor{offset: kept.Bytes, line: kept.Line, position: kept.Position}
	r.events, r.skipped, r.lineBytes, r.saved, r.open = events, kept.Skipped, lineBytes, kept.Bytes, open
	return true
}

// save keeps the reading on disk where it has read far enough past what was
// kept before to be worth the write. Failing to keep it costs the next process
// a longer read, not this one its answer.
func (r *keptEventReading) save(saved string, file *os.File, streamID string, identity []string) {
	if r.at.offset < streamProgressFrom || (r.saved > 0 && r.at.offset-r.saved < savedEventReadingRewrite) {
		return
	}
	head, tail, err := progressDigests(file, r.at.offset)
	if err != nil {
		return
	}
	kept := savedEventReading{
		Version: savedEventReadingVersion, StreamID: streamID, Types: identity,
		Bytes: r.at.offset, Line: r.at.line, Position: r.at.position, Head: head, Tail: tail,
		Skipped: r.skipped, OpenAsked: r.open.Asked,
	}
	if r.open.Reply != nil {
		line, err := json.Marshal(*r.open.Reply)
		if err != nil {
			return
		}
		kept.OpenReply = line
	}
	for _, event := range r.events {
		line, err := json.Marshal(event)
		if err != nil {
			return
		}
		kept.Events = append(kept.Events, json.RawMessage(line))
	}
	if replaceIndexFile(filepath.Dir(saved), saved, "kept conversation log reading", kept, maxSavedEventReadingBytes, false) == nil {
		r.saved = r.at.offset
	}
}

func sortedTypeNames(types []execution.EventType) []string {
	names := make([]string, len(types))
	for at, eventType := range types {
		names[at] = string(eventType)
	}
	slices.Sort(names)
	return names
}
