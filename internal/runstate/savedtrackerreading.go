package runstate

// The shared tracker reading, read cheaply: once per process for each version
// of the document, and from a binary copy beside it rather than from its JSON.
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
//   - Beside the document, a binary copy of what it holds, written by the
//     writer of the document and stamped with the file it was made from. A
//     process that has decoded nothing takes the copy where its stamp is the
//     document's, which costs about a tenth of decoding the JSON.
//
// The copy is written only once it has been decoded again and found to give
// exactly the JSON the document holds, so a reader taking it is handed what
// it would have decoded from the document. A copy whose stamp is not the
// document's, as after a writer of an older build replaced the document, or
// that will not read, is passed over and the document is decoded as before.
// It is a saved reading and nothing else: nothing waits on it, and deleting
// it costs the next reader the longer decode.

import (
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
)

const (
	trackerReadingCopyVersion = 1
	trackerReadingCopyName    = "tracker-reading.copy"
)

// trackerReadingCopy is the binary copy of the document as it was kept
// (compactTrackerReading), with the stamp of the document it was made from.
// Empty names every empty list or map the reading holds that is not absent,
// which the binary encoding cannot tell apart and the JSON can.
type trackerReadingCopy struct {
	Version int
	// Shape is a digest of the reading's Go type (typeShape), so a copy written
	// by a build whose reading has other fields is never read by this one.
	Shape   string
	Stamp   savedStamp
	Empty   [][]int
	Reading TrackerReading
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
// trackerReadingCopiesRead the ones taken from the binary copy, so a test can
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

// cloneTrackerReading copies the reading's lists, so a caller that sorts or
// trims what it was handed changes nothing another caller is handed.
func cloneTrackerReading(reading TrackerReading) TrackerReading {
	reading.Every, reading.Ready, reading.Closed = slices.Clone(reading.Every), slices.Clone(reading.Ready), slices.Clone(reading.Closed)
	reading.ReadyIDs = slices.Clone(reading.ReadyIDs)
	return reading
}

// readCopy is the reading the binary copy holds, where it was made from the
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
	encoded, err := io.ReadAll(io.LimitReader(file, maxTrackerReadingBytes+1))
	if err != nil || len(encoded) > maxTrackerReadingBytes {
		return TrackerReading{}, false
	}
	var saved trackerReadingCopy
	if err := gob.NewDecoder(bytes.NewReader(encoded)).Decode(&saved); err != nil {
		return TrackerReading{}, false
	}
	if saved.Version != trackerReadingCopyVersion || saved.Shape != trackerReadingShape() || saved.Stamp != want {
		return TrackerReading{}, false
	}
	if !restoreEmpty(&saved.Reading, saved.Empty) {
		return TrackerReading{}, false
	}
	return saved.Reading, true
}

// writeCopy keeps the binary copy of kept, the reading as the document at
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
	saved := trackerReadingCopy{Version: trackerReadingCopyVersion, Shape: trackerReadingShape(), Stamp: identity, Empty: emptyPaths(reflect.ValueOf(kept), nil, nil), Reading: kept}
	var buffer bytes.Buffer
	if err := gob.NewEncoder(&buffer).Encode(saved); err != nil {
		return TrackerReading{}, fmt.Errorf("encode the copy of the shared tracker reading: %w", err)
	}
	var back trackerReadingCopy
	if err := gob.NewDecoder(bytes.NewReader(buffer.Bytes())).Decode(&back); err != nil || !restoreEmpty(&back.Reading, back.Empty) {
		return TrackerReading{}, errors.New("the copy of the shared tracker reading does not read back")
	}
	again, err := json.Marshal(back.Reading)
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
	if _, err := temporary.Write(buffer.Bytes()); err != nil {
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
