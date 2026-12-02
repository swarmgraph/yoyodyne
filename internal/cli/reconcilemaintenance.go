package cli

import (
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maintenanceTasksFrom is the sweep's count of its cleanups that keep failing,
// kept under the product's state, with the report pile a hand-off is filed in.
// A store that cannot be opened leaves the sweep trying every clean-up on every
// pass, as it did before the count existed.
func maintenanceTasksFrom(parts components) *orchestrator.MaintenanceTasks {
	store, err := runstate.NewMaintenanceTaskStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	tasks := &orchestrator.MaintenanceTasks{
		Record:      store,
		Build:       buildinfo.Commit(),
		Attribution: passFailureAttribution(parts.config),
	}
	if parts.reports != nil {
		tasks.Reports = parts.reports
	}
	return tasks
}

// printMaintenanceTasks says what the sweep made of its cleanups that keep
// failing: each handed to the development manager, each put off because it was
// and is not due, and each that has stopped failing.
func printMaintenanceTasks(stdout, stderr io.Writer, pass orchestrator.MaintenanceTaskPass) {
	for _, handed := range pass.HandedOn {
		fmt.Fprintf(stdout, "handed to the development manager after failing the same way on %d passes in a row: %s\n", runstate.MaintenanceTaskPassesBeforeHandOff, handed)
	}
	for _, putOff := range pass.PutOff {
		fmt.Fprintf(stdout, "not tried this pass, because it was handed to the development manager and is tried once a day: %s\n", putOff)
	}
	for _, stopped := range pass.Stopped {
		fmt.Fprintf(stdout, "not tried, because the development manager stopped trying it: %s\n", stopped)
	}
	for _, cleared := range pass.Cleared {
		fmt.Fprintf(stdout, "no longer failing, so it waits on nobody: %s\n", cleared)
	}
	if pass.Problem != "" {
		fmt.Fprintf(stderr, "the count of failing cleanups: %s\n", pass.Problem)
	}
}

// conversationCleanups is where the development manager's decision about a
// clean-up the maintenance pass handed to her is recorded, for her
// conversation and no other: the same record the sweep counts in, so the next
// pass reads it.
func conversationCleanups(parts components, role domain.AgentRole) chat.HandedOnCleanups {
	if role != domain.RoleDevelopmentManager {
		return nil
	}
	store, err := runstate.NewMaintenanceTaskStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	return store
}
