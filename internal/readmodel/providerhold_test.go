package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fakeProviderHolds struct {
	hold     runstate.LaunchSettingsHold
	standing bool
	fail     error
}

func (f fakeProviderHolds) Standing() (runstate.LaunchSettingsHold, bool, error) {
	return f.hold, f.standing, f.fail
}

func heldProvider() runstate.LaunchSettingsHold {
	return runstate.LaunchSettingsHold{
		SchemaVersion: runstate.LaunchSettingsHoldSchemaVersion, ProductID: "yoyodyne",
		Provider: domain.BackendClaudeCode, Version: "2.1.400", Build: "abc123",
		NotInForce: []string{"its policy turns every hook off"},
		Since:      moment.Add(-time.Hour), LastSeen: moment, Refusals: 3,
	}
}

// entriesWithID is every entry carrying the id.
func entriesWithID(entries []Attention, id string) []Attention {
	var found []Attention
	for _, entry := range entries {
		if entry.Kind == AttentionHold && entry.ID == id {
			found = append(found, entry)
		}
	}
	return found
}

// While a provider hold stands it is on the attention line once and among the
// factory problems, as the harness's, in the sentence its record states it in
// and with what lifts it; once the record is gone, neither carries it.
func TestAProviderHoldIsShownWhileItStandsAndNotAfterItLifts(t *testing.T) {
	t.Parallel()

	for _, held := range []struct {
		name  string
		id    string
		set   func(*Sources, LaunchSettingsHolds)
		what  []string
		whose string
	}{
		{"reading guard", HoldReadingGuard, func(s *Sources, h LaunchSettingsHolds) { s.ReadingGuardHolds = h },
			[]string{"No reviewer or reading architect is started on claude-code", "2.1.400", "its policy turns every hook off", "Reviews and architect turns wait on this"},
			"lifts by itself once a reviewer or reading architect starts on that provider"},
		{"developer launch settings", HoldLaunchSettings, func(s *Sources, h LaunchSettingsHolds) { s.LaunchSettingsHolds = h },
			[]string{"No developer is started on claude-code", "2.1.400", "its policy turns every hook off"},
			"lifts by itself once a check finds the settings in force again"},
	} {
		t.Run(held.name, func(t *testing.T) {
			t.Parallel()

			sources := quietSources()
			held.set(&sources, fakeProviderHolds{hold: heldProvider(), standing: true})
			standing := ReadStanding(context.Background(), sources)

			needs := entriesWithID(standing.NeedsHuman, held.id)
			if len(needs) != 1 {
				t.Fatalf("needs a human = %+v, want the hold exactly once", standing.NeedsHuman)
			}
			entry := needs[0]
			if entry.Mover != ownership.MoverHarness || entry.ProviderHold == nil || !entry.Named() {
				t.Fatalf("entry = %+v, want the harness's, the hold carried, and named wherever it falls", entry)
			}
			for _, want := range held.what {
				if !strings.Contains(entry.What(), want) {
					t.Errorf("what = %q, want %q in it", entry.What(), want)
				}
			}
			if whose := entry.Whose(); !strings.HasPrefix(whose, ownership.MoverHarness.Possessive()) || !strings.Contains(whose, held.whose) || !strings.Contains(whose, "nothing is released by hand") {
				t.Errorf("whose = %q, want the harness's with what lifts it", whose)
			}
			if !entry.Since().Equal(moment.Add(-time.Hour)) {
				t.Errorf("since = %s, want when the hold began", entry.Since())
			}
			if got := entriesWithID(standing.FactoryProblems, held.id); len(got) != 1 {
				t.Errorf("factory problems = %+v, want the hold among them once", standing.FactoryProblems)
			}
			if rendered := standing.Render(); !strings.Contains(rendered, held.what[0]) {
				t.Errorf("status lines = %q, want the hold said in them", rendered)
			}

			held.set(&sources, fakeProviderHolds{})
			lifted := ReadStanding(context.Background(), sources)
			if got := entriesWithID(lifted.NeedsHuman, held.id); len(got) != 0 {
				t.Errorf("needs a human after the hold lifted = %+v, want it gone", got)
			}
			if got := entriesWithID(lifted.FactoryProblems, held.id); len(got) != 0 {
				t.Errorf("factory problems after the hold lifted = %+v, want it gone", got)
			}
			if strings.Contains(lifted.Render(), held.what[0]) {
				t.Errorf("status lines after the hold lifted still say it: %q", lifted.Render())
			}
		})
	}
}

// A hold record that cannot be read is said, rather than read as no hold.
func TestAnUnreadableProviderHoldIsSaid(t *testing.T) {
	t.Parallel()

	sources := quietSources()
	sources.ReadingGuardHolds = fakeProviderHolds{fail: errors.New("permission denied")}
	standing := ReadStanding(context.Background(), sources)
	if got := entriesWithID(standing.NeedsHuman, HoldReadingGuard); len(got) != 0 {
		t.Fatalf("needs a human = %+v, want no hold invented over a record nobody could read", got)
	}
	if !strings.Contains(standing.FactoryProblemsProblem, "whether reviewers and reading architects are held on their provider's guard could not be read") {
		t.Fatalf("factory problems problem = %q, want the unreadable record named", standing.FactoryProblemsProblem)
	}
}
