package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (w *checksWorld) missedSources(walks *int) MissedPassageSources {
	return MissedPassageSources{
		Tree: lendingReading.Tree, Commit: "head", Now: changesDay, Verification: w.verification(), Read: w.read,
		Files: func(ctx context.Context, commit string, paths []string) (map[string][]byte, error) {
			content, err := w.read(ctx, commit, paths[0])
			return map[string][]byte{paths[0]: content}, err
		},
		Landings: func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error) {
			*walks++
			return w.landings(ctx, commit, path, limit)
		},
		Items: func(context.Context) ([]beads.WorkItem, error) { return w.items, w.itemsErr },
	}
}

func (w *checksWorld) missed(t *testing.T) ([]MissedPassage, error) {
	t.Helper()
	walks := 0
	return new(PassagesWithWork).Missed(context.Background(), w.missedSources(&walks))
}

// edited is a document whose passage was edited with the outcome given at its
// latest revision, and lend.1 closed the days given ago.
func edited(outcomes string, days int, entries ...string) *checksWorld {
	evidence := ""
	if len(entries) > 0 {
		evidence = evidenceLines(entries...)
	}
	return &checksWorld{deliveryWorld: deliveryWorld{
		versions: []string{agreedAt(3, 3, "three weeks", outcomes, evidence), agreedAt(2, 2, "two weeks", "", "")},
		items:    []beads.WorkItem{{ID: "yoyodyne-lend1", Title: "Lend for longer", Status: "closed", ClosedAt: changesDay.AddDate(0, 0, -days)}},
	}}
}

func TestAPassageIsMissedOnceItsWorkClosedAndItIsStillNotMet(t *testing.T) {
	t.Parallel()

	newWork := outcomeLine("new-work", "yoyodyne-lend1")
	fails := []runstate.MainCheckRun{checkRun("", "0", 1, endedCheck("race", checkFailed))}
	passes := []runstate.MainCheckRun{checkRun("", "0", 1, endedCheck("race", checkPassed))}
	for name, each := range map[string]struct {
		world  *checksWorld
		change func(*checksWorld)
		says   string
	}{
		"nothing named":         {world: edited(newWork, 2), says: "More than a day later its state is not checked. No evidence is named"},
		"existing work, failed": {world: edited(outcomeLine("existing-work", "yoyodyne-lend1"), 2, "check:race"), change: func(w *checksWorld) { w.main.Runs = fails }, says: "“evidence 1”: failed. It failed"},
		"no result":             {world: edited(newWork, 2, "judgment:It reads well"), says: "“evidence 1”: not checked (no result yet). No judgment of it is recorded."},
		"verified":              {world: edited(newWork, 2, "check:race"), change: func(w *checksWorld) { w.main.Runs = passes }},
		"closed today":          {world: edited(newWork, 0)},
		"still open":            {world: edited(newWork, 2), change: func(w *checksWorld) { w.items[0].Status = "open" }},
		"already true":          {world: edited(outcomeLine("already-true", "the loan check"), 2)},
		"declined":              {world: edited(outcomeLine("declined", "too dear"), 2)},
		"no outcome":            {world: edited("", 2)},
	} {
		if each.change != nil {
			each.change(each.world)
		}
		found, err := each.world.missed(t)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if each.says == "" {
			if len(found) != 0 {
				t.Errorf("%s: reported %+v", name, found)
			}
			continue
		}
		if len(found) != 1 || found[0].Document != "lending" || found[0].Passage != "p1.1" || found[0].Changed != 3 || !strings.Contains(found[0].Says, each.says) ||
			!strings.Contains(found[0].Says, "Lending goals (goals), under “Goals”: “A tool is lent for three weeks.”") || !strings.Contains(found[0].Says, "“Lend for longer” (yoyodyne-lend1), closed at") {
			t.Errorf("%s: %+v", name, found)
		}
	}
}

// What could not be read this time is said rather than taken for a passage
// that was missed.
func TestAPassageIsNotCalledMissedOnARecordThatCouldNotBeRead(t *testing.T) {
	t.Parallel()

	newWork := outcomeLine("new-work", "yoyodyne-lend1")
	for name, change := range map[string]func(*checksWorld){
		"the checks":       func(w *checksWorld) { w.mainErr = errors.New("no such disk") },
		"the items":        func(w *checksWorld) { w.itemsErr = errors.New("no tracker") },
		"an unknown item":  func(w *checksWorld) { w.items = nil },
		"the history":      func(w *checksWorld) { w.landErr = errors.New("git stopped") },
		"no time of close": func(w *checksWorld) { w.items[0].ClosedAt = time.Time{} },
	} {
		world := edited(newWork, 2, "check:race")
		change(world)
		if found, err := world.missed(t); err == nil || len(found) != 0 {
			t.Errorf("%s: %+v, %v", name, found, err)
		}
	}
}

// A document's history is followed again only once the document has changed,
// and a wording that changed is a finding of its own.
func TestADocumentsHistoryIsFollowedOnlyWhenItChanges(t *testing.T) {
	t.Parallel()

	world := edited(outcomeLine("new-work", "yoyodyne-lend1"), 2)
	walks, reader := 0, new(PassagesWithWork)
	for range 3 {
		if found, err := reader.Missed(context.Background(), world.missedSources(&walks)); err != nil || len(found) != 1 || found[0].Changed != 3 {
			t.Fatalf("%+v, %v", found, err)
		}
	}
	if walks != 1 {
		t.Errorf("the history was followed %d times for one text", walks)
	}
	world.versions = append([]string{agreedAt(4, 4, "four weeks", outcomeLine("existing-work", "yoyodyne-lend1"), "")}, world.versions...)
	if found, err := reader.Missed(context.Background(), world.missedSources(&walks)); err != nil || len(found) != 1 || found[0].Changed != 4 || walks != 2 {
		t.Errorf("after the wording changed: %+v, %v, %d walks", found, err, walks)
	}
}

// An outcome of already true gives each entry it names, saying which the
// document no longer holds, and gives none where it was recorded in words.
func TestAnAlreadyTrueOutcomeNamesItsEvidenceEntries(t *testing.T) {
	t.Parallel()

	entries := evidenceLines("check:race", "judgment:It reads well")
	one := evidenceLines("check:race")
	outcomes, err := outcomesOf(t, "p1.1", agreedAt(4, 3, "three weeks", "", one),
		agreedAt(3, 3, "three weeks", outcomeLine("already-true", "evidence 1, evidence 2"), entries), agreedAt(2, 2, "two weeks", "", ""))
	if err != nil || len(outcomes.Edits) != 1 {
		t.Fatalf("%+v, %v", outcomes, err)
	}
	if named := outcomes.Edits[0].Evidence; len(named) != 2 || named[0] != (OutcomeEvidence{Name: "evidence 1"}) || named[1] != (OutcomeEvidence{Name: "evidence 2", Gone: true}) {
		t.Errorf("%+v", named)
	}
	outcomes, err = outcomesOf(t, "p1.1", agreedAt(3, 3, "three weeks", outcomeLine("already-true", "the loan check passed"), entries), agreedAt(2, 2, "two weeks", "", ""))
	if err != nil || len(outcomes.Edits) != 1 || outcomes.Edits[0].Evidence != nil {
		t.Errorf("in words: %+v, %v", outcomes, err)
	}
}
