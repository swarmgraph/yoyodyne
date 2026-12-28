package cli

import (
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// conversationContradictions reads, for the line at the top of every turn,
// the documents found contradicting another document: the documents in force
// and the active invariants at repository, as loadDocumentMap lists them, and
// the record of document checks in the state folder. A state folder that
// cannot be named has no record, so nothing is said.
func conversationContradictions(repository string, product config.Product, stateRoot string) func() ([]doccoverage.ContradictedDocument, error) {
	if stateRoot == "" {
		return nil
	}
	return func() ([]doccoverage.ContradictedDocument, error) {
		set, err := artifactStore(repository, product).Load()
		if err != nil {
			return nil, err
		}
		invariants, err := documentInvariants(repository, product)
		if err != nil {
			return nil, err
		}
		record, err := doccheck.NewRecord(stateRoot, product.ID)
		if err != nil {
			return nil, err
		}
		return doccheck.Contradicted(doccoverage.Documents(set, invariants), record)
	}
}
