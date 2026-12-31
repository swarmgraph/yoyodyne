package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

type buildItems []beads.WorkItem

func (b buildItems) List(context.Context, string) ([]beads.WorkItem, error) { return b, nil }

func buildsSources(count int, epics error) readmodel.UnansweredBuildsSources {
	var items buildItems
	for number := range count {
		items = append(items, beads.WorkItem{ID: fmt.Sprintf("ex-%02d", number), Title: "Lend tools", Status: "open", Description: "Build lending-tools-out."})
	}
	return readmodel.UnansweredBuildsSources{
		Items: items,
		Documents: func() (artifact.Set, error) {
			return artifact.Set{Artifacts: []artifact.Artifact{{ID: "lending-tools-out", Kind: artifact.KindDesign, Title: "Lending tools out", Status: artifact.StatusActive, Built: artifact.BuiltProposed}}}, nil
		},
		Epics: func(context.Context) (maystart.Scope, error) { return maystart.Scope{}, epics },
		Named: func() (epicscope.Record, error) { return epicscope.Record{}, epics },
	}
}

func TestDocumentBuildsListsTheItemsNotYetSettled(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer
	if code := documentBuilds(context.Background(), buildsSources(0, nil), false, &out, &errs); code != 0 ||
		out.String() != "Every work item that names a document still to be built says whether it builds it, and every one with a document's work under it says whether it counts as an epic.\n" {
		t.Errorf("with nothing to settle: code %d, printed %q, %q", code, out.String(), errs.String())
	}
	out.Reset()
	if code := documentBuilds(context.Background(), buildsSources(24, errors.New("no record")), false, &out, &errs); code != 0 {
		t.Fatalf("code %d: %s", code, errs.String())
	}
	printed := out.String()
	for _, want := range []string{"24 work items", `- Lend tools (ex-00), names "Lending tools out" (lending-tools-out; Planned, not built yet)`, "(ex-19)", "4 more are left", "could not be read, so none is listed ahead for it: no record", "no item is asked here whether it counts as an epic: no record"} {
		if !strings.Contains(printed, want) {
			t.Errorf("printed %s\nwant it to say %q", printed, want)
		}
	}
	if strings.Contains(printed, "(ex-20)") {
		t.Errorf("more than 20 items were printed:\n%s", printed)
	}
	out.Reset()
	if code := documentBuilds(context.Background(), buildsSources(24, nil), true, &out, &errs); code != 0 || !strings.Contains(out.String(), `"left":4`) {
		t.Errorf("as JSON: code %d, printed %s", code, out.String())
	}
}
