package beads

import "testing"

func TestClosedAsDoneByNamesWhoClosedItAndWhere(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		item WorkItem
		want string
	}{
		"closed as done by a role": {WorkItem{Status: "closed", CloseReason: "Closed as done by the Lead Product Manager in conversation chat-1, after turn 507.\n\nReason: Already done."},
			"by the Lead Product Manager in conversation chat-1, after turn 507"},
		"open with the same words": {WorkItem{Status: "open", CloseReason: "Closed as done by the Lead Product Manager in conversation chat-1, after turn 507."}, ""},
		"retired":                  {WorkItem{Status: "closed", CloseReason: "Retired from the backlog without being done by the Lead Product Manager in conversation chat-1, after turn 507."}, ""},
		"no reason":                {WorkItem{Status: "closed"}, ""},
		"the words later on":       {WorkItem{Status: "closed", CloseReason: "Landed. Closed as done by the harness."}, ""},
	} {
		if got := test.item.ClosedAsDoneBy(); got != test.want {
			t.Errorf("%s: ClosedAsDoneBy() = %q, want %q", name, got, test.want)
		}
	}
}
