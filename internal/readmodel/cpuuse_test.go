package readmodel

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fixedCPUUses struct {
	uses []runstate.CPUUse
	err  error
}

func (f fixedCPUUses) List() ([]runstate.CPUUse, error) { return f.uses, f.err }

// readingsEvery is one reading a minute for count minutes ending at end, the
// process using perMinute of processor time each minute.
func readingsEvery(end time.Time, count int, perMinute time.Duration) []runstate.CPUReading {
	readings := make([]runstate.CPUReading, 0, count)
	for i := 0; i < count; i++ {
		readings = append(readings, runstate.CPUReading{
			At:  end.Add(-time.Duration(count-1-i) * time.Minute),
			CPU: 5*time.Second + time.Duration(i)*perMinute,
		})
	}
	return readings
}

func TestPartCPUOfIsTheShareOfOneCoreOverTheLastTenMinutes(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	// Fifteen readings a minute apart, 0.6 seconds of processor time a minute:
	// six seconds in ten minutes is 1% of one core.
	use := runstate.CPUUse{Service: "scheduler", PID: 42, Readings: readingsEvery(now.Add(-20*time.Second), 15, 600*time.Millisecond)}
	part, running := PartCPUOf(use, now)
	if !running || !part.Measured {
		t.Fatalf("part = %+v, running %v; want a measured running part", part, running)
	}
	if part.CPU != 6*time.Second || part.To.Sub(part.From) != 10*time.Minute {
		t.Fatalf("part = %+v; want 6s over 10 minutes", part)
	}
	if part.Share < 0.00999 || part.Share > 0.01001 {
		t.Fatalf("share = %v, want 0.01", part.Share)
	}
	if got, want := part.Says(), "scheduler (pid 42): 1.0% of one core over the last ten minutes (6.0 seconds of processor time)"; got != want {
		t.Fatalf("says %q, want %q", got, want)
	}
}

func TestPartCPUOfSaysAShorterSpanForAPartThatStartedRecently(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	// Five readings: four minutes, 30 seconds of processor time a minute, which
	// is half of one core.
	use := runstate.CPUUse{Service: "dashboard", PID: 7, Readings: readingsEvery(now, 5, 30*time.Second)}
	part, running := PartCPUOf(use, now)
	if !running || part.Share != 0.5 {
		t.Fatalf("part = %+v, running %v; want half a core", part, running)
	}
	if got, want := part.Says(), "dashboard (pid 7): 50% of one core over the 4 minutes since it began recording (120.0 seconds of processor time)"; got != want {
		t.Fatalf("says %q, want %q", got, want)
	}
}

func TestPartCPUOfWithOneReadingIsNotYetMeasured(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	part, running := PartCPUOf(runstate.CPUUse{Service: "slack", PID: 9, Readings: readingsEvery(now, 1, 0)}, now)
	if !running || part.Measured {
		t.Fatalf("part = %+v, running %v; want running and not measured", part, running)
	}
	if !strings.Contains(part.Says(), "a share needs a second reading") {
		t.Fatalf("says %q", part.Says())
	}
}

func TestPartCPUOfLeavesOutAPartThatStoppedRecording(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	use := runstate.CPUUse{Service: "slack", PID: 9, Readings: readingsEvery(now.Add(-4*time.Minute), 5, time.Second)}
	if part, running := PartCPUOf(use, now); running {
		t.Fatalf("part = %+v; want a part whose newest reading is four minutes old left out", part)
	}
}

func TestPartCPUOfIgnoresAReadingAboveTheNewest(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	readings := readingsEvery(now, 11, time.Second)
	readings[0].CPU = time.Hour
	part, _ := PartCPUOf(runstate.CPUUse{Service: "scheduler", PID: 1, Readings: readings}, now)
	if part.From != readings[1].At || part.CPU != 9*time.Second {
		t.Fatalf("part = %+v; want the window opened at the first reading below the newest", part)
	}
}

func TestStatusSaysEachRunningPartsShareInTheServicesOrder(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	sources := Sources{CPUUse: fixedCPUUses{
		uses: []runstate.CPUUse{
			{Service: "dashboard", PID: 2, Readings: readingsEvery(now, 11, 3*time.Second)},
			{Service: "scheduler", PID: 3, Readings: readingsEvery(now, 11, 30*time.Millisecond)},
			{Service: "slack", PID: 4, Readings: readingsEvery(now, 11, 0)},
			{Service: "slack", PID: 5, Readings: readingsEvery(now.Add(-time.Hour), 11, time.Second)},
		},
		err: errors.New("cpu-use/broken-1.json: unexpected end of JSON input"),
	}}
	standing := Standing{}
	standing.PartsCPU, standing.PartsCPUProblem = readPartsCPU(sources, now)
	got := standing.RenderPartsCPU()
	want := "Processor use (each running part's share of one core, from its own readings):\n" +
		"  slack (pid 4): under 0.1% of one core over the last ten minutes (under 0.1 seconds of processor time)\n" +
		"  dashboard (pid 2): 5.0% of one core over the last ten minutes (30.0 seconds of processor time)\n" +
		"  scheduler (pid 3): under 0.1% of one core over the last ten minutes (0.3 seconds of processor time)\n" +
		partialRead + "how much processor time the product's parts use could not be read whole: cpu-use/broken-1.json: unexpected end of JSON input\n"
	if got != want {
		t.Fatalf("rendered:\n%s\nwant:\n%s", got, want)
	}
}

func TestStatusSaysNothingAboutProcessorUseWhereNoPartRecords(t *testing.T) {
	standing := Standing{}
	standing.PartsCPU, standing.PartsCPUProblem = readPartsCPU(Sources{CPUUse: fixedCPUUses{}}, time.Now())
	if got := standing.RenderPartsCPU(); got != "" {
		t.Fatalf("rendered %q, want nothing", got)
	}
}
