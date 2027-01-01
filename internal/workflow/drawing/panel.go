package drawing

import (
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// Panel is what opening a box says: everything the reading has of it.
type Panel struct {
	Heading string      `json:"heading"`
	Parts   []PanelPart `json:"parts"`
}

// PanelPart is some lines under a title. A part with nothing to say is left out.
type PanelPart struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
	// Keys is that the lines are keys of the configuration rather than words.
	Keys bool `json:"keys,omitempty"`
}

func panels(picture readmodel.WorkflowPicture) map[string]Panel {
	called := map[string]string{}
	for _, box := range picture.Boxes {
		called[box.ID] = box.Called
	}
	opened := map[string]Panel{}
	for _, box := range picture.Boxes {
		var may, models, gives, takes []string
		settings := slices.Clone(box.Settings)
		for _, permission := range box.May {
			may = append(may, permission.Words)
		}
		for _, line := range box.Models {
			models = append(models, modelWords(line))
			settings = append(settings, line.Setting)
		}
		for _, handoff := range picture.Handoffs {
			if handoff.From == box.ID {
				gives = append(gives, "to "+called[handoff.To]+": "+handoff.Words)
			}
			if handoff.To == box.ID {
				takes = append(takes, "from "+called[handoff.From]+": "+handoff.Words)
			}
			if handoff.From == box.ID || handoff.To == box.ID {
				settings = append(settings, handoff.Settings...)
			}
		}
		slices.Sort(settings)
		panel := Panel{Heading: headingOf(box)}
		for _, part := range []PanelPart{
			{Title: "What it is responsible for", Lines: nonEmpty(box.Responsible)},
			{Title: "How it is set up", Lines: box.Says},
			{Title: "Which models it uses, and when", Lines: models},
			{Title: "What it may do", Lines: may},
			{Title: "What it hands on, on every path", Lines: gives},
			{Title: "What it takes, on every path", Lines: takes},
			{Title: "The settings this came from", Lines: settings, Keys: true},
		} {
			if part.Lines = once(part.Lines); len(part.Lines) > 0 {
				panel.Parts = append(panel.Parts, part)
			}
		}
		opened[box.ID] = panel
	}
	return opened
}

// once is lines with each said only the first time.
func once(lines []string) []string {
	var said []string
	for _, line := range lines {
		if !slices.Contains(said, line) {
			said = append(said, line)
		}
	}
	return said
}
