package drawing

import (
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// The one-column arrangement, for a window too narrow for the rows. The boxes
// stand under each other in the order of the reading. The arrows that leave a
// box are lines of words under it, each saying who takes the work, so no line
// runs from one box to another.
const (
	// columnWidth fits in a panel of a page 390 pixels wide, with no scroll.
	columnWidth  = 320
	columnMargin = 2
	// wordsAt is where the words of an arrow start, right of its line.
	wordsAt = 32
	lineAt  = 12
	// leastTap is the least height of anything to press.
	leastTap = 28
)

func column(picture readmodel.WorkflowPicture, headed bool) layout {
	placed := layout{width: columnWidth}
	y := columnMargin
	if headed {
		placed.lines, y = headLines(picture, columnMargin, columnWidth-2*columnMargin)
	}
	called := map[string]string{}
	for _, box := range picture.Boxes {
		called[box.ID] = box.Called
	}
	arrows := combined(picture.Handoffs)
	for _, box := range picture.Boxes {
		made := placedBox{box: box, area: rect{columnMargin, y, columnWidth - 2*columnMargin, 0}, lines: boxLines(box, columnWidth-2*columnMargin-2*padding)}
		for i := range made.lines {
			made.lines[i].at = point{made.area.x + padding, y + padding + lineHeight*(i+1) - 4}
		}
		made.area.h = 2*padding + lineHeight*len(made.lines)
		placed.boxes = append(placed.boxes, made)
		y += made.area.h
		bottom := y
		y += 4
		for _, arrow := range arrows {
			if arrow.from != box.ID {
				continue
			}
			words := "to " + called[arrow.to] + ": " + strings.Join(shortened(arrow.words), "; ")
			arrow.lines = wrap(textLine{words: words, kind: plain}, columnWidth-columnMargin-wordsAt-labelIndent)
			arrow.label = rect{wordsAt, y, columnWidth - columnMargin - wordsAt, max(leastTap, lineHeight*len(arrow.lines)+8)}
			for i := range arrow.lines {
				arrow.lines[i].at = point{wordsAt + 4, y + lineHeight*(i+1)}
			}
			middle := y + leastTap/2 - 2
			arrow.path = []point{{lineAt, bottom}, {lineAt, middle}, {wordsAt - 2, middle}}
			placed.arrows = append(placed.arrows, arrow)
			y += arrow.label.h
		}
		y += gapPadding
	}
	placed.height = y
	return placed
}
