package readmodel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// deliveryWorld is a lending document's versions, newest first, and the
// records its delivery is read from.
type deliveryWorld struct {
	versions []string
	items    []beads.WorkItem
	itemsErr error
	epics    []EpicItems
	epicsErr error
	goals    goal.Set
	queues   MergeQueues
	merges   []doccoverage.Merge
	older    int
	mergeErr error
	landErr  error
	asked    int
}

var lendingReading = DesignDocuments{Commit: "head", Tree: []TreeDocument{{ID: "lending", Kind: "goals", Title: "Lending goals", Path: "docs/lending.md", Address: "/documents/lending"}}}

func (w *deliveryWorld) landings(_ context.Context, _, _ string, limit int) ([]doccoverage.Commit, error) {
	if w.landErr != nil {
		return nil, w.landErr
	}
	commits := []doccoverage.Commit{}
	for i := range w.versions[:min(limit, len(w.versions))] {
		commits = append(commits, doccoverage.Commit{ID: fmt.Sprint(i), At: changesDay.AddDate(0, 0, -i)})
	}
	return commits, nil
}

func (w *deliveryWorld) read(_ context.Context, commit, _ string) ([]byte, error) {
	var i int
	if commit != "head" {
		_, _ = fmt.Sscan(commit, &i)
	}
	if w.versions[i] == "" {
		return nil, errors.New("not held")
	}
	return []byte(w.versions[i]), nil
}

func (w *deliveryWorld) records() DeliveryRecords {
	return DeliveryRecords{
		Items:  func(context.Context) ([]beads.WorkItem, error) { return w.items, w.itemsErr },
		Epics:  func() ([]EpicItems, error) { return w.epics, w.epicsErr },
		Goals:  func() (goal.Set, error) { return w.goals, nil },
		Queues: func() (MergeQueues, error) { return w.queues, nil },
		Merges: func(_ context.Context, _ string, limit int) ([]doccoverage.Merge, int, error) {
			w.asked = limit
			return w.merges, w.older, w.mergeErr
		},
	}
}

func (w *deliveryWorld) passage(t *testing.T) PassageDelivery {
	t.Helper()
	delivery, err := ReadPassageDelivery(context.Background(), lendingReading, "lending", "p1.1", w.landings, w.read, w.records())
	if err != nil {
		t.Fatal(err)
	}
	return delivery
}

func (w *deliveryWorld) document(t *testing.T) DocumentDelivery {
	t.Helper()
	delivery, err := ReadDocumentDelivery(context.Background(), lendingReading, "lending", w.landings, w.read, w.records())
	if err != nil {
		t.Fatal(err)
	}
	return delivery
}

func serving(passage string, revision int) string {
	return "Goal served: something else\n" + goal.ServedPassage{Document: "lending", Passage: passage, Revision: revision}.Note()
}

func workItem(id, title, status, notes string) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: title, Status: status, Notes: notes}
}

// listed is a list's items by id, each with what the panel says of its link.
func listed(items []DeliveryItem) string {
	var said []string
	for _, item := range items {
		said = append(said, item.ID+" | "+item.Title+" | "+item.State+" | "+item.Says)
	}
	return strings.Join(said, "\n")
}

func TestADeliveryListsWorkLinkedByEitherSideAndSaysWhich(t *testing.T) {
	t.Parallel()

	const settled = "settled:\n    - revision: 2\n      passage: p1.1\n      outcome: existing-work\n      names: ex-both\n"
	world := &deliveryWorld{
		versions: []string{
			agreedAt(3, 3, "three weeks", outcomeLine("new-work", "ex-document"), settled),
			agreedAt(2, 2, "two weeks", outcomeLine("open", ""), "open_edits:\n    - revision: 2\n      passage: p1.1\n      next: architect\n      opened: 2026-08-21T12:00:00Z\n"),
			agreedAt(1, 1, "one week", "", ""),
		},
		items: []beads.WorkItem{
			workItem("ex-both", "Lend a ladder", "open", serving("p1.1", 3)),
			workItem("ex-document", "Lend a drill", "open", ""),
			workItem("ex-item", "Lend a saw", "in_progress", serving("p1.1", 3)),
			workItem("ex-elsewhere", "Fix the door", "open", "Serves passage: other p1.1 at revision 3"),
		},
	}
	records := world.records()
	records.Placed = []WorkItemRow{{ID: "ex-item", State: WorkItemWorkedOn, Detail: DetailInReview}}
	delivery, err := ReadPassageDelivery(context.Background(), lendingReading, "lending", "goals/1", world.landings, world.read, records)
	if err != nil {
		t.Fatal(err)
	}
	want := "ex-both | Lend a ladder | Not finished | Recorded by both: the work item, at revision 3, and the document, for its revision 2.\n" +
		"ex-document | Lend a drill | Not finished | Recorded by the document only, for its revision 3.\n" +
		"ex-item | Lend a saw | Being worked on | Recorded by the work item, at revision 3."
	if got := listed(delivery.Open); got != want {
		t.Fatalf("open work:\n%s\nwant:\n%s", got, want)
	}
	if placed, not := delivery.Open[2], delivery.Open[0]; placed.StateKey != WorkItemWorkedOn || placed.DetailKey != DetailInReview || not.StateKey != "" || not.DetailKey != "" {
		t.Fatalf("the keys the colour comes from: %+v, and %+v for an item not placed", placed, not)
	}
	if delivery.Open[2].Detail != "In review" || delivery.Checks == nil || delivery.Checks.State != PassageNotChecked || len(delivery.Unread) != 0 {
		t.Fatalf("delivery = %+v", delivery)
	}
}

func TestAGoalsAttributedWorkIsListedApartWithNoRevision(t *testing.T) {
	t.Parallel()

	stated := goal.Goal{Statement: "A tool is lent for three weeks.", ArtifactID: "lending", InForce: true}
	world := &deliveryWorld{
		versions: []string{agreedAt(3, 3, "three weeks", "", "")},
		goals:    goal.Set{Sources: []string{"lending"}, Goals: []goal.Goal{stated}},
		items: []beads.WorkItem{
			workItem("ex-goal", "Lend a ladder", "open", goal.Note(stated.Statement)),
			workItem("ex-other", "Fix the door", "open", goal.Note("Doors open.")),
		},
		epics: []EpicItems{{ID: "ex-epic", Items: []string{"ex-goal"}}},
	}
	delivery := world.passage(t)
	if len(delivery.Open) != 0 || len(delivery.Attributed) != 1 || delivery.Attributed[0].ID != "ex-goal" ||
		!strings.Contains(delivery.Attributed[0].Says, "The revision it was admitted against was not recorded.") || delivery.Attributed[0].Flag != nil {
		t.Fatalf("delivery = %+v", delivery)
	}
	if len(delivery.Epics) != 1 || delivery.Epics[0].Passages[0].Revision != nil {
		t.Fatalf("epics = %+v", delivery.Epics)
	}
}

// An epic is listed with every passage its items serve, each at the revision
// the item recorded, and the passage opens as that revision left it.
func TestAnEpicLeadsToEachPassageItServesAtItsRevision(t *testing.T) {
	t.Parallel()

	world := &deliveryWorld{
		versions: []string{agreedAt(3, 3, "three weeks", "", ""), agreedAt(2, 2, "two weeks", "", ""), agreedAt(1, 1, "one week", "", "")},
		items: []beads.WorkItem{
			workItem("ex-epic", "Lending works", "open", ""),
			workItem("ex-1", "Lend a ladder", "open", serving("p1.1", 3)),
			workItem("ex-2", "Lend a drill", "closed", serving("p1.1", 2)+"\nServes passage: gone p4.4 at revision 7"),
		},
		epics: []EpicItems{{ID: "ex-epic", Items: []string{"ex-1", "ex-2"}}, {ID: "ex-unrelated", Items: []string{"ex-9"}}},
	}
	delivery := world.passage(t)
	if len(delivery.Epics) != 1 || delivery.Epics[0].Title != "Lending works" {
		t.Fatalf("epics = %+v", delivery.Epics)
	}
	var said []string
	for _, passage := range delivery.Epics[0].Passages {
		said = append(said, fmt.Sprintf("%s %s %d %s %s", passage.Document, passage.Passage, *passage.Revision, passage.Address, passage.Name))
	}
	want := "lending p1.1 3 /documents/lending#p1.1 Lending goals (goals), under “Goals”: “A tool is lent for three weeks.”\n" +
		"lending p1.1 2 /documents/lending#p1.1 Lending goals (goals), under “Goals”: “A tool is lent for three weeks.”\n" +
		"gone p4.4 7  A passage of a document that is not in the tree as last read"
	if got := strings.Join(said, "\n"); got != want {
		t.Fatalf("passages:\n%s\nwant:\n%s", got, want)
	}

	for revision, expected := range map[int][2]string{
		3: {"A tool is lent for three weeks.", "It reads the same now."},
		2: {"A tool is lent for two weeks.", "Its words have changed since."},
		9: {"", "What it said at revision 9 was not found in the document's history on the main branch."},
	} {
		then, err := ReadPassageAtRevision(context.Background(), lendingReading, "lending", "p1.1", revision, world.landings, world.read)
		if err != nil || then.Words != expected[0] || then.Says != expected[1] {
			t.Errorf("at revision %d: %+v, %v", revision, then, err)
		}
	}
}

func TestLandedChangesComeFromTheQueueAndThenFromMergeCommits(t *testing.T) {
	t.Parallel()

	key := runstate.MergeQueueKey{TargetBranch: "main"}
	at := changesDay.Add(time.Hour)
	world := &deliveryWorld{
		versions: []string{agreedAt(3, 3, "three weeks", "", "")},
		items: []beads.WorkItem{
			workItem("ex-1", "Lend a ladder", "closed", serving("p1.1", 3)),
			workItem("ex-2.4", "Lend a drill", "closed", serving("p1.1", 3)),
			workItem("ex-3", "Lend a saw", "closed", serving("p1.1", 3)),
		},
		queues: fixtureQueues{keys: []runstate.MergeQueueKey{key},
			entries:  map[string][]runstate.MergeQueueEntry{"main": {{EntryID: "mqe-1", WorkItemID: "ex-1"}, {EntryID: "mqe-2", WorkItemID: "ex-unlinked"}}},
			landings: map[string]runstate.MergeQueueLanding{"mqe-1": {Completion: &runstate.MergeQueueCompletion{Landed: "aaaa", QueueAt: at}}}},
		merges: []doccoverage.Merge{
			{Commit: doccoverage.Commit{ID: "bbbb", At: at}, Subject: "ex: merge queue candidate for ex-1 Lend a ladder"},
			{Commit: doccoverage.Commit{ID: "cccc", At: at}, Subject: "ex: ex-22 Lend a drill for ex-3"},
			{Commit: doccoverage.Commit{ID: "dddd", At: at}, Subject: "Merge pull request #7 from somebody/yoyodyne/ex-2-4/68c6707c"},
			{Commit: doccoverage.Commit{ID: "eeee", At: at}, Subject: "Merge branch 'main' into yoyodyne/ex-3/68c6707c"},
		},
		older: 12,
	}
	delivery := world.passage(t)
	landed := map[string]string{}
	for _, item := range delivery.Landed {
		for _, landing := range item.Landed {
			landed[item.ID] += landing.Commit + " " + landing.Says
			if !landing.At.Equal(at) {
				t.Errorf("%s landed at %s", item.ID, landing.At)
			}
		}
	}
	if len(landed) != 2 || landed["ex-1"] != "aaaa from the merge queue's record" || landed["ex-2.4"] != "dddd from the first line of its merge commit" {
		t.Fatalf("landed = %v", landed)
	}
	if len(delivery.Closed) != 1 || delivery.Closed[0].ID != "ex-3" || delivery.MergesNotRead != 12 || world.asked != MaxDeliveryMerges {
		t.Fatalf("closed = %+v, not read = %d, asked = %d", delivery.Closed, delivery.MergesNotRead, world.asked)
	}
}

func TestWorkOnAnOlderRevisionIsFlaggedUntilRecordedAgainOrClosed(t *testing.T) {
	t.Parallel()

	item := workItem("ex-1", "Lend a ladder", "open", serving("p1.1", 2))
	item.Origin.AdmittedBy = domain.RoleDevelopmentManager
	world := &deliveryWorld{
		versions: []string{agreedAt(4, 3, "three weeks", "", "")},
		// Neither work with no passage line nor work recorded since is flagged.
		items: []beads.WorkItem{item, workItem("ex-2", "Lend a drill", "open", serving("p1.1", 3)), workItem("ex-3", "Fix the door", "open", "Goal served: doors")},
	}
	delivery, conflicts := world.passage(t), world.document(t)
	if len(delivery.Open) != 2 || len(conflicts.Flagged) != 1 || len(delivery.Removed) != 0 {
		t.Fatalf("open = %s\nflagged = %s", listed(delivery.Open), listed(conflicts.Flagged))
	}
	for _, flag := range []*DeliveryFlag{delivery.Open[0].Flag, conflicts.Flagged[0].Flag} {
		if flag == nil || flag.Next != "development manager" || flag.Open != "p1.1" || flag.State != "Based on an older revision" ||
			!strings.Contains(flag.Says, "last recorded against revision 2, and revision 3 has changed") || !strings.Contains(flag.Says, "The development manager moves it next") {
			t.Fatalf("flag = %+v", flag)
		}
	}
	if delivery.Open[1].Flag != nil {
		t.Fatalf("work recorded against the current words is flagged: %+v", delivery.Open[1].Flag)
	}

	// The serves action adds a newer line, and the older one stays.
	world.items[0].Notes += "\n" + serving("p1.1", 4)
	if delivery, conflicts = world.passage(t), world.document(t); delivery.Open[0].Flag != nil || len(conflicts.Flagged) != 0 {
		t.Fatalf("recorded again, still flagged: %+v", conflicts.Flagged)
	}
	world.items[0].Notes, world.items[0].Status = serving("p1.1", 2), "closed"
	if delivery, conflicts = world.passage(t), world.document(t); delivery.Closed[0].Flag != nil || len(conflicts.Flagged) != 0 {
		t.Fatalf("closed, still flagged: %+v", conflicts.Flagged)
	}
}

func TestWorkNamingARemovedPassageIsFlaggedWithTheRevisionThatRemovedIt(t *testing.T) {
	t.Parallel()

	two := func(revision int) string {
		return lendingAt(revision, "    - id: p1.1\n      at: goals/1\n      words: A tool\n      changed: 1\n    - id: p1.2\n      at: goals/2\n      words: A fee\n      changed: 1\n",
			"Intro.\n\n## Goals\n\n- A tool is lent for a week.\n- A fee is paid each year.\n")
	}
	world := &deliveryWorld{
		versions: []string{agreedAt(4, 1, "a week", "", ""), agreedAt(3, 1, "a week", "", ""), two(2), two(1)},
		items:    []beads.WorkItem{workItem("ex-1", "Collect the fee", "open", serving("p1.2", 2)), workItem("ex-2", "Post the fee", "open", serving("p7.7", 2))},
	}
	delivery, conflicts := world.passage(t), world.document(t)
	for _, flagged := range [][]DeliveryItem{delivery.Removed, conflicts.Flagged} {
		if len(flagged) != 2 {
			t.Fatalf("flagged = %+v", flagged)
		}
		if flag := flagged[0].Flag; !strings.Contains(flag.Says, "recorded against revision 2, and revision 3 removed the passage") || !strings.Contains(flag.Passage, "A fee is paid each year.") ||
			flag.Open != "" || flag.Next != "Lead Product Manager" || !strings.Contains(flag.Says, "The Lead Product Manager moves it next, by recording that the work no longer serves the passage") {
			t.Fatalf("flag = %+v", flag)
		}
		if flag := flagged[1].Flag; !strings.Contains(flag.Says, "Which revision removed it was not found in its latest 100 changes.") {
			t.Fatalf("flag = %+v", flag)
		}
	}
	world.versions[2] = ""
	if flag := world.document(t).Flagged[0].Flag; !strings.Contains(flag.Says, "gone from this document by revision 3; a change between could not be read") {
		t.Fatalf("flag past an unread change = %+v", flag)
	}
	if flag := world.document(t).Flagged[1].Flag; !strings.Contains(flag.Says, "Which revision removed it is not known: 1 change to the document could not be read.") {
		t.Fatalf("flag not found past an unread change = %+v", flag)
	}
	world.landErr = errors.New("git was stopped")
	conflicts = world.document(t)
	if said := strings.Join(conflicts.Unread, "\n"); !strings.Contains(said, "for the revision that removed a passage: git was stopped") {
		t.Fatalf("unread = %s", said)
	}
	for _, item := range conflicts.Flagged {
		if !strings.Contains(item.Flag.Says, "Its history could not be read, so which revision removed the passage is not known.") || strings.Contains(item.Flag.Says, "latest 100") {
			t.Fatalf("flag with no history = %+v", item.Flag)
		}
	}
	world.items[0].Status, world.items[1].Status = "closed", "closed"
	if flagged := world.document(t).Flagged; len(flagged) != 0 {
		t.Fatalf("closed, still flagged: %+v", flagged)
	}
}

// A document whose text or header cannot be read is said to be unread, never to
// have lost the passage.
func TestADocumentThatCannotBeReadIsNotSaidToHaveLostItsPassage(t *testing.T) {
	t.Parallel()

	whole := agreedAt(3, 3, "three weeks", "", "")
	broken := strings.Replace(whole, "revision: 3\nchanged:", "revision: [\nchanged:", 1)
	reading := lendingReading
	reading.Tree = append([]TreeDocument{{ID: "fees", Kind: "goals", Title: "Fee goals", Path: "docs/fees.md", Address: "/documents/fees"}}, reading.Tree...)
	for name, each := range map[string]struct {
		fees    string
		err     error
		called  string
		unreads int
	}{
		"text not read":   {err: errors.New("git was stopped"), called: "Fee goals (goals), a passage that could not be read", unreads: 1},
		"header not read": {fees: broken, called: "Fee goals (goals), a passage that could not be read", unreads: 1},
		"passage gone":    {fees: whole, called: "Fee goals (goals), a passage its text no longer holds"},
	} {
		world := &deliveryWorld{versions: []string{whole},
			items: []beads.WorkItem{workItem("ex-1", "Lend a ladder", "open", serving("p1.1", 3)+"\nServes passage: fees p2.1 at revision 1\nServes passage: fees p2.2 at revision 1")},
			epics: []EpicItems{{ID: "ex-epic", Items: []string{"ex-1"}}}}
		read := func(ctx context.Context, commit, path string) ([]byte, error) {
			if path == "docs/fees.md" {
				return []byte(each.fees), each.err
			}
			return world.read(ctx, commit, path)
		}
		delivery, err := ReadPassageDelivery(context.Background(), reading, "lending", "p1.1", world.landings, read, world.records())
		if err != nil {
			t.Fatal(err)
		}
		served := delivery.Epics[0].Passages
		if len(served) != 3 || served[1].Name != each.called || served[2].Name != each.called || served[1].Address != "" {
			t.Errorf("%s: passages = %+v", name, served)
		}
		// Two passages of one unread document name it once.
		if len(delivery.Unread) != each.unreads || each.unreads == 1 && !strings.HasPrefix(delivery.Unread[0], "Fee goals (goals), which an epic's work serves: ") {
			t.Errorf("%s: unread = %q", name, delivery.Unread)
		}
	}

	// The older words are still shown where the document as it stands now cannot
	// be read, and nothing is said of what it holds.
	world := &deliveryWorld{versions: []string{"", whole}}
	for name, now := range map[string]string{"text not read": "", "header not read": broken} {
		world.versions[0] = now
		then, err := ReadPassageAtRevision(context.Background(), lendingReading, "lending", "p1.1", 3, world.landings, world.read)
		if err != nil || then.Words != "A tool is lent for three weeks." ||
			!strings.HasPrefix(then.Says, "Whether its words have changed since is not known, because the document as it stands now could not be read: ") {
			t.Errorf("%s: %+v, %v", name, then, err)
		}
	}
	if _, err := ReadPassageDelivery(context.Background(), lendingReading, "lending", "p1.1", world.landings, func(context.Context, string, string) ([]byte, error) { return []byte(broken), nil }, world.records()); err == nil || errors.Is(err, ErrNoSuchPassage) || !strings.Contains(err.Error(), "could not be read") {
		t.Errorf("an identity asked for past an unread header = %v", err)
	}
}

func TestADeliverySaysWhatItLeftOutAndWhatItCouldNotRead(t *testing.T) {
	t.Parallel()

	world := &deliveryWorld{versions: []string{agreedAt(3, 3, "three weeks", outcomeLine("new-work", "ex-1"), "")}}
	for i := range MaxDeliveryItems + 7 {
		world.items = append(world.items, workItem(fmt.Sprintf("ex-%d", i), "Lend a tool", "open", serving("p1.1", 3)))
	}
	if delivery := world.passage(t); len(delivery.Open) != MaxDeliveryItems || delivery.LeftOut != 7 {
		t.Fatalf("listed %d, left out %d", len(delivery.Open), delivery.LeftOut)
	}

	world.items, world.itemsErr = nil, errors.New("the tracker is locked")
	world.epicsErr, world.mergeErr = errors.New("the epics could not be read: torn"), errors.New("git was stopped")
	world.queues = fixtureQueues{keysErr: errors.New("the queue is torn")}
	delivery := world.passage(t)
	said := strings.Join(delivery.Unread, "\n")
	for _, expected := range []string{"the work items: the tracker is locked", "the epics could not be read: torn", "the merge queue's record of what landed: the queue is torn", "the merge commits on the main branch: git was stopped"} {
		if !strings.Contains(said, expected) {
			t.Errorf("unread lacks %q:\n%s", expected, said)
		}
	}
	// The document's own side of a link is still shown.
	if len(delivery.Open) != 1 || delivery.Open[0].Title != "A work item whose title could not be read" {
		t.Fatalf("open = %+v", delivery.Open)
	}
	if conflicts := world.document(t); len(conflicts.Unread) != 1 {
		t.Fatalf("conflicts = %+v", conflicts)
	}
}

func TestAGoalIsMatchedByItsIdentifierAndOtherwiseByItsWords(t *testing.T) {
	t.Parallel()

	named := goal.Goal{Identity: "lend-tools", Statement: "Old words.", ArtifactID: "lending"}
	plain := goal.Goal{Statement: "A tool is lent.", ArtifactID: "lending"}
	for _, each := range []struct {
		stated goal.Goal
		words  string
		want   bool
	}{
		{named, "[lend-tools] A tool is lent. Supports: sharing.", true}, {named, "[lend-more] A tool is lent.", false}, {named, "Old words.", false},
		{plain, "A tool is lent. Supports: sharing.", true}, {plain, "A fee is paid.", false},
	} {
		if got := isGoal(each.stated, "lending", each.words); got != each.want {
			t.Errorf("isGoal(%q, %q) = %t", each.stated.Reference(), each.words, got)
		}
	}
	if isGoal(plain, "other", "A tool is lent.") {
		t.Error("a goal of another document matched")
	}
}

// Recording that the work no longer serves the passage ends either flag while
// the item stays open, and naming the passage again links it again.
func TestAnEndedLinkEndsItsFlagWhileTheItemStaysOpen(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ passage, state string }{
		"an older revision": {"p1.1", "Based on an older revision"},
		"a removed passage": {"p7.7", "Serves a removed passage"},
	} {
		world := &deliveryWorld{versions: []string{agreedAt(4, 3, "three weeks", "", "")},
			items: []beads.WorkItem{workItem("ex-1", "Lend a ladder", "open", serving(test.passage, 2))}}
		if flagged := world.document(t).Flagged; len(flagged) != 1 || flagged[0].Flag.State != test.state || !strings.Contains(flagged[0].Flag.Says, "no longer serves") {
			t.Fatalf("%s: flagged = %+v", name, flagged)
		}
		world.items[0].Notes += "\n" + goal.ServedPassage{Document: "lending", Passage: test.passage}.EndedNote()
		delivery, conflicts := world.passage(t), world.document(t)
		if len(conflicts.Flagged)+len(delivery.Open)+len(delivery.Removed) != 0 || world.items[0].Status != "open" {
			t.Errorf("%s ended: flagged = %s\nopen = %s\nremoved = %s", name, listed(conflicts.Flagged), listed(delivery.Open), listed(delivery.Removed))
		}
		world.items[0].Notes += "\n" + serving(test.passage, 2)
		if flagged := world.document(t).Flagged; len(flagged) != 1 {
			t.Errorf("%s named again: flagged = %s", name, listed(flagged))
		}
	}
}

func TestALinkOnlyTheDocumentStillRecordsSaysTheWorkEndedIt(t *testing.T) {
	t.Parallel()

	world := &deliveryWorld{versions: []string{agreedAt(3, 3, "three weeks", outcomeLine("new-work", "ex-1"), "")},
		items: []beads.WorkItem{workItem("ex-1", "Lend a ladder", "open", serving("p1.1", 2)+"\n"+goal.ServedPassage{Document: "lending", Passage: "p1.1"}.EndedNote())},
		epics: []EpicItems{{ID: "ex-epic", Items: []string{"ex-1"}}}}
	const says = "Recorded by the document only, for its revision 3. The work item has since recorded that it no longer serves this passage."
	delivery := world.passage(t)
	if len(delivery.Open) != 1 || delivery.Open[0].Says != says || delivery.Open[0].Flag != nil {
		t.Errorf("open = %+v", delivery.Open)
	}
	if len(delivery.Epics) != 1 || len(delivery.Epics[0].Passages) != 1 || delivery.Epics[0].Passages[0].Says != says {
		t.Errorf("epics = %+v", delivery.Epics)
	}
}
