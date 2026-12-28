package finishedwork_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type tracker struct {
	items map[string]beads.WorkItem
	notes map[string][]string
}

func (t *tracker) Show(_ context.Context, id string) (beads.WorkItem, error) {
	item, found := t.items[id]
	if !found {
		return beads.WorkItem{}, errors.New("no such item")
	}
	return item, nil
}

func (t *tracker) AppendNote(_ context.Context, id, note string) error {
	if t.notes == nil {
		t.notes = map[string][]string{}
	}
	t.notes[id] = append(t.notes[id], note)
	item := t.items[id]
	item.Notes = strings.TrimSpace(item.Notes + "\n\n" + note)
	t.items[id] = item
	return nil
}

func store(t *testing.T) *runstate.FollowUpStore {
	t.Helper()
	kept, err := runstate.NewFollowUpStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return kept
}

var moment = time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)

func carried() *tracker {
	return &tracker{items: map[string]beads.WorkItem{
		"ex-1": {ID: "ex-1", Title: "Recover the stopped run", Status: "open", Priority: 0, Executor: domain.ConversationWith(domain.RoleDevelopmentManager)},
		"ex-2": {ID: "ex-2", Title: "A developer's item", Status: "open", Priority: 2},
		"ex-3": {ID: "ex-3", Title: "The architect's item", Status: "open", Priority: 2, Executor: domain.ConversationWith(domain.RoleArchitect)},
		"ex-5": {ID: "ex-5", Title: "Her own item", Status: "open", Priority: 2, Executor: domain.ConversationWith(domain.RoleProductManager)},
		"ex-6": {ID: "ex-6", Title: "A program manager's item", Status: "open", Priority: 2, Executor: domain.ConversationWith(domain.RoleProgramManager)},
		"ex-4": {ID: "ex-4", Title: "Already closed", Status: "closed", Priority: 2, Executor: domain.ConversationWith(domain.RoleDevelopmentManager)},
	}}
}

// Recording a finish writes one note on the item and one follow-up, about the
// item, waited on by the carrying role, owned by the Lead Product Manager,
// whose check is the item being closed and whose origin is the carrying role.
func TestARecordedFinishWritesOneNoteAndOneFollowUp(t *testing.T) {
	t.Parallel()
	items, kept := carried(), store(t)
	recorded, err := finishedwork.Record(context.Background(), items, items, kept, domain.RoleDevelopmentManager, "ex-1", "the run is recovered\nand landed", "in conversation chat-1, after turn 4", moment)
	if err != nil {
		t.Fatal(err)
	}
	if notes := items.notes["ex-1"]; len(notes) != 1 || !strings.Contains(notes[0], "Finished by the development manager, in conversation chat-1, after turn 4") || !strings.HasSuffix(notes[0], "Reason: the run is recovered and landed") {
		t.Fatalf("notes = %q, want one note naming the role, where, and the reason on one line", notes)
	}
	listed, err := kept.List()
	if err != nil || len(listed) != 1 {
		t.Fatalf("follow-ups = %+v, %v; want exactly one", listed, err)
	}
	f := listed[0]
	if f.ID != recorded.FollowUp.ID || f.State != followup.StateOpen || f.Owner != ownership.MoverProductManager || f.Waits != ownership.MoverDevelopmentManager ||
		f.Origin != (followup.Origin{Kind: followup.OriginRole, Role: domain.RoleDevelopmentManager}) ||
		f.Check.Name != followup.CheckItemClosed || f.Check.Arguments[followup.ArgItem] != "ex-1" ||
		len(f.About) != 1 || f.About[0] != (followup.Subject{Kind: followup.SubjectWorkItem, ID: "ex-1"}) || len(f.Blocks.Items) != 0 {
		t.Fatalf("follow-up = %+v", f)
	}
	// A priority 0 item's deadlines are the follow-ups design's for priority 0.
	if !f.BackToOwnerAt.Equal(moment.Add(time.Hour)) || !f.ToManagerAt.Equal(moment.Add(4*time.Hour)) {
		t.Fatalf("deadlines = %v, %v", f.BackToOwnerAt, f.ToManagerAt)
	}
	if !finishedwork.Is(f) {
		t.Fatal("the follow-up written is not read back as finished work")
	}
	if reason, found := finishedwork.ReasonIn(items.items["ex-1"].Notes); !found || reason != "the run is recovered and landed" {
		t.Fatalf("reason read back = %q, %v", reason, found)
	}
}

// Each refusal writes nothing: an item another role's conversation carries or
// a developer run carries, a closed item, and one already recorded finished.
func TestEachRefusalWritesNothing(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		item string
		role domain.AgentRole
		want string
	}{
		{name: "a developer's item", item: "ex-2", role: domain.RoleDevelopmentManager, want: "names no role's conversation"},
		{name: "another role's item", item: "ex-3", role: domain.RoleDevelopmentManager, want: "architect's conversation"},
		{name: "the Lead Product Manager's own item", item: "ex-5", role: domain.RoleProductManager, want: "close ex-5 yourself"},
		{name: "a role with no right to", item: "ex-6", role: domain.RoleProgramManager, want: "may not record work finished"},
		{name: "a closed item", item: "ex-4", role: domain.RoleDevelopmentManager, want: "already closed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			items, kept := carried(), store(t)
			_, err := finishedwork.Record(context.Background(), items, items, kept, test.role, test.item, "done", "", moment)
			if !errors.Is(err, finishedwork.ErrRefused) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Record = %v, want a refusal saying %q", err, test.want)
			}
			if listed, _ := kept.List(); len(listed) != 0 || len(items.notes) != 0 {
				t.Fatalf("a refusal wrote %d follow-ups and notes %v", len(listed), items.notes)
			}
		})
	}
	t.Run("already recorded", func(t *testing.T) {
		t.Parallel()
		items, kept := carried(), store(t)
		if _, err := finishedwork.Record(context.Background(), items, items, kept, domain.RoleArchitect, "ex-3", "the design landed", "", moment); err != nil {
			t.Fatal(err)
		}
		_, err := finishedwork.Record(context.Background(), items, items, kept, domain.RoleArchitect, "ex-3", "again", "", moment.Add(time.Minute))
		if !errors.Is(err, finishedwork.ErrRefused) || !errors.Is(err, finishedwork.ErrAlreadyRecorded) || !strings.Contains(err.Error(), "already recorded finished") {
			t.Fatalf("a second record = %v, want it refused", err)
		}
		if listed, _ := kept.List(); len(listed) != 1 || len(items.notes["ex-3"]) != 1 {
			t.Fatalf("the refused second record wrote: %d follow-ups, %d notes", len(listed), len(items.notes["ex-3"]))
		}
	})
	t.Run("no reason", func(t *testing.T) {
		t.Parallel()
		items, kept := carried(), store(t)
		if _, err := finishedwork.Record(context.Background(), items, items, kept, domain.RoleDevelopmentManager, "ex-1", "  ", "", moment); !errors.Is(err, finishedwork.ErrRefused) {
			t.Fatalf("a record with no reason = %v, want it refused", err)
		}
		if listed, _ := kept.List(); len(listed) != 0 || len(items.notes) != 0 {
			t.Fatal("a refusal for no reason wrote something")
		}
	})
}

// The item waits under the Lead Product Manager's heading with the role's
// reason until it is closed or sent back; sending it back closes the
// follow-up as hers with her reason, and the item then waits under no heading.
func TestTheHeadingAndSendingBack(t *testing.T) {
	t.Parallel()
	items, kept := carried(), store(t)
	if _, err := finishedwork.Record(context.Background(), items, items, kept, domain.RoleDevelopmentManager, "ex-1", "the run is recovered", "", moment); err != nil {
		t.Fatal(err)
	}
	listed, _ := kept.List()
	all := []beads.WorkItem{items.items["ex-1"], items.items["ex-2"]}
	heading := finishedwork.Heading(listed, all)
	for _, want := range []string{finishedwork.HeadingTitle, "Recover the stopped run (ex-1)", "finished by the development manager", "reason: the run is recovered"} {
		if !strings.Contains(heading, want) {
			t.Fatalf("heading does not say %q:\n%s", want, heading)
		}
	}
	if _, found, err := finishedwork.SendBack(kept, "ex-2", "not done", moment); found || err != nil {
		t.Fatalf("sending back an item nothing was recorded finished for = %v, %v", found, err)
	}
	closed, found, err := finishedwork.SendBack(kept, "ex-1", "the merge has not landed yet", moment.Add(time.Hour))
	if err != nil || !found {
		t.Fatalf("SendBack = %v, %v", found, err)
	}
	if closed.State != followup.StateClosed || closed.Closed.By != followup.ClosedByOwner || closed.Closed.Reason != "the merge has not landed yet" {
		t.Fatalf("closed = %+v", closed)
	}
	listed, _ = kept.List()
	if finishedwork.Heading(listed, all) != "" {
		t.Fatal("an item sent back is still under the heading")
	}
	if back, found := finishedwork.SentBackFor(listed, "ex-1"); !found || back.Closed.Reason != "the merge has not landed yet" {
		t.Fatalf("SentBackFor = %+v, %v", back, found)
	}
	// Recording it finished again after a send-back is allowed.
	if _, err := finishedwork.Record(context.Background(), items, items, kept, domain.RoleDevelopmentManager, "ex-1", "now it landed", "", moment.Add(2*time.Hour)); err != nil {
		t.Fatalf("recording again after a send-back: %v", err)
	}
	listed, _ = kept.List()
	if _, found := finishedwork.SentBackFor(listed, "ex-1"); found {
		t.Fatal("an item recorded finished again still reads as sent back")
	}
}
