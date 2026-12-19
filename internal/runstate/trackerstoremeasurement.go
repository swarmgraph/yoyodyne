package runstate

// Each measurement of the tracker's store, made on a copy of it by the
// maintenance pass (internal/beads, storemeasure.go).
//
// A measurement is how the store stood against the limit the design on keeping
// the store small holds it to — its listings of open and ready items within
// ten seconds and its size within its bound on disk — and the figures somebody
// deciding how to keep it small reads: what its size is made of, how long the
// reads that have been timing out take as it is and after a cleanup, and
// whether a full export was the same after it. Measurements recorded before
// `bd compact` and `bd flatten` were dropped also carry the stages after them,
// which are still read. So each one that was made is
// kept, one file of its own, created once and never rewritten, as the cleanups
// are. A measurement that never started — another process using the store, or
// the store changing while it was copied — is said on the pass that skipped it
// and is not recorded. The pass reads the record back to tell when the next
// measurement is due.
//
// The copy itself is made in a directory of its own beside the records, under
// the product's state rather than the repository, and is removed when the
// measurement ends.

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// TrackerStoreMeasurementSchemaVersion is 1 and has never changed.
const TrackerStoreMeasurementSchemaVersion = 1

// TrackerStoreMeasurement is one measurement of the tracker's store that
// started.
type TrackerStoreMeasurement struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// Measurement is what the tracker client measured.
	Measurement beads.StoreMeasurement `json:"measurement"`
	// Failed is why the measurement did not finish: the copy not being made, or
	// the supervisor stopping. A stage whose command failed is recorded on the
	// stage rather than here.
	Failed string `json:"failed,omitempty"`
	// Grew is how much the store grew on disk since the measurement before this
	// one, where there was one, which is what the growth by kind of write is a
	// share of.
	Grew *StoreGrew `json:"grew,omitempty"`
	// Callers is the harness's own tracker calls over the hour before the
	// measurement, counted by caller, from the log every process keeps
	// (trackercalllog.go), and nil where no log is wired.
	Callers *TrackerCallCount `json:"callers,omitempty"`
	// Listings is how the listings of open and ready items, timed on the copy as
	// the store was, stood against the limit the design on keeping the store
	// small holds them to, and nil on a measurement that did not time both.
	Listings *ListingLimit `json:"listings,omitempty"`
	// Size is how the store's size on disk, as the copy measured it before
	// anything ran on it, stood against its limit, and nil on a measurement that
	// did not measure it.
	Size *SizeLimit `json:"size,omitempty"`
}

// SizeLimit is how one measurement's size of the store, as it was, stood
// against Limit, both in bytes.
type SizeLimit struct {
	Size  int64 `json:"size"`
	Limit int64 `json:"limit"`
	// Within is Size being no more than Limit.
	Within bool `json:"within"`
}

// Says is how the size stood against the limit, in a sentence.
func (l SizeLimit) Says() string {
	if !l.Within {
		return fmt.Sprintf("the store as it was is %s on disk, PAST its limit of %s", SayBytes(l.Size), SayBytes(l.Limit))
	}
	return fmt.Sprintf("the store as it was is %s on disk, within its limit of %s", SayBytes(l.Size), SayBytes(l.Limit))
}

// ListingLimit is how one measurement's listings of open and ready items, as
// the store was, stood against Limit.
type ListingLimit struct {
	Limit time.Duration `json:"limit"`
	// Within is both listings finishing within Limit.
	Within bool `json:"within"`
	// InARow is how many measurements in a row, this one included, had both
	// listings within Limit, and zero where this one did not. A measurement
	// that timed neither listing is passed over rather than counted either way.
	InARow int `json:"in_a_row,omitempty"`
}

// HeldTwiceInARow reports a limit that has held for two measurements in a row
// or more, which is when the tracker read wait raised to beads.DefaultTimeout
// may be revisited.
func (l ListingLimit) HeldTwiceInARow() bool { return l.InARow >= 2 }

// Says is how the listings stood against the limit, in a sentence.
func (l ListingLimit) Says() string {
	limit := fmt.Sprintf("%d second limit", int(l.Limit/time.Second))
	if !l.Within {
		return "the listings of open and ready items as the store was were PAST their " + limit
	}
	said := fmt.Sprintf("the listings of open and ready items as the store was were within their %s, for %d measurement(s) in a row", limit, l.InARow)
	if l.HeldTwiceInARow() {
		said += fmt.Sprintf(", so the limit has held for two measurements in a row and the %d second wait on every tracker read may be revisited", int(beads.DefaultTimeout/time.Second))
	}
	return said
}

// StoreGrew is the store's size at an earlier measurement and at this one.
type StoreGrew struct {
	Since time.Time `json:"since"`
	From  int64     `json:"from"`
	To    int64     `json:"to"`
}

// StartedAt is when the measurement started.
func (m TrackerStoreMeasurement) StartedAt() time.Time { return m.Measurement.StartedAt }

// Breakdown is the store's size divided as the measurement's stages divide it,
// in bytes. Each part is known only where the stage that reveals it was
// measured, and Known says which were.
type Breakdown struct {
	Total int64
	// Leftover is what the cleanup took back: data no history reaches.
	Leftover int64
	// OldHistory is what the squash of history older than thirty days took back,
	// and RecentHistory what squashing the rest took back. Only a measurement
	// recorded before those squashes were dropped knows either.
	OldHistory    int64
	RecentHistory int64
	// Current is what is left once all history is squashed: the current data,
	// known only on such a measurement too.
	Current int64
	// Known is how many of the parts above, after Total, were measured, in the
	// order they are listed.
	Known int
}

// Breakdown is the store's size divided by what each stage took back.
func (m TrackerStoreMeasurement) Breakdown() Breakdown {
	var breakdown Breakdown
	sizes := []int64{}
	for _, name := range []string{beads.StageAsItIs, beads.StageCleanedUp, beads.StageOldSquashed, beads.StageAllSquashed} {
		stage, found := m.Measurement.Stage(name)
		if !found || stage.Failed != "" || stage.Size == 0 {
			break
		}
		sizes = append(sizes, stage.Size)
	}
	if len(sizes) == 0 {
		return breakdown
	}
	breakdown.Total = sizes[0]
	parts := []*int64{&breakdown.Leftover, &breakdown.OldHistory, &breakdown.RecentHistory}
	for index := 1; index < len(sizes); index++ {
		*parts[index-1] = sizes[index-1] - sizes[index]
		breakdown.Known = index
	}
	if len(sizes) == 4 {
		breakdown.Current = sizes[3]
		breakdown.Known = 4
	}
	return breakdown
}

// Says is the measurement in a sentence: the breakdown, how long each read
// took at each stage, and whether each export was unchanged.
func (m TrackerStoreMeasurement) Says() string {
	measured := m.Measurement
	said := fmt.Sprintf("at %s", measured.StartedAt.Local().Format("2006-01-02 15:04 MST"))
	if !measured.Measured() {
		if m.Failed != "" {
			said += ", it failed before the copy was measured: " + m.Failed
		}
		return said
	}
	said += fmt.Sprintf(", copied in %s and measured in %s", sayTook(measured.CopyTook), sayTook(measured.Took))
	if parts := m.Breakdown().says(); parts != "" {
		said += "; " + parts
	}
	for _, stage := range measured.Stages {
		said += "; " + sayStage(stage)
	}
	if m.Listings != nil {
		said += "; " + m.Listings.Says()
	}
	if m.Size != nil {
		said += "; " + m.Size.Says()
	}
	if server := measured.Server; server != nil {
		said += "; " + SayServer(*server)
		if growth := SayGrowth(server.Growth, m.Grew); growth != "" {
			said += "; " + growth
		}
	}
	if m.Callers != nil {
		said += "; " + m.Callers.Says()
	}
	if m.Failed != "" {
		said += "; it did not finish: " + m.Failed
	}
	return said
}

// SayServer is what server mode came to on the second copy: where it listened
// and whether the developer sandbox reached it.
func SayServer(server beads.StoreServer) string {
	said := "server mode on a second copy"
	if server.Port != 0 {
		said += fmt.Sprintf(" started as process %d on port %d", server.PID, server.Port)
	}
	switch {
	case len(server.Listening) > 0:
		said += ", listening on " + strings.Join(server.Listening, " and ")
	case server.ListeningUnread != "":
		said += ", where it listened could not be read: " + server.ListeningUnread
	}
	if server.Failed != "" {
		said += ": " + server.Failed
	} else {
		reach := server.Reach
		switch {
		case reach.Failed != "":
			said += "; whether a developer run reaches it could not be tried: " + reach.Failed
		case reach.Reached:
			said += fmt.Sprintf("; a developer run CAN reach it: a connection to %s made under %s connected", reach.Address, reach.How)
		case reach.ReachedUnsandboxed:
			said += fmt.Sprintf("; a developer run cannot reach it: a connection to %s made under %s was refused (%s), and the same connection made outside the sandbox connected", reach.Address, reach.How, reach.Said)
		default:
			said += fmt.Sprintf("; whether a developer run reaches it is not known: a connection to %s failed both under the sandbox (%s) and outside it, so the server was not answering", reach.Address, reach.Said)
		}
	}
	if server.StopFailed != "" {
		said += "; " + server.StopFailed
	}
	return said
}

// SayGrowth is which writes grew the store over the window its history was
// read for, with each kind's share of the rows changed, and where grew says
// how much the store grew, each kind's estimated share of that.
func SayGrowth(growth beads.StoreGrowth, grew *StoreGrew) string {
	if growth.Since.IsZero() {
		return ""
	}
	since := growth.Since.Local().Format("2006-01-02 15:04 MST")
	if growth.Failed != "" {
		return "which writes grew the store since " + since + " could not be read: " + growth.Failed
	}
	said := fmt.Sprintf("since %s the store's history holds %d commits changing %d rows", since, growth.Commits, growth.RowsChanged)
	if grew != nil {
		said += fmt.Sprintf(", and the store grew from %s to %s on disk since the measurement at %s", SayBytes(grew.From), SayBytes(grew.To), grew.Since.Local().Format("2006-01-02 15:04 MST"))
	}
	var parts []string
	for _, write := range growth.Writes {
		part := fmt.Sprintf("%s: %d commits, %d rows", write.Kind, write.Commits, write.RowsChanged)
		if growth.RowsChanged > 0 {
			share := float64(write.RowsChanged) / float64(growth.RowsChanged)
			part += fmt.Sprintf(" (%.0f%% of the rows changed", 100*share)
			if grew != nil && grew.To > grew.From {
				part += fmt.Sprintf(", so an estimated %s of the growth", SayBytes(int64(share*float64(grew.To-grew.From))))
			}
			part += ")"
		}
		if len(write.Tables) > 0 {
			part += " in " + strings.Join(write.Tables, ", ")
		}
		parts = append(parts, part)
	}
	if len(parts) > 0 {
		said += "; by kind of write, most rows first: " + strings.Join(parts, "; ")
	}
	if len(growth.Unread) > 0 {
		said += "; not counted: " + strings.Join(growth.Unread, "; ")
	}
	return said
}

func (b Breakdown) says() string {
	if b.Total == 0 {
		return ""
	}
	said := []string{fmt.Sprintf("the store is %s", SayBytes(b.Total))}
	named := []struct {
		size int64
		what string
	}{
		{b.Leftover, "leftover data a cleanup takes back"},
		{b.OldHistory, "history older than 30 days"},
		{b.RecentHistory, "history of the last 30 days"},
		{b.Current, "current data"},
	}
	for index := 0; index < b.Known && index < len(named); index++ {
		if size := named[index].size; size < 0 {
			said = append(said, fmt.Sprintf("%s (the stage left the store %s larger)", named[index].what, SayBytes(-size)))
		} else {
			said = append(said, fmt.Sprintf("%s %s", SayBytes(size), named[index].what))
		}
	}
	return strings.Join(said, ", ")
}

func sayStage(stage beads.StoreStage) string {
	said := stage.Name
	if len(stage.Command) > 0 {
		said += fmt.Sprintf(" (bd %s, %s)", strings.Join(stage.Command, " "), sayTook(stage.Took))
	}
	if stage.Failed != "" {
		return said + ": failed: " + stage.Failed
	}
	said += fmt.Sprintf(": %s", SayBytes(stage.Size))
	for _, read := range stage.Reads {
		if read.Failed != "" {
			said += fmt.Sprintf(", %s failed after %s: %s", read.Name, sayTook(read.Took), read.Failed)
			continue
		}
		said += fmt.Sprintf(", %s %s", read.Name, sayTook(read.Took))
	}
	export := stage.Export
	switch {
	case export.Failed != "":
		said += ", the export failed: " + export.Failed
	case export.Unchanged():
		said += fmt.Sprintf(", every one of the export's %d records unchanged", export.Records)
	case export.Compared:
		said += fmt.Sprintf(", the export's records CHANGED: %d differ (%s)", export.Differing, sayDiffering(export))
	default:
		said += fmt.Sprintf(", an export of %d records", export.Records)
	}
	return said
}

func sayDiffering(export beads.StoreExport) string {
	var said []string
	if len(export.Missing) > 0 {
		said = append(said, "missing "+sayIdentifiers(export.Missing))
	}
	if len(export.Added) > 0 {
		said = append(said, "added "+sayIdentifiers(export.Added))
	}
	if len(export.Changed) > 0 {
		said = append(said, "changed "+sayIdentifiers(export.Changed))
	}
	return strings.Join(said, "; ")
}

// ExportsUnchanged reports a measurement in which every export after the first
// was taken and held exactly what the one before it held.
func (m TrackerStoreMeasurement) ExportsUnchanged() bool {
	for index, stage := range m.Measurement.Stages {
		if index == 0 || stage.Failed != "" {
			continue
		}
		if !stage.Export.Unchanged() {
			return false
		}
	}
	return true
}

// StageFailed reports a measurement one of whose stages' commands failed, so
// that the stages after it were not measured.
func (m TrackerStoreMeasurement) StageFailed() bool {
	for _, stage := range m.Measurement.Stages {
		if stage.Failed != "" {
			return true
		}
	}
	return false
}

// TrackerStoreMeasurements is every recorded measurement, oldest first.
type TrackerStoreMeasurements []TrackerStoreMeasurement

// Latest is the most recent measurement.
func (m TrackerStoreMeasurements) Latest() (TrackerStoreMeasurement, bool) {
	if len(m) == 0 {
		return TrackerStoreMeasurement{}, false
	}
	return m[len(m)-1], true
}

// TrackerStoreMeasurementStore is where the product's measurements are
// recorded, a directory of one file each under the product, and where the
// copy each is made on goes.
type TrackerStoreMeasurementStore struct {
	root, work, anchor string
	productID          domain.ProductID
}

func NewTrackerStoreMeasurementStore(root string, productID domain.ProductID) (*TrackerStoreMeasurementStore, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	root, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, err
	}
	product := home.ProductDirectory(root, string(productID))
	return &TrackerStoreMeasurementStore{
		root:   filepath.Join(product, "tracker-store-measurements"),
		work:   filepath.Join(product, "tracker-store-measurement-copy"),
		anchor: anchor, productID: productID,
	}, nil
}

// Path names the directory of records, so a failure can say where it is.
func (s *TrackerStoreMeasurementStore) Path() string { return s.root }

// WorkDirectory is the directory a measurement copies the store into, made
// where it does not exist and pinned so the copy cannot be steered outside it.
func (s *TrackerStoreMeasurementStore) WorkDirectory() (*repowrite.PinnedRoot, error) {
	return pinStateRoot(s.work, s.anchor)
}

// Record writes one measurement that started.
func (s *TrackerStoreMeasurementStore) Record(measurement TrackerStoreMeasurement) error {
	if measurement.Measurement.StartedAt.IsZero() {
		return errors.New("a tracker store measurement's start time is required")
	}
	measurement.SchemaVersion, measurement.ProductID = TrackerStoreMeasurementSchemaVersion, s.productID
	measurement.Measurement.StartedAt = measurement.Measurement.StartedAt.UTC()
	measurement.Failed = oneline.Fold(measurement.Failed, maxTrackerStoreCleanupTextBytes)
	encoded, err := json.Marshal(measurement)
	if err != nil {
		return err
	}
	root, err := pinStateRoot(s.root, s.anchor)
	if err != nil {
		return err
	}
	defer root.Close()
	name := measurement.Measurement.StartedAt.Format("20060102T150405.000000000") + "-" + rand.Text() + ".json"
	return root.CreateFile(name, append(encoded, '\n'), 0o600)
}

// Read returns every recorded measurement, oldest first. No directory is a
// product whose store has never been measured. A field this build does not
// know is stepped over, as a cleanup's is.
func (s *TrackerStoreMeasurementStore) Read() (TrackerStoreMeasurements, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the tracker store measurements in %s: %w", s.root, err)
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	measurements := make(TrackerStoreMeasurements, 0, len(names))
	for _, name := range names {
		encoded, err := readCleanupFile(filepath.Join(s.root, name))
		if err != nil {
			return nil, fmt.Errorf("read the tracker store measurement %s: %w", name, err)
		}
		var measurement TrackerStoreMeasurement
		if _, err := decodeTolerating(encoded, &measurement); err != nil {
			return nil, fmt.Errorf("decode the tracker store measurement %s: %w", name, err)
		}
		if measurement.SchemaVersion != TrackerStoreMeasurementSchemaVersion {
			return nil, fmt.Errorf("the tracker store measurement %s has schema version %d, which is not supported", name, measurement.SchemaVersion)
		}
		if measurement.ProductID != s.productID {
			return nil, fmt.Errorf("the tracker store measurement %s belongs to product %q, not %q", name, measurement.ProductID, s.productID)
		}
		measurements = append(measurements, measurement)
	}
	return measurements, nil
}
