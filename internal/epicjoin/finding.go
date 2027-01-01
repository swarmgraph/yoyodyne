package epicjoin

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// Where a finding or a build piece that an earlier build judged inside waits only
// for room, the harness asks the operator once, offering the add built from the
// identifiers, which is yes, and the remove, which is no and keeps it out; nothing
// waits on his answer.

// askFindingOperator files the one question a finding or a build piece that waits
// only for room owes the operator. Its identifier is written into the finding's record first, so a stop
// between the two writes files that same question at the next round and no second.
func (j Joiner) askFindingOperator(naming epicprogress.Naming, piece epicprogress.Piece) error {
	pile := &pile{reports: j.Evidence.Reports}
	if filed, err := pile.filed(piece.Question); err != nil || filed {
		return err
	}
	id := piece.Question
	if id == "" {
		var err error
		if id, err = report.NewID(); err != nil {
			return err
		}
		if id, err = j.Progress.Questioned(naming, piece.WorkItemID, piece.Judgment, id); err != nil {
			return err
		}
	}
	epic := naming.WorkItemID
	admitted := fmt.Sprintf("%s from %s as a finding that may belong to epic %s", piece.WorkItemID, piece.Finding, epic)
	if piece.Build != nil {
		admitted = fmt.Sprintf("%s to carry out %s in epic %s, read at commit %s", piece.WorkItemID, piece.Build.Describe(), epic, piece.Build.Commit)
	}
	message := fmt.Sprintf("A question for the operator about the scope of epic %s, for the reason %s: the Lead Product Manager admitted %s, and it did not join, because %s. "+
		"It starts nothing, and the epic carries on without waiting for your answer. "+
		"Answer with one of two commands: `%s` puts it in, so it starts as the epic's work; "+
		"`%s` keeps it out, records your answer and your words, and takes this question off every list.",
		epic, ownership.OperatorOwnHold, admitted, piece.WhyNotJoined(), piece.AddCommand(epic), epicprogress.KeepOutCommand(epic, piece.WorkItemID))
	return j.Evidence.Reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, RunID: report.FindingOperatorQuestionRun + epic,
		WorkItemID: piece.WorkItemID, DuringEpic: epic, Build: j.Evidence.Build, ProductID: j.Product, RepositoryID: j.Evidence.RepositoryID,
		Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: j.Now().UTC(),
	})
}
