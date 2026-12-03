package epicscope

// The operator's answer to the one question about a confirmed document epic
// mode keeps waiting because it serves none of the open epics
// (docs/designs/design-document-upkeep.md, section 7, "Carrying out the
// operator's answer").
//
// The answers are kept in a record of their own beside the record of named
// epics, answersFileName, one JSON line for each thing that happened, in order:
// the answer, which only the operator's act AnswerDocument adds; for an answer
// to let a document land, the start of its publishing run, which the harness
// adds before the run is handed the document (RecordLandStart); and that the
// conversation that wrote the document was told the answer (RecordTold). The
// record is only ever added to: each addition publishes a new file holding the
// old one's bytes unchanged and one more line, so no earlier line is ever
// rewritten and no existing file is changed in place
// (repository-writes-are-physically-confined).
//
// Read attaches the answers to the Record it returns, so the one decision on
// what may start (internal/maystart) and everything else that reads the record
// sees the lift, but they are never written into epic-scope.json: that file
// reads exactly as it did before answers existed, so a part of the product still
// on an older build, which refuses a record carrying a field it does not know,
// goes on reading it. They are not kept in the record of what epic mode did not
// start either, because that record decides nothing and drops a document's
// entry as soon as a start of it is allowed, before the run has started.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	// answersFileName is the record the answers are kept in, beside the record
	// of named epics, one JSON line for each entry.
	answersFileName = "epic-scope-document-answers.jsonl"
	answersLockName = answersFileName + ".lock"
	answersWhat     = "the answers about documents kept waiting"
)

// answerLine is one line of the record: exactly one of an answer, the start of
// a let-it-land publishing run, or the writer's conversation being told.
type answerLine struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Answer        *DocumentAnswer  `json:"answer,omitempty"`
	Started       *DocumentEvent   `json:"started,omitempty"`
	Told          *DocumentEvent   `json:"told,omitempty"`
}

// DocumentChoice is what the operator answered about a document kept waiting.
type DocumentChoice string

const (
	// DocumentLand lets the document land now: epic mode's hold is lifted for
	// this one write, and its publishing run starts with the confirmed text.
	DocumentLand DocumentChoice = "land"
	// DocumentKeep keeps it waiting until epic mode ends, and asks nothing more.
	DocumentKeep DocumentChoice = "keep"
)

// AnsweredBy is who an answer is recorded as given by: the operator, whether he
// ran the command himself or his assistant ran it for him. A process the harness
// launched for a role, or started itself, cannot run it.
const AnsweredBy = "the operator"

// DocumentWrite names one confirmed write of one document.
type DocumentWrite struct {
	DocumentID string
	WriteID    string
}

// DocumentAnswer is the operator's one answer about one write of a document
// kept waiting for the epics.
type DocumentAnswer struct {
	DocumentID string         `json:"document_id"`
	WriteID    string         `json:"write_id"`
	Choice     DocumentChoice `json:"choice"`
	// Title and Writer are the document's title and the role that wrote it, as
	// the record of what was not started had them, so its conversation can be
	// told; an entry an older build kept may name no writer.
	Title  string           `json:"title,omitempty"`
	Writer domain.AgentRole `json:"writer,omitempty"`
	// By is who gave it, From where it was given, and At when.
	By   string    `json:"by"`
	From string    `json:"from"`
	At   time.Time `json:"at"`
	// Words is what he said with it, if anything.
	Words string `json:"words,omitempty"`

	// Started is the start of the publishing run of a write let land, and Told
	// when the writer's conversation was told the answer, each from a later line
	// of the record, which Read attaches here.
	Started *DocumentEvent `json:"-"`
	Told    *DocumentEvent `json:"-"`
}

// DocumentEvent is something that happened to a write after the answer: its
// let-it-land run starting, naming the run, or its writer being told.
type DocumentEvent struct {
	DocumentID string    `json:"document_id"`
	WriteID    string    `json:"write_id"`
	RunID      string    `json:"run_id,omitempty"`
	At         time.Time `json:"at"`
}

// Write is the write the answer is about.
func (a DocumentAnswer) Write() DocumentWrite {
	return DocumentWrite{DocumentID: a.DocumentID, WriteID: a.WriteID}
}

func (e DocumentEvent) of() DocumentWrite {
	return DocumentWrite{DocumentID: e.DocumentID, WriteID: e.WriteID}
}

// Says is the answer in the words a person reads, without when it was given.
func (a DocumentAnswer) Says() string {
	if a.Choice == DocumentLand {
		return "let it land now"
	}
	return "keep it until epic mode ends"
}

// DocumentAnswerFor is the answer given about one write, where one was.
func (r Record) DocumentAnswerFor(of DocumentWrite) (DocumentAnswer, bool) {
	if of.DocumentID == "" || of.WriteID == "" {
		return DocumentAnswer{}, false
	}
	for _, answer := range r.Documents {
		if answer.Write() == of {
			return answer, true
		}
	}
	return DocumentAnswer{}, false
}

// LatestDocumentAnswer is the last answer given about any write of a document.
func (r Record) LatestDocumentAnswer(documentID string) (DocumentAnswer, bool) {
	for at := len(r.Documents) - 1; at >= 0; at-- {
		if r.Documents[at].DocumentID == documentID {
			return r.Documents[at], true
		}
	}
	return DocumentAnswer{}, false
}

// LetsLand reports that the operator let this write land while epic mode keeps
// it waiting. A newer write of the same document is not covered.
func (r Record) LetsLand(of DocumentWrite) bool {
	answer, answered := r.DocumentAnswerFor(of)
	return answered && answer.Choice == DocumentLand
}

func (a DocumentAnswer) validate() error {
	var problems []error
	if strings.TrimSpace(a.DocumentID) == "" || strings.TrimSpace(a.WriteID) == "" {
		problems = append(problems, errors.New("it needs the document and the write it answers"))
	}
	if a.Choice != DocumentLand && a.Choice != DocumentKeep {
		problems = append(problems, fmt.Errorf("%q is neither %q nor %q", a.Choice, DocumentLand, DocumentKeep))
	}
	if strings.TrimSpace(a.By) == "" || strings.TrimSpace(a.From) == "" || a.At.IsZero() {
		problems = append(problems, errors.New("it needs who gave it, where from and when"))
	}
	if len(a.From) > MaxWhereBytes || len(a.By) > MaxWhereBytes || len(a.Title) > MaxWhereBytes {
		problems = append(problems, fmt.Errorf("its title, who gave it and where from may be at most %d bytes each", MaxWhereBytes))
	}
	if a.Writer != "" && !a.Writer.Valid() {
		problems = append(problems, fmt.Errorf("its writer %q is no role the harness knows", a.Writer))
	}
	if len(a.Words) > MaxWordsBytes {
		problems = append(problems, fmt.Errorf("its words are %d bytes, limit is %d", len(a.Words), MaxWordsBytes))
	}
	return errors.Join(problems...)
}

// AnswerDocument records the operator's one answer about a write of a document
// epic mode keeps waiting, as one more line of the record of answers and never
// in the record of named epics. Epic mode must be on, and a second answer about
// the same write is refused, naming the first. The caller says which write is
// kept waiting; the record does not know which documents are. It returns the
// record as Read now reads it.
func (o *Operator) AnswerDocument(answer DocumentAnswer, at time.Time) (Record, error) {
	answer.By, answer.From, answer.Words = strings.TrimSpace(answer.By), strings.TrimSpace(answer.From), strings.TrimSpace(answer.Words)
	answer.At, answer.Started, answer.Told = at.UTC(), nil, nil
	if err := answer.validate(); err != nil {
		return Record{}, fmt.Errorf("the answer about document %s: %w", answer.DocumentID, err)
	}
	return addAnswerLine(o.stateRoot, o.productID, func(record Record) (*answerLine, error) {
		if !record.On() {
			return nil, fmt.Errorf("epic mode is off, so nothing keeps document %s waiting", answer.DocumentID)
		}
		if first, answered := record.DocumentAnswerFor(answer.Write()); answered {
			return nil, fmt.Errorf("document %s (%s) was already answered: %s, by %s from %s at %s; a second answer is refused",
				first.DocumentID, first.WriteID, first.Says(), first.By, first.From, first.At.Local().Format("2006-01-02 15:04 MST"))
		}
		return &answerLine{Answer: &answer}, nil
	})
}

// RecordLandStart records, before the run is handed the document, that the
// publishing run of a write the operator let land has started. The harness
// calls it when it reserves that run's start (epicprogress.Store.ReserveRunOf).
// The first start recorded stands: a later one, such as after a restart between
// recording the start and the run's own record, adds nothing, and the run store
// is what refuses a second run of one document. A write nobody let land records
// nothing.
func RecordLandStart(stateRoot string, product domain.ProductID, of DocumentWrite, runID string, at time.Time) error {
	if strings.TrimSpace(runID) == "" {
		return errors.New("the run that publishes the document is not named")
	}
	_, err := addAnswerLine(stateRoot, product, func(record Record) (*answerLine, error) {
		answer, answered := record.DocumentAnswerFor(of)
		if !answered || answer.Choice != DocumentLand || answer.Started != nil {
			return nil, nil
		}
		return &answerLine{Started: &DocumentEvent{DocumentID: of.DocumentID, WriteID: of.WriteID, RunID: runID, At: at.UTC()}}, nil
	})
	return err
}

// RecordTold records that the conversation that wrote the document was told
// the operator's answer about one write. It is recorded once: a later call adds
// nothing.
func RecordTold(stateRoot string, product domain.ProductID, of DocumentWrite, at time.Time) error {
	_, err := addAnswerLine(stateRoot, product, func(record Record) (*answerLine, error) {
		answer, answered := record.DocumentAnswerFor(of)
		if !answered {
			return nil, fmt.Errorf("document %s (%s) has no answer to have told its writer", of.DocumentID, of.WriteID)
		}
		if answer.Told != nil {
			return nil, nil
		}
		return &answerLine{Told: &DocumentEvent{DocumentID: of.DocumentID, WriteID: of.WriteID, At: at.UTC()}}, nil
	})
	return err
}

// addAnswerLine adds the one line decide asks for to the record of answers,
// under its lock: the record is read whole under the lock, decide says what to
// add or nil for nothing, and the new file is the old file's bytes as they were
// with that line after them, checked before it is published. It returns the
// record as Read reads it afterwards.
func addAnswerLine(stateRoot string, product domain.ProductID, decide func(Record) (*answerLine, error)) (Record, error) {
	var record Record
	err := lockedIn(stateRoot, product, answersLockName, answersWhat, func(pinned *repowrite.PinnedRoot, root string) error {
		var err error
		if record, err = Read(root, product); err != nil {
			return err
		}
		line, err := decide(record)
		if err != nil || line == nil {
			return err
		}
		line.SchemaVersion, line.ProductID = SchemaVersion, product
		earlier, err := pinned.ReadFile(answersFileName)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", answersWhat, err)
		}
		var encoded bytes.Buffer
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(line); err != nil {
			return fmt.Errorf("encode a line of %s: %w", answersWhat, err)
		}
		content := append(append([]byte(nil), earlier...), encoded.Bytes()...)
		answers, err := decodeAnswers(content, product)
		if err != nil {
			return fmt.Errorf("refused line of %s: %w", answersWhat, err)
		}
		if err := pinned.Unchanged(); err != nil {
			return err
		}
		if err := pinned.WriteFile(answersFileName, content, 0o600, false); err != nil {
			return fmt.Errorf("write %s: %w", answersWhat, err)
		}
		if err := errors.Join(pinned.Unchanged(), pinned.Sync()); err != nil {
			return err
		}
		record.Documents = answers
		return nil
	})
	if err != nil {
		return Record{}, err
	}
	return record, nil
}

// readAnswers reads the product's answers. No file means none was given; a file
// that is there and cannot be read whole is an error, which a caller starts
// nothing on, as for the record itself.
func readAnswers(stateRoot string, product domain.ProductID) ([]DocumentAnswer, error) {
	path := filepath.Join(home.ProductDirectory(stateRoot, string(product)), answersFileName)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", answersWhat, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s, %s, is not a regular file", answersWhat, path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", answersWhat, err)
	}
	defer file.Close()
	encoded, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", answersWhat, err)
	}
	answers, err := decodeAnswers(encoded, product)
	if err != nil {
		return nil, fmt.Errorf("%s, %s: %w", answersWhat, path, err)
	}
	return answers, nil
}

// decodeAnswers reads the lines in order into the answers, each with its start
// and its telling attached. A line that is not exactly one entry, a second
// answer about one write, or a start or telling for a write that has no answer
// before it, or that already has one, is refused with the whole record.
func decodeAnswers(encoded []byte, product domain.ProductID) ([]DocumentAnswer, error) {
	if len(encoded) > maxFileBytes {
		return nil, fmt.Errorf("it is larger than %d bytes", maxFileBytes)
	}
	if len(encoded) > 0 && encoded[len(encoded)-1] != '\n' {
		return nil, errors.New("its last line is not whole")
	}
	var answers []DocumentAnswer
	index := map[DocumentWrite]int{}
	for number, raw := range bytes.Split(bytes.TrimSuffix(encoded, []byte("\n")), []byte("\n")) {
		if len(encoded) == 0 {
			break
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		var line answerLine
		if err := decoder.Decode(&line); err != nil {
			return nil, fmt.Errorf("line %d: decode: %w", number+1, err)
		}
		if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("line %d: something follows the entry", number+1)
		}
		if line.SchemaVersion != SchemaVersion {
			return nil, fmt.Errorf("line %d: schema version %d is not supported", number+1, line.SchemaVersion)
		}
		if line.ProductID != product {
			return nil, fmt.Errorf("line %d belongs to product %q, not %q", number+1, line.ProductID, product)
		}
		entries := 0
		for _, set := range []bool{line.Answer != nil, line.Started != nil, line.Told != nil} {
			if set {
				entries++
			}
		}
		if entries != 1 {
			return nil, fmt.Errorf("line %d holds %d entries, and each line holds exactly one", number+1, entries)
		}
		switch {
		case line.Answer != nil:
			answer := *line.Answer
			if err := answer.validate(); err != nil {
				return nil, fmt.Errorf("line %d, the answer about document %q: %w", number+1, answer.DocumentID, err)
			}
			if _, seen := index[answer.Write()]; seen {
				return nil, fmt.Errorf("line %d: document %q write %q is answered twice", number+1, answer.DocumentID, answer.WriteID)
			}
			index[answer.Write()] = len(answers)
			answers = append(answers, answer)
		case line.Started != nil:
			event := *line.Started
			at, found := index[event.of()]
			switch {
			case event.At.IsZero() || strings.TrimSpace(event.RunID) == "":
				return nil, fmt.Errorf("line %d: a start needs its run and when it started", number+1)
			case !found || answers[at].Choice != DocumentLand:
				return nil, fmt.Errorf("line %d: document %q write %q was not let land before it started", number+1, event.DocumentID, event.WriteID)
			case answers[at].Started != nil:
				return nil, fmt.Errorf("line %d: document %q write %q has already started", number+1, event.DocumentID, event.WriteID)
			}
			answers[at].Started = &event
		default:
			event := *line.Told
			at, found := index[event.of()]
			switch {
			case event.At.IsZero():
				return nil, fmt.Errorf("line %d: a telling needs when it was told", number+1)
			case !found:
				return nil, fmt.Errorf("line %d: document %q write %q has no answer to have told", number+1, event.DocumentID, event.WriteID)
			case answers[at].Told != nil:
				return nil, fmt.Errorf("line %d: document %q write %q was already told", number+1, event.DocumentID, event.WriteID)
			}
			answers[at].Told = &event
		}
	}
	return answers, nil
}

// locked holds one of this package's locks in the product's state directory
// for an act of the operator.
func (o *Operator) locked(lockFile, what string, do func(product *repowrite.PinnedRoot, stateRoot string) error) error {
	return lockedIn(o.stateRoot, o.productID, lockFile, what, do)
}

// lockedIn holds one of this package's locks in the product's state directory,
// pinned inside the state root, while do runs. what names the file the lock is
// on, in the words its errors use.
func lockedIn(stateRoot string, productID domain.ProductID, lockFile, what string, do func(product *repowrite.PinnedRoot, stateRoot string) error) error {
	if !filepath.IsAbs(stateRoot) {
		return errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return err
	}
	root, err := runstate.PinStateRoot(filepath.Clean(stateRoot))
	if err != nil {
		return fmt.Errorf("pin the state root: %w", err)
	}
	defer root.Close()
	directory := filepath.FromSlash(home.ProductDirectoryWithin(root.Path(), string(productID)))
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return fmt.Errorf("create the product's state directory: %w", err)
	}
	product, err := root.OpenDirectory(directory)
	if err != nil {
		return fmt.Errorf("open the product's state directory: %w", err)
	}
	defer product.Close()
	lock, err := product.OpenLock(lockFile, 0o600)
	if err != nil {
		return fmt.Errorf("open the lock on %s: %w", what, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), LockWait)
	defer cancel()
	release, err := runstate.LockFile(ctx, lock)
	if err != nil {
		return fmt.Errorf("lock %s: %w", what, err)
	}
	defer release()
	return do(product, root.Path())
}
