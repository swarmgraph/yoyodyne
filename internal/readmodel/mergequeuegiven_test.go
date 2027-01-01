package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Status names who was given a sent-back change from what the queue recorded.
// An entry from before that was kept names the development manager where the
// record shows the change was put on the development manager's list, and
// otherwise says that who was given it is not recorded.
func TestStatusSaysWhoWasGivenASentBackChange(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC)
	when := " at " + localMoment(at)
	toManager := "given to the development manager" + when
	repair := runstate.MergeQueueHandback{At: at.Add(-time.Hour), Continuation: runstate.MergeQueueContinueRepair, Mover: "developer", Reason: "a check failed"}
	given := func(became *runstate.MergeQueueHandbackBecame) runstate.MergeQueueHandback {
		handback := repair
		handback.HandedBackAt, handback.Became = &at, became
		return handback
	}
	answer := func(answer runstate.MergeQueueHandbackAnswer) *runstate.MergeQueueHandbackBecame {
		return &runstate.MergeQueueHandbackBecame{Answer: answer}
	}
	reported, aside, decided := repair, repair, repair
	reported.Continuation, reported.ReportedAt = runstate.MergeQueueUnattributed, &at
	aside.SetAside, aside.SetAsideAt = "its run's record refused it", &at
	decided.Continuation, decided.SetAside, decided.SetAsideAt, decided.SetAsideBy, decided.DocketedAt = runstate.MergeQueueReleased, "it is stuck", &at, "the development manager", &at
	for name, test := range map[string]struct {
		handback runstate.MergeQueueHandback
		want     string
	}{
		"not given yet":                 {repair, "not given to anybody yet"},
		"the developer":                 {given(answer(runstate.HandbackToDeveloper)), "given to the developer" + when + " to bring it up to date"},
		"the development manager":       {given(answer(runstate.HandbackToDevelopmentManager)), toManager},
		"the document's owner":          {given(&runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDocumentOwner, Owner: domain.RoleArchitect}), "given to the " + domain.RoleArchitect.Title() + ", who owns the document," + when + " to revise it"},
		"back in the queue":             {given(answer(runstate.HandbackBackInQueue)), "put back in the queue" + when},
		"the harness":                   {given(answer(runstate.HandbackTakenUpByHarness)), "taken up again by the harness" + when},
		"nobody":                        {given(answer(runstate.HandbackItemClosed)), "given to nobody, because its work item was already closed"},
		"older, reported":               {reported, toManager},
		"older, set aside by the queue": {aside, toManager},
		"older, set aside by decision":  {decided, toManager},
		"older, given to its run":       {given(nil), "who was given it is not recorded"},
	} {
		entry := fixtureEntry(1, "yoyodyne-ifd.1", "Sent back", runstate.MergeQueueHarness)
		landing := runstate.NewMergeQueueLanding(entry)
		landing.Handback = &test.handback
		var read QueueEntryStanding
		if !placedByLanding(&read, landing) || !strings.Contains(read.Why, test.want) {
			t.Errorf("%s: status = %q, want it to say %q", name, read.Why, test.want)
		}
		if name != "not given yet" && strings.Contains(read.Why, "not given to anybody") || strings.Contains(read.Why, "next move") {
			t.Errorf("%s: status = %q", name, read.Why)
		}
	}
}
