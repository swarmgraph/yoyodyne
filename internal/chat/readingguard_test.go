package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// guardOff stands in for an adapter's refusal of a reading session whose guard
// the installed CLI would not run (backendapi.ReadingGuardRefusal).
type guardOff struct{}

func (guardOff) Error() string {
	return "the architect session was not started, because Claude Code 2.1.400 would not run the guard"
}

func (guardOff) ReadingGuardFinding() backendapi.LaunchSettingsCheck {
	return backendapi.LaunchSettingsCheck{Version: "2.1.400", NotInForce: []string{"its policy turns every hook off"}}
}

func newTestReadingGuard(t *testing.T) *runstate.LaunchSettingsHoldStore {
	t.Helper()
	store, err := runstate.NewReadingGuardHoldStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewReadingGuardHoldStore() error = %v", err)
	}
	return store
}

// Two turns the adapter did not start because their guard was not in force
// put one hold on the provider and file one critical report, and each fails
// marked as the role never having been asked, which a recurring pass reads as
// a wait rather than a failed firing.
func TestTurnsRefusedForTheirGuardHoldTheProviderOnceAndReportOnce(t *testing.T) {
	t.Parallel()

	holds := newTestReadingGuard(t)
	reports, err := runstate.NewReportStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	options := testOptions(t, &fakeBackend{errs: []error{guardOff{}, guardOff{}}})
	options.ReadingGuard = holds
	options.Reports = reports
	options.RepositoryID = "yoyodyne"
	session := openTestSession(t, options)

	for _, message := range []string{"what is next?", "and now?"} {
		_, err := session.Send(context.Background(), message)
		if !errors.Is(err, ErrReadingGuardOff) {
			t.Fatalf("Send(%q) error = %v, want the turn failed as one never started for want of its guard", message, err)
		}
		if !strings.Contains(err.Error(), "No reviewer or reading architect is started on") {
			t.Fatalf("Send(%q) error = %v, want the hold named", message, err)
		}
	}
	hold, found, err := holds.Standing()
	if err != nil || !found || hold.Refusals != 2 || hold.Version != "2.1.400" {
		t.Fatalf("Standing() = %+v, %t, %v, want one hold counting both turns", hold, found, err)
	}
	filed, err := reports.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(filed) != 1 || filed[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v, want exactly one critical report", filed)
	}
}

// A turn that read its checkout and was served lifts a hold on its own
// provider, and leaves a hold on another provider standing.
func TestAServedReadingTurnLiftsTheHoldOnItsOwnProvider(t *testing.T) {
	t.Parallel()

	holds := newTestReadingGuard(t)
	session := &Session{
		options: Options{ReadingGuard: holds, Provider: domain.BackendClaudeCode, ProductID: "yoyodyne", RepositoryID: "yoyodyne"},
		state:   runstate.Conversation{ProductID: "yoyodyne", Role: domain.RoleArchitect, ConversationID: "chat-architect"},
	}
	if err := session.noteReadingGuardOff(guardOff{}, domain.BackendClaudeCode); !errors.Is(err, ErrReadingGuardOff) {
		t.Fatalf("noteReadingGuardOff() = %v, want the turn marked as never asked", err)
	}
	if err := session.noteReadingGuardOff(errors.New("something else"), domain.BackendClaudeCode); err != nil {
		t.Fatalf("noteReadingGuardOff(other failure) = %v, want nothing noted", err)
	}
	session.noteReadingGuardServed(domain.BackendCodex)
	if _, found, _ := holds.Standing(); !found {
		t.Fatal("a turn served on another provider lifted the hold")
	}
	session.noteReadingGuardServed(domain.BackendClaudeCode)
	if _, found, _ := holds.Standing(); found {
		t.Fatal("a reading turn served on the held provider left the hold standing")
	}
}
