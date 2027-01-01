package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// epicChangeRequests tells the forge check which change requests an earlier build
// put to the Lead Product Manager instead of repairing, and which of them she
// answered (orchestrator's forgefeedback.go). It asks no session anything.
type epicChangeRequests struct{ parts components }

func epicChangeRequestsFrom(parts components) orchestrator.EarlierChangeRequests {
	return epicChangeRequests{parts}
}

// Asked reads the epics' progress with epic mode on or off, because what an
// earlier build left unrepaired stays so either way. With it off, files that
// cannot be read hold no repair up.
func (e epicChangeRequests) Asked(_ context.Context, member string, pullRequest int) (answered, unanswered []string, err error) {
	asked, err := e.asked(member, pullRequest)
	if err != nil || len(asked) == 0 {
		return nil, nil, err
	}
	var handled []report.Handling
	if e.parts.reports != nil {
		if handled, err = e.parts.reports.Handlings(); err != nil {
			return nil, nil, fmt.Errorf("read what the Lead Product Manager answered: %w", err)
		}
	}
	for _, one := range asked {
		if one.Question != "" && slices.ContainsFunc(handled, func(h report.Handling) bool { return h.ReportID == one.Question }) {
			answered = append(answered, one.ID)
		}
	}
	for _, one := range asked {
		if !slices.Contains(answered, one.ID) && !slices.Contains(unanswered, one.ID) {
			unanswered = append(unanswered, one.ID)
		}
	}
	return answered, unanswered, nil
}

func (e epicChangeRequests) asked(member string, pullRequest int) ([]epicprogress.AskedChangeRequest, error) {
	product := e.parts.config.Product.ID
	record, err := epicscope.Read(e.parts.stateRoot, product)
	if err != nil {
		return nil, err
	}
	view, err := epicprogress.Read(e.parts.stateRoot, product, record)
	if err != nil {
		if !record.On() {
			return nil, nil
		}
		return nil, err
	}
	return view.ChangeRequestsAsked(member, pullRequest), nil
}

// ToRepair writes that each is given to the ordinary repair.
func (e epicChangeRequests) ToRepair(_ context.Context, member string, pullRequest int, ids []string) error {
	asked, err := e.asked(member, pullRequest)
	if err != nil {
		return err
	}
	store, err := e.parts.epicProgress()
	if err != nil {
		return err
	}
	var problems []error
	for _, one := range asked {
		if slices.Contains(ids, one.ID) {
			problems = append(problems, store.ChangeRequestToRepair(one.Naming, one.ID))
		}
	}
	return errors.Join(problems...)
}
