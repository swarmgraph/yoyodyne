package epicjoin

import (
	"errors"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// unknownProgress writes what becomes of a paid call whose result cannot be
// known. It is satisfied by the store of internal/epicprogress.
type unknownProgress interface {
	UnknownReported(naming epicprogress.Naming, id, reportID string) error
	UnknownHandled(naming epicprogress.Naming, id, reportID string) error
}

// unknownCalls files the report each paid call held only in an open epic's
// progress owes once its result cannot be known, writing the report's identifier
// beside the result first, and renews the reservation once that report is
// handled, so the call is made once more. The first report is the development
// manager's and any later one the Lead Product Manager's; nothing more is sent
// until the latest is handled, and nothing is read from a handling's words
// (docs/designs/epic-mode-design.md, section 9, step 2 of "The steps that
// needed a record").
// A start whose reservation another record holds is that record's, a run's
// among them, and is left to it. A judgment an earlier build asked for, of a piece
// or of a change request, is passed over: no session makes one now, so nothing is
// asked about the call and it is never made again.
func (j Joiner) unknownCalls() error {
	progress, writes := j.Progress.(unknownProgress)
	if !writes || j.Evidence.Reports == nil {
		return nil
	}
	view, err := j.read()
	if err != nil || !view.Record.On() {
		return err
	}
	var owed []func(filed map[string]bool, handled map[string]report.Handling) error
	for _, epic := range view.Record.OpenEpics() {
		naming := epicprogress.Of(epic)
		if view.Unreadable(naming) != "" {
			continue
		}
		for _, reserved := range view.UnknownResults(naming) {
			if reserved.HeldBy != "" || reserved.Judged() {
				continue
			}
			owed = append(owed, func(filed map[string]bool, handled map[string]report.Handling) error {
				reportID := reserved.Result.Report
				switch {
				case reportID == "":
					unknown, err := j.unknownReport(naming, reserved, "", j.Now())
					if err == nil {
						err = progress.UnknownReported(naming, reserved.ID, unknown.ID)
					}
					if err == nil {
						err = j.Evidence.Reports.Append(unknown)
					}
					return err
				case !filed[reportID]:
					// Written and kept from being filed by a stop: filed under that identifier.
					unknown, err := j.unknownReport(naming, reserved, reportID, reserved.Result.At)
					if err == nil {
						err = j.Evidence.Reports.Append(unknown)
					}
					return err
				case handled[reportID].ReportID != "":
					return progress.UnknownHandled(naming, reserved.ID, reportID)
				}
				return nil
			})
		}
	}
	if len(owed) == 0 {
		return nil
	}
	filed, handled, err := j.reportsRead()
	if err != nil {
		return err
	}
	var problems []error
	for _, one := range owed {
		problems = append(problems, one(filed, handled))
	}
	return errors.Join(problems...)
}

// unknownReport is the report about one reservation's unknown result, under the
// identifier given or a new one, naming the epic and what the call was for.
func (j Joiner) unknownReport(naming epicprogress.Naming, reserved epicprogress.Reservation, id string, at time.Time) (report.Report, error) {
	to := reserved.UnknownReportFor()
	again := ""
	if len(reserved.Unknowns) > 0 {
		again = fmt.Sprintf(" It was made once more after %d earlier report(s) about it were handled, and this result cannot be known either.", len(reserved.Unknowns))
	}
	message := fmt.Sprintf("In epic %s, a paid call was made and its result cannot be known: %s (reserved as %s; %s).%s Handle this report once you have decided about it: the harness then makes the call once more, and sends nothing for it until then.",
		naming.WorkItemID, oneline.Fold(reserved.For, report.MaxMessageBytes/4), reserved.ID, oneline.Fold(reserved.Result.Says, report.MaxMessageBytes/4), again)
	if why, refused := reserved.Result.Refusal(); refused {
		if again != "" {
			again = fmt.Sprintf(" It was made once more after %d earlier report(s) about it were handled.", len(reserved.Unknowns))
		}
		message = fmt.Sprintf("In epic %s, %s (reserved as %s) answered, and its answer was refused, so nothing of it was kept: %s.%s It is not made again on its own, because the same inputs would very likely be refused the same way. Decide what has to change first; once you handle this report, the harness makes it once more under the same reservation.",
			naming.WorkItemID, oneline.Fold(reserved.For, report.MaxMessageBytes/4), reserved.ID, oneline.Fold(why, report.MaxMessageBytes/4), again)
	}
	collected, err := report.Collect([]report.Entry{{Severity: report.SeverityWarning, Message: message, For: to}}, report.Attribution{
		Role:         report.HarnessReporter,
		RunID:        "epic-call:" + reserved.ID,
		WorkItemID:   naming.WorkItemID,
		Build:        j.Evidence.Build,
		ProductID:    j.Product,
		RepositoryID: j.Evidence.RepositoryID,
	}, at)
	if err != nil {
		return report.Report{}, fmt.Errorf("report the unknown result of %s: %w", reserved.ID, err)
	}
	unknown := collected[0]
	if id != "" {
		unknown.ID = id
	}
	unknown.DuringEpic = naming.WorkItemID
	return unknown, nil
}
