package drawing_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// The one column keeps to its width and puts nothing over anything else. The
// arrows that leave one box share the line down its side, which is how it is
// drawn, so only that is left out of the check.
func TestTheOneColumnPictureFitsItsWidth(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{"shipped": shipped, "elsewhere": elsewhere, "crowded": crowded()} {
		d := draw(t, content)
		wide, p := parse(t, d.svg), parse(t, d.narrow)
		if p.width != 320 || len(p.boxes) != len(wide.boxes) || len(p.arrows) != len(wide.arrows) || len(p.labels) != len(wide.labels) {
			t.Fatalf("%s: %v wide, %d boxes and %d arrows, and the wide picture has %d and %d", name, p.width, len(p.boxes), len(p.arrows), len(wide.boxes), len(wide.arrows))
		}
		problems := slices.DeleteFunc(layoutProblems(p), func(problem string) bool { return strings.Contains(problem, "\" lies on \"") })
		if len(problems) > 0 {
			t.Errorf("%s: %d problems, the first: %s", name, len(problems), problems[0])
		}
		for _, label := range p.labels {
			if label.bottom-label.top < 24 {
				t.Errorf("%s: %v is %v high, too little to press", name, label.words, label.bottom-label.top)
			}
		}
	}
}

func TestAPathHasEveryBoxAndSaysWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	page := drawing.ForPage(draw(t, shipped).picture)
	var names []string
	for _, path := range page.Paths {
		names = append(names, path.Name)
	}
	if want := []string{"Delivery", "Design", "Repair", "Stopped work", "Documents", "Requests between the roles", "What reaches the operator", "All handoffs"}; !slices.Equal(names, want) {
		t.Fatalf("paths = %q, want %q", names, want)
	}
	every := page.Paths[len(page.Paths)-1]
	for _, path := range page.Paths {
		if len(path.Wide.Boxes) != len(every.Wide.Boxes) || len(path.Narrow.Boxes) != len(every.Wide.Boxes) || len(path.Wide.Arrows) != len(path.Narrow.Arrows) {
			t.Errorf("%s: %d and %d boxes, %d and %d arrows, of %d boxes", path.Name, len(path.Wide.Boxes), len(path.Narrow.Boxes),
				len(path.Wide.Arrows), len(path.Narrow.Arrows), len(every.Wide.Boxes))
		}
		if path.Name != every.Name && (len(path.Wide.Arrows) == 0 || len(path.Wide.Arrows) >= len(every.Wide.Arrows) || !strings.HasSuffix(path.Says, "left out.")) {
			t.Errorf("%s: %d of %d arrows, and it says %q", path.Name, len(path.Wide.Arrows), len(every.Wide.Arrows), path.Says)
		}
	}
	if every.Says != "Every arrow is drawn." {
		t.Errorf("all handoffs say %q", every.Says)
	}
}

// The page opens on Delivery, so that path stays small enough to read at a
// glance and still leads the whole way. The shipped configuration draws too few
// arrows to show a fault here, so this draws the sample Workflow page's.
func TestDeliveryDrawsOnlyTheWayToALandedChange(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile(filepath.Join("..", "..", "dashboard", "testdata", "fixtures", "workflow.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	d := draw(t, string(content))
	managers := 0
	for _, box := range d.picture.Boxes {
		if box.Kind == readmodel.PictureProgramManager {
			managers++
		}
	}
	if managers != 2 {
		t.Fatalf("%d program managers are drawn, want 2", managers)
	}
	// Work admitted unasked, the daily review and the merge queue.
	for _, needs := range []handoffs.ID{handoffs.WorkToBuild, handoffs.GoalsReviewed, handoffs.QueueAsksReview} {
		if len(d.handedOver(needs)) == 0 {
			t.Fatalf("the configuration does not draw %q, so it is not the one this test is about", needs)
		}
	}
	delivery := drawing.ForPage(d.picture).Paths[0]
	if delivery.Name != "Delivery" {
		t.Fatalf("the first path is %q", delivery.Name)
	}
	if got := len(delivery.Wide.Arrows); got > 18 {
		t.Errorf("Delivery draws %d arrows, want 18 at most: put a handoff that is not on the way to a landed change on another path", got)
	}
	drawn := map[string]bool{}
	for _, arrow := range delivery.Wide.Arrows {
		drawn[arrow.ID] = true
	}
	for _, next := range []string{"operator>agent:product-manager", "agent:product-manager>agent:developer", "agent:developer>agent:reviewer", "agent:reviewer>landing"} {
		if !drawn[next] {
			t.Errorf("the way from the operator to how a change lands is broken: Delivery does not draw %q", next)
		}
	}
}

func TestAPathWithNothingInTheConfigurationIsNotOffered(t *testing.T) {
	t.Parallel()
	const small = `version: 1
product: {id: small, repository: .}
checks: [make test]
approvals: {brief: human, goals: human, designs: automatic, integration: human}
agents:
  builder: {role: developer, backend: claude-code, model: model-c, instances: 1}
  judge: {role: reviewer, backend: claude-code, model: model-d, instances: 1}
`
	picture := draw(t, small).picture
	offered := drawing.Offered(picture)
	if slices.Contains(offered, "Design") || offered[0] != "Delivery" {
		t.Errorf("offered %q with nobody to design", offered)
	}
	if _, _, ok := drawing.Along(picture, "Design"); ok {
		t.Error("the picture is drawn along a path that is not offered")
	}
	if along, _, ok := drawing.Along(picture, " delivery "); !ok || len(along.Handoffs) == 0 {
		t.Error("a path's name is not taken in another case")
	}
}

// tags are the marks of an SVG, between which the words of one sentence stand
// on lines of their own.
var tags = regexp.MustCompile(`<[^>]*>`)

func TestABoxThatCannotBeReadLeavesTheRestWhole(t *testing.T) {
	t.Parallel()
	d := draw(t, shipped)
	for id, unread := range map[string]config.Unread{
		"agent:developer": {Agents: []string{"developer"}},
		"agent:extra":     {Agents: []string{"extra"}},
		"reader":          {Settings: []string{"intake.queries"}},
		"landing":         {Settings: []string{"approvals.integration", "approvals.publishing", "execution.merge_queue", "execution.upstream_branch"}},
	} {
		loaded := d.config
		if id == "agent:extra" {
			// An agent of which not even the role could be read still has a box.
			loaded.Agents = maps.Clone(loaded.Agents)
			loaded.Agents["extra"] = config.AgentConfig{}
		}
		picture := readmodel.ReadWorkflowPicture(loaded, unread, chat.MayGive)
		var whole []string
		for _, box := range picture.Boxes {
			said := strings.Contains(strings.Join(box.Says, " "), "could not be read")
			if said != (box.ID == id) || strings.TrimSpace(box.Title) == "" || strings.HasSuffix(box.Called, " ") {
				t.Errorf("with %s unread, %s, called %q, says so: %v", id, box.ID, box.Called, said)
			}
			if !said {
				whole = append(whole, box.ID)
			}
		}
		for _, box := range d.picture.Boxes {
			if box.ID != id && !slices.Contains(whole, box.ID) {
				t.Errorf("with %s unread, %s is not drawn as before", id, box.ID)
			}
		}
		for surface, says := range map[string]string{"text": drawing.Text(picture), "svg": drawing.SVG(picture), "one column": drawing.NarrowSVG(picture)} {
			if !strings.Contains(squeeze(tags.ReplaceAllString(says, " ")), "yoyoconfigvalidate") {
				t.Errorf("with %s unread, the %s does not say how to find out what is wrong", id, surface)
			}
		}
	}
}
