package drawing_test

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

const shipped = "version: 1\nextends: builtin:v1\nproduct:\n  id: example\n  repository: .\nchecks: [make test]\n"

// drawn is one configuration, loaded from a file as the harness loads it, and
// what is drawn from it.
type drawn struct {
	config    config.Config
	picture   readmodel.WorkflowPicture
	text, svg string
	narrow    string
}

func draw(t *testing.T, content string) drawn {
	t.Helper()
	directory := filepath.Join(t.TempDir(), config.DirectoryName)
	if err := os.MkdirAll(filepath.Join(directory, "roles"), 0o700); err != nil {
		t.Fatal(err)
	}
	definition := "extends: development-manager\ntools:\n  remove: [work.triage]\n"
	if err := os.WriteFile(filepath.Join(directory, "roles", "line-lead.yaml"), []byte(definition), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, config.FileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := config.LoadResolvedActivated(path, func(config.Resolved) (config.RoleActivationCheck, error) {
		return func(config.RoleDefinition) error { return nil }, nil
	})
	if err != nil {
		t.Fatalf("load %s\n%v", content, err)
	}
	picture := readmodel.ReadWorkflowPicture(resolved.Config, config.Unread{}, chat.MayGive)
	return drawn{resolved.Config, picture, drawing.Text(picture), drawing.SVG(picture), drawing.NarrowSVG(picture)}
}

// each is what is drawn, by the name of the surface.
func (d drawn) each() map[string]string {
	return map[string]string{"text": d.text, "svg": d.svg, "one column": d.narrow}
}

// handedOver is the boxes an entry goes between, as "from>to".
func (d drawn) handedOver(entry handoffs.ID) []string {
	var found []string
	for _, h := range d.picture.Handoffs {
		if h.Entry == entry {
			found = append(found, h.From+">"+h.To)
		}
	}
	return found
}

func programManager(name, lane, more string) string {
	return fmt.Sprintf("  %s:\n    role: program-manager\n    backend: claude-code\n    model: sonnet\n    instances: 1\n    lane: %s\n%s", name, lane, more)
}

func TestNoMergeQueueAppearsWhenItIsOffOrAbsent(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		settings string
		queue    bool
	}{
		"off":                       {"approvals:\n  integration: automatic\nexecution:\n  merge_queue: false\n", false},
		"absent":                    {"approvals:\n  integration: automatic\n", false},
		"on, and a person merges":   {"approvals:\n  integration: human\nexecution:\n  merge_queue: true\n", false},
		"on, and the harness lands": {"approvals:\n  integration: automatic\nexecution:\n  merge_queue: true\n", true},
		"nothing said about either": {"", false},
	} {
		for surface, says := range draw(t, shipped+test.settings).each() {
			if got := strings.Contains(strings.ToLower(says), "queue"); got != test.queue {
				t.Errorf("%s: the %s mentions a queue: %v", name, surface, got)
			}
			if !strings.Contains(says, "How a change lands") {
				t.Errorf("%s: the %s leaves out how a change lands", name, surface)
			}
		}
	}
}

func TestAProgramManagersBoxComesAndGoesWithItsConfiguration(t *testing.T) {
	t.Parallel()
	with := draw(t, shipped+"agents:\n"+programManager("night-watch", "night-lane", "    triggers:\n      every: 90m\n      on: [landings, stoppages]\n")+
		programManager("day-watch", "day-lane", ""))
	for surface, says := range with.each() {
		for _, want := range []string{"night-watch", "lane night-lane", "day-watch", "lane day-lane", "runs only when asked"} {
			if !strings.Contains(says, want) {
				t.Errorf("the %s does not say %q", surface, want)
			}
		}
	}
	if !strings.Contains(with.text, "set to run every 1 hour 30 minutes, and on landings and stoppages") {
		t.Errorf("the text does not say when it runs:\n%s", with.text)
	}
	asked := with.handedOver(handoffs.PassRequested)
	if !slices.Equal(asked, []string{"agent:product-manager>agent:day-watch", "agent:product-manager>agent:night-watch"}) {
		t.Errorf("requests for a pass go %q", asked)
	}
	if got := with.handedOver(handoffs.PassReported); len(got) != 2 {
		t.Errorf("reports of a pass go %q, want one from each", got)
	}
	for surface, says := range draw(t, shipped).each() {
		if lower := strings.ToLower(says); strings.Contains(lower, "program manager") || strings.Contains(lower, "lane") {
			t.Errorf("with none configured, the %s mentions a program manager or a lane", surface)
		}
	}
}

func TestABoxShowsTheModelConfiguredNow(t *testing.T) {
	t.Parallel()
	before := draw(t, shipped)
	for name := range before.config.Agents {
		after := draw(t, shipped+"agents:\n  "+name+":\n    model: another-model\n    model_version: another-model-7\n")
		box := func(d drawn) readmodel.PictureBox {
			return d.picture.Boxes[slices.IndexFunc(d.picture.Boxes, func(b readmodel.PictureBox) bool { return b.Name == name })]
		}
		if got := box(before).Models; len(got) != 1 || got[0].Model != before.config.Agents[name].Model {
			t.Errorf("%s: models = %#v", name, got)
		}
		if got := box(after).Models; len(got) != 1 || got[0].Model != "another-model" || got[0].ID != box(before).Models[0].ID {
			t.Errorf("%s: models after the change = %#v, want the new one under the same identifier", name, got)
		}
		// A long line is broken in the SVG, so its words are read joined.
		shows := func(d drawn) map[string]string {
			var words string
			for _, box := range parse(t, d.svg).boxes {
				for _, w := range box.words {
					words += w.words
				}
			}
			return map[string]string{"text": squeeze(d.text), "svg": squeeze(words)}
		}
		old := "model:" + before.config.Agents[name].Model
		for surface, says := range shows(after) {
			if strings.Count(says, "model:another-model,versionanother-model-7,servedbyclaude-code") != 1 {
				t.Errorf("%s: the %s does not show the new model once", name, surface)
			}
			if was := strings.Count(shows(before)[surface], old); was == 0 || strings.Count(says, old) != was-1 {
				t.Errorf("%s: the %s still shows the old model", name, surface)
			}
		}
	}
}

func TestABoxWithAnotherModelSetSaysThereAreOthers(t *testing.T) {
	t.Parallel()
	task := func(model, enabled string) string {
		return "recurring_tasks:\n  look:\n    role: architect\n    every: 45m\n    enabled: " + enabled + "\n    prompt: look\n    model: " + model + "\n"
	}
	const onCheaper = "agents:\n  developer:\n    model: sonnet\n"
	for name, test := range map[string]struct{ settings, box string }{
		"nothing else":             {"", ""},
		"failover":                 {"agents:\n  architect:\n    failover:\n      enabled: true\n      model: sonnet\n", "architect"},
		"failover, off":            {"agents:\n  architect:\n    failover:\n      enabled: false\n      model: sonnet\n", ""},
		"a recurring task":         {task("sonnet", "true"), "architect"},
		"the same model in a task": {task("opus", "true"), ""},
		"a task that is off":       {task("sonnet", "false"), ""},
		"a program manager's trigger": {"agents:\n" + programManager("night-watch", "night-lane", "    triggers:\n      every: 90m\n      model: haiku\n"),
			"night-watch"},
		"a label":               {"execution:\n  developer_models:\n    - label: small\n      model: sonnet\n", "developer"},
		"starting cheaper":      {"execution:\n  developer_cheaper_first:\n    enabled: true\n", "developer"},
		"a smaller session":     {"agents:\n  developer:\n    subagents:\n      enabled: true\n      model: sonnet\n", "developer"},
		"reviews of a document": {"execution:\n  reviewer_models:\n    documents: cheaper\n", "reviewer"},
		"a slot's own pair": {"execution:\n  developer_slots:\n    - routing:\n        enabled: true\n        primary: {model: opus}\n        alternate: {model: sonnet}\n",
			"developer"},
		"small conflicts on the cheaper model":              {"execution:\n  conflict_resolution_model: cheaper\n", "developer"},
		"small conflicts on the stronger, its own":          {"execution:\n  conflict_resolution_model: stronger\n", ""},
		"small conflicts on a stronger one than its own":    {onCheaper + "execution:\n  conflict_resolution_model: stronger\n", "developer"},
		"small conflicts on the cheaper, its own":           {onCheaper + "execution:\n  conflict_resolution_model: cheaper\n", "developer"},
		"starting cheaper, where the cheaper is its own":    {onCheaper + "execution:\n  developer_cheaper_first:\n    enabled: true\n", "developer"},
		"a slot's pair that differs only by account":        {"accounts: {first: {}, second: {}}\nexecution:\n  developer_slots:\n    - routing:\n        enabled: true\n        primary: {model: opus, account: first}\n        alternate: {model: opus, account: second}\n", ""},
		"a slot's pair that is off":                         {"execution:\n  developer_slots:\n    - routing:\n        enabled: false\n        primary: {model: opus}\n        alternate: {model: sonnet}\n", ""},
		"a slot's pair that is off, its first half another": {"execution:\n  developer_slots:\n    - routing:\n        enabled: false\n        primary: {model: sonnet}\n        alternate: {model: opus}\n", "developer"},
		"failover to the same model on another account":     {"accounts: {first: {}, second: {}}\nagents:\n  architect:\n    account: first\n    failover:\n      enabled: true\n      model: opus\n      account: second\n", ""},
	} {
		d := draw(t, shipped+test.settings)
		for _, box := range d.picture.Boxes {
			if box.OtherModels != (test.box != "" && box.Name == test.box) {
				t.Errorf("%s: %q says others = %v", name, box.ID, box.OtherModels)
			}
		}
		for surface, says := range d.each() {
			if got := strings.Contains(says, "and others, not shown yet"); got != (test.box != "") {
				t.Errorf("%s: the %s says there are others: %v", name, surface, got)
			}
		}
	}
}

// elsewhere is a project that shares no name with this one: its own agents and
// models, a role definition of its own, and no Lead Product Manager.
const elsewhere = `version: 1
product:
  id: lending-library
  repository: .
checks: [make test]
approvals: {brief: human, goals: human, designs: automatic, integration: human}
agents:
  drafter: {role: architect, backend: claude-code, model: model-a, instances: 1}
  lead: {role: line-lead, backend: claude-code, model: model-b, instances: 1}
  builder: {role: developer, backend: claude-code, model: model-c, instances: 1}
  judge-two: {role: reviewer, backend: claude-code, model: model-d, instances: 1}
  judge-one: {role: reviewer, backend: claude-code, model: model-e, instances: 1}
  desk: {role: program-manager, backend: claude-code, model: model-f, instances: 1, lane: desk-lane}
`

func TestAPictureOfAnotherConfigurationHoldsOnlyWhatItConfigures(t *testing.T) {
	t.Parallel()
	d := draw(t, elsewhere)
	var names []string
	for _, box := range d.picture.Boxes {
		if box.Name == "" {
			continue
		}
		names = append(names, box.Name)
		agent, configured := d.config.Agents[box.Name]
		if !configured || len(box.Models) != 1 || box.Models[0].Model != agent.Model || box.Models[0].Provider != agent.Backend || box.Lane != agent.Lane {
			t.Errorf("box %#v is not what the configuration says: %#v", box, agent)
		}
	}
	if want := []string{"drafter", "lead", "desk", "builder", "judge-one", "judge-two"}; !slices.Equal(names, want) {
		t.Errorf("boxes = %q, want %q", names, want)
	}
	for surface, says := range d.each() {
		for _, want := range append(names, "role definition line-lead") {
			if !strings.Contains(says, want) {
				t.Errorf("the %s does not say %q", surface, want)
			}
		}
		for _, other := range []string{"factory-flow", "technical-health", "opus", "product-manager", "yoyodyne"} {
			if strings.Contains(strings.ToLower(says), other) {
				t.Errorf("the %s says %q, which this project does not configure", surface, other)
			}
		}
	}
	// Nobody fills the Lead Product Manager's role, so nothing goes to it.
	if got := d.handedOver(handoffs.OperatorStates); len(got) != 0 {
		t.Errorf("what the operator wants goes %q with nobody to take it", got)
	}
}

func TestOnlyTheReviewerGivenChangesHasReviewArrows(t *testing.T) {
	t.Parallel()
	d := draw(t, elsewhere)
	if got := d.handedOver(handoffs.ChangeToJudge); !slices.Equal(got, []string{"agent:builder>agent:judge-one"}) {
		t.Errorf("changes to judge go %q", got)
	}
	for _, h := range d.picture.Handoffs {
		if h.From == "agent:judge-two" || h.To == "agent:judge-two" {
			t.Errorf("the reviewer given nothing has %q", h.ID)
		}
	}
}

func TestAnActNoConfiguredAgentIsPermittedHasNoArrow(t *testing.T) {
	t.Parallel()
	// The line-lead definition takes triage away from the one development
	// manager this project has.
	narrowed, whole := draw(t, elsewhere), draw(t, strings.Replace(elsewhere, "role: line-lead", "role: development-manager", 1))
	triage := 0
	for _, entry := range handoffs.All() {
		if entry.Gives.Act != handoffs.Triage || !entry.InUse(whole.config) {
			continue
		}
		if got := narrowed.handedOver(entry.ID); len(got) != 0 {
			t.Errorf("%q goes %q, and nobody may do it", entry.ID, got)
		}
		triage += len(whole.handedOver(entry.ID))
	}
	if triage == 0 {
		t.Error("with the permission, no decision of the development manager's is drawn either")
	}
}

func TestTheShippedConfigurationIsDrawnAsItLands(t *testing.T) {
	t.Parallel()
	d := draw(t, shipped)
	if !strings.Contains(d.text, "An approved change stays on its own branch, for a person to merge. No pull request is opened.") {
		t.Errorf("the text does not say a person merges:\n%s", d.text)
	}
	for _, h := range d.picture.Handoffs {
		if strings.Contains(h.Words, "pull request") {
			t.Errorf("%q is about a pull request, and none is opened", h.ID)
		}
	}
	stops := map[string]handoffs.ID{"operator": handoffs.StopNeedsPerson, "agent:product-manager": handoffs.IntentQuestioned, "agent:architect": handoffs.DesignQuestioned}
	for to, entry := range stops {
		if got := d.handedOver(entry); !slices.Equal(got, []string{"agent:development-manager>" + to}) {
			t.Errorf("%q goes %q, want %q", entry, got, to)
		}
	}
	if got := d.handedOver(handoffs.AnsweredByUpdate); !slices.Equal(got, []string{"agent:product-manager>agent:development-manager"}) {
		t.Errorf("an answer comes back %q", got)
	}
	seen := map[string]bool{}
	for _, h := range d.picture.Handoffs {
		if seen[h.ID] || h.From == h.To {
			t.Errorf("handoff %q is there twice, or goes nowhere", h.ID)
		}
		seen[h.ID] = true
	}
}

// crowded is the configuration the layout is hardest pressed by: twelve program
// managers, names of sixty characters, a reader, a queue and a team's branch.
func crowded() string {
	content := shipped + "approvals: {integration: automatic, publishing: automatic, work_items: automatic}\n" +
		"execution: {merge_queue: true, upstream_branch: trunk}\n" + intake + "agents:\n"
	for i := range 12 {
		letter := string("mwabcdefghij"[i])
		content += programManager(strings.Repeat(letter, 60), strings.Repeat(letter, 30)+"-lane", "    triggers:\n      every: 45m\n      on: [landings, admissions, stoppages]\n")
	}
	return content
}

const intake = `mcp:
  servers:
    messages:
      command: [secret-command]
      tools: {search: read}
intake:
  queries:
    private-query:
      tool: messages.search
      arguments: {channel: C0SECRET}
      since_argument: after
      until_argument: before
      items: messages
      fields: {id: ts, sender: user, text: text, sent_at: ts}
      senders: [U0SECRET]
      reader: {provider: claude-code, model: haiku}
      rules: docs/product/intake-rules.md
`

// square is one rectangle of the SVG, and the words that belong in it.
type square struct {
	box                          string
	left, top, rightEdge, bottom float64
	words                        []said
}

type said struct {
	words string
	x, y  float64
	size  float64
}

type line struct{ x1, y1, x2, y2 float64 }

// parsed is the SVG read back as a reader's browser reads it.
type parsed struct {
	boxes, labels []square
	arrows        [][]line
	titles        []string
	loose         []said
	width, height float64
}

func parse(t *testing.T, svg string) parsed {
	t.Helper()
	type words struct {
		X    float64 `xml:"x,attr"`
		Y    float64 `xml:"y,attr"`
		Size float64 `xml:"font-size,attr"`
		Text string  `xml:",chardata"`
	}
	type rectangle struct {
		X float64 `xml:"x,attr"`
		Y float64 `xml:"y,attr"`
		W float64 `xml:"width,attr"`
		H float64 `xml:"height,attr"`
	}
	var document struct {
		W      float64 `xml:"width,attr"`
		H      float64 `xml:"height,attr"`
		Texts  []words `xml:"text"`
		Groups []struct {
			Class string    `xml:"class,attr"`
			Box   string    `xml:"data-box,attr"`
			Title string    `xml:"title"`
			Rect  rectangle `xml:"rect"`
			Path  struct {
				D string `xml:"d,attr"`
			} `xml:"path"`
			Texts []words `xml:"text"`
		} `xml:"g"`
	}
	if err := xml.Unmarshal([]byte(svg), &document); err != nil {
		t.Fatalf("the SVG does not read: %v", err)
	}
	read := func(from []words) []said {
		var all []said
		for _, w := range from {
			all = append(all, said{w.Text, w.X, w.Y, w.Size})
		}
		return all
	}
	p := parsed{width: document.W, height: document.H, loose: read(document.Texts)}
	for _, group := range document.Groups {
		r := group.Rect
		area := square{group.Box, r.X, r.Y, r.X + r.W, r.Y + r.H, read(group.Texts)}
		switch group.Class {
		case "box":
			p.boxes = append(p.boxes, area)
		case "label":
			p.labels = append(p.labels, area)
		case "arrow":
			p.titles = append(p.titles, group.Title)
			var numbers []float64
			for _, number := range regexp.MustCompile(`\d+`).FindAllString(group.Path.D, -1) {
				value, _ := strconv.ParseFloat(number, 64)
				numbers = append(numbers, value)
			}
			var lines []line
			for i := 0; i+3 < len(numbers); i += 2 {
				lines = append(lines, line{numbers[i], numbers[i+1], numbers[i+2], numbers[i+3]})
			}
			p.arrows = append(p.arrows, lines)
		}
	}
	return p
}

// room is how wide words are in Arial by its published widths, in bold for a
// heading as the picture sets one. The drawing's estimate has to leave as much.
func room(s said) float64 {
	capital, wide, w, narrow, other := 778.0, 833.0, 722.0, 278.0, 556.0
	if s.size == 14 {
		capital, wide, w, narrow, other = 778, 889, 778, 333, 611
	}
	total := 0.0
	for _, letter := range s.words {
		switch {
		case letter == 'W':
			total += 944
		case strings.ContainsRune("mM", letter):
			total += wide
		case letter == 'w':
			total += w
		case letter >= 'A' && letter <= 'Z':
			total += capital
		case strings.ContainsRune("fijlt.,:' ", letter):
			total += narrow
		default:
			total += other
		}
	}
	return total * s.size / 1000
}

func (s square) meets(o square) bool {
	return s.left < o.rightEdge && o.left < s.rightEdge && s.top < o.bottom && o.top < s.bottom
}

func (l line) square() square {
	return square{left: min(l.x1, l.x2), rightEdge: max(l.x1, l.x2), top: min(l.y1, l.y2), bottom: max(l.y1, l.y2)}
}

func layoutProblems(p parsed) []string {
	var problems []string
	say := func(format string, arguments ...any) { problems = append(problems, fmt.Sprintf(format, arguments...)) }
	all := append(slices.Clone(p.boxes), p.labels...)
	for i, a := range all {
		if a.left < 0 || a.top < 0 || a.rightEdge > p.width || a.bottom > p.height {
			say("%v leaves the picture", a.words)
		}
		for _, b := range all[i+1:] {
			if a.meets(b) {
				say("%v touches %v", a.words, b.words)
			}
		}
		for _, w := range a.words {
			if w.x < a.left || w.x+room(w) > a.rightEdge || w.y-w.size*0.8 < a.top || w.y+w.size*0.2 > a.bottom {
				say("%q leaves its place", w.words)
			}
		}
	}
	for i, arrow := range p.arrows {
		for _, l := range arrow {
			for _, box := range p.boxes {
				if l.square().meets(box) {
					say("arrow %q crosses %q", p.titles[i], box.box)
				}
			}
			for j, other := range p.arrows[i+1:] {
				for _, o := range other {
					a, b := l.square(), o.square()
					upright := l.x1 == l.x2 && o.x1 == o.x2 && l.x1 == o.x1 && a.top < b.bottom && b.top < a.bottom
					level := l.y1 == l.y2 && o.y1 == o.y2 && l.y1 == o.y1 && a.left < b.rightEdge && b.left < a.rightEdge
					if upright || level {
						say("arrow %q lies on %q", p.titles[i], p.titles[i+1+j])
					}
				}
			}
		}
	}
	return problems
}

func TestNothingInTheWidePictureTouchesWhatItShouldNot(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{"shipped": shipped, "elsewhere": elsewhere, "crowded": crowded()} {
		d := draw(t, content)
		p := parse(t, d.svg)
		if len(p.boxes) != len(d.picture.Boxes) || len(p.arrows) == 0 || len(p.arrows) != len(p.labels) {
			t.Fatalf("%s: %d boxes, %d arrows and %d labels for %d boxes", name, len(p.boxes), len(p.arrows), len(p.labels), len(d.picture.Boxes))
		}
		if problems := layoutProblems(p); len(problems) > 0 {
			t.Errorf("%s: %d problems, the first: %s", name, len(problems), problems[0])
		}
	}
}

func TestTheLayoutCheckFindsEachProblem(t *testing.T) {
	t.Parallel()
	box := square{"a", 10, 10, 100, 50, nil}
	for name, p := range map[string]parsed{
		"boxes that overlap":        {boxes: []square{box, {"b", 90, 20, 200, 60, nil}}},
		"words that leave":          {boxes: []square{{"a", 10, 10, 100, 50, []said{{"WWWWWWWWWWWW", 12, 30, 13}}}}},
		"an arrow across a box":     {boxes: []square{box}, arrows: [][]line{{{50, 0, 50, 90}}}, titles: []string{"x"}},
		"an arrow lying on another": {arrows: [][]line{{{5, 0, 5, 90}}, {{5, 50, 5, 120}}}, titles: []string{"x", "y"}},
		"a box outside the picture": {boxes: []square{{"a", 150, 10, 400, 50, nil}}},
	} {
		p.width, p.height = 300, 300
		if len(layoutProblems(p)) != 1 {
			t.Errorf("%s: %q", name, layoutProblems(p))
		}
	}
}

func TestTheReaderOfMessagesIsDrawnOnlyWithAQuery(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		content string
		drawn   bool
	}{"no intake section": {shipped, false}, "a query": {shipped + intake, true}} {
		d := draw(t, test.content)
		for surface, says := range d.each() {
			if got := strings.Contains(says, "outside messages"); got != test.drawn {
				t.Errorf("%s: the %s shows the reader of outside messages: %v", name, surface, got)
			}
		}
		for _, h := range d.picture.Handoffs {
			if !test.drawn && (h.From == "reader" || h.To == "reader") {
				t.Errorf("%s: %q is drawn", name, h.ID)
			}
		}
	}
}

func squeeze(words string) string { return strings.Join(strings.Fields(words), "") }

func TestTheTextSaysEverythingThePictureDoes(t *testing.T) {
	t.Parallel()
	more := regexp.MustCompile(`and(\d+)more$`)
	for name, content := range map[string]string{"shipped": shipped, "elsewhere": elsewhere, "crowded": crowded()} {
		d := draw(t, content)
		p := parse(t, d.svg)
		joined := func(all []said) string {
			var words string
			for _, w := range all {
				words += w.words
			}
			return squeeze(words)
		}
		sections := strings.Split(d.text, "\n\n")
		section := func(heading string) string {
			for _, s := range sections {
				if strings.HasPrefix(squeeze(s), heading) {
					return s
				}
			}
			t.Errorf("%s: the text has no section %q", name, heading)
			return ""
		}
		if squeeze(sections[0]) != joined(p.loose) {
			t.Errorf("%s: above the boxes the SVG says %q and the text %q", name, joined(p.loose), sections[0])
		}
		for i, box := range p.boxes {
			b := d.picture.Boxes[i]
			// The outline puts commas in a heading where the box starts a line.
			if said := strings.ReplaceAll(squeeze(section(squeeze(b.Title+b.Name))), ",", ""); !strings.HasPrefix(said, strings.ReplaceAll(joined(box.words), ",", "")) {
				t.Errorf("%s: box %q says %q and the text %q", name, box.box, joined(box.words), said)
			}
		}
		// An arrow's own title gives every handoff it stands for, and its label
		// the first of them. Both have to be in the text.
		drawnWords := 0
		for i, title := range p.titles {
			lines := strings.Split(title, "\n")
			taker := d.picture.Boxes[slices.IndexFunc(d.picture.Boxes, func(b readmodel.PictureBox) bool { return b.Called == lines[0] })]
			takes := strings.Split(section(squeeze(taker.Title+taker.Name)), "\n")
			var all string
			for _, said := range lines[1:] {
				drawnWords++
				if !slices.Contains(takes, "  "+said) {
					t.Errorf("%s: the SVG says %q of %q, and the text does not", name, said, taker.Called)
				}
				_, words, _ := strings.Cut(said, ": ")
				all += squeeze(words)
			}
			label := joined(p.labels[i].words)
			if found := more.FindStringSubmatch(label); found != nil {
				if left := strconv.Itoa(len(lines) - 1 - 2); found[1] != left {
					t.Errorf("%s: a label says %s more, and there are %s", name, found[1], left)
				}
				label = strings.TrimSuffix(label, found[0])
			} else if label != all {
				t.Errorf("%s: a label says %q of %q", name, label, all)
			}
			if !strings.HasPrefix(all, label) {
				t.Errorf("%s: a label says %q, and its handoffs are %q", name, label, all)
			}
		}
		if inText := strings.Count(d.text, "\n  takes from "); inText != drawnWords {
			t.Errorf("%s: the text gives %d handoffs and the SVG %d", name, inText, drawnWords)
		}
		for _, h := range d.picture.Handoffs {
			if !strings.Contains(d.svg, strings.ReplaceAll(h.ID, ">", "&gt;")) {
				t.Errorf("%s: no line of the SVG keeps handoff %q", name, h.ID)
			}
		}
	}
}

func TestTheSameConfigurationGivesTheSameBytes(t *testing.T) {
	t.Parallel()
	first := draw(t, crowded())
	for range 5 {
		if again := draw(t, crowded()); again.text != first.text || again.svg != first.svg || again.narrow != first.narrow {
			t.Fatal("two drawings of one configuration differ")
		}
	}
}

func TestNoSecretAndNobodysAccountIsDrawn(t *testing.T) {
	t.Parallel()
	d := draw(t, strings.Replace(crowded(), "agents:\n", `accounts:
  secret-account: {}
  second-account: {}
operators:
  some-person: {git_email: person@example.org, forge_account: person-forge, slack_member_id: U0PERSON, grants: [direct-work]}
slack: {enabled: true, channel: C0CHANNEL}
agents:
  architect:
    account: second-account
    mcp_tools: [messages.search]
`, 1))
	for surface, says := range d.each() {
		for _, secret := range []string{"secret", "second-account", "person@", "some-person", "person-forge", "U0PERSON", "C0CHANNEL",
			"messages.search", "private-query", "make test", "trunk", "intake-rules"} {
			if strings.Contains(strings.ToLower(says), strings.ToLower(secret)) {
				t.Errorf("the %s shows %q", surface, secret)
			}
		}
	}
}

func TestNamesAreEscapedInTheSVG(t *testing.T) {
	t.Parallel()
	picture := draw(t, shipped).picture
	picture.Boxes[1].Name, picture.Boxes[1].Called = `<script>&"`, `<script>&"`
	svg := drawing.SVG(picture)
	if strings.Contains(svg, "<script") {
		t.Error("a name is written into the SVG unescaped")
	}
	parse(t, svg)
}

// The colours a file that stands alone carries are the dashboard's own, and
// every rule takes its colour from a name.
func TestTheColoursAreTheDashboards(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("../../dashboard/assets/dashboard.css")
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`--([a-z-]+): (#[0-9a-f]{6});`)
	schemes := func(css string) []map[string]string {
		light, dark, _ := strings.Cut(css, "prefers-color-scheme: dark")
		dark, _, _ = strings.Cut(dark, "}")
		found := []map[string]string{{}, {}}
		for i, part := range []string{light, dark} {
			for _, match := range named.FindAllStringSubmatch(part, -1) {
				found[i][match[1]] = match[2]
			}
		}
		return found
	}
	svg := draw(t, shipped).svg
	block := svg[strings.Index(svg, "<style>"):strings.Index(svg, "</style>")]
	ours, theirs := schemes(block), schemes(string(source))
	for i := range ours {
		for _, used := range regexp.MustCompile(`var\(--([a-z-]+)\)`).FindAllStringSubmatch(svg, -1) {
			if value := ours[i][used[1]]; value == "" || value != theirs[i][used[1]] {
				t.Errorf("scheme %d: %s is %q here and %q on the dashboard", i, used[1], value, theirs[i][used[1]])
			}
		}
	}
	if rest := named.ReplaceAllString(svg, ""); regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgb`).MatchString(rest) {
		t.Error("the SVG gives a colour by its value outside the named ones")
	}
}

// The code that draws names no role: what gives and takes work comes to it in the
// reading.
func TestTheDrawingNamesNoRole(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"text.go", "layout.go", "svg.go", "column.go", "page.go", "steps.go", "../../dashboard/assets/workflow.js", "../../dashboard/assets/workflow.html"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, role := range domain.Roles() {
			if strings.Contains(string(source), `"`+string(role)+`"`) || strings.Contains(string(source), "domain.Role") {
				t.Errorf("%s names a role", file)
			}
		}
	}
}
