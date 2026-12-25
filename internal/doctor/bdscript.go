package doctor

import (
	"context"
	"errors"

	"github.com/mason-bryant/yoyodyne/internal/hookbd"
)

const bdScriptCheck = "bd-script"

// checkBDScript asks whether the bd script the supervisor writes is in the
// harness's tools folder and says what it should (internal/hookbd). It is a
// warning when it is not: bd's own Git hooks then run as they always did,
// outside the harness's turn at the store, and no run stops. A supervisor that
// is running writes it again within five minutes, and one that starts writes it
// before any part of the product starts, so the remedy is to start the product.
func (d *diagnosis) checkBDScript(ctx context.Context, repository string) Finding {
	finding := Finding{Check: bdScriptCheck, Status: StatusWarning, Remedy: "yoyo start"}
	const runs = "; until it is, bd's own Git hooks run outside the harness's turn at the store on every commit, worktree and merge here"
	root, err := d.stateRootPath()
	if err != nil {
		finding.Summary = "whether the bd script is in place could not be asked: the state root is not known"
		finding.Detail = err.Error()
		finding.Remedy = "export YOYODYNE_STATE_HOME=$HOME/.local/state/yoyodyne"
		return finding
	}
	want, err := hookbd.Wanted(ctx, d.env.Runner, d.lookPath, repository)
	if errors.Is(err, hookbd.ErrNoBD) {
		// No bd, so no bd hook runs anything; the tracker's own finding says
		// bd is missing.
		return Finding{Check: bdScriptCheck, Status: StatusOK, Summary: "bd is not installed, so none of its Git hooks runs and there is nothing for the bd script to keep quiet", Detail: err.Error()}
	}
	if err != nil {
		finding.Summary = "whether the bd script is the one the supervisor would write could not be asked" + runs
		finding.Detail = err.Error() + "; the supervisor's log says the same when it cannot write the script"
		return finding
	}
	found := hookbd.Inspect(root, want)
	switch found.State {
	case hookbd.Current:
		return Finding{Check: bdScriptCheck, Status: StatusOK, Summary: "the bd script is in place, so bd's own Git hooks do nothing in this repository", Detail: found.Detail}
	case hookbd.Missing:
		finding.Summary = "the bd script is not in the harness's tools folder" + runs
	default:
		finding.Summary = "the bd script in the harness's tools folder is not the one the supervisor would write" + runs
	}
	finding.Detail = found.Detail + "; the supervisor writes it as it starts, and a running supervisor writes it again within five minutes"
	return finding
}
