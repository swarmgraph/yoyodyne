package runstate

import (
	"bytes"
	"encoding/gob"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestTmpTiming(t *testing.T) {
	root := os.Getenv("TMP_STATE_ROOT")
	if root == "" {
		t.Skip()
	}
	store, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	states, err := store.Recorded()
	t.Logf("Recorded: %d records, %v err=%v", len(states), time.Since(start), err)
	shown := make([]State, len(states))
	for i, s := range states {
		shown[i] = shownOf(s)
	}
	start = time.Now()
	blob, _ := json.Marshal(shown)
	t.Logf("json encode %d bytes in %v", len(blob), time.Since(start))
	start = time.Now()
	var back []State
	if err := json.Unmarshal(blob, &back); err != nil {
		t.Fatal(err)
	}
	t.Logf("json decode %v", time.Since(start))
	var buf bytes.Buffer
	start = time.Now()
	if err := gob.NewEncoder(&buf).Encode(shown); err != nil {
		t.Fatal(err)
	}
	t.Logf("gob encode %d bytes in %v", buf.Len(), time.Since(start))
	start = time.Now()
	var gback []State
	if err := gob.NewDecoder(bytes.NewReader(buf.Bytes())).Decode(&gback); err != nil {
		t.Fatal(err)
	}
	t.Logf("gob decode %v", time.Since(start))
	diff := 0
	for i := range shown {
		a, _ := json.Marshal(shown[i])
		b, _ := json.Marshal(gback[i])
		c, _ := json.Marshal(back[i])
		if !bytes.Equal(a, b) {
			diff++
		}
		if !bytes.Equal(a, c) {
			t.Logf("json differs %s", shown[i].RunID)
		}
		_ = reflect.DeepEqual
	}
	t.Logf("gob differs on %d", diff)
}
