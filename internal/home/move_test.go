package home

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// A bound repository whose state-root marker the move cannot reach is named as
// not moved and does not fail the last step: the move finishes, and that
// checkout follows the state on its next command by the marker in the earlier
// home.
func TestAMarkerTheMoveCannotReachIsNamedAndTheMoveFinishes(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	from, to := filepath.Join(base, "earlier"), filepath.Join(base, "machine-home")
	writeFile(t, filepath.Join(from, "products", "yoyodyne", "runs", "index.json"), "{}\n")
	unreachable := LeftBehind{What: "the state-root marker of yoyodyne", Path: "/nowhere/.git/yoyodyne/state-root", Why: "permission denied", Failed: true}
	waited := 0
	migration, outcome, err := CarryOut(context.Background(), CarryOutOptions{
		MigrateOptions:    MigrateOptions{From: from, To: to},
		FollowRootMarkers: func(string, string) ([]Moved, []LeftBehind) { return nil, []LeftBehind{unreachable} },
		Wait:              func(context.Context, time.Duration) error { waited++; return nil },
	})
	if err != nil || !outcome.Finished || waited != 0 {
		t.Fatalf("CarryOut() = %+v, %v after %d waits; want it finished with no retry", outcome, err, waited)
	}
	if !migration.Failed() || !leftNamed(migration, unreachable.Path) {
		t.Fatalf("left behind = %+v, want the unreachable marker named as not moved", migration.LeftBehind)
	}
	if moved, ok := MovedTo(from); !ok || !SameDirectory(moved, to) {
		t.Fatalf("the earlier home's marker names %q, %v; want %s", moved, ok, to)
	}
}

func leftNamed(migration Migration, path string) bool {
	for _, left := range migration.LeftBehind {
		if left.Path == path && left.Failed {
			return true
		}
	}
	return false
}
