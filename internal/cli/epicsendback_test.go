package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// movedUp writes the record of epic events with each event pulled, and every
// pass that falls due started for it, for eight hours from an hour ago, so each
// has moved up to the Lead Product Manager and been put on status as a problem.
func movedUp(t *testing.T, stateRoot string, events ...epicwake.Event) {
	t.Helper()
	now := time.Now().Add(-9 * time.Hour)
	store, err := epicwake.Open(stateRoot, "yoyodyne", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	for end := now.Add(8 * time.Hour); now.Before(end); now = now.Add(epicwake.Gather) {
		due, err := store.Owed(events)
		if err != nil {
			t.Fatal(err)
		}
		for role, owes := range due {
			if err := store.Woken(role, "pass-"+now.Format(time.RFC3339Nano)+string(role), owes.Events); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// The command status names gives work on status as a problem back to the role it
// moved up from, with the operator's reason and a fresh count, and is refused
// without a reason or where that role has no recurring task to wake it.
func TestEpicSendBackGivesRaisedWorkBackToItsRole(t *testing.T) {
	bench := newEpicBench(t)
	bench.config = writeConfig(t, configWithManagerSweep)
	movedUp(t, bench.stateRoot,
		epicwake.Event{Key: "stop", Role: domain.RoleDevelopmentManager, Items: []string{"yoyodyne-a.2"}, Says: "epic yoyodyne-a: decide the stopped run"},
		epicwake.Event{Key: "parts", Role: domain.RoleArchitect, Items: []string{"yoyodyne-b.1"}, Says: "epic yoyodyne-b: write the part descriptions"},
	)
	read := func() epicwake.Record {
		t.Helper()
		record, err := epicwake.Read(bench.stateRoot, "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	if raised := read().Raised(); len(raised) != 2 {
		t.Fatalf("raised = %+v; want both events on status", raised)
	}

	for _, refusal := range []struct {
		args  []string
		wants []string
	}{
		{[]string{"send-back", "yoyodyne-a.2"}, []string{"needs a reason"}},
		{[]string{"send-back", "yoyodyne-b.1", "--reason", "hers to write"}, []string{"the architect has no conversation a pass for yoyodyne-b.1 could be taken in", "no enabled recurring task wakes that role"}},
		{[]string{"send-back", "yoyodyne-loose", "--reason", "why"}, []string{"nothing to send back"}},
	} {
		before := read()
		_, stderr, code := bench.run(refusal.args...)
		if code != 1 {
			t.Fatalf("epic %v exited %d, want 1", refusal.args, code)
		}
		says(t, stderr, refusal.wants...)
		if after := read(); len(after.Raised()) != len(before.Raised()) {
			t.Fatalf("refused epic %v changed the record to %+v", refusal.args, after.Events)
		}
	}

	stdout := bench.does("send-back", "yoyodyne-a.2", "--reason", "her stop decision settles it")
	says(t, stdout, "sent back to the development manager, with its count of passes started again: epic yoyodyne-a: decide the stopped run",
		"the development manager is woken for it about 10 minutes after")
	record := read()
	for _, event := range record.Events {
		switch event.Key {
		case "stop":
			if event.Role != domain.RoleDevelopmentManager || event.Raised != nil || len(event.Woken) != 0 || event.SentBack == nil ||
				event.SentBack.By != epicwake.SentByOperator || event.SentBack.Reason != "her stop decision settles it" {
				t.Fatalf("event = %+v; want it the development manager's again, by the operator, with the reason", event)
			}
		case "parts":
			if event.Raised == nil {
				t.Fatalf("the architect's event was changed by sending back another: %+v", event)
			}
		}
	}
	if !strings.Contains(usageOf(t), "send-back <item>") {
		t.Fatal("the usage does not name send-back")
	}
}

func usageOf(t *testing.T) string {
	t.Helper()
	var usage strings.Builder
	printEpicUsage(&usage)
	return usage.String()
}
