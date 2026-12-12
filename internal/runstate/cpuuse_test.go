package runstate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestCPUUseStore(t *testing.T) *CPUUseStore {
	t.Helper()
	store, err := NewCPUUseStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// fakeCPU is a clock and a processor-time counter a test moves by hand.
type fakeCPU struct {
	now  time.Time
	used time.Duration
}

func (f *fakeCPU) recorder(store *CPUUseStore, service string, pid int) *CPURecorder {
	return &CPURecorder{
		Store: store, Service: service, PID: pid,
		Now:  func() time.Time { return f.now },
		Read: func() (time.Duration, error) { return f.used, nil },
	}
}

func (f *fakeCPU) minute(used time.Duration) {
	f.now = f.now.Add(time.Minute)
	f.used += used
}

func TestCPURecorderKeepsAQuarterHourOfReadings(t *testing.T) {
	store := newTestCPUUseStore(t)
	clock := &fakeCPU{now: time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)}
	recorder := clock.recorder(store, "scheduler", 4242)
	for i := 0; i < 30; i++ {
		if err := recorder.Take(); err != nil {
			t.Fatal(err)
		}
		clock.minute(time.Second)
	}
	use, found, err := store.Load("scheduler", 4242)
	if err != nil || !found {
		t.Fatalf("load: found %v, err %v", found, err)
	}
	if len(use.Readings) != 16 {
		t.Fatalf("kept %d readings, want the 16 inside fifteen minutes", len(use.Readings))
	}
	newest, _ := use.Newest()
	if newest.CPU != 29*time.Second || use.Readings[0].CPU != 14*time.Second {
		t.Fatalf("readings run from %v to %v", use.Readings[0].CPU, newest.CPU)
	}
}

func TestCPURecorderCarriesOnTheSameProcessesReadingsAndDropsAnotherProcesss(t *testing.T) {
	store := newTestCPUUseStore(t)
	clock := &fakeCPU{now: time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)}
	first := clock.recorder(store, "scheduler", 4242)
	for i := 0; i < 3; i++ {
		if err := first.Take(); err != nil {
			t.Fatal(err)
		}
		clock.minute(time.Second)
	}
	// The same process replacing its program: the counter carries on.
	if err := clock.recorder(store, "scheduler", 4242).Take(); err != nil {
		t.Fatal(err)
	}
	use, _, _ := store.Load("scheduler", 4242)
	if len(use.Readings) != 4 {
		t.Fatalf("kept %d readings after the same process recorded again, want 4", len(use.Readings))
	}
	// A new process given the same number: its counter starts lower.
	clock.minute(0)
	clock.used = time.Second
	if err := clock.recorder(store, "scheduler", 4242).Take(); err != nil {
		t.Fatal(err)
	}
	use, _, _ = store.Load("scheduler", 4242)
	if len(use.Readings) != 1 || use.Readings[0].CPU != time.Second {
		t.Fatalf("readings = %+v, want only the new process's one", use.Readings)
	}
}

func TestCPUUseStoreRemovesAnHourOldRecordOfTheSamePart(t *testing.T) {
	store := newTestCPUUseStore(t)
	clock := &fakeCPU{now: time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)}
	if err := clock.recorder(store, "dashboard", 100).Take(); err != nil {
		t.Fatal(err)
	}
	if err := clock.recorder(store, "slack", 101).Take(); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(61 * time.Minute)
	if err := clock.recorder(store, "dashboard", 200).Take(); err != nil {
		t.Fatal(err)
	}
	uses, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	var named []string
	for _, use := range uses {
		named = append(named, filepath.Base(use.fileName()))
	}
	if len(named) != 2 || named[0] != "dashboard-200.json" || named[1] != "slack-101.json" {
		t.Fatalf("records = %v, want the new dashboard's and Slack's", named)
	}
}

func TestCPUUseStoreListNamesARecordItCannotRead(t *testing.T) {
	store := newTestCPUUseStore(t)
	clock := &fakeCPU{now: time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)}
	if err := clock.recorder(store, "scheduler", 1).Take(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Root(), "slack-2.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	uses, err := store.List()
	if err == nil || len(uses) != 1 {
		t.Fatalf("uses = %d, err = %v; want the readable one and an error naming the other", len(uses), err)
	}
}

func TestOwnCPUTimeGrows(t *testing.T) {
	before, err := OwnCPUTime()
	if err != nil {
		t.Skip(err)
	}
	for end := time.Now().Add(20 * time.Millisecond); time.Now().Before(end); {
	}
	after, err := OwnCPUTime()
	if err != nil || after <= before {
		t.Fatalf("processor time went from %v to %v (err %v)", before, after, err)
	}
}

// BenchmarkCPURecorderTake is the cost of one reading, which a part pays once
// a minute.
func BenchmarkCPURecorderTake(b *testing.B) {
	store, err := NewCPUUseStore(b.TempDir(), "example")
	if err != nil {
		b.Fatal(err)
	}
	recorder := &CPURecorder{Store: store, Service: "scheduler", PID: os.Getpid()}
	start := time.Now()
	recorder.Now = func() time.Time { return start }
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start = start.Add(time.Minute)
		if err := recorder.Take(); err != nil {
			b.Fatal(err)
		}
	}
}
