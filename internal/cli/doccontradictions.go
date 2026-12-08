package cli

import (
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// conversationContradictions reads, for the line at the top of every turn,
// the documents found contradicting another document in the document tree:
// the documents in force at repository and the record of document checks in
// the state folder. A state folder that cannot be named has no record, so
// nothing is said.
func conversationContradictions(repository string, product config.Product, stateRoot string) func() ([]doccoverage.ContradictedDocument, error) {
	if stateRoot == "" {
		return nil
	}
	return func() ([]doccoverage.ContradictedDocument, error) {
		set, err := artifactStore(repository, product).Load()
		if err != nil {
			return nil, err
		}
		record, err := doccheck.NewRecord(stateRoot, product.ID)
		if err != nil {
			return nil, err
		}
		return doccheck.Contradicted(doccoverage.Documents(set, invariant.Set{}), record)
	}
}
