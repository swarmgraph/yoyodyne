package report

// The harness's own filings of one finding, read as one entry.
//
// A check the harness runs on a schedule, such as maintenance's limits step,
// files its warning again each time what it found comes back. Each filing is a
// report of its own, and the pile keeps every one, but a reader shown fifteen
// copies of one hourly warning reads fifteen things owed. So wherever the
// waiting reports are read (Unhandled, Summarize), the harness's undecided
// filings of the same finding for the same role are folded into one entry: the
// latest filing, with its figures, carrying how many filings it stands for and
// when the first was filed. Handling that entry handles every filing in it,
// which the report store does when it records the handling (runstate,
// ReportStore.Handle). A filing after the handling starts a new entry.
//
// Only the harness's own filings are folded. A role's report that says again
// what a standing one says is kept as a repeat of it when it is filed
// (repeat.go), which is a different record for a different reason: the role
// chose to say it again, and the harness knows its own findings by name.

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// MaxFindingBytes bounds the name of a finding.
const MaxFindingBytes = 200

// Filings is what a folded entry stands for: every undecided filing of the
// finding, oldest first, and when the first of them was filed. The entry's own
// identifier, time and message are the latest filing's.
type Filings struct {
	Count int       `json:"count"`
	First time.Time `json:"first"`
	IDs   []string  `json:"ids"`
}

// Says is the filings as an entry closes on them, in the reader's local time.
func (f Filings) Says(latest time.Time, location *time.Location) string {
	if location == nil {
		location = time.Local
	}
	return fmt.Sprintf("filed %d times, the first at %s and the latest at %s, showing the latest filing's figures; handling it handles every filing",
		f.Count, f.First.In(location).Format("15:04 MST on Jan 2"), latest.In(location).Format("15:04 MST on Jan 2"))
}

// validateFinding checks the name of a finding: one bounded word the harness
// chose, never anything a role wrote.
func validateFinding(r Report) []error {
	finding := r.Finding
	switch {
	case finding == "":
		return nil
	case r.Role != HarnessReporter:
		return []error{errors.New("only the harness names the finding a report is a filing of")}
	case len(finding) > MaxFindingBytes:
		return []error{fmt.Errorf("finding is %d bytes, limit is %d", len(finding), MaxFindingBytes)}
	case strings.ContainsAny(finding, " \t\r\n"):
		return []error{errors.New("finding must be one word")}
	}
	return nil
}

// TrackerLimitsRun opens the run identifier of maintenance's warning that the
// tracker is past its limits (internal/maintain, trackerlimits.go).
const TrackerLimitsRun = "tracker-limits:"

// TrackerLimitsFinding names the finding of that warning: which of the
// tracker's limits are past their bounds, as the step lists them.
func TrackerLimitsFinding(passed []string) string {
	return TrackerLimitsRun + strings.Join(passed, ",")
}

// finding is the name of the finding a report is a filing of, and empty where
// it is not one the harness files again. A warning from the limits step filed
// before reports named their finding is named from its words, which say which
// limits were past, so the filings already standing fold with the ones after.
func (r Report) finding() string {
	if r.Role != HarnessReporter || r.Digest != nil || r.PassFailureTask != "" {
		return ""
	}
	if r.Finding != "" {
		return r.Finding
	}
	if !strings.HasPrefix(r.RunID, TrackerLimitsRun) {
		return ""
	}
	var passed []string
	if strings.Contains(r.Message, "the tracker's store is ") {
		passed = append(passed, "store")
	}
	if strings.Contains(r.Message, " listings of open or ready work the harness made") {
		passed = append(passed, "listings")
	}
	if len(passed) == 0 {
		return ""
	}
	return TrackerLimitsFinding(passed)
}

// foldKey is what two filings share to be one entry: the finding, the role it
// is for, its severity, the work item, and the factory that filed it.
type foldKey struct {
	finding, workItem, factory string
	addressee                  string
	severity                   Severity
}

func (r Report) foldKey() (foldKey, bool) {
	finding := r.finding()
	if finding == "" {
		return foldKey{}, false
	}
	return foldKey{finding: finding, workItem: r.WorkItemID, factory: r.Factory, addressee: string(r.For), severity: r.Severity}, true
}

// Fold reads undecided reports as their entries: each of the harness's
// filings of one finding for one role folded into the latest of them, carrying
// Filings, at the place the latest holds; every other report as it is. A
// finding filed once is left as it is.
func Fold(open []Report) []Report {
	groups := make(map[foldKey][]int)
	for i, reported := range open {
		if key, ok := reported.foldKey(); ok {
			groups[key] = append(groups[key], i)
		}
	}
	latest := make(map[int][]int, len(groups))
	for _, members := range groups {
		if len(members) < 2 {
			continue
		}
		newest := members[0]
		for _, i := range members[1:] {
			if !open[i].RecordedAt.Before(open[newest].RecordedAt) {
				newest = i
			}
		}
		latest[newest] = members
	}
	if len(latest) == 0 {
		return open
	}
	folded := make([]Report, 0, len(open))
	for i, reported := range open {
		key, ok := reported.foldKey()
		if !ok || len(groups[key]) < 2 {
			folded = append(folded, reported)
			continue
		}
		members, newest := latest[i]
		if !newest {
			continue
		}
		filings := Filings{Count: len(members)}
		for _, member := range ByFiling(pick(open, members)) {
			filings.IDs = append(filings.IDs, member.ID)
			if filings.First.IsZero() || member.RecordedAt.Before(filings.First) {
				filings.First = member.RecordedAt
			}
		}
		reported.Filings = &filings
		folded = append(folded, reported)
	}
	return folded
}

func pick(reports []Report, indexes []int) []Report {
	picked := make([]Report, 0, len(indexes))
	for _, i := range indexes {
		picked = append(picked, reports[i])
	}
	return picked
}

// FiledWith is every other undecided filing of the finding the report named is
// a filing of, for the same role: what handling that report's entry handles
// too. It is empty for a report the harness does not fold, and for one already
// handled.
func FiledWith(id string, reports []Report, handlings []Handling) []string {
	open := unhandled(reports, handlings)
	var key foldKey
	found := false
	for _, reported := range open {
		if reported.ID == id {
			key, found = reported.foldKey()
			break
		}
	}
	if !found {
		return nil
	}
	var others []string
	for _, reported := range open {
		if reported.ID == id {
			continue
		}
		if other, ok := reported.foldKey(); ok && other == key {
			others = append(others, reported.ID)
		}
	}
	return others
}
