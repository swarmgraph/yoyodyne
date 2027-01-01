package drawing_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow"
	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
)

// stepsOf is the steps of a run of one configuration, and of its own copies of
// the definitions by file name, as each surface gives them.
func stepsOf(t *testing.T, content string, copies map[string]string) (readmodel.RunSteps, map[string]string) {
	t.Helper()
	directory := filepath.Join(t.TempDir(), config.DirectoryName)
	files := map[string]string{config.FileName: content, "roles/line-lead.yaml": "extends: development-manager\ntools:\n  remove: [work.triage]\n"}
	for name, definition := range copies {
		files["workflows/"+name] = definition
	}
	for name, content := range files {
		path := filepath.Join(directory, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(directory, config.FileName)
	loaded, unread, err := config.LoadForDrawing(path, func(config.Resolved) (config.RoleActivationCheck, error) {
		return func(config.RoleDefinition) error { return nil }, nil
	})
	if err != nil {
		t.Fatalf("load %s\n%v", content, err)
	}
	steps := readmodel.ReadRunSteps(loaded, unread, orchestrator.DeliverySteps(loaded, path), chat.MayGive)
	return steps, map[string]string{"text": drawing.StepsText(steps), "svg": drawing.StepsSVG(steps), "one column": drawing.StepsNarrowSVG(steps)}
}

// saysAll is the words of a surface without the breaks the SVG puts in them.
func saysAll(surface string) string {
	return squeeze(strings.NewReplacer("&#39;", "'", "&#34;", `"`, "&amp;", "&").Replace(tags.ReplaceAllString(surface, " ")))
}

func wantSteps(t *testing.T, name string, surfaces map[string]string, want, not []string) {
	t.Helper()
	for surface, says := range surfaces {
		for _, words := range want {
			if !strings.Contains(saysAll(says), squeeze(words)) {
				t.Errorf("%s: the %s does not say %q", name, surface, words)
			}
		}
		for _, words := range not {
			if strings.Contains(saysAll(says), squeeze(words)) {
				t.Errorf("%s: the %s says %q", name, surface, words)
			}
		}
	}
}

const (
	harnessLands = "approvals: {integration: automatic, publishing: automatic, work_items: automatic}\n"
	queueLands   = harnessLands + "execution: {merge_queue: true}\n"
	personMerges = "approvals: {integration: human, publishing: automatic, work_items: automatic}\n"
	noRequest    = "approvals: {integration: human, publishing: human}\n"

	followedBeside = "Runs follow the steps built into yoyo."
	noPullRequests = "This project opens no pull requests, so the change stays on its branch."
	runEndsHere    = "So a run ends at this step, when its change joins the queue. The box for how a change lands, in the picture of the roles, is where the change goes next."
)

// Facts two, three and four: the definition drawn is the one a run of this
// project is given, with what its settings make of the publishing and landing
// steps, in the words of the landing box.
func TestTheStepsAreTheOnesThisProjectsLandingGives(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		settings  string
		steps     []string
		want, not []string
	}{
		"the harness lands": {harnessLands, []string{"claim", "develop", "check", "review", "integrate", "complete", "clean-up"},
			[]string{"goes on to complete: the change landed", "ends as delivered"}, []string{"queue", noPullRequests}},
		"the merge queue lands": {queueLands, []string{"claim", "develop", "check", "review", "integrate"},
			[]string{runEndsHere, "The definition also has clean-up, complete and delivered, which a run here does not reach"},
			[]string{"the change landed", "ends as delivered", noPullRequests, "the change conflicts"}},
		"a person merges a pull request": {personMerges, []string{"claim", "develop", "check", "review", "publish", "complete"},
			[]string{"leave it approved for the person who merges it"}, []string{"queue", noPullRequests, "integrate"}},
		"no pull request is opened": {noRequest, []string{"claim", "develop", "check", "review", "publish", "complete"},
			[]string{noPullRequests}, []string{"queue", "integrate"}},
	} {
		steps, surfaces := stepsOf(t, shipped+test.settings, nil)
		var names []string
		for _, box := range slices.Concat(steps.Rows...) {
			if box.Kind == readmodel.PictureStep {
				names = append(names, box.Called)
			}
		}
		if !slices.Equal(names, test.steps) {
			t.Errorf("%s: the steps are %q, want %q", name, names, test.steps)
		}
		picture := draw(t, shipped+test.settings).picture
		landing := picture.Boxes[slices.IndexFunc(picture.Boxes, func(b readmodel.PictureBox) bool { return b.ID == "landing" })]
		wantSteps(t, name, surfaces, slices.Concat(test.want, landing.Says, []string{followedBeside, "done by the developer (developer)", "done by the reviewer (reviewer)", "done by the harness"}), test.not)
	}
}

func shippedDefinition(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "orchestrator", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Fact one: runs follow the built steps, the project's own copy is drawn, and
// what differs is listed.
func TestTheStepsSayWhatRunsFollowAndWhatDiffers(t *testing.T) {
	t.Parallel()
	own := shippedDefinition(t, "delivery.yaml")
	change := func(old, new string) string {
		t.Helper()
		if !strings.Contains(own, old) {
			t.Fatalf("the shipped definition has no %q to change", old)
		}
		return strings.Replace(own, old, new, 1)
	}
	const compared, off, differs = "The harness compares each run with the steps drawn here", "No run is compared with the steps drawn here, because execution.declarative_delivery is off.", "this project's own copy, which differs from the built ones:"
	isOff := harnessLands + "execution: {declarative_delivery: false}\n"
	moved := change("changes-requested: develop", "changes-requested: abandoned")
	for name, test := range map[string]struct {
		settings, own string
		want, not     []string
	}{
		"no copy":         {harnessLands, "", []string{compared}, []string{off, differs}},
		"turned off":      {isOff, "", []string{off}, []string{compared, differs}},
		"a copy the same": {harnessLands, own, []string{compared}, []string{off, differs}},
		"a copy that goes elsewhere": {harnessLands, moved,
			[]string{compared, differs, "At the step review, when the reviewer asks for something to be fixed, the copy goes to abandoned and the built version goes to develop."}, []string{off}},
		"a copy in other words": {harnessLands, change("the run stopped on something it could not resolve itself", "the run stopped"),
			[]string{differs, "The copy describes the end blocked in other words."}, nil},
		"a copy that cannot be used": {harnessLands, change("initial: claim", "initial: nowhere"),
			[]string{"This project's own copy of the steps cannot be used. A new run stops before it takes its item.", "What is wrong:"}, []string{"Step 1", compared}},
		"one that cannot be used, turned off": {isOff, change("initial: claim", "initial: nowhere"),
			[]string{"Runs follow the steps built into yoyo and do not read the copy"}, []string{"Step 1", "stops before"}},
	} {
		var copies map[string]string
		if test.own != "" {
			copies = map[string]string{"delivery.yaml": test.own}
		}
		_, surfaces := stepsOf(t, shipped+test.settings, copies)
		// Where a project keeps its files on this machine is never said.
		wantSteps(t, name, surfaces, test.want, append(test.not, os.TempDir()))
	}
	// A person merges here, so the copy of the other definition is not the one drawn.
	_, surfaces := stepsOf(t, shipped+personMerges, map[string]string{"delivery.yaml": moved})
	wantSteps(t, "a copy no run is given", surfaces, []string{compared}, []string{differs})
}

// Facts five and six: what holds of every run that ends early, in the design's
// own sentences, on every way a change lands.
func TestTheStepsSayWhoHearsOfAStoppedRun(t *testing.T) {
	t.Parallel()
	for name, settings := range map[string]string{"harness": harnessLands, "queue": queueLands, "person": personMerges, "branch": noRequest} {
		steps, surfaces := stepsOf(t, shipped+settings, nil)
		under := []string{
			"When a run stops, the harness decides from the run's record whether the development manager has to decide what happens next. Her list shows which runs those are.",
			"A document that was judged and refused goes back to the role that owns it. One that could not be published, and that nothing judged, goes to the development manager when trying it again would not help.",
			"The developer can end a run by handing to the architect: a question the design has to answer.",
			"The developer can end a run by handing to the development manager: an item that cannot be met as it is written.",
			"The reviewer can end a run by handing to the development manager: an item that cannot be met as it is written.",
			"A run can also end because something failed that these steps do not name.",
		}
		if !slices.Equal(steps.Under, under) {
			t.Errorf("%s: under the ends it says %q", name, steps.Under)
		}
		wantSteps(t, name, surfaces, under, nil)
	}
}

// decides finds words that say who settles a stopped run, or that nobody does.
var decides = regexp.MustCompile(`(?i)\b(decid\w*|decision|person|people|somebody|someone|anybody|nobody|no one|manager|architect|operator|owner|human)\b`)

// Fact seven: the summary of an end for a stopped run says what happened and not
// who decides, in both shipped definitions and in this repository's own copy.
func TestNoEndForAStoppedRunSaysWhoDecides(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"delivery.yaml", "delivery-human-approval.yaml", "../../.yoyodyne/workflows/delivery.yaml"} {
		definition, err := workflow.Decode(bytes.NewReader([]byte(shippedDefinition(t, name))))
		if err != nil {
			t.Fatal(err)
		}
		for _, end := range []string{"blocked", "abandoned"} {
			summary := strings.Join(strings.Fields(definition.Terminals[end].Summary), " ")
			if summary == "" || decides.MatchString(summary) {
				t.Errorf("%s: the end %s says %q", name, end, summary)
			}
		}
	}
	for _, old := range []string{"the run stopped and a person decides what happens next", "nobody has to decide anything"} {
		if !decides.MatchString(old) {
			t.Errorf("%q is not found", old)
		}
	}
}

func TestAStepNoConfiguredAgentCanDoSaysSo(t *testing.T) {
	t.Parallel()
	// A file with nobody to develop does not load for a run, and is still one
	// the reading may be given.
	loaded, err := config.LoadResolvedActivated(writeConfig(t, shipped), func(config.Resolved) (config.RoleActivationCheck, error) {
		return func(config.RoleDefinition) error { return nil }, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c := loaded.Config
	for _, missing := range []string{"developer", "reviewer"} {
		without := c
		without.Agents = map[string]config.AgentConfig{}
		for name, agent := range c.Agents {
			if name != missing {
				without.Agents[name] = agent
			}
		}
		steps := readmodel.ReadRunSteps(without, config.Unread{}, orchestrator.DeliverySteps(without, ""), chat.MayGive)
		surfaces := map[string]string{"text": drawing.StepsText(steps), "svg": drawing.StepsSVG(steps), "one column": drawing.StepsNarrowSVG(steps)}
		wantSteps(t, "no "+missing, surfaces, []string{"No configured agent can do this step. It needs a " + missing + "."}, []string{"done by the " + missing})
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), config.FileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Checks are known by name or counted, and no command is drawn, nor where a
// project names a check on GitHub by its command.
func TestTheStepsNameChecksAndNeverACommand(t *testing.T) {
	t.Parallel()
	base := strings.Replace(shipped, "checks: [make test]", "checks: [make secret-one, make secret-two]", 1)
	const paths = "path_checks:\n  - {command: make secret-three, paths: scripts/some.paths}\n"
	const onGitHub = "execution:\n  ci_checks: {enabled: true, local: [make secret-one], required: [unit tests, make secret-two]}\n"
	const all = "It runs 2 checks, which have no names apart from their commands."
	const there = "Then it waits for these checks on GitHub: unit tests and 1 known only by a command."
	const draft = "It opens a draft pull request only so that GitHub runs them."
	here := []string{"On this machine it runs 1 check, which has no name apart from its command."}
	for name, test := range map[string]struct {
		settings  string
		want, not []string
	}{
		"on this machine":                  {harnessLands + paths, []string{all, "It runs up to 1 more, each only where a change touches certain files."}, []string{"GitHub"}},
		"on GitHub":                        {harnessLands + onGitHub + paths, append(here, "It runs up to 1 more, each only where a change touches certain files. "+there), []string{all, draft}},
		"on GitHub, where a person merges": {personMerges + onGitHub, append(here, there), []string{all, draft}},
		"on GitHub, where an approved change gets no pull request": {noRequest + onGitHub, append(here, there, draft, noPullRequests), []string{all}},
	} {
		_, surfaces := stepsOf(t, base+test.settings, nil)
		wantSteps(t, name, surfaces, test.want, append(test.not, "make secret", "some.paths"))
	}
}

// What the epic asks of the picture of the roles holds of the steps too.
func TestTheEpicsConditionsHoldOfTheSteps(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		settings string
		queue    bool
	}{
		"off": {"approvals: {integration: automatic}\nexecution: {merge_queue: false}\n", false}, "absent": {"approvals: {integration: automatic}\n", false},
		"on, and a person merges": {"approvals: {integration: human}\nexecution: {merge_queue: true}\n", false}, "on": {queueLands, true},
	} {
		_, surfaces := stepsOf(t, shipped+test.settings, nil)
		for surface, says := range surfaces {
			if got := strings.Contains(strings.ToLower(says), "queue"); got != test.queue {
				t.Errorf("%s: the %s mentions a queue: %v", name, surface, got)
			}
		}
	}
	// A program manager does no step, so configuring one changes nothing here.
	_, without := stepsOf(t, shipped, nil)
	_, with := stepsOf(t, shipped+"agents:\n"+programManager("night-watch", "night-lane", ""), nil)
	for surface := range without {
		if with[surface] != without[surface] || strings.Contains(strings.ToLower(with[surface]), "program manager") {
			t.Errorf("the %s changes with a program manager", surface)
		}
	}
	for _, name := range []string{"developer", "reviewer"} {
		_, after := stepsOf(t, shipped+"agents:\n  "+name+": {model: another-model, model_version: another-model-7}\n", nil)
		for surface, says := range after {
			if got := strings.Count(saysAll(says), "model:another-model,versionanother-model-7,servedbyclaude-code"); got != 1 {
				t.Errorf("%s: the %s shows the new model %d times", name, surface, got)
			}
			if was, is := strings.Count(saysAll(without[surface]), "model:opus"), strings.Count(saysAll(says), "model:opus"); was != 2 || is != 1 {
				t.Errorf("%s: the %s shows the old model %d times, and before it %d", name, surface, is, was)
			}
		}
	}
	_, other := stepsOf(t, elsewhere, nil)
	wantSteps(t, "another project", other, []string{"done by the developer (builder)", "model: model-c", "done by the reviewer (judge-one)", "model: model-e"},
		[]string{"opus", "yoyodyne", "product-manager", "drafter", "judge-two", "desk"})
}

// renamedSteps is the shipped definition for a person who merges with every step,
// and the end for an approved change, under names of a project's own.
func renamedSteps(t *testing.T) (string, map[string]string) {
	t.Helper()
	names := map[string]string{"claim": "fetch", "develop": "craft", "check": "prove", "review": "judge", "publish": "offer", "complete": "note", "preserved": "ready"}
	own := shippedDefinition(t, "delivery-human-approval.yaml")
	for old, name := range names {
		own = regexp.MustCompile(`(?m)^  `+old+`:$`).ReplaceAllString(own, "  "+name+":")
		own = regexp.MustCompile(`(?m): `+old+`$`).ReplaceAllString(own, ": "+name)
	}
	return own, names
}

// Nothing is written by hand: a project with agents and steps of its own is drawn
// with exactly those, and told where they differ from the built ones.
func TestAnotherProjectsOwnStepsAreTheOnesDrawn(t *testing.T) {
	t.Parallel()
	own, names := renamedSteps(t)
	steps, surfaces := stepsOf(t, elsewhere, map[string]string{"delivery-human-approval.yaml": own})
	want := []string{"step:fetch", "step:craft", "step:prove", "step:judge", "step:offer", "step:note", "end:abandoned", "end:blocked", "end:ready"}
	var ids []string
	for _, box := range slices.Concat(steps.Rows...) {
		ids = append(ids, box.ID)
	}
	if !slices.Equal(ids, want) {
		t.Errorf("the boxes are %q, want %q", ids, want)
	}
	for _, surface := range []string{"svg", "one column"} {
		var drawn []string
		for _, box := range parse(t, surfaces[surface]).boxes {
			drawn = append(drawn, box.box)
		}
		if !slices.Equal(drawn, want) {
			t.Errorf("the %s has the boxes %q, want %q", surface, drawn, want)
		}
	}
	var headings []string
	for _, match := range regexp.MustCompile(`(?m)^(?:Step \d+|End): ([a-z-]+)`).FindAllStringSubmatch(surfaces["text"], -1) {
		headings = append(headings, match[1])
	}
	if !slices.Equal(headings, []string{"fetch", "craft", "prove", "judge", "offer", "note", "abandoned", "blocked", "ready"}) {
		t.Errorf("the text has the steps and ends %q", headings)
	}
	said := []string{"this project's own copy, which differs from the built ones:", "The copy starts at fetch, and the built steps start at claim.",
		"done by the developer (builder)", "done by the reviewer (judge-one)", "goes on to prove: the developer's work is ready to check", "ends as ready: the outcome is recorded"}
	var not []string
	for old, name := range names {
		kind := "step "
		if old == "preserved" {
			kind = "end "
		}
		said = append(said, "The copy leaves out the "+kind+old+".", "Only the copy has the "+kind+name+".")
		for _, goes := range []string{"goes on to ", "goes back to ", "ends as "} {
			not = append(not, goes+old+":")
		}
	}
	wantSteps(t, "a project's own steps", surfaces, said, not)
}

// The summaries are shown to people, so none uses a word that
// docs/vocabulary-inventory.md says to replace.
func TestTheShippedSummariesUseOrdinaryWords(t *testing.T) {
	t.Parallel()
	replaced := regexp.MustCompile(`(?i)\b(promot\w*|leases?|settle[sd]?|discharge[sd]?|gates?|landing)\b`)
	for _, name := range []string{"delivery.yaml", "delivery-human-approval.yaml", "../../.yoyodyne/workflows/delivery.yaml"} {
		for _, summary := range regexp.MustCompile(`(?m)^ *summary: .*$`).FindAllString(shippedDefinition(t, name), -1) {
			if found := replaced.FindString(summary); found != "" {
				t.Errorf("%s uses %q in %q", name, found, strings.TrimSpace(summary))
			}
		}
	}
}

// One setting or agent that cannot be read is said where it matters.
func TestTheStepsSayWhatCouldNotBeRead(t *testing.T) {
	t.Parallel()
	_, surfaces := stepsOf(t, shipped+"agents:\n  developer: {model: \"\"}\n", nil)
	wantSteps(t, "a developer", surfaces, []string{"could not be read", "Step 5: publish"}, nil)
	_, surfaces = stepsOf(t, shipped+"execution: {merge_queue: maybe}\n", nil)
	wantSteps(t, "the landing", surfaces, []string{"Which steps a run follows is not known", "yoyo config validate"}, []string{"Step 1"})
}

func TestTheStepsAreLaidOutAndKeepEverySaying(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("m", 60)
	named := "agents:\n  " + long + ": {role: developer, backend: claude-code, model: sonnet, instances: 1}\n"
	for name, content := range map[string]string{"harness": shipped + harnessLands, "queue": shipped + queueLands, "person": shipped + personMerges, "elsewhere": elsewhere, "long": shipped + harnessLands + named} {
		steps, surfaces := stepsOf(t, content, nil)
		if _, again := stepsOf(t, content, nil); fmt.Sprint(again) != fmt.Sprint(surfaces) {
			t.Errorf("%s: two drawings of one configuration differ", name)
		}
		boxes := len(slices.Concat(steps.Rows...))
		for surface, svg := range map[string]string{"svg": surfaces["svg"], "one column": surfaces["one column"]} {
			p := parse(t, svg)
			if len(p.boxes) != boxes || len(p.arrows) == 0 || len(p.arrows) != len(p.labels) {
				t.Fatalf("%s: the %s has %d boxes, %d arrows and %d labels, for %d boxes", name, surface, len(p.boxes), len(p.arrows), len(p.labels), boxes)
			}
			// In the one column, arrows that leave one box share a line.
			problems := slices.DeleteFunc(layoutProblems(p), func(problem string) bool {
				return surface == "one column" && strings.Contains(problem, "\" lies on \"")
			})
			if len(problems) > 0 {
				t.Errorf("%s: the %s has %d problems, the first: %s", name, surface, len(problems), problems[0])
			}
		}
		for _, move := range steps.Moves {
			said := move.Goes + ": " + move.When
			if !strings.Contains(surfaces["text"], "\n  "+said+"\n") {
				t.Errorf("%s: the text does not say %q", name, said)
			}
			for _, surface := range []string{"svg", "one column"} {
				if !strings.Contains(surfaces[surface], move.ID) {
					t.Errorf("%s: no line of the %s keeps %q", name, surface, move.ID)
				}
			}
		}
	}
}
