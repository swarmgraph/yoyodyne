package runstate

// Where proposed changes to the canonical artifacts are kept, and what became
// of each of them.
//
// It is durable for the reason the whole mechanism exists: a run that noticed
// the design was wrong ends, and its worktree and its state are cleaned up,
// long before anybody decides what to do about what it noticed. A proposal that
// lived in the run would be lost exactly when it mattered — the argument made,
// the run finished, and nobody left holding the question.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/recordjson"
)

// maxEncodedAmendmentBytes bounds one encoded record, including the trailing
// newline. The writer and the reader share it, so a record that was written is
// always one that can be read back.
const maxEncodedAmendmentBytes = 64 << 10

// AmendmentStore is the log of proposed artifact changes and the decisions on
// them, in the same operating-system state root as runs and conversations and
// beside them rather than among them. It is one append-only log per product,
// like the collected reports: a proposal outlives the run that raised it, and a
// decision outlives the proposal.
type AmendmentStore struct {
	root      string
	productID domain.ProductID
}

func NewAmendmentStore(root string, productID domain.ProductID) (*AmendmentStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	return &AmendmentStore{
		root:      home.ProductDirectory(root, string(productID)),
		productID: productID,
	}, nil
}

func (s *AmendmentStore) Root() string { return s.root }

// Path names the log itself, so a failure can say where the proposals actually
// are.
func (s *AmendmentStore) Path() string { return filepath.Join(s.root, "amendments.jsonl") }

// Append records one proposed change durably.
func (s *AmendmentStore) Append(proposal amendment.Proposal) error {
	if proposal.ProductID != s.productID {
		return fmt.Errorf("proposal product %q does not match store product %q", proposal.ProductID, s.productID)
	}
	return s.write(amendment.Record{Proposal: &proposal})
}

// Decide records what became of a proposal. The log is read first, because a
// decision on a proposal nobody raised settles nothing and a second decision on
// one already settled would be a decision somebody has already acted on being
// answered again.
//
// Two processes deciding the same proposal at the same instant can still write
// two decisions, and that is deliberately not locked against: the reader takes
// the first, so the decision that was acted on is the one that stands, and the
// cost of the race is a line in the log rather than a decision changing under
// somebody. Locking here would put a lock on the operator's own commands to
// guard against a second operator who, if they existed, would be having the
// argument out loud rather than through the log.
func (s *AmendmentStore) Decide(decision amendment.Decision) error {
	records, err := s.List()
	if err != nil {
		return err
	}
	proposal, found := amendment.Find(records, decision.ProposalID)
	if !found {
		return fmt.Errorf("no proposed amendment %q was raised for this product", decision.ProposalID)
	}
	if settled, decided := amendment.DecisionOn(records, decision.ProposalID); decided {
		return fmt.Errorf("%s was already %s on %s", decision.ProposalID, settled.Verdict, settled.DecidedAt.UTC().Format("2006-01-02"))
	}
	// The authority a decision claims has to be the one the proposal was
	// addressed to. Anything else is a role deciding somebody else's document,
	// which is the boundary this whole path exists to hold.
	if decision.Authority != proposal.Owner {
		return fmt.Errorf("%s is the %s's to decide, and the decision claims the %s's authority",
			decision.ProposalID, proposal.Owner, decision.Authority)
	}
	// An owner's decision is refused here as well as where it is made, so no
	// path that writes one can settle a change the operator keeps.
	if decision.Decider == amendment.DeciderOwner {
		if err := proposal.MayDecideAsOwner(decision.Authority); err != nil {
			return err
		}
	}
	return s.write(amendment.Record{Decision: &decision})
}

// Land records that a landed revision carries an approved proposal, which is
// what takes the proposal off the list of approved changes not yet written. It
// is refused unless the revision is of the proposal's own document and the
// proposal is approved and not already landed (amendment.MayLand), so the only
// way a proposal leaves that list is a landing that names it. The race two
// writers could run is the one Decide describes, settled the same way: the
// reader takes the first.
func (s *AmendmentStore) Land(landing amendment.Landing) error {
	records, err := s.List()
	if err != nil {
		return err
	}
	if err := amendment.MayLand(records, landing); err != nil {
		return err
	}
	return s.write(amendment.Record{Landing: &landing})
}

// Carry records that a revision in a started publishing run carries an approved
// proposal. It is refused on the terms a document write naming the proposal is
// (amendment.MayCarry), so no path records a carriage of a change that is not
// approved, is against another document, or has already landed. It takes
// nothing off the list of approved changes not yet written; Land does.
func (s *AmendmentStore) Carry(carriage amendment.Carriage) error {
	records, err := s.List()
	if err != nil {
		return err
	}
	if err := amendment.MayCarry(records, carriage.ProposalID, carriage.Artifact); err != nil {
		return err
	}
	return s.write(amendment.Record{Carriage: &carriage})
}

// List returns every record in the order it was written. A log that does not
// exist yet is a product nobody has proposed anything about, which is not a
// failure to read. A line that will not decode is, for the reason it is on the
// reports pile: a decision taken over a listing that quietly dropped a proposal
// is a decision about a log nobody can trust. The sink reads past such a line by
// position with Scan, and says so.
func (s *AmendmentStore) List() ([]amendment.Record, error) {
	records, skipped, err := s.Scan()
	if err != nil {
		return nil, err
	}
	if err := firstSkipped("amendment log", skipped); err != nil {
		return nil, err
	}
	return records, nil
}

// Scan returns every record that decoded, in the order it was written, and
// beside them the lines that would not, each at the position it holds among the
// records — a proposal or a decision alike, since a line that will not decode
// says nothing about which it was. It is the read a positional cursor is kept
// against, so one bad line costs the reader that line and nothing behind it.
func (s *AmendmentStore) Scan() ([]amendment.Record, []SkippedLine, error) {
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open amendment log: %w", err)
	}
	defer file.Close()

	var records []amendment.Record
	skipped, err := scanLog(file, maxEncodedAmendmentBytes, func(line []byte) error {
		decoded, err := decodeAmendmentRecord(s.Path(), line)
		if errors.Is(err, errNewerAmendmentKind) {
			return nil
		}
		if err != nil {
			return err
		}
		if decoded.Proposal != nil && decoded.Proposal.ProductID != s.productID {
			return fmt.Errorf("proposal product %q does not match store product %q",
				decoded.Proposal.ProductID, s.productID)
		}
		records = append(records, decoded)
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read amendment log: %w", err)
	}
	return records, skipped, nil
}

// write appends one validated record. It is an append rather than a rewrite for
// the same reason the event logs are: a proposal and a decision are each written
// once and never revised, and two processes writing at the same time must not
// overwrite each other's record.
func (s *AmendmentStore) write(record amendment.Record) error {
	if err := record.Validate(); err != nil {
		return err
	}
	encoded, err := encodeAmendmentRecord(s.Path(), record)
	if err != nil {
		return err
	}
	if len(encoded) > maxEncodedAmendmentBytes {
		return fmt.Errorf("encoded amendment record is %d bytes, limit is %d", len(encoded), maxEncodedAmendmentBytes)
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return fmt.Errorf("create amendment directory: %w", err)
	}
	path := s.Path()
	_, statErr := os.Stat(path)
	created := errors.Is(statErr, os.ErrNotExist)
	if statErr != nil && !created {
		return fmt.Errorf("inspect amendment log: %w", statErr)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open amendment log: %w", err)
	}
	written, err := file.Write(encoded)
	if err != nil {
		file.Close()
		return fmt.Errorf("append amendment record: %w", err)
	}
	if written != len(encoded) {
		file.Close()
		return fmt.Errorf("append amendment record: %w", io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync amendment log: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close amendment log: %w", err)
	}
	if created {
		return syncDirectory(s.root)
	}
	return nil
}

// errNewerAmendmentKind is a line that carries only kinds of entry this build
// does not know. A build one behind the build that wrote it reads past it
// rather than failing the whole log, so adding a kind of entry never stops an
// older copy of the harness, still running while the product moves onto a new
// build, from reading its proposals and decisions. Every kind such a line could
// be adds to a proposal's record; none is a proposal or a decision, whose
// kinds every build knows.
var errNewerAmendmentKind = errors.New("amendment record of a kind this build does not know")

// knownAmendmentKinds are the keys of amendment.Record.
var knownAmendmentKinds = []string{"proposal", "decision", "landing", "carriage"}

// amendmentKind is one line of the amendment log as every build of the harness
// running at once shares it (docs/decisions/records-shared-across-builds.md).
// Every line is read and written through internal/recordjson. A read steps over
// a field a newer build added to a proposal, a decision, a landing or a
// carriage, and says once per process which ones, rather than refusing the log.
// A write only appends: no line once written is read back into this build's
// types and saved again, so a field this build does not know is never dropped.
var amendmentKind = recordjson.Kind{Name: "the amendment log", Version: 1}

func decodeAmendmentRecord(path string, data []byte) (amendment.Record, error) {
	var decoded amendment.Record
	if err := amendmentKind.Decide(path, data, &decoded); err != nil {
		return amendment.Record{}, err
	}
	if decoded.Proposal == nil && decoded.Decision == nil && decoded.Landing == nil && decoded.Carriage == nil {
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(data, &keys); err == nil && len(keys) > 0 {
			known := false
			for _, kind := range knownAmendmentKinds {
				if _, present := keys[kind]; present {
					known = true
				}
			}
			if !known {
				return amendment.Record{}, errNewerAmendmentKind
			}
		}
	}
	if err := decoded.Validate(); err != nil {
		return amendment.Record{}, err
	}
	return decoded, nil
}

// encodeAmendmentRecord is one line of the log: the record as the shared
// reader saves it, on one line.
func encodeAmendmentRecord(path string, record amendment.Record) ([]byte, error) {
	var none amendment.Record
	kept, err := amendmentKind.Load(path, nil, &none)
	if err != nil {
		return nil, err
	}
	saved, err := kept.Save(record)
	if err != nil {
		return nil, err
	}
	var line bytes.Buffer
	if err := json.Compact(&line, saved); err != nil {
		return nil, fmt.Errorf("encode amendment record: %w", err)
	}
	line.WriteByte('\n')
	return line.Bytes(), nil
}
