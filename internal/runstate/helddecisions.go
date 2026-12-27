package runstate

// Decisions on held documents made while the writer's conversation was in the
// middle of a turn (docs/designs/held-document-decisions-made-during-a-turn.md).
// They are kept in a file of the deciding agent's own beside its conversation
// record, named <agent>.held-decisions. The name does not end in .json, so no
// reader of the conversation folder, on this build or an older one, takes it
// for a conversation, and neither conversation record changes shape. Only the
// deciding agent's session saves its file, during its own turn; every writer's
// session only reads the files, and carries a decision out onto its own record
// under its own hold.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/recordjson"
)

// MaxKeptDocumentDecisions bounds the decisions one agent's file keeps for
// writers that were mid-turn when they were made.
const MaxKeptDocumentDecisions = 16

// keptDecisionsSuffix ends the name of every file of kept decisions.
const keptDecisionsSuffix = ".held-decisions"

// keptDecisionsKind is the file as every build running at once shares it
// (docs/decisions/records-shared-across-builds.md).
var keptDecisionsKind = recordjson.Kind{Name: "the kept decisions on held documents", Version: 1}

// KeptDocumentDecision is a decision on a held revision made while its writer's
// conversation was in a turn, kept until the writer's conversation carries it
// out or the revision stops being held.
type KeptDocumentDecision struct {
	// Conversation is the writer's conversation and Write the held revision,
	// as her list named them.
	Conversation string `json:"conversation"`
	Write        string `json:"write"`
	// Artifact is the document the revision is of, so what became of it can be
	// told by name and a replacement found.
	Artifact string                  `json:"artifact,omitempty"`
	Decision DocumentReturnsDecision `json:"decision"`
}

// RecordKey is the held revision a kept decision is about, which is how a save
// finds it again among the decisions as they were read.
func (k KeptDocumentDecision) RecordKey() string { return k.Reference() }

// Reference is the held revision as her list names it.
func (k KeptDocumentDecision) Reference() string {
	return k.Conversation + "/" + k.Write
}

// Validate refuses a kept decision that does not name the revision or cannot
// be carried out.
func (k KeptDocumentDecision) Validate() error {
	if !conversationIDPattern.MatchString(k.Conversation) || !strings.HasPrefix(k.Write, "document-") {
		return fmt.Errorf("a kept decision names a held document as a conversation and a write; %q is not one", k.Reference())
	}
	return k.Decision.Validate()
}

// keptDecisionsFile is the file one agent keeps its decisions in.
type keptDecisionsFile struct {
	ProductID domain.ProductID       `json:"product_id"`
	Agent     string                 `json:"agent"`
	Decisions []KeptDocumentDecision `json:"decisions"`
}

func (f keptDecisionsFile) validate() error {
	if len(f.Decisions) > MaxKeptDocumentDecisions {
		return fmt.Errorf("%d kept decisions on held documents are recorded, limit is %d", len(f.Decisions), MaxKeptDocumentDecisions)
	}
	for i, kept := range f.Decisions {
		if err := kept.Validate(); err != nil {
			return fmt.Errorf("kept decision %d: %w", i, err)
		}
	}
	return nil
}

// KeptDecisionOn is the earliest of the given kept decisions on one held
// revision, where there is one.
func KeptDecisionOn(kept []KeptDocumentDecision, conversationID, writeID string) (KeptDocumentDecision, bool) {
	var found KeptDocumentDecision
	ok := false
	for _, decision := range kept {
		if decision.Conversation != conversationID || decision.Write != writeID {
			continue
		}
		if !ok || decision.Decision.DecidedAt.Before(found.Decision.DecidedAt) {
			found, ok = decision, true
		}
	}
	return found, ok
}

func (s *ConversationStore) keptDecisionsPath(identity ConversationIdentity) (string, error) {
	if err := identity.validate(); err != nil {
		return "", err
	}
	return filepath.Join(s.root, identity.Agent+keptDecisionsSuffix), nil
}

// KeptDecisions is what one agent's file keeps; an agent with no file keeps
// nothing.
func (s *ConversationStore) KeptDecisions(identity ConversationIdentity) ([]KeptDocumentDecision, error) {
	path, err := s.keptDecisionsPath(identity)
	if err != nil {
		return nil, err
	}
	file, _, err := s.readKeptDecisions(path, false)
	return file.Decisions, err
}

// AllKeptDecisions is every decision any agent's file keeps, earliest first.
func (s *ConversationStore) AllKeptDecisions() ([]KeptDocumentDecision, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the conversation folder for kept decisions: %w", err)
	}
	var all []KeptDocumentDecision
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, keptDecisionsSuffix) {
			continue
		}
		file, _, err := s.readKeptDecisions(filepath.Join(s.root, name), false)
		if err != nil {
			return nil, err
		}
		all = append(all, file.Decisions...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Decision.DecidedAt.Before(all[j].Decision.DecidedAt) })
	return all, nil
}

// SaveKeptDecisions replaces what one agent's file keeps, and removes the file
// once it keeps nothing. Only that agent's own session calls it, while it holds
// its own conversation. The file is written whole to a temporary file whose
// name starts with a dot and renamed into place, so a reader sees the old file
// or the new one, and no reader of the folder takes either for a conversation.
func (s *ConversationStore) SaveKeptDecisions(identity ConversationIdentity, decisions []KeptDocumentDecision) error {
	path, err := s.keptDecisionsPath(identity)
	if err != nil {
		return err
	}
	if len(decisions) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove the kept decisions of the %s: %w", identity, err)
		}
		return nil
	}
	_, kept, err := s.readKeptDecisions(path, true)
	if err != nil {
		return err
	}
	record := keptDecisionsFile{ProductID: s.productID, Agent: identity.Agent, Decisions: decisions}
	if err := record.validate(); err != nil {
		return err
	}
	encoded, err := kept.Save(record)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return fmt.Errorf("create conversation directory: %w", err)
	}
	temporary, err := os.CreateTemp(s.root, ".held-decisions-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary kept decisions: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		return errors.Join(fmt.Errorf("secure temporary kept decisions: %w", err), temporary.Close())
	}
	if _, err := temporary.Write(encoded); err != nil {
		return errors.Join(fmt.Errorf("write kept decisions: %w", err), temporary.Close())
	}
	if err := temporary.Sync(); err != nil {
		return errors.Join(fmt.Errorf("sync kept decisions: %w", err), temporary.Close())
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary kept decisions: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace kept decisions: %w", err)
	}
	return syncDirectory(s.root)
}

// readKeptDecisions reads one file of kept decisions, keeping it as written
// where it is read before a save. A file not there keeps nothing.
func (s *ConversationStore) readKeptDecisions(path string, keep bool) (keptDecisionsFile, *recordjson.Kept, error) {
	var file keptDecisionsFile
	handle, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		kept, _ := keptDecisionsKind.Load(path, nil, &file)
		return file, kept, nil
	}
	if err != nil {
		return file, nil, fmt.Errorf("open kept decisions %s: %w", path, err)
	}
	encoded, err := io.ReadAll(io.LimitReader(handle, maxEncodedStateBytes+1))
	handle.Close()
	if err != nil {
		return file, nil, fmt.Errorf("read kept decisions %s: %w", path, err)
	}
	if len(encoded) > maxEncodedStateBytes {
		return file, nil, fmt.Errorf("kept decisions %s are over %d bytes", path, maxEncodedStateBytes)
	}
	var kept *recordjson.Kept
	if keep {
		kept, err = keptDecisionsKind.Load(path, encoded, &file)
	} else {
		err = keptDecisionsKind.Decide(path, encoded, &file)
	}
	if err != nil {
		return keptDecisionsFile{}, nil, err
	}
	if file.ProductID != s.productID {
		return keptDecisionsFile{}, nil, fmt.Errorf("kept decisions %s belong to product %q, not %q", path, file.ProductID, s.productID)
	}
	if err := file.validate(); err != nil {
		return keptDecisionsFile{}, nil, fmt.Errorf("kept decisions %s: %w", path, err)
	}
	return file, kept, nil
}
