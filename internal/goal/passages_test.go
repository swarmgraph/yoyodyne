package goal

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Only the newest line for each passage counts, and only the ten passages
// named most recently, whatever else the notes hold.
func TestAnItemServesTheTenPassagesNamedMostRecently(t *testing.T) {
	t.Parallel()

	notes := []string{"Admitted by the Lead Product Manager.", Note("Lend tools.")}
	for number := range 12 {
		notes = append(notes, ServedPassage{Document: "lending", Passage: fmt.Sprintf("p0.%d", number), Revision: 3}.Note())
	}
	// Naming the oldest again at a later revision makes it the newest.
	notes = append(notes, "", "  "+ServedPassage{Document: "lending", Passage: "p0.0", Revision: 4}.Note()+"  ",
		"Serves passage: lending p0.1", "It Serves passage: lending p0.1 at revision 9", "Serves passage: lending p0.1 at revision 9, or so")

	serving := PassagesIn(strings.Join(notes, "\n"))
	if len(serving) != MaxServedPassages || serving[0] != (ServedPassage{Document: "lending", Passage: "p0.0", Revision: 4}) {
		t.Fatalf("PassagesIn() = %+v, want ten with p0.0 at revision 4 first", serving)
	}
	for number := range 12 {
		counted := slices.ContainsFunc(serving, ServedPassage{Document: "lending", Passage: fmt.Sprintf("p0.%d", number)}.Same)
		if want := number != 1 && number != 2; counted != want {
			t.Errorf("p0.%d counted = %t, want %t", number, counted, want)
		}
	}
	if served := PassagesIn("Goal served: Lend tools."); served != nil {
		t.Errorf("an item naming no passage serves %+v", served)
	}
}
