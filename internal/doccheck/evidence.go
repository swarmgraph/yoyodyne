package doccheck

// The results of evidence the harness cannot check by itself
// (docs/designs/verification-made-real.md, ruling 3): the owner's judgments and
// the roles' observations. Each is one line of the record of document checks,
// never changed; the newest for an entry counts. Whether one is newer than the
// passage's wording is worked out in readmodel's passageevidence.go.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// EvidenceSchemaVersion is the version of a line recording a judgment or an
// observation, one of its own so a build from before it skips the line.
const EvidenceSchemaVersion = 3

// EvidenceResultKind marks such a line.
const EvidenceResultKind = "evidence result"

// EvidenceResult is one judgment or observation of one evidence entry. Exactly
// one of the two is recorded: a judgment is the owner's and names no role, and
// an observation names the role and the read it rests on.
type EvidenceResult struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Kind          string           `json:"kind"`
	DocumentID    string           `json:"document_id"`
	Passage       string           `json:"passage"`
	// Entry is the evidence entry's name, and Of what it was and named when the
	// result was recorded, so an entry since changed does not keep a result
	// given to what it named before.
	Entry string                 `json:"entry"`
	Of    artifact.EvidenceEntry `json:"of"`
	// Revision is the document's revision on the main branch, and Commit that
	// branch's commit, when the result was recorded.
	Revision int       `json:"revision"`
	Commit   string    `json:"commit,omitempty"`
	At       time.Time `json:"at"`
	// Held says the passage holds, or the assumption held. Words are the
	// owner's own, or the role's reason.
	Held  bool   `json:"held"`
	Words string `json:"words"`
	// Person is who judged from the page, by their name in the operators
	// mapping, and empty for a judgment given at a command line.
	Person string `json:"person,omitempty"`
	// Role made the observation, in Conversation, resting on Read, the
	// identifier of a read the harness recorded there.
	Role         domain.AgentRole `json:"role,omitempty"`
	Conversation string           `json:"conversation,omitempty"`
	Read         string           `json:"read,omitempty"`
}

// ErrNoResult is a judgment or an observation that may not be recorded, for the
// reason beside it, which no second attempt changes.
var ErrNoResult = errors.New("nothing was recorded")

// ResultFor is a result for the entry a document's header names, before
// anything of who gave it is filled in. document is read from the main branch.
// It refuses an entry that is not there and one of another kind, and words that
// are missing or too long.
func ResultFor(document artifact.Artifact, name string, kind artifact.EvidenceKind, held bool, words string) (EvidenceResult, error) {
	name, words = strings.TrimSpace(name), strings.TrimSpace(words)
	at := slices.IndexFunc(document.Evidence, func(entry artifact.EvidenceEntry) bool { return entry.Name == name })
	switch {
	case at < 0:
		return EvidenceResult{}, fmt.Errorf("%w: document %s names no evidence called %q on the main branch", ErrNoResult, document.ID, name)
	case document.Evidence[at].Kind != kind:
		return EvidenceResult{}, fmt.Errorf("%w: %q of %s is evidence of kind %q, and this records a result only for one of kind %q", ErrNoResult, name, document.ID, document.Evidence[at].Kind, kind)
	case words == "":
		return EvidenceResult{}, fmt.Errorf("%w: say in words what the result rests on", ErrNoResult)
	case len(words) > artifact.MaxReasonBytes:
		return EvidenceResult{}, fmt.Errorf("%w: the words are %d bytes, limit is %d", ErrNoResult, len(words), artifact.MaxReasonBytes)
	}
	entry := document.Evidence[at]
	return EvidenceResult{DocumentID: document.ID, Passage: entry.Passage, Entry: name, Of: entry, Revision: document.RevisionNumber(), Held: held, Words: words}, nil
}

// AppendEvidence adds one judgment or observation to the record.
func (r *Record) AppendEvidence(result EvidenceResult) error {
	result.SchemaVersion, result.ProductID, result.Kind = EvidenceSchemaVersion, r.productID, EvidenceResultKind
	observed := result.Of.Kind == artifact.EvidenceOutside
	if result.At.IsZero() || result.DocumentID == "" || result.Passage == "" || result.Entry == "" || result.Words == "" ||
		!observed && result.Of.Kind != artifact.EvidenceJudgment || observed != (result.Role != "") || observed != (result.Read != "") {
		return fmt.Errorf("a result of evidence needs a time, a document, a passage, an entry and words, and an observation the role and the read it rests on: %+v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if len(encoded) >= maxRecordLineBytes {
		return fmt.Errorf("the result of %s is %d bytes, and a line may be %d", result.Entry, len(encoded), maxRecordLineBytes)
	}
	return r.appendLine(result.At, encoded)
}

// EvidenceResults returns every judgment and observation recorded, oldest first.
func (r *Record) EvidenceResults() ([]EvidenceResult, error) {
	var results []EvidenceResult
	err := r.eachLine(func(raw []byte) {
		var result EvidenceResult
		if json.Unmarshal(raw, &result) == nil && result.Kind == EvidenceResultKind &&
			result.SchemaVersion == EvidenceSchemaVersion && result.ProductID == r.productID {
			results = append(results, result)
		}
	})
	sort.SliceStable(results, func(i, j int) bool { return results[i].At.Before(results[j].At) })
	return results, err
}
