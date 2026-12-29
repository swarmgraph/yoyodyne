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

// The newest line of either kind decides for each passage, and one the item no
// longer serves gives its place to the next.
func TestAnEndedPassageIsNotServedUntilNamedAgain(t *testing.T) {
	t.Parallel()

	passage := func(number int) ServedPassage {
		return ServedPassage{Document: "lending", Passage: fmt.Sprintf("p0.%d", number), Revision: 3}
	}
	var notes string
	for number := range 11 {
		notes += passage(number).Note() + "\n"
	}
	if slices.Contains(PassagesIn(notes), passage(0)) {
		t.Fatal("the eleventh passage counted before one was ended")
	}
	ended := notes + passage(5).EndedNote() + "\n"
	serving := PassagesIn(ended)
	if len(serving) != MaxServedPassages || !slices.Contains(serving, passage(0)) || slices.Contains(serving, passage(5)) {
		t.Errorf("with p0.5 ended, PassagesIn() = %+v, want the ten others", serving)
	}
	if !PassageEnded(ended, "lending", "p0.5") || PassageEnded(ended, "lending", "p0.4") || PassageEnded(ended, "borrowing", "p0.5") {
		t.Error("only p0.5 of lending is ended")
	}
	again := ended + passage(5).Note()
	if serving := PassagesIn(again); serving[0] != passage(5) || PassageEnded(again, "lending", "p0.5") {
		t.Errorf("named again after its ending, PassagesIn() = %+v, want p0.5 first", serving)
	}
	for _, written := range []string{"It No longer serves passage: lending p0.4", "No longer serves passage: lending p0.4 at revision 3", "No longer serves passage: lending"} {
		if HoldsPassageLine(written) {
			t.Errorf("%q was read as a passage line", written)
		}
	}
	// Text holding both lines for one passage serves nothing and still holds them.
	if both := passage(1).Note() + "\n" + passage(1).EndedNote(); PassagesIn(both) != nil || !HoldsPassageLine(both) {
		t.Error("text holding a link and its ending was read as holding no passage line")
	}
}
