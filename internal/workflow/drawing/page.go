package drawing

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// Page is what the dashboard's Workflow page shows: the picture along each path
// it offers, in both arrangements, what opening each box says, and the whole
// outline. Every position and every word is worked out here, and the page
// places them.
type Page struct {
	DrawnFrom string     `json:"drawn_from"`
	Paths     []PagePath `json:"paths"`
	// Panels is what opening each box says, by the box's identifier. It is the
	// same whichever path is shown.
	Panels map[string]Panel `json:"panels"`
	// Outline is what `yoyo workflow draw` prints.
	Outline string `json:"outline"`
	// Steps is the steps of a run, which stand below the roles.
	Steps PageSteps `json:"steps"`
}

// PagePath is the picture along one path, with every box.
type PagePath struct {
	Name string `json:"name"`
	// Says is how many arrows the path leaves out.
	Says   string `json:"says"`
	Wide   Sheet  `json:"wide"`
	Narrow Sheet  `json:"narrow"`
}

// Sheet is one arrangement with its positions.
type Sheet struct {
	Width  int          `json:"width"`
	Height int          `json:"height"`
	Boxes  []SheetBox   `json:"boxes"`
	Arrows []SheetArrow `json:"arrows"`
}

type SheetBox struct {
	ID string `json:"id"`
	// Heading and Called name it, above its arrows and inside a sentence, and
	// Says is everything the box says, for a reader who does not see it.
	Heading string `json:"heading"`
	Called  string `json:"called"`
	Says    string `json:"says"`
	Place
}

// SheetArrow is every handoff from one box to another, drawn as one line.
type SheetArrow struct {
	ID       string   `json:"id"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Handoffs []string `json:"handoffs"`
	// Lead is where a run goes, on the arrows between its steps.
	Lead string `json:"lead,omitempty"`
	// Words is what is handed over, whole, where the label may be shortened.
	Words string `json:"words"`
	Route string `json:"route"`
	Place
}

// Place is where something stands and the lines of words in it.
type Place struct {
	X     int         `json:"x"`
	Y     int         `json:"y"`
	W     int         `json:"w"`
	H     int         `json:"h"`
	Lines []SheetLine `json:"lines"`
}

type SheetLine struct {
	Words string `json:"words"`
	Kind  string `json:"kind"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Size  int    `json:"size"`
}

// AllHandoffs is the choice that leaves nothing out.
const AllHandoffs = "All handoffs"

// ForPage is the page of a picture.
func ForPage(picture readmodel.WorkflowPicture) Page {
	page := Page{DrawnFrom: picture.DrawnFrom, Outline: Text(picture), Panels: panels(picture), Steps: stepsForPage(picture.Steps)}
	for _, name := range Offered(picture) {
		along, says, _ := Along(picture, name)
		page.Paths = append(page.Paths, PagePath{Name: name, Says: says,
			Wide: sheetOf(arrange(along, false)), Narrow: sheetOf(column(along, false))})
	}
	return page
}

// Offered is the names of the paths this picture has anything on, in the order
// of the list of handoffs, and last the choice of them all.
func Offered(picture readmodel.WorkflowPicture) []string {
	var names []string
	for _, path := range handoffs.Paths() {
		if slices.ContainsFunc(picture.Handoffs, func(h readmodel.PictureHandoff) bool { return slices.Contains(h.Paths, path) }) {
			names = append(names, string(path))
		}
	}
	return append(names, AllHandoffs)
}

// Along is the picture with every box and only the arrows of one path, by its
// name in any case, and in words how many arrows that leaves out. It is false
// where the path is not offered.
func Along(picture readmodel.WorkflowPicture, name string) (readmodel.WorkflowPicture, string, bool) {
	at := slices.IndexFunc(Offered(picture), func(offered string) bool { return strings.EqualFold(offered, strings.TrimSpace(name)) })
	if at < 0 {
		return picture, "", false
	}
	path := Offered(picture)[at]
	if path == AllHandoffs {
		return picture, "Every arrow is drawn.", true
	}
	along := picture
	along.Handoffs = slices.DeleteFunc(slices.Clone(picture.Handoffs), func(h readmodel.PictureHandoff) bool {
		return !slices.Contains(h.Paths, handoffs.Path(path))
	})
	left := len(combined(picture.Handoffs)) - len(combined(along.Handoffs))
	says := fmt.Sprintf("%d arrows are not on this path and are left out.", left)
	switch left {
	case 0:
		says = "No arrow is left out."
	case 1:
		says = "1 arrow is not on this path and is left out."
	}
	return along, says, true
}

func sheetOf(placed layout) Sheet {
	sheet := Sheet{Width: placed.width, Height: placed.height, Boxes: []SheetBox{}, Arrows: []SheetArrow{}}
	for _, box := range placed.boxes {
		sheet.Boxes = append(sheet.Boxes, SheetBox{ID: box.box.ID, Heading: headingOf(box.box), Called: box.box.Called,
			Says: strings.Join(append([]string{headingOf(box.box)}, facts(box.box)...), ". "), Place: placeOf(box.area, box.lines)})
	}
	for _, arrow := range placed.arrows {
		sheet.Arrows = append(sheet.Arrows, SheetArrow{ID: arrow.from + ">" + arrow.to, From: arrow.from, To: arrow.to, Handoffs: arrow.ids,
			Lead: arrow.lead, Words: strings.Join(arrow.words, "; "), Route: arrow.route(), Place: placeOf(arrow.label, arrow.lines)})
	}
	return sheet
}

func placeOf(area rect, lines []textLine) Place {
	place := Place{X: area.x, Y: area.y, W: area.w, H: area.h}
	for _, line := range lines {
		place.Lines = append(place.Lines, SheetLine{line.words, string(line.kind), line.at.x, line.at.y, fontSize(line.kind)})
	}
	return place
}
