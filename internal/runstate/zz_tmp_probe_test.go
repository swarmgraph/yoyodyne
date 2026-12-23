package runstate

import (
	"encoding/json"
	"os"
	"testing"
)

func TestZZProbeOne(t *testing.T) {
	root := os.Getenv("ZZ_STATE")
	if root == "" {
		t.Skip()
	}
	streams, _ := NewStreamStore(root, "yoyodyne")
	path := root + "/products/yoyodyne/conversations/chat-91253e0e070c17b0663651cc48602122.events.jsonl"
	scanned, reached, err := scanStreamLogFrom(path, StreamConversation, streamProgress{})
	t.Logf("missing=%q reached=%v err=%v invocations=%d", scanned.missing, reached != nil, err, len(scanned.invocations))
	if reached != nil {
		b, _ := json.Marshal(reached)
		t.Logf("encoded %d bytes, bytes=%d", len(b), reached.Bytes)
	}
	_ = streams
}
