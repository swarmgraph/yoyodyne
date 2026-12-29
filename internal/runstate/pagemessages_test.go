package runstate

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func testPageMessage(at time.Time) PageMessage {
	return PageMessage{AcceptedAt: at, By: "mason", Document: "goals", Passage: "goals/1", Role: domain.RoleProductManager, Agent: "product-manager", Message: "Why?"}
}

// An accepted message is on disk, held by whoever accepted it, and read whole
// by another process; its lock lets one process at a time have it; and
// removing it leaves nothing behind.
func TestAnAcceptedPageMessageIsKeptUnderItsLockUntilRemoved(t *testing.T) {
	t.Parallel()
	root, now := t.TempDir(), time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	store, err := NewPageMessageStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	held, err := store.Accept(testPageMessage(now))
	if err != nil {
		t.Fatal(err)
	}
	if err := held.Attempt(PageMessageAttempt{ConversationID: "chat-0123456789abcdef0123456789abcdef", LogBytes: 12}); err != nil {
		t.Fatal(err)
	}
	earlier, err := store.Accept(testPageMessage(now.Add(-time.Minute)))
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewPageMessageStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	messages, unread, err := other.Messages()
	if err != nil || len(unread) != 0 || len(messages) != 2 || messages[0].ID != earlier.Message().ID || messages[1].Attempt == nil || messages[1].Attempt.LogBytes != 12 || messages[1].By != "mason" {
		t.Fatalf("Messages() = %+v, %q, %v", messages, unread, err)
	}
	id := held.Message().ID
	if _, taken, err := other.Take(id); taken || err != nil {
		t.Fatalf("a message another holds was taken: %v, %v", taken, err)
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	again, taken, err := other.Take(id)
	if err != nil || !taken || again.Message().Attempt == nil {
		t.Fatalf("Take() = %+v, %v, %v", again, taken, err)
	}
	if err := again.Remove(); err != nil {
		t.Fatal(err)
	}
	if err := earlier.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, taken, err := store.Take(id); taken || err != nil {
		t.Fatalf("a message removed was taken: %v, %v", taken, err)
	}
	if left, err := os.ReadDir(store.root); err != nil || len(left) != 0 {
		t.Fatalf("the folder still holds %v, %v", left, err)
	}
}

// A file that cannot be read is named and hides no other message.
func TestAPageMessageThatCannotBeReadIsNamedBesideTheOthers(t *testing.T) {
	t.Parallel()
	store, err := NewPageMessageStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	held, err := store.Accept(testPageMessage(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	if err := os.WriteFile(filepath.Join(store.root, "page-00000000000000000000000000000001.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	messages, unread, err := store.Messages()
	if err != nil || len(messages) != 1 || len(unread) != 1 {
		t.Fatalf("Messages() = %+v, %q, %v", messages, unread, err)
	}
}
