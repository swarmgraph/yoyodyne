package artifact

import "testing"

// A document is named by its path, by its file name, or by an identifier prose
// does not write — three or more words, or a digit among them — and an
// identifier of one or two words written alone is the ordinary word it also is.
func TestADocumentIsNamedInAFormProseDoesNotProduce(t *testing.T) {
	t.Parallel()

	document := Artifact{ID: "artifact-contract", Path: "docs/designs/artifact-contract.md"}
	long := Artifact{ID: "v1-harness-design", Path: "docs/designs/v1-harness-design.md"}
	threeWords := Artifact{ID: "portable-agent-configuration", Path: "docs/designs/portable-agent-configuration.md"}
	brief := Artifact{ID: "brief", Path: "docs/product/brief.md"}
	dashboard := Artifact{ID: "dashboard", Path: "docs/parts/dashboard.md"}
	followUps := Artifact{ID: "follow-ups", Path: "docs/designs/follow-ups.md"}
	for name, test := range map[string]struct {
		text     string
		document Artifact
		want     bool
	}{
		"path":                        {"Amend docs/designs/artifact-contract.md today", document, true},
		"file name":                   {"Amend artifact-contract.md today", document, true},
		"file name after a folder":    {"see designs/artifact-contract.md", document, true},
		"file name inside a longer":   {"see old-artifact-contract.md", document, false},
		"two-word identifier":         {"Amend the artifact-contract design", document, false},
		"two-word identifier alone":   {"artifact-contract", document, false},
		"identifier with a digit":     {"Amend the v1-harness-design", long, true},
		"three-word identifier":       {"Amend portable-agent-configuration.", threeWords, true},
		"three words inside a longer": {"see portable-agent-configuration-notes", threeWords, false},
		"three words, underscore":     {"portable-agent-configuration_v2", threeWords, false},
		"three words, second":         {"portable-agent-configuration-notes and (portable-agent-configuration)", threeWords, true},
		"ordinary word brief":         {"Write a brief note on the stall", brief, false},
		"brief by path":               {"Amend docs/product/brief.md", brief, true},
		"ordinary word dashboard":     {"Rule on what the dashboard shows", dashboard, false},
		"dashboard by file name":      {"Correct dashboard.md where it is wrong", dashboard, true},
		"ordinary word follow-ups":    {"File follow-ups for anything left", followUps, false},
		"follow-ups by path":          {"Amend docs/designs/follow-ups.md", followUps, true},
		"empty identifier":            {"anything at all", Artifact{}, false},
		"other document":              {"Amend the v1-harness-design", document, false},
		"other document by file name": {"Amend v1-harness-design.md", document, false},
	} {
		if got := test.document.NamedIn(test.text); got != test.want {
			t.Errorf("%s: NamedIn(%q) = %v, want %v", name, test.text, got, test.want)
		}
	}
}
