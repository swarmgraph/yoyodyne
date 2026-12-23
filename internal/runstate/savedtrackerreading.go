package runstate

// The shared tracker reading, read cheaply: once per process for each version
// of the document, and from a smaller summary beside it rather than from its
// JSON.
//
// Every status reading decodes the shared reading (trackerreading.go), and one
// `yoyo status` call asked for it twice: the picture of where the harness
// stands, and the weekly figures' count of closed items. On this repository's
// own factory the document is about 60 MB, nine tenths of it closed items
// carried forward unchanged from one reading to the next, and decoding its
// JSON took about 1.9 processor seconds a call. So two things are kept:
//
//   - In the process, the reading last decoded or written for each document,
//     with the stamp of the file it came from (FileStamp). A reader that finds
//     the file unchanged takes it and decodes nothing.
//   - Beside the document, a summary of what it holds, stamped with the file
//     it was made from. A process that has decoded nothing takes the summary
//     where its stamp is the document's.
//
// The summary leaves out no field of any item; it saves decoding, not content
// (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md, rules 10
// and 11). Every item's short fields are decoded on every read. A closed
// item's long text — its description, design, acceptance criteria and notes,
// 47 of the 52 MB of text on this factory — is kept as one block of bytes
// after them and decoded only for the items a reader asks for, through
// beads.WorkItem.WithText. An unfinished item's long text is decoded on every
// read with its short fields: the backlog order, the raised items, the
// problems and the epic steps read the text of unfinished items on every
// status reading, and that text is a tenth of the whole.
//
// The summary is written only once it has been read back and found to give
// exactly the JSON the document holds, so a reader taking it is handed what it
// would have decoded from the document. It is written under the document's
// lock, by the writer of the document or by the first reader that finds it
// missing, cut short, in a format this build does not read, or stamped for
// another file, as after a writer of an older build replaced the document; a
// summary like that is never trusted, and that reader decodes the document as
// before. It is a saved reading and nothing else: nothing waits on it, and
// deleting it costs the next reader the longer decode.

import (
	"bufio"
	"bytes"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

const (
	// trackerReadingCopyVersion is 2 from when closed items' long text is kept
	// undecoded in Text; a summary of version 1 is passed over and rebuilt.
	trackerReadingCopyVersion = 2
	trackerReadingCopyName    = "tracker-reading.copy"
)

// trackerReadingCopy is the summary of the document as it was kept
// (compactTrackerReading), with the stamp of the document it was made from.
// Empty names every empty list or map the reading holds that is not absent,
// which the binary encoding cannot tell apart and the JSON can. Reading is the
// document with the long text of each item Held names left out, and Text is
// that text, one block every Held entry points into. The file holds this,
// encoded, followed by the TextBytes bytes of the block as they are, so that
// reading the block is one read and decodes nothing.
type trackerReadingCopy struct {
	Version int
	// Shape is a digest of the reading's Go type (typeShape), so a copy written
	// by a build whose reading has other fields is never read by this one.
	Shape     string
	Stamp     savedStamp
	Empty     [][]int
	Reading   TrackerReading
	Held      []heldPlace
	TextBytes int
}

// encodeSummary is the summary's file: saved, then text.
func encodeSummary(saved trackerReadingCopy, text []byte) ([]byte, error) {
	saved.TextBytes = len(text)
	var buffer bytes.Buffer
	if err := gob.NewEncoder(&buffer).Encode(saved); err != nil {
		return nil, err
	}
	buffer.Write(text)
	return buffer.Bytes(), nil
}

// decodeSummary reads a summary's file back, refusing one cut short or
// carrying anything after its text.
func decodeSummary(from io.Reader) (trackerReadingCopy, []byte, error) {
	reader := bufio.NewReaderSize(from, 1<<20)
	var saved trackerReadingCopy
	if err := gob.NewDecoder(reader).Decode(&saved); err != nil {
		return trackerReadingCopy{}, nil, err
	}
	if saved.TextBytes < 0 || saved.TextBytes > maxTrackerReadingBytes {
		return trackerReadingCopy{}, nil, errors.New("the summary says its text is larger than the document may be")
	}
	text := make([]byte, saved.TextBytes)
	if _, err := io.ReadFull(reader, text); err != nil {
		return trackerReadingCopy{}, nil, err
	}
	if _, err := reader.ReadByte(); err != io.EOF {
		return trackerReadingCopy{}, nil, errors.New("the summary carries more than its text")
	}
	return saved, text, nil
}

// heldPlace is one item whose long text the summary holds in its Text: the
// list it is in (heldEvery, heldReady or heldClosed), its place in that list,
// and where each of its five long fields starts and ends in Text, in the order
// of beads.LongText.
type heldPlace struct {
	List  int
	At    int
	Spans [heldFields][2]int
}

const (
	heldEvery = iota
	heldReady
	heldClosed
)

const heldFields = 5

// heldItemText is one item's long text as the summary holds it.
type heldItemText struct {
	text  []byte
	spans [heldFields][2]int
}

// heldTextsDecoded counts the items whose held text a reader asked for, so a
// test can say which a reading decoded.
var heldTextsDecoded atomic.Int64

// LongText decodes the item's text. Notes are derived from the framed notes
// where the document left them out, as expandTrackerReading derives them for
// an item decoded from the JSON.
func (h heldItemText) LongText() beads.LongText {
	heldTextsDecoded.Add(1)
	return h.decode()
}

// decode is LongText without the count, for this package's own reading of
// every item's text when it writes the document and its summary.
func (h heldItemText) decode() beads.LongText {
	part := func(field int) string { return string(h.text[h.spans[field][0]:h.spans[field][1]]) }
	text := beads.LongText{Description: part(0), Design: part(1), AcceptanceCriteria: part(2), Notes: part(3), FramedNotes: part(4)}
	if text.FramedNotes != "" && text.Notes == "" {
		text.Notes = beads.PlainNotes(text.FramedNotes)
	}
	return text
}

// withText is item.WithText, uncounted where the text is this package's own
// held text.
func withText(item beads.WorkItem) beads.WorkItem {
	held, ok := item.Held.(heldItemText)
	if !ok {
		return item.WithText()
	}
	text := held.decode()
	item.Description, item.Design, item.AcceptanceCriteria = text.Description, text.Design, text.AcceptanceCriteria
	item.Notes, item.FramedNotes, item.Held = text.Notes, text.FramedNotes, nil
	return item
}

// holdsText reports whether the summary holds an item's long text undecoded:
// a closed item's. See the head of this file for why unfinished items' text
// is not held.
func holdsText(item beads.WorkItem) bool { return item.Status == trackerItemClosed }

const trackerItemClosed = "closed"

// summarized is kept, the reading as the document holds it, with the long
// text of every item holdsText names moved out into one block and where each
// such item's text is in it.
func summarized(kept TrackerReading) (TrackerReading, []heldPlace, []byte) {
	var held []heldPlace
	var text []byte
	hold := func(list int, items []beads.WorkItem) []beads.WorkItem {
		if items == nil {
			return nil
		}
		short := make([]beads.WorkItem, len(items))
		for at, item := range items {
			item = withText(item)
			if holdsText(item) {
				place := heldPlace{List: list, At: at}
				for field, value := range []string{item.Description, item.Design, item.AcceptanceCriteria, item.Notes, item.FramedNotes} {
					place.Spans[field] = [2]int{len(text), len(text) + len(value)}
					text = append(text, value...)
				}
				held = append(held, place)
				item.Description, item.Design, item.AcceptanceCriteria, item.Notes, item.FramedNotes = "", "", "", "", ""
			}
			short[at] = item
		}
		return short
	}
	kept.Every, kept.Ready, kept.Closed = hold(heldEvery, kept.Every), hold(heldReady, kept.Ready), hold(heldClosed, kept.Closed)
	return kept, held, text
}

// attachHeld gives every item held names its text in text, reporting false
// where an entry names no item or text the summary lacks.
func attachHeld(reading *TrackerReading, held []heldPlace, text []byte) bool {
	for _, place := range held {
		var items []beads.WorkItem
		switch place.List {
		case heldEvery:
			items = reading.Every
		case heldReady:
			items = reading.Ready
		case heldClosed:
			items = reading.Closed
		default:
			return false
		}
		if place.At < 0 || place.At >= len(items) || items[place.At].Held != nil {
			return false
		}
		for _, span := range place.Spans {
			if span[0] < 0 || span[0] > span[1] || span[1] > len(text) {
				return false
			}
		}
		items[place.At].Held = heldItemText{text: text, spans: place.Spans}
	}
	return true
}

// keptTrackerReadings is what this process last decoded or wrote of each
// shared reading, by the document's path.
var keptTrackerReadings = struct {
	mu   sync.Mutex
	kept map[string]keptTrackerReading
}{kept: map[string]keptTrackerReading{}}

type keptTrackerReading struct {
	stamp   FileStamp
	reading TrackerReading
}

// trackerReadingDecodes counts the documents decoded from their JSON, and
// trackerReadingCopiesRead the ones taken from the summary, so a test can
// say which a reading cost.
var trackerReadingDecodes, trackerReadingCopiesRead atomic.Int64

var trackerReadingShape = sync.OnceValue(func() string { return typeShape(reflect.TypeFor[TrackerReading]()) })

func (s *TrackerReadingStore) copyPath() string {
	return filepath.Join(s.root, trackerReadingCopyName)
}

// keptReading is the reading this process holds for the document at stamp.
func (s *TrackerReadingStore) keptReading(stamp FileStamp) (TrackerReading, bool) {
	keptTrackerReadings.mu.Lock()
	defer keptTrackerReadings.mu.Unlock()
	kept, held := keptTrackerReadings.kept[s.Path()]
	if !held || !kept.stamp.Same(stamp) {
		return TrackerReading{}, false
	}
	return cloneTrackerReading(kept.reading), true
}

// keepReading holds reading as what the document at stamp says.
func (s *TrackerReadingStore) keepReading(stamp FileStamp, reading TrackerReading) {
	keptTrackerReadings.mu.Lock()
	defer keptTrackerReadings.mu.Unlock()
	keptTrackerReadings.kept[s.Path()] = keptTrackerReading{stamp: stamp, reading: cloneTrackerReading(reading)}
}

// forgetReading drops what this process holds of the document.
func (s *TrackerReadingStore) forgetReading() {
	keptTrackerReadings.mu.Lock()
	defer keptTrackerReadings.mu.Unlock()
	delete(keptTrackerReadings.kept, s.Path())
}

// cloneTrackerReading copies the reading's lists, so a caller that sorts or
// trims what it was handed changes nothing another caller is handed.
func cloneTrackerReading(reading TrackerReading) TrackerReading {
	reading.Every, reading.Ready, reading.Closed = slices.Clone(reading.Every), slices.Clone(reading.Ready), slices.Clone(reading.Closed)
	reading.ReadyIDs = slices.Clone(reading.ReadyIDs)
	return reading
}

// readCopy is the reading the summary holds, where it was made from the
// document at stamp, still as kept: the caller checks and expands it as it
// does a reading decoded from the document.
func (s *TrackerReadingStore) readCopy(stamp FileStamp) (TrackerReading, bool) {
	want, ok := stamp.identity()
	if !ok {
		return TrackerReading{}, false
	}
	file, err := os.Open(s.copyPath())
	if err != nil {
		return TrackerReading{}, false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || info.Size() > 2*maxTrackerReadingBytes {
		return TrackerReading{}, false
	}
	saved, text, err := decodeSummary(file)
	if err != nil {
		return TrackerReading{}, false
	}
	if saved.Version != trackerReadingCopyVersion || saved.Shape != trackerReadingShape() || saved.Stamp != want {
		return TrackerReading{}, false
	}
	if !restoreEmpty(&saved.Reading, saved.Empty) || !attachHeld(&saved.Reading, saved.Held, text) {
		return TrackerReading{}, false
	}
	return saved.Reading, true
}

// writeCopy keeps the summary of kept, the reading as the document at
// stamp holds it in encoded, where decoding the copy gives exactly that JSON
// again. A copy that cannot be made, or would not give the same JSON, is not
// kept, and the one there before is removed, so no copy can stand for a
// document it was not made from.
//
// It returns the reading the copy gives back, still as kept, which is what a
// reader taking the copy is handed.
func (s *TrackerReadingStore) writeCopy(stamp FileStamp, kept TrackerReading, encoded []byte) (TrackerReading, error) {
	_ = os.Remove(s.copyPath())
	identity, ok := stamp.identity()
	if !ok {
		return TrackerReading{}, errors.New("the shared tracker reading's file gives no stamp another process can compare")
	}
	short, held, text := summarized(kept)
	saved := trackerReadingCopy{Version: trackerReadingCopyVersion, Shape: trackerReadingShape(), Stamp: identity, Empty: emptyPaths(reflect.ValueOf(short), nil, nil), Reading: short, Held: held}
	summary, err := encodeSummary(saved, text)
	if err != nil {
		return TrackerReading{}, fmt.Errorf("encode the copy of the shared tracker reading: %w", err)
	}
	back, backText, err := decodeSummary(bytes.NewReader(summary))
	if err != nil || !restoreEmpty(&back.Reading, back.Empty) || !attachHeld(&back.Reading, back.Held, backText) {
		return TrackerReading{}, errors.New("the copy of the shared tracker reading does not read back")
	}
	// Compacted again, every held text is decoded, so this compares the whole
	// of what the summary gives back with what the document holds.
	again, err := json.Marshal(compactTrackerReading(back.Reading))
	if err != nil || !bytes.Equal(again, encoded) {
		return TrackerReading{}, errors.New("the copy of the shared tracker reading does not give the document's JSON back")
	}
	temporary, err := os.CreateTemp(s.root, ".tracker-reading-copy-*.tmp")
	if err != nil {
		return TrackerReading{}, fmt.Errorf("create temporary copy of the shared tracker reading: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return TrackerReading{}, fmt.Errorf("secure temporary copy of the shared tracker reading: %w", err)
	}
	if _, err := temporary.Write(summary); err != nil {
		temporary.Close()
		return TrackerReading{}, fmt.Errorf("write temporary copy of the shared tracker reading: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return TrackerReading{}, fmt.Errorf("close temporary copy of the shared tracker reading: %w", err)
	}
	if err := os.Rename(temporaryPath, s.copyPath()); err != nil {
		return TrackerReading{}, fmt.Errorf("replace the copy of the shared tracker reading: %w", err)
	}
	return back.Reading, nil
}

// emptyPaths names every empty list or map under value that is not absent, as
// the path of field and element positions that reaches it. Pointers are
// followed without a position of their own. A map's contents are not entered:
// the copy is checked against the document's JSON before it is kept, so an
// empty list inside one would keep no copy rather than a wrong one.
func emptyPaths(value reflect.Value, at []int, found [][]int) [][]int {
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			found = emptyPaths(value.Elem(), at, found)
		}
	case reflect.Struct:
		for index := range value.NumField() {
			if value.Type().Field(index).IsExported() {
				found = emptyPaths(value.Field(index), append(slices.Clip(at), index), found)
			}
		}
	case reflect.Slice:
		if !value.IsNil() && value.Len() == 0 {
			return append(found, slices.Clone(at))
		}
		for index := range value.Len() {
			found = emptyPaths(value.Index(index), append(slices.Clip(at), index), found)
		}
	case reflect.Array:
		for index := range value.Len() {
			found = emptyPaths(value.Index(index), append(slices.Clip(at), index), found)
		}
	case reflect.Map:
		if !value.IsNil() && value.Len() == 0 {
			return append(found, slices.Clone(at))
		}
	}
	return found
}

// restoreEmpty puts back every empty list or map emptyPaths named, reporting
// false where a path does not lead to one.
func restoreEmpty(reading *TrackerReading, paths [][]int) bool {
	for _, path := range paths {
		value := reflect.ValueOf(reading).Elem()
		for _, index := range path {
			for value.Kind() == reflect.Pointer {
				if value.IsNil() {
					return false
				}
				value = value.Elem()
			}
			switch value.Kind() {
			case reflect.Struct:
				if index >= value.NumField() {
					return false
				}
				value = value.Field(index)
			case reflect.Slice, reflect.Array:
				if index >= value.Len() {
					return false
				}
				value = value.Index(index)
			default:
				return false
			}
		}
		for value.Kind() == reflect.Pointer {
			if value.IsNil() {
				return false
			}
			value = value.Elem()
		}
		switch {
		case value.Kind() == reflect.Slice && value.Len() == 0 && value.CanSet():
			value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		case value.Kind() == reflect.Map && value.Len() == 0 && value.CanSet():
			value.Set(reflect.MakeMap(value.Type()))
		default:
			return false
		}
	}
	return true
}
