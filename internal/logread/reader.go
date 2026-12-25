package logread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

// Reader is scoped by trusted wiring, never by the role's request.
type Reader struct {
	StateRoot    string
	ProductID    domain.ProductID
	RedactValues []string
}

func (r Reader) Read(ctx context.Context, requests []Request) ([]Result, error) {
	if err := domain.ValidateIdentifier("product id", string(r.ProductID)); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(r.StateRoot) {
		return nil, errors.New("log reader needs an absolute state root")
	}
	if len(requests) < 1 || len(requests) > MaxRequestsPerReply {
		return nil, errors.New("log request count exceeds the descriptor bounds")
	}
	for _, request := range requests {
		if err := request.Validate(); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(r.StateRoot)
	if err != nil {
		return nil, errors.New("the log reader could not open the state root")
	}
	defer root.Close()
	redactor := execution.NewRedactor(r.RedactValues...)
	remaining := MaxBytesPerReply
	results := make([]Result, 0, len(requests))
	for _, request := range requests {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result := r.read(root, request, redactor, remaining)
		remaining -= result.Bytes
		results = append(results, result)
	}
	return results, nil
}

func recordPath(request Request) string {
	switch request.Record {
	case "pass":
		return "sweeps/sweeps.jsonl"
	case "watch":
		if request.Name == "output" {
			return "scheduler.log"
		}
		return "watch.jsonl"
	case "docket":
		return "docket.jsonl"
	case "usage-limit":
		return "usage-limits.jsonl"
	case "provider-outage":
		return "provider-outage.json"
	case "intervention":
		return "interventions.jsonl"
	case "run":
		return "runs/" + request.Name + ".json"
	}
	return ""
}

// openRecord pins each directory, refuses every symlink, and verifies that the
// regular file opened is the one inspected. os.Root also confines a replacement
// racing the open. The request cannot choose any component of this path.
func openRecord(root *os.Root, relative string) (*os.File, error) {
	components := strings.Split(relative, "/")
	parent := root
	for _, component := range components[:len(components)-1] {
		info, err := parent.Lstat(component)
		if err != nil || !info.IsDir() {
			if parent != root {
				parent.Close()
			}
			return nil, errors.New("record directory is missing or is a link")
		}
		child, err := parent.OpenRoot(component)
		if parent != root {
			parent.Close()
		}
		if err != nil {
			return nil, errors.New("record directory could not be opened")
		}
		opened, err := child.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			child.Close()
			return nil, errors.New("record directory changed while opening it")
		}
		parent = child
	}
	if parent != root {
		defer parent.Close()
	}
	name := components[len(components)-1]
	info, err := parent.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("named record is missing or is not a regular file")
	}
	file, err := parent.Open(name)
	if err != nil {
		return nil, errors.New("named record could not be opened")
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		file.Close()
		return nil, errors.New("named record changed while opening it")
	}
	return file, nil
}

func (r Reader) read(root *os.Root, request Request, redactor execution.Redactor, remaining int) Result {
	result := Result{Record: request.Record, Name: request.Name}
	// The product's records directory is resolved the way every store resolves
	// it, so a home in either layout is read where its records are.
	file, err := openRecord(root, home.ProductDirectoryWithin(r.StateRoot, string(r.ProductID))+"/"+recordPath(request))
	if err != nil {
		result.Problem = err.Error()
		return result
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		result.Problem = "record size could not be read"
		return result
	}
	result.Size = info.Size()
	start := int64(0)
	if request.Cursor != nil {
		start = *request.Cursor
	}
	result.NextCursor = start
	if start > info.Size() {
		result.Problem = "cursor is beyond the record"
		return result
	}
	single := request.Record == "run" || request.Record == "provider-outage"
	if start != 0 && start != info.Size() {
		if single {
			result.Problem = "cursor must be zero or the end of a single JSON record"
			return result
		}
		var previous [1]byte
		if _, err := file.ReadAt(previous[:], start-1); err != nil || previous[0] != '\n' {
			result.Problem = "cursor is not at a record boundary"
			if end, found := entryEnd(file, start); found && end < info.Size() {
				result.Problem += fmt.Sprintf("; the next record starts at byte %d", end)
			}
			return result
		}
	}
	windowed := !request.Since.IsZero()
	if windowed && start == 0 && !single && info.Size() > MaxScanBytes {
		// A window read with nowhere to carry on from finds its own start, so a
		// window near the end of a record many reads long is reached in one read.
		start = windowStart(file, info.Size(), request.Since.Add(-lateEntryAllowance))
		result.NextCursor = start
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		result.Problem = "record cursor could not be read"
		return result
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxScanBytes+1))
	if err != nil {
		result.Problem = "named record could not be read"
		return result
	}
	scanCut := len(data) > MaxScanBytes
	// scannedToEnd is whether this read's scan reached the record's end, so
	// nothing after what it scanned can still be in its window.
	scannedToEnd := !scanCut && start+int64(len(data)) >= info.Size()
	if scanCut {
		end := MaxScanBytes
		for end > 0 && !utf8.RuneStart(data[end]) {
			end--
		}
		data = data[:end]
	}
	if single && scanCut {
		result.Truncated = true
		result.Problem = "single record exceeds the 8 MiB scan bound"
		return result
	}
	entries := [][]byte{data}
	if !single && scanCut && bytes.IndexByte(data, '\n') < 0 {
		// One entry longer than the whole scan bound: no part of it can be
		// returned, because a part is cut from the entry with its secrets
		// removed and that needs the whole entry. Rather than an empty read that
		// names the same cursor forever, it is said, summarised where it is a
		// pass, and the next read starts after it.
		return r.oversizedEntry(file, result, request, data, start, redactor)
	}
	if !single {
		// An incomplete final entry is not exposed: it may be a concurrent append
		// or a secret cut by the scan bound. The next cursor repeats it.
		last := bytes.LastIndexByte(data, '\n')
		if last != len(data)-1 {
			scanCut = true
			end := last + 1
			for end > 0 && end < len(data) && !utf8.RuneStart(data[end]) {
				end--
			}
			data = data[:end]
		}
		entries = bytes.SplitAfter(data, []byte{'\n'})
	}
	limit := min(request.MaxBytes, remaining)
	offset := start
	// stopped is set when the read ends before the end of what it scanned, and
	// nextOffset is where in the record at the next cursor the next read starts.
	stopped := false
	nextOffset := int64(0)
	// A window read goes on through what it scanned after it stops returning
	// entries, counting the window's entries it left out. windowOver is set at
	// the first entry too late to leave any later one in the window, and
	// countCut when an entry it could not read a time from ended the count.
	windowEnd := request.Until.Add(lateEntryAllowance)
	windowOver, countCut := false, false
	returned, omitted := 0, 0
	for _, entry := range entries {
		if len(entry) == 0 {
			continue
		}
		if stopped {
			if !windowed {
				break
			}
			at, err := recordTime(entry)
			if err != nil {
				countCut = true
				break
			}
			if !at.Before(windowEnd) {
				windowOver = true
				break
			}
			if !at.Before(request.Since) && at.Before(request.Until) && (request.Task == "" || passOf(entry, request.Task)) {
				omitted++
			}
			continue
		}
		atCursor := offset == start
		skip := false
		if windowed {
			at, err := recordTime(entry)
			if err != nil {
				return refuse(result, "record has no readable timestamp; use a cursor")
			}
			if !at.Before(windowEnd) && !(atCursor && request.Offset > 0) {
				windowOver = true
				break
			}
			skip = at.Before(request.Since) || !at.Before(request.Until)
		}
		if !skip && request.Task != "" {
			skip = !passOf(entry, request.Task)
		}
		if skip {
			if atCursor && request.Offset > 0 {
				return refuse(result, "the record at the cursor is outside this read, so an offset into it names nothing")
			}
			offset += int64(len(entry))
			result.NextCursor = offset
			continue
		}
		// Redact the complete entry before cutting it, so no part can expose a
		// prefix of a secret, and so every part is cut from the same text.
		content := redactor.Redact(redactFields(entry, redactor))
		partStart := int64(0)
		if atCursor && request.Offset > 0 {
			if request.Offset >= int64(len(content)) {
				return refuse(result, "offset is beyond the end of the record at the cursor")
			}
			partStart = int64(characterStart(content, int(request.Offset)))
		}
		piece := content[partStart:]
		room := limit - len(result.Content)
		if len(piece) <= room {
			result.Content += piece
			offset += int64(len(entry))
			result.NextCursor = offset
			returned++
			if partStart > 0 {
				// The last part of a record read in parts is returned alone.
				result.Part = &Part{Start: partStart}
				if request.Record == "pass" {
					result.Summary = summarizePass([]byte(content), redactor)
				}
				stopped = true
			}
			continue
		}
		stopped = true
		result.Truncated = true
		if result.Content != "" {
			// Whole records only after the first; this one starts the next read.
			omitted++
			continue
		}
		if request.Record == "pass" {
			result.Summary = summarizePass([]byte(content), redactor)
		}
		if room <= 0 {
			// The reads before this one in the same reply spent what one reply
			// may return, so nothing of this entry fits. It is said, rather than
			// handed back as an empty part, and the next read asks for it again.
			result.Problem = fmt.Sprintf("the reads before this one in the same reply returned the %d bytes one reply may, so none of this entry was returned; ask for the next read on its own", MaxBytesPerReply)
			nextOffset = partStart
			if partStart == 0 {
				// Asked again from the cursor, with no offset into the entry.
				next := request
				cursor := result.NextCursor
				next.Cursor = &cursor
				next.Offset = 0
				result.Next = &next
				result.Bytes = 0
				return result
			}
			continue
		}
		// One record longer than this read returns comes back in parts. Each
		// part ends at the start of a character, which is where the next begins.
		piece = piece[:characterStart(piece, room)]
		result.Content = piece
		nextOffset = partStart + int64(len(piece))
		result.Part = &Part{Start: partStart, Remaining: int64(len(content)) - nextOffset}
	}
	// Once the window is over, whatever the scan left unread is outside it.
	scanCut = scanCut && !windowOver
	result.Truncated = result.Truncated || scanCut
	result.Bytes = len(result.Content)
	if windowed {
		reached := windowOver || (scannedToEnd && !countCut)
		result.Omitted = omitted
		result.Note = windowNote(request, reached, stopped, returned, omitted, start, limit)
	}
	if (stopped && result.NextCursor < result.Size) || scanCut || nextOffset > 0 {
		next := request
		cursor := result.NextCursor
		next.Cursor = &cursor
		next.Offset = nextOffset
		result.Next = &next
	}
	return result
}

// lateEntryAllowance is how far out of time order an entry may sit in a
// record. A pass entry is appended when its pass ends but stamped with when it
// started, so a long pass is written after shorter ones that started later; on
// this repository's own record the furthest out of order was about seven
// hours. A window read starts looking this long before its window and stops
// looking this long after it.
const lateEntryAllowance = MaxWindow

// windowStart is a record boundary to start a window read at: the last one the
// search found whose entry is older than target, or zero. Records are appended
// in close to time order, so halving the record finds it in a few dozen small
// reads rather than a scan from the start. The search stops early, at an
// earlier and so safer start, wherever an entry has no readable time.
func windowStart(file *os.File, size int64, target time.Time) int64 {
	const closeEnough = 64 << 10
	low, high := int64(0), size
	for high-low > closeEnough {
		middle := low + (high-low)/2
		boundary, found := entryEnd(file, middle-1)
		if !found || boundary >= high {
			high = middle
			continue
		}
		end, found := entryEnd(file, boundary)
		if !found || end-boundary > MaxScanBytes {
			return low
		}
		entry := make([]byte, end-boundary)
		if _, err := file.ReadAt(entry, boundary); err != nil {
			return low
		}
		at, err := recordTime(entry)
		if err != nil {
			return low
		}
		if at.Before(target) {
			low = boundary
		} else {
			high = boundary
		}
	}
	return low
}

// windowNote says in words what a window read found, so a read that returned
// nothing says whether the window was empty or the read never reached it, and
// a read cut short says how much of the window it left out.
func windowNote(request Request, reached, stopped bool, returned, omitted int, start int64, limit int) string {
	entries := "entries"
	if request.Task != "" {
		entries = request.Task + " entries"
	}
	switch {
	case stopped && reached && omitted > 0:
		return fmt.Sprintf("%s in the window %s left out, because this read returns at most %d bytes; ask for the read in next to get the rest", count(omitted, "more "+entries), were(omitted), limit)
	case stopped && !reached:
		return fmt.Sprintf("at least %s in the window %s left out, because this read returns at most %d bytes and stopped before the end of the window; ask for the read in next to get the rest", count(omitted, "more "+entries), were(omitted), limit)
	case stopped:
		return ""
	case returned == 0 && reached:
		return fmt.Sprintf("the window held no %s", entries)
	case returned == 0:
		return fmt.Sprintf("this read went through %d bytes of the record from byte %d without reaching the end of the window, so it cannot yet say whether the window holds %s; ask for the read in next", MaxScanBytes, start, entries)
	case !reached:
		return fmt.Sprintf("this read went through %d bytes of the record without reaching the end of the window, so more %s in it may follow; ask for the read in next", MaxScanBytes, entries)
	}
	return ""
}

// count is "1 more entry" or "3 more entries", from a plural noun.
func count(n int, plural string) string {
	if n == 1 {
		return "1 " + strings.TrimSuffix(plural, "ies") + "y"
	}
	return fmt.Sprintf("%d %s", n, plural)
}

func were(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

func refuse(result Result, problem string) Result {
	result.Content = ""
	result.Bytes = 0
	result.Part = nil
	result.Problem = problem
	return result
}

// characterStart moves an index into value back to the start of the character
// it falls inside, so a part neither ends nor begins halfway through one.
func characterStart(value string, index int) int {
	if index >= len(value) {
		return len(value)
	}
	for index > 0 && !utf8.RuneStart(value[index]) {
		index--
	}
	return index
}

// passOf is whether a pass record is one of the named task's or the named
// role's. A role's passes are recorded under a task named for the role but not
// the same as it, such as development-manager-sweep for the development
// manager, so a read naming the role finds them rather than reporting a window
// that held none of its passes.
func passOf(data []byte, name string) bool {
	var record struct {
		Task string `json:"task"`
		Role string `json:"role"`
	}
	if json.Unmarshal(data, &record) != nil {
		return false
	}
	return record.Task == name || record.Role == name
}

func recordTime(data []byte) (time.Time, error) {
	var record map[string]json.RawMessage
	if err := json.Unmarshal(data, &record); err != nil {
		return time.Time{}, err
	}
	for _, key := range []string{"at", "updated_at", "last_seen", "started_at", "recorded_at", "since"} {
		if raw, ok := record[key]; ok {
			var at time.Time
			if err := json.Unmarshal(raw, &at); err == nil && !at.IsZero() {
				return at, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("record has no timestamp")
}

// redactFields removes conventionally sensitive values from structured records,
// even when this machine does not know the value. Plain scheduler output still
// uses the shared provider-facing redactor.
func redactFields(data []byte, redactor execution.Redactor) string {
	var value any
	if json.Unmarshal(data, &value) != nil {
		return string(data)
	}
	var walk func(any) any
	walk = func(value any) any {
		switch value := value.(type) {
		case map[string]any:
			for key, child := range value {
				if len(execution.SensitiveEnvironmentValues([]string{key + "=sensitive"})) > 0 {
					value[key] = "[REDACTED]"
				} else {
					value[key] = walk(child)
				}
			}
		case []any:
			for index, child := range value {
				value[index] = walk(child)
			}
		case string:
			return redactor.Redact(value)
		}
		return value
	}
	value = walk(value)
	encoded, _ := json.Marshal(value)
	if bytes.HasSuffix(data, []byte{'\n'}) {
		encoded = append(encoded, '\n')
	}
	return string(encoded)
}

// oversizedEntry answers a read whose cursor is at one entry longer than the
// scan bound. The entry's end is found by reading on for its newline, so the
// next read starts after it; a pass entry is summarised from what was scanned
// of it. Nothing of the entry itself is returned.
func (r Reader) oversizedEntry(file *os.File, result Result, request Request, scanned []byte, start int64, redactor execution.Redactor) Result {
	result.Truncated = true
	if request.Record == "pass" {
		result.Summary = summarizePass(scanned, redactor)
	}
	end, found := entryEnd(file, start+int64(len(scanned)))
	if !found {
		result.Problem = fmt.Sprintf("the entry at the cursor is longer than the %d bytes one read scans and has no end yet, so it cannot be returned, even in parts; ask again once it is complete", MaxScanBytes)
		return result
	}
	result.Problem = fmt.Sprintf("the entry at the cursor is %d bytes, longer than the %d bytes one read scans, so it cannot be returned, even in parts; the next read starts after it", end-start, MaxScanBytes)
	result.NextCursor = end
	if end < result.Size {
		next := request
		cursor := end
		next.Cursor = &cursor
		next.Offset = 0
		result.Next = &next
	}
	return result
}

// entryEnd is the offset just past the newline that ends the entry the file is
// read from, and whether one was found.
func entryEnd(file *os.File, from int64) (int64, bool) {
	buffer := make([]byte, 64<<10)
	offset := from
	for {
		read, err := file.ReadAt(buffer, offset)
		if index := bytes.IndexByte(buffer[:read], '\n'); index >= 0 {
			return offset + int64(index) + 1, true
		}
		offset += int64(read)
		if err != nil || read == 0 {
			return 0, false
		}
	}
}
