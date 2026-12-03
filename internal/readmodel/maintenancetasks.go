package readmodel

import (
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MaintenanceTaskRecord is the reconcile sweep's count of its cleanups that
// keep failing. It is satisfied by *runstate.MaintenanceTaskStore.
type MaintenanceTaskRecord interface {
	Read() (runstate.MaintenanceTasks, error)
}

// readHandedOnTasks reads the cleanups the maintenance pass handed to the
// development manager, adding to the factory problems' unread sources where the
// count could not be read: the entries it would have set apart then stay among
// the problems rather than disappearing.
func readHandedOnTasks(sources Sources, problem string) ([]runstate.MaintenanceTask, string) {
	if sources.MaintenanceTasks == nil {
		return nil, problem
	}
	record, err := sources.MaintenanceTasks.Read()
	if err != nil {
		return nil, joinProblems(problem, "which cleanups the maintenance pass handed to the development manager could not be read, so their runs are shown as stalled: "+err.Error())
	}
	return record.HandedOn(), problem
}
