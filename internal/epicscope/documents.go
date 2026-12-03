package epicscope

// The operator's answer to the one question about a confirmed document epic
// mode keeps waiting because it serves none of the open epics
// (docs/designs/design-document-upkeep.md, section 7, "Carrying out the
// operator's answer").
//
// The answers are kept in a file of their own beside the record of named
// epics, answersFileName, written only by AnswerDocument, an operator's act like
// every other here. Read attaches them to the Record it returns, so the one
// decision on what may start (internal/maystart) and everything else that reads
// the record sees the lift, but they are never written into epic-scope.json:
// that file reads exactly as it did before answers existed, so a part of the
// product still on an older build, which refuses a record carrying a field it
// does not know, goes on reading it. They are not kept in the record of what
// epic mode did not start either, because that record decides nothing and
// drops a document's entry as soon as a start of it is allowed, before the run
// has started.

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
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	// answersFileName is the file the answers are kept in, beside the record.
	answersFileName = "epic-scope-document-answers.json"
	answersLockName = answersFileName + ".lock"
)

// answersFile is the file: the product's answers, in the order given.
type answersFile struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Documents     []DocumentAnswer `json:"documents"`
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
	// By is who gave it, From where it was given, and At when.
	By   string    `json:"by"`
	From string    `json:"from"`
	At   time.Time `json:"at"`
	// Words is what he said with it, if anything.
	Words string `json:"words,omitempty"`
}

// Write is the write the answer is about.
func (a DocumentAnswer) Write() DocumentWrite {
	return DocumentWrite{DocumentID: a.DocumentID, WriteID: a.WriteID}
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
	if len(a.From) > MaxWhereBytes || len(a.By) > MaxWhereBytes {
		problems = append(problems, fmt.Errorf("who gave it and where from may be at most %d bytes each", MaxWhereBytes))
	}
	if len(a.Words) > MaxWordsBytes {
		problems = append(problems, fmt.Errorf("its words are %d bytes, limit is %d", len(a.Words), MaxWordsBytes))
	}
	return errors.Join(problems...)
}

// validateAnswers refuses an answer that is incomplete, and a second answer
// about the same write.
func validateAnswers(answers []DocumentAnswer) error {
	var problems []error
	seen := map[DocumentWrite]bool{}
	for _, answer := range answers {
		if err := answer.validate(); err != nil {
			problems = append(problems, fmt.Errorf("the answer about document %q: %w", answer.DocumentID, err))
		}
		if seen[answer.Write()] {
			problems = append(problems, fmt.Errorf("document %q write %q is answered twice", answer.DocumentID, answer.WriteID))
		}
		seen[answer.Write()] = true
	}
	return errors.Join(problems...)
}

// AnswerDocument records the operator's one answer about a write of a document
// epic mode keeps waiting, in the file of answers and never in the record of
// named epics. Epic mode must be on, and a second answer about the same write is
// refused, naming the first. The caller says which write is kept waiting; the
// record does not know which documents are. It returns the record as Read now
// reads it.
func (o *Operator) AnswerDocument(answer DocumentAnswer, at time.Time) (Record, error) {
	answer.By, answer.From, answer.Words = strings.TrimSpace(answer.By), strings.TrimSpace(answer.From), strings.TrimSpace(answer.Words)
	answer.At = at.UTC()
	if err := answer.validate(); err != nil {
		return Record{}, fmt.Errorf("the answer about document %s: %w", answer.DocumentID, err)
	}
	var record Record
	err := o.locked(answersLockName, "the answers about documents kept waiting", func(product *repowrite.PinnedRoot, stateRoot string) error {
		var err error
		if record, err = Read(stateRoot, o.productID); err != nil {
			return err
		}
		if !record.On() {
			return fmt.Errorf("epic mode is off, so nothing keeps document %s waiting", answer.DocumentID)
		}
		if first, answered := record.DocumentAnswerFor(answer.Write()); answered {
			return fmt.Errorf("document %s (%s) was already answered: %s, by %s from %s at %s; a second answer is refused",
				first.DocumentID, first.WriteID, first.Says(), first.By, first.From, first.At.Local().Format("2006-01-02 15:04 MST"))
		}
		answers := append(slices.Clone(record.Documents), answer)
		if err := publishAnswers(product, o.productID, answers); err != nil {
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

// publishAnswers replaces the file of answers whole, as the record's own write
// does: checked first, then published as a new file inside the product's
// directory, which is checked on both sides of the change
// (repository-writes-are-physically-confined).
func publishAnswers(product *repowrite.PinnedRoot, productID domain.ProductID, answers []DocumentAnswer) error {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(answersFile{SchemaVersion: SchemaVersion, ProductID: productID, Documents: answers}); err != nil {
		return fmt.Errorf("encode the answers about documents kept waiting: %w", err)
	}
	if _, err := decodeAnswers(encoded.Bytes(), productID); err != nil {
		return fmt.Errorf("refused answers about documents kept waiting: %w", err)
	}
	if err := product.Unchanged(); err != nil {
		return err
	}
	if err := product.WriteFile(answersFileName, encoded.Bytes(), 0o600, false); err != nil {
		return fmt.Errorf("write the answers about documents kept waiting: %w", err)
	}
	return errors.Join(product.Unchanged(), product.Sync())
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
		return nil, fmt.Errorf("look for the answers about documents kept waiting: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("the answers about documents kept waiting, %s, is not a regular file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open the answers about documents kept waiting: %w", err)
	}
	defer file.Close()
	encoded, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read the answers about documents kept waiting: %w", err)
	}
	answers, err := decodeAnswers(encoded, product)
	if err != nil {
		return nil, fmt.Errorf("the answers about documents kept waiting, %s: %w", path, err)
	}
	return answers, nil
}

func decodeAnswers(encoded []byte, product domain.ProductID) ([]DocumentAnswer, error) {
	if len(encoded) > maxFileBytes {
		return nil, fmt.Errorf("it is larger than %d bytes", maxFileBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	var file answersFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("decode: something follows the answers")
	}
	if file.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("schema version %d is not supported", file.SchemaVersion)
	}
	if file.ProductID != product {
		return nil, fmt.Errorf("they belong to product %q, not %q", file.ProductID, product)
	}
	if err := validateAnswers(file.Documents); err != nil {
		return nil, err
	}
	return file.Documents, nil
}

// locked holds one of this package's locks in the product's state directory,
// pinned inside the state root, while do runs. what names the file the lock is
// on, in the words its errors use.
func (o *Operator) locked(lockFile, what string, do func(product *repowrite.PinnedRoot, stateRoot string) error) error {
	root, err := runstate.PinStateRoot(o.stateRoot)
	if err != nil {
		return fmt.Errorf("pin the state root: %w", err)
	}
	defer root.Close()
	directory := filepath.FromSlash(home.ProductDirectoryWithin(root.Path(), string(o.productID)))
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
