// Package drawing draws the picture of the workflow (readmodel.WorkflowPicture)
// as an outline in words and as an SVG. It works only from that reading, writes
// nothing, and adds no fact: whatever it draws of a box or of who hands work to
// whom is there, and everything the SVG says the outline says too.
package drawing

import (
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// Text is the whole picture in words: what holds of it all, then each box with
// what it hands on and what it takes.
func Text(picture readmodel.WorkflowPicture) string {
	var out strings.Builder
	out.WriteString(strings.Join(above(picture), "\n") + "\n")
	called := map[string]string{}
	for _, box := range picture.Boxes {
		called[box.ID] = box.Called
	}
	for _, box := range picture.Boxes {
		out.WriteString("\n" + headingOf(box) + "\n")
		said := facts(box)
		for _, handoff := range picture.Handoffs {
			if handoff.From == box.ID {
				said = append(said, "hands to "+called[handoff.To]+": "+handoff.Words)
			}
		}
		for _, handoff := range picture.Handoffs {
			if handoff.To == box.ID {
				said = append(said, "takes from "+called[handoff.From]+": "+handoff.Words)
			}
		}
		for i, line := range said {
			// Several entries may hand over the same thing in the same words.
			if slices.Index(said, line) == i {
				out.WriteString("  " + line + "\n")
			}
		}
	}
	return out.String()
}

const title = "Who hands work to whom"

// above is what stands over the boxes: the title, and what holds of it all.
func above(picture readmodel.WorkflowPicture) []string {
	return append([]string{title, picture.DrawnFrom}, picture.Notes...)
}

func headingOf(box readmodel.PictureBox) string {
	return strings.Join(nonEmpty(box.Title+spaced(box.Name), definitionOf(box), laneOf(box), box.By), ", ")
}

// facts is what a box says under its heading, in the same words in the outline
// and in the SVG.
func facts(box readmodel.PictureBox) []string {
	var said []string
	for _, line := range box.Models {
		said = append(said, "model: "+modelWords(line))
	}
	return append(said, box.Says...)
}

// modelWords is one model with when it is used.
func modelWords(line readmodel.PictureModel) string {
	version := ""
	if line.Version != "" {
		version = "version " + line.Version
	}
	return strings.Join(nonEmpty(line.Model, version, "served by "+string(line.Provider), line.When), ", ")
}

func definitionOf(box readmodel.PictureBox) string {
	if box.Definition == "" {
		return ""
	}
	return "role definition " + box.Definition
}

func laneOf(box readmodel.PictureBox) string {
	if box.Lane == "" {
		return ""
	}
	return "lane " + box.Lane
}

func spaced(words string) string {
	if words == "" {
		return ""
	}
	return " " + words
}

func nonEmpty(words ...string) []string {
	return slices.DeleteFunc(words, func(word string) bool { return word == "" })
}
