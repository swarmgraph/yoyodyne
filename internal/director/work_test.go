package director

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Asked for a factory's status, the AI director is told what the factory is
// working on, read from the same `yoyo status --json` answer and nothing else:
// each run in progress and each approved change waiting to land, by title with
// its item's id, and "none" for a factory with nothing running.
func TestTheFactoryStatusToolNamesWhatAFactoryIsWorkingOn(t *testing.T) {
	cases := []struct {
		name     string
		standing string
		want     []string
		absent   []string
	}{
		{
			name: "runs in progress",
			standing: `{` + supervised + `,"running":[` +
				`{"run_id":"run-1","work_item_id":"shop-a1","title":"Checkout takes gift cards","phase":"reviewing"},` +
				`{"run_id":"run-2","work_item_id":"shop-b2","title":"Publishing the guide","phase":"cleaning_up","document_publication":true}` +
				`],"paused_runs":[{"run_id":"run-3","work_item_id":"shop-c3","title":"Refunds wait on the bank"}],"working":[]}`,
			want: []string{
				"Runs in progress:\n- Checkout takes gift cards (shop-a1), reviewing (run run-1)\n",
				"- Publishing the guide (shop-b2), a document publication, cleaning up (run run-2)\n",
				"Runs paused, holding no developer slot:\n- Refunds wait on the bank (shop-c3) (run run-3)\n",
				"Approved changes waiting to land: none\n",
			},
		},
		{
			name: "an approved change waiting to land",
			standing: `{` + supervised + `,"running":[],"working":[],` +
				`"not_startable":[{"work_item_id":"shop-d4","title":"Receipts by email","merge_queued":true},{"work_item_id":"shop-e5","title":"Held for a decision"}],` +
				`"also_held":[{"work_item_id":"shop-d4","title":"Receipts by email","merge_queued":true}],` +
				`"waiting_pull_requests":{"limit":2,"waiting":[{"number":42,"work_item_id":"shop-f6","title":"Tax by region","run_id":"run-6"}]}}`,
			want: []string{
				"Runs in progress: none\n",
				"Approved changes waiting to land:\n- Receipts by email (shop-d4), waiting in the merge queue\n- Tax by region (shop-f6), pull request #42 waiting for a person to merge it\n",
			},
			absent: []string{"shop-e5", "Receipts by email (shop-d4), waiting in the merge queue\n- Receipts by email"},
		},
		{
			name:     "nothing running",
			standing: `{` + supervised + `,"running":[],"working":[]}`,
			want:     []string{"shop is Idle", "Runs in progress: none\n", "Approved changes waiting to land: none\n"},
			absent:   []string{"Runs paused"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			machine := &fakeMachine{
				listing:  listing(home, "shop"),
				statuses: map[string]string{"/repos/shop/config.yaml": answer(c.standing)},
			}
			ai := AI{Reader: Reader{Self: "/opt/yoyo/bin/yoyo", Run: machine.run, Now: time.Now}, Home: home}
			said := ai.Use(context.Background(), &TurnRecord{}, ToolCall{Tool: "factory_status", Factory: "shop"})
			for _, want := range c.want {
				if !strings.Contains(said, want) {
					t.Errorf("the tool's answer lacks %q:\n%s", want, said)
				}
			}
			for _, absent := range c.absent {
				if strings.Contains(said, absent) {
					t.Errorf("the tool's answer carries %q:\n%s", absent, said)
				}
			}
			for _, call := range machine.calls {
				if !strings.Contains(call, "project list --json") && !strings.Contains(call, "status --json") {
					t.Fatalf("ran %q; want nothing read beyond the factory's own status", call)
				}
			}
		})
	}
}

// A status answer that says nothing about where the factory stands is never
// read as a factory with nothing running.
func TestWorkOfAnUnreadableAnswerSaysSo(t *testing.T) {
	for _, status := range []string{"", "not json", `{"error":"no tracker"}`} {
		if said := WorkOf([]byte(status)); !strings.Contains(said, "could not be read") || strings.Contains(said, "none") {
			t.Errorf("WorkOf(%q) = %q; want that it could not be read", status, said)
		}
	}
	said := WorkOf([]byte(`{"standing":{"running_problem":"the run store is locked"}}`))
	if !strings.Contains(said, "Runs in progress could not be read: the run store is locked") {
		t.Errorf("a running problem is not said: %q", said)
	}
}
