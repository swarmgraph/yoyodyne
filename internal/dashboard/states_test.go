package dashboard

// The picture behind "What the states mean" (assets/states.svg) against the read
// model's list of states, details and moves, both ways, and its colours against
// the page's own (docs/designs/every-work-item-and-its-state.md, under "The
// state diagram, and keeping it true").

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

func statesPicture(t *testing.T) string {
	t.Helper()
	read, err := os.ReadFile(filepath.Join("assets", "states.svg"))
	if err != nil {
		t.Fatal(err)
	}
	return string(read)
}

// pictureProblems is every way the picture and the list differ: a state, a
// detail or a move the picture does not show exactly once, one it shows that the
// list does not have, a detail outside its state's box, and a box or an arrow
// that says nothing of what it shows.
func pictureProblems(picture string, states []readmodel.WorkItemState, moves []readmodel.WorkItemMove) []string {
	var problems []string
	want := map[string]bool{}
	for _, state := range states {
		want["state "+string(state.Key)] = true
		for _, detail := range state.Details {
			want["detail "+string(state.Key)+"/"+string(detail.Key)] = true
		}
	}
	for _, move := range moves {
		want["move "+string(move.Key)] = true
	}
	shown := map[string]int{}
	type element struct{ state, details, moves string }
	open := []element{{}}
	decoder := xml.NewDecoder(strings.NewReader(picture))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return append(problems, "the picture does not read: "+err.Error())
		}
		switch token := token.(type) {
		case xml.StartElement:
			at, class := open[len(open)-1], ""
			for _, attribute := range token.Attr {
				switch attribute.Name.Local {
				case "class":
					class = attribute.Value
				case "data-state":
					at.state = attribute.Value
					shown["state "+at.state]++
				case "data-details":
					at.details = attribute.Value
					for _, key := range strings.Fields(at.details) {
						shown["detail "+at.state+"/"+key]++
					}
				case "data-moves":
					at.moves = attribute.Value
					for _, key := range strings.Fields(at.moves) {
						shown["move "+key]++
					}
				}
			}
			if class == "a" && at.moves == "" {
				problems = append(problems, "an arrow is marked with no move")
			}
			if class == "detail" && at.state != "" && at.details == "" {
				problems = append(problems, "a box in "+at.state+" is marked with no detail")
			}
			open = append(open, at)
		case xml.EndElement:
			open = open[:len(open)-1]
		}
	}
	for key := range want {
		if shown[key] != 1 {
			problems = append(problems, fmt.Sprintf("the picture shows %s %d times, want once", key, shown[key]))
		}
	}
	for key := range shown {
		if !want[key] {
			problems = append(problems, "the picture shows "+key+", which the list does not have")
		}
	}
	slices.Sort(problems)
	return problems
}

func TestThePictureShowsEveryStateDetailAndMoveOfTheList(t *testing.T) {
	t.Parallel()
	for _, problem := range pictureProblems(statesPicture(t), readmodel.WorkItemStates(), readmodel.WorkItemMoves()) {
		t.Error(problem)
	}
}

// Whatever is taken out of the picture, or out of the list, is found.
func TestAPictureThatDiffersFromTheListIsFound(t *testing.T) {
	t.Parallel()
	picture, states, moves := statesPicture(t), readmodel.WorkItemStates(), readmodel.WorkItemMoves()
	for at, move := range moves {
		mark := regexp.MustCompile(`(data-moves="[^"]*)\b` + string(move.Key) + `( |")`)
		if found := pictureProblems(mark.ReplaceAllString(picture, "$1$2"), states, moves); len(found) == 0 {
			t.Errorf("the picture without the move %s is not found", move.Key)
		}
		if found := pictureProblems(picture, states, slices.Delete(slices.Clone(moves), at, at+1)); len(found) != 1 {
			t.Errorf("the picture showing %s, which the list lacks, gave %v", move.Key, found)
		}
	}
	for at, state := range states {
		if found := pictureProblems(picture, slices.Delete(slices.Clone(states), at, at+1), moves); len(found) != 1+len(state.Details) {
			t.Errorf("the picture showing %s, which the list lacks, gave %v", state.Key, found)
		}
		if found := pictureProblems(strings.Replace(picture, `data-state="`+string(state.Key)+`"`, "", 1), states, moves); len(found) == 0 {
			t.Errorf("the picture without the state %s is not found", state.Key)
		}
		for _, detail := range state.Details {
			mark := regexp.MustCompile(`(data-details="[^"]*)\b` + string(detail.Key) + `( |")`)
			if found := pictureProblems(mark.ReplaceAllString(picture, "$1$2"), states, moves); len(found) == 0 {
				t.Errorf("the picture without the detail %s is not found", detail.Key)
			}
		}
	}
	unmarked := strings.Replace(picture, `<g data-moves="stops">`, "<g>", 1)
	if found := pictureProblems(unmarked, states, moves); len(found) != 2 {
		t.Errorf("an arrow with no mark gave %v", found)
	}
}

// The picture is a file of its own, which takes no colour from the page, so it
// names the page's colours again and these have to agree in both schemes.
func TestThePictureUsesThePagesColours(t *testing.T) {
	t.Parallel()
	picture := statesPicture(t)
	light, dark, _ := dashboardStyle(t)
	blocks := regexp.MustCompile(`:root \{([^}]*)\}`).FindAllStringSubmatch(picture, -1)
	if len(blocks) != 2 {
		t.Fatalf("the picture has %d blocks of colours, want light and dark", len(blocks))
	}
	rest := picture
	for at, scheme := range []map[string]string{light, dark} {
		named := styleDeclaration.FindAllStringSubmatch(blocks[at][1], -1)
		if len(named) == 0 {
			t.Fatal("the picture names no colour")
		}
		for _, each := range named {
			if scheme[each[1]] != strings.TrimSpace(each[2]) {
				t.Errorf("the picture's %s is %s, and the page's is %s", each[1], each[2], scheme[each[1]])
			}
		}
		rest = strings.Replace(rest, blocks[at][0], "", 1)
	}
	if written := writtenColour.FindAllString(rest, -1); len(written) != 0 {
		t.Errorf("the picture writes the colours %v by themselves", written)
	}
	for _, each := range regexp.MustCompile(`var\((--[\w-]+)\)`).FindAllStringSubmatch(rest, -1) {
		if !strings.Contains(blocks[0][1], each[1]+":") || !strings.Contains(blocks[1][1], each[1]+":") {
			t.Errorf("the picture uses %s and does not name it in both schemes", each[1])
		}
	}
}
