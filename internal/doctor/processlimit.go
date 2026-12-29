package doctor

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// checkRunProcessLimit is a warning where the configured limit on one run's
// processes is more than this machine lets it be, so whoever wrote it does not
// go on believing it holds. A limit that holds as written says nothing.
func (d *diagnosis) checkRunProcessLimit(resolved config.Resolved) []Finding {
	machine := execution.UserProcessLimit
	if d.env.UserProcessLimit != nil {
		machine = d.env.UserProcessLimit
	}
	configured, most := resolved.Config.Execution.RunProcesses(), machine()
	held := execution.RunProcessLimit(configured, most)
	if configured == 0 || held >= configured {
		return nil
	}
	return []Finding{{
		Check:   "run-process-limit",
		Status:  StatusWarning,
		Summary: fmt.Sprintf("execution.run_process_limit is %d, and one run may hold %d processes on this machine", configured, held),
		Detail:  fmt.Sprintf("this machine allows one user %d processes, and one run is never allowed more than a quarter of them", most),
		Remedy:  fmt.Sprintf("${EDITOR:-vi} %s", shellQuote(resolved.Path)),
	}}
}
