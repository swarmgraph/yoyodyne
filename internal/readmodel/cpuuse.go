package readmodel

// Each running part's share of one processor core over the last ten minutes.
//
// The scheduler, the dashboard and the Slack connection each read their own
// processor time once a minute (runstate/cpuuse.go). The share is the time
// used between the newest reading and the earliest one inside the ten minutes
// before it, divided by the time between them, so 1.0 is one core kept busy
// the whole time. A part whose newest reading is more than three minutes old
// has stopped recording, which is a part that is not running, and is left out.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	// CPUShareWindow is how far back a share is worked out over.
	CPUShareWindow = 10 * time.Minute
	// cpuShareSlack lets a reading taken a little more than ten minutes before
	// the newest still open the window.
	cpuShareSlack = 30 * time.Second
	// cpuRecordingStale is how old a part's newest reading may be before the
	// part is read as no longer running: three missed readings.
	cpuRecordingStale = 3 * runstate.CPUUseEvery
)

// CPUUses is the parts' records of their processor time. It is satisfied by
// *runstate.CPUUseStore.
type CPUUses interface {
	List() ([]runstate.CPUUse, error)
}

// PartCPU is one running part's processor time over the window its readings
// cover.
type PartCPU struct {
	Service string    `json:"service"`
	PID     int       `json:"pid"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	// CPU is the processor time used between From and To, and Share that time
	// as a fraction of one core over the same span. Both are zero, and
	// Measured false, where only one reading has been taken so far.
	CPU      time.Duration `json:"cpu_ns"`
	Share    float64       `json:"share_of_one_core"`
	Measured bool          `json:"measured"`
}

// PartCPUOf is the share one record comes to at now, and false where the part
// has stopped recording.
func PartCPUOf(use runstate.CPUUse, now time.Time) (PartCPU, bool) {
	newest, ok := use.Newest()
	if !ok || now.Sub(newest.At) > cpuRecordingStale {
		return PartCPU{}, false
	}
	part := PartCPU{Service: use.Service, PID: use.PID, From: newest.At, To: newest.At}
	opens := newest.At.Add(-CPUShareWindow - cpuShareSlack)
	for _, reading := range use.Readings {
		if reading.At.Before(opens) || !reading.At.Before(newest.At) || reading.CPU > newest.CPU {
			continue
		}
		part.From = reading.At
		part.CPU = newest.CPU - reading.CPU
		part.Share = float64(part.CPU) / float64(newest.At.Sub(reading.At))
		part.Measured = true
		break
	}
	return part, true
}

// readPartsCPU is every running part's share, in the order the services
// section names the parts.
func readPartsCPU(sources Sources, now time.Time) ([]PartCPU, string) {
	if sources.CPUUse == nil {
		return nil, ""
	}
	uses, err := sources.CPUUse.List()
	problem := ""
	if err != nil {
		problem = fmt.Sprintf("how much processor time the product's parts use could not be read whole: %v", err)
	}
	order := map[string]int{}
	for index, name := range config.ServiceNames {
		order[string(name)] = index + 1
	}
	var parts []PartCPU
	for _, use := range uses {
		if part, running := PartCPUOf(use, now); running {
			parts = append(parts, part)
		}
	}
	// Stable by the services section's order; List already orders by name and
	// process within a part.
	for i := 1; i < len(parts); i++ {
		for j := i; j > 0 && order[parts[j].Service] < order[parts[j-1].Service]; j-- {
			parts[j], parts[j-1] = parts[j-1], parts[j]
		}
	}
	return parts, problem
}

// Says is the part's share in words: how much of one core, over how long, and
// the processor time behind it.
func (p PartCPU) Says() string {
	name := fmt.Sprintf("%s (pid %d)", p.Service, p.PID)
	if !p.Measured {
		return fmt.Sprintf("%s: began recording at %s; a share needs a second reading, a minute after the first", name, localMoment(p.From))
	}
	span := p.To.Sub(p.From)
	over := "over the last ten minutes"
	if span < CPUShareWindow-cpuShareSlack {
		over = fmt.Sprintf("over the %s since it began recording", cpuMinutesSaid(span))
	}
	return fmt.Sprintf("%s: %s of one core %s (%s of processor time)", name, coreShareSaid(p.Share), over, cpuSecondsSaid(p.CPU))
}

// RenderPartsCPU is each running part's share of one core, one line each, and
// nothing where no part is recording.
func (s Standing) RenderPartsCPU() string {
	if len(s.PartsCPU) == 0 && s.PartsCPUProblem == "" {
		return ""
	}
	var rendered strings.Builder
	rendered.WriteString("Processor use (each running part's share of one core, from its own readings):\n")
	for _, part := range s.PartsCPU {
		fmt.Fprintf(&rendered, "  %s\n", part.Says())
	}
	if s.PartsCPUProblem != "" {
		rendered.WriteString(partialRead + s.PartsCPUProblem + "\n")
	}
	return rendered.String()
}

func coreShareSaid(share float64) string {
	percent := share * 100
	switch {
	case percent < 0.1:
		return "under 0.1%"
	case percent < 10:
		return fmt.Sprintf("%.1f%%", percent)
	default:
		return fmt.Sprintf("%.0f%%", percent)
	}
}

func cpuSecondsSaid(used time.Duration) string {
	seconds := used.Seconds()
	if seconds < 0.1 {
		return "under 0.1 seconds"
	}
	return fmt.Sprintf("%.1f seconds", seconds)
}

func cpuMinutesSaid(span time.Duration) string {
	minutes := int(span.Round(time.Minute) / time.Minute)
	if minutes <= 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", minutes)
}
