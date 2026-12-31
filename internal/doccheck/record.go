package doccheck

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// RecordDirectoryName is the folder, under the product's state folder, that
// holds the record of document checks.
const RecordDirectoryName = "document-checks"

// RecordSchemaVersion is the version of one line of the record.
const RecordSchemaVersion = 1

// ContradictionSchemaVersion is the version of a line recording the question
// asked after a document landed (contradiction.go). It is a version of its
// own so a build from before the question skips the line rather than reading
// it as a check of the document against the code.
const ContradictionSchemaVersion = 2

const (
	maxRecordLineBytes = 16 << 10
	maxRecordFileBytes = 64 << 20
)

// Check is one quick check of one document after one landing: one line of
// the record, written once and never changed.
type Check struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// ID names the check, and the cost line of its provider call names it too.
	ID         string `json:"id"`
	DocumentID string `json:"document_id"`
	Path       string `json:"path"`
	// Commit is the landing the document was checked against.
	Commit string             `json:"commit"`
	At     time.Time          `json:"at"`
	Answer doccoverage.Answer `json:"answer"`
	Reason string             `json:"reason"`
	// Model is the model the check asked for, empty where nothing was sent.
	Model string `json:"model,omitempty"`
	// Spent says a provider call was made. CostUSD is what it cost where
	// CostKnown, and means nothing where the provider did not say.
	Spent     bool    `json:"spent,omitempty"`
	CostUSD   float64 `json:"cost_usd"`
	CostKnown bool    `json:"cost_known,omitempty"`
	// Scheduled says the scheduled document pass made the check (upkeep.go),
	// against the target branch at Commit, rather than the quick check after
	// the landing of Commit.
	Scheduled bool `json:"scheduled,omitempty"`
	// ByPerson says a person's `yoyo document check` made the check (one.go),
	// against the target branch at Commit, as the scheduled pass makes one.
	ByPerson bool `json:"by_person,omitempty"`
	// Writing says the check is a writing turn of the architect's document
	// upkeep conversation (upkeep.go). Written names the revision it wrote,
	// empty where it wrote none, and Conversation that conversation.
	Writing      bool   `json:"writing,omitempty"`
	Written      string `json:"written,omitempty"`
	Conversation string `json:"conversation,omitempty"`
	// Built is the built value the check found for a document whose header
	// records none, empty where it found none (docs/designs/documents-pass.md,
	// decision 3). A check that found such a document still true records the
	// value here rather than writing a revision, and the weekly header landing
	// writes it into the header (headers.go).
	Built string `json:"built,omitempty"`
	// AnswersReading names the reading of how much is built (reading.go) whose
	// finding that the document is untrue this writing turn was told of and
	// answered still true, which settles that finding. No other line does.
	AnswersReading string `json:"answers_reading,omitempty"`
	// Contradiction says the line records the question asked after the
	// document landed, whether it and a document it is joined to contradict
	// each other, rather than a check against the code. Answer is then untrue where a contradiction was found and still
	// true where none was.
	Contradiction *ContradictionQuestion `json:"contradiction,omitempty"`
	// Part is the part a document checked section by section was found untrue
	// in (sections.go), nil for a document checked whole or found anything
	// else. A writing turn on a document too large to be handed whole is
	// handed that part (upkeep.go).
	Part *CheckedPart `json:"part,omitempty"`
	// From is the commit the change the check was handed starts from, or
	// would have started from where it sent nothing, and Whole says it was
	// handed the covered files whole instead
	// (docs/designs/checking-documents-too-large-to-check.md, point 1). A line
	// written before checks recorded them carries neither, which Latest reads
	// as point 6 says.
	From  string `json:"from,omitempty"`
	Whole bool   `json:"whole,omitempty"`
	// TooLarge says the check sent nothing because the document, or the change
	// to its code, is too large to send, which a round counts as left over
	// (round.go). A check that sent nothing never moves the document's
	// starting point (sentNothing).
	TooLarge bool `json:"too_large,omitempty"`
	// failed says the call failed rather than answered: the check's reason
	// says why, and the scheduled pass counts it as failed rather than as a
	// document settled or a revision written. It is not written to the record;
	// a later reader tells the line apart by its reason. limit says the call
	// was refused because a usage limit is closed (usagelimit.go), and such a
	// check is never written to the record at all.
	failed bool
	limit  *UsageLimitClosed
	// paused says the call was refused for the operator's pause, and such a
	// check is never written either.
	paused *budget.PausedError
	// TooLargeEvenInParts says a round's later check (latercheck.go) found
	// neither the change from the document's starting point nor the covered
	// files whole fit in MaxCallsPerLaterCheck calls, so the document should
	// cover less code or be split. TooLarge is set beside it. A round does not
	// try the document again until its covered code or its own file changes.
	TooLargeEvenInParts bool `json:"too_large_even_in_parts,omitempty"`
	// Later says a round's later check made the check, for a document whose
	// check before it sent nothing because something was too large, and Calls
	// how many calls it made.
	Later bool `json:"later,omitempty"`
	Calls int  `json:"calls,omitempty"`
}

// sentNothing says a check against the code sent nothing: one marked too
// large, or, as a line written before that mark was, a cannot tell that spent
// nothing and is not a writing turn.
func (c Check) sentNothing() bool {
	return c.Contradiction == nil && (c.TooLarge || !c.Spent && !c.Writing && c.Answer == doccoverage.AnswerCannotTell)
}

// CheckedPart names one part of a document checked section by section: its
// place among the parts and the headings it begins and ends with, empty for
// text above the first heading.
type CheckedPart struct {
	Index int    `json:"index"`
	Count int    `json:"count"`
	First string `json:"first"`
	Last  string `json:"last"`
}

// Record is the record of document checks for one product, kept in the
// harness's state folder: one line per check, only ever added to. Each
// process writes its own file for each day, so two processes never write to
// one file.
type Record struct {
	stateRoot string
	productID domain.ProductID
	pid       int
	mu        sync.Mutex
}

// NewRecord opens the record under stateRoot, which must be absolute.
func NewRecord(stateRoot string, productID domain.ProductID) (*Record, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(stateRoot) {
		return nil, errors.New("the state root the record of document checks is kept under must be an absolute path")
	}
	return &Record{stateRoot: filepath.Clean(stateRoot), productID: productID, pid: os.Getpid()}, nil
}

// Directory is where the record is kept, so a failure can say where.
func (r *Record) Directory() string {
	return filepath.Join(home.ProductDirectory(r.stateRoot, string(r.productID)), RecordDirectoryName)
}

// Append adds one check to the record.
func (r *Record) Append(check Check) error {
	check.SchemaVersion = RecordSchemaVersion
	if check.Contradiction != nil {
		check.SchemaVersion = ContradictionSchemaVersion
	}
	check.ProductID = r.productID
	if check.At.IsZero() || check.DocumentID == "" || check.Commit == "" || !check.Answer.Valid() {
		return fmt.Errorf("a document check needs a time, a document, a landing and one of the three answers: %+v", check)
	}
	encoded, err := json.Marshal(check)
	if err != nil {
		return err
	}
	if len(encoded) >= maxRecordLineBytes {
		return fmt.Errorf("the check of %s is %d bytes, and a line may be %d", check.DocumentID, len(encoded), maxRecordLineBytes)
	}
	return r.appendLine(check.At, encoded)
}

// appendLine adds one encoded line to this process's file for the day of at.
func (r *Record) appendLine(at time.Time, encoded []byte) error {
	root, err := repowrite.NewRoot(r.stateRoot)
	if err != nil {
		return fmt.Errorf("the state folder for the record of document checks: %w", err)
	}
	name := at.UTC().Format("20060102") + "-" + strconv.Itoa(r.pid) + ".jsonl"
	relative := path.Join(home.ProductDirectoryWithin(r.stateRoot, string(r.productID)), RecordDirectoryName, name)
	r.mu.Lock()
	defer r.mu.Unlock()
	file, err := root.OpenAppend(relative, 0o600, 0o700)
	if err != nil {
		return fmt.Errorf("open the record of document checks: %w", err)
	}
	_, writeErr := file.Write(append(encoded, '\n'))
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return fmt.Errorf("write the record of document checks: %w", err)
	}
	return nil
}

var recordFile = regexp.MustCompile(`^\d{8}-\d+\.jsonl$`)

// List returns every check recorded, oldest first. A line a killed process
// left half written is skipped, and so is a line about a weekly header
// landing (headers.go).
func (r *Record) List() ([]Check, error) {
	var checks []Check
	err := r.eachLine(func(raw []byte) {
		var check Check
		if err := json.Unmarshal(raw, &check); err != nil ||
			!knownVersion(check) || check.ProductID != r.productID || !check.Answer.Valid() {
			return
		}
		checks = append(checks, check)
	})
	if err != nil {
		return nil, err
	}
	sortChecks(checks)
	return checks, nil
}

// knownVersion reports a line of a version this build reads: a check of
// either version, and the question's lines only at their own.
func knownVersion(check Check) bool {
	if check.Contradiction != nil {
		return check.SchemaVersion == ContradictionSchemaVersion
	}
	return check.SchemaVersion == RecordSchemaVersion
}

// eachLine hands each line of the record's files to use, file by file.
func (r *Record) eachLine(use func(raw []byte)) error {
	directory := r.Directory()
	entries, err := os.ReadDir(directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the record of document checks in %s: %w", directory, err)
	}
	for _, entry := range entries {
		if !recordFile.MatchString(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		data, err := readBounded(filepath.Join(directory, entry.Name()))
		if err != nil {
			return fmt.Errorf("read the record of document checks %s: %w", entry.Name(), err)
		}
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(make([]byte, 0, 4<<10), maxRecordLineBytes)
		for scanner.Scan() {
			use(bytes.TrimSpace(scanner.Bytes()))
		}
	}
	return nil
}

// Latest is the latest check of each document, by document id, which is what
// the list of documents due reads (doccoverage.Stand).
func (r *Record) Latest() (map[string]doccoverage.CheckResult, error) {
	checks, err := r.List()
	if err != nil {
		return nil, err
	}
	return Latest(checks), nil
}

// Latest folds checks, oldest first, into the latest of each document. A
// question asked after a document landed (contradiction.go) is not a check
// against the code: it settles, for each pair of documents it compared, the
// latest word on whether they contradict each other, and each contradiction
// still standing is put on the result of the one it marks, which may then
// hold no answer at all. One that marks neither is kept apart from those, as
// Unmarked.
//
// A check that sent nothing leaves the document's starting point where it
// was (docs/designs/checking-documents-too-large-to-check.md, point 1): its
// result carries the From it recorded, or, for a line written before checks
// recorded one, the commit of the latest earlier check of the document that
// sent something, or nothing where there is none, which Stand reads as the
// header's checked_at (point 6). Every later check that sent something
// carries that starting point as Owed, until one was handed the covered files
// whole or started at that starting point, so Stand clears the document only on
// a check that saw everything since (point 2). Nothing already written is
// rewritten.
func Latest(checks []Check) map[string]doccoverage.CheckResult {
	latest := make(map[string]doccoverage.CheckResult, len(checks))
	type pair struct{ lower, upper string }
	standing := map[pair]doccoverage.Contradiction{}
	type owed struct {
		from  string
		whole bool
		at    time.Time
	}
	lastSent := map[string]string{}
	owing := map[string]owed{}
	for _, check := range checks {
		if question := check.Contradiction; question != nil {
			for _, other := range question.Asked {
				delete(standing, pair{check.DocumentID, other})
				delete(standing, pair{other, check.DocumentID})
			}
			for _, found := range question.Found {
				standing[pair{found.Lower, found.Upper}] = found
			}
			continue
		}
		result := doccoverage.CheckResult{Commit: check.Commit, At: check.At, Answer: check.Answer, Reason: check.Reason, Scheduled: check.Scheduled, ByPerson: check.ByPerson, Written: check.Written, Built: check.Built,
			From: check.From, Whole: check.Whole, TooLarge: check.TooLarge, TooLargeEvenInParts: check.TooLargeEvenInParts}
		if check.Part != nil {
			result.FirstSection, result.LastSection = check.Part.First, check.Part.Last
		}
		id := check.DocumentID
		if check.sentNothing() {
			result.SentNothing = true
			_, result.SentBefore = lastSent[id]
			if result.From == "" && !result.Whole {
				result.From = lastSent[id]
			}
			if _, already := owing[id]; !already {
				owing[id] = owed{from: result.From, whole: result.Whole, at: check.At}
			}
		} else {
			if held, found := owing[id]; found {
				result.Owed, result.OwedWhole, result.OwedAt = held.from, held.whole, held.at
				// The starting point stays owed by every later check until one
				// is known to have seen everything since it: handed the files
				// whole, or started at that very commit. A check that started at
				// an earlier commit is judged by Stand (SawEverything); none of
				// the routes starts there, and if one did, the check after it
				// would be judged against the starting point again, which costs
				// one more check and never clears a document wrongly. A
				// starting point left to the header (an old line with no earlier
				// check that sent something) is not known here, so the first
				// check that records where it started, which every route now
				// takes from that header, settles it, judged by Stand.
				fromHeader := held.from == "" && !held.whole
				if check.Whole || (fromHeader && check.From != "") || (!held.whole && held.from != "" && check.From == held.from) {
					delete(owing, id)
				}
			}
			lastSent[id] = check.Commit
		}
		latest[id] = result
	}
	for _, found := range standing {
		result := latest[found.Lower]
		if found.Unmarked {
			result.Unmarked = append(result.Unmarked, found)
		} else {
			result.Contradictions = append(result.Contradictions, found)
		}
		latest[found.Lower] = result
	}
	for id, result := range latest {
		sort.SliceStable(result.Contradictions, func(i, j int) bool { return result.Contradictions[i].Upper < result.Contradictions[j].Upper })
		latest[id] = result
	}
	return latest
}

// SpentSince is what the checks recorded at or after since cost: the known
// amount, and how many calls the provider did not price.
func SpentSince(checks []Check, since time.Time) (float64, int) {
	known, unknown := 0.0, 0
	for _, check := range checks {
		if !check.Spent || check.At.Before(since) {
			continue
		}
		if check.CostKnown {
			known += check.CostUSD
		} else {
			unknown++
		}
	}
	return known, unknown
}

// sortChecks orders checks by time, keeping each file's order for checks
// made in the same instant.
func sortChecks(checks []Check) {
	sort.SliceStable(checks, func(i, j int) bool { return checks[i].At.Before(checks[j].At) })
}

func readBounded(file string) ([]byte, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	return io.ReadAll(io.LimitReader(handle, maxRecordFileBytes))
}
