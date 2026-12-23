package cli

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// Each management role is read with its agent and the interval of the first
// enabled task that wakes it, or of a turned-off one where none is enabled; a
// role no agent is configured for is left out, and each program manager
// instance keeps its own schedule.
func TestManagementRolesReadTheirAgentsAndIntervals(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		Agents: map[string]config.AgentConfig{
			"pm":        {Role: domain.RoleProductManager},
			"dm":        {Role: domain.RoleDevelopmentManager},
			"flow":      {Role: domain.RoleProgramManager},
			"developer": {Role: domain.RoleDeveloper},
		},
		RecurringTasks: map[string]config.RecurringTask{
			"a-dm-off":   {Role: domain.RoleDevelopmentManager, Every: config.Duration(3 * time.Hour)},
			"b-dm-on":    {Role: domain.RoleDevelopmentManager, Every: config.Duration(time.Hour), Enabled: true},
			"c-pm-off":   {Role: domain.RoleProductManager, Every: config.Duration(2 * time.Hour)},
			"d-pm-other": {Role: domain.RoleProductManager, Every: config.Duration(5 * time.Hour)},
		},
	}
	got := managementRoles(cfg)
	want := []readmodel.ManagedRole{
		{Role: domain.RoleProductManager, Agent: "pm", Every: 2 * time.Hour},
		{Role: domain.RoleDevelopmentManager, Agent: "dm", Every: time.Hour},
		{Role: domain.RoleProgramManager, Agent: "flow"},
	}
	if len(got) != len(want) {
		t.Fatalf("roles = %+v, want %+v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("roles = %+v, want %+v", got, want)
		}
	}
}
