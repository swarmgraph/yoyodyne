package artifact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func readFile(t *testing.T, store Store, relative string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(store.RepositoryRoot, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	return string(content)
}

func headerOf(t *testing.T, content string) string {
	t.Helper()
	metadata, _, err := splitDocument(content)
	if err != nil {
		t.Fatalf("splitDocument() error = %v", err)
	}
	return metadata
}

// Every write produces the short header: the latest revision's number, the
// latest revision as the changed line, and the latest approval, and no list of
// either.
func TestEveryWriteProducesTheShortHeader(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	created, err := store.Create(domain.RoleArchitect, Draft{ID: "queue", Kind: KindDesign, Title: "The queue", Directory: designsHome, Body: "# The queue\n\nWords.", Reason: "yoyodyne-abc1 first writing", Built: BuiltProposed}, moment())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	header := headerOf(t, readFile(t, store, created.Path))
	for _, want := range []string{"revision: 0\n", "changed:\n", "action: created", "built: proposed\n"} {
		if !strings.Contains(header, want) {
			t.Fatalf("header lacks %q:\n%s", want, header)
		}
	}
	for _, refused := range []string{"revisions:", "approvals:", "approved:"} {
		if strings.Contains(header, refused) {
			t.Fatalf("header carries %q:\n%s", refused, header)
		}
	}

	if _, err := store.Approve("queue", "approved by the operator in conversation", moment().Add(time.Hour)); err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	header = headerOf(t, readFile(t, store, created.Path))
	if !strings.Contains(header, "approved:\n") || !strings.Contains(header, "    revision: 0\n") {
		t.Fatalf("header after approval:\n%s", header)
	}

	title := "The queue, again"
	amended, err := store.Amend(domain.RoleArchitect, "queue", Amendment{Title: &title, Reason: "retitled"}, moment().Add(2*time.Hour))
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	header = headerOf(t, readFile(t, store, created.Path))
	if !strings.Contains(header, "revision: 1\n") || strings.Count(header, "action:") != 1 || !strings.Contains(header, "reason: retitled") {
		t.Fatalf("header after revision:\n%s", header)
	}
	// The approval names the older revision, and the document is still
	// reported as amended since it.
	if amended.ApprovalState() != ApprovalAmended || amended.RevisionsSinceApproval() != 1 {
		t.Fatalf("state %q, %d since", amended.ApprovalState(), amended.RevisionsSinceApproval())
	}
	if amended.Built != BuiltProposed {
		t.Fatalf("a revision that left built out lost it: %q", amended.Built)
	}
	set, err := store.Load()
	if err != nil || len(set.Problems) != 0 {
		t.Fatalf("Load() = %v, %v", set.Problems, err)
	}
	reloaded, _ := set.Find("queue")
	if reloaded.RevisionNumber() != 1 || reloaded.ApprovalState() != ApprovalApproved && reloaded.ApprovalState() != ApprovalAmended {
		t.Fatalf("reloaded = %#v", reloaded)
	}
	if reloaded.ApprovalState() != ApprovalAmended {
		t.Fatalf("reloaded state = %q", reloaded.ApprovalState())
	}
	if count, found, err := store.RevisionCount("queue"); err != nil || !found || count != 2 {
		t.Fatalf("RevisionCount() = %d, %v, %v", count, found, err)
	}
}

// A hand-written short header whose approval names an older revision loads,
// and reads as amended since that approval.
func TestAShortHeaderApprovalOfAnOlderRevisionIsReported(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, designsHome+"/old.md", `---
id: old
kind: design
title: Old
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-08-17T12:00:00Z
    reason: the latest change
approved:
    revision: 1
    by: operator
    at: 2026-08-16T12:00:00Z
    reason: approved in conversation
since: 2
---
# Old
`)
	set, err := store.Load()
	if err != nil || len(set.Problems) != 0 {
		t.Fatalf("Load() = %v, %v", set.Problems, err)
	}
	old, _ := set.Find("old")
	if old.RevisionNumber() != 3 || old.ApprovalState() != ApprovalAmended || old.RevisionsSinceApproval() != 2 {
		t.Fatalf("old = %#v, state %q, %d since", old, old.ApprovalState(), old.RevisionsSinceApproval())
	}
}

// A header holding both forms, or a short form without its changed line, is
// refused, and an approval of a revision past the latest is too.
func TestAMalformedShortHeaderIsRefused(t *testing.T) {
	t.Parallel()

	for name, header := range map[string]string{
		"both forms":     "revision: 0\nchanged:\n    action: created\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\nrevisions:\n    - action: created\n      by: architect\n      at: 2026-08-17T12:00:00Z\n      reason: r\n",
		"no changed":     "revision: 0\n",
		"later approval": "revision: 0\nchanged:\n    action: created\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\napproved:\n    revision: 1\n    by: operator\n    at: 2026-08-17T12:00:00Z\n    reason: r\n",
	} {
		store := newStore(t)
		write(t, store, designsHome+"/bad.md", "---\nid: bad\nkind: design\ntitle: Bad\nstatus: active\n"+header+"---\n# Bad\n")
		set, err := store.Load()
		if err != nil {
			t.Fatalf("%s: Load() error = %v", name, err)
		}
		if _, found := set.Find("bad"); found || len(set.Problems) != 1 {
			t.Fatalf("%s: loaded a malformed header: %v", name, set.Problems)
		}
	}
}

// The report of a revision recorded by a role that does not own the document
// reads a short header's changed line.
func TestTheUnauthorizedRevisionReportReadsTheChangedLine(t *testing.T) {
	t.Parallel()

	for by, reported := range map[string]bool{"developer": true, "architect": false} {
		store := newStore(t)
		write(t, store, designsHome+"/d.md", "---\nid: d\nkind: design\ntitle: D\nstatus: active\nrevision: 4\nchanged:\n    action: amended\n    by: "+by+"\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n# D\n")
		set, err := store.Load()
		if err != nil || len(set.Problems) != 0 {
			t.Fatalf("Load() = %v, %v", set.Problems, err)
		}
		problem, found := problemOfKind(set.ReferenceProblems, ProblemUnauthorizedRevision)
		if found != reported {
			t.Fatalf("changed by the %s: reported %v, %#v", by, found, problem)
		}
		if found && !strings.Contains(problem.Reason, "the changed line records the developer") {
			t.Fatalf("problem = %#v", problem)
		}
	}
}

// Built takes exactly one of three values, on the kinds that describe code.
func TestBuiltTakesOneOfThreeValues(t *testing.T) {
	t.Parallel()

	for _, kind := range []Kind{KindDesign, KindSpecification, KindDecision, KindPart} {
		for _, value := range BuiltValues() {
			if problems := (Artifact{ID: "a", Kind: kind, Built: value}).builtProblems(); len(problems) != 0 {
				t.Fatalf("%s %q refused: %v", kind, value, problems)
			}
		}
		for _, value := range []Built{"history", "Built", "done", "partly"} {
			if problems := (Artifact{ID: "a", Kind: kind, Built: value}).builtProblems(); len(problems) == 0 {
				t.Fatalf("%s %q accepted", kind, value)
			}
		}
	}
	for _, kind := range []Kind{KindBrief, KindGoals, KindNonGoals, KindRules} {
		if problems := (Artifact{ID: "a", Kind: kind, Built: BuiltBuilt}).builtProblems(); len(problems) == 0 {
			t.Fatalf("built accepted on a %s", kind)
		}
	}
	history := Write{Action: WriteCreate, ID: "a", Kind: KindDesign, Title: "A", Directory: designsHome, Body: "x", Reason: "r", Built: "history"}
	if err := history.Validate(); err == nil || !strings.Contains(err.Error(), `built "history" must be "proposed", "partly built", or "built", or left out`) {
		t.Fatalf("Validate() = %v", err)
	}
	onGoals := Write{Action: WriteCreate, ID: "a", Kind: KindGoals, Title: "A", Directory: productHome, Body: "x", Reason: "r", Built: BuiltBuilt}
	if err := onGoals.Validate(); err == nil {
		t.Fatal("built accepted on a goals document")
	}

	store := newStore(t)
	write(t, store, designsHome+"/h.md", "---\nid: h\nkind: design\ntitle: H\nbuilt: history\nstatus: active\nrevision: 0\nchanged:\n    action: created\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n# H\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, found := set.Find("h"); found {
		t.Fatal("a header with built: history loaded")
	}
}

// A revision that gives built changes it, and one that leaves it out keeps it.
func TestARevisionKeepsBuiltUnlessItGivesIt(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "b", Kind: KindDesign, Title: "B", Directory: designsHome, Body: "# B", Reason: "r", Built: BuiltProposed}, moment()); err != nil {
		t.Fatal(err)
	}
	revised, err := store.Amend(domain.RoleArchitect, "b", Write{Action: WriteRevise, ID: "b", Body: "# B\n\nMore.", Reason: "r", Built: BuiltPartly}.Amendment(), moment())
	if err != nil || revised.Built != BuiltPartly {
		t.Fatalf("revised = %q, %v", revised.Built, err)
	}
	kept, err := store.Amend(domain.RoleArchitect, "b", Write{Action: WriteRevise, ID: "b", Body: "# B\n\nMore still.", Reason: "r"}.Amendment(), moment())
	if err != nil || kept.Built != BuiltPartly {
		t.Fatalf("kept = %q, %v", kept.Built, err)
	}
}

// A parent names one existing document; the harness writes the chain of
// parents under the title, and rewrites it on every write.
func TestTheParentLineIsWrittenUnderTheTitle(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome}
	create := func(id, parent string) error {
		_, err := store.Create(domain.RoleArchitect, Draft{ID: id, Kind: KindDesign, Title: strings.ToUpper(id), Directory: designsHome, Body: "# " + strings.ToUpper(id) + "\n\nText.", Reason: "r", Parent: parent}, moment())
		return err
	}
	if err := create("child", "nobody"); err == nil || !strings.Contains(err.Error(), `parent "nobody" names no document`) {
		t.Fatalf("a parent naming nothing was accepted: %v", err)
	}
	if err := store.CheckWrite(domain.RoleArchitect, Write{Action: WriteCreate, ID: "child", Kind: KindDesign, Title: "C", Directory: designsHome, Body: "x", Reason: "r", Parent: "nobody"}); err == nil {
		t.Fatal("CheckWrite accepted a parent naming nothing")
	}
	if err := create("top", ""); err != nil {
		t.Fatal(err)
	}
	if err := create("middle", "top"); err != nil {
		t.Fatal(err)
	}
	if err := create("leaf", "middle"); err != nil {
		t.Fatal(err)
	}
	if body := documentBody(t, store, designsHome+"/leaf.md"); body != "\n# LEAF\n\nPart of: top > middle\n\nText.\n" {
		t.Fatalf("leaf body = %q", body)
	}
	if body := documentBody(t, store, designsHome+"/top.md"); strings.Contains(body, PartOfPrefix) {
		t.Fatalf("a document with no parent has a Part of line: %q", body)
	}

	// A revision that leaves the parent out keeps it, and the line is written
	// afresh from the parents as they now stand, whatever the body carried.
	if _, err := store.Amend(domain.RoleArchitect, "middle", Amendment{Parent: ptr(""), Reason: "taken out of the tree"}, moment()); err != nil {
		t.Fatal(err)
	}
	body := "# LEAF\n\nPart of: something > stale\n\nNew text."
	revised, err := store.Amend(domain.RoleArchitect, "leaf", Amendment{Body: &body, Reason: "r"}, moment())
	if err != nil || revised.Parent != "middle" {
		t.Fatalf("revised = %#v, %v", revised, err)
	}
	if got := documentBody(t, store, designsHome+"/leaf.md"); got != "\n# LEAF\n\nPart of: middle\n\nNew text.\n" {
		t.Fatalf("leaf body = %q", got)
	}

	// A parent whose chain runs back through the document would be a loop.
	if _, err := store.Amend(domain.RoleArchitect, "middle", Amendment{Parent: ptr("leaf"), Reason: "r"}, moment()); err == nil || !strings.Contains(err.Error(), "loop") {
		t.Fatalf("a loop was accepted: %v", err)
	}
	if err := store.CheckWrite(domain.RoleArchitect, Write{Action: WriteRevise, ID: "middle", Body: "x", Reason: "r", Parent: "leaf"}); err == nil {
		t.Fatal("CheckWrite accepted a loop")
	}
}

func ptr[T any](value T) *T { return &value }

func TestPlacePartOf(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, body string
		chain      []string
		want       string
	}{
		{"added", "\n# T\n\nText.\n", []string{"a", "b"}, "\n# T\n\nPart of: a > b\n\nText.\n"},
		{"replaced", "\n# T\n\nPart of: x\n\nText.\n", []string{"a"}, "\n# T\n\nPart of: a\n\nText.\n"},
		{"removed", "\n# T\n\nPart of: x\n\nText.\n", nil, "\n# T\n\nText.\n"},
		{"title alone", "\n# T\n", []string{"a"}, "\n# T\n\nPart of: a\n"},
		{"no title", "\nText.\n", []string{"a"}, "\nPart of: a\n\nText.\n"},
		{"no title removed", "\nPart of: a\n\nText.\n", nil, "\nText.\n"},
		{"text right under the title", "# T\nText.", []string{"a"}, "# T\n\nPart of: a\n\nText."},
	} {
		if got := PlacePartOf(testCase.body, testCase.chain); got != testCase.want {
			t.Fatalf("%s: got %q, want %q", testCase.name, got, testCase.want)
		}
		// Writing it again changes nothing.
		once := PlacePartOf(testCase.body, testCase.chain)
		if twice := PlacePartOf(once, testCase.chain); twice != once {
			t.Fatalf("%s: not stable: %q then %q", testCase.name, once, twice)
		}
	}
}

// The approval state reads the header's since line, worked out as each
// revision is recorded, so revisions the header no longer holds never count
// against an approval they did not move. An approved goals document given its
// goals identifiers twice still reads as approved, and an amendment after
// counts once.
func TestTheSinceLineKeepsTheApprovalStateAcrossShortHeaders(t *testing.T) {
	t.Parallel()

	at := moment()
	goals := Artifact{
		ID: "v1-goals", Kind: KindGoals, Title: "Goals", Status: StatusActive,
		Revisions: []Revision{
			{Action: ActionCreated, By: domain.RoleProductManager, At: at, Reason: "created"},
			{Action: ActionIdentified, By: domain.RoleProductManager, At: at.Add(time.Hour), Reason: "identifiers"},
		},
		Approvals: []Approval{{Revision: 0, By: ApproverOperator, At: at, Reason: "approved"}},
	}
	short := goals.Short()
	// A second identity revision on top of the short header.
	short.Revisions = []Revision{{Action: ActionIdentified, By: domain.RoleProductManager, At: at.Add(2 * time.Hour), Reason: "more identifiers"}}
	rendered, err := render(short, "\n# Goals\n")
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := parse(rendered)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.RevisionNumber() != 2 || reloaded.ApprovalState() != ApprovalApproved || reloaded.RevisionsSinceApproval() != 0 {
		t.Fatalf("after two identity revisions: revision %d, state %q, %d since", reloaded.RevisionNumber(), reloaded.ApprovalState(), reloaded.RevisionsSinceApproval())
	}
	if changed, _ := reloaded.ChangedRevision(); changed.Action != ActionCreated {
		t.Fatalf("an identity revision replaced the changed line: %#v", changed)
	}
	reloaded.Revisions = []Revision{{Action: ActionAmended, By: domain.RoleProductManager, At: at.Add(3 * time.Hour), Reason: "restated"}}
	rendered, err = render(reloaded, "\n# Goals\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "since: 1\n") || strings.Contains(rendered, "\namended:") {
		t.Fatalf("header after an amendment:\n%s", rendered)
	}
	amended, err := parse(rendered)
	if err != nil {
		t.Fatal(err)
	}
	if amended.ApprovalState() != ApprovalAmended || amended.RevisionsSinceApproval() != 1 {
		t.Fatalf("after an amendment: state %q, %d since", amended.ApprovalState(), amended.RevisionsSinceApproval())
	}
	// An identity revision after the amendment leaves the changed line
	// naming the amendment, so no separate amended line is needed.
	amended.Revisions = []Revision{{Action: ActionIdentified, By: domain.RoleProductManager, At: at.Add(4 * time.Hour), Reason: "identifiers again"}}
	if summary, _ := amended.Summary(); summary.Changed.Reason != "restated" || summary.Amended != nil {
		t.Fatalf("summary = %#v", summary)
	}
}

// Where the latest revision that said something is not itself an amendment,
// the header keeps the latest amendment on an amended line of its own.
func TestTheAmendedLineKeepsTheLatestAmendment(t *testing.T) {
	t.Parallel()

	at := moment()
	design := Artifact{
		ID: "queue", Kind: KindDesign, Title: "Queue", Status: StatusActive,
		Revisions: []Revision{
			{Action: ActionCreated, By: domain.RoleArchitect, At: at, Reason: "created"},
			{Action: ActionAmended, By: domain.RoleArchitect, At: at.Add(time.Hour), Reason: "the order changed"},
		},
	}
	// A created revision cannot follow an amendment, so the case is a
	// short header whose changed line is not an amendment: built by hand.
	short := design.Short()
	short.Base.Changed = Revision{Action: ActionCreated, By: domain.RoleArchitect, At: at.Add(2 * time.Hour), Reason: "said again"}
	amendedLine := design.Revisions[1]
	short.Base.Amended = &amendedLine
	rendered, err := render(short, "\n# Queue\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "\namended:\n") || !strings.Contains(rendered, "the order changed") {
		t.Fatalf("header:\n%s", rendered)
	}
	reloaded, err := parse(rendered)
	if err != nil {
		t.Fatal(err)
	}
	if amended, ok := reloaded.AmendedRevision(); !ok || amended.Reason != "the order changed" {
		t.Fatalf("amended = %#v, %v", amended, ok)
	}
}
