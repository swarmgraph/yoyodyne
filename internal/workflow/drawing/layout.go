package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// The wide arrangement. Boxes stand in rows, and every arrow runs in the gaps
// between rows, where it has a level stretch with its words above it, or beside
// all the boxes, where it has a channel to itself. So no arrow crosses a box, no
// two lie on each other, and no two sets of words touch:
//
//   - A box's width is a whole number of steps, and its arrows leave and arrive
//     a step or more apart. Arrows on the lower side of a row stand on whole
//     steps and arrows on the upper side of the next on half steps, so two
//     upright lines in one gap are never in the same place.
//   - Each gap is divided into bands. Arrows share a band only where neither
//     their lines nor their words overlap.
const (
	step        = 12
	boxGap      = 48
	leastWidth  = 288
	perRow      = 4
	margin      = 24
	padding     = 10
	lineHeight  = 17
	gapPadding  = 18
	labelWidth  = 260
	labelIndent = 8
	mostWords   = 3
)

type point struct{ x, y int }

type rect struct{ x, y, w, h int }

// textLine is one line of words, or part of one where it was too long for its
// place. more marks each part after the first.
type textLine struct {
	words string
	kind  textKind
	more  bool
	at    point
}

type textKind string

const (
	heading textKind = "heading"
	strong  textKind = "strong"
	plain   textKind = "plain"
)

type placedBox struct {
	box   readmodel.PictureBox
	area  rect
	lines []textLine
}

// placedArrow is every handoff from one box to another, drawn as one line.
type placedArrow struct {
	from, to string
	// lead is where the arrow goes, in words that stand before the rest.
	lead  string
	ids   []string
	words []string
	path  []point
	label rect
	lines []textLine
}

type layout struct {
	width, height int
	lines         []textLine
	boxes         []placedBox
	arrows        []placedArrow
}

// level is one stretch of an arrow along a gap, before it is given a height.
type level struct {
	arrow  *placedArrow
	x1, x2 int
	// at is where in the arrow's path the stretch starts.
	at      int
	labeled bool
	low     int
	high    int
	band    int
}

// arrange is the wide arrangement. headed is whether the title and the notes
// stand over the boxes, as they do in a file that stands alone.
func arrange(picture readmodel.WorkflowPicture, headed bool) layout {
	var said []string
	if headed {
		said = above(picture)
	}
	return inRows(rowsOf(picture.Boxes), combined(picture.Handoffs), said, nil)
}

// inRows places boxes that already stand in rows, and the arrows between them.
// said stands over the boxes, its first line as a heading, and under stands
// below them; either may be empty.
func inRows(rows [][]readmodel.PictureBox, arrows []placedArrow, said, under []string) layout {
	rowOf, columnOf := map[string]int{}, map[string]int{}
	columns := 0
	for i, row := range rows {
		columns = max(columns, len(row))
		for j, box := range row {
			rowOf[box.ID] = i
			// Twice the column, so that a shorter row can stand in the middle.
			columnOf[box.ID] = 2*j - len(row)
		}
	}

	// Which side of its box each end of an arrow is on decides how wide every
	// box has to be.
	type side struct {
		box   string
		lower bool
	}
	type end struct {
		arrow *placedArrow
		start bool
	}
	ends := map[side][]end{}
	for i := range arrows {
		arrow := &arrows[i]
		from, to := rowOf[arrow.from], rowOf[arrow.to]
		ends[side{arrow.from, from <= to}] = append(ends[side{arrow.from, from <= to}], end{arrow, true})
		ends[side{arrow.to, from >= to}] = append(ends[side{arrow.to, from >= to}], end{arrow, false})
	}
	width := leastWidth
	for _, side := range ends {
		width = max(width, step*(len(side)+1))
	}
	// Half the distance from one box to the next is a whole number of steps.
	pitch := (width + boxGap + 2*step - 1) / (2 * step) * (2 * step)
	width = pitch - boxGap
	xOf := func(id string) int { return margin/step*step + (columns+columnOf[id])*pitch/2 }
	right := margin + columns*pitch

	placed := layout{width: right}
	port := map[end]int{}
	for side, list := range ends {
		other := func(e end) int {
			if e.start {
				return xOf(e.arrow.to)
			}
			return xOf(e.arrow.from)
		}
		slices.SortStableFunc(list, func(a, b end) int { return cmp.Compare(other(a), other(b)) })
		apart := width / step / (len(list) + 1)
		for i, e := range list {
			port[e] = xOf(side.box) + step*apart*(i+1)
			if !side.lower {
				port[e] += step / 2
			}
		}
	}

	gaps := make([][]*level, len(rows))
	stretch := func(gap int, arrow *placedArrow, at, x1, x2 int, labeled bool) {
		l := &level{arrow: arrow, x1: x1, x2: x2, at: at, labeled: labeled, low: min(x1, x2), high: max(x1, x2)}
		if labeled {
			arrow.label.x = max(margin, min(l.low+labelIndent, right-arrow.label.w))
			l.low, l.high = min(l.low, arrow.label.x), max(l.high, arrow.label.x+arrow.label.w)
		}
		gaps[gap] = append(gaps[gap], l)
	}
	channels := 0
	for i := range arrows {
		arrow := &arrows[i]
		arrow.lines, arrow.label.w = labelOf(*arrow)
		arrow.label.h = lineHeight * len(arrow.lines)
		from, to := rowOf[arrow.from], rowOf[arrow.to]
		out, in := port[end{arrow, true}], port[end{arrow, false}]
		leaves, arrives := from, to-1
		if from > to {
			leaves, arrives = from-1, to
		} else if from == to {
			arrives = to
		}
		if leaves == arrives {
			arrow.path = []point{{out, 0}, {out, 0}, {in, 0}, {in, 0}}
			stretch(leaves, arrow, 1, out, in, true)
			continue
		}
		channels++
		beside := right + step*channels
		arrow.path = []point{{out, 0}, {out, 0}, {beside, 0}, {beside, 0}, {in, 0}, {in, 0}}
		stretch(leaves, arrow, 1, out, beside, true)
		stretch(arrives, arrow, 3, beside, in, false)
		placed.width = max(placed.width, beside)
	}
	placed.width += margin

	y := margin
	if len(said) > 0 {
		placed.lines, y = headLines(said, margin, placed.width-2*margin)
	}

	top, bottom := make([]int, len(rows)), make([]int, len(rows))
	for i, row := range rows {
		top[i] = y
		tallest := 0
		first := len(placed.boxes)
		for _, box := range row {
			made := placedBox{box: box, area: rect{xOf(box.ID), y, width, 0}, lines: boxLines(box, width-2*padding)}
			for j := range made.lines {
				made.lines[j].at = point{made.area.x + padding, y + padding + lineHeight*(j+1) - 4}
			}
			tallest = max(tallest, 2*padding+lineHeight*len(made.lines))
			placed.boxes = append(placed.boxes, made)
		}
		for j := first; j < len(placed.boxes); j++ {
			placed.boxes[j].area.h = tallest
		}
		bottom[i] = y + tallest
		y = bands(gaps[i], bottom[i]+gapPadding) + gapPadding
	}
	y = placed.footLines(under, y, margin, placed.width-2*margin)
	placed.height = y + margin

	for i := range arrows {
		arrow := &arrows[i]
		from, to := rowOf[arrow.from], rowOf[arrow.to]
		first, last := &arrow.path[0], &arrow.path[len(arrow.path)-1]
		first.y, last.y = bottom[from], top[to]
		if from > to {
			first.y = top[from]
		}
		if from >= to {
			last.y = bottom[to]
		}
	}
	placed.arrows = arrows
	return placed
}

// headLines is what stands over the boxes, from a margin down, and where the
// boxes may start.
func headLines(said []string, margin, width int) ([]textLine, int) {
	y := margin
	lines := append(wrap(textLine{words: said[0], kind: heading}, width), wrapAll(said[1:], width)...)
	for i := range lines {
		y += lineHeight + 2
		lines[i].at = point{margin, y}
	}
	return lines, y + gapPadding
}

// footLines adds what stands below the boxes, from y down, and returns where it
// ends.
func (l *layout) footLines(under []string, y, margin, width int) int {
	for _, line := range wrapAll(under, width) {
		y += lineHeight + 2
		line.at = point{margin, y}
		l.lines = append(l.lines, line)
	}
	return y
}

// bands gives each stretch of a gap the first band it fits in, from y down, and
// returns where the last band ends.
func bands(levels []*level, y int) int {
	var taken [][]*level
	for _, l := range levels {
		l.band = slices.IndexFunc(taken, func(band []*level) bool {
			return !slices.ContainsFunc(band, func(other *level) bool { return l.low-step < other.high && other.low-step < l.high })
		})
		if l.band < 0 {
			l.band = len(taken)
			taken = append(taken, nil)
		}
		taken[l.band] = append(taken[l.band], l)
	}
	for _, band := range taken {
		tallest := 0
		for _, l := range band {
			if l.labeled {
				tallest = max(tallest, l.arrow.label.h)
			}
		}
		y += tallest + step
		for _, l := range band {
			l.arrow.path[l.at].y, l.arrow.path[l.at+1].y = y, y
			if !l.labeled {
				continue
			}
			label := &l.arrow.label
			label.y = y - 5 - label.h
			for i := range l.arrow.lines {
				l.arrow.lines[i].at = point{label.x + 2, label.y + lineHeight*(i+1) - 5}
				if l.arrow.lines[i].more {
					l.arrow.lines[i].at.x += labelIndent
				}
			}
		}
	}
	return y
}

// rowsOf is the boxes in the rows they stand in: the operator and the reader,
// the roles that decide, the program managers, the roles that work inside a
// run, and how a change lands.
func rowsOf(boxes []readmodel.PictureBox) [][]readmodel.PictureBox {
	kinds := make([][]readmodel.PictureBox, 5)
	for _, box := range boxes {
		at := 1
		switch {
		case box.Kind == readmodel.PictureOperator || box.Kind == readmodel.PictureReader:
			at = 0
		case box.Kind == readmodel.PictureLanding:
			at = 4
		case box.InRun:
			at = 3
		case box.Kind == readmodel.PictureProgramManager:
			at = 2
		}
		kinds[at] = append(kinds[at], box)
	}
	var rows [][]readmodel.PictureBox
	for _, kind := range kinds {
		rows = slices.AppendSeq(rows, slices.Chunk(kind, perRow))
	}
	return rows
}

// combined is one arrow for each pair of boxes work passes between, one for
// each direction, in the order the reading first names them.
func combined(handoffs []readmodel.PictureHandoff) []placedArrow {
	var arrows []placedArrow
	for _, handoff := range handoffs {
		at := slices.IndexFunc(arrows, func(a placedArrow) bool { return a.from == handoff.From && a.to == handoff.To })
		if at < 0 {
			at = len(arrows)
			arrows = append(arrows, placedArrow{from: handoff.From, to: handoff.To})
		}
		arrow := &arrows[at]
		arrow.ids = append(arrow.ids, handoff.ID)
		if !slices.Contains(arrow.words, handoff.Words) {
			arrow.words = append(arrow.words, handoff.Words)
		}
	}
	return arrows
}

// labelOf is the words beside an arrow and how wide they are: where it goes, if
// it says, and all of its words up to three, and otherwise the first two and how
// many more there are.
func labelOf(arrow placedArrow) ([]textLine, int) {
	words := shortened(arrow.words)
	if arrow.lead != "" {
		words = append([]string{arrow.lead + ":"}, words...)
	}
	lines := wrapAll(words, labelWidth-labelIndent)
	widest := 0
	for _, line := range lines {
		widest = max(widest, measure(line)+labelIndent)
	}
	return lines, widest + 4
}

func shortened(words []string) []string {
	if len(words) <= mostWords {
		return words
	}
	return append(slices.Clone(words[:mostWords-1]), fmt.Sprintf("and %d more", len(words)-mostWords+1))
}

func boxLines(box readmodel.PictureBox, width int) []textLine {
	lines := wrap(textLine{words: box.Title, kind: heading}, width)
	for _, words := range nonEmpty(box.Name, definitionOf(box), laneOf(box), box.By) {
		lines = append(lines, wrap(textLine{words: words, kind: strong}, width)...)
	}
	return append(lines, wrapAll(facts(box), width)...)
}

func wrapAll(all []string, width int) []textLine {
	var lines []textLine
	for _, words := range all {
		lines = append(lines, wrap(textLine{words: words, kind: plain}, width)...)
	}
	return lines
}

// wrap breaks words over as many lines as they need. A word too long for a line
// of its own, such as a long name, is broken and never cut.
func wrap(line textLine, width int) []textLine {
	fits := func(words string) bool { return measure(textLine{words: words, kind: line.kind}) <= width }
	var lines []string
	current := ""
	for _, word := range strings.Fields(line.words) {
		if current != "" && fits(current+" "+word) {
			current += " " + word
			continue
		}
		if current != "" {
			lines = append(lines, current)
		}
		current = ""
		for _, letter := range word {
			if current != "" && !fits(current+string(letter)) {
				lines = append(lines, current)
				current = ""
			}
			current += string(letter)
		}
	}
	lines = append(lines, current)
	wrapped := make([]textLine, len(lines))
	for i, words := range lines {
		wrapped[i] = textLine{words: words, kind: line.kind, more: i > 0}
	}
	return wrapped
}

// measure is the most room words take, in pixels. The reader's own system font
// draws them, which cannot be asked from here, so each letter is counted at the
// widest it is in the fonts the SVG names, in tenths of a percent of the size.
func measure(line textLine) int {
	total := 0
	for _, letter := range line.words {
		switch {
		case strings.ContainsRune("mwMW@%", letter), letter > unicode.MaxLatin1:
			total += 1000
		case unicode.IsUpper(letter):
			total += 800
		case strings.ContainsRune("iljtfI.,:;'|! ", letter):
			total += 400
		default:
			total += 640
		}
	}
	return (total*fontSize(line.kind) + 999) / 1000
}

func fontSize(kind textKind) int {
	if kind == heading {
		return 14
	}
	return 13
}
