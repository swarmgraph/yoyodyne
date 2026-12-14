package cli

import (
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccheck"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The check of the whole epic is given a member status counted done by its tie
// with the tied item's landed change and the reason the closing role gave, and
// the sessions of that item's runs count among the member's; a member with a
// tie status did not count is given none.
func TestTheCheckOfTheWholeEpicIsGivenEachCountedTie(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	if _, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-lssw", From: "terminal", Members: []string{"yoyodyne-9f8d.43"}}, at); err != nil {
		t.Fatal(err)
	}
	progress, err := epicprogress.Open(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if err := progress.Tie(epicprogress.Tie{Member: "yoyodyne-9f8d.43", DeliveredBy: "yoyodyne-y7r2", Commit: "4c7ef195", Branch: "main",
		Role: domain.RoleProductManager, Conversation: "chat-1", Turn: 9, Reason: "the split landed under yoyodyne-y7r2"}); err != nil {
		t.Fatal(err)
	}
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	run := recordedRun(t, store, runstate.StatusSucceeded, "yoyodyne-y7r2", at)
	run.ProviderSessionID, run.ReviewSessionID = "session-y7r2", "review-y7r2"
	saveRun(t, store, run)
	record, err := epicscope.Read(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	view, err := epicprogress.Read(root, "yoyodyne", record)
	if err != nil {
		t.Fatal(err)
	}
	checks := epicChecks{parts: components{store: store}}

	counted := readmodel.EpicLandedCommit{WorkItemID: "yoyodyne-9f8d.43", DeliveredBy: "yoyodyne-y7r2", Commit: "4c7ef195", Branch: "main"}
	member := epiccheck.Member{WorkItemID: "yoyodyne-9f8d.43"}
	if err := checks.tiedChange(view, counted, &member); err != nil {
		t.Fatal(err)
	}
	want := epiccheck.Delivered{By: "yoyodyne-y7r2", Commit: "4c7ef195", Reason: "the split landed under yoyodyne-y7r2"}
	if member.Delivered == nil || *member.Delivered != want || !slices.Contains(member.Sessions, "session-y7r2") || !slices.Contains(member.Sessions, "review-y7r2") {
		t.Errorf("the member given is %+v (delivered %+v), want the tie and the sessions of yoyodyne-y7r2", member, member.Delivered)
	}

	uncounted := epiccheck.Member{WorkItemID: "yoyodyne-9f8d.43"}
	if err := checks.tiedChange(view, readmodel.EpicLandedCommit{}, &uncounted); err != nil || uncounted.Delivered != nil || len(uncounted.Sessions) != 0 {
		t.Errorf("a tie status did not count was given: %+v, %v", uncounted, err)
	}
}
