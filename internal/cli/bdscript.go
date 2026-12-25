package cli

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/hookbd"
)

// bdScriptEvery is how often the supervisor looks at the bd script again once
// it has written it at its start.
const bdScriptEvery = 5 * time.Minute

// bdScript is the supervisor's upkeep of the bd script first on every launched
// process's search path (internal/hookbd): written as the supervisor starts,
// before any part of the product is, and written again whenever what is there
// differs from what this build would write, such as after bd has moved.
type bdScript struct {
	stateRoot  string
	repository string
	log        func(format string, args ...any)
	last       time.Time
	said       string
}

func (b *bdScript) Name() string { return "bd-script" }

// Look writes the script when it is due, every bdScriptEvery.
func (b *bdScript) Look(ctx context.Context, now time.Time) {
	if !b.last.IsZero() && now.Before(b.last.Add(bdScriptEvery)) {
		return
	}
	b.last = now
	b.ensure(ctx)
}

// ensure writes the script if it differs, and says so once for each new
// account: a failure repeated every five minutes is said the first time.
func (b *bdScript) ensure(ctx context.Context) {
	want, err := hookbd.Wanted(ctx, nil, nil, b.repository)
	said := ""
	switch {
	case err != nil:
		said = "the bd script that keeps bd's Git hooks from running outside the harness's turn was not written: " + err.Error()
	default:
		written, err := hookbd.Ensure(b.stateRoot, want)
		if err == nil {
			execution.PutToolsFirst(hookbd.Folder(b.stateRoot))
		}
		switch {
		case err != nil:
			said = "the bd script that keeps bd's Git hooks from running outside the harness's turn was not written: " + err.Error()
		case written == hookbd.Wrote:
			said = "wrote the bd script at " + hookbd.Path(b.stateRoot) + ", handing calls to " + want.RealBD + " and doing nothing in bd's Git hooks in " + want.SharedGit
		}
	}
	if said != "" && said != b.said && b.log != nil {
		b.log("%s", said)
	}
	b.said = said
}
