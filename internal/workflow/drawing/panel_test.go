package drawing_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
)

func (d drawn) panel(box string) map[string][]string {
	parts := map[string][]string{}
	for _, part := range d.page.Panels[box].Parts {
		parts[part.Title] = part.Lines
	}
	return parts
}

const (
	mayDo     = "What it may do"
	cameFrom  = "The settings this came from"
	seesRuns  = "See how one run stands."
	seesFault = "See what is wrong in the factory now, and what is only waiting."
)

func TestEveryBoxOpensToEverythingTheReadingHasOfIt(t *testing.T) {
	t.Parallel()
	d := draw(t, crowded())
	for _, box := range d.picture.Boxes {
		panel, parts := d.page.Panels[box.ID], d.panel(box.ID)
		if !strings.HasPrefix(panel.Heading, box.Title) {
			t.Errorf("%s opens under the heading %q", box.ID, panel.Heading)
		}
		for _, part := range panel.Parts {
			if len(part.Lines) == 0 || slices.ContainsFunc(part.Lines, func(line string) bool { return strings.TrimSpace(line) == "" }) {
				t.Errorf("%s has an empty line under %q", box.ID, part.Title)
			}
		}
		if got := len(parts["Which models it uses, and when"]); got != len(box.Models) {
			t.Errorf("%s lists %d of its %d models", box.ID, got, len(box.Models))
		}
		for _, line := range box.Models {
			if !slices.Contains(parts[cameFrom], line.Setting) {
				t.Errorf("%s does not say that a model came from %s", box.ID, line.Setting)
			}
		}
		if box.Name != "" && (len(parts["What it is responsible for"]) != 1 || len(parts[mayDo]) != len(box.May) || len(box.May) == 0) {
			t.Errorf("%s does not say what it is responsible for and may do: %q", box.ID, parts)
		}
		// Its arrows are all of them, whichever path the page shows.
		out, in := map[string]bool{}, map[string]bool{}
		for _, h := range d.picture.Handoffs {
			if h.From == box.ID {
				out[h.To+h.Words] = true
			}
			if h.To == box.ID {
				in[h.From+h.Words] = true
			}
		}
		if gives, takes := parts["What it hands on, on every path"], parts["What it takes, on every path"]; len(gives) != len(out) || len(takes) != len(in) {
			t.Errorf("%s lists %d and %d arrows out and in, want %d and %d", box.ID, len(gives), len(takes), len(out), len(in))
		}
	}
	if len(d.page.Panels) != len(d.picture.Boxes) {
		t.Errorf("%d panels for %d boxes", len(d.page.Panels), len(d.picture.Boxes))
	}
}

// Every program manager's role holds the permission to read runs, and the
// harness lets only the one that watches the flow of work use it.
func TestOnlyTheProgramManagerPermittedToReadRunsSaysItMay(t *testing.T) {
	t.Parallel()
	d := draw(t, shipped+"agents:\n"+programManager("flow-watch", "factory-flow", "")+programManager("night-watch", "night-lane", ""))
	for name, permitted := range map[string]bool{"flow-watch": true, "night-watch": false} {
		may := d.panel("agent:" + name)[mayDo]
		for _, sentence := range []string{seesRuns, seesFault} {
			if slices.Contains(may, sentence) != permitted {
				t.Errorf("%s says %q: %v", name, sentence, !permitted)
			}
		}
		if !slices.Contains(may, "Write the report on its own lane.") {
			t.Errorf("%s does not say the rest of what it may do: %q", name, may)
		}
	}
	// Taken away from the agent itself, it is gone there too.
	d = draw(t, shipped+"agents:\n"+programManager("flow-watch", "factory-flow", "    tools: {deny: [run.inspect]}\n"))
	if slices.Contains(d.panel("agent:flow-watch")[mayDo], seesRuns) {
		t.Error("an agent whose permission was taken away says it may")
	}
}

// A permission with nothing to reach in this project is not claimed.
func TestAPanelClaimsOnlyWhatTheProjectGivesAnythingToReach(t *testing.T) {
	t.Parallel()
	const (
		publishes = "Have the harness push its branch and open a pull request for its change."
		asksPass  = "Ask for a program manager's next pass."
		calls     = "Have the harness call the outside tools on its list that only read."
	)
	bare := draw(t, shipped)
	set := draw(t, shipped+"approvals: {integration: automatic, publishing: automatic}\n"+intake+
		"agents:\n  architect: {mcp_tools: [messages.search]}\n"+programManager("night-watch", "night-lane", ""))
	for sentence, box := range map[string]string{publishes: "agent:developer", asksPass: "agent:product-manager", calls: "agent:architect"} {
		if slices.Contains(bare.panel(box)[mayDo], sentence) || !slices.Contains(set.panel(box)[mayDo], sentence) {
			t.Errorf("%s: %q should be said only where the project is set up for it", box, sentence)
		}
	}
}

// What a panel says is the page's alone to carry, once for all the paths.
func TestThePanelsDoNotTurnOnThePath(t *testing.T) {
	t.Parallel()
	d := draw(t, shipped)
	along, _, ok := drawing.Along(d.picture, "Delivery")
	if !ok || len(along.Handoffs) == len(d.picture.Handoffs) {
		t.Fatal("the delivery path leaves nothing out")
	}
	if got, want := fmt.Sprint(d.page.Panels["agent:architect"]), fmt.Sprint(drawing.ForPage(along).Panels["agent:architect"]); got == want {
		t.Error("the panel holds only the arrows of one path")
	}
}
