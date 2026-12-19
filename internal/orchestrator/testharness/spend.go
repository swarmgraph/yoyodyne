package testharness

import (
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// RecordingSpendLog is the cost log as a test reads it back.
type RecordingSpendLog struct {
	Lines []runstate.Spend
}

func (l *RecordingSpendLog) Append(line runstate.Spend) error {
	l.Lines = append(l.Lines, line)
	return nil
}

// ReportedSessionTotal answers from the lines this log has already taken, the
// way the durable store answers from the lines it has already written.
func (l *RecordingSpendLog) ReportedSessionTotal(sessionID string) (float64, bool, error) {
	total, found := 0.0, false
	for _, line := range l.Lines {
		if line.SessionID == sessionID && line.Known() {
			total, found = line.ReportedTotal(), true
		}
	}
	return total, found, nil
}
