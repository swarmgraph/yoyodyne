package checkrun

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/followup"
)

// ItemClosed runs the check that a work item is closed, read from the tracker
// each time. An item the tracker cannot show, whether the tracker did not
// answer or holds no such item, leaves the check not run, which never passes.
type ItemClosed struct {
	Items interface {
		Show(ctx context.Context, id string) (beads.WorkItem, error)
	}
}

// Evaluate reads the item the follow-up's check names.
func (c ItemClosed) Evaluate(ctx context.Context, standing followup.FollowUp) Finding {
	id := standing.Check.Arguments[followup.ArgItem]
	if c.Items == nil {
		return Finding{CouldNotRun: "no tracker is wired to read the item from"}
	}
	item, err := c.Items.Show(ctx, id)
	if err != nil {
		return Finding{CouldNotRun: fmt.Sprintf("the tracker could not be read for %s: %s", id, strings.Join(strings.Fields(err.Error()), " "))}
	}
	if item.Status != "closed" {
		return Finding{Detail: fmt.Sprintf("%s is %s", id, item.Status)}
	}
	return Finding{Passed: true, Detail: id + " is closed"}
}
