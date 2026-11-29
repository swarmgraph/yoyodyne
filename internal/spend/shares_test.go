package spend

import (
	"context"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The review of a merge queue candidate of three entries is one line, recorded
// under the first entry's run, listing all three runs with a third each.
func TestACandidatesReviewIsOneLineListingEveryEntrysShare(t *testing.T) {
	t.Parallel()

	log := &recordingLog{}
	metered := testMetered(log, func(backend.RunRequest) (backend.RunResult, error) {
		return backend.RunResult{Backend: "claude-code", SessionID: "session-review", CostUSD: 0.90, CostReported: true}, nil
	})
	metered.Attribution.Phase = runstate.SpendPhaseReview
	metered.Attribution.Shares = runstate.EqualSpendShares([]runstate.MergeQueueCandidateEntry{
		{RunID: "run-0123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-ifd.182"},
		{RunID: "run-1123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-ifd.183"},
		{RunID: "run-2123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-ifd.184"},
	})
	request := testRequest()
	request.Role = "reviewer"
	if _, err := metered.Run(context.Background(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(log.lines) != 1 {
		t.Fatalf("the review is %d lines, want one", len(log.lines))
	}
	line := log.lines[0]
	if line.RunID != "run-0123456789abcdef0123456789abcdef" || line.AmountUSD != 0.90 || len(line.Shares) != 3 {
		t.Fatalf("the line is %#v, want 0.90 under the first run with three shares", line)
	}
	for _, share := range line.Shares {
		if share.Numerator != 1 || share.Denominator != 3 {
			t.Fatalf("share %#v is not one third", share)
		}
	}
	if err := line.Validate(); err != nil {
		t.Fatalf("the recorded line does not satisfy the durable contract: %v", err)
	}

	// A call made for one run lists no shares.
	log.lines = nil
	metered.Attribution.Shares = nil
	if _, err := metered.Run(context.Background(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(log.lines) != 1 || log.lines[0].Shares != nil {
		t.Fatalf("a call made for one run is %#v, want no shares", log.lines)
	}
}
