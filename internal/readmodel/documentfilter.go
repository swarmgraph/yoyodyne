package readmodel

// The filter on the documents, the same beside a document and on the Design
// Documents list: which documents are planned, partly built, built, not stated,
// disagree with another or are behind the code, how many each is, and which
// match what is chosen. It is worked out here from the labels both pages show,
// so neither page counts or matches anything of its own.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// DocumentFilter is what the filter offers and, where Shown is not empty,
// which documents match. Says is the line both pages show.
type DocumentFilter struct {
	Commit  string                 `json:"commit"`
	Choices []DocumentFilterChoice `json:"choices"`
	// Shown is the choices in force, in the order offered.
	Shown []doccoverage.LabelState `json:"shown"`
	// Matches are the documents that match, by id, and Unread those whose mark
	// for how much is built could not be read, which are never hidden for it
	// and are not counted.
	Matches []string `json:"matches"`
	Unread  []string `json:"unread,omitempty"`
	Total   int      `json:"total"`
	Says    string   `json:"says"`
}

// DocumentFilterChoice is one choice: its label's words and how many documents
// have it. Narrows says it narrows what the others show rather than adding to
// it.
type DocumentFilterChoice struct {
	State   doccoverage.LabelState `json:"state"`
	Says    string                 `json:"says"`
	Count   int                    `json:"count"`
	Narrows bool                   `json:"narrows,omitempty"`
}

// documentFilterChoices is what the filter offers, in order.
func documentFilterChoices() []DocumentFilterChoice {
	return []DocumentFilterChoice{
		{State: doccoverage.LabelPlanned, Says: "Planned"},
		{State: doccoverage.LabelPartly, Says: "Partly built"},
		{State: doccoverage.LabelBuilt, Says: "Built"},
		{State: doccoverage.LabelNotStated, Says: "Not stated"},
		{State: doccoverage.LabelDisagrees, Says: "Disagrees with another document", Narrows: true},
		{State: doccoverage.LabelBehind, Says: "Behind the code", Narrows: true},
	}
}

// FilterDocuments is the filter over the reading's tree for the choices shown
// names, separated by commas; a name that is no choice is left out. A document
// matches where it has one of the chosen marks for how much is built, or none
// is chosen, and every chosen label that narrows.
func FilterDocuments(reading DesignDocuments, shown string) DocumentFilter {
	filter := DocumentFilter{Commit: reading.Commit, Choices: documentFilterChoices(), Shown: []doccoverage.LabelState{}, Matches: []string{}, Total: len(reading.Tree)}
	asked := strings.Split(shown, ",")
	var marks, narrow []string
	chosen := map[doccoverage.LabelState]bool{}
	for _, choice := range filter.Choices {
		if !slices.Contains(asked, string(choice.State)) {
			continue
		}
		chosen[choice.State] = true
		filter.Shown = append(filter.Shown, choice.State)
		if choice.Narrows {
			narrow = append(narrow, choice.Says)
		} else {
			marks = append(marks, choice.Says)
		}
	}
	for _, line := range reading.Tree {
		has := map[doccoverage.LabelState]bool{}
		for _, label := range line.Labels {
			has[label.State] = true
		}
		marked, narrowed := len(marks) == 0, true
		for at := range filter.Choices {
			choice := &filter.Choices[at]
			switch {
			case has[choice.State]:
				choice.Count++
				marked = marked || !choice.Narrows && chosen[choice.State]
			case choice.Narrows && chosen[choice.State]:
				narrowed = false
			}
		}
		switch {
		case !narrowed || len(filter.Shown) == 0:
		case has[doccoverage.LabelNotRead] && len(marks) > 0:
			filter.Unread = append(filter.Unread, line.ID)
		case marked:
			filter.Matches = append(filter.Matches, line.ID)
		}
	}
	if len(filter.Shown) == 0 {
		filter.Says = fmt.Sprintf("Every document: %d", filter.Total)
		return filter
	}
	both := narrow
	if len(marks) > 0 {
		both = append([]string{strings.Join(marks, " or ")}, narrow...)
	}
	filter.Says = fmt.Sprintf("%s: %d of %d", strings.Join(both, ", and "), len(filter.Matches), filter.Total)
	if len(filter.Matches) == 0 {
		filter.Says += ". No document matches"
	}
	if unread := len(filter.Unread); unread > 0 {
		filter.Says += fmt.Sprintf(". How much is built could not be read for %d more, so %s shown too", unread, plural(unread, "it is", "they are"))
	}
	return filter
}

// Holds says a document is shown by the filter: it matches, it could not be
// told, or nothing is chosen.
func (f DocumentFilter) Holds(id string) bool {
	return len(f.Shown) == 0 || slices.Contains(f.Matches, id) || slices.Contains(f.Unread, id)
}
