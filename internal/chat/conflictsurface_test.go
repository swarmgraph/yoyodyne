package chat

// A conflict-surface line written partly as a sentence is admitted, and the
// role that wrote it is told which of its words the scheduler leaves out.

import (
	"strings"
	"testing"
)

func TestAnAdmissionNamesTheWordsItsConflictSurfaceLineLeavesOut(t *testing.T) {
	t.Parallel()

	reply, tracker := admitWith(t, `{"action":"create","kind":"bug","title":"Widen the status line",`+
		`"description":"Fix it.\nconflict-surface: the surface the internal/surface package","goal":"`+recordedGoal+`","reason":"r"}`)
	if len(tracker.created) != 1 || len(reply.Actions) != 1 || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the creation carried out", reply.Actions)
	}
	summary := reply.Actions[0].Summary
	for _, want := range []string{`"the", "surface", "package"`, "conflict-surface:", "left out"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary = %q, want it to contain %q", summary, want)
		}
	}
	if strings.Contains(summary, `"internal/surface"`) || strings.Contains(summary, "declares nothing") {
		t.Fatalf("summary = %q, want the path kept and the line still declaring it", summary)
	}
}

func TestIgnoredSurfaceClauseSaysWhenTheLineDeclaresNothing(t *testing.T) {
	t.Parallel()

	if clause := ignoredSurfaceClause("t", "conflict-surface: internal/surface, docs/work.md"); clause != "" {
		t.Fatalf("clause = %q, want nothing said about a line of paths", clause)
	}
	if clause := ignoredSurfaceClause("t", "no marker here at all"); clause != "" {
		t.Fatalf("clause = %q, want nothing said where there is no line", clause)
	}
	clause := ignoredSurfaceClause("", "conflict-surface: the surface the status line names")
	if !strings.Contains(clause, `"the", "surface", "status", "line", "names"`) || !strings.Contains(clause, "declares nothing") {
		t.Fatalf("clause = %q, want every word named and the line said to declare nothing", clause)
	}
	long := ignoredSurfaceClause("conflict-surface: a b c d e f g h i j")
	if !strings.Contains(long, "and 2 more") {
		t.Fatalf("clause = %q, want the words past the limit counted rather than named", long)
	}
}
