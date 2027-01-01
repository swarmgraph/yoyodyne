package drawing

import (
	_ "embed"
	"fmt"
	"html"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// style gives a picture that stands alone the named colours the dashboard's
// own style gives, for a light and a dark screen. Every rule below the names
// uses one of them, so the two can be told apart from dashboard.css only by
// what is left out, which a test holds.
//
//go:embed picture.css
var style string

// SVG is the picture as one file that stands alone, in the wide arrangement,
// with every handoff. Each box and each arrow carries the identifiers the
// reading gives it.
func SVG(picture readmodel.WorkflowPicture) string { return drawn(picture, arrange(picture, true)) }

// NarrowSVG is the same picture in one column.
func NarrowSVG(picture readmodel.WorkflowPicture) string {
	return drawn(picture, column(picture, true))
}

func drawn(picture readmodel.WorkflowPicture, placed layout) string {
	called := map[string]string{}
	for _, box := range picture.Boxes {
		called[box.ID] = box.Called
	}
	return asSVG(title, placed, func(arrow placedArrow) string {
		lines := make([]string, len(arrow.words))
		for i, words := range arrow.words {
			lines[i] = "takes from " + called[arrow.from] + ": " + words
		}
		return called[arrow.to] + "\n" + strings.Join(lines, "\n")
	})
}

// asSVG writes what has been placed. told is what a pointer resting on an
// arrow's line is told, which is everything the line stands for.
func asSVG(title string, placed layout, told func(placedArrow) string) string {
	var out strings.Builder
	say := func(format string, arguments ...any) { fmt.Fprintf(&out, format+"\n", arguments...) }
	text := func(lines []textLine) {
		for _, line := range lines {
			say(`<text class="%s" x="%d" y="%d" font-size="%d">%s</text>`, line.kind, line.at.x, line.at.y, fontSize(line.kind), html.EscapeString(line.words))
		}
	}
	say(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="group">`, placed.width, placed.height, placed.width, placed.height)
	say("<title>%s</title>", title)
	say("<style>\n%s</style>", style)
	say(`<defs><marker id="head" viewBox="0 0 8 8" refX="8" refY="4" markerWidth="8" markerHeight="8" orient="auto"><path class="head" d="M0 0L8 4L0 8z"/></marker></defs>`)
	say(`<rect class="ground" width="%d" height="%d"/>`, placed.width, placed.height)
	text(placed.lines)
	for _, arrow := range placed.arrows {
		say(`<g class="arrow" data-from="%s" data-to="%s" data-handoffs="%s">`, html.EscapeString(arrow.from), html.EscapeString(arrow.to), html.EscapeString(strings.Join(arrow.ids, " ")))
		say("<title>%s</title>", html.EscapeString(told(arrow)))
		say(`<path d="%s" marker-end="url(#head)"/>`, arrow.route())
		say("</g>")
	}
	// The words come after every line, so that none is struck through by an
	// arrow that only passes.
	for _, arrow := range placed.arrows {
		say(`<g class="label">`)
		say(`<rect class="ground" x="%d" y="%d" width="%d" height="%d"/>`, arrow.label.x, arrow.label.y, arrow.label.w, arrow.label.h)
		text(arrow.lines)
		say("</g>")
	}
	for _, box := range placed.boxes {
		say(`<g class="box" data-box="%s">`, html.EscapeString(box.box.ID))
		say(`<rect x="%d" y="%d" width="%d" height="%d" rx="8"/>`, box.area.x, box.area.y, box.area.w, box.area.h)
		text(box.lines)
		say("</g>")
	}
	say("</svg>")
	return out.String()
}

// route is the arrow's line as an SVG path.
func (a placedArrow) route() string {
	points := make([]string, len(a.path))
	for i, at := range a.path {
		points[i] = fmt.Sprintf("%d %d", at.x, at.y)
	}
	return "M" + strings.Join(points, "L")
}
