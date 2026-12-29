package runstate

// What the checks run on the head of the target branch came to, one record per
// run (internal/maincheck).
//
// The supervisor runs the project's main_checks whole on the branch's head
// every execution.main_check_interval, whenever the branch has moved since the
// last run. Each run is recorded here with the commit it ran on, when it
// started and ended, and how each check ended, so `yoyo status` can say when
// the branch last passed and a failure's report can name the last commit that
// did. The record is also what keeps the schedule across a restart of the
// supervisor: the next run is due an interval after the latest one started,
// not an interval after the supervisor came up.
//
// It is one file under the product, written whole through the shared write
// primitive. Only the supervisor writes it; every surface reads it.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// MainCheckRunSchemaVersion is 1 and has never changed.
const MainCheckRunSchemaVersion = 1

// MaxMainCheckTextBytes bounds what one record says in each of its texts.
const MaxMainCheckTextBytes = 4 << 10

// maxMainCheckRuns bounds how many runs of each source the file keeps, oldest
// dropped first: at one run every four hours this is about ten days, and what a
// later run reads is the latest run and the latest one that passed. It is held
// for each source, so forge readings of every landing never push this
// machine's last passing run out of the file.
const maxMainCheckRuns = 64

// maxMainCheckFailingNames bounds how many failing tests one check records.
const maxMainCheckFailingNames = 20

// MainCheckOutcome is how one run, or one check in it, ended.
type MainCheckOutcome string

const (
	// MainCheckPassed is every check passing.
	MainCheckPassed MainCheckOutcome = "passed"
	// MainCheckFailed is a check that ran and failed.
	MainCheckFailed MainCheckOutcome = "failed"
	// MainCheckCouldNotRun is a run that never got as far as a check's result:
	// the branch's head could not be read, its checkout could not be made, or
	// every check that did not pass said it could not run. It says nothing
	// about the commit, so the next run tries the same commit again.
	MainCheckCouldNotRun MainCheckOutcome = "could-not-run"
)

func (o MainCheckOutcome) Valid() bool {
	switch o {
	case MainCheckPassed, MainCheckFailed, MainCheckCouldNotRun:
		return true
	}
	return false
}

// Words is the outcome as a person reads it.
func (o MainCheckOutcome) Words() string {
	switch o {
	case MainCheckPassed:
		return "passed"
	case MainCheckFailed:
		return "failed"
	case MainCheckCouldNotRun:
		return "could not run"
	}
	return string(o)
}

var mainCheckCommitPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// MainCheckSource is where a run's results came from
// (section 2 of docs/designs/checks-design.md). A run holds results from one
// source only, and the standing of the branch is read for each separately.
type MainCheckSource string

const (
	// MainCheckFromHere is a run of main_checks on this machine. It is empty,
	// which is what every record written before the forge source meant.
	MainCheckFromHere MainCheckSource = ""
	// MainCheckFromForge is a reading of main_forge_checks from the forge.
	MainCheckFromForge MainCheckSource = "forge"
)

func (s MainCheckSource) Valid() bool {
	return s == MainCheckFromHere || s == MainCheckFromForge
}

// Words is the source as a person reads it.
func (s MainCheckSource) Words() string {
	if s == MainCheckFromForge {
		return "from the forge"
	}
	return "on this machine"
}

// MainCheckResult is how one check of a run ended.
type MainCheckResult struct {
	// Command is the command run here, or for a forge result the check's name
	// as the forge shows it.
	Command string           `json:"command"`
	Outcome MainCheckOutcome `json:"outcome"`
	// URL is the forge's page for a forge result, and empty for one run here.
	URL string `json:"url,omitempty"`
	// Took is how long the check ran.
	Took time.Duration `json:"took"`
	// FailingTests are the tests or packages a failed check's output named
	// failing, up to maxMainCheckFailingNames.
	FailingTests []string `json:"failing_tests,omitempty"`
	// Detail is the reason a check could not run, or how a failed one ended
	// where its output named no failing test.
	Detail string `json:"detail,omitempty"`
	// Skipped says a forge check that could not run is one the forge skipped.
	Skipped bool `json:"skipped,omitempty"`
	// FirstRun is set on a check that failed and had its failing tests run
	// once more on the same commit (internal/maincheck): it is how the first
	// run ended, and the fields above are how the second did. A check that
	// failed first and passed second fails under load rather than on the
	// commit.
	FirstRun *MainCheckFirstRun `json:"first_run,omitempty"`
	// OutputFile is the file keeping this check's failing tests' output, and
	// OutputNotKept why there is none. Both are set only on the results the
	// check of a whole epic reads, because it can take them from more than one
	// run (internal/epiccheck); a MainCheckRun names its one file itself.
	OutputFile    string `json:"output_file,omitempty"`
	OutputNotKept string `json:"output_not_kept,omitempty"`
}

// MainCheckFirstRun is the first, failed run of a check whose failing tests
// were run once more.
type MainCheckFirstRun struct {
	Took         time.Duration `json:"took"`
	FailingTests []string      `json:"failing_tests,omitempty"`
	// NotRunAgain is why the second run could not be made, where it could
	// not; the check then stands as the first run left it.
	NotRunAgain string `json:"not_run_again,omitempty"`
}

// MainCheckRun is one run of the main checks on one commit.
type MainCheckRun struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// From is where the run's results came from: empty for this machine, and
	// MainCheckFromForge for a reading of the forge. For a forge reading the
	// run's start is its earliest check's start and its end its latest check's
	// end, and Detail says when the harness read it.
	From MainCheckSource `json:"from,omitempty"`
	// Branch is the target branch the run read, and Commit the head it ran on.
	// Commit is empty only on a run that could not read the head.
	Branch    string            `json:"branch"`
	Commit    string            `json:"commit,omitempty"`
	StartedAt time.Time         `json:"started_at"`
	EndedAt   time.Time         `json:"ended_at"`
	Outcome   MainCheckOutcome  `json:"outcome"`
	Checks    []MainCheckResult `json:"checks,omitempty"`
	// Detail is what the run as a whole said: why it could not run, or where
	// the head was read from when the remote could not be reached.
	Detail string `json:"detail,omitempty"`
	// ReportID is the report a failed run, or the first of a stretch of runs that
	// could not run, filed, where it filed one.
	ReportID string `json:"report_id,omitempty"`
	// OutputFile is the file under the product's state directory that keeps
	// each failing test's output from both runs of every check that failed,
	// with secrets masked (internal/maincheck, keepOutput). It is empty on a
	// run where no check failed, and on one whose file could not be written,
	// which Detail then says. Only the latest runs' files are kept, so an old
	// record can name a file that has since been removed.
	OutputFile string `json:"output_file,omitempty"`
}

func (r MainCheckRun) Validate() error {
	var problems []error
	if r.SchemaVersion != MainCheckRunSchemaVersion {
		problems = append(problems, fmt.Errorf("main check run schema version %d is not supported", r.SchemaVersion))
	}
	if err := domain.ValidateIdentifier("product id", string(r.ProductID)); err != nil {
		problems = append(problems, err)
	}
	if !r.From.Valid() {
		problems = append(problems, fmt.Errorf("main check source %q is not one this harness names", r.From))
	}
	if r.Branch == "" {
		problems = append(problems, errors.New("a main check run names the branch it read"))
	}
	if r.Commit != "" && !mainCheckCommitPattern.MatchString(r.Commit) {
		problems = append(problems, fmt.Errorf("main check commit %q is not a whole object name", r.Commit))
	}
	if r.Commit == "" && r.Outcome != MainCheckCouldNotRun {
		problems = append(problems, errors.New("a main check run that ran names the commit it ran on"))
	}
	if !r.Outcome.Valid() {
		problems = append(problems, fmt.Errorf("main check outcome %q is not one this harness names", r.Outcome))
	}
	if r.StartedAt.IsZero() || r.EndedAt.IsZero() {
		problems = append(problems, errors.New("started_at and ended_at are required"))
	}
	if len(r.Detail) > MaxMainCheckTextBytes {
		problems = append(problems, fmt.Errorf("a main check run says at most %d bytes in its detail", MaxMainCheckTextBytes))
	}
	if len(r.OutputFile) > MaxMainCheckTextBytes {
		problems = append(problems, fmt.Errorf("a main check run names an output file of at most %d bytes", MaxMainCheckTextBytes))
	}
	for _, check := range r.Checks {
		if !check.Outcome.Valid() {
			problems = append(problems, fmt.Errorf("main check %q outcome %q is not one this harness names", check.Command, check.Outcome))
		}
		if len(check.Detail) > MaxMainCheckTextBytes || len(check.Command) > MaxMainCheckTextBytes || len(check.URL) > MaxMainCheckTextBytes {
			problems = append(problems, fmt.Errorf("main check %q says more than %d bytes", check.Command, MaxMainCheckTextBytes))
		}
		if len(check.FailingTests) > maxMainCheckFailingNames {
			problems = append(problems, fmt.Errorf("main check %q names more than %d failing tests", check.Command, maxMainCheckFailingNames))
		}
		if first := check.FirstRun; first != nil {
			if len(first.FailingTests) > maxMainCheckFailingNames {
				problems = append(problems, fmt.Errorf("main check %q names more than %d failing tests in its first run", check.Command, maxMainCheckFailingNames))
			}
			if len(first.NotRunAgain) > MaxMainCheckTextBytes {
				problems = append(problems, fmt.Errorf("main check %q says more than %d bytes about its second run", check.Command, MaxMainCheckTextBytes))
			}
		}
	}
	return errors.Join(problems...)
}

// BoundMainCheckText folds prose to a line inside a record's bound.
func BoundMainCheckText(text string) string {
	return oneline.Fold(text, MaxMainCheckTextBytes-len(oneline.Marker))
}

// BoundMainCheckFailingTests keeps the first names a record may hold.
func BoundMainCheckFailingTests(names []string) []string {
	if len(names) > maxMainCheckFailingNames {
		names = names[:maxMainCheckFailingNames]
	}
	return append([]string(nil), names...)
}

type mainCheckFile struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Runs          []MainCheckRun   `json:"runs"`
}

// MainCheckStore is where the runs are recorded.
type MainCheckStore struct {
	stateRoot string
	anchor    string
	productID domain.ProductID
}

func NewMainCheckStore(root string, productID domain.ProductID) (*MainCheckStore, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	stateRoot, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the main check runs' state root: %w", err)
	}
	return &MainCheckStore{stateRoot: stateRoot, anchor: anchor, productID: productID}, nil
}

const mainCheckFileName = "main-checks.json"

func (s *MainCheckStore) relative() string {
	return filepath.Join(filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID))), mainCheckFileName)
}

// Path names the file, so a reading that fails can say where the record is.
func (s *MainCheckStore) Path() string { return filepath.Join(s.stateRoot, s.relative()) }

// List reports every recorded run, oldest first. No file is no runs.
func (s *MainCheckStore) List() ([]MainCheckRun, error) {
	encoded, err := os.ReadFile(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read main check runs: %w", err)
	}
	if len(encoded) > maxEncodedStateBytes {
		return nil, fmt.Errorf("main check runs are %d bytes, limit is %d", len(encoded), maxEncodedStateBytes)
	}
	var recorded mainCheckFile
	if _, err := decodeTolerating(encoded, &recorded); err != nil {
		return nil, fmt.Errorf("decode main check runs: %w", err)
	}
	if recorded.SchemaVersion != MainCheckRunSchemaVersion {
		return nil, fmt.Errorf("main check runs schema version %d is not supported", recorded.SchemaVersion)
	}
	if recorded.ProductID != s.productID {
		return nil, fmt.Errorf("main check runs belong to product %q, not %q", recorded.ProductID, s.productID)
	}
	for _, run := range recorded.Runs {
		if err := run.Validate(); err != nil {
			return nil, fmt.Errorf("main check run at %s: %w", run.StartedAt.UTC().Format(time.RFC3339), err)
		}
	}
	return recorded.Runs, nil
}

// Append records a run, dropping the oldest past the file's bound.
func (s *MainCheckStore) Append(run MainCheckRun) error {
	if run.ProductID != s.productID {
		return fmt.Errorf("main check run product %q does not match store product %q", run.ProductID, s.productID)
	}
	if err := run.Validate(); err != nil {
		return err
	}
	runs, err := s.List()
	if err != nil {
		return err
	}
	runs = append(runs, run)
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].StartedAt.Before(runs[j].StartedAt) })
	runs = keepLatestOfEachSource(runs, maxMainCheckRuns)
	encoded, err := encodeRecord("main check runs", mainCheckFile{SchemaVersion: MainCheckRunSchemaVersion, ProductID: s.productID, Runs: runs})
	if err != nil {
		return err
	}
	if len(encoded) > maxEncodedStateBytes {
		return fmt.Errorf("encoded main check runs are %d bytes, limit is %d", len(encoded), maxEncodedStateBytes)
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return fmt.Errorf("pin the main check runs' state root: %w", err)
	}
	defer root.Close()
	if err := root.MakeDirectory(filepath.Dir(s.relative()), 0o700); err != nil {
		return fmt.Errorf("create the product's state directory: %w", err)
	}
	if err := root.WriteFile(s.relative(), encoded, 0o600, false); err != nil {
		return fmt.Errorf("record main check run: %w", err)
	}
	return root.Unchanged()
}

// keepLatestOfEachSource drops the oldest runs of a source past keep, leaving
// the order as it was.
func keepLatestOfEachSource(runs []MainCheckRun, keep int) []MainCheckRun {
	counted := map[MainCheckSource]int{}
	kept := make([]bool, len(runs))
	for index := len(runs) - 1; index >= 0; index-- {
		if counted[runs[index].From] < keep {
			counted[runs[index].From]++
			kept[index] = true
		}
	}
	out := runs[:0:0]
	for index, run := range runs {
		if kept[index] {
			out = append(out, run)
		}
	}
	return out
}

// PassedFirstTime reports whether the run passed with every check passing on
// its first run. A run that passed only because a check's failing tests passed
// when run once more passed, but its commit is not clean: those tests failed
// on it once.
func (r MainCheckRun) PassedFirstTime() bool {
	if r.Outcome != MainCheckPassed {
		return false
	}
	for _, check := range r.Checks {
		if check.FirstRun != nil {
			return false
		}
	}
	return true
}

// MainCheckStanding is what the record says about the branch now: the latest
// run, the latest clean run, and the latest run that ended with a result about
// its commit.
type MainCheckStanding struct {
	Latest *MainCheckRun
	// LatestPassed is the latest run that passed on its first run
	// (PassedFirstTime), which is the last clean commit a failure's report and
	// `yoyo status` name. A run that passed only on its second run never moves
	// it.
	LatestPassed *MainCheckRun
	LatestResult *MainCheckRun
}

// LatestMainCheckRun is the latest run of one source as stored, whatever it
// came to, and nil where there is none. It is for telling a repeat of the same
// trouble on one commit from a new one; the standing (ReadMainCheckStanding)
// is what says where the branch stands.
func LatestMainCheckRun(runs []MainCheckRun, from MainCheckSource) *MainCheckRun {
	for index := len(runs) - 1; index >= 0; index-- {
		if runs[index].From == from {
			run := runs[index]
			return &run
		}
	}
	return nil
}

// ReadMainCheckStanding picks the three runs of one source out of a list
// oldest first. Each source stands on its own: a failure stays the standing
// until a later commit passes that source's checks, whatever the other says.
func ReadMainCheckStanding(runs []MainCheckRun, from MainCheckSource) MainCheckStanding {
	// A commit that has a result is settled by it, whatever order the runs
	// were stored in: the record is sorted by when each run started, and a
	// forge result starts when its earliest check did, which can be before a
	// look that could not read the forge for the same commit. So a run that
	// could not run never stands as the latest over a result for its own
	// commit.
	settled := map[[2]string]bool{}
	for _, run := range runs {
		if run.From == from && run.Outcome != MainCheckCouldNotRun && run.Commit != "" {
			settled[[2]string{run.Branch, run.Commit}] = true
		}
	}
	var standing MainCheckStanding
	for index := len(runs) - 1; index >= 0; index-- {
		run := runs[index]
		if run.From != from {
			continue
		}
		if run.Outcome == MainCheckCouldNotRun && settled[[2]string{run.Branch, run.Commit}] {
			continue
		}
		if standing.Latest == nil {
			standing.Latest = &run
		}
		if standing.LatestResult == nil && run.Outcome != MainCheckCouldNotRun {
			standing.LatestResult = &run
		}
		if standing.LatestPassed == nil && run.PassedFirstTime() {
			standing.LatestPassed = &run
		}
		if standing.Latest != nil && standing.LatestResult != nil && standing.LatestPassed != nil {
			break
		}
	}
	return standing
}
