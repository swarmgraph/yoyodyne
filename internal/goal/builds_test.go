package goal

import (
	"slices"
	"strings"
	"testing"
)

// The newest line for a document decides, so a link ended and named again
// counts, and the answer that an item builds nothing ends no link.
func TestTheNewestLineDecidesWhichDocumentsAnItemBuilds(t *testing.T) {
	t.Parallel()

	lending, borrowing := BuiltDocument{Document: "lending", Revision: 3}, BuiltDocument{Document: "borrowing"}
	again := BuiltDocument{Document: "lending", Revision: 4}
	for name, test := range map[string]struct {
		lines []string
		want  []BuiltDocument
		held  bool
	}{
		"nothing said":              {[]string{"Goal served: Lend tools."}, nil, false},
		"two documents":             {[]string{lending.Note(), borrowing.Note()}, []BuiltDocument{borrowing, lending}, true},
		"ended":                     {[]string{lending.Note(), lending.EndedNote()}, nil, true},
		"ended and named again":     {[]string{lending.Note(), lending.EndedNote(), again.Note()}, []BuiltDocument{again}, true},
		"named at a later revision": {[]string{lending.Note(), "  " + again.Note() + "  "}, []BuiltDocument{again}, true},
		"builds nothing":            {[]string{BuildsNothing}, nil, true},
		"named after nothing":       {[]string{BuildsNothing, lending.Note()}, []BuiltDocument{lending}, true},
		"not the lines":             {[]string{"It Builds document: lending at revision 3", "Builds document: lending", "Builds no document yet", "No longer builds document: lending at revision 3"}, nil, false},
	} {
		notes := strings.Join(test.lines, "\n")
		if got := BuildsIn(notes); !slices.Equal(got, test.want) {
			t.Errorf("%s: BuildsIn() = %+v, want %+v", name, got, test.want)
		}
		if got := HoldsBuildsLine(notes); got != test.held {
			t.Errorf("%s: HoldsBuildsLine() = %t, want %t", name, got, test.held)
		}
	}
}
