package testharness

import (
	"reflect"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *PromotionFixture) GitHubWait() (runstate.MergeQueueGitHubWait, bool) {
	f.T.Helper()
	wait, found, err := f.Queue.GitHubWait(QueueKey)
	if err != nil {
		f.T.Fatalf("GitHubWait() error = %v", err)
	}
	return wait, found
}

// AssertWaitingForGitHub promotes and checks the promotion ended waiting for GitHub after
// tries failed tries, with nothing handed back, refused or left unresolved,
// and the wait recorded beside the queue.
func (f *PromotionFixture) AssertWaitingForGitHub(tries int) runstate.MergeQueueGitHubWait {
	f.T.Helper()
	promoted, err := f.Promote()
	if err != nil || promoted.GitHubWait == nil || promoted.HandedBack != nil || promoted.Refusal != "" || promoted.Unresolved != "" || promoted.Landed {
		f.T.Fatalf("Promote() = %#v, %v; want it waiting for GitHub with nothing handed back or refused", promoted, err)
	}
	if !strings.Contains(promoted.Waiting, "the merge queue is waiting for GitHub to be reachable again") || !strings.Contains(promoted.Waiting, "next try at") {
		f.T.Fatalf("Waiting = %q, want it to say the queue waits for GitHub and when it next tries", promoted.Waiting)
	}
	wait, found := f.GitHubWait()
	if !found || wait.EntryID != f.Entry.EntryID || wait.Wait.Tries != tries || !reflect.DeepEqual(*promoted.GitHubWait, wait) {
		f.T.Fatalf("recorded wait = %#v (found %t), outcome's = %#v; want %d tries for entry %s", wait, found, promoted.GitHubWait, tries, f.Entry.EntryID)
	}
	if landing := f.Landing(); landing.Handback != nil || landing.Completion != nil {
		f.T.Fatalf("landing = %#v, want the entry still in the queue", landing)
	}
	return wait
}
