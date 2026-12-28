package epicjoin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// blocked is a member that waits on open work outside the epic, which holds a
// child of its own, beside closed work and another member it waits on too.
func (b *bench) blocked() {
	b.items = append(b.items,
		beads.WorkItem{ID: member, Title: "The member", Status: "open", Dependencies: []beads.Dependency{
			{ID: "yoyodyne-outside", Type: beads.BlocksDependency}, {ID: "yoyodyne-finished", Type: beads.BlocksDependency}, {ID: "yoyodyne-ep.2", Type: beads.BlocksDependency}}},
		beads.WorkItem{ID: "yoyodyne-ep.2", Title: "Another member", Status: "open"},
		beads.WorkItem{ID: "yoyodyne-outside", Title: "Outside work", Status: "open"},
		beads.WorkItem{ID: "yoyodyne-outside.1", Title: "Under it", Status: "open", Parent: "yoyodyne-outside"},
		beads.WorkItem{ID: "yoyodyne-finished", Title: "Finished", Status: "closed"})
}

// A link from before the rule leaves open work outside the epic able to block a
// member. One pass files one question to the Lead Product Manager for each such
// item, naming the epic, the member, the link and the add, after keeping its
// identifier in the epic's progress; a harness started again files nothing more,
// and nothing joins. Closed work and work inside the epic are asked about never.
func TestOpenWorkOutsideAnEpicThatCouldBlockAMemberIsAskedAboutOnce(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.blocked()
	reports := &fakeReports{}
	b.owes(b.asking(reports), true)
	b.must(b.asking(reports).Round(context.Background()))

	if len(reports.filed) != 2 {
		t.Fatalf("filed %d reports, want one for each open item outside: %+v", len(reports.filed), reports.filed)
	}
	for at, want := range []struct{ item, link string }{
		{"yoyodyne-outside", member + " waits on it"},
		{"yoyodyne-outside.1", "it is a child of yoyodyne-outside, which could block " + member},
	} {
		question := reports.filed[at]
		if question.For != domain.RoleProductManager || question.Role != report.HarnessReporter || question.WorkItemID != want.item || question.DuringEpic != epic ||
			!strings.HasPrefix(question.RunID, report.OutsideEpicBlockerRun) {
			t.Errorf("filed %+v", question)
		}
		for _, says := range []string{"outside epic " + epic, "could block its member " + member, want.link, "`yoyo epic add " + epic + " " + want.item + "`", "does not join on its own"} {
			if !strings.Contains(question.Message, says) {
				t.Errorf("the question about %s does not say %q: %s", want.item, says, question.Message)
			}
		}
		if kept, asked := b.entry().Blocker(want.item); !asked || kept.Report != question.ID || kept.Member != member {
			t.Errorf("kept %+v, want the report %s named for the member", kept, question.ID)
		}
	}
	if len(b.entry().Joined) != 0 || len(b.requests) != 0 {
		t.Fatalf("joined %+v and judged %d, want nothing", b.entry().Joined, len(b.requests))
	}

	// Started again: nothing owed, nothing filed.
	b.owes(b.asking(reports), false)
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 2 {
		t.Fatalf("filed %d reports after a restart, want still two", len(reports.filed))
	}
}

// Closed work a member waits on blocks nothing, so no pass asks about it. Opened
// again, it could block the member once more, and the next pass files the one
// question about it; a link a person writes to the tracker between passes is
// found the same way. Each is asked about once, however many passes follow.
func TestWorkReopenedOrLinkedOutsideAnEpicIsAskedAboutAtTheNextPass(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.items = append(b.items,
		beads.WorkItem{ID: member, Title: "The member", Status: "open", Dependencies: []beads.Dependency{{ID: "yoyodyne-finished", Type: beads.BlocksDependency}}},
		beads.WorkItem{ID: "yoyodyne-ep.2", Title: "Another member", Status: "open"},
		beads.WorkItem{ID: "yoyodyne-finished", Title: "Finished", Status: "closed"},
		beads.WorkItem{ID: "yoyodyne-later", Title: "Linked later", Status: "open"})
	reports := &fakeReports{}
	b.owes(b.asking(reports), false)
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 0 {
		t.Fatalf("filed %+v about closed work, want nothing", reports.filed)
	}

	b.edit("yoyodyne-finished", func(item *beads.WorkItem) { item.Status = "open" })
	b.owes(b.asking(reports), true)
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 1 || reports.filed[0].WorkItemID != "yoyodyne-finished" ||
		!strings.Contains(reports.filed[0].Message, "`yoyo epic add "+epic+" yoyodyne-finished`") {
		t.Fatalf("filed %+v, want one question about the reopened item naming the add", reports.filed)
	}

	b.edit("yoyodyne-ep.2", func(item *beads.WorkItem) {
		item.Dependencies = append(item.Dependencies, beads.Dependency{ID: "yoyodyne-later", Type: beads.BlocksDependency})
	})
	b.owes(b.asking(reports), true)
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 2 || reports.filed[1].WorkItemID != "yoyodyne-later" ||
		!strings.Contains(reports.filed[1].Message, "could block its member yoyodyne-ep.2") {
		t.Fatalf("filed %+v, want a second question about the item linked by hand", reports.filed)
	}

	b.owes(b.asking(reports), false)
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 2 || len(b.entry().Joined) != 0 {
		t.Fatalf("filed %d and joined %+v after more passes, want still two and nothing joined", len(reports.filed), b.entry().Joined)
	}
}

// A stop after the identifier is kept and before the report is filed leaves the
// same report to be filed at the next pass, and only it.
func TestAQuestionAboutAnOutsideBlockerAStopKeptBackIsFiledUnderItsIdentifier(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.blocked()
	reports := &fakeReports{appendErr: errors.New("the disk is full")}
	if err := b.asking(reports).Round(context.Background()); err == nil {
		t.Fatal("a question that could not be filed is not an error")
	}
	kept, asked := b.entry().Blocker("yoyodyne-outside")
	if !asked || len(reports.filed) != 0 {
		t.Fatalf("kept %+v, filed %d", kept, len(reports.filed))
	}
	reports.appendErr = nil
	b.owes(b.asking(reports), true)
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 2 || reports.filed[0].ID != kept.Report {
		t.Fatalf("filed %+v, want the kept report %s and the other once each", reports.filed, kept.Report)
	}
}

// A tracker that cannot be read files nothing and keeps nothing, and the next
// pass reads again.
func TestATrackerThatCannotBeReadFilesNoQuestionAboutOutsideBlockers(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.blocked()
	reports := &fakeReports{}
	joiner := b.asking(reports)
	joiner.Items = func(context.Context) ([]beads.WorkItem, error) { return nil, errors.New("the tracker is busy") }
	if _, err := joiner.blockersOwed(context.Background()); err == nil || !strings.Contains(err.Error(), "the tracker is busy") {
		t.Fatalf("owed error = %v, want the tracker's", err)
	}
	if err := joiner.askBlockers(context.Background()); err == nil {
		t.Fatal("a tracker that cannot be read is not an error")
	}
	if len(reports.filed) != 0 || len(b.entry().Blockers) != 0 {
		t.Fatalf("filed %d and kept %+v, want nothing", len(reports.filed), b.entry().Blockers)
	}
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 2 {
		t.Fatalf("filed %d once the tracker reads, want two", len(reports.filed))
	}
}

// splitBeneath is a piece the development manager split from a member, as the
// tracker holds it: a child of that member, which it could therefore block.
func (b *bench) splitBeneath(id, from string) {
	b.split(id, from)
	b.edit(id, func(item *beads.WorkItem) { item.Parent = from })
}

// A piece split from a member joins with no person where a reviewer finds it asks
// for nothing beyond that member, and no question is filed about it: not before
// its judgment, not while the provider refuses the judgment, and not after it
// joined. The same holds of a piece split from it before it joined.
func TestASplitPieceUnderAMemberJoinsWithNoQuestionToAnyone(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.items = append(b.items, beads.WorkItem{ID: member, Title: "The member", Status: "open"})
	b.splitBeneath(piece, member)
	b.splitBeneath(piece+".1", piece)
	b.edit(piece+".1", func(item *beads.WorkItem) { item.CreatedAt = b.now.Add(time.Second) })
	reports := &fakeReports{}

	b.failed = &backend.RunResult{IsError: true, UsageLimit: &backend.UsageLimit{}}
	if err := b.asking(reports).Round(context.Background()); err == nil {
		t.Fatal("a judgment the provider refused is not said")
	}
	if len(reports.filed) != 0 || len(b.entry().Blockers) != 0 {
		t.Fatalf("filed %+v about a piece still to be judged, want nothing", reports.filed)
	}

	b.failed, b.now = nil, b.now.Add(RetryAfter)
	b.edit(piece+".1", func(item *beads.WorkItem) { item.CreatedAt = b.now.Add(time.Second) })
	b.must(b.asking(reports).Round(context.Background()))
	b.wants(piece, epicprogress.AnswerInside, true)
	b.must(b.asking(reports).Round(context.Background()))
	b.wants(piece+".1", epicprogress.AnswerInside, true)
	b.owes(b.asking(reports), false)
	if len(reports.filed) != 0 || len(b.entry().Blockers) != 0 {
		t.Fatalf("filed %+v about pieces that joined on their own, want nothing", reports.filed)
	}
}

// A split piece found to ask for more than its member does not join, starts
// nothing, and is put to the Lead Product Manager as a question about the epic's
// scope that gives the judgment's reason. The first report about it is that one.
func TestASplitPieceUnderAMemberThatAsksForMoreIsAQuestionAboutScope(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.items = append(b.items, beads.WorkItem{ID: member, Title: "The member", Status: "open"})
	b.splitBeneath(piece, member)
	b.says("outside")
	reports := &fakeReports{}
	b.must(b.asking(reports).Round(context.Background()))
	judged := b.wants(piece, epicprogress.AnswerOutside, false)
	if len(reports.filed) != 1 {
		t.Fatalf("filed %d reports, want the one question: %+v", len(reports.filed), reports.filed)
	}
	question := reports.filed[0]
	if question.ID != judged.Question || question.For != domain.RoleProductManager || question.WorkItemID != piece || question.DuringEpic != epic ||
		!strings.HasPrefix(question.Message, "A question about scope: "+piece) || !strings.Contains(question.Message, "because of the text") {
		t.Fatalf("filed %+v, want the question about the piece's scope to the Lead Product Manager", question)
	}
}

// A piece past the limit on what may join is judged by nobody and has no question of
// its own, so the question about what could block its member is how it reaches the
// Lead Product Manager.
func TestASplitPieceOverTheLimitIsAskedAboutAsWhatCouldBlockItsMember(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.items = append(b.items, beads.WorkItem{ID: member, Title: "The member", Status: "open"})
	for at := range epicprogress.LeastMayJoin + 1 {
		b.splitBeneath(fmt.Sprintf("%s.%d", member, at+1), member)
	}
	last := fmt.Sprintf("%s.%d", member, epicprogress.LeastMayJoin+1)
	reports := &fakeReports{}
	b.must(b.asking(reports).Round(context.Background()))
	b.wants(last, epicprogress.AnswerLimit, false)
	b.owes(b.asking(reports), true)
	b.must(b.asking(reports).Round(context.Background()))
	if len(reports.filed) != 1 || reports.filed[0].WorkItemID != last || reports.filed[0].For != domain.RoleProductManager {
		t.Fatalf("filed %+v, want one question about %s", reports.filed, last)
	}
}
