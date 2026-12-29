package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Lead Product Manager judges what the person using the result needs, and
// the reviewer reports what would confuse that person without sending the change
// back for it. Both the copies this repository's roles read and the copies a new
// project is given have to say so.
func TestPersonasJudgeWhatAPersonNeeds(t *testing.T) {
	t.Parallel()

	required := map[string][]string{
		"product-manager.md": {
			"## Judging what a person needs - Read a request for what the person is trying to do, and not only for the words they used.",
			"arriving, choosing one thing and then another, coming back later, finding nothing there, finding a great deal there, something failing, a small screen, and the keyboard.",
			"Decide the obvious gaps yourself. Write each on the item as your decision, with a condition for it, and report it.",
			"A new thing they did not ask for is still new scope.",
			"Ask only where two sensible answers would lead to different products.",
			`Do not invent scope the human did not ask for, and do not quietly drop scope they did. Deciding what makes the thing they asked for work for the person using it is not inventing scope: see "Judging what a person needs" above.`,
		},
		"reviewer.md": {
			"where the change alters something a person uses, walk through using it.",
			"say so in a report addressed to the Lead Product Manager (`\"for\": \"product-manager\"`), naming the step and what the person would see.",
			"That report is not a finding, not even one marked `out_of_scope`",
			"It never sends a change back, never holds an approval, and never costs a review round.",
			"A broken standing goal, a contradicted document, or an unmet condition is still a finding",
		},
	}
	for _, directory := range []string{
		filepath.Join("builtin", "v1", bundlePersonaDirectory),
		filepath.Join("..", "..", ".yoyodyne", "personas"),
	} {
		for name, passages := range required {
			path := filepath.Join(directory, name)
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read persona: %v", err)
			}
			text := strings.Join(strings.Fields(string(content)), " ")
			for _, passage := range passages {
				if !strings.Contains(text, passage) {
					t.Errorf("%s does not say %q", path, passage)
				}
			}
		}
	}
}
