package drawing

import (
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// The steps of a run, drawn by the same arrangement as the roles: each step is a
// box, and where its outcomes lead are its arrows.

const stepsTitle = "The steps of a run"

// StepsText is the steps in words: what holds of them all, each step with where
// every outcome goes, the ends, and what is said below them.
func StepsText(steps readmodel.RunSteps) string {
	var out strings.Builder
	out.WriteString(strings.Join(overSteps(steps), "\n") + "\n")
	for _, box := range slices.Concat(steps.Rows...) {
		out.WriteString("\n" + headingOf(box) + "\n")
		for _, line := range append(facts(box), movesFrom(steps, box.ID)...) {
			out.WriteString("  " + line + "\n")
		}
	}
	if len(steps.Under) > 0 {
		out.WriteString("\n" + strings.Join(steps.Under, "\n") + "\n")
	}
	return out.String()
}

// StepsSVG is the steps as one file that stands alone, in the wide arrangement.
func StepsSVG(steps readmodel.RunSteps) string {
	return asSVG(stepsTitle, inRows(stepRows(steps), stepArrows(steps), overSteps(steps), steps.Under), allWords)
}

// StepsNarrowSVG is the same picture in one column.
func StepsNarrowSVG(steps readmodel.RunSteps) string {
	return asSVG(stepsTitle, inColumn(slices.Concat(steps.Rows...), stepArrows(steps), overSteps(steps), steps.Under), allWords)
}

// PageSteps is the steps as the Workflow page shows them. The two arrangements
// hold no box where the steps could not be read, which Notes says.
type PageSteps struct {
	Title  string   `json:"title"`
	Notes  []string `json:"notes"`
	Wide   Sheet    `json:"wide"`
	Narrow Sheet    `json:"narrow"`
	Under  []string `json:"under"`
	// Outline is what `yoyo workflow draw run` prints.
	Outline string `json:"outline"`
}

func stepsForPage(steps readmodel.RunSteps) PageSteps {
	page := PageSteps{Title: stepsTitle, Notes: append([]string{}, steps.Notes...), Under: append([]string{}, steps.Under...), Outline: StepsText(steps),
		Wide:   sheetOf(inRows(stepRows(steps), stepArrows(steps), nil, nil)),
		Narrow: sheetOf(inColumn(slices.Concat(steps.Rows...), stepArrows(steps), nil, nil))}
	for _, sheet := range []*Sheet{&page.Wide, &page.Narrow} {
		for i := range sheet.Boxes {
			box := &sheet.Boxes[i]
			box.Says = strings.ReplaceAll(strings.Join(append([]string{box.Says}, movesFrom(steps, box.ID)...), ". "), "..", ".")
		}
	}
	return page
}

func overSteps(steps readmodel.RunSteps) []string {
	return append([]string{stepsTitle}, steps.Notes...)
}

func movesFrom(steps readmodel.RunSteps, box string) []string {
	var said []string
	for _, move := range steps.Moves {
		if move.From == box {
			said = append(said, move.Goes+": "+move.When)
		}
	}
	return said
}

// stepRows is the rows with none wider than the picture of the roles has.
func stepRows(steps readmodel.RunSteps) [][]readmodel.PictureBox {
	var rows [][]readmodel.PictureBox
	for _, row := range steps.Rows {
		rows = slices.AppendSeq(rows, slices.Chunk(row, perRow))
	}
	return rows
}

// stepArrows is one arrow for each pair of boxes a run passes between.
func stepArrows(steps readmodel.RunSteps) []placedArrow {
	var arrows []placedArrow
	for _, move := range steps.Moves {
		at := slices.IndexFunc(arrows, func(a placedArrow) bool { return a.from == move.From && a.to == move.To })
		if at < 0 {
			at = len(arrows)
			arrows = append(arrows, placedArrow{from: move.From, to: move.To, lead: move.Goes})
		}
		arrows[at].ids = append(arrows[at].ids, move.ID)
		arrows[at].words = append(arrows[at].words, move.When)
	}
	return arrows
}

func allWords(arrow placedArrow) string { return arrow.lead + ":\n" + strings.Join(arrow.words, "\n") }
