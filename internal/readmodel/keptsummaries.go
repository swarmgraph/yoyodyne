package readmodel

import (
	"fmt"
	"time"
)

// KeepSummaries makes every summary a status reading reads on from, the way a
// status reading makes them: the cost log's recent lines (ReadSpendSince), what
// each event stream spent (Ledger.Spend), and each conversation log's reading
// of the events the epic lines read (epicLogEvents). Each is read on from what
// is kept where that still holds, so on a product whose summaries are current
// it reads only what was appended.
//
// The supervisor calls it as a new build starts, before it starts any part of
// the product, because a build that changes how one of them is kept finds none
// it can use, and the first status readings after it would otherwise each
// wait for one process to read the whole cost log and every conversation log
// (`yoyo start`, internal/cli/product.go). A source that is nil is passed
// over. It returns what could not be read, for the supervisor's log; a failure
// costs the first reader the longer read, not its answer.
func KeepSummaries(calls SpendCalls, ledger Ledger, conversations ConcernEvents, now time.Time) []error {
	var failures []error
	if calls != nil {
		if _, err := ReadSpendSince(calls, now.AddDate(0, 0, -listedSpendDays)); err != nil {
			failures = append(failures, fmt.Errorf("the cost log summary: %w", err))
		}
	}
	if ledger != nil {
		if _, err := ledger.Spend(spendQuery(now)); err != nil {
			failures = append(failures, fmt.Errorf("what each event stream spent: %w", err))
		}
	}
	if conversations != nil {
		logs := &epicConversations{events: conversations, logs: map[string]scannedLog{}}
		logs.scanAll()
		for conversationID, scanned := range logs.logs {
			if scanned.err != nil {
				failures = append(failures, fmt.Errorf("the epic lines' reading of conversation %s: %w", conversationID, scanned.err))
			}
		}
	}
	return failures
}
