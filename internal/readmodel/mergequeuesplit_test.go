package readmodel

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestASplitDocumentCandidateIsSaidInOrdinaryWords(t *testing.T) {
	words := invalidationWords(runstate.MergeQueueCandidateSplit)
	if words == string(runstate.MergeQueueCandidateSplit) || !strings.Contains(words, "each document is tried as a candidate of its own") {
		t.Fatalf("a split candidate is said as %q, want it said in ordinary words", words)
	}
}
