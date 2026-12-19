package testharness

import (
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// FakeReports is the collected pile without a filesystem. err refuses every
// append, which is how a run that cannot keep a report is tested.
type FakeReports struct {
	Appended []report.Report
	Err      error
}

func (f *FakeReports) Append(reported report.Report) error {
	if f.Err != nil {
		return f.Err
	}
	if err := reported.Validate(); err != nil {
		return err
	}
	f.Appended = append(f.Appended, reported)
	return nil
}
