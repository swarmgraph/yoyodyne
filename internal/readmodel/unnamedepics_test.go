package readmodel

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	anEpic   = "Counts as an epic"
	aHeading = "Does not count as an epic"
)

// unnamedWork is a product whose tracker holds items, read as the page reads it.
type unnamedWork struct {
	t       *testing.T
	root    string
	sources Sources
	items   []beads.WorkItem
}

// noRunOfAnyItem is a store with no run in it, which can be asked for one item's.
type noRunOfAnyItem struct{ *outlinedRuns }

func (noRunOfAnyItem) Runs(string) ([]runstate.State, error) { return nil, nil }

// newUnnamedWork has epic mode on, with an epic of its own open, so that the
// factory is in epic mode whatever a test names.
func newUnnamedWork(t *testing.T, items ...beads.WorkItem) *unnamedWork {
	t.Helper()
	w := &unnamedWork{t: t, root: t.TempDir(), sources: placingSources(nil), items: append(items, beads.WorkItem{ID: "other", Title: "Other work"}, beads.WorkItem{ID: "other.1", Title: "Other piece"})}
	w.sources.Epics, w.sources.Runs = NewEpicRecords(w.root, "yoyodyne"), noRunOfAnyItem{w.sources.Runs.(*outlinedRuns)}
	w.name("other", moment.Add(-24*time.Hour))
	return w
}

func (w *unnamedWork) operator() *epicscope.Operator {
	return operatorOf(w.t, w.root).Knowing(epicprogress.Holding(w.root, "yoyodyne"))
}

// name names an epic as `yoyo epic start` does: with every item below it that is
// not closed.
func (w *unnamedWork) name(epic string, at time.Time, more ...string) {
	w.t.Helper()
	if err := w.tryNaming(epic, at, more...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *unnamedWork) tryNaming(epic string, at time.Time, more ...string) error {
	members := more
	for _, item := range beads.UnfinishedBelow(epic, w.items) {
		members = append(members, item.ID)
	}
	if epic == "other" {
		members = []string{"other.1"}
	}
	_, err := w.operator().Start(epicscope.Naming{Epic: epic, From: "terminal", Members: members}, at)
	return err
}

func (w *unnamedWork) end(epic string, at time.Time) {
	w.t.Helper()
	if _, err := w.operator().End(epic, "", at); err != nil {
		w.t.Fatal(err)
	}
}

// change changes one item in place.
func (w *unnamedWork) change(id string, change func(*beads.WorkItem)) {
	w.t.Helper()
	at := slices.IndexFunc(w.items, func(item beads.WorkItem) bool { return item.ID == id })
	if at < 0 {
		w.t.Fatalf("no item %s", id)
	}
	change(&w.items[at])
}

func (w *unnamedWork) close(id string, at time.Time) {
	w.change(id, func(item *beads.WorkItem) {
		item.Status, item.ClosedAt, item.CloseReason = "closed", at, "Closed as done"
	})
}

func (w *unnamedWork) read() Standing {
	w.t.Helper()
	byStatus := map[string][]beads.WorkItem{}
	for _, item := range w.items {
		status := cmp.Or(item.Status, "open")
		byStatus[status] = append(byStatus[status], item)
	}
	w.sources.Tracker = statusTracker{fakeTracker{byStatus: byStatus}}
	return ReadStanding(context.Background(), w.sources)
}

// says is each epic on the page of the document lending: its identifier, its
// state and its count.
func (w *unnamedWork) says() string {
	w.t.Helper()
	work := w.read().WorkOn("lending")
	if work.Problem != "" {
		w.t.Errorf("the page says %q could not be read", work.Problem)
	}
	return epicsSaid(work)
}

func (w *unnamedWork) want(when, want string) {
	w.t.Helper()
	if got := w.says(); got != want {
		w.t.Errorf("%s: the page says %q, want %q", when, got, want)
	}
}

// workflowPicture is the operator's example: seven pieces not started, two
// closed designs a role carried and three pieces retired without being done.
func workflowPicture() []beads.WorkItem {
	closed := moment.Add(-3 * time.Hour)
	items := []beads.WorkItem{{ID: "picture", Title: "A picture of the workflow, drawn from the configuration", Notes: "Builds no document\n" + anEpic, Executor: domain.ConversationWith(domain.RoleDevelopmentManager)}}
	for number := range 7 {
		items = append(items, beads.WorkItem{ID: fmt.Sprintf("picture.p%d", number), Parent: "picture", Notes: buildsLending})
	}
	for number := range 2 {
		items = append(items, beads.WorkItem{ID: fmt.Sprintf("picture.d%d", number), Parent: "picture", Status: "closed", ClosedAt: closed, CloseReason: "Closed as done",
			Executor: domain.ConversationWith(domain.RoleArchitect), Notes: buildsLending})
	}
	for number := range 3 {
		items = append(items, beads.WorkItem{ID: fmt.Sprintf("picture.r%d", number), Parent: "picture", Status: "closed", ClosedAt: closed, CloseReason: beads.RetiredWithoutBeingDone + " by the Lead Product Manager"})
	}
	return items
}

func TestAnEpicNobodyHasNamedReadsNotStartedAndCountsTheSameOnceNamed(t *testing.T) {
	t.Parallel()

	w := newUnnamedWork(t, workflowPicture()...)
	w.want("before it is named", "picture not-started 0 of 7 pieces landed")
	epic := w.read().WorkOn("lending").Epics[0]
	if epic.Title != "A picture of the workflow, drawn from the configuration" || epic.Address != "/#item=picture" {
		t.Errorf("epic = %+v", epic)
	}
	w.name("picture", moment.Add(-time.Hour))
	w.want("once it is named", "picture working 0 of 7 pieces landed, and none has started")
}

func TestAPieceThatLandedBeforeTheNamingIsCountedAfterIt(t *testing.T) {
	t.Parallel()

	w := newUnnamedWork(t, workflowPicture()...)
	w.close("picture.p0", moment.Add(-2*time.Hour))
	// Only the piece that landed says which document it builds.
	for _, item := range w.items {
		if item.ID != "picture.p0" {
			w.change(item.ID, func(item *beads.WorkItem) { item.Notes = strings.ReplaceAll(item.Notes, buildsLending, "") })
		}
	}
	w.want("before it is named", "picture started 1 of 7 pieces landed")
	w.name("picture", moment.Add(-time.Hour))
	w.want("once it is named", "picture working 1 of 7 pieces landed, 1 of them before it was named")
	open := w.read().Epics.Open
	if card := open[len(open)-1]; card.WorkItemID != "picture" || card.Done != 0 || card.Done+card.Running+card.Ready+card.Waiting != 6 {
		t.Errorf("its card = %+v, want 0 of 6", card)
	}
	// A piece retired once it is a member stays in the count, as on the card.
	w.close("picture.p1", moment)
	w.change("picture.p1", func(item *beads.WorkItem) { item.CloseReason = beads.RetiredWithoutBeingDone })
	w.want("with a member retired", "picture working 2 of 7 pieces landed, 1 of them before it was named")
	// One the operator ended and named again is counted from the latest naming.
	w.end("picture", moment.Add(time.Minute))
	w.name("picture", moment.Add(2*time.Minute))
	w.want("named again", "picture working 1 of 6 pieces landed, 1 of them before it was named")
}

func TestOnlyAnItemThatCountsAsAnEpicIsShownAndTheNearestOne(t *testing.T) {
	t.Parallel()

	piece := beads.WorkItem{ID: "piece", Parent: "inner", Notes: buildsLending}
	for name, test := range map[string]struct {
		outer, inner string
		change       func(*beads.WorkItem)
		want         string
	}{
		"a heading":              {"", aHeading, nil, ""},
		"nobody has said":        {"", "", nil, ""},
		"the newest answer":      {"", anEpic + "\n" + aHeading, nil, ""},
		"one inside another":     {anEpic, anEpic, nil, "inner not-started 0 of 1 piece landed"},
		"under a heading in one": {anEpic, aHeading, nil, "outer not-started 0 of 2 pieces landed"},
		"a piece being worked on": {"", anEpic, func(item *beads.WorkItem) { item.Status = "in_progress" },
			"inner started 0 of 1 piece landed"},
		"placed first in the order": {"", anEpic, func(item *beads.WorkItem) { item.Priority = 0 }, "inner not-started 0 of 1 piece landed"},
		"its only piece retired": {"", anEpic, func(item *beads.WorkItem) {
			item.Status, item.ClosedAt, item.CloseReason = "closed", moment, beads.RetiredWithoutBeingDone
		}, ""},
	} {
		changed := piece
		if test.change != nil {
			test.change(&changed)
		}
		w := newUnnamedWork(t, beads.WorkItem{ID: "outer", Title: "Outer", Notes: test.outer}, beads.WorkItem{ID: "inner", Parent: "outer", Title: "Inner", Notes: test.inner}, changed)
		w.want(name, test.want)
	}
	w := newUnnamedWork(t, beads.WorkItem{ID: "inner", Title: "Inner", Notes: anEpic, Status: "closed", ClosedAt: moment}, piece)
	w.want("closed", "inner closed 0 of 1 piece landed")
}

func TestNamedEpicsComeFirstAndOneThatHoldsAnItemIsShownAlone(t *testing.T) {
	t.Parallel()

	w := newUnnamedWork(t,
		beads.WorkItem{ID: "heap", Title: "A heap", Notes: anEpic}, beads.WorkItem{ID: "heap.1", Parent: "heap", Notes: buildsLending}, beads.WorkItem{ID: "heap.2", Parent: "heap"},
		beads.WorkItem{ID: "zoo", Title: "Zoo"}, beads.WorkItem{ID: "zoo.1", Parent: "zoo"})
	w.name("zoo", moment.Add(-2*time.Hour), "heap.1")
	w.want("an open named epic holds it", "zoo working 0 of 2 pieces landed, and none has started")
	// Naming the one above is refused while another open epic holds a piece of it.
	if err := w.tryNaming("heap", moment.Add(-time.Hour)); err == nil || !strings.Contains(err.Error(), "heap.1 is already in epic zoo") {
		t.Errorf("naming the epic above = %v, want it refused", err)
	}

	w.change("heap.2", func(item *beads.WorkItem) { item.Notes = buildsLending })
	w.want("an item of each kind", "zoo working 0 of 2 pieces landed, and none has started|heap not-started 0 of 1 piece landed")
	epics := w.read().WorkOn("lending").Epics
	if epics[0].Address != "/#epic-zoo" || epics[1].Address != "/#item=heap" {
		t.Errorf("addresses = %+v", epics)
	}

	// Once the named one ends it holds nothing: both show, and the count is the
	// same before and after the one above is named.
	w.end("zoo", moment.Add(-time.Hour))
	w.want("the named one ended", "zoo cancelled 0 of 2 pieces landed|heap not-started 0 of 2 pieces landed")
	w.name("heap", moment.Add(-time.Minute))
	w.want("the one above named", "heap working 0 of 2 pieces landed, and none has started|zoo cancelled 0 of 2 pieces landed")
}

// What a named epic's line says of work filed below it that is not in it.
func TestWorkFiledBelowANamedEpicShowsItOnlyWhereItLandedBeforeTheNaming(t *testing.T) {
	t.Parallel()

	named, before, after := moment.Add(-time.Hour), moment.Add(-2*time.Hour), moment
	for name, test := range map[string]struct {
		change func(*beads.WorkItem)
		end    bool
		want   string
	}{
		"filed since and never joined": {func(*beads.WorkItem) {}, false, ""},
		"filed since and closed":       {func(item *beads.WorkItem) { item.Status, item.ClosedAt = "closed", after }, false, ""},
		"retired before": {func(item *beads.WorkItem) {
			item.Status, item.ClosedAt, item.CloseReason = "closed", before, beads.RetiredWithoutBeingDone
		}, false, ""},
		"landed before":                    {func(item *beads.WorkItem) { item.Status, item.ClosedAt = "closed", before }, false, "inner working 1 of 2 pieces landed, 1 of them before it was named"},
		"landed before one that ended":     {func(item *beads.WorkItem) { item.Status, item.ClosedAt = "closed", before }, true, "inner cancelled 1 of 2 pieces landed, 1 of them before it was named|outer started 1 of 3 pieces landed"},
		"filed since below one that ended": {func(*beads.WorkItem) {}, true, "outer not-started 0 of 3 pieces landed"},
	} {
		w := newUnnamedWork(t, beads.WorkItem{ID: "outer", Title: "Outer"}, beads.WorkItem{ID: "inner", Parent: "outer", Title: "Inner", Executor: domain.ConversationWith(domain.RoleDevelopmentManager)},
			beads.WorkItem{ID: "member", Parent: "inner"})
		w.name("inner", named)
		piece := beads.WorkItem{ID: "piece", Parent: "inner", Notes: buildsLending}
		test.change(&piece)
		w.items = append(w.items, piece)
		if test.end {
			w.change("outer", func(item *beads.WorkItem) { item.Notes = anEpic })
			w.end("inner", moment)
		}
		w.want(name, test.want)
	}
}

func TestWithEpicModeOffEveryEpicIsShownAsOneNobodyHasNamed(t *testing.T) {
	t.Parallel()

	w := newUnnamedWork(t,
		beads.WorkItem{ID: "named", Title: "Named"}, beads.WorkItem{ID: "named.1", Parent: "named", Notes: buildsLending}, beads.WorkItem{ID: "elsewhere"},
		beads.WorkItem{ID: "never", Title: "Never named", Notes: anEpic}, beads.WorkItem{ID: "never.1", Parent: "never", Notes: buildsLending})
	w.name("named", moment.Add(-time.Hour), "elsewhere")
	if _, err := w.operator().TurnOff(); err != nil {
		t.Fatal(err)
	}
	w.close("named.1", moment)
	w.want("with epic mode off", "named started 1 of 2 pieces landed|never not-started 0 of 1 piece landed")
	if got := w.read().WorkOn("lending").Epics[0].Address; got != "/#item=named" {
		t.Errorf("address = %s, want its work item's card, as no epic has one on the list", got)
	}
}

func TestWhatCouldNotBeReadShowsNoEpicNobodyHasNamed(t *testing.T) {
	t.Parallel()

	items := []beads.WorkItem{{ID: "heap", Title: "A heap", Notes: anEpic}, {ID: "heap.1", Parent: "heap", Notes: buildsLending}}
	unread := Standing{WorkItems: &WorkItemList{Items: []WorkItemRow{{ID: "heap.1", State: WorkItemReady}}}, Epics: &Epics{}}
	unread.NameDocumentWork(items, nil, nil, fmt.Errorf("the epics could not be read: no record"))
	if work := unread.WorkOn("lending"); len(work.Epics) != 0 || !strings.Contains(work.Problem, "no record") {
		t.Errorf("with no record of the named epics = %+v", work)
	}
	unread.WorkItems = &WorkItemList{Problem: "the runs could not be read"}
	unread.NameDocumentWork(items, nil, nil, nil)
	if epics := unread.WorkOn("lending").Epics; len(epics) != 1 || epics[0].State != "" || epics[0].StateProblem == "" || epics[0].Landed != "0 of 1 piece landed" {
		t.Errorf("with no states = %+v", epics)
	}
}

// The answers, and the pieces a document's page counts, change nothing on the
// list of epics or in status.
func TestTheListOfEpicsIsUnchangedByWhatADocumentsPageCounts(t *testing.T) {
	t.Parallel()

	w := newUnnamedWork(t, workflowPicture()...)
	w.close("picture.p0", moment.Add(-2*time.Hour))
	w.name("picture", moment.Add(-time.Hour))
	listed := func() string {
		standing := w.read()
		encoded, err := json.Marshal(standing.Epics)
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded) + standing.RenderEpics()
	}
	with := listed()
	if !strings.Contains(with, "6 members, 6 open: 0 done") || strings.Contains(with, "before it was named") {
		t.Errorf("the list of epics = %s", with)
	}
	for _, item := range w.items {
		w.change(item.ID, func(item *beads.WorkItem) { item.Notes = "" })
	}
	if without := listed(); without != with {
		t.Errorf("the list of epics differs with no answer and no document's work:\n%s\nwant\n%s", without, with)
	}
}
