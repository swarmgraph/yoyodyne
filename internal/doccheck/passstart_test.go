package doccheck

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// refusingLander is the pipeline refusing to start the weekly header landing
// until it is let.
type refusingLander struct {
	lander
	refused error
}

func (l *refusingLander) LandDocumentHeaders(ctx context.Context, landing runstate.HeaderLanding) (runstate.State, bool, error) {
	if l.refused != nil {
		return runstate.State{}, false, l.refused
	}
	return l.lander.LandDocumentHeaders(ctx, landing)
}

// Each try the scheduled pass is refused is kept across restarts of the
// supervisor, and the first pass that starts ends the count. A pass that is
// never refused writes nothing.
func TestTriesToStartThePassAreCountedUntilOneStarts(t *testing.T) {
	t.Parallel()
	repo, documents, _, _, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &refusingLander{lander: lander{ending: runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}}}
	look := func(ctx context.Context, now time.Time) {
		t.Helper()
		// A new watch each time is the supervisor restarted.
		watch := &PassWatch{Record: record, Pass: func() (UpkeepPass, error) {
			pass := headerPass(t, repo, documents, record, monday, &land.lander, now)
			pass.Headers = land
			return pass, nil
		}}
		watch.Look(ctx, now)
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			watch.mu.Lock()
			running := watch.running
			watch.mu.Unlock()
			if !running {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("the pass did not end")
			}
		}
	}
	refused := func() []PassStart {
		t.Helper()
		starts, err := record.RefusedStarts()
		if err != nil {
			t.Fatal(err)
		}
		return starts
	}

	land.refused = errors.New("the landing was not started:\nit is in no epic")
	stopping, cancel := context.WithCancel(context.Background())
	cancel()
	look(stopping, at)
	if got := refused(); len(got) != 0 {
		t.Fatalf("a supervisor stopping recorded %+v", got)
	}
	look(context.Background(), at)
	look(context.Background(), at.Add(time.Hour))
	got := refused()
	if len(got) != 2 || !got[0].At.Equal(at) || !strings.Contains(got[1].Refused, "not started: it is in no epic") {
		t.Fatalf("refused = %+v, want both tries, the first at %s", got, at)
	}
	if checks, err := record.List(); err != nil || len(checks) != 3 {
		t.Fatalf("checks = %d, %v; want the lines about starts left out", len(checks), err)
	}
	land.refused = nil
	look(context.Background(), at.Add(2*time.Hour))
	if got := refused(); len(got) != 0 {
		t.Fatalf("after a pass that started, refused = %+v", got)
	}
}
