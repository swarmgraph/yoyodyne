package runstate

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// StateSchemaVersion stays 1 because every addition since has been an optional
// key. A state file written before them still decodes, which is the bar every
// schema change has to clear: `review_findings` keeps the meaning and the
// integer type it was written with, the structured findings the repair loop
// needs live under their own key beside it, as does the failing check that
// triggers the same loop, and the published pull request is absent entirely
// from a run that never published one — as is the queued merge inside it, whose
// absence means what it meant before queued merges existed: no merge is waiting
// on the forge. The recorded account of what a run changed is the same kind of
// addition: a state file written before it decodes unchanged, and its absence
// means what it always meant, which is that nothing summarized the change. The
// count of retried promotions is the same again: absent means no promotion of
// this run was ever re-prepared, which is what every run written before the
// retry existed did. The directive a run paused for is the same again: absent
// means no user directive ever held this run up, which is what every run
// written before directives were enforced meant. The operator hold a run parked
// on is the last of them: absent means the operator never held this run, which
// is what every run written before the hold existed meant. Why a run was
// selected is the newest of them and behaves identically: absent means nothing
// accounted for the choice, which is what every run written before selections
// were recorded meant. The protected paths a change was refused for is the
// newest of them and behaves the same way: absent means no such refusal was
// ever recorded against this run, which is what every run written before the
// gate existed meant. The review rounds a run accumulated and the blocker it
// stopped on are the two newest, and both behave identically: absent means
// nothing counted the rounds and nothing blocked this run, which is what every
// run written before triage docketed anything meant. What the work item was
// called is the newest of them and behaves the same way: absent means nothing
// recorded a title for it, which is what every run written before a surface
// needed to name the work in words meant. The account the run ran under and the
// configuration revision in force are the two newest, and they behave the same
// way: absent means nothing recorded which account or which configuration, which
// is what every run written before either was carried meant. The grants of
// further repair attempts triage has continued a stopped run on are the newest
// and behave identically: absent means nothing ever continued this run, which is
// what every run written before triage could meant, and the configured budget is
// then the whole of what bounded its repairs. What the work item's notes lost to
// the context budget is the newest of them and behaves the same way: absent
// means the item was delivered whole, which is what every run written before the
// notes were ever truncated meant. The replay a moved target refused, handed
// back to the developer to reconcile, is newer still and behaves the same way:
// absent means no replay of this run was ever refused, which is what every run
// written before a conflict went back to a developer meant. A run's routing is
// the newest and carries its own version inside it (RoutingVersion): absent
// means the slot and switch history are unknown, and a build from before it
// refuses to resume a run that has it, because its strict read does not know the
// key — which is the refusal an older build owes a transition it cannot follow.
const StateSchemaVersion = 1

// RepositoryIntent is State.Repository for a run whose worktree, branch, base
// commit and target branch are the project's companion intent repository's.
const RepositoryIntent = "intent"

// The shape of the three things a run records about how it was configured and
// what was executing it. They are stated here rather than imported from the
// configuration package for the reason the review decisions above are: the
// durable schema stays independent of the code that produces what it stores, so
// a record is checked against what a record may hold rather than against what
// this version of the harness happens to write.
//
// buildPattern is shared by every record in this package that pins a harness
// build, and it holds one to being a Git object name because that is the only
// thing it ever is: a reader measures how old a build is by handing it to Git,
// and a field that could carry anything is a field that could carry an option.
var (
	accountAliasPattern   = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	configRevisionPattern = regexp.MustCompile(`^cfg-[a-f0-9]{8,}$`)
	buildPattern          = regexp.MustCompile(`^[a-f0-9]{7,64}$`)
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
	StatusTimedOut  Status = "timed_out"
)

// Phase names the step a run reached. It is recorded alongside the status so a
// terminal run says where it stopped and an interrupted run says what was in
// flight, which is what reconciliation and diagnosis both need.
type Phase string

const (
	PhaseDeveloping  Phase = "developing"
	PhaseChecking    Phase = "checking"
	PhaseReviewing   Phase = "reviewing"
	PhaseIntegrating Phase = "integrating"
	PhaseCompleting  Phase = "completing"
	PhaseCleaningUp  Phase = "cleaning_up"
	PhaseComplete    Phase = "complete"
)

// Phases is every phase a run records, in the order a run reaches them. The
// dashboard's table of words for stored values is held to it, so a phase added
// here without words there fails that test.
func Phases() []Phase {
	return []Phase{PhaseDeveloping, PhaseChecking, PhaseReviewing, PhaseIntegrating, PhaseCompleting, PhaseCleaningUp, PhaseComplete}
}

// StallResumeStep reads a docket entry's resumes_at back as the phase it names,
// and refuses anything but the two steps a stall is continued at once its
// developer attempt is complete: the checks and the review. The docket carries
// it as a plain string because the triage package sits beneath this one, so this
// is the one conversion between the two spellings.
func StallResumeStep(step string) (Phase, bool) {
	switch phase := Phase(step); phase {
	case PhaseChecking, PhaseReviewing:
		return phase, true
	default:
		return "", false
	}
}

// Review decisions and finding severities are duplicated here rather than
// imported so the durable schema stays independent of the review implementation
// that produces them.
const (
	ReviewApprove = "approve"
	ReviewRepair  = "repair"
	// ReviewEscalate is the reviewer having said the work item cannot be met as it
	// stands. It approves nothing and asks for nothing, so it neither integrates
	// nor sends the change back: what it produces is a decision for the
	// development manager, and this is the record that says one was raised.
	ReviewEscalate = "escalate"
)

// What an approval approves is duplicated here for the same reason, and it is
// the review vocabulary that decides most: an approval of evidence closes no
// work item, so a record that could not carry the word would settle the item as
// though the reviewer had said the other thing.
const (
	ApprovesImplementation = "implementation"
	ApprovesEvidence       = "evidence"
)

const (
	SeverityBlocker = "blocker"
	SeverityMajor   = "major"
	SeverityMinor   = "minor"
)

// A finding's disposition is duplicated here for the reason its severity is, and
// it decides more than the severity does: whether the repair that carried it
// cost the work item a review round. A record that could not carry it would be
// refused at the save of a verdict the harness had already charged or not
// charged by it.
const (
	DispositionOutOfScope = "out_of_scope"
)

// Landing outcomes are duplicated here for the reason the review vocabularies
// are: the durable schema stays independent of the package that produces them.
// What a landing outcome decides is whether the work item closes, so an
// unrecognized one is refused at the save rather than guessed at by the closure.
const (
	LandingDischarged = "discharged"
	LandingEvidence   = "evidence"
	// LandingEscalate is the developer's half of the same verb the reviewer has
	// above: the item cannot be met as it stands, and what the run produced is a
	// decision for the development manager rather than a change.
	LandingEscalate = "escalate"
	// LandingNeedsDesign is the developer raising that the item waits on the
	// architect's design: the run ends with nothing integrated, and the item goes
	// back labelled needs-design rather than parked.
	LandingNeedsDesign = "needs-design"
)

// What a developer recorded of its own executions is duplicated here for the
// reason the landing outcomes are. What it decides is whether a change may be
// handed to a reviewer at all, and whether the run ends on its environment, so
// an unrecognized outcome is refused at the save rather than read as something
// the gate then acts on.
const (
	VerificationPassed = "passed"
	// VerificationFailed is a command that ran and exited non-zero, and
	// VerificationRefused one that never started. They are separate words because
	// the harness answers them oppositely — one is a change or a base commit to
	// repair, the other is a run to end — and a record that collapsed them would
	// file every red baseline as a broken sandbox.
	VerificationFailed  = "failed"
	VerificationRefused = "refused"
)

// The vocabularies above stated as lists, which is what the validation below
// reads. None of them is repeated in a switch anywhere in this package, so a list
// and what a record may carry cannot come to disagree.
//
// Every list is closed and stays closed. A stored value nothing recognizes
// is worse than a refused one here: what reads these fields ranks a severity to
// order a listing, and builds the repair prompt a developer is handed back from
// them, and neither has an answer for a word it has never seen. Opening them —
// the tolerant reader, which is right where a record arrives from somewhere this
// code does not control — would move the refusal out of the save and into those
// readers, where it is silent.
//
// What closing them costs is the trap they once sprang: the reviewer's
// vocabulary grew, the durable one did not, and the addition was refused at save
// time in a process that had already reported the verdict to the tracker and the
// operator. That price is now paid where it can be seen instead.
// TestTheDurableSchemaStoresEveryVerdictTheReviewerCanProduce holds the review
// package's vocabularies to being subsets of these, so an addition there fails a
// check rather than somebody's run.
var (
	reviewDecisions   = []string{ReviewApprove, ReviewRepair, ReviewEscalate}
	reviewApprovals   = []string{ApprovesImplementation, ApprovesEvidence}
	findingSeverities = []string{SeverityBlocker, SeverityMajor, SeverityMinor}
	// findingDispositions does not list the empty disposition, which every
	// finding may carry and most do: it is the ordinary finding, one this change
	// has to act on.
	findingDispositions = []string{DispositionOutOfScope}
	landingOutcomes     = []string{LandingDischarged, LandingEvidence, LandingEscalate, LandingNeedsDesign}

	verificationOutcomes = []string{VerificationPassed, VerificationFailed, VerificationRefused}
)

// ReviewDecisions and FindingSeverities are those vocabularies as a caller
// outside this package reads them. Each answers with a copy, because a
// package-level slice is a vocabulary anybody holding it could rewrite.
func ReviewDecisions() []string { return slices.Clone(reviewDecisions) }

func FindingSeverities() []string { return slices.Clone(findingSeverities) }

// FindingDispositions is what a finding may say beside its severity, read the
// same way and closed for the same reason. The empty disposition is always
// permitted and is not in the list.
func FindingDispositions() []string { return slices.Clone(findingDispositions) }

// ReviewApprovals is what an approval may say it approves, read the same way and
// closed for the same reason.
func ReviewApprovals() []string { return slices.Clone(reviewApprovals) }

// LandingOutcomes is the landing vocabulary the durable schema stores, read the
// same way and closed for the same reason.
func LandingOutcomes() []string { return slices.Clone(landingOutcomes) }

// VerificationOutcomes is how a recorded execution may say it ended, read the
// same way and closed for the same reason.
func VerificationOutcomes() []string { return slices.Clone(verificationOutcomes) }

// quotedAlternatives names a vocabulary the way a refusal has to: every value
// quoted, the last joined with "or". It is derived from the list rather than
// written out beside it so a value added to one is named by the other.
func quotedAlternatives(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, strconv.Quote(value))
	}
	switch len(quoted) {
	case 0:
		return "nothing"
	case 1:
		return quoted[0]
	case 2:
		return quoted[0] + " or " + quoted[1]
	default:
		return strings.Join(quoted[:len(quoted)-1], ", ") + ", or " + quoted[len(quoted)-1]
	}
}

// The two ways the harness itself stops a provider invocation on time. They are
// recorded apart because they describe opposite things: a stalled invocation
// stopped emitting events and was doing nothing, while one that exhausted its
// budget was still emitting them and simply ran out of run. Neither is the
// provider reporting a failure, and neither is stored as one.
const (
	ProviderStopStalled         = "stalled"
	ProviderStopBudgetExhausted = "budget_exhausted"
)

// The two ways a provider refuses an attempt without judging the work, and so
// the two things a paused run can be waiting on. They share one deadline, one
// budget, and one polling discipline; what differs is the words an operator
// reads and the clock the wait is set by, and neither can be recovered from a
// deadline on its own. The empty cause reads as an exhausted usage limit, so a
// record written before an overload was waitable still describes itself.
const (
	PauseUsageLimit     = "usage_limit"
	PauseServerOverload = "server_overload"
)

// The two ways a provider answers nobody at all, and so the two waits a run
// takes that spend nothing: no relaunch, no repair attempt, no pause budget, and
// no blocker. They share the usage-limit pause's deadline and polling
// discipline — the deadline is the next probe rather than a reset the provider
// named — and none of its budgets, because every budget the harness keeps is
// for something a run can do something about, and a login and a network are
// not. The cause carries which of the two it is because that is what decides
// what the operator is told to do.
//
// A provider's program that cannot be found is the third: nothing was started,
// nothing judged the work, and what ends it is the program being found again.
const (
	PauseProviderUnauthenticated = "provider_unauthenticated"
	PauseProviderUnreachable     = "provider_unreachable"
	PauseProviderProgramMissing  = "provider_program_missing"
)

// PauseCauseForOutage is the pause a run takes on a provider outage of the
// given cause. It is the one conversion between the domain's vocabulary and the
// run record's, kept beside the causes it names.
func PauseCauseForOutage(cause domain.ProviderOutageCause) string {
	switch cause {
	case domain.ProviderUnreachable:
		return PauseProviderUnreachable
	case domain.ProviderProgramMissing:
		return PauseProviderProgramMissing
	}
	return PauseProviderUnauthenticated
}

// PausedForProviderOutage reports a pause cause that is one of the two above,
// and which. A run in one of them is waiting on the operator or the network
// rather than on a clock, which is what every reader of the cause has to know
// before it prices the wait or says what lifts it.
func PausedForProviderOutage(cause string) (domain.ProviderOutageCause, bool) {
	switch cause {
	case PauseProviderUnauthenticated:
		return domain.ProviderUnauthenticated, true
	case PauseProviderUnreachable:
		return domain.ProviderUnreachable, true
	case PauseProviderProgramMissing:
		return domain.ProviderProgramMissing, true
	default:
		return "", false
	}
}

// DescribePause names what a paused run is waiting on, as the object of "paused
// for" or "waiting out". kind is the provider's own name for an exhausted usage
// limit and says nothing about any other cause.
func DescribePause(cause, kind string) string {
	if cause == PauseOperatorHold {
		return "the operator's pause on all harness activity"
	}
	if cause == PauseServerOverload {
		return "a transient provider server overload"
	}
	if outage, away := PausedForProviderOutage(cause); away {
		return DescribeProviderOutage(outage)
	}
	// A cause a newer build wrote is not read as a usage limit, which is only
	// what a record naming no cause at all means.
	if cause != "" && cause != PauseUsageLimit {
		return "a pause whose cause is " + UnknownValueShown(cause)
	}
	if strings.TrimSpace(kind) == "" {
		kind = "provider"
	}
	return "an exhausted " + kind + " usage limit"
}

// MaxCheckOutputBytes bounds the captured output a failing check may carry into
// durable state and into the developer's next attempt. A verbose suite must not
// be able to fill either with output that is mostly unrelated to the failure.
const MaxCheckOutputBytes = 8 << 10

// CheckFailure is the local or forge check a repair attempt was handed back. It
// is durable for the same reason the findings are: an attempt interrupted
// before it ran has to be reissued with exactly the input it was given, and a
// run that spends its attempts has to name what still fails. The output is the
// bounded capture rather than everything the check printed.
type CheckFailure struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output,omitempty"`
	// FailingTests is each failing test with its file, as the project's
	// declared reading named them from the check's output, or why the failure
	// could not be read that way (failing_tests in the configuration). It is
	// absent for a check no reading applies to.
	FailingTests *checks.FailingTests `json:"failing_tests,omitempty"`
	// TouchedTests is each of those failing tests judged touched or untouched
	// by the change's paths, and whether the failure is confined to tests the
	// change does not touch, with the reason (checks.JudgeTouched). It is absent
	// where FailingTests is.
	TouchedTests *checks.TouchedTests `json:"touched_tests,omitempty"`
	// ForgeHeadCommit names the revision a forge check failed on. The forge
	// reports a conclusion rather than a process exit code, so ExitCode is not
	// used for this input.
	ForgeHeadCommit string `json:"forge_head_commit,omitempty"`
	// LocalPromotion keeps the history that authorized cleanup when the failed
	// forge revision was already promoted locally. It is not current integration
	// or approval credit: a repair must pass the gates again.
	LocalPromotion *Integration `json:"local_promotion,omitempty"`
	// ReviewBefore is the reviewer's verdict this check failed after: a review
	// recorded findings, the developer answered them, and the answer failed this
	// check before any reviewer saw it. It is kept beside the failure rather than
	// cleared with the rest of the review, because the findings are still what the
	// reviewer asked for and a repair that cannot see them can undo them. Its
	// place on the failure is the order: the review came first.
	ReviewBefore *ReviewBefore `json:"review_before,omitempty"`
	// QueueReview is the merge queue's review that sent the change back, with
	// every finding as its reviewer wrote it, where that review rather than a
	// check is what failed. Output holds only the hand-back's bounded reason.
	QueueReview *ReviewBefore `json:"queue_review,omitempty"`
	// RefusedPush says what failed is the forge refusing the change's push for
	// what it carries, rather than a check: Output is the forge's words, and
	// Command names the push (runstate.PushRefusal).
	RefusedPush bool `json:"refused_push,omitempty"`
	// ProcessStop is what was said of a check, or of the developer's session,
	// that the harness stopped because its run held too many processes
	// (ProcessStops), and empty for one it did not stop.
	ProcessStop string `json:"process_stop,omitempty"`
}

// Same reports whether two check failures say the same thing. Several of the
// fields are pointers, so comparing the structs with == compares where each
// reading was decoded to rather than what it says, and two readings of one
// stored failure always differ. They are compared as the record stores them
// instead, which is also what makes an absent list and an empty one the same
// failure wherever the record leaves both out.
func (f CheckFailure) Same(other CheckFailure) bool {
	mine, err := json.Marshal(f)
	if err != nil {
		return reflect.DeepEqual(f, other)
	}
	theirs, err := json.Marshal(other)
	if err != nil {
		return reflect.DeepEqual(f, other)
	}
	return bytes.Equal(mine, theirs)
}

// MaxQueueReviewFindingBytes bounds each text of a finding in a QueueReview. It
// is the size of a reviewer's whole verdict, so a finding that could be read is
// kept whole.
const MaxQueueReviewFindingBytes = 64 << 10

// ReviewBefore is what a review that came before a failing check asked for.
type ReviewBefore struct {
	// Decision is the reviewer's decision, such as repair.
	Decision string `json:"decision,omitempty"`
	Summary  string `json:"summary,omitempty"`
	// ReviewedCommit is the tip of the change the reviewer read, which is an
	// earlier commit than the one the check failed on.
	ReviewedCommit string    `json:"reviewed_commit,omitempty"`
	Findings       []Finding `json:"findings"`
}

// Validate reports every contract violation in the recorded review at once.
func (r ReviewBefore) Validate() error {
	var problems []error
	if r.Decision != "" && !slices.Contains(reviewDecisions, r.Decision) {
		problems = append(problems, UnknownValueError{Field: "decision", Value: string(r.Decision)})
	}
	if r.ReviewedCommit != "" && !commitPattern.MatchString(r.ReviewedCommit) {
		problems = append(problems, errors.New("reviewed_commit must be a full commit id"))
	}
	if len(r.Summary) > MaxReviewSummaryBytes {
		problems = append(problems, fmt.Errorf("summary is %d bytes, which exceeds the %d byte bound", len(r.Summary), MaxReviewSummaryBytes))
	}
	for index, finding := range r.Findings {
		if err := finding.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("findings[%d]: %w", index, err))
		}
	}
	return errors.Join(problems...)
}

// Validate reports every contract violation in the recorded check at once.
func (c CheckFailure) Validate() error {
	var problems []error
	if strings.TrimSpace(c.Command) == "" {
		problems = append(problems, errors.New("command is required"))
	}
	if c.QueueReview != nil {
		if err := c.QueueReview.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("queue_review: %w", err))
		}
	}
	if c.ReviewBefore != nil {
		if len(c.ReviewBefore.Findings) == 0 {
			problems = append(problems, errors.New("review_before: findings are required"))
		}
		if err := c.ReviewBefore.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("review_before: %w", err))
		}
	}
	if c.ForgeHeadCommit != "" && !commitPattern.MatchString(c.ForgeHeadCommit) {
		problems = append(problems, errors.New("forge_head_commit must be a full commit id"))
	}
	if c.LocalPromotion != nil {
		if err := c.LocalPromotion.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("local_promotion: %w", err))
		}
		if c.LocalPromotion.ThroughPullRequest || c.ForgeHeadCommit == "" || c.LocalPromotion.SourceCommit != c.ForgeHeadCommit {
			problems = append(problems, errors.New("local_promotion must be the local promotion of the failed forge revision"))
		}
	}
	if len(c.Output) > MaxCheckOutputBytes {
		problems = append(problems, fmt.Errorf("output is %d bytes, which exceeds the %d byte bound", len(c.Output), MaxCheckOutputBytes))
	}
	return errors.Join(problems...)
}

// The bounds a recorded execution is held to. They are this package's own
// rather than the reading package's for the reason the vocabulary above is:
// what a record may hold is decided by the schema that stores it.
const (
	MaxVerificationCommandBytes = 512
	MaxVerificationDetailBytes  = 2 << 10
	// MaxVerificationChecks bounds how many executions one record carries. A
	// developer that ran twenty commands against its change ran enough of them,
	// and a longer list is padding — which is the failure this gate has to avoid
	// teaching, so the record cannot grow without bound as a way of looking
	// thorough.
	MaxVerificationChecks = 20
	// MaxVerificationOwed bounds what one record is told it still owes. The list
	// is written by the harness rather than by an agent, so this is a guard on a
	// record growing rather than on anything untrusted.
	MaxVerificationOwed = 8
)

// VerificationExecution is one command a developer recorded running, and how it
// ended.
type VerificationExecution struct {
	Command string `json:"command"`
	Outcome string `json:"outcome"`
	// Detail is what refused or what broke, on an execution that failed.
	Detail string `json:"detail,omitempty"`
}

// Validate reports every contract violation in one recorded execution at once.
func (v VerificationExecution) Validate() error {
	var problems []error
	switch trimmed := strings.TrimSpace(v.Command); {
	case trimmed == "":
		problems = append(problems, errors.New("command is required"))
	case len(trimmed) > MaxVerificationCommandBytes:
		problems = append(problems, fmt.Errorf("command is %d bytes, which exceeds the %d byte bound", len(trimmed), MaxVerificationCommandBytes))
	}
	if !slices.Contains(verificationOutcomes, v.Outcome) {
		problems = append(problems, UnknownValueError{Field: "outcome", Value: string(v.Outcome)})
	}
	if len(v.Detail) > MaxVerificationDetailBytes {
		problems = append(problems, fmt.Errorf("detail is %d bytes, which exceeds the %d byte bound", len(v.Detail), MaxVerificationDetailBytes))
	}
	return errors.Join(problems...)
}

// CheckStage is the deterministic check stage as the record last saw it: when
// it began, the bound it runs under, which check it is on, and — once it has
// ended — what it spent. It is durable so that a surface reading the run while
// its checks run can say how much of the bound has gone rather than only how
// long the run has been going, which on 2026-09-19 was the difference between a
// two-hour check stage being visible and being discovered by looking.
//
// It describes the current attempt's stage. Every attempt runs the checks
// again, so it is written afresh as each stage starts and the previous
// attempt's stage is not kept beside it.
type CheckStage struct {
	StartedAt time.Time `json:"started_at"`
	// BoundSeconds is the bound in force for the stage, in seconds for the
	// reason every other span on the record is: execution.check_stage_timeout
	// scaled for the machine's load the way a local Git command's budget is.
	BoundSeconds int64 `json:"bound_seconds"`
	// ConfiguredSeconds is execution.check_stage_timeout as configured, before
	// the load scaled it, and Load and Cores are the reading that scaled it: the
	// largest one-minute load average seen as a check began, and the cores it was
	// read against. A stage whose load could not be read records no Cores, and
	// a record written before the bound scaled records none of the three.
	ConfiguredSeconds int64   `json:"configured_seconds,omitempty"`
	Load              float64 `json:"load,omitempty"`
	Cores             int     `json:"cores,omitempty"`
	// Command is the check the stage is on, or the last one it ran.
	Command string `json:"command,omitempty"`
	// FinishedAt and ElapsedSeconds are written when the stage ends, however it
	// ends. Absent, the stage is still running. The spend carries no `omitempty`
	// because a stage that ended inside its first second is a stage that
	// ended, and a record that dropped the figure would read as one still
	// running.
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	ElapsedSeconds int64      `json:"elapsed_seconds"`
	// Narrowed is what the gate was told the change touches, in the words the
	// checks were given it in, so a run over a change to one package can be
	// read afterwards as having been narrowed to it. Where the change touched
	// what a configured path check vouches for, it also says which check the
	// gate added and which path added it, and it names each path check the gate
	// passed over as not run because the change touches nothing its list covers.
	Narrowed string `json:"narrowed,omitempty"`
	// StoppedAtBound reports a stage that ended because it reached its bound,
	// with Command naming the check it stopped.
	StoppedAtBound bool `json:"stopped_at_bound,omitempty"`
	// CheckConfiguredSeconds is execution.check_timeout as configured, and
	// CheckLimitSeconds the limit the check Command names was given: the
	// configured figure scaled for the load the stage's bound is scaled for, by
	// the same rule and ceiling, never above the stage's bound, and never above
	// what the check's rerun allowance has left on this candidate
	// (State.CheckRerunRemaining). CheckElapsedSeconds is what that check ran
	// for, and CheckStoppedAtLimit reports a stage that ended because the check
	// reached its own limit rather than the stage's bound.
	CheckConfiguredSeconds int64 `json:"check_configured_seconds,omitempty"`
	CheckLimitSeconds      int64 `json:"check_limit_seconds,omitempty"`
	CheckElapsedSeconds    int64 `json:"check_elapsed_seconds,omitempty"`
	CheckStoppedAtLimit    bool  `json:"check_stopped_at_limit,omitempty"`
	// CheckStartedAt is when the check Command names launched, written as it
	// launches and cleared as the next check begins, so absent while a check is
	// waiting for a heavy check's place or has not launched yet. With
	// CheckLimitSeconds it says how long a restart onto a new build waits for
	// that check (CheckRunningUntil).
	CheckStartedAt *time.Time `json:"check_started_at,omitempty"`
	// Interrupted reports a stage the sweep closed because the process running
	// it died, with Command naming the check it was on. It is written by the
	// settlement rather than by the run, because a run that died wrote nothing;
	// without it a blocked run read as one still in its checks, with a spend
	// that grew for as long as the record stood.
	Interrupted bool `json:"interrupted,omitempty"`
	// Ran is every check of the stage that ran to a verdict of its own, passed
	// or failed, and CouldNotRun every check that said it could not run at all
	// (checks.CouldNotRunPrefix), each with its reason. Both are written when
	// the stage ends. A check the stage never reached is in neither, which is
	// what lets a reading of many runs tell a check that has not run for a
	// while from one nothing asked.
	Ran         []string           `json:"ran,omitempty"`
	CouldNotRun []CheckCouldNotRun `json:"could_not_run,omitempty"`
	// Kept is every check this stage did not run because it had already passed
	// over the same candidate in the stage a restart onto a new build stopped
	// (KeptChecks). It is written as the stage begins, and a kept check is in
	// neither Ran nor CouldNotRun.
	Kept []string `json:"kept,omitempty"`
	// PermitWait is the stage's waiting for places among the machine's heavy
	// checks (execution.heavy_checks), absent on a stage that never waited.
	// Its waits are never counted against the bound: SpentBy leaves them out.
	PermitWait *HeavyCheckWait `json:"permit_wait,omitempty"`
}

// HeavyCheckWait is a stage's waiting for places among the machine's heavy
// checks: the check it is waiting to run now and since when, and what its
// earlier waits came to. A check's time starts when it launches, so this is
// what a stage's spend and a landing's leave out.
type HeavyCheckWait struct {
	Check         string     `json:"check,omitempty"`
	Since         *time.Time `json:"since,omitempty"`
	WaitedSeconds int64      `json:"waited_seconds,omitempty"`
}

// Waiting reports a stage waiting for a place now.
func (w *HeavyCheckWait) Waiting() bool {
	return w != nil && w.Check != "" && w.Since != nil
}

// WaitedBy is every wait as of a moment, the one still going included.
func (w *HeavyCheckWait) WaitedBy(now time.Time) time.Duration {
	if w == nil {
		return 0
	}
	waited := time.Duration(w.WaitedSeconds) * time.Second
	if w.Waiting() && now.After(*w.Since) {
		waited += now.Sub(*w.Since)
	}
	return waited
}

// Begin records that the stage has begun waiting for a place to run check.
func (w *HeavyCheckWait) Begin(check string, since time.Time) {
	w.Check, w.Since = check, &since
}

// Granted records that the wait ended with a place given, after waited.
func (w *HeavyCheckWait) Granted(waited time.Duration) {
	if waited > 0 {
		w.WaitedSeconds += int64(waited / time.Second)
	}
	w.Check, w.Since = "", nil
}

// Says is the wait in a phrase: "waiting 4m for a free place to run make
// race", and empty for a stage not waiting.
func (w *HeavyCheckWait) Says(now time.Time) string {
	if !w.Waiting() {
		return ""
	}
	return fmt.Sprintf("waiting %s for a free place to run %s", describeSpan(now.Sub(*w.Since)), w.Check)
}

func (w *HeavyCheckWait) validate() error {
	if w == nil {
		return nil
	}
	var problems []error
	if w.WaitedSeconds < 0 {
		problems = append(problems, errors.New("permit_wait.waited_seconds cannot be negative"))
	}
	if (w.Check == "") != (w.Since == nil) {
		problems = append(problems, errors.New("permit_wait names the check it waits for and since when, or neither"))
	}
	return errors.Join(problems...)
}

// CloseInterrupted ends a stage the process running it never ended: the sweep
// settling the run calls it, so the record says the checks were interrupted
// rather than still running. A stage already ended is left as it is.
func (c *CheckStage) CloseInterrupted(now time.Time) {
	if c == nil || !c.Running() {
		return
	}
	finished := now
	c.FinishedAt = &finished
	c.ElapsedSeconds = int64(c.SpentBy(now) / time.Second)
	c.Interrupted = true
}

// Validate reports every contract violation in the recorded stage at once.
func (c CheckStage) Validate() error {
	var problems []error
	if c.StartedAt.IsZero() {
		problems = append(problems, errors.New("started_at is required"))
	}
	if c.BoundSeconds <= 0 {
		problems = append(problems, errors.New("bound_seconds must be positive"))
	}
	if c.ElapsedSeconds < 0 {
		problems = append(problems, errors.New("elapsed_seconds cannot be negative"))
	}
	if c.ConfiguredSeconds < 0 || (c.ConfiguredSeconds > 0 && c.ConfiguredSeconds > c.BoundSeconds) {
		problems = append(problems, errors.New("configured_seconds must be positive and no more than the bound the load scaled it to"))
	}
	if c.Load < 0 || c.Cores < 0 {
		problems = append(problems, errors.New("load and cores cannot be negative"))
	}
	if c.CheckConfiguredSeconds < 0 || c.CheckLimitSeconds < 0 || c.CheckElapsedSeconds < 0 {
		problems = append(problems, errors.New("check_configured_seconds, check_limit_seconds, and check_elapsed_seconds cannot be negative"))
	}
	if c.FinishedAt != nil && c.FinishedAt.Before(c.StartedAt) {
		problems = append(problems, errors.New("finished_at cannot precede started_at"))
	}
	if c.CheckStartedAt != nil && c.CheckStartedAt.Before(c.StartedAt) {
		problems = append(problems, errors.New("check_started_at cannot precede started_at"))
	}
	if err := c.PermitWait.validate(); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}

// Passed reports an execution that ran and succeeded.
func (v VerificationExecution) Passed() bool { return v.Outcome == VerificationPassed }

// Started reports an execution that ran, whichever way it then went. It is what
// the probe answers, and it is deliberately not Passed: a suite that ran and
// failed has proved the environment works.
func (v VerificationExecution) Started() bool { return v.Outcome != VerificationRefused }

// Verification is what the developer recorded executing: the probe it ran before
// it changed anything, the checks it ran against the change, and — where the
// record did not meet the bar — what it still owes.
//
// It is durable because three different readers need it after the process that
// took it is gone. A repair attempt interrupted before it ran has to be reissued
// with exactly the input it was given; the reviewer is shown what the developer
// executed beside the change it is judging; and a run that stops for want of a
// record has to be able to say so on the work item, where the whole point is
// that nobody has to take the run's word for what was run.
type Verification struct {
	// Probe is the execution made before anything was changed, and is absent on a
	// record that never made one.
	Probe *VerificationExecution `json:"probe,omitempty"`
	// Checks are the executions made against the change itself.
	Checks []VerificationExecution `json:"checks,omitempty"`
	// Owed is what the record still lacks, in the harness's own words. A record
	// that meets the bar owes nothing, and this is empty.
	Owed []string `json:"owed,omitempty"`
	// Problem is a block the harness could not read, recorded rather than
	// discarded: a developer that wrote one was trying to say what it ran, and
	// the difference between an unreadable record and no record at all is what
	// whoever reads this afterwards needs.
	Problem string `json:"problem,omitempty"`
}

// Met reports a record that satisfies the bar: something was recorded, and
// nothing is owed.
func (v Verification) Met() bool {
	return v.Probe != nil && len(v.Owed) == 0 && strings.TrimSpace(v.Problem) == ""
}

// Validate reports every contract violation in the recorded verification at once.
func (v Verification) Validate() error {
	var problems []error
	if v.Probe != nil {
		if err := v.Probe.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("probe: %w", err))
		}
	}
	if len(v.Checks) > MaxVerificationChecks {
		problems = append(problems, fmt.Errorf("%d checks are recorded, which exceeds the bound of %d", len(v.Checks), MaxVerificationChecks))
	}
	for index, check := range v.Checks {
		if err := check.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("checks[%d]: %w", index, err))
		}
	}
	if len(v.Owed) > MaxVerificationOwed {
		problems = append(problems, fmt.Errorf("%d owed entries are recorded, which exceeds the bound of %d", len(v.Owed), MaxVerificationOwed))
	}
	if len(v.Problem) > MaxChannelProblemBytes {
		problems = append(problems, fmt.Errorf("problem is %d bytes, which exceeds the %d byte bound", len(v.Problem), MaxChannelProblemBytes))
	}
	return errors.Join(problems...)
}

// Bound is the stage's bound as a span.
func (c CheckStage) Bound() time.Duration {
	return time.Duration(c.BoundSeconds) * time.Second
}

// Configured is execution.check_stage_timeout as configured, and the bound
// itself on a record that predates the load scaling it.
func (c CheckStage) Configured() time.Duration {
	if c.ConfiguredSeconds <= 0 {
		return c.Bound()
	}
	return time.Duration(c.ConfiguredSeconds) * time.Second
}

// Scaled reports a bound the machine's load raised above the configured figure.
func (c CheckStage) Scaled() bool {
	return c.Bound() > c.Configured()
}

// LoadSays names the load reading the bound was scaled by, in the words every
// surface uses for it, and is empty where the load could not be read.
func (c CheckStage) LoadSays() string {
	if c.Cores <= 0 {
		return ""
	}
	return fmt.Sprintf("a one-minute load average of %.1f on %d cores", c.Load, c.Cores)
}

// BoundSays says the bound in force beside the configured figure: the bound
// alone where the load did not raise it, and where it did, the configured
// figure and the load that scaled it.
func (c CheckStage) BoundSays() string {
	if !c.Scaled() {
		return describeSpan(c.Bound())
	}
	return fmt.Sprintf("%s (%s configured, scaled for %s)", describeSpan(c.Bound()), describeSpan(c.Configured()), c.LoadSays())
}

// Running reports a stage that has started and not ended.
func (c CheckStage) Running() bool {
	return c.FinishedAt == nil
}

// CheckRunningUntil reports a check launched and still running in a stage
// that has not ended, and how long a restart onto a new build waits for it:
// until its launch plus its configured limit, execution.check_timeout, or plus
// the limit it was given where that is shorter. A limit the machine's load
// scaled above the configured figure is not waited for in full, because load
// can scale it to hours and a restart that waited that long would leave every
// part of the product on the old build for them. A stage between checks,
// waiting for a heavy check's place, or recording no limit has no check
// running to report.
func (c CheckStage) CheckRunningUntil() (time.Time, bool) {
	if !c.Running() || c.CheckStartedAt == nil || c.CheckStartedAt.IsZero() || c.CheckLimitSeconds <= 0 || c.PermitWait.Waiting() {
		return time.Time{}, false
	}
	limit := c.CheckLimitSeconds
	if c.CheckConfiguredSeconds > 0 && c.CheckConfiguredSeconds < limit {
		limit = c.CheckConfiguredSeconds
	}
	return c.CheckStartedAt.Add(time.Duration(limit) * time.Second), true
}

// Elapsed is what the stage spent, as recorded when it ended.
func (c CheckStage) Elapsed() time.Duration {
	return time.Duration(c.ElapsedSeconds) * time.Second
}

// SpentBy is what the stage has spent as of a moment: the recorded spend once
// it has ended, and the time since it began while it runs, less whatever it
// has spent waiting for places among the machine's heavy checks.
func (c CheckStage) SpentBy(now time.Time) time.Duration {
	if c.FinishedAt != nil {
		return time.Duration(c.ElapsedSeconds) * time.Second
	}
	if spent := now.Sub(c.StartedAt) - c.PermitWait.WaitedBy(now); spent > 0 {
		return spent
	}
	return 0
}

// CheckRanItsLimit reports that the check Command names ran for the whole of
// its own limit, measured from when it launched. A check reported out of time
// short of it was stopped by something else, so no surface may say it reached its
// limit: a message naming a limit the check's own running time contradicts is
// one nobody can act on. A second's slack covers the rounding to whole seconds.
func (c CheckStage) CheckRanItsLimit() bool {
	return c.CheckLimitSeconds > 0 && c.CheckElapsedSeconds+1 >= c.CheckLimitSeconds
}

// Describe says where the stage stands, in the words every surface uses for
// it: what it has spent of its bound, and which check it is on.
func (c CheckStage) Describe(now time.Time) string {
	said := fmt.Sprintf("checks: %s of %s", describeSpan(c.SpentBy(now)), c.BoundSays())
	if c.Running() && c.PermitWait.Waiting() {
		return said + ", " + c.PermitWait.Says(now)
	}
	if c.Command != "" {
		switch {
		case c.StoppedAtBound:
			said += ", stopped at the bound during " + c.Command
		case c.CheckStoppedAtLimit && c.CheckRanItsLimit():
			said += fmt.Sprintf(", %s stopped unfinished at its own %s limit", c.Command, describeSpan(time.Duration(c.CheckLimitSeconds)*time.Second))
		case c.CheckStoppedAtLimit:
			said += fmt.Sprintf(", %s stopped unfinished after %s, before its own limit ran out", c.Command, describeSpan(time.Duration(c.CheckElapsedSeconds)*time.Second))
		case c.Interrupted:
			said += ", interrupted during " + c.Command
		case c.Running():
			said += ", on " + c.Command
		}
	}
	return said
}

// describeSpan says a span the way an operator reads one: whole minutes once
// it is minutes, and seconds under that.
func describeSpan(span time.Duration) string {
	if span < time.Minute {
		return fmt.Sprintf("%ds", int(span.Seconds()))
	}
	return fmt.Sprintf("%dm", int(span.Minutes()))
}

// LandingChecks is what the landing checks made of the commit a run integrated: the
// commit, each check with its result, whether the landing was green, and the
// work item a red landing filed. It is on the run rather than in a record of
// its own because a landing is a fact about the change that run landed, and
// the run's record is what every surface already reads for it.
//
// It is written after the run is terminal and never changes what the run
// recorded about itself: the run succeeded, its item closed, and a red landing
// is news about the target branch rather than a verdict on the attempt.
type LandingChecks struct {
	Commit    string    `json:"commit"`
	StartedAt time.Time `json:"started_at"`
	// FinishedAt is absent while the landing checks run.
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// TargetBranch is the branch the commit landed on, which is what landings
	// queue on: at most one landing per target branch runs its checks at a time.
	TargetBranch string `json:"target_branch,omitempty"`
	// WaitingSince is when the landing found another landing on its branch
	// running and began waiting its turn, and AdmittedAt when that landing let
	// it in. Both are absent on a landing that never waited. A landing with
	// WaitingSince and no AdmittedAt is waiting — or, once finished, waited out
	// its bound or died waiting — and has run no check and cut no checkout.
	WaitingSince *time.Time `json:"waiting_since,omitempty"`
	AdmittedAt   *time.Time `json:"admitted_at,omitempty"`
	// PermitWait is the landing's waiting for places among the machine's heavy
	// checks, taken after the landing's turn on its branch and never before
	// it, absent on a landing that never waited for one.
	PermitWait *HeavyCheckWait `json:"permit_wait,omitempty"`
	// BoundSeconds is the budget each landing check ran under —
	// execution.landing_check_timeout — which is its own rather than the
	// gate's: the suite moved to the landing is the one too long for the gate's
	// stage bound, so a landing bounded the same way would stop every time.
	// The landing has no stage bound; its checks together may take the sum.
	BoundSeconds int64                `json:"bound_seconds"`
	Checks       []LandingCheckResult `json:"checks,omitempty"`
	// Ran reports the checks ran to a verdict of their own — every one of them
	// passed or failed on its own exit — and Green that every one of them
	// passed. Both are meaningful once FinishedAt is set. A landing whose checks
	// could not run, or were stopped before they finished — at a budget, by a
	// cancelled process, by a process that died — is neither green nor red: a
	// stopped check judged nothing, so the landing is unverified, and Problem
	// says why.
	Ran   bool `json:"ran,omitempty"`
	Green bool `json:"green,omitempty"`
	// FiledWorkItem is the item a red landing filed, and FilingProblem is why
	// none could be, so a red landing whose item the tracker refused is read as
	// exactly that rather than as one nobody filed for. FiledEarlier reports
	// that the item was filed by an earlier landing of the same check on the
	// same branch and this landing was noted on it rather than filed again.
	FiledWorkItem string `json:"filed_work_item,omitempty"`
	FiledEarlier  bool   `json:"filed_earlier,omitempty"`
	FilingProblem string `json:"filing_problem,omitempty"`
	// Problem is what went wrong around the checks rather than in them — no
	// checkout could be cut, they could not be run, the checkout would not go
	// away, the item would not take the note — which is a different fact from a
	// red landing and is said beside whichever result there is.
	Problem string `json:"problem,omitempty"`
}

// LandingCheckResult is one landing check's result, in the same figures the gate's
// checks record.
type LandingCheckResult struct {
	Command        string `json:"command"`
	Passed         bool   `json:"passed"`
	ExitCode       int    `json:"exit_code"`
	ElapsedSeconds int64  `json:"elapsed_seconds"`
	// StoppedAtBound reports a check stopped at its budget rather than one that
	// ran to its own exit, which makes the landing unverified rather than red.
	StoppedAtBound bool `json:"stopped_at_bound,omitempty"`
	// Output is the bounded capture of a failing check, for the item a red
	// landing files and for whoever reads the run.
	Output string `json:"output,omitempty"`
	// CouldNotRun is the reason a check that said it could not run gave. Such
	// a check is neither a pass nor a failure, so it makes nothing red.
	CouldNotRun string `json:"could_not_run,omitempty"`
}

// Validate reports every contract violation in the recorded landing at once.
func (l LandingChecks) Validate() error {
	var problems []error
	if strings.TrimSpace(l.Commit) == "" {
		problems = append(problems, errors.New("commit is required"))
	}
	if l.StartedAt.IsZero() {
		problems = append(problems, errors.New("started_at is required"))
	}
	if l.BoundSeconds <= 0 {
		problems = append(problems, errors.New("bound_seconds must be positive"))
	}
	if err := l.PermitWait.validate(); err != nil {
		problems = append(problems, err)
	}
	for index, check := range l.Checks {
		if strings.TrimSpace(check.Command) == "" {
			problems = append(problems, fmt.Errorf("check %d: command is required", index))
		}
		if len(check.Output) > MaxCheckOutputBytes {
			problems = append(problems, fmt.Errorf("check %d: output is %d bytes, which exceeds the %d byte bound", index, len(check.Output), MaxCheckOutputBytes))
		}
	}
	return errors.Join(problems...)
}

// Finished reports a landing whose checks have ended, one way or another.
func (l LandingChecks) Finished() bool {
	return l.FinishedAt != nil
}

// CloseInterrupted ends a landing the process running its checks never ended,
// as unverified: the sweep settling the run calls it, because a landing that
// reads as running forever is one nobody was told went unverified. A landing
// already ended is left as it is.
func (l *LandingChecks) CloseInterrupted(now time.Time) {
	if l == nil || l.Finished() {
		return
	}
	finished := now
	l.FinishedAt = &finished
	l.Ran = false
	l.Green = false
	if l.Waiting() {
		l.Problem = strings.TrimPrefix(l.Problem+"; the process waiting its turn behind another landing died before the landing checks started", "; ")
		return
	}
	l.Problem = strings.TrimPrefix(l.Problem+"; the process running the landing checks died before they ended", "; ")
}

// Waiting reports a landing that found another landing on its branch running
// and was never let in: while it is unfinished, it is queued rather than
// running.
func (l LandingChecks) Waiting() bool {
	return l.WaitingSince != nil && l.AdmittedAt == nil
}

// Red reports a finished landing whose checks ran and did not all pass.
func (l LandingChecks) Red() bool {
	return l.Finished() && l.Ran && !l.Green
}

// Unverified reports a finished landing whose checks could not run, which is
// neither green nor red and is the state Problem explains.
func (l LandingChecks) Unverified() bool {
	return l.Finished() && !l.Ran
}

// AllPassed reports every recorded check passed, leaving out a check that
// could not run, which judged nothing.
func (l LandingChecks) AllPassed() bool {
	for _, check := range l.Checks {
		if !check.Passed && check.CouldNotRun == "" {
			return false
		}
	}
	return true
}

// Bound is the stage bound the landing checks ran under, as a span.
func (l LandingChecks) Bound() time.Duration {
	return time.Duration(l.BoundSeconds) * time.Second
}

// Failing is the first landing check that ran and did not pass, and whether
// there is one.
func (l LandingChecks) Failing() (LandingCheckResult, bool) {
	for _, check := range l.Checks {
		if !check.Passed && check.CouldNotRun == "" {
			return check, true
		}
	}
	return LandingCheckResult{}, false
}

// Describe says what became of the landing, in one line every surface uses,
// as of now: a landing still waiting for a place says how long it has waited.
func (l LandingChecks) Describe(now time.Time) string {
	commit := l.Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	var said string
	switch {
	case !l.Finished() && l.Waiting():
		return fmt.Sprintf("landing checks waiting over %s behind another landing on %s, since %s", commit, nonEmptyBranch(l.TargetBranch), l.WaitingSince.UTC().Format(time.RFC3339))
	case !l.Finished() && l.PermitWait.Waiting():
		return fmt.Sprintf("landing checks over %s %s, since %s", commit, l.PermitWait.Says(now), l.PermitWait.Since.UTC().Format(time.RFC3339))
	case !l.Finished():
		return fmt.Sprintf("landing checks running over %s, each bounded at %s", commit, describeSpan(l.Bound()))
	case !l.Ran:
		said = fmt.Sprintf("unverified landing: the landing checks did not run to the end over %s", commit)
	case l.Green:
		said = fmt.Sprintf("green landing: %s passed over %s in %s", count(len(l.Checks), "landing check"), commit, describeSpan(l.spent()))
	default:
		failing, _ := l.Failing()
		said = fmt.Sprintf("red landing: %s exited %d over %s", failing.Command, failing.ExitCode, commit)
		switch {
		case l.FiledWorkItem != "" && l.FiledEarlier:
			said += "; red again on " + l.FiledWorkItem + ", filed by an earlier landing"
		case l.FiledWorkItem != "":
			said += "; filed as " + l.FiledWorkItem
		case l.FilingProblem != "":
			said += "; no item could be filed: " + l.FilingProblem
		}
	}
	for _, check := range l.Checks {
		if check.CouldNotRun != "" {
			said += "; " + (CheckCouldNotRun{Command: check.Command, Reason: check.CouldNotRun}).Says()
		}
	}
	if l.WaitingSince != nil && l.AdmittedAt != nil {
		said += fmt.Sprintf(", after waiting %s behind another landing on %s", describeSpan(l.AdmittedAt.Sub(*l.WaitingSince)), nonEmptyBranch(l.TargetBranch))
	}
	if l.Problem != "" {
		said += " (" + l.Problem + ")"
	}
	return said
}

// nonEmptyBranch names a landing's branch, or says it went unrecorded, which is
// every landing recorded before landings queued.
func nonEmptyBranch(branch string) string {
	if branch == "" {
		return "its target branch"
	}
	return branch
}

// spent is how long the checks themselves took: from the landing's admission
// where it waited its turn, so the wait is said once and not counted twice.
func (l LandingChecks) spent() time.Duration {
	if l.FinishedAt == nil {
		return 0
	}
	if l.AdmittedAt != nil {
		return l.FinishedAt.Sub(*l.AdmittedAt)
	}
	return l.FinishedAt.Sub(l.StartedAt)
}

// ChecksPassed is the evidence that every configured check passed over the
// change this run is carrying, bound to the change it passed over: the content
// of the change as the worktree held it, the attempt that produced it, and the
// commit the harness made of it. It is what the promotion reads before it moves the target branch.
// Control flow already orders the checks in front of the promotion, and that is
// not the same guarantee: an integration reached by any route has to find this
// on the record, for exactly the content it is about to promote, or refuse. A
// later attempt invalidates it by moving the attempt count, an edit to the
// worktree invalidates it by moving the content, and a failing check clears it,
// so it never describes a change the gate has moved past.
type ChecksPassed struct {
	// Content names the change the checks passed over, as the worktree manager
	// names it: a versioned digest over the base, every path the change touches,
	// its Git mode, and its regular-file blob or symlink target text. It is the
	// binding that always holds and makes this evidence about a revision rather
	// than about a moment. The promotion reads the worktree again and refuses
	// a change whose content differs, whether or not anything was ever committed.
	Content string `json:"content"`
	// Attempt is the repair attempt the checks ran over, which is the run's
	// RepairAttempts at the time. The first attempt is zero.
	Attempt int `json:"attempt"`
	// Commit is the harness commit the worktree stood at when the checks ran.
	// Every developer invocation is committed as it ends, publishing or not, and
	// a replayed promotion records the rebased commit before the gate is
	// re-earned, so a change the checks passed over has one; it is empty only for
	// an attempt that changed nothing. It is held to beside the content because a
	// commit is what the branch and the forge name the change by.
	Commit string `json:"commit,omitempty"`
	// Commands are the configured checks that passed, in the order they ran.
	Commands []string `json:"commands,omitempty"`
	// CheckSet is the digest of the list of checks a confirmed document's
	// landing ran (config.CheckSetDigest): its document checks, or the full
	// checks where none are declared. Its promotion refuses evidence recorded
	// under any other list. Empty for every other run.
	CheckSet string `json:"check_set,omitempty"`
	// CouldNotRun are the configured checks that said they could not run, with
	// why: the gate let the change on without them, and this is where the
	// evidence says which checks it is short of.
	CouldNotRun []CheckCouldNotRun `json:"could_not_run,omitempty"`
	// Narrowed is what the checks were told the change touches where that was
	// less than the whole module, in the words the stage recorded it in, and
	// empty where they were told the whole module. Evidence from narrowed checks
	// does not promote a change: the merge candidate is checked whole first, and
	// that check's evidence replaces this.
	Narrowed string `json:"narrowed,omitempty"`
	// WholeLeftToQueue is this run not checking its approved change over the
	// whole module itself, because the merge queue is switched on and the
	// harness's own queue checks the candidate it lands that way. Narrowed
	// evidence carrying it admits the change to that queue and promotes
	// nothing; the queue lands it only where its own checks of the candidate
	// passed every check this evidence names. Where the queue will not check it
	// after all — the forge's own queue would land it, or the switch was turned
	// off — the run's promotion checks it whole first and replaces this
	// evidence.
	WholeLeftToQueue bool `json:"whole_left_to_queue,omitempty"`
	// WholeBy names the queue run that checked the change whole in this run's
	// place — the entry, the generation, and the commit it checked, which is
	// the commit that landed — written by the queue when it lands the change.
	// Empty until then, and for a run that checked its change whole itself.
	WholeBy string `json:"whole_by,omitempty"`
	// Ran is every check of the stage that earned this evidence, in the order
	// they ran, as each ended: how it ended and when it started and finished.
	// It is what the reviewer is shown of the checks where the review is made
	// by a later process than the one that ran them — a run that waited for the
	// forge's checks, or was picked back up after a restart — whose own memory
	// of the stage is gone. Each keeps the closing lines of what it printed,
	// where a check says what it ran and how that ended — such as a test
	// runner's count of passed tests — so a pass that ran nothing can be told
	// from one that ran everything; the whole of what it printed stays in the
	// run's event log, which the reviewer is told. Empty on evidence recorded
	// before this field existed.
	Ran []RecordedCheck `json:"ran,omitempty"`
	At  time.Time       `json:"at"`
}

// RecordedCheck is one check as it ended, kept on the evidence it helped earn.
// A check that said it could not run is here too, and why it could not is in
// the evidence's CouldNotRun under the same command.
// Stdout and Stderr are the last MaxRecordedCheckOutputBytes of each stream
// it wrote, cut at a line where one falls inside the bound.
type RecordedCheck struct {
	Command    string                  `json:"command"`
	Status     execution.ProcessStatus `json:"status"`
	ExitCode   int                     `json:"exit_code"`
	StartedAt  time.Time               `json:"started_at"`
	FinishedAt time.Time               `json:"finished_at"`
	Stdout     string                  `json:"stdout,omitempty"`
	Stderr     string                  `json:"stderr,omitempty"`
}

// MaxRecordedCheckOutputBytes bounds each output stream a RecordedCheck keeps:
// enough for the lines a check closes on, and small enough that a stage of
// many checks does not swell the run's record.
const MaxRecordedCheckOutputBytes = 2 << 10

// Validate rejects evidence that cannot describe checks that actually ran.
func (c ChecksPassed) Validate() error {
	var problems []error
	if strings.TrimSpace(c.Content) == "" {
		problems = append(problems, errors.New("content is required: evidence bound to no change is evidence for any change"))
	}
	if c.Attempt < 0 {
		problems = append(problems, fmt.Errorf("attempt %d cannot be negative", c.Attempt))
	}
	if c.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	for i, command := range c.Commands {
		if strings.TrimSpace(command) == "" {
			problems = append(problems, fmt.Errorf("commands[%d] is blank", i))
		}
	}
	for i, check := range c.Ran {
		if strings.TrimSpace(check.Command) == "" {
			problems = append(problems, fmt.Errorf("ran[%d]: command is blank", i))
		}
		if len(check.Stdout) > MaxRecordedCheckOutputBytes || len(check.Stderr) > MaxRecordedCheckOutputBytes {
			problems = append(problems, fmt.Errorf("ran[%d]: output exceeds the %d byte bound", i, MaxRecordedCheckOutputBytes))
		}
	}
	return errors.Join(problems...)
}

// MaxKeptCheckOutputBytes bounds each output stream a kept check carries: its
// last bytes, which is what the reviewer is quoted of a check in any case. The
// whole of what the check printed stays in the run's event log.
const MaxKeptCheckOutputBytes = MaxCheckOutputBytes

// KeptChecks is the checks of the current check stage that have passed so far,
// bound to the candidate they passed over the way ChecksPassed is: the content
// of the change as the worktree held it when the stage began, the attempt, and
// the harness commit. Each check is added as it passes.
//
// It exists for one reader. A watch session restarting onto a newly deployed
// build stops a run still in its checks once its wait runs out
// (execution.redeploy_drain_limit), and the run it picks back up is owed the
// gate from the checks. That run reruns only the checks this does not hold, and
// only where the candidate it is about to check is exactly the one these passed
// over; any other candidate runs every check again. Nothing else reuses it: every
// other entry to the checks writes it afresh.
type KeptChecks struct {
	Content string      `json:"content"`
	Attempt int         `json:"attempt"`
	Commit  string      `json:"commit,omitempty"`
	Checks  []KeptCheck `json:"checks,omitempty"`
}

// KeptCheck is one check that passed, as its result was when it finished: what
// the reviewer is shown of a check and the outcome notes name, and no more.
// Stdout and Stderr are the last MaxKeptCheckOutputBytes of each stream.
type KeptCheck struct {
	Command        string                  `json:"command"`
	Status         execution.ProcessStatus `json:"status"`
	ExitCode       int                     `json:"exit_code"`
	StartedAt      time.Time               `json:"started_at"`
	FinishedAt     time.Time               `json:"finished_at"`
	Stdout         string                  `json:"stdout,omitempty"`
	Stderr         string                  `json:"stderr,omitempty"`
	TimeoutSeconds int64                   `json:"timeout_seconds,omitempty"`
}

// Binds reports these results being for exactly this candidate.
func (k KeptChecks) Binds(content string, attempt int, commit string) bool {
	return strings.TrimSpace(k.Content) != "" && k.Content == content && k.Attempt == attempt && k.Commit == commit
}

// Validate rejects kept results that cannot say which candidate they are for.
func (k KeptChecks) Validate() error {
	var problems []error
	if strings.TrimSpace(k.Content) == "" {
		problems = append(problems, errors.New("content is required: results bound to no change are results for any change"))
	}
	if k.Attempt < 0 {
		problems = append(problems, fmt.Errorf("attempt %d cannot be negative", k.Attempt))
	}
	for index, check := range k.Checks {
		if strings.TrimSpace(check.Command) == "" {
			problems = append(problems, fmt.Errorf("checks[%d]: command is blank", index))
		}
		if len(check.Stdout) > MaxKeptCheckOutputBytes || len(check.Stderr) > MaxKeptCheckOutputBytes {
			problems = append(problems, fmt.Errorf("checks[%d]: output exceeds the %d byte bound", index, MaxKeptCheckOutputBytes))
		}
	}
	return errors.Join(problems...)
}

// MaxRefusedPaths bounds how many protected paths a refusal carries into
// durable state and into the developer's next attempt. A change that rewrote a
// whole artifact home must not be able to fill either with a listing, and the
// count of what was dropped is kept beside what was kept, so a bounded refusal
// never reads as the whole of what the gate caught.
const MaxRefusedPaths = 50

// PathRefusal is the protected-path gate's refusal a repair attempt was handed
// back: the upstream paths the change touched that the work item never granted.
// It is durable for the reason a failing check is, and for one more. An attempt
// interrupted before it ran has to be reissued with exactly the input it was
// given, and a run that spends its attempts has to name what it still refuses —
// and unlike a check, nothing re-derives this for a reader afterwards, because
// the worktree it describes is removed when the run is cleaned up.
type PathRefusal struct {
	// Paths are the refused paths, repository-relative, in the order they sort.
	Paths []string `json:"paths"`
	// Omitted is how many further refused paths the bound above dropped.
	Omitted int `json:"omitted,omitempty"`
	// Grants is what the work item did grant, recorded beside the refusal
	// because the two are read together: a refusal that looks wrong is most often
	// a grant that named the path differently, and a reader with only one half of
	// that cannot see it.
	Grants []string `json:"grants,omitempty"`
	// Intake names what the change did to the intake section of a configuration
	// file it was granted: one entry for each setting that differs from the run's
	// base, or one saying why the section could not be compared. A file refused
	// only for this is among Paths too, because it is a file the change has to
	// put back; this says which part of it, since no grant would have admitted
	// that part (protectedpath.IntakeChanges).
	Intake []string `json:"intake,omitempty"`
	// ReviewBefore is the reviewer's verdict this refusal came after: a review
	// recorded findings, the developer answered them, and the answer was refused
	// for its paths before any check ran or any reviewer saw it. It is kept for
	// the reason CheckFailure.ReviewBefore is: the findings are still what the
	// reviewer asked for, and a repair that cannot see them can undo them. Its
	// place on the refusal is the order: the review came first.
	ReviewBefore *ReviewBefore `json:"review_before,omitempty"`
}

// MaxIntakeSettings bounds how many intake settings a refusal carries, and
// MaxIntakeSettingBytes how long one entry may be, for the reason the refused
// paths are bounded.
const (
	MaxIntakeSettings     = 20
	MaxIntakeSettingBytes = 1 << 10
)

// Validate reports every contract violation in the recorded refusal at once.
func (p PathRefusal) Validate() error {
	var problems []error
	if len(p.Paths) == 0 {
		problems = append(problems, errors.New("at least one refused path is required"))
	}
	if len(p.Intake) > MaxIntakeSettings {
		problems = append(problems, fmt.Errorf("%d intake settings are recorded, which exceeds the bound of %d", len(p.Intake), MaxIntakeSettings))
	}
	for index, setting := range p.Intake {
		if strings.TrimSpace(setting) == "" {
			problems = append(problems, fmt.Errorf("intake[%d] is empty", index))
		}
		if len(setting) > MaxIntakeSettingBytes {
			problems = append(problems, fmt.Errorf("intake[%d] is %d bytes, which exceeds the bound of %d", index, len(setting), MaxIntakeSettingBytes))
		}
	}
	if len(p.Paths) > MaxRefusedPaths {
		problems = append(problems, fmt.Errorf("%d refused paths are recorded, which exceeds the bound of %d", len(p.Paths), MaxRefusedPaths))
	}
	for index, refused := range p.Paths {
		if strings.TrimSpace(refused) == "" {
			problems = append(problems, fmt.Errorf("paths[%d] is empty", index))
		}
	}
	if p.Omitted < 0 {
		problems = append(problems, errors.New("omitted cannot be negative"))
	}
	if p.ReviewBefore != nil {
		if len(p.ReviewBefore.Findings) == 0 {
			problems = append(problems, errors.New("review_before: findings are required"))
		}
		if err := p.ReviewBefore.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("review_before: %w", err))
		}
	}
	return errors.Join(problems...)
}

// MaxConflictedPaths bounds how many paths a refused replay carries into
// durable state and into the developer's next attempt, and
// MaxConflictDetailBytes bounds Git's own account of the refusal. A replay that
// stopped on a hundred files must not be able to fill either, and what the
// bound drops is counted beside what it kept, for the reason a bounded path
// refusal counts its own.
const (
	MaxConflictedPaths     = 50
	MaxConflictDetailBytes = 4 << 10
)

// MaxCarriedAmendmentRefusals bounds how many refused amendment proposals a run
// carries into a role's next invocation, and MaxAmendmentRefusalBytes bounds one
// of them. Both are generous for what actually accumulates — one reply proposes
// at most a handful of changes, and what one role is carrying is emptied by that
// role's next reply — and they are here so a provider emitting nothing but
// unreadable blocks cannot fill durable state or the next prompt with them.
const (
	MaxCarriedAmendmentRefusals = 10
	MaxAmendmentRefusalBytes    = 1 << 10
)

// AmendmentRefusal is one proposed change the harness could not record, waiting
// to be put in front of the agent that proposed it.
//
// The role is recorded with the words rather than left to be assumed from
// whichever agent is invoked next. What refuses a proposal is per-role — a
// proposal from the role that already owns the document is refused for being
// that role's own to make — so a refusal that arrived without its proposer could
// be shown to an agent that is then told not to claim something it never said,
// while the agent that did say it is still never told. That is the same false
// record this exists to end, one role over.
type AmendmentRefusal struct {
	// Role is the contract the proposer was working under when the harness
	// refused what it proposed, and is what decides whose next invocation opens
	// with this.
	Role domain.AgentRole `json:"role"`
	// Problem is the refusal in the harness's own words. It is carried verbatim:
	// what is wrong with the block is the whole of what its author needs to write
	// a different one, and a paraphrase is the harness guessing at that.
	Problem string `json:"problem"`
}

// MaxRunAmendments bounds how many proposals, raised and dropped together, a
// run's record keeps. One reply proposes at most amendment.MaxProposalsPerReply
// changes, so this is several times what a run's attempts ordinarily produce; it
// is here so a provider proposing on every reply cannot grow the record without
// limit. Past it nothing is dropped as a restatement, because a drop the record
// cannot hold is an argument lost with nothing anybody can find: the proposal is
// raised instead, which costs its owner a second copy at worst.
const MaxRunAmendments = 32

// RunAmendment is one proposal a run's agent made, and what the harness did with
// it: raised it, or dropped it as a restatement of one this run had already
// raised.
//
// It is on the run's record for two reasons. It is the memory a restatement is
// compared against, so a run continued in a second process — a usage-limit pause
// that exited on its in-process bound, a repair re-entering a stopped run —
// folds a restatement made there exactly as the first process would have. And a
// dropped restatement is written down with what it was folded into and how alike
// the two read, so a pair the comparison folded wrongly loses its second argument
// somewhere somebody can find it rather than nowhere.
type RunAmendment struct {
	// Role is the contract the proposer was working under.
	Role domain.AgentRole `json:"role"`
	// Artifact is the document the change is to, and Change is what it asks for,
	// in the proposer's own words — which is what the next proposal is compared
	// against, and what somebody reading a dropped one needs to judge the fold.
	Artifact string `json:"artifact"`
	Change   string `json:"change"`
	// ID is the recorded proposal, for one that was raised. It is empty for a
	// dropped one, which was never recorded and has no id anybody could look up.
	ID string `json:"id,omitempty"`
	// FoldedInto is the raised proposal a dropped one was read as restating, and
	// Likeness is the share of content words the two have in common, the score the
	// comparison folded it on. Both are empty for a raised proposal.
	FoldedInto string  `json:"folded_into,omitempty"`
	Likeness   float64 `json:"likeness,omitempty"`
}

// Dropped reports whether the proposal was folded into one already raised
// rather than raised itself.
func (a RunAmendment) Dropped() bool {
	return a.FoldedInto != ""
}

// Validate reports every contract violation in the recorded proposal at once.
func (a RunAmendment) Validate() error {
	var problems []error
	if err := domain.ValidateIdentifier("role", string(a.Role)); err != nil {
		problems = append(problems, err)
	}
	if strings.TrimSpace(a.Artifact) == "" {
		problems = append(problems, errors.New("artifact is required"))
	}
	if strings.TrimSpace(a.Change) == "" {
		problems = append(problems, errors.New("change is required"))
	}
	if len(a.Change) > amendment.MaxTextBytes {
		problems = append(problems, fmt.Errorf("change is %d bytes, which exceeds the %d byte bound", len(a.Change), amendment.MaxTextBytes))
	}
	switch {
	case a.ID == "" && a.FoldedInto == "":
		problems = append(problems, errors.New("a proposal is either raised, with an id, or dropped, with the id it was folded into"))
	case a.ID != "" && a.FoldedInto != "":
		problems = append(problems, errors.New("a raised proposal is not folded into another"))
	}
	if a.Likeness < 0 || a.Likeness > 1 {
		problems = append(problems, fmt.Errorf("likeness %v is outside 0 to 1", a.Likeness))
	}
	if a.FoldedInto == "" && a.Likeness != 0 {
		problems = append(problems, errors.New("likeness is recorded only for a dropped proposal"))
	}
	return errors.Join(problems...)
}

// Validate reports every contract violation in the carried refusal at once.
func (a AmendmentRefusal) Validate() error {
	var problems []error
	if err := domain.ValidateIdentifier("role", string(a.Role)); err != nil {
		problems = append(problems, err)
	}
	if strings.TrimSpace(a.Problem) == "" {
		problems = append(problems, errors.New("problem is required"))
	}
	if len(a.Problem) > MaxAmendmentRefusalBytes {
		problems = append(problems, fmt.Errorf("problem is %d bytes, which exceeds the %d byte bound", len(a.Problem), MaxAmendmentRefusalBytes))
	}
	return errors.Join(problems...)
}

// ContextTruncation is what an item's notes lost to the context budget when the
// run's context was assembled. It is recorded because the loss is otherwise
// visible only inside the text an agent was handed, and it is the kind of thing
// that arrives quietly: an item's notes grow with every run appended to them and
// nothing removes them, so the first item to outgrow the budget does so between
// one run and the next, without anybody deciding it. The context still says so
// in its own marker; this is how a reader of the record sees it without opening
// the context.
type ContextTruncation struct {
	// DroppedNotes is how many of the oldest notes the context left out.
	DroppedNotes int `json:"dropped_notes"`
	// DroppedBytes is how much of the notes that was.
	DroppedBytes int `json:"dropped_bytes"`
	// KeptBytes is how much of the notes the context still carried, recorded
	// beside the loss because the two are read together: what was dropped means
	// something different against an item still carrying most of its notes than
	// against one carrying almost none.
	KeptBytes int `json:"kept_bytes,omitempty"`
}

// Validate reports every contract violation in the recorded truncation at once.
func (c ContextTruncation) Validate() error {
	var problems []error
	if c.DroppedNotes < 1 {
		problems = append(problems, errors.New("a recorded truncation drops at least one note"))
	}
	if c.DroppedBytes < 1 {
		problems = append(problems, errors.New("a recorded truncation drops at least one byte"))
	}
	if c.KeptBytes < 0 {
		problems = append(problems, errors.New("kept_bytes cannot be negative"))
	}
	return errors.Join(problems...)
}

// StaleBlockClear is what became of the stale blocked status the claim cleared
// on its way to this run's item: whether the tracker read the status back as
// open, how many reads that took, and what the last read returned. It is
// recorded because the claim is the one place the harness has the tracker's
// answer in hand, and because the ending that matters most is the one nothing
// else records — a clear no read confirmed leaves the item for the next pull
// and the run dead at the claim, which until yoyodyne-ifd.428.3 read as a run
// that died for nothing anybody could see. On 2026-09-20 the claim on
// yoyodyne-ifd.415 recorded its clear as made and the claim that followed was
// refused on the same status.
type StaleBlockClear struct {
	// Outcome is which of the read-back's three endings this was.
	Outcome domain.StaleBlockClearOutcome `json:"outcome"`
	// Reads is how many times the status was read back, the read that confirmed
	// it included; on an unconfirmed clear, every read the bound allowed.
	Reads int `json:"reads"`
	// Status is what the last read returned.
	Status string `json:"status,omitempty"`
	// ClaimsRefused is how many claims the tracker refused on the status after a
	// read had returned open, each retried on a later read within the same bound.
	// On 2026-09-22 and 2026-09-23 two re-runs met exactly that and lost their
	// pull to it (yoyodyne-ifd.428.12).
	ClaimsRefused int `json:"claims_refused,omitempty"`
}

// Describe says which ending the clear had in the words a surface prints, so
// every surface that names it names it the same way.
func (c StaleBlockClear) Describe() string {
	switch c.Outcome {
	case domain.StaleBlockClearConfirmed:
		return "the tracker read the cleared status back as open on the first read, and the item was claimed"
	case domain.StaleBlockClearConfirmedLate:
		if c.ClaimsRefused > 0 {
			return fmt.Sprintf("the tracker read the cleared status back as open, refused the claim on the status %d time(s), and the item was claimed on read %d", c.ClaimsRefused, c.Reads)
		}
		return fmt.Sprintf("the tracker read the cleared status back as open on read %d, and the item was claimed", c.Reads)
	case domain.StaleBlockClearUnconfirmed:
		if c.ClaimsRefused > 0 {
			return fmt.Sprintf("no claim confirmed the clear: the tracker refused the claim on the status %d time(s) after a read returned open, the last of %d read(s) returned status %q, and the item was left for the next pull", c.ClaimsRefused, c.Reads, c.Status)
		}
		return fmt.Sprintf("no read confirmed the clear: %d read(s) returned status %q rather than open, and the item was left for the next pull", c.Reads, c.Status)
	}
	return fmt.Sprintf("the clear ended in a way the record does not name (%q)", c.Outcome)
}

// Validate reports every contract violation in the recorded clear at once.
func (c StaleBlockClear) Validate() error {
	var problems []error
	if !c.Outcome.Valid() {
		problems = append(problems, UnknownValueError{Field: "outcome", Value: string(c.Outcome)})
	}
	if c.Reads < 0 {
		problems = append(problems, errors.New("reads cannot be negative"))
	}
	if c.Outcome != domain.StaleBlockClearUnconfirmed && c.Reads < 1 {
		problems = append(problems, errors.New("a confirmed clear was read back at least once"))
	}
	if c.ClaimsRefused < 0 {
		problems = append(problems, errors.New("claims_refused cannot be negative"))
	}
	if c.ClaimsRefused > c.Reads {
		problems = append(problems, errors.New("claims_refused cannot exceed reads: a claim is made only after a read"))
	}
	return errors.Join(problems...)
}

// Finding is one durable reviewer finding. Findings are recorded rather than
// only counted because they are the developer's input for the next repair
// attempt: a run interrupted between attempts has to hand back exactly what the
// reviewer asked for, and a run that spends its attempts has to name what is
// still unresolved.
type Finding struct {
	Severity    string `json:"severity"`
	Disposition string `json:"disposition,omitempty"`
	Absent      string `json:"absent,omitempty"`
	Message     string `json:"message"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitempty"`
}

// Validate reports every contract violation in the finding at once.
func (f Finding) Validate() error {
	var problems []error
	if !slices.Contains(findingSeverities, f.Severity) {
		if f.Severity == "" {
			problems = append(problems, fmt.Errorf("severity %q must be %s", f.Severity, quotedAlternatives(findingSeverities)))
		} else {
			problems = append(problems, UnknownValueError{Field: "severity", Value: string(f.Severity)})
		}
	}
	if f.Disposition != "" && !slices.Contains(findingDispositions, f.Disposition) {
		problems = append(problems, UnknownValueError{Field: "disposition", Value: string(f.Disposition)})
	}
	if strings.TrimSpace(f.Message) == "" {
		problems = append(problems, errors.New("message is required"))
	}
	if f.Line < 0 {
		problems = append(problems, fmt.Errorf("line %d cannot be negative", f.Line))
	}
	if f.Line > 0 && strings.TrimSpace(f.File) == "" {
		problems = append(problems, errors.New("line requires a file"))
	}
	return errors.Join(problems...)
}

// PullRequest is the durable record of the pull request a run published its
// work through: which remote carries the branch, which commit was last pushed
// to it, and what the forge says about the request itself. It is recorded from
// the developer phase onward, so a run that stops anywhere after that still
// names the published work rather than leaving it to be rediscovered by hand.
type PullRequest struct {
	Remote     string `json:"remote"`
	Branch     string `json:"branch"`
	Number     int    `json:"number"`
	URL        string `json:"url"`
	HeadCommit string `json:"head_commit"`
	State      string `json:"state,omitempty"`
	Merged     bool   `json:"merged,omitempty"`
	// MergeMethod is the method the forge was asked to merge by, recorded on a
	// merge the forge refused as well as one it took, because a retry repeats
	// the request this names. It also decides what the remote history looks like: only one of the
	// methods puts the promoted commit itself on the remote target rather than a
	// rewritten copy of it. MergeCommit is where that merge left the remote
	// target branch, which is the forge's own merge commit and therefore a
	// commit the local target branch does not carry.
	MergeMethod string `json:"merge_method,omitempty"`
	MergeCommit string `json:"merge_commit,omitempty"`
	// ForgeMergeCommit is the commit the forge names as this request's merge,
	// as the sweep that asks the forge about a request somebody merged outside
	// the harness read it. It is the forge's word and nothing the harness
	// confirmed, so it never stands for MergeCommit: what reads it asks the
	// repository whether the target branch holds it. A squash or rebase merge
	// leaves the head the harness recorded off the target, and this is then the
	// only commit on the record the target carries.
	ForgeMergeCommit string `json:"forge_merge_commit,omitempty"`
	// MergeCommitAsked reports that the sweep recorded the forge's answer to a
	// merge, with or without a commit named, so a merge the forge named no
	// commit for is not asked about again on every later sweep.
	MergeCommitAsked bool `json:"merge_commit_asked,omitempty"`
	// MergeQueued reports a merge the forge accepted and the harness has not seen
	// the end of. Ordinarily that is a merge the forge has not performed: it
	// merges the request itself once the base branch's requirements are met,
	// which happens long after the run that asked for it has finished. It keeps
	// the run outstanding until somebody knows which way that went, and is
	// cleared when reconciliation observes the merge land or be dropped.
	//
	// A repeated merge request sets it on either answer, including a merge the
	// forge performed on the spot. Finishing a publication — confirming the remote
	// target, recording the merge commit, deleting the consumed branch, catching
	// the local target up — is the settle path's work and needs a worktree the
	// re-arm has not got, so what it records is that the forge took the request
	// and the harness has not confirmed the end of it. Reconciliation asks, finds
	// it landed, and finishes it.
	MergeQueued bool `json:"merge_queued,omitempty"`
	// QueuedAt is when the harness last saw the forge take this merge: the run
	// queuing it, a re-arm, or a sweep finding it queued. It is what the limit on
	// a queued merge's wait is measured from (triage.stuck_merge_age), because a
	// merge re-armed days after its run ended has waited only since the re-arm.
	// A record written before it existed is measured from the run's end.
	QueuedAt *time.Time `json:"queued_at,omitempty"`
	// MergeRearms is how many times the harness has repeated this publication's
	// merge request after the forge dropped the merge it had queued. It is the
	// durable once-per-publication counter the re-arm is bounded by, and it lives
	// on the publication rather than beside it because the publication is what it
	// bounds: the development manager's decision is counted on the work item, and
	// this is what says the decision has been carried out. Without it one recorded
	// decision would authorize every repeat anybody asked for.
	//
	// It is written before the repeated request is made, which is the direction
	// every triage counter fails in: a process that dies between the two has
	// recorded a re-arm it did not make rather than made one it did not record.
	MergeRearms int `json:"merge_rearms,omitempty"`
	// Superseded names the vehicle this publication's work landed by, when it
	// landed by another one: a later run's pull request, or the commit that run
	// integrated. A branch carries the run that published it, so an item run
	// again publishes a fresh branch and a fresh request rather than reusing this
	// one, and this request would otherwise sit open for work that is already on
	// the target branch. On a document run it can instead name the pull request
	// of a later run of the same document, which replaced this one before
	// either landed (orchestrator's documentsupersession.go).
	//
	// It is written when the harness retires the publication — the request
	// closed with a comment naming that vehicle, the branch it carried deleted —
	// and it is what stops a later sweep asking the forge about a request it has
	// already dealt with. Absent is every publication that merged, that is still
	// pending, or that stopped for a reason somebody has to decide about.
	Superseded string `json:"superseded,omitempty"`
	// BranchKept says why the branch of a request retired as superseded was
	// kept rather than deleted with it: somebody moved it after the harness
	// published it, to a tip the target does not contain, so it may carry work
	// nothing has landed. It is the development manager's to decide while it
	// stands, and the reconciling sweep clears it once the branch is gone or its
	// tip is on the target (orchestrator's supersession.go). Absent on every
	// other publication.
	BranchKept string `json:"branch_kept,omitempty"`
	// Checks is the forge's check state for the request's head as the
	// reconciling sweep last read it, written on every sweep that finds the merge
	// still queued. It is what says whether a queued merge is going to land at
	// all, and it is absent until a sweep has read it.
	Checks *PullRequestChecks `json:"checks,omitempty"`
	// QueueRerun is the one further run of GitHub's checks the harness asked for
	// after GitHub's own merge queue dropped this request because its checks on
	// the queue's merge commit failed only in tests the change does not touch
	// (orchestrator's forgererun.go). The merge was queued again, so GitHub
	// built a fresh merge commit and ran its checks once more. It names the
	// request's head, and a head is given one however often the harness
	// restarts.
	QueueRerun *ForgeChecksRerun `json:"queue_rerun,omitempty"`
	// HandedBack is the development manager's re-run of a publication nothing
	// ever asked the forge to merge having been carried out: the change was
	// handed back for a fresh run, so this request is no longer a publication
	// anybody is waiting on or has to decide. Absent on every other publication.
	HandedBack *PublicationHandBack `json:"handed_back,omitempty"`
	// TargetRed is a queued merge the reconciling sweep withdrew because its
	// checks failed on the target rather than on the change, and the items it
	// waits on. It is cleared when the merge is armed again.
	TargetRed *TargetRed `json:"target_red,omitempty"`
	// PushedAt is when the harness last pushed this request's head. Reading
	// feedback starts from it only on a record an earlier build wrote
	// (PullRequestFeedback.ReadsFrom), and the developer answering feedback is
	// told it. A record written before it existed is measured from the run's end.
	PushedAt *time.Time `json:"pushed_at,omitempty"`
	// Feedback is what the checks of the forge have read of the reviews and
	// comments on this request (forgefeedback.go). Absent until one has read it.
	Feedback *PullRequestFeedback `json:"feedback,omitempty"`
	// Wrote is the forge's identifier for each comment and review the harness
	// wrote on this request, in the form feedback is identified by
	// (FeedbackID), kept as the forge answered each write. Reading feedback
	// ignores what is listed here as well as what carries the factory's mark,
	// so a comment of the harness's whose mark a person edited out is still
	// never read back as that person's (PullRequest.RecordWrite). It is held
	// behind a pointer, as Feedback is, so a publication record stays a value
	// that can be compared whole.
	Wrote *ForgeWrites `json:"wrote,omitempty"`
}

// PublicationHandBack records a publication handed back for a fresh run: when,
// the docket entry the re-run was carried out against, and the reason the
// fresh run records as why it exists.
type PublicationHandBack struct {
	At        time.Time `json:"at"`
	DocketKey string    `json:"docket_key,omitempty"`
	Reason    string    `json:"reason,omitempty"`
}

// Closed reports a request the forge closed without merging it.
func (p PullRequest) Closed() bool {
	return !p.Merged && strings.EqualFold(strings.TrimSpace(p.State), "closed")
}

// MergeDrop is the moment a promoted change stopped being something the forge
// was going to merge: the merge was refused while the run watched — the remote
// target moved under it is the ordinary way — or the forge gave up on one it had
// already queued.
//
// It is recorded rather than derived because a state that only exists at read
// time cannot be said. That the publication is outstanding was always readable
// from the record, by a status surface or a reconcile sweep somebody ran; what
// nothing held was the moment it became true, so nothing could announce it and
// four such merges once waited hours with the channel silent. This is that
// moment, written where it happens and never revised afterwards.
type MergeDrop struct {
	At time.Time `json:"at"`
	// Reason is why the merge is not going to happen, in the words of whoever
	// found out. It is the same sentence the publication failure carries, kept
	// beside the moment so a reader of the drop alone is not sent to another
	// field to find out what it was.
	Reason string `json:"reason"`
	// QueuedChecks is how the forge's checks ended on the merge its merge queue
	// built of the request, where the forge removed the request from its queue.
	// It is what names a check that failed there while the request's own head
	// passed, and it is absent for a drop the queue had no part in.
	QueuedChecks *QueuedMergeChecks `json:"queued_checks,omitempty"`
	// Unsettled marks a drop written onto the run before the work item and the
	// triage docket were told of it. The sweep that finds a drop writes it here
	// first, so a tracker that does not answer leaves the unfinished merge on
	// file rather than leaving the run recorded as still queued; the next sweep
	// finishes the settlement from this record (State.Outstanding), and the
	// settlement clears it.
	Unsettled bool `json:"unsettled,omitempty"`
}

// Validate rejects a drop that cannot describe a real one.
func (d MergeDrop) Validate() error {
	var problems []error
	if d.At.IsZero() {
		problems = append(problems, errors.New("merge_drop at is required"))
	}
	if strings.TrimSpace(d.Reason) == "" {
		problems = append(problems, errors.New("merge_drop reason is required: a drop nobody can say the cause of is not worth recording"))
	}
	if d.QueuedChecks != nil {
		if err := d.QueuedChecks.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("merge_drop: %w", err))
		}
	}
	return errors.Join(problems...)
}

// MergeCauseUncertain is the cause a merge disagreement is listed under: the
// change may have merged and nothing confirmed it, so the only step that may act
// on it is finishing the merge, which reads the target branch again first. The
// value is the docket's, declared once there, because it is what a docket entry
// carries.
const MergeCauseUncertain = triage.MergeDisagreementCause

// MergeDisagreement is a read of the target branch that did not find the run's
// change on it while the run's record or the forge said it had merged. It is
// written by whoever made the read — the run as it confirmed its own merge, or a
// reconcile sweep — and kept from the first read on: a later read that agrees is
// what finishing the merge records, and it does not erase that the two
// disagreed.
type MergeDisagreement struct {
	FoundAt      time.Time `json:"found_at"`
	TargetBranch string    `json:"target_branch"`
	// Commit is the run's commit that was looked for, and MergeCommit the pull
	// request's merge commit the forge named, where it named one. Neither was
	// on the target branch when it was read.
	Commit      string `json:"commit"`
	MergeCommit string `json:"merge_commit,omitempty"`
	// TargetTip is the commit the target branch was at when it was read, empty
	// where the branch was not there at all.
	TargetTip string `json:"target_tip,omitempty"`
	// PullRequest and ForgeState are the request and what the forge said of it
	// when the read was made.
	PullRequest int    `json:"pull_request,omitempty"`
	ForgeState  string `json:"forge_state,omitempty"`
	// Cause is always MergeCauseUncertain.
	Cause string `json:"cause"`
	// Detail says what was read, in the words of whoever read it.
	Detail string `json:"detail"`
}

// Validate rejects a disagreement that cannot describe a real read.
func (d MergeDisagreement) Validate() error {
	var problems []error
	if d.FoundAt.IsZero() {
		problems = append(problems, errors.New("merge_disagreement found_at is required"))
	}
	if !validLocalBranch(d.TargetBranch) {
		problems = append(problems, fmt.Errorf("merge_disagreement target_branch %q is invalid", d.TargetBranch))
	}
	if !commitPattern.MatchString(d.Commit) {
		problems = append(problems, fmt.Errorf("merge_disagreement commit %q is invalid", d.Commit))
	}
	if d.MergeCommit != "" && !commitPattern.MatchString(d.MergeCommit) {
		problems = append(problems, fmt.Errorf("merge_disagreement merge_commit %q is invalid", d.MergeCommit))
	}
	if d.TargetTip != "" && !commitPattern.MatchString(d.TargetTip) {
		problems = append(problems, fmt.Errorf("merge_disagreement target_tip %q is invalid", d.TargetTip))
	}
	if d.Cause != MergeCauseUncertain {
		problems = append(problems, fmt.Errorf("merge_disagreement cause %q must be %q", d.Cause, MergeCauseUncertain))
	}
	if strings.TrimSpace(d.Detail) == "" {
		problems = append(problems, errors.New("merge_disagreement detail is required: a read nobody can say the result of is not worth recording"))
	}
	return errors.Join(problems...)
}

// RecordedAsMerged reports a run whose record says its change has landed and
// nothing is left to wait for: it ended succeeded with its promotion recorded,
// nothing retired it, and the forge holds no merge of it still queued. It is a
// reading of the record alone; whether the target branch agrees is what the
// merge disagreement sweep reads.
//
// A landing through the pull request whose merge the forge dropped is not one:
// it moved no branch, and the change is on its pull request and on no target
// branch (MergeDropped). Nor is a run whose work another run's change carried
// instead (MergeReplacement).
func (s State) RecordedAsMerged() bool {
	if s.Integration != nil && s.Integration.ThroughPullRequest && s.MergeDropped() {
		return false
	}
	return s.Retirement == nil && s.MergeReplacement == nil && s.Status == StatusSucceeded && s.Integration != nil &&
		(s.PullRequest == nil || !s.PullRequest.MergeQueued)
}

// MergeDropped reports a promoted change whose merge the forge dropped and that
// nothing has taken up since: the drop is on the record, and the pull request is
// neither merged, nor queued again, nor handed back for a fresh run, nor retired
// as superseded. The unfinished merge is the pull request on the record, merged
// by its recorded method into the integration's target branch, and a merge
// retry repeats exactly that.
//
// It is the one reading the development manager's docket, the merge retry
// (Rearmer), finishing the merge (RecoveryFinishable) and the merge disagreement
// sweep take of such a run, so none of them can read it as landed while another
// reads it as unfinished.
func (s State) MergeDropped() bool {
	if s.Retirement != nil || s.Integration == nil || s.MergeDrop == nil || s.PullRequest == nil {
		return false
	}
	published := s.PullRequest
	return !published.Merged && !published.MergeQueued && published.HandedBack == nil &&
		strings.TrimSpace(published.Superseded) == ""
}

// MergeDropUnsettled reports a dropped merge written onto the run whose
// settlement onto the work item and the docket has still to be made.
func (s State) MergeDropUnsettled() bool {
	return s.MergeDropped() && s.MergeDrop.Unsettled
}

// Validate rejects a published record that cannot describe a real pull request.
func (p PullRequest) Validate() error {
	var problems []error
	if strings.TrimSpace(p.Remote) == "" {
		problems = append(problems, errors.New("pull_request remote is required"))
	}
	if !validLocalBranch(p.Branch) {
		problems = append(problems, errors.New("pull_request branch must be a local branch name"))
	}
	if p.Number <= 0 {
		problems = append(problems, errors.New("pull_request number must be positive"))
	}
	if strings.TrimSpace(p.URL) == "" {
		problems = append(problems, errors.New("pull_request url is required"))
	}
	if !commitPattern.MatchString(p.HeadCommit) {
		problems = append(problems, errors.New("pull_request head_commit is invalid"))
	}
	if p.MergeRearms < 0 {
		problems = append(problems, errors.New("pull_request merge_rearms cannot be negative"))
	}
	if p.ForgeMergeCommit != "" && !commitPattern.MatchString(p.ForgeMergeCommit) {
		problems = append(problems, fmt.Errorf("pull_request forge_merge_commit %q is invalid", p.ForgeMergeCommit))
	}
	if (p.ForgeMergeCommit != "" || p.MergeCommitAsked) && !p.Merged {
		problems = append(problems, errors.New("pull_request forge_merge_commit and merge_commit_asked require a merged request"))
	}
	// A re-arm repeats the request the run's own merge asked for, so a
	// publication that records one and no method could not have been re-armed by
	// the only thing that re-arms one: the method is what says which request was
	// repeated.
	if p.MergeRearms > 0 && strings.TrimSpace(p.MergeMethod) == "" {
		problems = append(problems, errors.New("pull_request merge_rearms requires the merge method the repeated request was made by"))
	}
	// The two are contradictory claims about one request: a merge is this
	// publication's work reaching the remote, and a supersession is another
	// vehicle's work reaching it instead.
	if p.Merged && strings.TrimSpace(p.Superseded) != "" {
		problems = append(problems, errors.New("a merged pull request was not superseded; what landed is its own work"))
	}
	if p.Checks != nil {
		if err := p.Checks.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("pull_request %w", err))
		}
	}
	if p.QueueRerun != nil {
		if err := p.QueueRerun.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("pull_request queue_rerun: %w", err))
		}
	}
	if p.TargetRed != nil {
		if err := p.TargetRed.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("pull_request %w", err))
		}
	}
	return errors.Join(problems...)
}

// MaxChangeRecordBytes bounds each half of the recorded account of what a run
// changed. A run that touched two hundred files must not be able to fill the
// state file with its own listing, and what the bound cuts is the tail of a
// summary rather than any part of the run's evidence: the change itself is in
// the commit.
const MaxChangeRecordBytes = 8 << 10

// Changes is what a run's worktree held when the harness last summarized it:
// the files it had touched and how much of each. It is recorded because it is
// the only account of what a run changed that outlives the worktree — cleanup
// removes the tree and the branch, and a diff nobody can take any more is a
// diff nobody can be shown.
type Changes struct {
	// Files is the name-status listing, and DiffStat is Git's own summary of how
	// much each file changed. Both are Git's words, kept as they were produced.
	Files    string `json:"files,omitempty"`
	DiffStat string `json:"diff_stat,omitempty"`
}

// RecordChanges makes a bounded record of a summarized change, or nothing at
// all when the summary is empty. A summary too long to keep is cut rather than
// refused: losing a run's state file over a verbose listing would cost far more
// than the tail of one.
func RecordChanges(files, diffStat string) *Changes {
	files = boundChangeRecord(files)
	diffStat = boundChangeRecord(diffStat)
	if files == "" && diffStat == "" {
		return nil
	}
	return &Changes{Files: files, DiffStat: diffStat}
}

// Validate rejects a recorded change that could not have been produced within
// the bounds the harness records under.
func (c Changes) Validate() error {
	var problems []error
	if len(c.Files) > MaxChangeRecordBytes {
		problems = append(problems, fmt.Errorf("changes files is %d bytes, which exceeds the %d byte bound", len(c.Files), MaxChangeRecordBytes))
	}
	if len(c.DiffStat) > MaxChangeRecordBytes {
		problems = append(problems, fmt.Errorf("changes diff_stat is %d bytes, which exceeds the %d byte bound", len(c.DiffStat), MaxChangeRecordBytes))
	}
	return errors.Join(problems...)
}

// boundChangeRecord cuts one half of a change record to its bound and says that
// it was cut, so nobody reads a clamped listing as a complete one.
func boundChangeRecord(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	trimmed := strings.TrimRight(text, "\n")
	if len(trimmed) <= MaxChangeRecordBytes {
		return trimmed
	}
	cut := MaxChangeRecordBytes - len(changeRecordCutNote)
	for cut > 0 && !utf8.RuneStart(trimmed[cut]) {
		cut--
	}
	return strings.TrimRight(trimmed[:cut], "\n") + changeRecordCutNote
}

const changeRecordCutNote = "\n[cut; the rest of this summary was not recorded]"

// MaxBlockerBytes bounds the durable blocker a run carries. It is the docket's
// own bound, shared rather than restated: a docket entry has to carry the
// blocker in the words it was recorded in, and two bounds that could drift
// would be a blocker the harness recorded and the docket then refused.
const MaxBlockerBytes = triage.MaxBlockerBytes

// RecordBlocker makes a bounded record of a blocker the harness recorded on a
// work item. A blocker too long to keep is cut rather than refused, exactly as
// a verbose change summary is: losing a run's state file over a reviewer that
// wrote at length would cost far more than the tail of one blocker, and the
// tracker holds the whole of it either way.
func RecordBlocker(notes string) string {
	return boundRecordedText(notes, MaxBlockerBytes, blockerCutNote)
}

const blockerCutNote = "\n[cut; the work item carries the whole of this blocker]"

// RecordFailure makes a bounded record of the reason a run ended. It is how
// State.Failure is written, because what ends a run is often an error with a
// provider's whole output folded into it, and the record is held to the same
// bound as every other recorded reason: a reason cut here still says why the run
// stopped, while one the store refuses is a terminal record that never lands.
//
// It is applied again by whoever carries the reason somewhere with a bound of its
// own — the docket entry a stoppage produces is the case that found this — and
// that second cut is a no-op over an already-bounded reason rather than a bound
// the record is trusted to have honoured.
func RecordFailure(failure string) string {
	return boundRecordedText(failure, MaxBlockerBytes, failureCutNote)
}

// The note promises nothing about where the rest went, unlike the blocker's,
// because there is nowhere it reliably is: the record is the run's own account of
// why it stopped and this is now the first cut rather than a second one, so a
// note sending a reader to the record would send them to the copy they are
// already reading.
const failureCutNote = "\n[cut; the rest of this failure was not recorded]"

// RecordEscalationReason makes a bounded record of what a role said when it
// raised the item as unmeetable, for the docket entry that carries it to the
// development manager. The reason is the whole of what she decides from and it is
// cut rather than refused for the reason a blocker is: an entry refused for its
// length reaches nobody, which is worse than one whose tail is somewhere else.
//
// Where the whole of it is depends on who raised it — the developer's claim is in
// the run's landing reason and the reviewer's is in its review summary — so the
// note names the run rather than one of the two.
func RecordEscalationReason(reason string) string {
	return boundRecordedText(reason, MaxBlockerBytes, escalationCutNote)
}

const escalationCutNote = "\n[cut; the run's own record carries the whole of this reason]"

// MaxReviewSummaryBytes bounds the reviewer's summary a run carries. It is the
// docket's own bound on a summary, shared rather than restated for the reason
// the blocker's is: a docket entry carries the summary in the reviewer's words,
// and two bounds that could drift would be a summary the harness recorded and
// the docket then refused.
const MaxReviewSummaryBytes = triage.MaxMessageBytes

// RecordReviewSummary makes a bounded record of what the reviewer said about the
// change. It is how State.ReviewSummary is written, because a reviewer writes at
// whatever length it likes and the summary is carried onward by readers that
// cannot take an unbounded one — the docket entry a stoppage produces is bounded
// to 4 KiB, and an entry refused for its length is a stopped run the development
// manager never hears about.
func RecordReviewSummary(summary string) string {
	return boundRecordedText(summary, MaxReviewSummaryBytes, reviewSummaryCutNote)
}

// The note promises nothing about where the rest went, as the failure's does not:
// this is the first cut rather than a second one, so the record a reader would be
// sent to is the copy they are already reading.
const reviewSummaryCutNote = "\n[cut; the rest of this summary was not recorded]"

// DeveloperSummary is the developer's account of one completed invocation,
// bound to the attempt and the content it left. It is a claim, never gate
// evidence. It remains the latest account until a completed invocation replaces
// it; review states when its binding differs from the candidate.
type DeveloperSummary struct {
	Text    string `json:"text"`
	Content string `json:"content"`
	Attempt int    `json:"attempt"`
	// WholeBytes is how large the developer's summary was when the harness cut
	// it to MaxDeveloperSummaryBytes, and zero for a summary kept whole or one
	// cut before the size was recorded.
	WholeBytes int `json:"whole_bytes,omitempty"`
}

func (s DeveloperSummary) Validate() error {
	var problems []error
	if strings.TrimSpace(s.Text) == "" {
		problems = append(problems, errors.New("text is required"))
	}
	if len(s.Text) > MaxDeveloperSummaryBytes {
		problems = append(problems, fmt.Errorf("text exceeds the %d byte bound", MaxDeveloperSummaryBytes))
	}
	if strings.TrimSpace(s.Content) == "" {
		problems = append(problems, errors.New("content is required"))
	}
	if s.Attempt < 0 {
		problems = append(problems, errors.New("attempt cannot be negative"))
	}
	if s.WholeBytes < 0 {
		problems = append(problems, errors.New("whole_bytes cannot be negative"))
	}
	return errors.Join(problems...)
}

// MaxDeveloperSummaryBytes bounds the developer's final summary the run record
// keeps, and so what the reviewer is shown of it. It is its own bound rather
// than MaxRecordedTextBytes because the summary is where a developer answers the
// item's done-conditions, and at 4 KiB ordinary summaries were cut before
// reaching them, so a reviewer sent a sound change back for answers the harness
// had dropped. Nine of these (the latest and MaxEarlierDeveloperSummaries
// earlier ones) stay well within the run record's own bound. The developer's
// contract states this bound, and a test holds the two together.
const MaxDeveloperSummaryBytes = 16 << 10

// developerSummaryCutNote ends a summary the harness cut, saying the cut is the
// harness's: a reviewer reading it must not take the missing tail as something
// the developer left out.
const developerSummaryCutNote = "\n[cut here by the harness when it recorded this summary; the rest was not recorded]"

// RecordDeveloperSummary makes the record of one developer's final summary,
// bound to the content and attempt it describes. A summary over
// MaxDeveloperSummaryBytes is cut on a rune boundary, ends on a note saying the
// harness cut it, and carries how large it was whole, so a partial account is
// never shown to the reviewer as the whole of one.
func RecordDeveloperSummary(text, content string, attempt int) DeveloperSummary {
	summary := DeveloperSummary{
		Text:    boundRecordedText(text, MaxDeveloperSummaryBytes, developerSummaryCutNote),
		Content: content,
		Attempt: attempt,
	}
	if whole := len(strings.TrimRight(text, "\n")); whole > MaxDeveloperSummaryBytes {
		summary.WholeBytes = whole
	}
	return summary
}

// CutByHarness reports whether the harness cut this summary when recording it,
// whether under today's bound or the 4 KiB one summaries were once recorded
// under, which ended on the review summary's note and recorded no size.
func (s DeveloperSummary) CutByHarness() bool {
	return s.WholeBytes > 0 ||
		strings.HasSuffix(s.Text, developerSummaryCutNote) ||
		strings.HasSuffix(s.Text, reviewSummaryCutNote)
}

// CutStatement says, for whoever is shown this summary, that the harness cut it
// and how large it was whole, or nothing for a summary kept whole.
func (s DeveloperSummary) CutStatement() string {
	if !s.CutByHarness() {
		return ""
	}
	if s.WholeBytes > 0 {
		return fmt.Sprintf("The harness cut this summary when it recorded it: the developer's summary was %d bytes and the record keeps at most %d, so the text after the cut was never recorded. The cut is the harness's, not the developer's.", s.WholeBytes, MaxDeveloperSummaryBytes)
	}
	return "The harness cut this summary when it recorded it, under the smaller bound summaries were once kept to, and how large it was whole was not recorded. The cut is the harness's, not the developer's."
}

// MaxEarlierDeveloperSummaries bounds how many earlier attempts' accounts a run
// carries. Each is held to MaxDeveloperSummaryBytes, so the record stays bounded
// however many repair rounds a run is granted; the review's own input bound
// still applies to what is shown.
const MaxEarlierDeveloperSummaries = 8

// SaveDeveloperSummary makes summary the run's latest account. An account from
// another attempt is kept among the earlier ones rather than overwritten, so
// review can show each attempt's account; a second account from the same
// attempt — a re-asked reply, or a run picked up again — replaces the first,
// because only an attempt's last account is the one it ended on.
func (s *State) SaveDeveloperSummary(summary DeveloperSummary) {
	if previous := s.DeveloperSummary; previous != nil && previous.Attempt != summary.Attempt {
		s.EarlierDeveloperSummaries = append(s.EarlierDeveloperSummaries, *previous)
		if excess := len(s.EarlierDeveloperSummaries) - MaxEarlierDeveloperSummaries; excess > 0 {
			s.EarlierDeveloperSummaries = append([]DeveloperSummary(nil), s.EarlierDeveloperSummaries[excess:]...)
			s.EarlierDeveloperSummariesDropped += excess
		}
	}
	s.DeveloperSummary = &summary
}

// MaxChannelProblemBytes bounds the record of what a run's two side channels —
// the reports its agents filed and the amendments they proposed — could not
// read or could not keep. One lost entry is folded to a line by the caller
// before it gets here, and a run accumulates one line per lost entry, so this
// is a bound on a run whose every reply is an unreadable block rather than on
// anything that ordinarily happens.
const MaxChannelProblemBytes = 4 << 10

// RecordChannelProblem makes a bounded record of what a run's report or
// amendment channel could not keep. It is how State.ReportProblem and
// State.AmendmentProblem are written, and it exists because those two were for a
// long time written only to the outcome `yoyo run` prints: a proposal that was
// refused, or that was made on a run whose process died before it reported,
// read afterwards exactly as one that was never made. Three attempts on one run
// proposed a change and the store held none of them, and nothing could say
// afterwards whether they were refused or lost.
func RecordChannelProblem(problem string) string {
	return boundRecordedText(problem, MaxChannelProblemBytes, channelProblemCutNote)
}

const channelProblemCutNote = "\n[cut; the rest of what this channel could not keep was not recorded]"

// boundRecordedText cuts one recorded reason to its bound and says that it was
// cut, so nobody reads a clamped account as a complete one. The cut lands on a
// rune boundary, because a record ending mid-character is one a later reader
// cannot decode at all.
func boundRecordedText(text string, limit int, cutNote string) string {
	trimmed := strings.TrimRight(text, "\n")
	if strings.TrimSpace(trimmed) == "" {
		return ""
	}
	if len(trimmed) <= limit {
		return trimmed
	}
	cut := limit - len(cutNote)
	for cut > 0 && !utf8.RuneStart(trimmed[cut]) {
		cut--
	}
	return strings.TrimRight(trimmed[:cut], "\n") + cutNote
}

// MaxRecordedTextBytes bounds every free-text field on the run record that has
// no bound of its own. It is the docket's bound on a message, shared for the
// reason the review summary's is: these are the fields a docket entry, a
// notification, or a status line carries onward, and a bound that could drift
// from theirs is a reason recorded here and refused there.
const MaxRecordedTextBytes = triage.MaxMessageBytes

// truncatedNote is the marker a field cut to its bound ends on, where no older
// note of its own was already established. It is the shape yoyodyne-ifd.258 gave
// a process's cut output — the bound it was cut at, and where the rest is — and
// it says the rest was not recorded because for these fields the record is the
// only copy.
func truncatedNote(limit int) string {
	return fmt.Sprintf("\n[truncated at %d bytes; the rest was not recorded]", limit)
}

// selectionCutNote is the marker a selection's reason has always been cut with
// by Selection.Stamped, used again here so a reason cut on its way into the store
// reads the same as one cut where it was stamped.
const selectionCutNote = " …truncated to the recorded bound"

// recordedText is one free-text field of the run record and the bound it is
// held to.
type recordedText struct {
	// key is the field's place in the record, with [] standing for any element
	// of a list, and path is the same place with the element's index.
	key   string
	path  string
	text  *string
	limit int
	// cutNote is what a cut copy of the field ends on, saying it was cut.
	cutNote string
	// stated reports a bound the nested record's own Validate already states,
	// so State.Validate does not say it a second time.
	stated bool
}

// recordedTexts is every free-text field in the run record, nested ones
// included, each with its bound. It is the one list the bound is applied from —
// by the store on every write and every read, and by Validate — so a field is
// bounded by being named here rather than by every writer of it remembering to
// be.
//
// That is the lesson of three work items bounding three fields one at a time:
// each moved the unbounded case onto the next field nobody had listed.
// TestEveryStringInTheRunRecordIsBoundedOrStructured walks the whole of State,
// through every nested record and list, and fails on any string that is neither
// here nor in its short list of identifiers and enumerations, and on any kind
// of field it cannot see strings inside. A field added later, at any depth, is
// bounded or classified on purpose and never unbounded by omission.
//
// Nested records mostly carry their bounds already, in their own Validate. Those
// are named here at the same bound, so a field over it is cut on its way into
// the store rather than costing the whole record.
// failingTestTexts names the free text of a check failure's failing tests,
// which the reading in internal/checks keeps well inside the bound.
func failingTestTexts(add func(key, path string, text *string, limit int), key, path string, tests *checks.FailingTests) {
	if tests == nil {
		return
	}
	add(key+".unread", path+".unread", &tests.Unread, MaxRecordedTextBytes)
	for index := range tests.Tests {
		test := &tests.Tests[index]
		at := fmt.Sprintf("%s.tests[%d]", path, index)
		add(key+".tests[].name", at+".name", &test.Name, MaxRecordedTextBytes)
		add(key+".tests[].file", at+".file", &test.File, MaxRecordedTextBytes)
	}
}

// touchedTestTexts names the free text of a check failure's judgment of its
// failing tests, which checks.JudgeTouched keeps well inside the bound.
func touchedTestTexts(add func(key, path string, text *string, limit int), key, path string, judgment *checks.TouchedTests) {
	if judgment == nil {
		return
	}
	add(key+".reason", path+".reason", &judgment.Reason, MaxRecordedTextBytes)
	for index := range judgment.Tests {
		test := &judgment.Tests[index]
		at := fmt.Sprintf("%s.tests[%d]", path, index)
		add(key+".tests[].name", at+".name", &test.Name, MaxRecordedTextBytes)
		add(key+".tests[].file", at+".file", &test.File, MaxRecordedTextBytes)
		add(key+".tests[].why", at+".why", &test.Why, MaxRecordedTextBytes)
	}
}

func (s *State) recordedTexts() []recordedText {
	var texts []recordedText
	add := func(key, path string, text *string, limit int, cutNote string, stated bool) {
		texts = append(texts, recordedText{key: key, path: path, text: text, limit: limit, cutNote: cutNote, stated: stated})
	}
	own := func(key string, text *string, limit int, cutNote string) {
		add(key, key, text, limit, cutNote, false)
	}
	// nested names a field of a record inside this one, whose own Validate
	// states its bound unless unstated says otherwise.
	nested := func(key, path string, text *string, limit int) {
		add(key, path, text, limit, truncatedNote(limit), true)
	}
	unstated := func(key, path string, text *string, limit int) {
		add(key, path, text, limit, truncatedNote(limit), false)
	}
	at := func(prefix string, index int, field string) string {
		return fmt.Sprintf("%s[%d].%s", prefix, index, field)
	}

	if s.RedeployStop != nil {
		nested("redeploy_stop.cut_off", "redeploy_stop.cut_off", &s.RedeployStop.CutOff, MaxRedeployCutOffBytes)
		nested("redeploy_stop.process_stop", "redeploy_stop.process_stop", &s.RedeployStop.ProcessStop, maxProcessStopBytes)
	}
	if s.Readopted != nil {
		nested("readopted.cut_off", "readopted.cut_off", &s.Readopted.CutOff, MaxRedeployCutOffBytes)
		nested("readopted.process_stop", "readopted.process_stop", &s.Readopted.ProcessStop, maxProcessStopBytes)
	}
	if s.LandedBeforeRestart != nil {
		nested("landed_before_restart.cut_off", "landed_before_restart.cut_off", &s.LandedBeforeRestart.CutOff, MaxRedeployCutOffBytes)
		nested("landed_before_restart.process_stop", "landed_before_restart.process_stop", &s.LandedBeforeRestart.ProcessStop, maxProcessStopBytes)
	}
	if s.PathRefusal != nil {
		for index := range s.PathRefusal.Intake {
			nested("path_refusal.intake[]", fmt.Sprintf("path_refusal.intake[%d]", index), &s.PathRefusal.Intake[index], MaxIntakeSettingBytes)
		}
	}
	if s.Subagents != nil {
		unstated("subagents.unavailable", "subagents.unavailable", &s.Subagents.Unavailable, MaxRecordedTextBytes)
		if s.Subagents.Limit != nil {
			unstated("subagents.limit.kind", "subagents.limit.kind", &s.Subagents.Limit.Kind, MaxRecordedTextBytes)
		}
		if s.Subagents.Instruction != nil {
			unstated("subagents.instruction.file", "subagents.instruction.file", &s.Subagents.Instruction.File, MaxRecordedTextBytes)
		}
	}
	for index := range s.LiftConflicts {
		unstated("lift_conflicts[]", fmt.Sprintf("lift_conflicts[%d]", index), &s.LiftConflicts[index], maxLiftConflictPathBytes)
	}
	if s.SlotRelease != nil {
		unstated("slot_release.says", "slot_release.says", &s.SlotRelease.Says, MaxRecordedTextBytes)
		for index := range s.SlotRelease.EndedAttempts {
			unstated("slot_release.ended_attempts[]", fmt.Sprintf("slot_release.ended_attempts[%d]", index), &s.SlotRelease.EndedAttempts[index], MaxRecordedTextBytes)
		}
		for index := range s.SlotRelease.OpenAttempts {
			unstated("slot_release.open_attempts[]", fmt.Sprintf("slot_release.open_attempts[%d]", index), &s.SlotRelease.OpenAttempts[index], MaxRecordedTextBytes)
		}
	}
	if s.HomeMigration != nil {
		unstated("home_migration.by", "home_migration.by", &s.HomeMigration.By, MaxHomeMigrationByBytes)
	}
	if s.HomeMigrationUndone != nil {
		unstated("home_migration_undone.by", "home_migration_undone.by", &s.HomeMigrationUndone.By, MaxHomeMigrationByBytes)
	}
	if s.StartingTarget != nil {
		unstated("starting_target.remote", "starting_target.remote", &s.StartingTarget.Remote, MaxRecordedTextBytes)
		unstated("starting_target.held", "starting_target.held", &s.StartingTarget.Held, MaxRecordedTextBytes)
		unstated("starting_target.failure", "starting_target.failure", &s.StartingTarget.Failure, MaxRecordedTextBytes)
	}
	for index := range s.Install {
		unstated("install[].name", at("install", index, "name"), &s.Install[index].Name, MaxRecordedTextBytes)
		nested("install[].output", at("install", index, "output"), &s.Install[index].Output, MaxInstallOutputBytes)
	}
	if s.LateStop != nil {
		unstated("late_stop.requested_by", "late_stop.requested_by", &s.LateStop.RequestedBy, MaxStopRequestedByBytes)
		unstated("late_stop.reason", "late_stop.reason", &s.LateStop.Reason, MaxStopReasonBytes)
	}
	if s.DecidedStop != nil {
		unstated("decided_stop.by", "decided_stop.by", &s.DecidedStop.By, MaxStopRequestedByBytes)
		unstated("decided_stop.reason", "decided_stop.reason", &s.DecidedStop.Reason, MaxStopReasonBytes)
	}
	if s.InstallWait != nil {
		unstated("install_wait.name", "install_wait.name", &s.InstallWait.Name, MaxRecordedTextBytes)
	}
	for index := range s.Environments {
		unstated("environments[].name", at("environments", index, "name"), &s.Environments[index].Name, MaxRecordedTextBytes)
		unstated("environments[].how_to_install", at("environments", index, "how_to_install"), &s.Environments[index].HowToInstall, MaxRecordedTextBytes)
		unstated("environments[].refusal", at("environments", index, "refusal"), &s.Environments[index].Refusal, MaxRecordedTextBytes)
		unstated("environments[].command", at("environments", index, "command"), &s.Environments[index].Command, MaxRecordedTextBytes)
		nested("environments[].output", at("environments", index, "output"), &s.Environments[index].Output, MaxInstallOutputBytes)
	}
	for index := range s.EnvironmentTests {
		unstated("environment_tests[].name", at("environment_tests", index, "name"), &s.EnvironmentTests[index].Name, MaxRecordedTextBytes)
		unstated("environment_tests[].how_to_install", at("environment_tests", index, "how_to_install"), &s.EnvironmentTests[index].HowToInstall, MaxRecordedTextBytes)
		unstated("environment_tests[].refusal", at("environment_tests", index, "refusal"), &s.EnvironmentTests[index].Refusal, MaxRecordedTextBytes)
		unstated("environment_tests[].command", at("environment_tests", index, "command"), &s.EnvironmentTests[index].Command, MaxRecordedTextBytes)
		nested("environment_tests[].output", at("environment_tests", index, "output"), &s.EnvironmentTests[index].Output, MaxInstallOutputBytes)
	}
	if s.DocumentRetry != nil {
		unstated("document_retry.waited_for", "document_retry.waited_for", &s.DocumentRetry.WaitedFor, MaxRecordedTextBytes)
	}
	if s.DocumentDecision != nil {
		unstated("document_decision.reason", "document_decision.reason", &s.DocumentDecision.Reason, MaxRecordedTextBytes)
		unstated("document_decision.decided_by", "document_decision.decided_by", &s.DocumentDecision.DecidedBy, MaxRecordedTextBytes)
		unstated("document_decision.problem", "document_decision.problem", &s.DocumentDecision.Problem, MaxRecordedTextBytes)
	}
	if s.Document != nil {
		d := s.Document
		if d.Retried != nil {
			unstated("document.retried.reason", "document.retried.reason", &d.Retried.Reason, MaxRecordedTextBytes)
			unstated("document.retried.decided_by", "document.retried.decided_by", &d.Retried.DecidedBy, MaxRecordedTextBytes)
		}
		if d.Released != nil {
			unstated("document.released.reason", "document.released.reason", &d.Released.Reason, MaxHandedBackReasonBytes)
			unstated("document.released.decided_by", "document.released.decided_by", &d.Released.DecidedBy, MaxRecordedTextBytes)
		}
		nested("document.candidate.content", "document.candidate.content", &d.Candidate.Content, artifact.MaxFileBytes)
		nested("document.candidate.artifact.title", "document.candidate.artifact.title", &d.Candidate.Artifact.Title, artifact.MaxTitleBytes)
		// What an outcome names, and what an account of impact says, is a role's
		// own words, held to the bound on a revision's reason.
		said := func(key, place string, revision *artifact.Revision) {
			for i := range revision.Outcomes {
				nested(key+".outcomes[].names", at(place+".outcomes", i, "names"), &revision.Outcomes[i].Names, artifact.MaxReasonBytes)
			}
			revision.Impact.EachText(func(textKey, textPlace string, text *string) {
				nested(key+".impact."+textKey, place+".impact."+textPlace, text, artifact.MaxReasonBytes)
			})
		}
		for i := range d.Candidate.Artifact.Settled {
			nested("document.candidate.artifact.settled[].names", at("document.candidate.artifact.settled", i, "names"), &d.Candidate.Artifact.Settled[i].Names, artifact.MaxReasonBytes)
		}
		for i := range d.Candidate.Artifact.Evidence {
			entry := &d.Candidate.Artifact.Evidence[i]
			nested("document.candidate.artifact.evidence[].name", at("document.candidate.artifact.evidence", i, "name"), &entry.Name, artifact.MaxReasonBytes)
			nested("document.candidate.artifact.evidence[].names", at("document.candidate.artifact.evidence", i, "names"), &entry.Names, artifact.MaxReasonBytes)
			nested("document.candidate.artifact.evidence[].test", at("document.candidate.artifact.evidence", i, "test"), &entry.Test, artifact.MaxReasonBytes)
		}
		if settle := d.Candidate.Settle; settle != nil {
			nested("document.candidate.settle.revision.reason", "document.candidate.settle.revision.reason", &settle.Revision.Reason, artifact.MaxReasonBytes)
			said("document.candidate.settle.revision", "document.candidate.settle.revision", &settle.Revision)
			for i := range settle.Edits {
				nested("document.candidate.settle.edits[].names", at("document.candidate.settle.edits", i, "names"), &settle.Edits[i].Names, artifact.MaxReasonBytes)
			}
		}
		for i := range d.Candidate.Artifact.Revisions {
			said("document.candidate.artifact.revisions[]", fmt.Sprintf("document.candidate.artifact.revisions[%d]", i), &d.Candidate.Artifact.Revisions[i])
			nested("document.candidate.artifact.revisions[].reason", at("document.candidate.artifact.revisions", i, "reason"), &d.Candidate.Artifact.Revisions[i].Reason, artifact.MaxReasonBytes)
		}
		if base := d.Candidate.Artifact.Base; base != nil {
			nested("document.candidate.artifact.base.changed.reason", "document.candidate.artifact.base.changed.reason", &base.Changed.Reason, artifact.MaxReasonBytes)
			said("document.candidate.artifact.base.changed", "document.candidate.artifact.base.changed", &base.Changed)
			if base.Amended != nil {
				nested("document.candidate.artifact.base.amended.reason", "document.candidate.artifact.base.amended.reason", &base.Amended.Reason, artifact.MaxReasonBytes)
				said("document.candidate.artifact.base.amended", "document.candidate.artifact.base.amended", base.Amended)
			}
			if base.Approved != nil {
				nested("document.candidate.artifact.base.approved.reason", "document.candidate.artifact.base.approved.reason", &base.Approved.Reason, artifact.MaxReasonBytes)
			}
		}
		for i := range d.Candidate.Artifact.Approvals {
			nested("document.candidate.artifact.approvals[].reason", at("document.candidate.artifact.approvals", i, "reason"), &d.Candidate.Artifact.Approvals[i].Reason, artifact.MaxReasonBytes)
		}
	}
	own("work_item_title", &s.WorkItemTitle, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	if s.Retirement != nil {
		nested("retirement.prior_failure", "retirement.prior_failure", &s.Retirement.PriorFailure, MaxBlockerBytes)
		nested("retirement.prior_blocker", "retirement.prior_blocker", &s.Retirement.PriorBlocker, MaxBlockerBytes)
		nested("retirement.prior_wait", "retirement.prior_wait", &s.Retirement.PriorWait, MaxBlockerBytes)
	}
	if s.Selection != nil {
		add("selection.reason", "selection.reason", &s.Selection.Reason, MaxSelectionReasonBytes, selectionCutNote, true)
	}
	own("workflow_divergence", &s.WorkflowDivergence, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("workflow_unobserved", &s.WorkflowUnobserved, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("developer_model_reason", &s.DeveloperModelReason, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	if s.CheaperFirst != nil {
		unstated("cheaper_first.reason", "cheaper_first.reason", &s.CheaperFirst.Reason, MaxRecordedTextBytes)
		if s.CheaperFirst.Move != nil {
			unstated("cheaper_first.move.reason", "cheaper_first.move.reason", &s.CheaperFirst.Move.Reason, MaxRecordedTextBytes)
		}
		if s.CheaperFirst.DefectAfterLanding != nil {
			unstated("cheaper_first.defect_after_landing.note", "cheaper_first.defect_after_landing.note", &s.CheaperFirst.DefectAfterLanding.Note, MaxLandedDefectNoteBytes)
		}
	}
	if s.ConflictModel != nil {
		unstated("conflict_model.reason", "conflict_model.reason", &s.ConflictModel.Reason, MaxRecordedTextBytes)
		if s.ConflictModel.DefectAfterLanding != nil {
			unstated("conflict_model.defect_after_landing.note", "conflict_model.defect_after_landing.note", &s.ConflictModel.DefectAfterLanding.Note, MaxLandedDefectNoteBytes)
		}
	}
	for index := range s.ReviewComparisons {
		unstated("review_comparisons[].cheaper_summary", at("review_comparisons", index, "cheaper_summary"), &s.ReviewComparisons[index].CheaperSummary, MaxReviewSummaryBytes)
		unstated("review_comparisons[].problem", at("review_comparisons", index, "problem"), &s.ReviewComparisons[index].Problem, MaxRecordedTextBytes)
	}
	own("provider_effort_description", &s.ProviderEffortDescription, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("review_effort_description", &s.ReviewEffortDescription, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("review_summary", &s.ReviewSummary, MaxReviewSummaryBytes, reviewSummaryCutNote)
	if s.DeveloperSummary != nil {
		add("developer_summary.text", "developer_summary.text", &s.DeveloperSummary.Text, MaxDeveloperSummaryBytes, developerSummaryCutNote, true)
	}
	for index := range s.EarlierDeveloperSummaries {
		add("earlier_developer_summaries[].text", at("earlier_developer_summaries", index, "text"), &s.EarlierDeveloperSummaries[index].Text, MaxDeveloperSummaryBytes, developerSummaryCutNote, true)
	}
	// The landing reason is carried onward as an escalation's account, which is
	// held to the blocker's bound, so it is held to that bound here too.
	own("landing_reason", &s.LandingReason, MaxBlockerBytes, truncatedNote(MaxBlockerBytes))
	own("landing_impediment_problem", &s.LandingImpedimentProblem, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("landing_left_open", &s.LandingLeftOpen, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("landing_problem", &s.LandingProblem, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("release_tag_owed", &s.ReleaseTagOwed, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("release_tag_not_owed", &s.ReleaseTagNotOwed, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	// A finding is the reviewer's own prose, message and file both, and its
	// record states no bound of its own; the count of findings is the docket's.
	for index := range s.ReviewFindingDetails {
		finding := &s.ReviewFindingDetails[index]
		unstated("review_finding_details[].message", at("review_finding_details", index, "message"), &finding.Message, MaxRecordedTextBytes)
		unstated("review_finding_details[].file", at("review_finding_details", index, "file"), &finding.File, MaxRecordedTextBytes)
	}
	// What an invocation loaded names files a project chose, so their names,
	// paths, and the summary of them are held to a bound; the source is one of
	// the adapter's fixed words.
	for _, recorded := range []struct {
		prefix string
		loaded *backend.Loaded
	}{{"provider_loaded", s.ProviderLoaded}, {"review_loaded", s.ReviewLoaded}} {
		prefix, loaded := recorded.prefix, recorded.loaded
		if loaded == nil {
			continue
		}
		unstated(prefix+".summary", prefix+".summary", &loaded.Summary, MaxRecordedTextBytes)
		for _, kind := range []struct {
			name  string
			items []backend.LoadedItem
		}{{"settings_sources", loaded.SettingsSources}, {"skills", loaded.Skills}, {"plugins", loaded.Plugins}, {"connectors", loaded.Connectors}, {"instructions", loaded.Instructions}} {
			items := kind.items
			for index := range items {
				list := prefix + "." + kind.name
				unstated(list+"[].name", at(list, index, "name"), &items[index].Name, MaxRecordedTextBytes)
				unstated(list+"[].path", at(list, index, "path"), &items[index].Path, MaxRecordedTextBytes)
			}
		}
	}
	// The routing record's operations refuse text over this bound, so a cut here
	// only ever meets a record something else wrote.
	s.Routing.recordedTexts(func(key, path string, text *string) { unstated(key, path, text, maxRoutingText) })
	// The review a check failed after carries the reviewer's prose at the bounds
	// the review fields beside the record's top level are held to.
	reviewBefore := func(key, path string, before *ReviewBefore, limit int) {
		if before == nil {
			return
		}
		add(key+".summary", path+".summary", &before.Summary, MaxReviewSummaryBytes, reviewSummaryCutNote, true)
		for index := range before.Findings {
			finding := &before.Findings[index]
			unstated(key+".findings[].message", at(path+".findings", index, "message"), &finding.Message, limit)
			unstated(key+".findings[].file", at(path+".findings", index, "file"), &finding.File, limit)
		}
	}
	// A stop's evidence is cut to its bound as the stop is written (runstop.go),
	// and its findings are the reviewer's prose as the run's own are.
	for index := range s.Stops {
		evidence := &s.Stops[index].Evidence
		for _, text := range []struct {
			name string
			text *string
		}{{"says", &evidence.Says}, {"check_command", &evidence.CheckCommand}, {"check_output", &evidence.CheckOutput}, {"review_summary", &evidence.ReviewSummary}, {"provider", &evidence.Provider}} {
			nested("stops[].evidence."+text.name, at("stops", index, "evidence."+text.name), text.text, MaxStopEvidenceBytes)
		}
		for findingIndex := range evidence.Findings {
			finding := &evidence.Findings[findingIndex]
			path := at("stops", index, "evidence.findings")
			unstated("stops[].evidence.findings[].message", at(path, findingIndex, "message"), &finding.Message, MaxRecordedTextBytes)
			unstated("stops[].evidence.findings[].file", at(path, findingIndex, "file"), &finding.File, MaxRecordedTextBytes)
		}
		if requested := s.Stops[index].Requested; requested != nil {
			unstated("stops[].requested.by", at("stops", index, "requested.by"), &requested.By, MaxStopRequestedByBytes)
			unstated("stops[].requested.reason", at("stops", index, "requested.reason"), &requested.Reason, MaxStopReasonBytes)
		}
		if failed := s.Stops[index].WhatFailed; failed != nil {
			nested("stops[].what_failed.check", at("stops", index, "what_failed.check"), &failed.Check, MaxStopEvidenceBytes)
			nested("stops[].what_failed.provider", at("stops", index, "what_failed.provider"), &failed.Provider, MaxStopEvidenceBytes)
			for testIndex := range failed.Tests {
				test := &failed.Tests[testIndex]
				path := at("stops", index, "what_failed.tests")
				unstated("stops[].what_failed.tests[].name", at(path, testIndex, "name"), &test.Name, MaxRecordedTextBytes)
				unstated("stops[].what_failed.tests[].file", at(path, testIndex, "file"), &test.File, MaxRecordedTextBytes)
			}
		}
	}
	s.untouchedRerunTexts(unstated)
	s.machineWaitTexts(unstated)
	s.processStopTexts(unstated)
	if s.CheckFailure != nil {
		nested("check_failure.output", "check_failure.output", &s.CheckFailure.Output, MaxCheckOutputBytes)
		unstated("check_failure.process_stop", "check_failure.process_stop", &s.CheckFailure.ProcessStop, MaxRecordedTextBytes)
		failingTestTexts(unstated, "check_failure.failing_tests", "check_failure.failing_tests", s.CheckFailure.FailingTests)
		touchedTestTexts(unstated, "check_failure.touched_tests", "check_failure.touched_tests", s.CheckFailure.TouchedTests)
		reviewBefore("check_failure.review_before", "check_failure.review_before", s.CheckFailure.ReviewBefore, MaxRecordedTextBytes)
		reviewBefore("check_failure.queue_review", "check_failure.queue_review", s.CheckFailure.QueueReview, MaxQueueReviewFindingBytes)
	}
	if s.PathRefusal != nil {
		reviewBefore("path_refusal.review_before", "path_refusal.review_before", s.PathRefusal.ReviewBefore, MaxRecordedTextBytes)
	}
	// What people wrote on the forge, in their own words.
	s.forgeFeedbackTexts(unstated)
	if s.Verification != nil {
		if s.Verification.Probe != nil {
			nested("verification.probe.command", "verification.probe.command", &s.Verification.Probe.Command, MaxVerificationCommandBytes)
			nested("verification.probe.detail", "verification.probe.detail", &s.Verification.Probe.Detail, MaxVerificationDetailBytes)
		}
		for index := range s.Verification.Checks {
			check := &s.Verification.Checks[index]
			nested("verification.checks[].command", at("verification.checks", index, "command"), &check.Command, MaxVerificationCommandBytes)
			nested("verification.checks[].detail", at("verification.checks", index, "detail"), &check.Detail, MaxVerificationDetailBytes)
		}
		for index := range s.Verification.Owed {
			unstated("verification.owed[]", fmt.Sprintf("verification.owed[%d]", index), &s.Verification.Owed[index], MaxRecordedTextBytes)
		}
		nested("verification.problem", "verification.problem", &s.Verification.Problem, MaxChannelProblemBytes)
	}
	for index := range s.RefusedAmendments {
		nested("refused_amendments[].problem", at("refused_amendments", index, "problem"), &s.RefusedAmendments[index].Problem, MaxAmendmentRefusalBytes)
	}
	for index := range s.Amendments {
		nested("amendments[].change", at("amendments", index, "change"), &s.Amendments[index].Change, amendment.MaxTextBytes)
	}
	// What the gate was told the change touches is a list of packages as long as
	// the change is wide, so it is held to the ordinary bound; the check the stage
	// is on is a command the configuration declares.
	if s.CheckStage != nil {
		unstated("check_stage.narrowed", "check_stage.narrowed", &s.CheckStage.Narrowed, MaxRecordedTextBytes)
		for index := range s.CheckStage.CouldNotRun {
			unstated("check_stage.could_not_run[].reason", at("check_stage.could_not_run", index, "reason"), &s.CheckStage.CouldNotRun[index].Reason, MaxRecordedTextBytes)
		}
	}
	// A kept check's output is the tail the run cut it to; this holds it to that
	// bound for a record written some other way.
	if s.KeptChecks != nil {
		for index := range s.KeptChecks.Checks {
			nested("kept_checks.checks[].stdout", at("kept_checks.checks", index, "stdout"), &s.KeptChecks.Checks[index].Stdout, MaxKeptCheckOutputBytes)
			nested("kept_checks.checks[].stderr", at("kept_checks.checks", index, "stderr"), &s.KeptChecks.Checks[index].Stderr, MaxKeptCheckOutputBytes)
		}
	}
	// A check's reason for not running is its own words, cut by the runner and
	// held to the ordinary bound here for a runner that did not.
	if s.ChecksPassed != nil {
		for index := range s.ChecksPassed.CouldNotRun {
			unstated("checks_passed.could_not_run[].reason", at("checks_passed.could_not_run", index, "reason"), &s.ChecksPassed.CouldNotRun[index].Reason, MaxRecordedTextBytes)
		}
		// The package list a gate was narrowed to grows with the change, so it is
		// held to the bound the stage's own record of it is.
		unstated("checks_passed.narrowed", "checks_passed.narrowed", &s.ChecksPassed.Narrowed, MaxRecordedTextBytes)
		unstated("checks_passed.whole_by", "checks_passed.whole_by", &s.ChecksPassed.WholeBy, MaxRecordedTextBytes)
		// A check's closing output is the tail the run cut it to; this holds it
		// to that bound for a record written some other way.
		for index := range s.ChecksPassed.Ran {
			nested("checks_passed.ran[].stdout", at("checks_passed.ran", index, "stdout"), &s.ChecksPassed.Ran[index].Stdout, MaxRecordedCheckOutputBytes)
			nested("checks_passed.ran[].stderr", at("checks_passed.ran", index, "stderr"), &s.ChecksPassed.Ran[index].Stderr, MaxRecordedCheckOutputBytes)
		}
	}
	own("check_stage_continuation_refused", &s.CheckStageContinuationRefused, MaxBlockerBytes, truncatedNote(MaxBlockerBytes))
	own("check_stage_continuation_wait_noted", &s.CheckStageContinuationWaitNoted, MaxBlockerBytes, truncatedNote(MaxBlockerBytes))
	own("stall_continuation_refused", &s.StallContinuationRefused, MaxBlockerBytes, truncatedNote(MaxBlockerBytes))
	if s.EscalationEnded != nil {
		nested("escalation_ended.why", "escalation_ended.why", &s.EscalationEnded.Why, MaxBlockerBytes)
	}
	if s.LandingChecks != nil {
		for index := range s.LandingChecks.Checks {
			nested("landing_checks.checks[].output", at("landing_checks.checks", index, "output"), &s.LandingChecks.Checks[index].Output, MaxCheckOutputBytes)
			unstated("landing_checks.checks[].could_not_run", at("landing_checks.checks", index, "could_not_run"), &s.LandingChecks.Checks[index].CouldNotRun, MaxRecordedTextBytes)
		}
		unstated("landing_checks.filing_problem", "landing_checks.filing_problem", &s.LandingChecks.FilingProblem, MaxRecordedTextBytes)
		unstated("landing_checks.problem", "landing_checks.problem", &s.LandingChecks.Problem, MaxRecordedTextBytes)
	}
	own("scheduling_wait_clear_failure", &s.SchedulingWaitClearFailure, MaxChannelProblemBytes, channelProblemCutNote)
	if s.MergeQueueNoteOwed != nil {
		nested("merge_queue_note_owed.note", "merge_queue_note_owed.note", &s.MergeQueueNoteOwed.Note, MaxBlockerBytes)
		nested("merge_queue_note_owed.failure", "merge_queue_note_owed.failure", &s.MergeQueueNoteOwed.Failure, MaxRetryFailureBytes)
	}
	own("report_problem", &s.ReportProblem, MaxChannelProblemBytes, channelProblemCutNote)
	own("amendment_problem", &s.AmendmentProblem, MaxChannelProblemBytes, channelProblemCutNote)
	for index := range s.RepairContinuations {
		continuation := &s.RepairContinuations[index]
		nested("repair_continuations[].reason", at("repair_continuations", index, "reason"), &continuation.Reason, MaxSelectionReasonBytes)
		nested("repair_continuations[].superseded_blocker", at("repair_continuations", index, "superseded_blocker"), &continuation.SupersededBlocker, MaxBlockerBytes)
		nested("repair_continuations[].fresh_session", at("repair_continuations", index, "fresh_session"), &continuation.FreshSession, MaxSelectionReasonBytes)
		nested("repair_continuations[].kept_change", at("repair_continuations", index, "kept_change"), &continuation.KeptChange, MaxSelectionReasonBytes)
		if continuation.SupersededCheckFailure != nil {
			nested("repair_continuations[].superseded_check_failure.output", at("repair_continuations", index, "superseded_check_failure.output"), &continuation.SupersededCheckFailure.Output, MaxCheckOutputBytes)
			unstated("repair_continuations[].superseded_check_failure.process_stop", at("repair_continuations", index, "superseded_check_failure.process_stop"), &continuation.SupersededCheckFailure.ProcessStop, MaxRecordedTextBytes)
			failingTestTexts(unstated, "repair_continuations[].superseded_check_failure.failing_tests", at("repair_continuations", index, "superseded_check_failure.failing_tests"), continuation.SupersededCheckFailure.FailingTests)
			touchedTestTexts(unstated, "repair_continuations[].superseded_check_failure.touched_tests", at("repair_continuations", index, "superseded_check_failure.touched_tests"), continuation.SupersededCheckFailure.TouchedTests)
			reviewBefore("repair_continuations[].superseded_check_failure.review_before", at("repair_continuations", index, "superseded_check_failure.review_before"), continuation.SupersededCheckFailure.ReviewBefore, MaxRecordedTextBytes)
			reviewBefore("repair_continuations[].superseded_check_failure.queue_review", at("repair_continuations", index, "superseded_check_failure.queue_review"), continuation.SupersededCheckFailure.QueueReview, MaxQueueReviewFindingBytes)
		}
	}
	environmental := func(key, path string, refusal *EnvironmentalRefusal) {
		nested(key+".detail", path+".detail", &refusal.Detail, MaxEnvironmentalDetailBytes)
		nested(key+".problem", path+".problem", &refusal.Problem, MaxEnvironmentalProblemBytes)
	}
	if s.Environmental != nil {
		environmental("environmental", "environmental", s.Environmental)
	}
	if s.IntegrationStop != nil {
		nested("integration_stop.detail", "integration_stop.detail", &s.IntegrationStop.Detail, MaxEnvironmentalDetailBytes)
		nested("integration_stop.waiting", "integration_stop.waiting", &s.IntegrationStop.Waiting, MaxBlockerBytes)
		nested("integration_stop.harness_refused", "integration_stop.harness_refused", &s.IntegrationStop.HarnessRefused, MaxBlockerBytes)
	}
	if s.PushRefusal != nil {
		nested("push_refusal.says", "push_refusal.says", &s.PushRefusal.Says, MaxPushRefusalBytes)
	}
	if s.IdentityStop != nil {
		nested("identity_stop.detail", "identity_stop.detail", &s.IdentityStop.Detail, MaxEnvironmentalDetailBytes)
	}
	for index := range s.IdentityTakeUps {
		takeUp := &s.IdentityTakeUps[index]
		nested("identity_take_ups[].reason", at("identity_take_ups", index, "reason"), &takeUp.Reason, MaxSelectionReasonBytes)
		nested("identity_take_ups[].superseded_failure", at("identity_take_ups", index, "superseded_failure"), &takeUp.SupersededFailure, MaxBlockerBytes)
	}
	own("confined_refused", &s.ConfinedRefused, MaxMergeQueueTextBytes, truncatedNote(MaxMergeQueueTextBytes))
	if r := s.ConflictResolution; r != nil {
		unstated("conflict_resolution.approved.summary", "conflict_resolution.approved.summary", &r.Approved.Summary, MaxReviewSummaryBytes)
		if c := r.Comparison; c != nil {
			unstated("conflict_resolution.comparison.problem", "conflict_resolution.comparison.problem", &c.Problem, MaxMergeQueueTextBytes)
			unstated("conflict_resolution.comparison.resolutions", "conflict_resolution.comparison.resolutions", &c.Resolutions, MaxResolutionDiffBytes)
		}
	}
	if c := s.QueueCheckCatchUp; c != nil {
		nested("queue_check_catch_up.entry_id", "queue_check_catch_up.entry_id", &c.EntryID, MaxMergeQueueTextBytes)
		nested("queue_check_catch_up.check", "queue_check_catch_up.check", &c.Check, MaxMergeQueueTextBytes)
		for index := range c.Tests {
			nested("queue_check_catch_up.tests[]", fmt.Sprintf("queue_check_catch_up.tests[%d]", index), &c.Tests[index], maxQueueCheckCatchUpTestBytes)
		}
	}
	if s.ReplayConflict != nil {
		nested("replay_conflict.detail", "replay_conflict.detail", &s.ReplayConflict.Detail, MaxConflictDetailBytes)
		if s.ReplayConflict.Approved != nil {
			nested("replay_conflict.approved.summary", "replay_conflict.approved.summary", &s.ReplayConflict.Approved.Summary, MaxReviewSummaryBytes)
		}
	}
	for index := range s.IntegrationResumptions {
		resumption := &s.IntegrationResumptions[index]
		nested("integration_resumptions[].reason", at("integration_resumptions", index, "reason"), &resumption.Reason, MaxSelectionReasonBytes)
		nested("integration_resumptions[].superseded_failure", at("integration_resumptions", index, "superseded_failure"), &resumption.SupersededFailure, MaxBlockerBytes)
		nested("integration_resumptions[].superseded_blocker", at("integration_resumptions", index, "superseded_blocker"), &resumption.SupersededBlocker, MaxBlockerBytes)
		if resumption.SupersededRefusal != nil {
			environmental("integration_resumptions[].superseded_refusal", at("integration_resumptions", index, "superseded_refusal"), resumption.SupersededRefusal)
		}
	}
	for index := range s.SweepContinuations {
		nested("sweep_continuations[].reason", at("sweep_continuations", index, "reason"), &s.SweepContinuations[index].Reason, MaxSelectionReasonBytes)
	}
	if s.UnrecordedContinuations != nil {
		nested("unrecorded_continuations.says", "unrecorded_continuations.says", &s.UnrecordedContinuations.Says, MaxSelectionReasonBytes)
	}
	for index := range s.RecoveryRequests {
		unstated("recovery_requests[].reason", at("recovery_requests", index, "reason"), &s.RecoveryRequests[index].Reason, MaxRecordedTextBytes)
		unstated("recovery_requests[].result", at("recovery_requests", index, "result"), &s.RecoveryRequests[index].Result, MaxRecordedTextBytes)
		if s.RecoveryRequests[index].Harness != nil {
			unstated("recovery_requests[].harness.verified", at("recovery_requests", index, "harness.verified"), &s.RecoveryRequests[index].Harness.Verified, MaxRecordedTextBytes)
		}
	}
	if s.RecoveryHold != nil {
		unstated("recovery_hold.next_action", "recovery_hold.next_action", &s.RecoveryHold.NextAction, MaxRecordedTextBytes)
		unstated("recovery_hold.follow_up", "recovery_hold.follow_up", &s.RecoveryHold.FollowUp, MaxRecordedTextBytes)
	}
	if s.RecoveryContinuation != nil {
		unstated("recovery_continuation.reason", "recovery_continuation.reason", &s.RecoveryContinuation.Reason, MaxRecordedTextBytes)
		unstated("recovery_continuation.refused", "recovery_continuation.refused", &s.RecoveryContinuation.Refused, MaxRecordedTextBytes)
		unstated("recovery_continuation.waiting", "recovery_continuation.waiting", &s.RecoveryContinuation.Waiting, MaxRecordedTextBytes)
	}
	if s.ContinuationWait != nil {
		unstated("continuation_wait.why", "continuation_wait.why", &s.ContinuationWait.Why, MaxRecordedTextBytes)
	}
	if s.ContinuedUnderHold != nil {
		unstated("continued_under_hold.why", "continued_under_hold.why", &s.ContinuedUnderHold.Why, MaxRecordedTextBytes)
	}
	for index := range s.CheckStageContinuations {
		continuation := &s.CheckStageContinuations[index]
		nested("check_stage_continuations[].reason", at("check_stage_continuations", index, "reason"), &continuation.Reason, MaxSelectionReasonBytes)
		nested("check_stage_continuations[].superseded_failure", at("check_stage_continuations", index, "superseded_failure"), &continuation.SupersededFailure, MaxBlockerBytes)
	}
	for index := range s.Retries {
		nested("retries[].failure", at("retries", index, "failure"), &s.Retries[index].Failure, MaxRetryFailureBytes)
	}
	for index := range s.GitLocks {
		nested("git_locks[].why", at("git_locks", index, "why"), &s.GitLocks[index].Why, MaxGitLockWhyBytes)
	}
	// The usage limit's kind is the provider's own name for the limit, read off
	// its refusal rather than chosen from a set this harness keeps, so it is held
	// to a bound like any other text the provider wrote.
	own("usage_limit_kind", &s.UsageLimitKind, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("usage_limit_account", &s.UsageLimitAccount, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	if s.DirectivePause != nil {
		unstated("directive_pause.unresolved", "directive_pause.unresolved", &s.DirectivePause.Unresolved, MaxRecordedTextBytes)
	}
	if s.CIWait != nil && s.CIWait.Decided != nil {
		unstated("ci_wait.decided.says", "ci_wait.decided.says", &s.CIWait.Decided.Says, MaxRecordedTextBytes)
	}
	if s.CIWait != nil {
		unstated("ci_wait.follows", "ci_wait.follows", &s.CIWait.Follows, MaxRecordedTextBytes)
		if s.CIWait.Conflict != nil {
			unstated("ci_wait.conflict.says", "ci_wait.conflict.says", &s.CIWait.Conflict.Says, MaxRecordedTextBytes)
		}
	}
	if s.CIWaitEnd != nil {
		unstated("ci_wait_end.says", "ci_wait_end.says", &s.CIWaitEnd.Says, MaxRecordedTextBytes)
		if s.CIWaitEnd.Late != nil {
			unstated("ci_wait_end.late.says", "ci_wait_end.late.says", &s.CIWaitEnd.Late.Says, MaxRecordedTextBytes)
		}
	}
	if s.SpendWait != nil {
		nested("spend_wait.failure", "spend_wait.failure", &s.SpendWait.Failure, MaxRetryFailureBytes)
	}
	if s.TrackerPause != nil {
		nested("tracker_pause.failure", "tracker_pause.failure", &s.TrackerPause.Failure, MaxRetryFailureBytes)
	}
	if s.ForgeWait != nil {
		nested("forge_wait.step", "forge_wait.step", &s.ForgeWait.Step, MaxRecordedTextBytes)
		nested("forge_wait.failure", "forge_wait.failure", &s.ForgeWait.Failure, MaxRetryFailureBytes)
	}
	if s.Changes != nil {
		nested("changes.files", "changes.files", &s.Changes.Files, MaxChangeRecordBytes)
		nested("changes.diff_stat", "changes.diff_stat", &s.Changes.DiffStat, MaxChangeRecordBytes)
	}
	// A check's name is the forge's, and the repository's workflows phrase it.
	// Its conclusion is the forge's word for how it ended.
	if s.PullRequest != nil && s.PullRequest.Checks != nil {
		unstated("pull_request.checks.read_error", "pull_request.checks.read_error", &s.PullRequest.Checks.ReadError, MaxRecordedTextBytes)
		for index := range s.PullRequest.Checks.Failing {
			nested("pull_request.checks.failing[].name", at("pull_request.checks.failing", index, "name"), &s.PullRequest.Checks.Failing[index].Name, maxCheckNameBytes)
			nested("pull_request.checks.failing[].conclusion", at("pull_request.checks.failing", index, "conclusion"), &s.PullRequest.Checks.Failing[index].Conclusion, maxCheckNameBytes)
			// The link and the annotations are the forge's own account of the
			// failure, carried onto the item a merge is handed back on.
			failing := &s.PullRequest.Checks.Failing[index]
			nested("pull_request.checks.failing[].url", at("pull_request.checks.failing", index, "url"), &failing.URL, maxCheckURLBytes)
			annotations := at("pull_request.checks.failing", index, "annotations")
			for inner := range failing.Annotations {
				nested("pull_request.checks.failing[].annotations[].path", at(annotations, inner, "path"), &failing.Annotations[inner].Path, MaxCheckAnnotationBytes)
				nested("pull_request.checks.failing[].annotations[].level", at(annotations, inner, "level"), &failing.Annotations[inner].Level, maxCheckNameBytes)
				nested("pull_request.checks.failing[].annotations[].message", at(annotations, inner, "message"), &failing.Annotations[inner].Message, MaxCheckAnnotationBytes)
			}
		}
	}
	// The failing tests GitHub's log named, and the further run asked for when
	// only tests the change does not touch failed (forgererun.go): test and
	// package names are the project's, and the refusal is GitHub's words.
	judged := func(prefix string, judgment *ForgeTestJudgment) {
		for index := range judgment.Tests {
			nested(prefix+".tests[].name", at(prefix+".tests", index, "name"), &judgment.Tests[index].Name, maxForgeTestNameBytes)
			nested(prefix+".tests[].package", at(prefix+".tests", index, "package"), &judgment.Tests[index].Package, maxForgeTestNameBytes)
		}
		nested(prefix+".unnamed", prefix+".unnamed", &judgment.Unnamed, maxForgeTestUnnamedBytes)
	}
	rerunTexts := func(prefix string, rerun *ForgeChecksRerun) {
		for index := range rerun.Checks {
			nested(prefix+".checks[]", fmt.Sprintf("%s.checks[%d]", prefix, index), &rerun.Checks[index], maxCheckNameBytes)
		}
		judged(prefix+".tests", &rerun.Tests)
		nested(prefix+".refused", prefix+".refused", &rerun.Refused, maxForgeTestUnnamedBytes)
	}
	if s.PullRequest != nil && s.PullRequest.Checks != nil {
		checks := s.PullRequest.Checks
		if checks.Tests != nil {
			judged("pull_request.checks.tests", checks.Tests)
		}
		if rerun := checks.UntouchedRerun; rerun != nil {
			rerunTexts("pull_request.checks.untouched_rerun", rerun)
		}
	}
	if s.PullRequest != nil && s.PullRequest.QueueRerun != nil {
		rerunTexts("pull_request.queue_rerun", s.PullRequest.QueueRerun)
	}
	// A wait on the target's red check names the checks the forge reported,
	// phrased by the repository's workflows as the reading's own names are.
	if s.PullRequest != nil && s.PullRequest.TargetRed != nil {
		for index := range s.PullRequest.TargetRed.Checks {
			nested("pull_request.target_red.checks[].name", at("pull_request.target_red.checks", index, "name"), &s.PullRequest.TargetRed.Checks[index].Name, maxCheckNameBytes)
		}
	}
	// A hand-back carries the re-run's own reason, which is the selection
	// reason's sentence, and the docket key it was carried out against.
	if s.PullRequest != nil && s.PullRequest.HandedBack != nil {
		unstated("pull_request.handed_back.reason", "pull_request.handed_back.reason", &s.PullRequest.HandedBack.Reason, MaxRecordedTextBytes)
		unstated("pull_request.handed_back.docket_key", "pull_request.handed_back.docket_key", &s.PullRequest.HandedBack.DocketKey, MaxRecordedTextBytes)
	}
	// A supersession names the vehicle the work landed by in one line.
	if s.PullRequest != nil {
		unstated("pull_request.superseded", "pull_request.superseded", &s.PullRequest.Superseded, MaxRecordedTextBytes)
		unstated("pull_request.branch_kept", "pull_request.branch_kept", &s.PullRequest.BranchKept, MaxRecordedTextBytes)
	}
	own("publish_failure", &s.PublishFailure, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	// The drop's reason is the publication failure's sentence kept beside the
	// moment, so it is held to the same bound.
	if s.EarlierProgram != nil {
		unstated("earlier_program.says", "earlier_program.says", &s.EarlierProgram.Says, MaxRecordedTextBytes)
	}
	if s.PersonMerge != nil {
		unstated("person_merge.closed_by", "person_merge.closed_by", &s.PersonMerge.ClosedBy, maxForgeLoginBytes)
		unstated("person_merge.update_refused", "person_merge.update_refused", &s.PersonMerge.UpdateRefused, MaxSelectionReasonBytes)
	}
	if s.TeamConflict != nil {
		unstated("team_conflict.reason", "team_conflict.reason", &s.TeamConflict.Reason, MaxRecordedTextBytes)
		unstated("team_conflict.decided_by", "team_conflict.decided_by", &s.TeamConflict.DecidedBy, MaxRecordedTextBytes)
	}

	if s.TeamMerge != nil {
		if s.TeamMerge.PullRequest != nil {
			unstated("team_merge.pull_request.url", "team_merge.pull_request.url", &s.TeamMerge.PullRequest.URL, maxCheckURLBytes)
		}
		if s.TeamMerge.Returned != nil {
			unstated("team_merge.returned.closed_by", "team_merge.returned.closed_by", &s.TeamMerge.Returned.ClosedBy, maxForgeLoginBytes)
		}
	}
	if s.MergeDrop != nil {
		unstated("merge_drop.reason", "merge_drop.reason", &s.MergeDrop.Reason, MaxRecordedTextBytes)
		// The checks on the merge the forge's queue built are named as the
		// forge's workflows phrase them, and each account carries the end of a
		// failing step's output, held to the bound a failing check's output is.
		if queued := s.MergeDrop.QueuedChecks; queued != nil {
			unstated("merge_drop.queued_checks.read_error", "merge_drop.queued_checks.read_error", &queued.ReadError, MaxRecordedTextBytes)
			for index := range queued.Failing {
				failing := &queued.Failing[index]
				unstated("merge_drop.queued_checks.failing[].name", at("merge_drop.queued_checks.failing", index, "name"), &failing.Name, maxCheckNameBytes)
				unstated("merge_drop.queued_checks.failing[].conclusion", at("merge_drop.queued_checks.failing", index, "conclusion"), &failing.Conclusion, maxCheckNameBytes)
				unstated("merge_drop.queued_checks.failing[].url", at("merge_drop.queued_checks.failing", index, "url"), &failing.URL, maxCheckURLBytes)
				unstated("merge_drop.queued_checks.failing[].account", at("merge_drop.queued_checks.failing", index, "account"), &failing.Account, MaxCheckOutputBytes)
			}
		}
	}
	for index := range s.LeftProcesses {
		left := &s.LeftProcesses[index]
		unstated("left_processes[].command", at("left_processes", index, "command"), &left.Command, MaxRecordedTextBytes)
		unstated("left_processes[].why", at("left_processes", index, "why"), &left.Why, MaxRecordedTextBytes)
		for address := range left.Listening {
			unstated("left_processes[].listening[]", fmt.Sprintf("left_processes[%d].listening[%d]", index, address), &left.Listening[address], MaxRecordedTextBytes)
		}
	}
	if s.MergeDisagreement != nil {
		unstated("merge_disagreement.detail", "merge_disagreement.detail", &s.MergeDisagreement.Detail, MaxRecordedTextBytes)
		unstated("merge_disagreement.forge_state", "merge_disagreement.forge_state", &s.MergeDisagreement.ForgeState, MaxRecordedTextBytes)
	}
	if s.MergeReplacement != nil {
		unstated("merge_replacement.detail", "merge_replacement.detail", &s.MergeReplacement.Detail, MaxRecordedTextBytes)
	}
	own("failure", &s.Failure, MaxBlockerBytes, failureCutNote)
	own("blocker", &s.Blocker, MaxBlockerBytes, blockerCutNote)
	own("cleanup_failure", &s.CleanupFailure, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("kept_checkout", &s.KeptCheckout, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("preserved_work_note_undeliverable", &s.PreservedWorkNoteUndeliverable, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	own("completion_recording_failure", &s.CompletionRecordingFailure, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	if wait := s.ConflictWait; wait != nil {
		nested("conflict_wait.ended", "conflict_wait.ended", &wait.Ended, MaxConflictWaitTextBytes)
		nested("conflict_wait.unreadable", "conflict_wait.unreadable", &wait.Unreadable, MaxConflictWaitTextBytes)
		if held := wait.WaitsToHold; held != nil {
			nested("conflict_wait.waits_to_hold.title", "conflict_wait.waits_to_hold.title", &held.Title, MaxConflictWaitTextBytes)
		}
		for index := range wait.Ahead {
			nested("conflict_wait.ahead[].title", at("conflict_wait.ahead", index, "title"), &wait.Ahead[index].Title, MaxConflictWaitTextBytes)
		}
	}
	for index := range s.ConflictHandbacks {
		nested("conflict_handbacks[].lines_unknown", at("conflict_handbacks", index, "lines_unknown"), &s.ConflictHandbacks[index].LinesUnknown, MaxConflictLinesUnknownBytes)
	}
	for index := range s.ReconcileFindings {
		nested("reconcile_findings[].problem", at("reconcile_findings", index, "problem"), &s.ReconcileFindings[index].Problem, MaxBlockerBytes)
	}
	if s.ConfigComparison != nil {
		own("config_comparison.active_problem", &s.ConfigComparison.ActiveProblem, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
		own("config_comparison.template_problem", &s.ConfigComparison.TemplateProblem, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
		own("config_comparison.delivery_failure", &s.ConfigComparison.DeliveryFailure, MaxRecordedTextBytes, truncatedNote(MaxRecordedTextBytes))
	}
	return texts
}

// overBound reports a record holding some free-text field longer than its bound.
func (s *State) overBound() bool {
	for _, field := range s.recordedTexts() {
		if len(*field.text) > field.limit {
			return true
		}
	}
	return false
}

// boundRecordedTexts cuts every free-text field in the record to its bound,
// saying in the field that it was cut. It is applied on both sides of the store.
//
// On write it is what makes the bound hold for every writer: a reason is often
// an error with a provider's or a forge's whole output folded into it, and a
// record the store refused for one over-long field is a record that never lands
// — a cleanup, a publication, or a stoppage nobody hears about. The writers that
// cut their own field first (RecordFailure and the rest) still do, because the
// in-memory copy they go on to carry elsewhere is not the one saved here.
//
// On read it is the tolerance half of bound on write, tolerate on read: a record
// written before one of these bounds existed can hold a field longer than
// Validate accepts, and refusing it on the way in would make that run unreadable
// rather than rendering the one field truncated. It is worse than one lost
// record: every scan over the store walks every file, so one old record the
// loader refuses is the whole history nobody can list.
//
// It touches only a field that is actually over its bound, so it is a no-op over
// every record already within its bounds. It writes through the record's nested
// pointers and lists, so a caller that does not own them uses
// withRecordedTextsBounded instead.
func (s *State) boundRecordedTexts() {
	for _, field := range s.recordedTexts() {
		if len(*field.text) > field.limit {
			*field.text = boundRecordedText(*field.text, field.limit, field.cutNote)
		}
	}
}

// withRecordedTextsBounded is the record with every free-text field cut to its
// bound, for a writer handed a record it does not own. A State passed by value
// still shares its nested records and lists with the caller, so cutting one in
// place would rewrite the caller's copy underneath it; an over-long record is
// copied whole first instead. A record within its bounds, which is nearly every
// one, is returned as it was.
func (s State) withRecordedTextsBounded() (State, error) {
	if !s.overBound() {
		return s, nil
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		return State{}, fmt.Errorf("copy run state to bound its text: %w", err)
	}
	var copied State
	if err := json.Unmarshal(encoded, &copied); err != nil {
		return State{}, fmt.Errorf("copy run state to bound its text: %w", err)
	}
	copied.boundRecordedTexts()
	return copied, nil
}

// DirectivePause is the user directive a run stopped short for. It is recorded
// before the run returns, for the same reason a usage-limit deadline is: the
// pause has to survive the process, so a later invocation can tell a run that is
// waiting from one that was interrupted, and can resume it rather than start a
// second attempt at the same item.
//
// The directive itself lives in the product's own directive store, which is what
// makes it reachable from every process. What is copied here is only what a
// reader of this run needs in order to say what the run is waiting for without
// going and finding it: which directive, and what about it is unresolved.
type DirectivePause struct {
	DirectiveID string `json:"directive_id"`
	Kind        string `json:"kind"`
	Unresolved  string `json:"unresolved"`
}

// Validate rejects a recorded pause that cannot say what the run is waiting for.
func (d DirectivePause) Validate() error {
	var problems []error
	if strings.TrimSpace(d.DirectiveID) == "" {
		problems = append(problems, errors.New("directive_id is required"))
	}
	if strings.TrimSpace(d.Kind) == "" {
		problems = append(problems, errors.New("kind is required"))
	}
	// A pause nobody can name the reason for is a pause nobody can lift, which is
	// exactly the state enforcing directives exists to prevent.
	if strings.TrimSpace(d.Unresolved) == "" {
		problems = append(problems, errors.New("unresolved is required"))
	}
	return errors.Join(problems...)
}

// DependencyPause is the unfinished work a run stopped short for: the blocking
// dependencies its work item carried when the run last read it. It is recorded
// before the run returns, for the same reason a directive pause is — the pause
// has to survive the process, so a later invocation can tell a run that is
// waiting from one that was interrupted, and resume it rather than start a
// second attempt at the same item.
//
// The dependency graph itself lives in the tracker, which is what makes it
// reachable from every process. What is copied here is only what a reader of
// this run needs in order to say what the run is waiting for without going and
// finding it: the items it is waiting on.
type DependencyPause struct {
	Blockers []string `json:"blockers"`
}

// Summary names the work this pause is waiting on, in one line, for a reader who
// needs to know what to close rather than the whole dependency graph.
func (d DependencyPause) Summary() string {
	return strings.Join(d.Blockers, ", ")
}

// Validate rejects a recorded pause that cannot say what the run is waiting for.
// A pause nobody can name the blocker of is a pause nobody can lift, which is
// exactly the state enforcing dependencies exists to prevent.
func (d DependencyPause) Validate() error {
	if len(d.Blockers) == 0 {
		return errors.New("blockers is required")
	}
	for _, blocker := range d.Blockers {
		if strings.TrimSpace(blocker) == "" {
			return errors.New("every blocker must name the work item it waits on")
		}
	}
	return nil
}

// CIWait is a run waiting for the forge's checks on the commit it pushed
// (section 1 of docs/designs/checks-design.md). It is recorded when the push
// succeeds and before the run returns, so the wait survives the process: the
// next process reads the forge for this commit and carries on, and never pushes
// another one or starts the wait again from zero.
//
// A run carrying one holds no developer slot (State.HoldsDeveloperSlot): nothing
// of it is running, and a slot held through the wait would sit idle while ready
// work waits for it. Continuing it takes a slot again (Store.ReclaimSlot).
type CIWait struct {
	// Commit is the full identifier of the commit pushed, which is the only
	// commit a result counts for.
	Commit string `json:"commit"`
	// Branch is the branch the commit was pushed to.
	Branch string `json:"branch"`
	// PushedAt is when the push succeeded, which the wait limit is measured from.
	PushedAt time.Time `json:"pushed_at"`
	// Required names the forge's checks that must pass on Commit, as the
	// configuration named them when the push was made.
	Required []string `json:"required"`
	// WaitLimitSeconds is the wait limit in force when the push was made.
	WaitLimitSeconds int64 `json:"wait_limit_seconds,omitempty"`
	// SlotTaken is set when the run has taken a developer slot back to carry on
	// (Store.ReclaimSlot). The wait stays on the record until the run has read
	// the forge and ended it, so a process that dies in between leaves a run
	// that still knows which commit it waited on and holds the slot it took.
	SlotTaken bool `json:"slot_taken,omitempty"`
	// Decided is the forge's decision on Commit as the scheduler read it while
	// the run waited, written the first time a pass finds the checks decided —
	// every one passed, one failed or ended otherwise, or the wait limit passed —
	// whether or not a developer slot was free to continue the run. It is what
	// says GitHub has answered on a run nobody has continued yet; the run itself
	// still reads the forge for the commit when it is continued, and ends the
	// wait (CIWaitEnd) from that reading.
	Decided *CIWaitDecision `json:"decided,omitempty"`
	// Follows is what ended the wait before this one, where that was the pull
	// request conflicting with its target: what GitHub reported and what the run
	// did about it.
	Follows string `json:"follows,omitempty"`
	// Conflict is the last conflict GitHub reported on this commit that left the
	// run waiting on it.
	Conflict *CIWaitConflict `json:"conflict,omitempty"`
}

// CIWaitConflict is a conflict with the target that GitHub reported on the
// waited commit and the run went on waiting after: nothing was found to bring
// in (NothingToBringIn), or the target could not be read yet and it is tried
// again.
type CIWaitConflict struct {
	At               time.Time `json:"at"`
	NothingToBringIn bool      `json:"nothing_to_bring_in,omitempty"`
	// Says is what was found and done, in a sentence a person reads.
	Says string `json:"says"`
}

// CIWaitDecision is the forge's decision on a waited commit, read without a
// developer slot (CIWait.Decided).
type CIWaitDecision struct {
	At time.Time `json:"at"`
	// Passed is true where every required check passed on the commit.
	Passed bool `json:"passed,omitempty"`
	// Says is the decision in a sentence a person reads.
	Says string `json:"says"`
}

// DecidedSays is the recorded decision as a clause for a surface — "every
// required check passed on the commit pushed (read at 15:02 PST)" — and empty
// while the forge has not decided.
func (w *CIWait) DecidedSays() string {
	if w == nil || w.Decided == nil {
		return ""
	}
	return fmt.Sprintf("%s (read at %s)", w.Decided.Says, w.Decided.At.Local().Format("2006-01-02 15:04 MST"))
}

// Waiting reports a wait the run is still outside of: it holds no developer
// slot and nothing of it is running.
func (w *CIWait) Waiting() bool { return w != nil && !w.SlotTaken }

// Waited is how long the run has been waiting, measured from the push.
func (w CIWait) Waited(now time.Time) time.Duration {
	if now.Before(w.PushedAt) {
		return 0
	}
	return now.Sub(w.PushedAt)
}

// Overdue reports whether the wait has gone past its limit. A wait recorded
// with no limit is never overdue.
func (w CIWait) Overdue(now time.Time) bool {
	return w.WaitLimitSeconds > 0 && w.Waited(now) > time.Duration(w.WaitLimitSeconds)*time.Second
}

// Summary says what the run is waiting for, in one line, for a reader who needs
// to know what to look at rather than the run's whole record.
func (w CIWait) Summary() string {
	commit := w.Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	says := fmt.Sprintf("the forge's checks (%s) on commit %s", strings.Join(w.Required, ", "), commit)
	switch {
	case w.Conflict != nil:
		says += " (" + w.Conflict.Says + ")"
	case w.Follows != "":
		says += " (before this: " + w.Follows + ")"
	}
	return says
}

// Validate rejects a wait that cannot say which commit it waits on or for which
// checks, because nothing could then read the forge for it.
func (w CIWait) Validate() error {
	var problems []error
	if strings.TrimSpace(w.Commit) == "" {
		problems = append(problems, errors.New("commit is required"))
	}
	if strings.TrimSpace(w.Branch) == "" {
		problems = append(problems, errors.New("branch is required"))
	}
	if w.PushedAt.IsZero() {
		problems = append(problems, errors.New("pushed_at is required"))
	}
	if len(w.Required) == 0 {
		problems = append(problems, errors.New("required must name at least one check"))
	}
	for _, name := range w.Required {
		if strings.TrimSpace(name) == "" {
			problems = append(problems, errors.New("every required check must have a name"))
			break
		}
	}
	if w.Decided != nil && (w.Decided.At.IsZero() || strings.TrimSpace(w.Decided.Says) == "") {
		problems = append(problems, errors.New("a decision is recorded with when it was read and what it says"))
	}
	if w.Conflict != nil && (w.Conflict.At.IsZero() || strings.TrimSpace(w.Conflict.Says) == "") {
		problems = append(problems, errors.New("a conflict is recorded with when it was read and what it says"))
	}
	return errors.Join(problems...)
}

// CIWaitEnd is how the last wait for the forge's checks ended, kept so a
// surface and a reviewer can say what the run did with it.
type CIWaitEnd struct {
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	// Passed is true where every required check passed on Commit and the run went
	// on to review. Otherwise Says is what was done instead.
	Passed bool `json:"passed"`
	// Conflict is true where GitHub reported that the pull request conflicts with
	// its target, so the target was brought into the change.
	Conflict bool `json:"conflict,omitempty"`
	// Says is what ended the wait, in a sentence a person reads.
	Says string `json:"says"`
	// Late is the forge's own answer for Commit, read after the wait ended
	// without one and the full checks ran on this machine instead. It is
	// recorded beside the local result rather than in place of it, and a failure
	// in either counts as a failure. Empty while the forge has not finished.
	Late *CIWaitLate `json:"late,omitempty"`
	// Checks is each required check's standing as the harness read it from the
	// forge for Commit, and WorkflowDigest is the digest of the forge's workflow
	// files at Commit. Both are recorded only where Passed is true; together with
	// Commit they are the CI evidence CountsFor judges.
	Checks         []CICheckEvidence `json:"checks,omitempty"`
	WorkflowDigest string            `json:"workflow_digest,omitempty"`
	// UnreadLogReported is true once the harness has reported that the log of
	// a check that failed on the forge for Commit could not be read, so a later
	// read of the same commit's logs does not report it again.
	UnreadLogReported bool `json:"unread_log_reported,omitempty"`
}

// CICheckEvidence is one required check as the forge reported it: its name, how
// it ended, and the commit it ran on.
type CICheckEvidence struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	Commit string `json:"commit"`
	// StartedAt is when the forge said the check began running, and absent
	// where it had not begun at the reading or the reading did not say: what
	// tells the time a merge queue candidate waited for the forge to start its
	// checks apart from the time they ran (readmodel's mergequeuesteps.go).
	StartedAt time.Time `json:"started_at,omitzero"`
}

// CountsFor reports whether this wait's result is evidence for the candidate
// commit under the required checks now configured and the workflow digest the
// forge now gives for that commit, and says why not when it is not. It counts
// only when the wait ended with every check passing, the commit is exactly the
// candidate, the checks recorded are exactly the required set and each passed
// on that commit, and the workflow digest recorded is the one still current. A
// change to the candidate, to the required set or to the workflow files
// therefore withdraws it, and so does a result read for any other commit.
func (e *CIWaitEnd) CountsFor(candidate string, required []string, workflowDigest string) (bool, string) {
	candidate = strings.ToLower(strings.TrimSpace(candidate))
	switch {
	case e == nil:
		return false, "no result was read from the forge"
	case !e.Passed:
		return false, "the wait did not end with every required check passing"
	case candidate == "" || strings.ToLower(strings.TrimSpace(e.Commit)) != candidate:
		return false, "the result was read for a commit other than the candidate"
	case strings.TrimSpace(e.WorkflowDigest) == "":
		return false, "no digest of the workflow files was recorded with it"
	case e.WorkflowDigest != workflowDigest:
		return false, "the workflow files changed after the result was read"
	}
	want := map[string]bool{}
	for _, name := range required {
		want[strings.TrimSpace(name)] = true
	}
	got := map[string]bool{}
	for _, check := range e.Checks {
		if check.Result != "passed" || strings.ToLower(strings.TrimSpace(check.Commit)) != candidate {
			return false, fmt.Sprintf("%s did not pass on the candidate commit", check.Name)
		}
		got[strings.TrimSpace(check.Name)] = true
	}
	if len(want) == 0 || len(want) != len(got) {
		return false, "the required checks changed after the result was read"
	}
	for name := range want {
		if !got[name] {
			return false, "the required checks changed after the result was read"
		}
	}
	return true, ""
}

// CIWaitLate is a required-check result the forge gave for a commit after the
// run had stopped waiting for it.
type CIWaitLate struct {
	At time.Time `json:"at"`
	// Passed is true where every required check passed on the commit.
	Passed bool `json:"passed"`
	// Says is what the forge answered, in a sentence a person reads.
	Says string `json:"says"`
}

// TrackerPause is a run parked because the tracker would not answer the read it
// makes at a gate boundary, for the whole of that boundary's recovery window. It
// is recorded before the run returns, for the reason a dependency pause is: the
// park has to survive the process, so a later invocation can tell a run that is
// waiting from one that was interrupted, and resume it rather than start a
// second attempt at the same item.
//
// It is a separate pause from the dependency one because what is being waited on
// differs. A dependency pause knows what the item waits for and is lifted by that
// work finishing; this is a run that could not find out, and is lifted by the
// tracker answering. Failing the run instead is what ended three runs in two
// days, two of them holding work a reviewer had already approved or a developer
// had already written.
type TrackerPause struct {
	// Boundary names the tracker call that went unanswered — a gate's read, by
	// its RetryDependencyRead-style name, or RetryTrackerWrite for a write the
	// run waits on in its own process — so the record says which this was.
	Boundary string `json:"boundary"`
	// Attempts and WaitedSeconds are what the window was spent on, carried here
	// rather than derived from the retries so a reader of the park sees what it
	// cost without walking the run's whole retry log.
	Attempts      int   `json:"attempts"`
	WaitedSeconds int64 `json:"waited_seconds"`
	// Failure is the last thing the tracker said, bounded like every other
	// recorded failure. It is what tells a person reading the park whether the
	// store was contended or broken.
	Failure string `json:"failure,omitempty"`
}

// Waited is how long the run spent asking before it parked.
func (t TrackerPause) Waited() time.Duration {
	return time.Duration(t.WaitedSeconds) * time.Second
}

// Summary names what the run is waiting for, in one line, for a reader who needs
// to know what to look at rather than the whole retry log.
func (t TrackerPause) Summary() string {
	summary := fmt.Sprintf("the tracker did not answer while %s: %d attempt(s) over %s",
		t.Boundary, t.Attempts, t.Waited().Round(time.Second))
	if strings.TrimSpace(t.Failure) != "" {
		summary += "; last failure: " + t.Failure
	}
	return summary
}

// Validate rejects a recorded park that cannot say what went unanswered. A park
// nobody can name the boundary of is one nobody can tell from a run that simply
// stopped, which is the whole thing this records against.
func (t TrackerPause) Validate() error {
	var problems []error
	if strings.TrimSpace(t.Boundary) == "" {
		problems = append(problems, errors.New("boundary is required"))
	}
	if t.Attempts <= 0 {
		problems = append(problems, errors.New("attempts must name at least one attempt that was made"))
	}
	if t.WaitedSeconds < 0 {
		problems = append(problems, errors.New("waited_seconds cannot be negative"))
	}
	if len(t.Failure) > MaxRetryFailureBytes {
		problems = append(problems, fmt.Errorf("failure is %d bytes, which exceeds the %d byte bound", len(t.Failure), MaxRetryFailureBytes))
	}
	return errors.Join(problems...)
}

// SpendWait is a run, in team mode, waiting for the shared remote to take the
// record of a review round it has made (SpendNotSharedError). The round is not
// charged until the remote has it, so the run asks again every minute and goes on
// only once it does; this is what says so, since nothing else about the run
// changes while it waits and it would read as one that is working.
//
// It is written on every refused try and cleared when one succeeds. The run
// keeps its developer slot and its process throughout, so it is no pause. The
// wait stays on the record when a process dies mid-wait, and a process that takes
// the run up again and is refused again adds to it, keeping the time of the
// first refusal and the count so far (noteSpendWait).
type SpendWait struct {
	// Since is when the first try was refused.
	Since time.Time `json:"since"`
	// Tries is how many times the remote has refused the record, counting the
	// latest.
	Tries int `json:"tries"`
	// Failure is the last thing the remote said, bounded like every recorded failure.
	Failure string `json:"failure,omitempty"`
}

// Waited is how long the run has been waiting.
func (w SpendWait) Waited(now time.Time) time.Duration {
	if now.Before(w.Since) {
		return 0
	}
	return now.Sub(w.Since)
}

// Summary says what the run is waiting for, in one line a person reads: what the
// remote has not taken, since when, and how many tries have been refused.
func (w SpendWait) Summary() string {
	summary := fmt.Sprintf("the shared remote has not taken this run's review round: waiting since %s, %d tries so far, asking again every minute",
		w.Since.Local().Format(personTime), w.Tries)
	if strings.TrimSpace(w.Failure) != "" {
		summary += "; last answer: " + w.Failure
	}
	return summary
}

// Validate rejects a wait that cannot say when it began or that no try was
// refused for.
func (w SpendWait) Validate() error {
	var problems []error
	if w.Since.IsZero() {
		problems = append(problems, errors.New("since is required"))
	}
	if w.Tries <= 0 {
		problems = append(problems, errors.New("tries must name at least one refused try"))
	}
	if len(w.Failure) > MaxRetryFailureBytes {
		problems = append(problems, fmt.Errorf("failure is %d bytes, which exceeds the %d byte bound", len(w.Failure), MaxRetryFailureBytes))
	}
	return errors.Join(problems...)
}

// RedeployStop is a run the watch session hosting it stopped so that the
// session could restart into a build deployed over it: when, at which phase, how
// long the session had drained before it gave up waiting, and which session did
// it. The phase is recorded rather than read off the run because it is what the
// continuation is owed — a developer attempt in the same session, or the gate
// from its checks — and the bound is recorded because it is what a reader asks
// first about a run the harness stopped on its own clock.
type RedeployStop struct {
	At    time.Time `json:"at"`
	Phase Phase     `json:"phase"`
	// Bound is the drain limit that ran out, in seconds. It is the configured
	// execution.redeploy_drain_limit as the session read it.
	BoundSeconds int64 `json:"bound_seconds"`
	// SessionID is the watch session that stopped the run, so the run's record
	// and the watch log can be read against each other.
	SessionID string `json:"session_id,omitempty"`
	// Checks is what the stop did to the run's checks, recorded for a run
	// stopped at its checks, so the run picked back up can say which check the
	// restart waited for and which it had not started rather than calling every
	// unfinished check one that runs again. It is absent on a stop at any other
	// phase, and on one a build from before it was recorded made.
	Checks *RedeployStopChecks `json:"checks,omitempty"`
	// CutOff is a step the harness had started that the stop cut off part-way,
	// in the words the step failed with: a tracker write, or a Git command, killed
	// as the restart stopped the run. It is empty where the run stopped between
	// steps, or where the step it was in was let finish first. Either way the
	// stop is the restart's and not that step failing, so it charges nothing and
	// the run is taken up again from its phase.
	CutOff string `json:"cut_off,omitempty"`
	// ProcessStop is set where the stop was not a move onto a new build but the
	// process carrying the run being asked to stop — `yoyo stop`, Ctrl-C, or a
	// signal from outside — and names the signal. The run is owed the same
	// continuation either way, by the next session started; BoundSeconds is zero
	// on such a stop, because nothing drained.
	ProcessStop string `json:"process_stop,omitempty"`
}

// MaxRedeployCutOffBytes bounds RedeployStop.CutOff.
const MaxRedeployCutOffBytes = 1024

// maxProcessStopBytes bounds RedeployStop.ProcessStop, which is a signal's name.
const maxProcessStopBytes = 256

// ForProcessStop reports a stop made because the process carrying the run was
// asked to stop, rather than for a move onto a new build.
func (r RedeployStop) ForProcessStop() bool {
	return r.ProcessStop != ""
}

// Says is the stop as one clause in plain words: what stopped the run, at
// which phase, and when, in the operator's local time.
func (r RedeployStop) Says() string {
	if r.ForProcessStop() {
		return fmt.Sprintf("stopped for a restart at its %s phase at %s, because the process carrying it was asked to stop (%s) by `yoyo stop` or from outside",
			r.Phase, LocalStamp(r.At), r.ProcessStop)
	}
	return fmt.Sprintf("stopped at its %s phase at %s to restart into a newly deployed build, after its session had waited %s for it",
		r.Phase, LocalStamp(r.At), r.Bound())
}

// RedeployStopChecks is what a stop at a run's checks did to them. A check in
// none of its fields was either passed, and is kept (KeptChecks), or had not
// started when the run stopped.
type RedeployStopChecks struct {
	// WaitedFor is the check that was running when the session's drain bound
	// ran out and that it let finish before the run stopped.
	WaitedFor string `json:"waited_for,omitempty"`
	// CutShort is a check still running when the run was stopped, as one still
	// going past the time a restart waits for it is, which runs again from its
	// start when the run is picked back up.
	CutShort string `json:"cut_short,omitempty"`
	// CouldNotRun is each check that ran before the stop and said it could not
	// run at all; it is not kept, so it runs again.
	CouldNotRun []string `json:"could_not_run,omitempty"`
}

// Bound is the drain limit that ran out.
func (r RedeployStop) Bound() time.Duration {
	return time.Duration(r.BoundSeconds) * time.Second
}

// Validate rejects a recorded stop that cannot say what the run is owed: a stop
// with no moment is one nothing can age, and one with no phase is one nothing
// knows how to continue.
func (r RedeployStop) Validate() error {
	var problems []error
	if r.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	if !r.Phase.Valid() {
		problems = append(problems, UnknownValueError{Field: "phase", Value: string(r.Phase)})
	}
	if r.BoundSeconds < 0 {
		problems = append(problems, fmt.Errorf("bound_seconds is %d, which is not a duration", r.BoundSeconds))
	}
	if len(r.CutOff) > MaxRedeployCutOffBytes {
		problems = append(problems, fmt.Errorf("cut_off is %d bytes, which exceeds the %d byte bound", len(r.CutOff), MaxRedeployCutOffBytes))
	}
	if len(r.ProcessStop) > maxProcessStopBytes {
		problems = append(problems, fmt.Errorf("process_stop is %d bytes, which exceeds the %d byte bound", len(r.ProcessStop), maxProcessStopBytes))
	}
	// The session is named by its identifier and nothing longer, so the field is
	// structured rather than free text a record would have to bound.
	if r.SessionID != "" {
		if err := domain.ValidateIdentifier("session_id", r.SessionID); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

// MaxRepairContinuations bounds how many granted continuations one run's record
// may carry. What actually bounds them is the item's per-item grant cap, which
// refuses long before this; this is the record's own bound, so a budget somebody
// configured absurdly cannot grow a state file without limit.
const MaxRepairContinuations = 16

// RepairContinuation is one carried-out repair grant that re-entered this run's
// repair loop after it had already stopped. It is the run's half of a triage
// decision the item's durable counters record the other half of: the counters
// say what the development manager granted the item and whether the round cap
// cut it, and this says what was actually done with that grant here — how many
// attempts this run may now make, and the reasoning the harness was given when
// it was asked to continue.
//
// The blocker it superseded travels with it. Re-entry clears the run's standing
// blocker, because a run that is going again has not stopped and the docket,
// `yoyo status`, and reconciliation all read that field as the fact that it has;
// keeping the words here is what stops the clearing losing the evidence of what
// the run was stopped for.
type RepairContinuation struct {
	// GrantedAttempts is what this continuation added to the run's repair budget,
	// out of the rounds the item's record says triage granted it. Summed across
	// every run of one item it is what says how much of that grant has been
	// carried out, which is what stops one decision being acted on twice.
	GrantedAttempts int `json:"granted_attempts"`
	// DispatchPending says the continuation is recorded but the pipeline has not
	// yet confirmed its acceptance. The grant and attempt are already charged;
	// a later pass recovers this transition in its existing slot once no process
	// holds the run.
	DispatchPending bool `json:"dispatch_pending,omitempty"`
	// SuccessNotePending is independent of dispatch: the continuation is recorded,
	// but its success note on the work item has not been confirmed. A later note
	// delivery pass retries it even after the pipeline has finished the run.
	SuccessNotePending bool `json:"success_note_pending,omitempty"`
	// Reason is the development manager's triage reasoning as the harness was
	// given it, which is why this run is going again. A continuation nobody can
	// account for is exactly the work that looks like it is happening behind
	// somebody's back.
	Reason      string    `json:"reason"`
	ContinuedAt time.Time `json:"continued_at"`
	// SupersededBlocker is the durable blocker this re-entry cleared, in the
	// words it was recorded in. It is absent on a re-entry that carried none,
	// such as a check-stage timeout.
	SupersededBlocker string `json:"superseded_blocker,omitempty"`
	// SupersededCheckFailure keeps the failure this continuation was handed,
	// including any earlier local promotion. It is history, not current check,
	// review, promotion, or cleanup credit for the continued change.
	SupersededCheckFailure *CheckFailure `json:"superseded_check_failure,omitempty"`
	// Returned says the round this continuation bought was environmentally
	// refused, so the grant it came out of was never actually spent on anything.
	// It is what keeps the attempts still counting toward this run's own budget —
	// the run did spend an attempt slot on the refusal — while leaving the item's
	// grant where it was, which is the two different questions the same number
	// answered before: what this run may still do, and what triage has already
	// handed the item. See environmental.go.
	Returned bool `json:"returned,omitempty"`
	// Stall says this continuation resumed the step the harness stopped, without
	// returning a new failure to its developer. Earlier repair input and the
	// attempt already charged survive; continuing that attempt is not counted
	// against the run, and this is what accounts for a record carrying a
	// continuation with no attempt beside it — which without it reads as a
	// counter somebody forgot to move. A decided continuation consumes its grant;
	// a ByHarness continuation grants and consumes none.
	Stall bool `json:"stall,omitempty"`
	// CheckStage says a decided repair continued checks the stage bound stopped.
	// The developer already finished, so this continuation counts no attempt.
	CheckStage bool `json:"check_stage,omitempty"`
	// ByHarness says nobody decided this continuation: it is the harness carrying
	// on a first silent-stream stall itself, which it does at most
	// MaxHarnessStallContinuations times for one run. It spends no grant, so it
	// records none, and it is always a stall.
	ByHarness bool `json:"by_harness,omitempty"`
	// RecoveryRequest names the request of the harness's own, made through
	// run.recover while the development manager was unavailable, that this
	// continuation carries out (HarnessContinueOutstanding). That request is
	// already counted as the harness's one act on the stop, so this
	// continuation is not counted again (ActsOnStops). Empty on a continuation
	// of a silent session.
	RecoveryRequest string `json:"recovery_request,omitempty"`
	// FreshSession says this decided repair starts a fresh developer session on
	// the preserved change, because the run recorded none to re-enter, and is why
	// it recorded none. Empty on every continuation that re-enters a session. It
	// costs the grant exactly what a re-entered session does.
	FreshSession string `json:"fresh_session,omitempty"`
	// KeptChange is what the developer is told this repair answers, on a decided
	// repair of a run that stopped while its developer was still working, before
	// any check or review judged its change, with the change kept
	// (State.KeptChangeUnjudged): the stop's step and reason, since nothing was
	// handed back. Empty on every other continuation. It counts one attempt,
	// as any repair does.
	KeptChange string `json:"kept_change,omitempty"`
}

// Validate reports every contract violation in the recorded continuation at once.
func (c RepairContinuation) Validate() error {
	var problems []error
	if c.DispatchPending && c.ByHarness {
		problems = append(problems, errors.New("a pending repair dispatch belongs to a decided continuation, not a harness grant"))
	}
	if c.SuccessNotePending && c.ByHarness {
		problems = append(problems, errors.New("a pending repair success note belongs to a decided continuation, not a harness grant"))
	}
	if c.CheckStage && (c.Stall || c.ByHarness) {
		problems = append(problems, errors.New("a decided check-stage continuation is neither a stall nor a harness grant"))
	}
	if c.FreshSession != "" && (c.Stall || c.CheckStage || c.ByHarness) {
		problems = append(problems, errors.New("a fresh developer session belongs to a decided repair handed back to a developer, not to a stall, a check-stage continuation, or a harness grant"))
	}
	if c.RecoveryRequest != "" && (!c.ByHarness || !ValidRecoveryRequestID(c.RecoveryRequest)) {
		problems = append(problems, errors.New("recovery_request names a request of the harness's own by a plain identifier, on a continuation the harness made"))
	}
	if c.KeptChange != "" && (c.Stall || c.CheckStage || c.ByHarness) {
		problems = append(problems, errors.New("a kept change handed back with its stop belongs to a decided repair, not to a stall, a check-stage continuation, or a harness grant"))
	}
	if len(c.KeptChange) > MaxSelectionReasonBytes {
		problems = append(problems, fmt.Errorf("kept_change is %d bytes, which exceeds the %d byte bound", len(c.KeptChange), MaxSelectionReasonBytes))
	}
	if len(c.FreshSession) > MaxSelectionReasonBytes {
		problems = append(problems, fmt.Errorf("fresh_session is %d bytes, which exceeds the %d byte bound", len(c.FreshSession), MaxSelectionReasonBytes))
	}

	switch {
	case c.ByHarness && (!c.Stall || c.GrantedAttempts != 0):
		problems = append(problems, errors.New("a continuation the harness made itself carries on a stall and grants no repair attempt"))
	case !c.ByHarness && c.GrantedAttempts < 1:
		problems = append(problems, errors.New("a continuation grants at least one repair attempt"))
	}
	if strings.TrimSpace(c.Reason) == "" {
		problems = append(problems, errors.New("the triage reasoning this run was continued on is required"))
	}
	if len(c.Reason) > MaxSelectionReasonBytes {
		problems = append(problems, fmt.Errorf("reason is %d bytes, which exceeds the %d byte bound", len(c.Reason), MaxSelectionReasonBytes))
	}
	if c.ContinuedAt.IsZero() {
		problems = append(problems, errors.New("continued_at is required"))
	}
	if len(c.SupersededBlocker) > MaxBlockerBytes {
		problems = append(problems, fmt.Errorf("superseded_blocker is %d bytes, which exceeds the %d byte bound", len(c.SupersededBlocker), MaxBlockerBytes))
	}
	if c.SupersededCheckFailure != nil {
		if err := c.SupersededCheckFailure.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("superseded_check_failure: %w", err))
		}
	}
	return errors.Join(problems...)
}

// The boundaries a run can meet a recoverable failure at, named here rather than
// where each one is retried so the record speaks one vocabulary. Each is a place
// a network drop killed a run outright before yoyodyne-ifd.264, and each stands
// for one recovery window: a run that spent its whole window pushing a branch
// still gets a fresh one at the merge, because the two are different failures
// however alike they read.
//
// The provider's is deliberately one boundary rather than two. The developer and
// the reviewer share the relaunch budget already, for the reason stated on
// TransientRelaunches, and a recovery window they did not share would let a run
// alternating between them absorb twice what one boundary is worth.
const (
	RetryPublishBranch      = "publishing the run branch"
	RetryOpenPullRequest    = "opening the pull request"
	RetryRepublishBranch    = "republishing the replayed run branch"
	RetryRemoteTarget       = "reading the remote target branch"
	RetryMerge              = "merging the pull request"
	RetryMergeConfirmation  = "confirming the merge"
	RetryDeleteRemoteBranch = "deleting the merged remote branch"
	RetryCatchUpTarget      = "catching the local target branch up"
	RetryProviderInvocation = "invoking the provider"
	// RetryTrackerWrite covers the writes a finishing run makes to the tracker —
	// the outcome recorded on the item, the closure, and the price — and the
	// claim a run starts with, which is the same store reached the same way. They are one
	// boundary rather than three for the reason the remote target's three call
	// sites are one: they are the same store reached the same way within one
	// step, and a `bd` that could not be run for one of them could not be run for
	// the next. A transient failure there recorded finished, integrated work as a
	// failed run, which is the same loss the forge boundaries carried and is why
	// the product manager joined them to this item's set.
	RetryTrackerWrite = "writing to the tracker"
	// RetryTracker is the same boundary met from a conversation rather than from
	// a run: every call a role's conversation makes to the tracker, the reads
	// that gate its writes and the writes themselves. It is one boundary rather
	// than a read and a write one for the reason the run's three writes are one —
	// a `bd` that could not be run for the read could not be run for the write —
	// and for one more: a write that spent the window is read back afterwards
	// under a context nothing can cancel, and that read has to find the window
	// already spent rather than a fresh one to wait out. It is recorded on the
	// conversation's event log rather than on a run's state, since a
	// conversation has no run, and it is named here so the record speaks one
	// vocabulary wherever a wait was taken.
	RetryTracker = "reaching the tracker"
	// RetryDependencyRead is the tracker read a run makes at each of its gate
	// boundaries to find out what its work item waits on: before the claim or the
	// resume, at the start of every repair round, and once more before the
	// promotion. It is a boundary of its own rather than part of the write above
	// because it is met at a different moment and by a different kind of run — the
	// writes are what a finishing run makes, and this is what a run that is still
	// working asks before it may take another step.
	//
	// It is one boundary rather than three call sites for the reason the tracker
	// writes are one: the same store reached the same way, where a `bd` that could
	// not be run for the round's read could not be run for the promotion's either.
	// Three runs died on it in two days — yoyodyne-ifd.436.4 with its change
	// already approved, yoyodyne-ifd.117.1 with its files already lifted — each on
	// one `bd show` that timed out under load and would have answered on the next
	// attempt.
	RetryDependencyRead = "reading what this item waits on"
	// RetryTrackerExport is the tracker's export a run's worktree is given before
	// its developer starts. It is a boundary of its own rather than one of the
	// tracker's above because it is a different command met at a different step —
	// the whole store read out, while the worktree is being prepared — and a run
	// that spent its window here has a window left for the writes it finishes
	// with. Asking again is safe where asking a write again is not: the export
	// writes nothing to the store, and its copy is published only whole
	// (gitworktree.ErrExportsUnprepared).
	RetryTrackerExport = "exporting the tracker for the run's worktree"
	// RetryCheckout is the checkout a run that has no developer cuts for itself —
	// a document's publication, or a pinned outside file brought in. It is not
	// waited out on the recovery window: a failure there that usually passes, such
	// as the tracker's export stopped at its time limit or a network that dropped,
	// is tried once more, and a second failure stops the run as the first one
	// used to (onceMore in the orchestrator). Asking again is safe because the
	// creation is asked with ResumeCreation and adopts a worktree the first
	// attempt left unchanged at its base.
	RetryCheckout = "preparing the run's checkout"
	// RetryReplay is an approved change's replay onto a moved target that the
	// harness stopped on its own budget, with the worktree put back on its
	// branch (gitworktree.ErrReplayKilled). It is not a transport failure and is
	// not waited out on the recovery window: the run asks again a fixed number
	// of times on a growing budget (replayKilledRetries in the orchestrator),
	// and records each wait here so the run's record says the replay was
	// retried rather than only that it finally stopped.
	RetryReplay = "replaying the change onto the moved target"
)

// MaxRetries bounds how many recoverable failures one run records. The window
// and the interval cap already bound them to about twenty per boundary, so this
// is a backstop against a boundary retried in a loop nobody meant to write
// rather than a budget: a run that reaches it has stopped being a run whose
// record anybody can read.
const MaxRetries = 256

// MaxRetryFailureBytes bounds what one retry keeps of the failure it waited out.
// It is the message that says why, not the record of the failure itself — the
// run's event stream carries that whole — and a hundred of these in one state
// file is what the bound exists for.
const MaxRetryFailureBytes = 512

// Retry is one recoverable failure a run waited out and asked again. It is the
// evidence half of the operator's rule: a retry nobody can see is a run that
// looks like it simply took longer, and the reason four runs' worth of lost work
// took a day to diagnose is that nothing anywhere said a connection had been
// reset.
type Retry struct {
	// Boundary is where the failure happened, from the vocabulary above.
	Boundary string `json:"boundary"`
	// Attempt is which retry at that boundary this was, counted from 1. It is
	// what the interval was derived from, so a reader can check the backoff
	// against the record rather than believing it.
	Attempt int `json:"attempt"`
	// DelaySeconds is how long the run waited before asking again. It is recorded
	// rather than recomputed because the series is the harness's and may change,
	// and a record that had to be read against the build that wrote it is not a
	// record.
	DelaySeconds int64 `json:"delay_seconds"`
	// At is when the failure was met, which is also when the wait was committed.
	At time.Time `json:"at"`
	// Failure is what failed, bounded. It is the provider's or the forge's own
	// words rather than a class the harness assigned, because which of them it
	// was is exactly what somebody reading a run afterwards wants.
	Failure string `json:"failure"`
	// LeaseGivenBack says the wait was taken with the target branch's promotion
	// lease given back, because waiting it holding the lease would have taken the
	// promotion's waits under the lease past their fifteen-minute bound; the lease
	// was taken again before the boundary was asked again.
	LeaseGivenBack bool `json:"lease_given_back,omitempty"`
}

// Delay is the recorded wait as a duration.
func (r Retry) Delay() time.Duration {
	return time.Duration(r.DelaySeconds) * time.Second
}

// Validate reports every contract violation in one recorded retry at once.
func (r Retry) Validate() error {
	var problems []error
	if strings.TrimSpace(r.Boundary) == "" {
		problems = append(problems, errors.New("the boundary a retry happened at is required"))
	}
	if r.Attempt < 1 {
		problems = append(problems, errors.New("attempt is counted from 1"))
	}
	if r.DelaySeconds < 0 {
		problems = append(problems, errors.New("delay_seconds cannot be negative"))
	}
	if r.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	if len(r.Failure) > MaxRetryFailureBytes {
		problems = append(problems, fmt.Errorf("failure is %d bytes, which exceeds the %d byte bound", len(r.Failure), MaxRetryFailureBytes))
	}
	return errors.Join(problems...)
}

// MaxGitLocks bounds how many Git lock decisions one run records. A run meets
// one after a Git process the harness killed; this is a backstop against a
// checkout that keeps gaining locks, not a budget.
const MaxGitLocks = 64

// MaxGitLockWhyBytes bounds one recorded reason. It is the harness's own
// sentence naming the file and, for a lock left alone, the process using it.
const MaxGitLockWhyBytes = 1 << 10

// GitLock is one Git lock file the harness found in a run's checkout before
// writing there, and what it did about it (gitworktree.GitLockClearing).
type GitLock struct {
	// Path is the lock file.
	Path string `json:"path"`
	// Removed says the harness removed it; false is a lock it left alone.
	Removed bool `json:"removed,omitempty"`
	// Why is the harness's reason in plain words.
	Why string    `json:"why"`
	At  time.Time `json:"at"`
}

// Validate reports every contract violation in one recorded lock at once.
func (l GitLock) Validate() error {
	var problems []error
	if strings.TrimSpace(l.Path) == "" {
		problems = append(problems, errors.New("path is required"))
	}
	if strings.TrimSpace(l.Why) == "" {
		problems = append(problems, errors.New("why is required"))
	}
	if len(l.Why) > MaxGitLockWhyBytes {
		problems = append(problems, fmt.Errorf("why is %d bytes, which exceeds the %d byte bound", len(l.Why), MaxGitLockWhyBytes))
	}
	if l.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	return errors.Join(problems...)
}

// Integration is the durable evidence of a completed promotion: exactly which
// commit the harness created and which commit the target moved from and to.
type Integration struct {
	TargetBranch         string `json:"target_branch"`
	SourceCommit         string `json:"source_commit"`
	TargetCommit         string `json:"target_commit"`
	PreviousTargetCommit string `json:"previous_target_commit"`
	// ThroughPullRequest records a promotion onto a target branch the forge
	// protects, which never moves the local target: the change lands only by the
	// forge merging its pull request, and TargetCommit names the commit being
	// landed rather than where the local target stands. Absent is a local
	// promotion, which every run recorded before this was.
	ThroughPullRequest bool `json:"through_pull_request,omitempty"`
	// LandedWith is every other merge queue entry that landed in the same
	// candidate as this run's change, in the order the candidate applied them.
	// Absent is a change that landed alone, which every run recorded before this
	// was.
	LandedWith []IntegrationLandedWith `json:"landed_with,omitempty"`
}

// IntegrationLandedWith is another change that landed in the same merge queue
// candidate: its queue entry, its run, and its work item.
type IntegrationLandedWith struct {
	EntryID    string `json:"entry_id"`
	RunID      string `json:"run_id"`
	WorkItemID string `json:"work_item_id"`
}

// Same reports two integrations recording the same promotion.
func (i Integration) Same(other Integration) bool {
	return i.TargetBranch == other.TargetBranch && i.SourceCommit == other.SourceCommit && i.TargetCommit == other.TargetCommit &&
		i.PreviousTargetCommit == other.PreviousTargetCommit && i.ThroughPullRequest == other.ThroughPullRequest && slices.Equal(i.LandedWith, other.LandedWith)
}

// ReconcileStep names the settlement whose refusal is recorded on a run.
type ReconcileStep string

const (
	ReconcileRun         ReconcileStep = "run"
	ReconcilePublication ReconcileStep = "publication"
	ReconcileRecovery    ReconcileStep = "publication-recovery"
	ReconcileRefresh     ReconcileStep = "publication-refresh"
	ReconcileBranch      ReconcileStep = "branch"
	ReconcileWorktree    ReconcileStep = "worktree"
	ReconcileSuperseded  ReconcileStep = "superseded-publication"
	ReconcileRedTarget   ReconcileStep = "red-target"
	ReconcileEscalation  ReconcileStep = "escalation"
)

var reconcileSteps = []ReconcileStep{ReconcileRun, ReconcilePublication, ReconcileRecovery, ReconcileRefresh, ReconcileBranch, ReconcileWorktree, ReconcileSuperseded, ReconcileRedTarget, ReconcileEscalation}

// RecordReconcileProblem uses the same bound and cut marker as the nested
// durable finding, so comparing a repeated refusal is stable after a save.
func RecordReconcileProblem(problem string) string {
	return boundRecordedText(problem, MaxBlockerBytes, truncatedNote(MaxBlockerBytes))
}

// ReconcileFinding is a settlement this run could not make. Pending means its
// note still needs delivery to the work item. Resolved keeps the completed
// operation distinct from delivery and clearing that still need retrying.
// Separate steps keep one refusal from replacing another on the same run.
type ReconcileFinding struct {
	Step     ReconcileStep `json:"step"`
	Problem  string        `json:"problem"`
	Pending  bool          `json:"pending,omitempty"`
	Resolved bool          `json:"resolved,omitempty"`
}

type State struct {
	Document *DocumentPublication `json:"document,omitempty"`
	// OutsideFile is set on a run that brings a pinned outside file in. See
	// OutsideFileLanding.
	OutsideFile *OutsideFileLanding `json:"outside_file,omitempty"`
	// Headers is set on the weekly header landing. See HeaderLanding.
	Headers *HeaderLanding `json:"headers,omitempty"`
	// DocumentRetry is what a document run stopped by something that judged
	// nothing says about the attempt after it. See DocumentRetry.
	DocumentRetry *DocumentRetry `json:"document_retry,omitempty"`
	// DocumentDecision is the development manager's retry or retirement of a
	// document run that stopped. See DocumentDecision.
	DocumentDecision *DocumentDecision `json:"document_decision,omitempty"`
	// SchedulingWaitClearFailure is the clearing of the reason the scheduler
	// kept on the item for why it had not started, which the run's start could
	// not write: the run went ahead, and reconcile retries the write once the
	// run's lease is free. SchedulingWaitClearAt is when the start tried, so the
	// retry leaves alone a reason a later pass recorded after it.
	SchedulingWaitClearAt      *time.Time `json:"scheduling_wait_clear_at,omitempty"`
	SchedulingWaitClearFailure string     `json:"scheduling_wait_clear_failure,omitempty"`
	// MergeQueueNoteOwed is the note saying the run's approved change was
	// admitted to the merge queue, where the run could not write it on the item.
	// The change waits in the queue all the same; reconcile writes the note. See
	// MergeQueueNoteOwed.
	MergeQueueNoteOwed *MergeQueueNoteOwed `json:"merge_queue_note_owed,omitempty"`
	// Retirement ends obsolete work without removing its branch or checkout.
	Retirement    *RunRetirement `json:"retirement,omitempty"`
	SchemaVersion int            `json:"schema_version"`
	// Revision is how many narrow updates (Store.Update, runupdate.go) the
	// record has taken. A whole save carries the revision its copy was read at
	// and is refused once the stored one has moved, so a copy read before
	// another writer changed the record never overwrites that change. Absent is
	// a record no narrow update has touched.
	Revision     uint64           `json:"revision,omitempty"`
	RunID        string           `json:"run_id"`
	ProductID    domain.ProductID `json:"product_id"`
	RepositoryID string           `json:"repository_id"`
	WorkItemID   string           `json:"work_item_id"`
	// WorkItemTitle is what the item is called, written with the run because the
	// claim is where the harness has the tracker's answer in hand and everything
	// reading the record afterwards does not. It is what lets a surface name the
	// work in words a person reads rather than in an identifier they would have to
	// resolve, and it is a copy rather than a reference on purpose: the record says
	// what the item was called when the run started, which is what an account of
	// that run should say however the item is renamed later. Absent means nothing
	// recorded a title, which is what every run written before this did.
	WorkItemTitle string `json:"work_item_title,omitempty"`
	// WorkItemLabels is the tracker's labels on the item, written with the run
	// for the reason the title is: the claim is where the harness has the
	// tracker's answer in hand, and what reads the record afterwards reads only
	// the record. It is what lets the standing status say which developer slot a
	// run occupies — a slot that prefers a label holds the runs over work carrying
	// it — without asking the tracker, and it is a copy on purpose: the record says
	// what the item carried when the run started, which is what it was pulled as.
	// Absent means nothing recorded labels, which is what every run written before
	// this did, and such a run reads as one over unlabelled work.
	WorkItemLabels []string `json:"work_item_labels,omitempty"`
	// WorkItemClaimedAt is when this run took its work item, and is absent on a
	// run that never got that far.
	//
	// It is here because the claim is the first thing a run changes outside
	// itself, and until yoyodyne-ifd.338 nothing recorded which side of it a run
	// died on. A run that fails after claiming leaves a branch, a worktree, and an
	// item it holds; a run that fails before claiming leaves none of those, so
	// every rule the harness uses to decide that a failure is worth somebody's
	// attention — a durable blocker, a preserved change — reads it as nothing
	// having happened. Twenty-nine dispatches of yoyodyne-ifd.285 died at the
	// claim in twenty hours and not one of them reached a surface anybody reads.
	//
	// Absent means nothing recorded a claim, which is what every run written
	// before this did as well as every run that really never claimed. That
	// ambiguity is why it is only ever asked where the death happens, and never by
	// the scan that walks the recorded history; see orchestrator.unstartedRun.
	WorkItemClaimedAt *time.Time `json:"work_item_claimed_at,omitempty"`
	// Selection is why the harness is running this item: who chose it and on
	// what grounds. It is written when the run is reserved and never rewritten.
	// Absent means nothing accounted for the choice, which is not the same as a
	// choice with no reason and is reported as such.
	Selection *Selection `json:"selection,omitempty"`
	// Routing is the developer slot the run occupies, the endpoint pairs it was
	// pinned to, and the logical operations, attempts, and endpoint switches made
	// under them. It changes only through Store.UpdateRouting; see routing.go.
	// Absent is a run recorded before routing existed, whose slot and switch
	// history are unknown rather than empty.
	Routing *RunRouting `json:"routing,omitempty"`
	// SlotMoveRecorded is when the move to another developer slot the routing
	// records (RoutedSlot.MovedFrom, at its RecordedAt) was written into the
	// run's event log, so each move is said there once, by the process that
	// next takes the run up.
	SlotMoveRecorded *time.Time `json:"slot_move_recorded,omitempty"`
	// LiftedCommit is the commit of an earlier run's preserved branch this run
	// was started from, where its selection asked for one and the lift was made:
	// what that branch carried past the target was applied to this run's worktree
	// before its developer was invoked. It is absent on every other run.
	LiftedCommit string `json:"lifted_commit,omitempty"`
	// LiftConflicts names the files the lift left with conflict markers, where
	// the lifted change conflicted with the target: the change was brought in
	// anyway and the developer is told to resolve them. It is absent on a lift
	// that applied cleanly and on every run that lifted nothing.
	LiftConflicts []string `json:"lift_conflicts,omitempty"`
	// LiftSkipped is why this run started from the target branch alone although
	// its selection named a kept change to start from (LiftSkip). It is absent
	// on a run that lifted its change and on every run selected to lift none.
	LiftSkipped LiftSkip       `json:"lift_skipped,omitempty"`
	Backend     domain.Backend `json:"backend"`
	// AccountAlias is the provider account this run's agents ran under, named by
	// the alias the configuration gives it. It is written when the run is reserved
	// and never rewritten, because it is a fact about what was spent rather than
	// about what is configured now: one account is what the harness runs today, so
	// what this buys is that every record already says which — and the day there
	// is a second account, nothing written before it has to be guessed at.
	//
	// Absent means nothing recorded an account, which is what every run written
	// before this did.
	AccountAlias string `json:"account_alias,omitempty"`
	// ConfigRevision identifies the configuration in force when this run was
	// started: a digest of every effective value, so two runs carrying one
	// revision were configured identically and a run whose configuration was
	// edited under it is distinguishable from one that was not. Like the account,
	// it is written once and never rewritten — a run resumed by a later process
	// keeps the revision it was set up under, which is what makes it evidence
	// about this run rather than a reading of whatever the file says now.
	//
	// Absent means nothing recorded a configuration, which is what every run
	// written before this did.
	ConfigRevision string `json:"config_revision,omitempty"`
	// Build is the repository revision the harness binary that reserved this run
	// was built from. It is written with the account and the configuration and
	// never rewritten, for the same reason and for one of its own: a run picked up
	// again by a later process still says which build started it, which is what an
	// account of what that run did has to be able to answer.
	//
	// It is here because a process goes on running whatever it was started with
	// while the harness moves on underneath it, and nothing else in a run's record
	// says which of the two dispatched it. That gap is not hypothetical: four
	// repair dispatches in the week of 2026-08-27 were made after the refusal that
	// should have turned each of them away had merged, by a resident scheduler
	// nobody could show was running the merged code, and the diagnosis had to stop
	// there because no record could name the binary. Most of that week's code
	// defects were deployment defects and nothing could tell the two apart.
	//
	// Absent means nothing recorded a build, which is what every run written
	// before this did and what a binary carrying no revision of its own produces —
	// a comparison nobody can make, rather than a run that is current.
	Build string `json:"build,omitempty"`
	// Worker is the process working on the run now, or that last did: its
	// process number, start time, build, and the run and attempt it took the run
	// as. Every process that takes the run's lease is a new attempt, stamped
	// beside the lease at once and written here with that process's first write
	// of the record; every other write keeps it as stored. See worker.go. Absent is a run recorded by a build that kept no identity, whose
	// worker is reported uncertain rather than live or absent.
	Worker *WorkerIdentity `json:"worker,omitempty"`
	// EarlierProgram is set when a program starting in the run's worker's
	// process let go of the run's lease because its worker was an earlier
	// program in that process (program.go). It records what happened and ends
	// nothing: the run is then a run with no worker, answered like any other.
	EarlierProgram *EarlierProgramRelease `json:"earlier_program,omitempty"`
	// WorkflowInstanceID is the workflow instance this run is observed through,
	// and is what tells a run on the declarative path from a run on the legacy
	// one: a run carrying one records a position in the built-in delivery
	// definition beside everything else it records, and a run carrying none is
	// executing the same sequence with nothing watching it. It is written when
	// the run is created and never afterwards, which is what makes the path a
	// property of the run rather than of the configuration a later process reads:
	// a run started before the declarative path was the default, or by a project
	// that had rolled back to the legacy one, stays a legacy run for the whole of
	// its life, however many processes serve it.
	//
	// The instance itself lives beside this record in the same store, under this
	// identifier. Nothing about the run depends on it: it is an observation, and
	// a run whose instance could not be created or stepped delivers exactly as it
	// would have.
	WorkflowInstanceID string `json:"workflow_instance_id,omitempty"`
	// WorkflowDivergence is why this run stopped stepping that instance — the
	// definition sent the run somewhere it did not go, refused an outcome it
	// produced, or could not be stepped at all. It is what the observation is
	// for: a run carrying one is a run somebody has to read before the definition
	// is trusted to decide anything, which is still ahead of it. Absent means the
	// instance and the run agreed at every boundary the run reached.
	WorkflowDivergence string `json:"workflow_divergence,omitempty"`
	// WorkflowUnobserved is why this run has no instance although its project
	// asked for one: the definition could not be read, or the instance could not
	// be created. It is the other way a run comes to carry no
	// WorkflowInstanceID, and the two are told apart here because they are not
	// the same fact. A project that rolled back records neither and is a legacy
	// run; a run that was to be observed and is not carries this, and is a run
	// nothing watched.
	//
	// Without it the two are one absent field, and the silence is read as the
	// harmless one. That is not hypothetical: a run whose trial failed to start
	// was recorded as the baseline of a delivery path, agreed with three
	// consecutive full checks, and began failing only when the same code
	// reliably produced an instance. It says nothing about the work — a run
	// nothing observed delivers exactly as it would have — but a count of runs
	// the definition agreed with must not include it, and a count reading an
	// absent divergence is exactly what would.
	WorkflowUnobserved string `json:"workflow_unobserved,omitempty"`
	// ProviderSessionID is the developer session. The reviewer's session is
	// recorded separately because the two are always distinct invocations.
	ProviderSessionID string `json:"provider_session_id,omitempty"`
	// ProviderModel is the selector the developer invocation requested and
	// ProviderResolvedModel is what the provider reported serving it. A
	// floating alias makes the resolved identifier the only real audit record.
	// ProviderModelReported is false where the last served attempt's provider
	// named no model, which the Codex CLI never does; ProviderModel is then the
	// only record of what the run asked for, and what a continuation on the
	// run's own backend asks for again (orchestrator's developerModel).
	ProviderModel         string `json:"provider_model,omitempty"`
	ProviderResolvedModel string `json:"provider_resolved_model,omitempty"`
	ProviderModelReported bool   `json:"provider_model_reported,omitempty"`
	// ProviderEffort is the effort level the developer invocations ask for,
	// settled from the developer agent's configuration when the run is reserved
	// and read back by every invocation after, as the account is. Empty is a
	// developer agent that configured none, and every run recorded before the
	// level was configurable; either way the provider resolved its own.
	ProviderEffort string `json:"provider_effort,omitempty"`
	// ProviderResolvedEffort is provider-reported; ProviderEffortReported is false when not reported.
	ProviderResolvedEffort    string `json:"provider_resolved_effort,omitempty"`
	ProviderEffortDescription string `json:"provider_effort_description,omitempty"`
	ProviderEffortReported    bool   `json:"provider_effort_reported"`
	// ProviderLoaded is the settings sources, skills, plugins, connectors, and
	// instruction files the last developer invocation was given beside its prompt, by name and source, and
	// absent before one has been made. See backend.Loaded.
	ProviderLoaded *backend.Loaded `json:"provider_loaded,omitempty"`
	// Subagents is the run's sub-agent setting and why its last developer
	// invocation went without them, and nil for a run that settled none, which
	// is every run before sub-agents existed and reads as off. See
	// subagents.go.
	Subagents *SubagentRecord `json:"subagents,omitempty"`
	// ProviderModelUsage is what the last served developer invocation's
	// provider reported each model doing, the developer's own and any
	// sub-agent's, as running figures for that session; it is empty where the
	// provider reported a total only, and the split is then unknown.
	ProviderModelUsage []backend.ModelUsage `json:"provider_model_usage,omitempty"`
	// EffortSettled says ProviderEffort was settled when this run was reserved,
	// so an empty one means the developer agent named no level then rather than
	// that the run predates the field. It is what keeps an edit to the level from
	// reaching a run already in flight.
	EffortSettled bool `json:"effort_settled,omitempty"`
	// DeveloperModel is the selector execution.developer_models chose for this
	// run from the labels its item carried, and DeveloperModelReason is why that
	// entry rather than another or than none. They are settled once, when the run
	// is reserved, and read back off the record by every developer invocation the
	// run goes on to make — the first attempt, each repair, and anything a later
	// process resumes — for the reason the account alias is: a run that resolved
	// the mapping again per invocation would split one piece of work across two
	// models the first time the file was edited under it.
	//
	// Both are absent on a run whose project configured no mapping, which reads
	// as the developer's configured model and is what every run written before
	// this did. The reason is recorded even where the item was unmapped, because
	// an unmapped item and a mapping nobody read are two different accounts of
	// one model and only the record can tell them apart.
	DeveloperModel       string `json:"developer_model,omitempty"`
	DeveloperModelReason string `json:"developer_model_reason,omitempty"`
	// WorkItemPriority is the tracker's priority on the item when the run was
	// claimed, copied for the reason the labels are. Absent means nothing
	// recorded one, which is treated as priority 0 wherever priority decides
	// anything about the run.
	WorkItemPriority *int `json:"work_item_priority,omitempty"`
	// CheaperFirst is an eligible run's record of starting on the cheaper
	// model, its one move to the stronger, and the trial comparing the two
	// (cheaperfirst.go). Absent on every run that was not eligible.
	CheaperFirst *CheaperFirst `json:"cheaper_first,omitempty"`
	// ConflictModel is the record of the run's first attempt at a conflict
	// where execution.conflict_resolution_model reached it (conflictmodel.go).
	// Absent on every run it did not reach.
	ConflictModel *ConflictModel `json:"conflict_model,omitempty"`
	// ReviewComparisons is each review of a document publication made a second
	// time on the cheaper model, beside the review that decided
	// (reviewcomparison.go). It never decides anything. Absent unless
	// execution.reviewer_models.compare_documents was on.
	ReviewComparisons []ReviewComparison `json:"review_comparisons,omitempty"`
	Status            Status             `json:"status"`
	Phase             Phase              `json:"phase,omitempty"`
	// PhaseSince is when the run entered Phase. The store alone writes it, with
	// the write that changes the phase (withPhaseSince). It is absent on a run
	// whose phase last changed under a build that did not record it.
	PhaseSince   *time.Time `json:"phase_since,omitempty"`
	LastSequence uint64     `json:"last_sequence"`
	StartedAt    time.Time  `json:"started_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	// SettledQuietSince is set only where the harness ended a run whose own
	// process was already gone: `yoyo reconcile` settling a run nothing was
	// carrying, or the claim audit cancelling a dead claim. It is the moment the
	// run's record last moved before that settlement overwrote UpdatedAt, which
	// is the last moment the run demonstrably held its slot. CompletedAt on such a
	// run is when somebody noticed rather than when the run ended, and the stall
	// reading dates the silence from this instead, so a settlement is never read
	// as activity (see readmodel.LastHeld).
	SettledQuietSince *time.Time `json:"settled_quiet_since,omitempty"`
	WorktreePath      string     `json:"worktree_path,omitempty"`
	Branch            string     `json:"branch,omitempty"`
	BaseCommit        string     `json:"base_commit,omitempty"`
	// HarnessCommit is the last commit the harness itself made in this run's
	// worktree, which publishing needs before it can push a branch. It is durable
	// because it is what permits the worktree's HEAD to have moved: a resumed run
	// that could not name the commit it made would either refuse its own work or
	// have to accept whatever it finds, and the second is how an agent's commit
	// gets promoted.
	HarnessCommit string `json:"harness_commit,omitempty"`
	// WorktreeRemoved and BranchRemoved record the two cleanup steps
	// separately, because they cannot be performed atomically. Recording them
	// apart is what lets an interrupted cleanup be resumed and what keeps a
	// preserved-artifact claim truthful.
	WorktreeRemoved bool `json:"worktree_removed,omitempty"`
	// CheckoutRestorePending is written before a repair or automatic check
	// continuation restores a missing checkout and cleared only after the whole
	// checkout has been verified.
	// A process interrupted during Git's add cannot pass a partial directory
	// off as the preserved worktree on its next invocation.
	CheckoutRestorePending bool `json:"checkout_restore_pending,omitempty"`
	BranchRemoved          bool `json:"branch_removed,omitempty"`
	// ArtifactsRetiredBy names the run that superseded this one, on a run whose
	// artifacts were retired by triage rather than cleaned up after a promotion
	// of its own. It is the second way a removal is earned, and the reason it is
	// recorded rather than inferred: a stopped run integrates nothing, so without
	// it a removal on one would be a claim with no evidence behind it — which is
	// exactly what the rule below refuses.
	//
	// Absent is every run whose artifacts it removed itself, which is all of them
	// until triage retires one.
	ArtifactsRetiredBy string `json:"artifacts_retired_by,omitempty"`
	// WorktreeSweptAt is when the convergence sweep retired this run's checkout
	// as hygiene, on a settled run that neither promoted anything nor was
	// superseded. It is the third way a removal is earned and it covers the
	// checkout alone, because retiring a checkout never touches a branch: what
	// that checkout carried in commits is still on the branch, and what it held
	// uncommitted is on PreservedWorkRef below, so nothing about the run stops
	// being recoverable. Deleting the branch is earned separately, by
	// BranchSweptAt.
	//
	// It is recorded for the reason the other two are. `yoyo status`, the triage
	// docket, and a re-run all read WorktreeRemoved as the answer to whether the
	// directory is still there, and a removal nothing wrote down leaves every one
	// of them sending somebody after a checkout that is gone.
	//
	// Absent is every run whose checkout the sweep has not taken, which is all of
	// them while it is still within the tail the sweep holds back.
	WorktreeSweptAt *time.Time `json:"worktree_swept_at,omitempty"`
	// BranchSweptAt is when the convergence sweep deleted this run's branch as
	// hygiene, on a settled run whose work the target branch provably carries. It
	// is the fourth way a removal is earned and it covers the branch alone, for
	// the reason the sweep is allowed to make it at all: containment is proved in
	// the repository before the deletion, so what the branch held is in the target
	// and the deletion loses nothing.
	//
	// It is recorded because the alternative is the claim this field exists to
	// stop. The sweep deleted branches for weeks and wrote nothing down, so every
	// run it swept went on reading as one whose change was preserved on a branch —
	// `Artifacts.Preserved()` asks BranchRemoved and nothing else — and run
	// run-48216ea9 was still advertising a branch and a worktree that were both
	// gone when a developer went looking for its work.
	//
	// It dates a branch the sweep found gone as well as one it deleted, as
	// WorktreeSweptAt does and for the same reason: the branch is gone either way,
	// and only one of the two answers stops sending somebody after it.
	//
	// Absent is every run whose branch the sweep has not deleted, which is every
	// run whose work the target does not carry and every run that cleaned up after
	// its own promotion.
	BranchSweptAt *time.Time `json:"branch_swept_at,omitempty"`
	// ReleaseCorrectedAt is when the convergence sweep told this run's work item
	// that the claim audit had given it back without saying the run's change was
	// still on its branch or in its checkout. A release note written before the
	// audit looked in the repository said only that nothing was working on the
	// item, and on 2026-09-23 that was read as run-838ffc48 having preserved
	// nothing while its branch held the approved change. It is here so the
	// correction is made once rather than on every sweep.
	ReleaseCorrectedAt *time.Time `json:"release_corrected_at,omitempty"`
	// EscalationEnded is when and why the development manager's escalation of this
	// run's stoppage to the operator stopped being one, written by the reconcile
	// sweep once it has told the run's work item. An escalation is a finding on the
	// operator's line while it is the decision standing on the item's latest
	// stopped run, and until yoyodyne-ifd.428.54 nothing about the item being
	// parked or the run's change being gone ended it: run-95b34031's escalation
	// stood on the line for two days after the Lead Product Manager parked its
	// item and its branch and worktree were both gone. It is here so the item is
	// told once, and so a surface that cannot ask the tracker or the repository —
	// the channel — reads the escalation as over.
	EscalationEnded *EscalationEnding `json:"escalation_ended,omitempty"`
	// PreservedWorkRef names the ref carrying whatever this run left uncommitted
	// in its checkout, written when the sweep retired that checkout and had
	// something to move out of it first. It is deliberately not a branch: a branch
	// would be swept, listed, and considered by every containment proof the
	// harness makes, and this is none of those things — only a garbage-collection
	// root and an answer to where the work went.
	//
	// This record is the only place that answer lives. A stopped run's
	// half-finished change is exactly what somebody comes looking for months
	// later, and nothing else in the repository connects the ref to the item it
	// belonged to.
	//
	// Absent is every run whose checkout held nothing to move, and every run whose
	// checkout is still there.
	PreservedWorkRef string `json:"preserved_work_ref,omitempty"`
	// PreservedWorkNotedAt records delivery of the retired checkout's recovery
	// note. Until it is set, convergence retries the note even though the
	// checkout itself no longer needs retiring.
	PreservedWorkNotedAt *time.Time `json:"preserved_work_noted_at,omitempty"`
	// PreservedWorkNoteUndeliverable is why the retired checkout's recovery note
	// went onto no work item: the run was recorded under a bookkeeping item the
	// tracker does not hold, and its record names no item it was for. Written
	// once, so convergence stops retrying the note and never asks the tracker
	// about that id.
	PreservedWorkNoteUndeliverable string `json:"preserved_work_note_undeliverable,omitempty"`
	// TargetBranch is the integration target fixed when the worktree was
	// created. It is durable so a resumed run promotes the work into the branch
	// it was written against rather than whatever happens to be checked out
	// when the run is picked up again.
	TargetBranch string `json:"target_branch,omitempty"`
	// Repository names which repository this run's worktree, branch, base commit
	// and target branch are in: RepositoryIntent for the project's companion
	// intent repository, empty for the project's own. Whatever acts on the run's
	// worktree later reads it to choose the repository to act on.
	Repository string `json:"repository,omitempty"`
	// IntentCommit is the commit of the companion intent repository this run read
	// the project's intent at. It is recorded when the run starts so that the
	// developer, a resumed attempt and the reviewer all read the same commit.
	IntentCommit string `json:"intent_commit,omitempty"`
	// ProjectCommit is, for a run in the companion intent repository, the commit
	// of the project's own repository its reviewer was shown the code at.
	ProjectCommit string `json:"project_commit,omitempty"`
	// UpstreamBranch is the team's branch fixed when the run started, from
	// execution.upstream_branch. A run that records one does not close its item
	// when its change lands on the target branch; it waits for the team's merge
	// (TeamMerge).
	UpstreamBranch      string `json:"upstream_branch,omitempty"`
	ReviewSessionID     string `json:"review_session_id,omitempty"`
	ReviewModel         string `json:"review_model,omitempty"`
	ReviewResolvedModel string `json:"review_resolved_model,omitempty"`
	// ReviewEffort is the effort level the review asked the provider for, and
	// empty where the reviewer agent configured none.
	ReviewEffort            string `json:"review_effort,omitempty"`
	ReviewResolvedEffort    string `json:"review_resolved_effort,omitempty"`
	ReviewEffortDescription string `json:"review_effort_description,omitempty"`
	ReviewEffortReported    bool   `json:"review_effort_reported"`
	// ReviewLoaded is what the review was given beside its prompt.
	ReviewLoaded *backend.Loaded `json:"review_loaded,omitempty"`
	// ReviewBaseCommit and ReviewHeadCommit are the two commits the change the
	// reviewer was shown was measured between: the base it was cut from, and
	// the branch's tip at the moment of the review, with the uncommitted
	// worktree above it. They are recorded so what a verdict was judged against
	// can be read back as two commits, rather than reconstructed from the branch
	// and a patch byte count — which is how nine hedged verdicts had to be
	// reconstructed once. They are cleared with the rest of the review evidence
	// when the next attempt is judged, and they are empty on every record
	// written before they were carried.
	ReviewBaseCommit string `json:"review_base_commit,omitempty"`
	ReviewHeadCommit string `json:"review_head_commit,omitempty"`
	ReviewDecision   string `json:"review_decision,omitempty"`
	// ReviewApproves is what the reviewer said its approval approves: the work the
	// item asked for, or evidence that does not discharge it. It is durable for the
	// reason the landing claim below is — the closure is not always made by the
	// process that read the verdict — and it is empty on a repair, which closes
	// nothing, and on every run recorded before an approval said which it was.
	ReviewApproves string `json:"review_approves,omitempty"`
	// ReviewSummary is what the reviewer said about the change, in its own words,
	// and it is what every surface prints where it answers "what did the review
	// say". It is bounded like every other recorded reason, and RecordReviewSummary
	// is how it is written: a reviewer writes at whatever length it likes, and a
	// summary nothing downstream can carry is a stopped run that validates here and
	// is then refused by the docket entry that would have told the development
	// manager about it.
	ReviewSummary  string `json:"review_summary,omitempty"`
	ReviewFindings int    `json:"review_findings,omitempty"`
	// DeveloperSummary is absent on older runs, on invocations without a final
	// account. Review receives the latest saved account with its attempt and
	// content relation to the candidate stated, including after a replay.
	DeveloperSummary *DeveloperSummary `json:"developer_summary,omitempty"`
	// EarlierDeveloperSummaries holds the last account of each earlier attempt,
	// oldest first, so a review of a repaired change is shown every attempt's
	// account rather than only the latest one, which may lean on an earlier one.
	// SaveDeveloperSummary is what moves an account here; it keeps at most
	// MaxEarlierDeveloperSummaries and counts the ones it let go in
	// EarlierDeveloperSummariesDropped.
	EarlierDeveloperSummaries        []DeveloperSummary `json:"earlier_developer_summaries,omitempty"`
	EarlierDeveloperSummariesDropped int                `json:"earlier_developer_summaries_dropped,omitempty"`
	// LandingOutcome is what the developer claimed its change does to the work
	// item, and LandingReason is its own account of the claim. They are durable
	// because the closure is not always made by the process that read them: a run
	// whose merge the forge only queued is closed by a later sweep, and a sweep
	// deciding from integration alone is exactly the closure this record exists
	// to stop.
	//
	// An empty outcome is the ordinary landing, which is what every run recorded
	// before this channel existed carries and what a reply claiming nothing
	// leaves.
	LandingOutcome string `json:"landing_outcome,omitempty"`
	LandingReason  string `json:"landing_reason,omitempty"`
	// LandingBlockedBy is the impediment a landing named to have its item left
	// open rather than parked, as the work item the item now waits on. It is
	// durable for the same reason the outcome is — the sweep that settles a queued
	// merge decides where the item goes, and a sweep that could not read the
	// marker would park an item whose landing asked for the dependency — and it is
	// empty for the parking default and for every landing that discharges.
	//
	// It holds a marker the harness resolved against the tracker rather than one
	// the developer wrote: a marker naming work the tracker does not have is one
	// the dependency write would be refused for, on a run whose change is already
	// integrated. What became of an unusable one is the field below.
	LandingBlockedBy string `json:"landing_blocked_by,omitempty"`
	// LandingImpedimentProblem is why a marker the landing carried was not one the
	// item could be made to wait on. The two fields are exclusive: a marker that
	// resolved is above, and one that did not is here with the item parked
	// instead.
	//
	// It is recorded rather than discarded because a developer that named an
	// impediment asked for something, and an item parked with no trace of the
	// request reads afterwards as a developer that asked for nothing. It is the
	// operator's line, not the developer's: the run has ended by the time anybody
	// reads it.
	LandingImpedimentProblem string `json:"landing_impediment_problem,omitempty"`
	// LandingLeftOpen is why an item this run did not discharge goes back open
	// and unparked, for a fresh run, rather than parked: what its landing named
	// as the work it waits on is already closed, or somebody released the item
	// from parking after this run ended. It is empty wherever the item takes the
	// parking or waits on an impediment. It can sit beside the problem above,
	// which says why the item does not wait; this says why it is not parked.
	LandingLeftOpen string `json:"landing_left_open,omitempty"`
	// LandingProblem names a claim that arrived and could not be read. It is
	// separate from the outcome because the two say different things: no claim is
	// a developer that made none, and an unreadable one is a developer that tried
	// to. Only the second can be a claim that the item is not discharged, so it
	// withholds the closure — an item left open is something a person can settle,
	// and the false closure it would otherwise be is what nobody can see.
	LandingProblem string `json:"landing_problem,omitempty"`
	// ReleaseTagOwed is the version a release item's run leaves owed: the item is
	// a release the Lead Product Manager decided, its run lands the notes, and the
	// tag is cut after them. So a run that would otherwise discharge the item
	// leaves it open, parked until the tag is on the remote, and the release step
	// of the maintenance pass closes it then (internal/releasecut, owed.go). It is
	// set from the item when the developer's claim is read, and empty for every
	// other item.
	ReleaseTagOwed string `json:"release_tag_owed,omitempty"`
	// ReleaseTagNotOwed is, for an item that reads like a release and fails the
	// release test, the sentence saying no tag is owed and why
	// (releasecut.Recognition.NotOwed). It is written on the item as the run
	// records its outcome, so an item that closes on landing says it closed as
	// ordinary work rather than leaving a tag nobody will cut implied. It is set
	// from the item when the developer's claim is read, and empty for every
	// other item.
	ReleaseTagNotOwed string `json:"release_tag_not_owed,omitempty"`
	// ReviewFindingDetails carries the findings themselves. It is a separate key
	// from the ReviewFindings count, which predates it and still means what it
	// always did, so a state file written before the repair loop existed keeps
	// decoding unchanged.
	ReviewFindingDetails []Finding `json:"review_finding_details,omitempty"`
	// ReviewRounds counts the reviews this run obtained a verdict from, whichever
	// way each of them went. It is not the same thing as the repair attempts
	// below and cannot be derived from them: a repair attempt handed back a
	// refused path or a failing check never reaches a reviewer, and an approved
	// change was reviewed without any repair at all. It is cumulative rather
	// than descriptive of the current attempt, so unlike every other piece of
	// review evidence it survives an attempt being cleared — what triage measures
	// against its configured cap is how many rounds the work has taken in total,
	// across repairs and across runs, and a counter reset by the next attempt
	// would answer a different question every time it was read.
	ReviewRounds int `json:"review_rounds,omitempty"`
	// CheckFailure carries the failing local or forge check a repair attempt was
	// handed. It and ReviewFindingDetails are the two kinds of repair input, and
	// at most one of them describes the current attempt: the checks are re-run
	// after every attempt, so recording a failing check clears findings that
	// describe a change the gate has already moved past, and passing checks
	// clear the failure.
	CheckFailure *CheckFailure `json:"check_failure,omitempty"`
	// ChecksPassed is the other answer the checks give, kept for the opposite
	// reason: it is what the promotion has to find on the record before it moves
	// the target branch, bound to the content and the attempt it is about to
	// promote. Recording a failing check clears it, and recording it clears the
	// failure, so at most one of the two describes the current attempt.
	ChecksPassed *ChecksPassed `json:"checks_passed,omitempty"`
	// KeptChecks is the checks of the current stage that have passed so far, so
	// a run a restart onto a new build stopped at its checks reruns only the
	// rest. It is cleared once the stage reaches a verdict.
	KeptChecks *KeptChecks `json:"kept_checks,omitempty"`
	// UntouchedReruns are the reruns this run made of a failure confined to
	// tests the change does not touch, each written before it started
	// (untouchedrerun.go). They outlive the attempt that made them, because the
	// bound is one per check stage per candidate commit and a restart must find
	// the one it already spent.
	UntouchedReruns []UntouchedRerun `json:"untouched_reruns,omitempty"`
	// MachineWaits are what this run's checks have spent waiting for a machine
	// that could not start programs, and their reruns once it could
	// (machinewait.go). They outlive the attempt that made them for the reason
	// UntouchedReruns do.
	MachineWaits []MachineWait `json:"machine_waits,omitempty"`
	// ProcessStops are the last times the harness stopped a command of this run
	// because the run held more processes than one run may (processstop.go).
	ProcessStops []execution.ProcessStop `json:"process_stops,omitempty"`
	// PathRefusal carries the protected paths the gate refused before any check
	// ran. It is the third kind of repair input and behaves as the other two do:
	// at most one of the three describes the current attempt, and because this
	// gate is decided before the checks, recording a refusal clears both of the
	// others rather than competing with them for the next attempt.
	PathRefusal *PathRefusal `json:"path_refusal,omitempty"`
	// ReviewBoundRefusal carries the size check's refusal while it is handed back
	// to the developer (reviewbound.go). It behaves as PathRefusal does, one gate
	// later: a path refusal clears it, and the inputs of the gates behind it are
	// cleared when it is recorded.
	ReviewBoundRefusal *ReviewBoundRefusal `json:"review_bound_refusal,omitempty"`
	// ReviewBoundReturned is set once the size check's refusal has been handed
	// back to the developer, and is never cleared: the size check returns a
	// run's change once, and a later refusal on the same run stops it for the
	// development manager.
	ReviewBoundReturned bool `json:"review_bound_returned,omitempty"`
	// ForgeFeedback carries the feedback a person left on the published pull
	// request — a review requesting changes, or comments on lines of the change
	// — that started this run's current repair round (forgefeedback.go). It is
	// the round's trigger rather than a gate's verdict, so a check failure or
	// findings recorded during the round describe the change more recently and
	// are answered first. It is cleared once the repaired change is published.
	ForgeFeedback *ForgeFeedback `json:"forge_feedback,omitempty"`
	// Verification carries what the developer recorded executing — the probe it
	// ran before it changed anything, and what it ran against the change. It is
	// the fourth kind of repair input and behaves as the three above do: a record
	// that does not meet the bar is handed back before any check runs, so
	// recording one clears the others rather than competing with them.
	//
	// Unlike them it is also kept when it owes nothing, because then it is the
	// evidence rather than the complaint: it is what the reviewer is shown beside
	// the change, and what says afterwards that somebody executed this before it
	// was handed over.
	Verification *Verification `json:"verification,omitempty"`
	// CheckStage is the current attempt's check stage: when it began, the bound
	// it runs under, which check it is on, and what it spent. It is not repair
	// input and is handed to nobody; it is what a surface reads to say "checks:
	// 14m of 30m" while the stage runs, and what says afterwards that a stage
	// was stopped at its bound rather than by a check that failed.
	CheckStage *CheckStage `json:"check_stage,omitempty"`
	// LandingChecks is what the landing checks made of the commit this run
	// integrated. It is written after the run is terminal and changes nothing
	// the run recorded about itself: a red landing is news about the target
	// branch, reported and filed as its own work, never a verdict on this run.
	LandingChecks *LandingChecks `json:"landing_checks,omitempty"`
	// RefusedAmendments are the changes agents on this run proposed that the
	// harness could not record, each with the role that proposed it, waiting to be
	// put in front of that role. It is not a fourth kind of repair input and
	// competes with none of the three: a refused proposal costs the run nothing and
	// buys no attempt, it rides along with whatever prompt that role was going to
	// be sent next, and the reply that is shown it drops what it was shown.
	//
	// It is durable because the refusal used to reach the operator and nobody
	// else. A developer that named a document the repository does not record was
	// never told, and went on to write into a checked-in file that it had raised a
	// proposal nothing was holding — a false claim that outlived the run, which
	// only `yoyo amendment list` disproved.
	RefusedAmendments []AmendmentRefusal `json:"refused_amendments,omitempty"`
	// Amendments is every proposal this run's agents made, in the order they were
	// made: each one raised with the id it was recorded under, and each one
	// dropped as a restatement with the raised proposal it was folded into and
	// the likeness it was folded on. It is the memory a restatement is compared
	// against, read back by whichever process continues the run, and it is the
	// record of a drop — which nothing else keeps, since a dropped proposal
	// reaches neither the amendment log nor the channel's problems.
	Amendments []RunAmendment `json:"amendments,omitempty"`
	// ReportProblem and AmendmentProblem are the run's whole account of what its
	// two side channels could not keep: every report that could not be read or
	// collected, and every proposal that could not be read or recorded, each in
	// the harness's own words and accumulated across the run's attempts. They
	// are the durable twins of the two fields the outcome carries, and they are
	// on the record because the outcome is printed once and gone — a refusal
	// written only there was, after the fact, indistinguishable from a proposal
	// never made, and one run's three lost proposals went unnoticed for four runs
	// on exactly that account. Unlike RefusedAmendments above, nothing spends
	// these: they are what an auditor reads, not what an agent is shown.
	ReportProblem    string `json:"report_problem,omitempty"`
	AmendmentProblem string `json:"amendment_problem,omitempty"`
	// StandingReportsOffered is every standing report this run's developer or
	// reviewer was handed at its start (report.OfferStanding): the only reports
	// a report of theirs may name as the one it repeats. It is on the record so
	// a run continued by another process accepts the same names.
	StandingReportsOffered []string `json:"standing_reports_offered,omitempty"`
	// ContextTruncation is what the work item's own notes lost to the context
	// budget when this run's context was assembled. It is not repair input and
	// nothing is handed back for it: the run proceeds exactly as it would have,
	// on an item saying slightly less than the tracker holds. Absent is every run
	// whose item fitted whole, which is nearly all of them.
	ContextTruncation *ContextTruncation `json:"context_truncation,omitempty"`
	// ItemAtStart is what the work item said when the run was started on it.
	ItemAtStart *ItemAtStart `json:"item_at_start,omitempty"`
	// StaleBlockClear is what became of the stale blocked status the claim
	// cleared on its way to this run's item. Absent is every claim that met no
	// stale status, which is nearly all of them; present on a run that died at
	// the claim, it is what says the clear was never confirmed and the item was
	// left for the next pull.
	StaleBlockClear *StaleBlockClear `json:"stale_block_clear,omitempty"`
	// LateStop is a stop somebody asked for that reached this run only after
	// its checks had passed, so the change was kept for its review rather than
	// cancelled (stop.go). Absent on every run no stop reached late.
	LateStop *LateStop `json:"late_stop,omitempty"`
	// DecidedStop is the development manager's request that this run stop,
	// written by the run's worker on the record that ends the run cancelled on it,
	// so the store copies it onto the stop it records in the same write
	// (RunStop.Requested). Absent on every run she did not stop.
	DecidedStop *AskedStop `json:"decided_stop,omitempty"`
	// StartingTarget is the target this run's worktree was cut from, whether the
	// remote was fetched for it, and how old it was where that fetch failed.
	// Absent is a run with no target branch, and every run recorded before the
	// fetch before each run was built.
	StartingTarget *StartingTarget `json:"starting_target,omitempty"`
	// Install is every run of the project's declared install steps this run
	// made, in the order it made them. Absent is a project that declares none.
	Install []InstallRun `json:"install,omitempty"`
	// InstallWait is the try of an install step this run is waiting to make
	// after the step failed for a cause outside the work, and absent whenever
	// the run is not waiting on one.
	InstallWait *InstallWait `json:"install_wait,omitempty"`
	// Environments is the latest round of checks of the environments the work
	// item's Environments: line names, one entry each, made before a developer
	// turn (EnvironmentCheck). Each round replaces the last. Absent is an item
	// that names none, or a project that declares none.
	Environments []EnvironmentCheck `json:"environments,omitempty"`
	// EnvironmentTests is the latest round of tests of the environments whose
	// checks passed, run after the developer submitted and before review, each
	// with the commit it ran on (EnvironmentCheck.Commit). Each round replaces
	// the last, and only a result on the commit under review is shown as
	// evidence for it (EnvironmentTestsAt).
	EnvironmentTests []EnvironmentCheck `json:"environment_tests,omitempty"`
	// EnvironmentsConfirmed says the run closed its item with no developer turn:
	// it was a re-run of an item whose change landed with environments still to
	// be checked, and the checks and those environments' tests all passed at the
	// target's head, recorded in EnvironmentTests against that commit.
	EnvironmentsConfirmed bool `json:"environments_confirmed,omitempty"`
	// RepairAttempts counts the repair attempts already handed back to the
	// developer, whichever kind of failure triggered them: one budget covers
	// both, so it bounds the developer invocations a run can make rather than
	// bounding each trigger separately. It is recorded before each attempt
	// starts, so an interrupted run resumes at the attempt it reached and a
	// restart cannot buy the run a fresh budget.
	RepairAttempts int `json:"repair_attempts,omitempty"`
	// RepairContinuations are the grants of further repair attempts triage has
	// used to re-enter this run's repair loop after it stopped. They add to the
	// configured budget rather than replacing it, so the count above stays what it
	// always was — every attempt this run has handed back — and what bounds it is
	// read from the two together. Absent is every run nothing continued, which is
	// all of them until triage does.
	RepairContinuations []RepairContinuation `json:"repair_continuations,omitempty"`
	// Environmental is why this run's round delivered nothing, where the answer
	// is the environment rather than the work: a worktree that held none of the
	// change, a checkout the harness does not own, a sandbox that could not be
	// entered, a build older than the decision it carried out. It is what a round
	// is classified environmental by at settle, which is what stops the harness's
	// own failures spending the item's budgets. Absent is every run nothing
	// refused, which is nearly all of them. See environmental.go.
	Environmental *EnvironmentalRefusal `json:"environmental,omitempty"`
	// IntegrationStop is the environment having stopped this run after its change
	// was approved and before that change was promoted: a dirty primary checkout,
	// a tracker or a forge that did not answer, a network that went away. It is
	// what says the run is resumable at the step it stopped in with its approval
	// standing, and it is written where the run fails, from the error that ended
	// it — a dirty checkout by its sentinel, a transport that did not answer by
	// the recovery package's closed reading — so nothing decides it from the
	// run's prose afterwards. Absent is every run
	// the environment did not stop there, which is nearly all of them. See
	// integrationresume.go.
	IntegrationStop *IntegrationStop `json:"integration_stop,omitempty"`
	// ReplayConflict is this run's approved change having conflicted when it was
	// replayed onto what its target became: the one stop after an approval that
	// is a person's to settle rather than the harness's to resume past. It is
	// written where the conflict is decided, before the blocker about it is
	// attempted on the tracker, so the record says what stopped the run even when
	// that write fails — and a record carrying it is never an integration stop.
	// Absent is every run whose replay did not conflict, which is nearly all of
	// them. See integrationresume.go.
	ReplayConflict *ReplayConflict `json:"replay_conflict,omitempty"`
	// QueueCheckCatchUp is the one attempt this run had to bring its change up
	// to date after a check failed on its merge queue candidate while the target
	// passed it. Absent is every run that has not had it. See
	// queuecheckcatchup.go.
	QueueCheckCatchUp *QueueCheckCatchUp `json:"queue_check_catch_up,omitempty"`
	// ConflictResolution is the approved change's conflict, resolved in a new
	// session, as it stood when the resolution passed its checks, and the
	// harness's comparison of it with Git's own merge once that is made. It
	// stays while the resolution is the run's change, which is what the merge
	// queue's reviewer of its candidate is shown. See confinedresolution.go.
	ConflictResolution *ConflictResolution `json:"conflict_resolution,omitempty"`
	// ConfinedRefused is why this run no longer rejoins the merge queue on the
	// approval of the head a resolution resolves: the queue's review of such a
	// candidate refused it, or the queue could not take it straight back. Every
	// later resolution of the run is reviewed before it rejoins.
	ConfinedRefused string `json:"confined_refused,omitempty"`
	// DocumentConflict is a document run finding the target branch's copy of
	// its document changed after the text was written, which is never tried
	// again. Absent on every other run. See documentconflict.go.
	DocumentConflict *DocumentConflict `json:"document_conflict,omitempty"`
	// IntegrationResumptions are the continuations of this run's integration
	// after an environmental stop: the run made live again at the promotion, with
	// its approval standing and no attempt, round, or grant charged. Absent is
	// every run nothing resumed, which is nearly all of them.
	IntegrationResumptions []IntegrationResumption `json:"integration_resumptions,omitempty"`
	// UnrecordedContinuations is the row of a sweep's continuations of this run
	// that came back without the pipeline taking the run up. Absent on every run
	// no such continuation reached. See unrecordedcontinuation.go.
	UnrecordedContinuations *UnrecordedContinuations `json:"unrecorded_continuations,omitempty"`
	// IdentityStop says the run stopped while publishing its branch only because
	// the harness could not reach GitHub as itself: a key the remote refused, a
	// login that is gone, a user the machine does not know. Nothing was wrong with
	// the change. It is written where the push fails, from the error that ended it.
	// Absent is every run whose publishing was not refused for that. See
	// identitystop.go.
	IdentityStop *IdentityStop `json:"identity_stop,omitempty"`
	// PublishOwed says the run was taken up again at its checks after such a stop
	// and still owes the push: it pushes its branch and opens or updates its pull
	// request once its checks pass and before its review.
	PublishOwed bool `json:"publish_owed,omitempty"`
	// IdentityTakeUps records each time the harness took the run up again after
	// such a stop. Absent is every run nothing took up.
	IdentityTakeUps []IdentityTakeUp `json:"identity_take_ups,omitempty"`
	// PushRefusal is the forge refusing the run's push for what the change
	// carries, such as a secret, kept as the record of the refusal and of the
	// repair round it became. Absent is every run whose pushes the forge did not
	// refuse for that. See pushrefusal.go.
	PushRefusal *PushRefusal `json:"push_refusal,omitempty"`
	// MergeQueue is this run's approved change admitted to its target branch's
	// merge queue rather than promoted by the run itself, for a project that
	// integrates through a merge queue. The run ends succeeded once it is admitted,
	// with its item still claimed and its branch and worktree kept: the queue
	// lands the change and records the landing here as the run's integration,
	// or hands it back to this run for repair. Absent is every run that
	// promoted its own change.
	MergeQueue *MergeQueueAdmissionRecord `json:"merge_queue,omitempty"`
	// ApprovedWithNoChanges says the reviewer approved a change that had no file
	// differences from its base, so the run admitted nothing to the merge queue,
	// promoted nothing, and ended complete: its item closed where the approval
	// discharged it, and went back open as its landing said otherwise. Absent is
	// every run whose approved change carried something.
	ApprovedWithNoChanges bool `json:"approved_with_no_changes,omitempty"`
	// DocumentItem is the work item the harness filed for a document run whose
	// document's revision names no item of its own, so every publication is
	// recorded against an item its owner's conversation carries
	// (State.DocumentItemSays). A later attempt at the same handoff carries the
	// first attempt's. Absent on every other run, and on a document run whose
	// revision names its item.
	DocumentItem string `json:"document_item,omitempty"`
	// DesignPiecesWoken is when a completed pass of the Lead Product Manager's
	// was woken for the build pieces this run's landed document names
	// (DesignPiecesWaiting). Absent on every other run, and on one whose pieces
	// have not been put to her yet.
	DesignPiecesWoken *time.Time `json:"design_pieces_woken,omitempty"`
	// SweepContinuations are the times the reconcile sweep continued this run
	// after the process serving its usage-limit wait had exited on the
	// in-process bound: the wait served by the sweep rather than by a person
	// typing `yoyo run`, with no attempt, round, or grant charged. Absent is
	// every run the sweep never continued, which is nearly all of them. See
	// sweepcontinue.go.
	SweepContinuations []SweepContinuation `json:"sweep_continuations,omitempty"`
	// CheckStageContinuations are the times the harness continued this run at
	// its checks after execution.check_stage_timeout stopped the stage, on the
	// change it already had and with no attempt, round, or grant charged. Absent
	// is every run the bound never stopped, which is nearly all of them. See
	// checkstagecontinue.go.
	CheckStageContinuations []CheckStageContinuation `json:"check_stage_continuations,omitempty"`
	// CheckStageContinuationRefused is why the harness declined to continue a
	// stage the bound stopped, where what declined it is something only a person
	// settles — a worktree somebody has been in, a change that is no longer
	// there. It hands the stoppage to the development manager rather than having
	// the harness ask again on every pull.
	CheckStageContinuationRefused string `json:"check_stage_continuation_refused,omitempty"`
	// CheckStageContinuationWaitNoted is the latest overdue wait note written
	// onto the item. It prevents duplicate notes across watcher restarts and is
	// cleared when the run continues, for the next stoppage's own deadline.
	CheckStageContinuationWaitNoted string `json:"check_stage_continuation_wait_noted,omitempty"`
	// IntegrationRetries counts the races for its target branch this run has
	// lost since it last started again, which a repair continuation clears: each
	// one a promotion refused because the target moved, answered by
	// replaying the change onto where the target went, re-checking it, and
	// re-reviewing it. It is recorded before the replay begins, so a process that
	// dies mid-replay comes back to the count it had. Less CleanReplays, it is
	// also what ends a run that keeps losing: the race that would make the
	// counted losses reach lostRacesBeforeGivingBackTheSlot in the orchestrator
	// is not replayed, and the run stops with its work kept and gives back its
	// developer slot.
	IntegrationRetries int `json:"integration_retries,omitempty"`
	// CleanReplays counts the lost races among IntegrationRetries whose replay
	// onto the newer target applied cleanly and passed its checks. Those are not
	// counted toward lostRacesBeforeGivingBackTheSlot (CountedLostLandings), and
	// a repair continuation clears them with the races they were counted from.
	CleanReplays int `json:"clean_replays,omitempty"`
	// LostLandings is the account of each landing this run lost since it last
	// started again: the base the change was checked on, where the replay moved
	// it, and what the replay made of it. See landingattempts.go.
	LostLandings []LostLanding `json:"lost_landings,omitempty"`
	// Reconciliation is the latest of the attempts this run had to bring its
	// approved change level with the target branch after it conflicted there at
	// landing, which are never counted against the repair attempts, and
	// EarlierReconciliations are the ones before it, oldest first. Absent is a
	// run that has used none. See landingattempts.go.
	Reconciliation         *Reconciliation  `json:"reconciliation,omitempty"`
	EarlierReconciliations []Reconciliation `json:"earlier_reconciliations,omitempty"`
	// ConflictHandbacks is each time this run's change was handed back because it
	// no longer merged, and ConflictSpending which of them the run's spending is
	// being made for. See conflicthandback.go.
	ConflictHandbacks []ConflictHandback `json:"conflict_handbacks,omitempty"`
	// ConflictWait is this run's returned change's hold on the files it changes,
	// and what its attempt to be brought up to date waits for. See
	// conflictwait.go.
	ConflictWait *ConflictWait `json:"conflict_wait,omitempty"`
	// AuthorSessions are the sessions that wrote the change before the current
	// developer session, and each one that resolved a conflict. It is empty on a
	// run one session wrote.
	AuthorSessions   []AuthorSession   `json:"author_sessions,omitempty"`
	ConflictSpending *ConflictSpending `json:"conflict_spending,omitempty"`
	// ChargedReplays counts the replays that stopped on the change rather than on
	// the target: the replay conflicted, or the replayed change was handed back
	// for a failing check, a refused path, missing verification, or a repair
	// verdict. These, and only these, spend
	// execution.integration_retries_before_reconciliation, and the replay that
	// takes the count past it stops the run there, on the change. Each replay is
	// charged at most once.
	ChargedReplays int `json:"charged_replays,omitempty"`
	// UpToDateConflicts counts the conflicts this run's developer was handed while
	// the harness brought its pull request, waiting for a person to merge it, up
	// to date with a target other contributors moved (personmerge.go). They are
	// counted against MaxUpToDateConflicts rather than the repair attempts,
	// because another contributor's work caused them.
	UpToDateConflicts int `json:"up_to_date_conflicts,omitempty"`
	// TeamConflict is set on a run the development manager decided to have
	// resolve a conflict met while bringing the target branch up to date with the
	// team's branch (teambranchresolve.go). Such a run is not a change to land: it
	// makes the merge commit the update then checks, has reviewed, and lands. It
	// is counted against the update's three rounds
	// (TeamBranchUpdate.ConflictRounds), never the item's repair attempts.
	TeamConflict *TeamConflictRun `json:"team_conflict,omitempty"`
	// ReplayUnjudged is set when a replay is prepared and cleared by the first
	// thing its gate says: a stop on the change, which charges it, or the next
	// lost race or the promotion, which says it passed. It is what keeps one replay
	// from being charged twice however many repairs it goes on to need.
	ReplayUnjudged bool `json:"replay_unjudged,omitempty"`
	// TransientRelaunches counts the provider invocations this run has reissued
	// after one died without judging the work — an API error the provider's own
	// retries did not outlast, or a response cut off mid-flight. One budget covers
	// the developer and the reviewer both, because what it bounds is how many
	// times a run absorbs the provider dying under it rather than how often either
	// role is asked; separate budgets would let a run alternating between them
	// absorb twice what an operator configured. It is bounded apart from the
	// repair budget for the reason that budget is bounded apart from the
	// integration one: nothing here is a fault in the change, so spending a repair
	// attempt on it would charge the developer for the provider's weather. It is
	// recorded before each relaunch begins, so a process that dies mid-relaunch
	// resumes against the budget it had rather than buying a fresh one.
	TransientRelaunches int `json:"transient_relaunches,omitempty"`
	// Retries are the recoverable failures this run waited out and asked again, in
	// the order it met them, each carrying the boundary it happened at, which
	// attempt at that boundary it was, and how long the run waited before the next
	// one. A run that finishes carrying some of these is a run a connection reset
	// would have recorded as failed before yoyodyne-ifd.264, which is why they are
	// durable rather than only logged: what they evidence is completed work that
	// was nearly lost, and an operator reading the record afterwards has to be
	// able to see how close it came.
	//
	// Each is appended before its wait begins, exactly as the counters beside it
	// are recorded before the thing they bound, so a process that dies mid-wait
	// comes back to the recovery it had already spent rather than to a fresh
	// window.
	Retries []Retry `json:"retries,omitempty"`
	// GitLocks are the Git lock files the harness found left in this run's own
	// checkout before it wrote there, oldest first: each one it removed because
	// no live process was using it, and each one it left alone, with why. A
	// removal is recorded because it is the harness taking away a file Git
	// wrote, which a reader of the record should be able to see it did.
	GitLocks []GitLock `json:"git_locks,omitempty"`
	// UsageLimitResetsAt is the deadline a run paused for an exhausted provider
	// usage limit is waiting on. It is written before the wait begins, so a
	// process that dies during the wait does not lose the deadline and a restart
	// honors it instead of retrying straight back into the same limit. It is
	// cleared once the deadline passes and the attempt is reissued, so a run
	// carrying one is a run that is still waiting.
	UsageLimitResetsAt *time.Time `json:"usage_limit_resets_at,omitempty"`
	// UsageLimitPausedSince is when the pause the deadline above belongs to
	// began. It is written beside the deadline and cleared with it, and it is
	// here because the deadline alone cannot say how long the run has been
	// parked: every probe re-records the wait, so UpdatedAt is the start of the
	// probe being slept rather than of the pause. The capacity hold is read off
	// this — a run parked on a limit is a refusal like any in the usage-limit
	// log, and the hold's age is measured from its earliest standing refusal —
	// and a hold whose start moved with every probe would never stand long
	// enough to be said as critical.
	UsageLimitPausedSince *time.Time `json:"usage_limit_paused_since,omitempty"`
	// UsageLimitResetUnknown reports that the deadline above is the harness's own
	// next probe rather than a reset the provider named: an exhausted limit the
	// provider gave no reset for, a server overload, or an outage. A reader
	// saying when the wait lifts has to know which, because a probe interval
	// said as the provider's reset is a time the provider never named — and a
	// hold marked by it would be a fresh hold every probe. Records written before
	// this was carried read as a reset the provider named, which is what nearly
	// every recorded deadline was.
	UsageLimitResetUnknown bool `json:"usage_limit_reset_unknown,omitempty"`
	// UsageLimitModel is the model selector the refused invocation asked for,
	// recorded so a run's park can be read back as a refusal of that model in the
	// same way a refusal outside a run is. It is written with the deadline and
	// outlives it like the kind does: the developer's model is already on the
	// record as ProviderModel, but the reviewer's is recorded only once a review
	// has answered, and a refused review has not.
	UsageLimitModel string `json:"usage_limit_model,omitempty"`
	// UsageLimitAccount is the account the refused invocation was made under
	// where that is not the run's own: a review routed to the reviewer's
	// endpoint is made under that endpoint's account, and the refusal is that
	// account's. Empty is the run's own account, which is every other refusal.
	UsageLimitAccount string `json:"usage_limit_account,omitempty"`
	// UsageLimitKind is the provider's own name for the limit that paused the
	// run, kept as evidence for whoever reads the record afterwards. It outlives
	// the deadline: what stopped the run is worth knowing even once the run has
	// resumed.
	UsageLimitKind string `json:"usage_limit_kind,omitempty"`
	// UsageLimitPausedSeconds is how much waiting this run has committed to
	// across every pause it has taken. It is what bounds a run against the
	// configured maximum pause: bounding each wait on its own would let a
	// provider that refuses repeatedly walk a run past the maximum an operator
	// configured, one acceptable-looking wait at a time. It is recorded in whole
	// seconds because the provider states reset times in whole seconds, and it is
	// added to when a wait is committed rather than as it elapses, so a restart
	// part-way through a wait cannot buy the run a fresh budget.
	UsageLimitPausedSeconds int64 `json:"usage_limit_paused_seconds,omitempty"`
	// PauseCause is which refusal the recorded deadline is being waited out for.
	// The deadline and the budget are shared by both, so without this a run
	// waiting out a transiently overloaded server would be described to its
	// operator as one waiting out an exhausted account. It is empty on a run that
	// is not waiting, and an empty value alongside a deadline reads as a usage
	// limit, which is what every record written before this field described.
	PauseCause string `json:"pause_cause,omitempty"`
	// ProviderOutageChannel is where the provider's refusal was read on the
	// outage pause this run took: on the terminal of its stream, or on its
	// process's stderr or plain stdout because the provider refused before it
	// wrote a terminal at all. It is kept beside UsageLimitKind as evidence and
	// outlives the deadline like it, because which channel a refusal came on says
	// whether the dialect read an ending the provider wrote or a process that
	// died before writing one — the shape yoyodyne-ifd.377 could not see. It is
	// empty on a run that never waited on an outage, and on one whose wait was
	// recorded before the channel was.
	ProviderOutageChannel domain.ProviderChannel `json:"provider_outage_channel,omitempty"`
	// OperatorHeldSince is when this run parked at a provider-call boundary
	// because the operator holds all harness activity. It is written before the
	// wait begins, exactly as a usage-limit deadline is, so a process that dies
	// while the harness is held leaves a run that still says why it stopped and
	// can be picked up again. It is cleared as the run carries on, so a run
	// carrying one is a run still waiting on the operator.
	//
	// There is no deadline beside it because there is nothing to record: what
	// lifts an operator hold is the operator.
	OperatorHeldSince *time.Time `json:"operator_held_since,omitempty"`
	// OperatorHeldSeconds is how much of this run's elapsed time the operator's
	// hold accounts for, across every hold it has parked on. It is kept apart
	// from the usage-limit budget above because it answers a different question
	// and is bounded by nothing the harness configures: the provider never
	// refused this run, and a maximum pause that stopped a held run would be the
	// harness overriding the operator. What it is for is the ledger — so time a
	// run spent doing nothing says whose decision that was.
	OperatorHeldSeconds int64 `json:"operator_held_seconds,omitempty"`
	// ProviderStop records that the harness stopped a provider invocation on
	// time -- because it stalled, or because it exhausted its total budget --
	// rather than the provider ending it. It is written only when what the
	// invocation leaves behind can still be continued, so a run carrying one is
	// a run owed a continuation, exactly as a recorded usage-limit deadline is.
	// It is cleared by the next attempt, whichever way that one goes.
	ProviderStop string `json:"provider_stop,omitempty"`
	// AfterReply is the latest developer attempt's account of a session that
	// went on running after it had written its final reply — kept alive by work
	// it started in the background. While the harness waits that work out it has
	// no outcome, and every surface says "reply written, waiting for background
	// processes" for the run in place of its phase; once the attempt returns it
	// says whether the work ended on its own or was ended at its bound. It is
	// never a stall and never carries a ProviderStop: the turn had ended. An
	// attempt whose session exited with its reply clears it.
	AfterReply *execution.AfterReply `json:"after_reply,omitempty"`
	// LeftProcesses is what the harness found still running for this run the
	// last time it stopped what the run started — when a developer or reviewer
	// session ended, or the run did: a process it could not stop, or one inside
	// the run's folders carrying no sign the run started it, which it never
	// stops (execution.RunProcesses). yoyo status shows each under the run. It
	// is replaced by every later stop, so a process that has since gone leaves
	// the record with the next one.
	LeftProcesses []execution.LeftProcess `json:"left_processes,omitempty"`
	// DirectivePause records that an unresolved user directive stopped this run
	// short of finishing: one that changes a governed artifact this work derives
	// from, or one nobody can act on until the operator says what they meant. Like
	// a recorded deadline it is an instruction to resume later rather than a
	// failure, so a run carrying one keeps its claim, its worktree, and its
	// branch, and is picked up again once the directive is resolved. It is cleared
	// as the run resumes.
	DirectivePause *DirectivePause `json:"directive_pause,omitempty"`
	// DependencyPause records that unfinished work this item was made to wait on
	// stopped the run short of finishing. Like a directive pause it is an
	// instruction to resume later rather than a failure, so a run carrying one
	// keeps its claim, its worktree, and its branch, and is picked up again once
	// the work it waits on is closed. It is cleared as the run resumes.
	//
	// It is a separate field from the directive pause rather than a second kind of
	// one because what lifts them differs: a directive is settled by a person
	// deciding, and this is lifted by other work finishing.
	DependencyPause *DependencyPause `json:"dependency_pause,omitempty"`
	// CIWait records that the run pushed its candidate commit and is waiting for
	// the forge's required checks on exactly that commit (checks on CI). It is a
	// separate field from the pauses around it because it holds no developer slot
	// and is lifted by the forge's answer, which a pull reads without the run.
	// It is cleared as the run resumes.
	CIWait *CIWait `json:"ci_wait,omitempty"`
	// ContinuationWait is why the scheduler last passed over continuing the run
	// while it was paused under DependencyPause or CIWait (continuationwait.go).
	// It is cleared as the run takes its developer slot back.
	ContinuationWait *ContinuationWait `json:"continuation_wait,omitempty"`
	// ContinuedUnderHold is why the run was last taken up from such a wait while
	// new work was held, and absent where it never was.
	ContinuedUnderHold *ContinuedUnderHold `json:"continued_under_hold,omitempty"`
	// CIWaitEnd is how the last wait ended.
	CIWaitEnd *CIWaitEnd `json:"ci_wait_end,omitempty"`
	// TrackerPause records that the tracker would not answer the read this run
	// makes at a gate boundary, for the whole of that boundary's recovery window.
	// Like a dependency pause it is an instruction to resume later rather than a
	// failure, so a run carrying one keeps its claim, its worktree, its branch,
	// and its developer session, and is picked up again once the store answers.
	// It is cleared as the run resumes.
	//
	// It is a separate field from the dependency pause rather than a second kind
	// of one for the reason that pause is separate from the directive's: what
	// lifts them differs. That one is lifted by other work finishing, and this by
	// a store that was contended becoming reachable again.
	TrackerPause *TrackerPause `json:"tracker_pause,omitempty"`
	// ForgeWait records that this run's approved change is waiting at its merge
	// step for GitHub to be reachable again (forgewait.go). The run holds no
	// developer slot while it is set. It is cleared once the step answers.
	ForgeWait *ForgeWait `json:"forge_wait,omitempty"`
	// SpendWait records, while it lasts, that the shared remote will not take
	// this run's review round (SpendWait). It is cleared when the remote does.
	SpendWait *SpendWait `json:"spend_wait,omitempty"`
	// EpicWait records that this run stopped before its next step because its
	// item is in no open epic the operator named (epicwait.go). It is cleared
	// when the run is picked up again.
	EpicWait *EpicWait `json:"epic_wait,omitempty"`
	// OutsideEpics records that this run started while epic mode was on though it
	// is for no open epic, because epic mode does not hold it: a document check's
	// header landing, or a document let through. Nothing points to the run from
	// any epic's progress, and its cost counts against none's budget.
	OutsideEpics bool `json:"outside_epics,omitempty"`
	// ReadingGuardWait records that this run's review was not started because
	// the reviewer's provider would not run the guard in front of its reads, and
	// that the run gave its developer slot back to wait on the product's reading
	// guard hold (readingguardwait.go). It is cleared when the run is picked up
	// again.
	ReadingGuardWait *ReadingGuardWait `json:"reading_guard_wait,omitempty"`
	// RedeployStop records that the watch session hosting this run stopped it
	// in order to restart into a build deployed over it, once the drain the
	// session was given ran out with this run still going. Like a recorded
	// provider stop it is an instruction to continue later rather than a
	// failure: the run keeps its claim, its worktree, its branch, and its
	// developer session, and the session that comes back re-adopts it from
	// exactly here, with every counter as it was. It is written only when what
	// the run leaves behind can be continued, and cleared as the run resumes.
	RedeployStop *RedeployStop `json:"redeploy_stop,omitempty"`
	// SlotRelease is the harness letting go of this run's developer slot because
	// no live worker was behind it (slotrelease.go). It holds for the worker
	// attempt it names: a later attempt taking the run up holds a slot again.
	SlotRelease *SlotRelease `json:"slot_release,omitempty"`
	// Readopted is the most recent redeploy stop this run was continued from:
	// the stop above as it stood when the run resumed and cleared it. It is kept
	// because the stop itself is cleared, and a stall later in the run is read
	// differently once it is known to have begun in the session a re-adoption
	// resumed.
	Readopted *RedeployStop `json:"readopted,omitempty"`
	// LandedBeforeRestart is a restart onto a new build stopping this run after
	// its change had landed on the target branch (Integration is recorded), at
	// the publication or completion that follows the landing. Nothing is left
	// for the run to do again there, so it is neither cancelled nor taken up by
	// the session that comes back: it is left in flight for the maintenance
	// sweep, which finishes it from the repository as it finishes any landed run
	// whose process ended (Reconciler.completeIntegrated). It is the record that
	// the restart, and not a failure of the step, is why the sweep finished it.
	LandedBeforeRestart *RedeployStop `json:"landed_before_restart,omitempty"`
	// RecoveryRequests, RecoveryHold and RecoveryContinuation are what the
	// development manager's run.recover requests wrote on this run
	// (recovery.go): every request that reached its write, the unresolved hold
	// one left standing, and the continuation one asked the work session for.
	RecoveryRequests     []RecoveryRequest     `json:"recovery_requests,omitempty"`
	RecoveryHold         *RecoveryHold         `json:"recovery_hold,omitempty"`
	RecoveryContinuation *RecoveryContinuation `json:"recovery_continuation,omitempty"`
	// HomeMigration is the one write to a run record the harness makes outside
	// a run: `yoyo home migrate` moving the run's worktree into the machine home
	// and rewriting WorktreePath to where it now is, with the path it had kept
	// here beside it.
	HomeMigration *HomeMigration `json:"home_migration,omitempty"`
	// HomeMigrationUndone is the second note a move of the home that gave up
	// leaves: WorktreePath restored to the path it had before, with the path in
	// the new home it was moved back from kept here.
	HomeMigrationUndone *HomeMigration `json:"home_migration_undone,omitempty"`
	// StallContinuationRefused is why the harness declined to continue a first
	// silent-stream stall itself, where what declined it is something only a
	// person settles — a worktree somebody has been in, a change that is no
	// longer there. It hands the stoppage to the development manager rather than
	// having the harness ask again on every pull.
	StallContinuationRefused string `json:"stall_continuation_refused,omitempty"`
	// Changes is what the run's worktree held when it was last summarized. It is
	// absent from a run that never got as far as producing one, and it outlives
	// the worktree it describes, which is the whole reason it is here rather than
	// only in the outcome the run returned.
	Changes     *Changes     `json:"changes,omitempty"`
	Integration *Integration `json:"integration,omitempty"`
	// PullRequest records the published pull request when the project opted in
	// to publishing and the repository had a remote to publish to. It is absent
	// for a purely local run, which is what a project gets by default.
	PullRequest *PullRequest `json:"pull_request,omitempty"`
	// PersonMerge is the wait of a run whose approved change was published for a
	// person to merge, under a merge setting that leaves the merge to a person
	// (personmerge.go).
	PersonMerge *PersonMerge `json:"person_merge,omitempty"`
	// TeamMerge is the wait of a run whose change landed on the target branch
	// while the project names a team branch to merge it into
	// (execution.upstream_branch), until a fetch finds the landing commit there
	// (teammerge.go).
	TeamMerge *TeamMerge `json:"team_merge,omitempty"`
	// PublishFailure explains why publishing a promotion did not finish. The
	// local target branch is the authoritative one, so a promotion that could not
	// be pushed is an outstanding publication rather than a failed run — the same
	// kind of fact as an outstanding cleanup.
	PublishFailure string `json:"publish_failure,omitempty"`
	// MergeDrop is when the merge of this run's promotion stopped being something
	// the forge was going to do, and why. It is absent from every run whose merge
	// happened, is still queued, or was never asked for, and it is written once by
	// whoever found out — the run whose merge the forge refused, or the sweep that
	// asked what became of a queued one.
	MergeDrop *MergeDrop `json:"merge_drop,omitempty"`
	// MergeDisagreement is a read of the target branch that did not find this
	// run's change while the record or the forge said it had merged. It is what
	// puts the run on the development manager's docket with an uncertain cause.
	MergeDisagreement *MergeDisagreement `json:"merge_disagreement,omitempty"`
	// MergeReplacement names the other run whose change carried this run's work
	// onto the target branch, where a merge disagreement had found this run's
	// own change missing. A run carrying one is not recorded as merged.
	MergeReplacement *MergeReplacement `json:"merge_replacement,omitempty"`
	// Failure is why this run ended, in the words of whoever ended it, and it is
	// what every surface prints where it answers "why did this stop". It is
	// written by whatever made the run terminal — the pipeline as it fails a run,
	// the sweep as it settles one — and a sweep settling a stoppage onto a record
	// that was already terminal fills it in where that record gives no reason,
	// because a stoppage nobody can read a reason for is what the surfaces cannot
	// recover from afterwards.
	//
	// It is text and never a test. Whether a run stopped is Blocker's to answer
	// and Outcome()'s to say: a run can end with a reason and no blocker, which is
	// a failure nobody has to decide about, and a stoppage can reach a record
	// whose reason was written before it. A reader inferring a stoppage from a
	// non-empty Failure is a second classification that will disagree with the
	// read model's, which is exactly what the fixed outcome vocabulary exists to
	// prevent.
	//
	// It is bounded like every other recorded reason, and RecordFailure is how it
	// is written: what ends a run is often an error with a provider's whole output
	// folded into it, and a reason nothing downstream can carry is a stoppage that
	// validates here and then reaches nobody.
	Failure string `json:"failure,omitempty"`
	// StopClass is which gate or bound stopped the run, written where the harness
	// stopped it: at every blocker and every failure it records, and beside a
	// publication, a cleanup, or a completion record a succeeded run could not
	// finish. It is what every surface prints as the first word of the reason, so a
	// run the provider killed while a check failure was still on its record reads
	// as the provider's stop rather than the check's.
	//
	// It is a classification of the stop and never of the outcome: Outcome() says
	// what became of the run, and a succeeded run can carry a class naming what it
	// stopped short of. Absent is a run nothing stopped, or a record written before
	// the field existed. RecordedStopClass reads the latter as unknown.
	StopClass StopClass `json:"stop_class,omitempty"`
	// Stops is one entry for every time this run stopped, oldest first, each
	// with the cause decided as it stopped. The store writes it and keeps it as
	// stored whatever a caller's copy says (runstop.go), so a later step never
	// changes a recorded cause. StopsDropped counts the oldest stops let go to
	// keep the record inside its bound. Absent on a run that never stopped, and
	// on every stop recorded before stops were kept.
	Stops        []RunStop `json:"stops,omitempty"`
	StopsDropped int       `json:"stops_dropped,omitempty"`
	// StopDecisions is every decision recorded answering one of the run's stops,
	// oldest first, each naming the stop it answers. It is written only by
	// Store.RecordStopDecision, for a role's decision, and
	// Store.RecordHarnessClosure, for the harness's own closures, each through a
	// narrow update, and a whole save keeps
	// it as stored whatever the caller's copy says, so a recorded decision is
	// never changed or removed (stopdecisionrecord.go). Absent on a run nobody
	// has decided about on its own record.
	StopDecisions []RecordedStopDecision `json:"stop_decisions,omitempty"`
	// Blocker is the durable blocker exactly as it was recorded on the work item
	// when this run stopped on something no further attempt of the harness could
	// resolve. The tracker holds the authoritative copy; this one is kept because
	// the blocker is evidence about the run and the run is what outlives the
	// process that wrote it — a triage docket entry built from this record has to
	// carry the blocker in the words it was recorded in, and a later reader of the
	// run must not have to go and find which of the item's notes was this run's.
	// Absent means this run stopped on nothing anybody has to decide, which is
	// what every record written before the docket existed means.
	//
	// It is the one field a stoppage is inferred from, which is why the words and
	// the fact are two fields rather than one: Failure above says why a run ended
	// and this says that somebody now owns it.
	Blocker string `json:"blocker,omitempty"`
	// CleanupFailure explains why post-completion cleanup did not finish
	// cleanly. The run's work is already integrated, closed, and durable when it
	// is set, so it is reconciliation input rather than a run failure. It says
	// nothing on its own about what survives: WorktreeRemoved and BranchRemoved
	// carry that, and either can still be false, leaving a real artifact behind,
	// or both can be true because the removals succeeded and only the check that
	// confirms them could not run. A reconciler resumes cleanup in both cases,
	// which is a safe no-op over artifacts that are already gone.
	CleanupFailure string `json:"cleanup_failure,omitempty"`
	// KeptCheckout says why a finished run's checkout was left standing on
	// purpose: it holds files that exist nowhere else, so the harness will not
	// delete it. Unlike CleanupFailure it is not owed anything — setting it
	// completes the run, so the sweep names the checkout once and stops trying —
	// and a person decides what becomes of the files.
	KeptCheckout string `json:"kept_checkout,omitempty"`
	// CompletionRecordingFailure explains why a completed run's final record
	// took more than the normal write to land. The failure it names is the
	// store refusing the terminal save, so the field reaches disk only when a
	// later best-effort write succeeds — at which point the record is whole
	// and this says it arrived late. It matters because it is the one failure
	// class whose work-item note is itself unreliable: recording that note is
	// part of what was failing, so the run record is its authoritative home.
	CompletionRecordingFailure string `json:"completion_recording_failure,omitempty"`
	// ConfigComparison is saved before delivery to the work item. A pending
	// delivery remains outstanding even after settlement and cleanup finish.
	ConfigComparison  *ConfigComparison  `json:"config_comparison,omitempty"`
	ReconcileFindings []ReconcileFinding `json:"reconcile_findings,omitempty"`
	// UnknownValues are the values this record holds that this build does not
	// know, found when it was read for showing (Store.Read): the record is kept
	// and the values are left as written, so a surface says each one is unknown
	// beside what was recorded. It is never written, and a record carrying any is
	// refused by every write (Store.validateState).
	UnknownValues []UnknownValueError `json:"-"`
}

var (
	runIDPattern  = regexp.MustCompile(`^run-[a-f0-9]{32}$`)
	commitPattern = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
	branchPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
)

// ValidRunID reports a run identifier of the shape this package mints. It is
// exported because a run is named from outside the harness too: a triage
// decision names the run whose stoppage it settles, copied out of a docket entry
// by an agent, and a name that could never have identified a run is refused
// where it is read rather than written onto a work item.
func ValidRunID(runID string) bool {
	return runIDPattern.MatchString(strings.TrimSpace(runID))
}

// validLocalBranch mirrors the integration target rule the worktree manager
// enforces: a plain local branch name, never HEAD and never a fully qualified
// ref. Durable evidence is re-read by a reconciler that acts on it, so it is
// held to the same shape here rather than only at the point it was produced.
func validLocalBranch(branch string) bool {
	branch = strings.TrimSpace(branch)
	if !branchPattern.MatchString(branch) {
		return false
	}
	if strings.Contains(branch, "..") || strings.Contains(branch, "//") || strings.HasSuffix(branch, "/") {
		return false
	}
	return branch != "HEAD" && !strings.HasPrefix(branch, "refs/")
}

func NewRunID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate run id: %w", err)
	}
	return "run-" + hex.EncodeToString(bytes), nil
}

// MaxStandingReportsOffered bounds the reports one run is recorded as handed:
// a list for each attempt and each review, which no run reaches.
const MaxStandingReportsOffered = 400

func (s State) Validate() error {
	var problems []error
	if len(s.StandingReportsOffered) > MaxStandingReportsOffered {
		problems = append(problems, fmt.Errorf("standing_reports_offered names %d reports, limit is %d", len(s.StandingReportsOffered), MaxStandingReportsOffered))
	}
	for _, id := range s.StandingReportsOffered {
		if !report.ValidID(id) {
			problems = append(problems, fmt.Errorf("standing_reports_offered: %q is not a report id", id))
		}
	}
	if s.DocumentItem != "" && (s.Document == nil || !beads.ValidIssueID(s.DocumentItem)) {
		problems = append(problems, fmt.Errorf("document_item %q: only a document run records the item filed for it, and it must be a work item id", s.DocumentItem))
	}
	if s.MergeQueue != nil {
		if err := s.MergeQueue.validate(); err != nil {
			problems = append(problems, fmt.Errorf("merge_queue: %w", err))
		}
	}
	if s.MergeQueueNoteOwed != nil {
		if s.MergeQueue == nil {
			problems = append(problems, errors.New("merge_queue_note_owed: only a run admitted to the merge queue owes a note about its admission"))
		} else if err := s.MergeQueueNoteOwed.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("merge_queue_note_owed: %w", err))
		}
	}
	if s.Document != nil {
		if err := s.Document.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("document publication: %w", err))
		}
	}
	if s.Headers != nil {
		if s.Document != nil || s.OutsideFile != nil {
			problems = append(problems, errors.New("the weekly header landing neither publishes a document nor brings a file in"))
		}
		if err := s.Headers.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("weekly header landing: %w", err))
		} else if s.RunID != s.Headers.RunID() {
			problems = append(problems, errors.New("the weekly header landing has the run id its week and try name"))
		}
	}
	if s.OutsideFile != nil {
		if s.Document != nil {
			problems = append(problems, errors.New("a run cannot both publish a document and bring a file in"))
		}
		if err := s.OutsideFile.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("outside file: %w", err))
		} else if s.RunID != s.OutsideFile.RunID() {
			problems = append(problems, errors.New("a run that brings a file in has the run id its record and attempt name"))
		}
	}
	if s.DocumentConflict != nil {
		if s.Document == nil {
			problems = append(problems, errors.New("only a document run carries a document conflict"))
		} else if err := s.DocumentConflict.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("document conflict: %w", err))
		}
		if s.Integration != nil {
			problems = append(problems, errors.New("document_conflict cannot be recorded beside a promotion, which is what it says did not happen"))
		}
	}
	if s.DocumentDecision != nil {
		switch {
		case s.Document == nil && s.Headers == nil:
			problems = append(problems, errors.New("only a document run or a weekly header landing carries a document decision"))
		case s.Document == nil && s.DocumentDecision.Decision != DocumentDecisionRetire:
			problems = append(problems, fmt.Errorf("a weekly header landing's run is never run again, so its only document decision is %q, not %q", DocumentDecisionRetire, s.DocumentDecision.Decision))
		}
		if err := s.DocumentDecision.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("document decision: %w", err))
		}
	}
	if s.Retirement != nil {
		if err := s.Retirement.Validate(s.RunID); err != nil {
			problems = append(problems, fmt.Errorf("retirement: %w", err))
		}
		if s.Status != StatusCancelled || s.CompletedAt == nil {
			problems = append(problems, errors.New("a retired run must be ended cancelled with its completion recorded"))
		}
	}
	seenFindings := make(map[ReconcileStep]bool)
	for _, finding := range s.ReconcileFindings {
		if !slices.Contains(reconcileSteps, finding.Step) || seenFindings[finding.Step] || strings.TrimSpace(finding.Problem) == "" {
			problems = append(problems, errors.New("reconcile_findings requires one refusal per recognized settlement step"))
		}
		seenFindings[finding.Step] = true
		if len(finding.Problem) > MaxBlockerBytes {
			problems = append(problems, errors.New("reconcile_findings.problem exceeds its recorded text bound"))
		}
	}
	if c := s.ConfigComparison; c != nil {
		if s.Integration == nil || !commitPattern.MatchString(c.TargetCommit) || !commitPattern.MatchString(c.PreviousTargetCommit) {
			problems = append(problems, errors.New("config_comparison requires an integration and valid compared revisions"))
		} else if c.PreviousTargetCommit != s.Integration.PreviousTargetCommit {
			problems = append(problems, errors.New("config_comparison previous revision differs from the integration"))
		}
		if !c.Pending && c.DeliveryFailure != "" {
			problems = append(problems, errors.New("config_comparison delivery_failure requires pending delivery"))
		}
	}
	if s.SchemaVersion != StateSchemaVersion {
		problems = append(problems, fmt.Errorf("schema_version must be %d", StateSchemaVersion))
	}
	if !runIDPattern.MatchString(s.RunID) {
		problems = append(problems, errors.New("run_id is invalid"))
	}
	if err := domain.ValidateIdentifier("product id", string(s.ProductID)); err != nil {
		problems = append(problems, err)
	}
	if strings.TrimSpace(s.RepositoryID) == "" {
		problems = append(problems, errors.New("repository_id is required"))
	}
	if strings.TrimSpace(s.WorkItemID) == "" {
		problems = append(problems, errors.New("work_item_id is required"))
	}
	if !s.Backend.Valid() {
		problems = append(problems, UnknownValueError{Field: "backend", Value: string(s.Backend)})
	}
	if !s.Status.Valid() {
		problems = append(problems, UnknownValueError{Field: "status", Value: string(s.Status)})
	}
	if s.StartedAt.IsZero() || s.UpdatedAt.IsZero() {
		problems = append(problems, errors.New("started_at and updated_at are required"))
	}
	if s.UpdatedAt.Before(s.StartedAt) {
		problems = append(problems, errors.New("updated_at cannot be before started_at"))
	}
	if s.Status.Terminal() && s.CompletedAt == nil {
		problems = append(problems, errors.New("terminal status requires completed_at"))
	}
	if !s.Status.Terminal() && s.CompletedAt != nil {
		problems = append(problems, errors.New("non-terminal status cannot have completed_at"))
	}
	if s.SettledQuietSince != nil && (s.CompletedAt == nil || s.SettledQuietSince.IsZero() || s.SettledQuietSince.After(*s.CompletedAt)) {
		problems = append(problems, errors.New("settled_quiet_since requires completed_at and cannot be after it"))
	}
	worktreeFields := 0
	for _, value := range []string{s.WorktreePath, s.Branch, s.BaseCommit} {
		if value != "" {
			worktreeFields++
		}
	}
	if worktreeFields != 0 && worktreeFields != 3 {
		problems = append(problems, errors.New("worktree_path, branch, and base_commit must be recorded together"))
	}
	if s.BaseCommit != "" && !commitPattern.MatchString(s.BaseCommit) {
		problems = append(problems, errors.New("base_commit is invalid"))
	}
	if s.HarnessCommit != "" {
		if !commitPattern.MatchString(s.HarnessCommit) {
			problems = append(problems, errors.New("harness_commit is invalid"))
		}
		// The commit was made in this run's worktree, so a record of one without
		// the worktree that produced it permits a HEAD nothing accounted for.
		if s.WorktreePath == "" {
			problems = append(problems, errors.New("harness_commit requires the worktree that produced it"))
		}
		if s.HarnessCommit == s.BaseCommit {
			problems = append(problems, errors.New("harness_commit cannot be the base commit, which proves no commit was made"))
		}
	}
	// The two commits a review was judged between are recorded together or not
	// at all: a review that names a base and no tip says less than one naming
	// neither, because it reads as a record of what was shown.
	if (s.ReviewBaseCommit == "") != (s.ReviewHeadCommit == "") {
		problems = append(problems, errors.New("review_base_commit and review_head_commit must be recorded together"))
	}
	if s.ReviewBaseCommit != "" && !commitPattern.MatchString(s.ReviewBaseCommit) {
		problems = append(problems, errors.New("review_base_commit is invalid"))
	}
	if s.ReviewHeadCommit != "" && !commitPattern.MatchString(s.ReviewHeadCommit) {
		problems = append(problems, errors.New("review_head_commit is invalid"))
	}
	if s.Selection != nil {
		if err := s.Selection.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("selection: %w", err))
		}
	}
	// A lifted commit is evidence of what the run started from, so it names a
	// commit and it names one only where the run was selected to lift one.
	if s.LiftedCommit != "" {
		if !commitPattern.MatchString(s.LiftedCommit) {
			problems = append(problems, errors.New("lifted_commit is invalid"))
		}
		if s.Selection == nil || s.Selection.Lift == nil {
			problems = append(problems, errors.New("lifted_commit requires the selection that asked for the lift"))
		}
	}
	if len(s.LiftConflicts) > 0 {
		if s.LiftedCommit == "" {
			problems = append(problems, errors.New("lift_conflicts requires the lifted_commit they came from"))
		}
		if len(s.LiftConflicts) > MaxLiftConflicts {
			problems = append(problems, fmt.Errorf("lift_conflicts names %d files, more than %d", len(s.LiftConflicts), MaxLiftConflicts))
		}
		for _, path := range s.LiftConflicts {
			if strings.TrimSpace(path) == "" || len(path) > maxLiftConflictPathBytes {
				problems = append(problems, fmt.Errorf("lift_conflicts names %q, which is not a file path", path))
				break
			}
		}
	}
	if s.LiftSkipped != "" {
		if !s.LiftSkipped.Valid() {
			problems = append(problems, fmt.Errorf("lift_skipped %q is not a recorded reason", s.LiftSkipped))
		}
		if s.Selection == nil || s.Selection.Lift == nil {
			problems = append(problems, errors.New("lift_skipped requires the selection that asked for the lift"))
		}
		if s.LiftedCommit != "" {
			problems = append(problems, errors.New("lift_skipped and lifted_commit cannot both be recorded"))
		}
	}
	// All three are absent from every record written before they were carried, so
	// what is checked is the shape of one that is there: a record naming an
	// account, a configuration, or a build nothing could have produced says less
	// than one naming none of them, because it reads as evidence.
	if s.AccountAlias != "" && !accountAliasPattern.MatchString(s.AccountAlias) {
		problems = append(problems, errors.New("account_alias is not an account alias"))
	}
	if s.ConfigRevision != "" && !configRevisionPattern.MatchString(s.ConfigRevision) {
		problems = append(problems, errors.New("config_revision is not a configuration revision"))
	}
	if s.Build != "" && !buildPattern.MatchString(s.Build) {
		problems = append(problems, errors.New("build is not a revision"))
	}
	if s.Subagents != nil && s.Subagents.Instruction != nil && s.Subagents.Instruction.Build != "" && !buildPattern.MatchString(s.Subagents.Instruction.Build) {
		problems = append(problems, errors.New("subagents.instruction.build is not a revision"))
	}
	// A worker identity is the store's own record of who took the run, so one
	// naming another run, no process, or a build nothing could have produced is
	// refused rather than carried as evidence of a worker.
	if s.Worker != nil {
		if s.Worker.RunID != s.RunID {
			problems = append(problems, errors.New("worker.run_id is not this run"))
		}
		if s.Worker.PID <= 0 || s.Worker.Attempt < 1 {
			problems = append(problems, errors.New("worker must name a process and an attempt of at least one"))
		}
		if s.Worker.Build != "" && !buildPattern.MatchString(s.Worker.Build) {
			problems = append(problems, errors.New("worker.build is not a revision"))
		}
	}
	// The earlier program's worker named in a release note is held to the same
	// rules, because it is the same kind of record.
	if s.EarlierProgram != nil {
		released := s.EarlierProgram.Worker
		if released.RunID != s.RunID {
			problems = append(problems, errors.New("earlier_program.worker.run_id is not this run"))
		}
		if released.PID <= 0 {
			problems = append(problems, errors.New("earlier_program.worker must name a process"))
		}
		if released.Build != "" && !buildPattern.MatchString(released.Build) {
			problems = append(problems, errors.New("earlier_program.worker.build is not a revision"))
		}
	}
	// The instance is checked to the shape an instance is recorded under, for the
	// same reason: a run naming an instance nothing could be stored as names
	// nothing at all. A divergence without one is worse than either — it reports
	// an observation about a run that was never observed — so it is refused
	// rather than carried.
	if s.WorkflowInstanceID != "" {
		if err := domain.ValidateIdentifier("workflow_instance_id", s.WorkflowInstanceID); err != nil {
			problems = append(problems, err)
		}
	}
	if s.WorkflowDivergence != "" && s.WorkflowInstanceID == "" {
		problems = append(problems, errors.New("workflow_divergence requires the workflow_instance_id it was observed on"))
	}
	// And the same contradiction from the other side: a run naming an instance was
	// observed, so a reason it is not observed said beside one is a record that
	// disagrees with itself about which of the two a reader should believe.
	if s.WorkflowUnobserved != "" && s.WorkflowInstanceID != "" {
		problems = append(problems, errors.New("workflow_unobserved is why a run has no instance, and this run names workflow_instance_id"))
	}
	if s.Phase != "" && !s.Phase.Valid() {
		problems = append(problems, UnknownValueError{Field: "phase", Value: string(s.Phase)})
	}
	if s.ReviewDecision != "" && !slices.Contains(reviewDecisions, s.ReviewDecision) {
		problems = append(problems, UnknownValueError{Field: "review_decision", Value: string(s.ReviewDecision)})
	}
	if s.ReviewApproves != "" && !slices.Contains(reviewApprovals, s.ReviewApproves) {
		problems = append(problems, UnknownValueError{Field: "review_approves", Value: string(s.ReviewApproves)})
	}
	// What an approval approves is only recorded against an approval. A repair
	// closes nothing, so a record carrying both would say the settlement was
	// decided by a verdict that sent the change back.
	if s.ReviewApproves != "" && s.ReviewDecision != ReviewApprove {
		problems = append(problems, errors.New("review_approves is only for a verdict recorded as approve"))
	}
	// An escalation with no account of itself is the half of the record that would
	// be read afterwards. It is the whole of what the development manager decides
	// from, so a record that lost it would put an item in front of her saying only
	// that somebody thought it unmeetable.
	if s.ReviewDecision == ReviewEscalate && strings.TrimSpace(s.ReviewSummary) == "" {
		problems = append(problems, errors.New("review_decision escalate requires the review_summary it was raised with"))
	}
	if s.LandingOutcome != "" && !slices.Contains(landingOutcomes, s.LandingOutcome) {
		problems = append(problems, UnknownValueError{Field: "landing_outcome", Value: string(s.LandingOutcome)})
	}
	if s.StopClass != "" && !s.StopClass.Valid() {
		problems = append(problems, UnknownValueError{Field: "stop_class", Value: string(s.StopClass)})
	}
	if len(s.Stops) > MaxRunStops {
		problems = append(problems, fmt.Errorf("stops: %d recorded, more than %d", len(s.Stops), MaxRunStops))
	}
	if s.StopsDropped < 0 {
		problems = append(problems, errors.New("stops_dropped cannot be negative"))
	}
	if len(s.StopDecisions) > MaxStopDecisions {
		problems = append(problems, fmt.Errorf("stop_decisions: %d recorded, more than %d", len(s.StopDecisions), MaxStopDecisions))
	}
	for index, decision := range s.StopDecisions {
		if err := decision.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("stop decision %d: %w", index+1, err))
		}
	}
	for index, stop := range s.Stops {
		if !stop.Cause.Valid() {
			problems = append(problems, UnknownValueError{Field: "stops.cause", Value: string(stop.Cause)})
		}
		if stop.WhatFailed != nil && !stop.WhatFailed.Kind.Valid() {
			problems = append(problems, UnknownValueError{Field: "stops.what_failed.kind", Value: string(stop.WhatFailed.Kind)})
		}
		if err := stop.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("stop %d: %w", index+1, err))
		}
	}
	// A claim with no account of itself is the half of the record that would be
	// read afterwards, so an outcome without one is refused here rather than
	// leaving an item open for a reason nobody wrote down.
	if s.LandingOutcome != "" && strings.TrimSpace(s.LandingReason) == "" {
		problems = append(problems, errors.New("landing_outcome requires the landing_reason it was claimed for"))
	}
	// The marker only means anything on a landing that leaves the item open, and a
	// record carrying one anywhere else is a record the settlement would read: an
	// item closed against a discharge does not wait for anything, and one whose
	// claim could not be read is not left open on the strength of a marker in the
	// same unreadable block.
	if strings.TrimSpace(s.LandingBlockedBy) != "" && (s.LandingOutcome != LandingEvidence || s.LandingProblem != "") {
		problems = append(problems, errors.New("landing_blocked_by is only for a landing recorded as evidence"))
	}
	if strings.TrimSpace(s.LandingImpedimentProblem) != "" && (s.LandingOutcome != LandingEvidence || s.LandingProblem != "") {
		problems = append(problems, errors.New("landing_impediment_problem is only for a landing recorded as evidence"))
	}
	// The two are exclusive by construction: the resolution writes the marker or
	// the reason it could not, never both. A record carrying both says the item
	// waits and is parked at once, which is two different settlements.
	if strings.TrimSpace(s.LandingBlockedBy) != "" && strings.TrimSpace(s.LandingImpedimentProblem) != "" {
		problems = append(problems, errors.New("landing_blocked_by and landing_impediment_problem cannot both be recorded"))
	}
	// An item left open unparked is one that took neither the parking nor the
	// dependency, so it is recorded only on evidence, and never beside a marker.
	if strings.TrimSpace(s.LandingLeftOpen) != "" {
		if !s.LandsEvidence() {
			problems = append(problems, errors.New("landing_left_open is only for a run whose change landed as evidence"))
		}
		if strings.TrimSpace(s.LandingBlockedBy) != "" {
			problems = append(problems, errors.New("landing_blocked_by and landing_left_open cannot both be recorded"))
		}
	}
	// Nothing waits on itself. The resolution refuses this before it is stored, so
	// a record carrying it is one nothing here produced, and the settlement it
	// would drive is a dependency the tracker refuses as a cycle.
	if marker := strings.TrimSpace(s.LandingBlockedBy); marker != "" && marker == s.WorkItemID {
		problems = append(problems, errors.New("landing_blocked_by cannot name the work item it was claimed on"))
	}
	if s.ReviewFindings < 0 {
		problems = append(problems, errors.New("review_findings cannot be negative"))
	}
	for index, finding := range s.ReviewFindingDetails {
		if err := finding.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("review_finding_details[%d]: %w", index, err))
		}
	}
	// The count predates the findings themselves and a file written before them
	// carries only the count, so the two are held to agreeing only once both are
	// present. Disagreement there would mean the recorded evidence and the
	// developer's next input describe different reviews.
	if len(s.ReviewFindingDetails) > 0 && s.ReviewFindings != len(s.ReviewFindingDetails) {
		problems = append(problems, fmt.Errorf("review_findings is %d but %d review_finding_details are recorded", s.ReviewFindings, len(s.ReviewFindingDetails)))
	}
	if s.CheckStage != nil {
		if err := s.CheckStage.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("check_stage: %w", err))
		}
	}
	if s.LandingChecks != nil {
		if err := s.LandingChecks.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("landing_checks: %w", err))
		}
	}
	if s.CheckFailure != nil {
		if err := s.CheckFailure.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("check_failure: %w", err))
		}
	}
	if s.ForgeFeedback != nil {
		if err := s.ForgeFeedback.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("forge_feedback: %w", err))
		}
		if s.PullRequest == nil || s.PullRequest.Number != s.ForgeFeedback.PullRequest {
			problems = append(problems, errors.New("forge_feedback requires the pull request it was left on"))
		}
	}
	if s.PullRequest != nil && s.PullRequest.Feedback != nil {
		if err := s.PullRequest.Feedback.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("pull_request.feedback: %w", err))
		}
	}
	if s.PullRequest != nil {
		if err := s.PullRequest.validateWrote(); err != nil {
			problems = append(problems, fmt.Errorf("pull_request.wrote: %w", err))
		}
	}
	if s.ChecksPassed != nil {
		if err := s.ChecksPassed.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("checks_passed: %w", err))
		}
		// The two are the opposite answers to one question about one attempt, so
		// a record carrying both describes a gate that has not decided.
		if s.CheckFailure != nil {
			problems = append(problems, errors.New("checks_passed and check_failure cannot both describe the current attempt"))
		}
	}
	if s.KeptChecks != nil {
		if err := s.KeptChecks.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("kept_checks: %w", err))
		}
	}
	if len(s.UntouchedReruns) > MaxUntouchedRerunRecords {
		problems = append(problems, fmt.Errorf("untouched_reruns holds at most %d reruns", MaxUntouchedRerunRecords))
	}
	for index, rerun := range s.UntouchedReruns {
		if err := rerun.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("untouched_reruns[%d]: %w", index, err))
		}
	}
	problems = append(problems, validateMachineWaits(s.MachineWaits)...)
	problems = append(problems, validateProcessStops(s.ProcessStops)...)
	if s.CheckoutRestorePending && (!s.Status.Terminal() || s.ChecksPassed != nil) {
		problems = append(problems, errors.New("an unfinished checkout restoration requires a stopped run with verification credit cleared"))
	}
	if s.PathRefusal != nil {
		if err := s.PathRefusal.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("path_refusal: %w", err))
		}
	}
	if s.ReviewBoundRefusal != nil {
		if err := s.ReviewBoundRefusal.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("review_bound_refusal: %w", err))
		}
	}
	if s.Verification != nil {
		if err := s.Verification.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("verification: %w", err))
		}
	}
	if s.DeveloperSummary != nil {
		if err := s.DeveloperSummary.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("developer_summary: %w", err))
		}
	}
	if len(s.EarlierDeveloperSummaries) > MaxEarlierDeveloperSummaries {
		problems = append(problems, fmt.Errorf("%d earlier developer summaries are carried, which exceeds the bound of %d", len(s.EarlierDeveloperSummaries), MaxEarlierDeveloperSummaries))
	}
	for index, earlier := range s.EarlierDeveloperSummaries {
		if err := earlier.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("earlier_developer_summaries[%d]: %w", index, err))
		}
	}
	if s.EarlierDeveloperSummariesDropped < 0 {
		problems = append(problems, errors.New("earlier_developer_summaries_dropped cannot be negative"))
	}
	if len(s.RefusedAmendments) > MaxCarriedAmendmentRefusals {
		problems = append(problems, fmt.Errorf("%d refused amendments are carried, which exceeds the bound of %d", len(s.RefusedAmendments), MaxCarriedAmendmentRefusals))
	}
	for index, refused := range s.RefusedAmendments {
		if err := refused.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("refused_amendments[%d]: %w", index, err))
		}
	}
	if len(s.Amendments) > MaxRunAmendments {
		problems = append(problems, fmt.Errorf("%d proposals are recorded, which exceeds the bound of %d", len(s.Amendments), MaxRunAmendments))
	}
	for index, proposed := range s.Amendments {
		if err := proposed.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("amendments[%d]: %w", index, err))
		}
	}
	for _, field := range s.recordedTexts() {
		if !field.stated && len(*field.text) > field.limit {
			problems = append(problems, fmt.Errorf("%s is %d bytes, which exceeds the %d byte bound", field.path, len(*field.text), field.limit))
		}
	}
	if s.ContextTruncation != nil {
		if err := s.ContextTruncation.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("context_truncation: %w", err))
		}
	}
	if s.ItemAtStart != nil {
		if err := s.ItemAtStart.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("item_at_start: %w", err))
		}
	}
	if s.StaleBlockClear != nil {
		if err := s.StaleBlockClear.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("stale_block_clear: %w", err))
		}
	}
	if s.LateStop != nil {
		if err := s.LateStop.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("late_stop: %w", err))
		}
	}
	if s.DecidedStop != nil {
		if err := s.DecidedStop.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("decided_stop: %w", err))
		}
	}
	if s.StartingTarget != nil {
		if err := s.StartingTarget.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("starting_target: %w", err))
		}
	}
	for index, install := range s.Install {
		if err := install.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("install[%d]: %w", index, err))
		}
	}
	if s.InstallWait != nil {
		if err := s.InstallWait.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("install_wait: %w", err))
		}
	}
	for index, check := range s.Environments {
		if err := check.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("environments[%d]: %w", index, err))
		}
	}
	for index, test := range s.EnvironmentTests {
		if err := test.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("environment_tests[%d]: %w", index, err))
		}
	}
	if s.Changes != nil {
		if err := s.Changes.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("changes: %w", err))
		}
	}
	if s.RepairAttempts < 0 {
		problems = append(problems, errors.New("repair_attempts cannot be negative"))
	}
	if len(s.RepairContinuations) > MaxRepairContinuations {
		problems = append(problems, fmt.Errorf("%d repair continuations are recorded, which exceeds the bound of %d", len(s.RepairContinuations), MaxRepairContinuations))
	}
	for index, continuation := range s.RepairContinuations {
		if err := continuation.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("repair_continuations[%d]: %w", index, err))
		}
	}
	if s.Environmental != nil {
		if err := s.Environmental.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("stop outside the work: %w", err))
		}
	}
	problems = append(problems, s.validateIntegrationResume()...)
	problems = append(problems, s.validateIdentityStop()...)
	problems = append(problems, s.validatePushRefusal()...)
	problems = append(problems, s.validateRecovery()...)
	problems = append(problems, s.validateSweepContinuations()...)
	if s.UnrecordedContinuations != nil {
		if err := s.UnrecordedContinuations.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("unrecorded_continuations: %w", err))
		}
	}
	problems = append(problems, s.validateCheckStageContinuations()...)
	if s.ReviewRounds < 0 {
		problems = append(problems, errors.New("review_rounds cannot be negative"))
	}
	if s.IntegrationRetries < 0 {
		problems = append(problems, errors.New("integration_retries cannot be negative"))
	}
	if s.ChargedReplays < 0 {
		problems = append(problems, errors.New("charged_replays cannot be negative"))
	}
	if s.UpToDateConflicts < 0 {
		problems = append(problems, errors.New("up_to_date_conflicts cannot be negative"))
	}
	problems = append(problems, s.validateLandingAttempts()...)
	problems = append(problems, s.validateConflictHandbacks()...)
	if s.ConflictWait != nil {
		if err := s.ConflictWait.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("conflict_wait: %w", err))
		}
	}
	problems = append(problems, s.validateAuthorSessions()...)
	problems = append(problems, s.validateConflictResolution()...)
	if s.TransientRelaunches < 0 {
		problems = append(problems, errors.New("transient_relaunches cannot be negative"))
	}
	if s.UsageLimitPausedSeconds < 0 {
		problems = append(problems, errors.New("usage_limit_paused_seconds cannot be negative"))
	}
	if len(s.Retries) > MaxRetries {
		problems = append(problems, fmt.Errorf("retries holds %d entries, which exceeds the %d entry bound", len(s.Retries), MaxRetries))
	}
	for index, retry := range s.Retries {
		if err := retry.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("retries[%d]: %w", index, err))
		}
	}
	if len(s.GitLocks) > MaxGitLocks {
		problems = append(problems, fmt.Errorf("git_locks holds %d entries, which exceeds the %d entry bound", len(s.GitLocks), MaxGitLocks))
	}
	for index, lock := range s.GitLocks {
		if err := lock.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("git_locks[%d]: %w", index, err))
		}
	}
	if s.UsageLimitResetsAt != nil {
		// A pause is an instruction to resume later, so it is only coherent on a
		// run that can still be resumed. Recorded on a terminal run it would
		// promise a continuation that nothing will ever make.
		if s.UsageLimitResetsAt.IsZero() {
			problems = append(problems, errors.New("usage_limit_resets_at cannot be the zero time"))
		}
		if s.Status.Terminal() {
			problems = append(problems, errors.New("usage_limit_resets_at requires a run that is still in flight"))
		}
	}
	if s.UsageLimitPausedSince != nil {
		// The start of a pause belongs beside the deadline of one: on its own it
		// would describe a wait the run is not taking.
		if s.UsageLimitPausedSince.IsZero() {
			problems = append(problems, errors.New("usage_limit_paused_since cannot be the zero time"))
		}
		if s.UsageLimitResetsAt == nil {
			problems = append(problems, errors.New("usage_limit_paused_since requires usage_limit_resets_at"))
		}
	}
	if _, outage := PausedForProviderOutage(s.PauseCause); s.PauseCause != "" && !outage &&
		s.PauseCause != PauseUsageLimit && s.PauseCause != PauseServerOverload && s.PauseCause != PauseOperatorHold {
		problems = append(problems, UnknownValueError{Field: "pause_cause", Value: string(s.PauseCause)})
	}
	if s.ProviderOutageChannel != "" && !s.ProviderOutageChannel.Valid() {
		problems = append(problems, UnknownValueError{Field: "provider_outage_channel", Value: string(s.ProviderOutageChannel)})
	}
	if s.OperatorHeldSeconds < 0 {
		problems = append(problems, errors.New("operator_held_seconds cannot be negative"))
	}
	if s.OperatorHeldSince != nil {
		if s.OperatorHeldSince.IsZero() {
			problems = append(problems, errors.New("operator_held_since cannot be the zero time"))
		}
		// A hold is an instruction to carry on once the operator lifts it, so like
		// every other pause it is only coherent on a run something can still carry
		// on: recorded on a terminal run it would promise a continuation that
		// nothing will ever make.
		if s.Status.Terminal() {
			problems = append(problems, errors.New("operator_held_since requires a run that is still in flight"))
		}
	}
	if s.ProviderStop != "" {
		if s.ProviderStop != ProviderStopStalled && s.ProviderStop != ProviderStopBudgetExhausted {
			problems = append(problems, errors.New("provider_stop is invalid"))
		}
		// Like a recorded pause, a recorded stop is an instruction to continue
		// later. On a terminal run it would promise a continuation nothing will
		// ever make.
		if s.Status.Terminal() {
			problems = append(problems, errors.New("provider_stop requires a run that is still in flight"))
		}
	}
	if s.DirectivePause != nil {
		if err := s.DirectivePause.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("directive_pause: %w", err))
		}
		// A directive pause is the same kind of instruction as the two above:
		// resume this later. Recorded on a terminal run it would promise a
		// continuation nothing will ever make.
		if s.Status.Terminal() {
			problems = append(problems, errors.New("directive_pause requires a run that is still in flight"))
		}
	}
	if s.DependencyPause != nil {
		if err := s.DependencyPause.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("dependency_pause: %w", err))
		}
		// A dependency pause is the same kind of instruction as the ones above:
		// resume this later. Recorded on a terminal run it would promise a
		// continuation nothing will ever make.
		if s.Status.Terminal() {
			problems = append(problems, errors.New("dependency_pause requires a run that is still in flight"))
		}
	}
	if s.CIWait != nil {
		if err := s.CIWait.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("ci_wait: %w", err))
		}
		if s.Status.Terminal() {
			problems = append(problems, errors.New("ci_wait requires a run that is still in flight"))
		}
	}
	if s.SpendWait != nil {
		if err := s.SpendWait.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("spend_wait: %w", err))
		}
	}
	if s.EpicWait != nil {
		if err := s.EpicWait.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("epic_wait: %w", err))
		}
		if s.Status.Terminal() {
			problems = append(problems, errors.New("epic_wait requires a run that is still in flight"))
		}
	}
	if s.ReadingGuardWait != nil {
		if err := s.ReadingGuardWait.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("reading_guard_wait: %w", err))
		}
		if s.Status.Terminal() {
			problems = append(problems, errors.New("reading_guard_wait requires a run that is still in flight"))
		}
	}
	if s.TrackerPause != nil {
		if err := s.TrackerPause.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("tracker_pause: %w", err))
		}
		// A tracker pause is the same kind of instruction as the ones above:
		// resume this later. Recorded on a terminal run it would promise a
		// continuation nothing will ever make.
		if s.Status.Terminal() {
			problems = append(problems, errors.New("tracker_pause requires a run that is still in flight"))
		}
	}
	if s.ForgeWait != nil {
		if err := s.ForgeWait.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("forge_wait: %w", err))
		}
		if s.Status.Terminal() {
			problems = append(problems, errors.New("forge_wait requires a run that is still in flight"))
		}
	}
	if s.HomeMigration != nil {
		if err := s.HomeMigration.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("home_migration: %w", err))
		}
	}
	if s.HomeMigrationUndone != nil {
		if err := s.HomeMigrationUndone.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("home_migration_undone: %w", err))
		}
	}
	if s.RedeployStop != nil {
		if err := s.RedeployStop.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("redeploy_stop: %w", err))
		}
		// A redeploy stop is the same kind of instruction again: the session that
		// comes back continues this. Recorded on a terminal run it would promise a
		// continuation nothing will ever make.
		if s.Status.Terminal() {
			problems = append(problems, errors.New("redeploy_stop requires a run that is still in flight"))
		}
	}
	if s.Readopted != nil {
		if err := s.Readopted.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("readopted: %w", err))
		}
	}
	if s.LandedBeforeRestart != nil {
		if err := s.LandedBeforeRestart.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("landed_before_restart: %w", err))
		}
		if s.Integration == nil {
			problems = append(problems, errors.New("landed_before_restart requires the landing it was stopped after to be recorded"))
		}
	}
	if len(s.StallContinuationRefused) > MaxBlockerBytes {
		problems = append(problems, fmt.Errorf("stall_continuation_refused is %d bytes, which exceeds the %d byte bound", len(s.StallContinuationRefused), MaxBlockerBytes))
	}
	if s.EscalationEnded != nil {
		if err := s.EscalationEnded.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("escalation_ended: %w", err))
		}
	}
	if s.TargetBranch != "" && !validLocalBranch(s.TargetBranch) {
		problems = append(problems, errors.New("target_branch must be a local branch name"))
	}
	if s.Repository != "" && s.Repository != RepositoryIntent {
		problems = append(problems, fmt.Errorf("repository %q is not recognized; it is empty or %q", s.Repository, RepositoryIntent))
	}
	if s.IntentCommit != "" && !commitPattern.MatchString(s.IntentCommit) {
		problems = append(problems, errors.New("intent_commit must be a full commit hash"))
	}
	if s.ProjectCommit != "" && !commitPattern.MatchString(s.ProjectCommit) {
		problems = append(problems, errors.New("project_commit must be a full commit hash"))
	}
	if s.Integration != nil {
		// Recorded integration is a claim that approved work was promoted, so it
		// is only coherent with the approval, the worktree that produced it, and
		// the two independent invocations that authorized it.
		if s.ReviewDecision != ReviewApprove {
			problems = append(problems, errors.New("integration requires an approving review decision"))
		}
		if s.BaseCommit == "" {
			problems = append(problems, errors.New("integration requires the integrated worktree"))
		}
		// Review and integration are reachable only through passing checks, so a
		// promotion recorded alongside a failing one describes a gate that was
		// never actually cleared.
		if s.CheckFailure != nil {
			problems = append(problems, errors.New("integration requires no recorded failing check"))
		}
		// And the same for the gate in front of them: a promotion recorded
		// alongside a refused protected path describes a change that reached
		// integration carrying an edit to the intent it was written against.
		if s.PathRefusal != nil {
			problems = append(problems, errors.New("integration requires no recorded protected-path refusal"))
		}
		if s.ReviewBoundRefusal != nil {
			problems = append(problems, errors.New("integration requires no recorded refusal for a change too large for the reviewer's copy"))
		}
		// The target is fixed before the work starts, so an integration into a
		// different branch describes a promotion this run was never set up to
		// make.
		if s.TargetBranch != "" && s.Integration.TargetBranch != s.TargetBranch {
			problems = append(problems, fmt.Errorf("integration.target_branch %q does not match the recorded target_branch %q", s.Integration.TargetBranch, s.TargetBranch))
		}
		// Integration is only produced by the integrating step, so evidence of it
		// alongside an earlier phase describes a run history that cannot have
		// happened. A reconciler reads the phase to decide what remains to do, so
		// an impossible pairing must not be storable.
		if !s.Phase.reached(PhaseIntegrating) {
			problems = append(problems, errors.New("integration requires the integrating phase or later"))
		}
		problems = append(problems, s.validateIndependentInvocations()...)
		if err := s.Integration.Validate(); err != nil {
			problems = append(problems, err)
		}
	}
	if s.PullRequest != nil {
		if err := s.PullRequest.Validate(); err != nil {
			problems = append(problems, err)
		}
		// The pull request publishes this run's branch, so a record naming a
		// different one describes a publication this run never made. The one
		// exception is a run selected to update a request an earlier run opened,
		// which publishes onto that request's branch.
		if s.Branch != "" && s.PullRequest.Branch != s.Branch && !s.updatesPullRequestBranch(s.PullRequest.Branch) {
			problems = append(problems, fmt.Errorf("pull_request branch %q does not match the run branch %q", s.PullRequest.Branch, s.Branch))
		}
		// The forge is only asked to merge a pull request once the promotion it
		// carries has been made locally, so a merge this run asked for cannot be
		// recorded before the promotion that authorized it is. The merge method is
		// what says the run asked: it is written where the harness makes the merge
		// request, which never runs without an integration in hand.
		//
		// A merged request with no method is the other thing entirely — a merge
		// nobody here asked for, which somebody made on the forge after the run was
		// over. Recording it is an observation of what the forge did rather than a
		// claim that this run promoted anything, and refusing to store it is what
		// froze a failed run's publication at its death-moment state for good.
		if s.PullRequest.Merged && s.PullRequest.MergeMethod != "" && s.Integration == nil {
			problems = append(problems, errors.New("a merged pull request the run asked the forge for requires recorded integration"))
		}
	}
	if s.PersonMerge != nil {
		if err := s.PersonMerge.Validate(); err != nil {
			problems = append(problems, err)
		}
		// The wait names the request the run published, so a record with no
		// request, or a different one, describes a wait on nothing this run made.
		if s.PullRequest == nil || s.PullRequest.Number != s.PersonMerge.Number {
			problems = append(problems, errors.New("a recorded person_merge requires the pull request it waits on"))
		}
	}
	if s.TeamMerge != nil {
		if err := s.TeamMerge.Validate(); err != nil {
			problems = append(problems, err)
		}
		if s.TargetBranch != "" && s.TeamMerge.TargetBranch != s.TargetBranch {
			problems = append(problems, fmt.Errorf("team_merge.target_branch %q does not match the recorded target_branch %q", s.TeamMerge.TargetBranch, s.TargetBranch))
		}
	}
	if s.UpstreamBranch != "" && !validLocalBranch(s.UpstreamBranch) {
		problems = append(problems, errors.New("upstream_branch must be a local branch name"))
	}
	if s.MergeDrop != nil {
		if err := s.MergeDrop.Validate(); err != nil {
			problems = append(problems, err)
		}
		// A dropped merge is a merge of something, so the record has to name the
		// request it was going to merge. Without one the drop says a publication
		// somebody has to look at is outstanding and nothing says which.
		if s.PullRequest == nil {
			problems = append(problems, errors.New("a recorded merge_drop requires the pull request whose merge was dropped"))
		}
	}
	if s.MergeDisagreement != nil {
		if err := s.MergeDisagreement.Validate(); err != nil {
			problems = append(problems, err)
		}
		if s.Integration == nil {
			problems = append(problems, errors.New("a recorded merge_disagreement requires the integration whose commit was looked for"))
		}
	}
	if s.MergeReplacement != nil {
		if err := s.MergeReplacement.Validate(s.RunID); err != nil {
			problems = append(problems, err)
		}
		if s.MergeDisagreement == nil {
			problems = append(problems, errors.New("a recorded merge_replacement requires the merge disagreement that found the run's own change missing"))
		}
	}
	// A removal is only ever recorded with the evidence that earned it. There are
	// four kinds: the run promoted its own work and cleaned up after it, triage
	// retired what it preserved once another run superseded it, the convergence
	// sweep retired an empty checkout as hygiene, or that same sweep deleted a
	// branch the target branch provably carries. A record carrying none of them
	// describes cleanup nothing authorized.
	//
	// The last two are recorded apart because they are earned apart and performed
	// apart: the checkout sweep never touches a branch, and the branch sweep
	// proves containment in the repository and never touches a checkout. Each
	// therefore only ever excuses its own artifact.
	retiredBy := strings.TrimSpace(s.ArtifactsRetiredBy)
	sweptWorktree := s.WorktreeSweptAt != nil
	sweptBranch := s.BranchSweptAt != nil
	// A forge failure takes back current promotion credit without erasing the
	// local promotion that already earned cleanup of these artifacts.
	priorPromotion := s.CheckFailure != nil && s.CheckFailure.LocalPromotion != nil
	if priorPromotion && (s.PullRequest == nil || s.MergeDrop == nil || s.PullRequest.HeadCommit != s.CheckFailure.ForgeHeadCommit) {
		problems = append(problems, errors.New("a failing check's local promotion requires the dropped publication of that revision"))
	}
	if ((s.WorktreeRemoved && !sweptWorktree) || (s.BranchRemoved && !sweptBranch)) && s.Integration == nil && !priorPromotion && retiredBy == "" {
		problems = append(problems, errors.New("removed artifacts require recorded integration, the run that superseded this one and retired them, or the convergence sweep that retired the checkout or deleted the branch"))
	}
	if sweptWorktree && !s.WorktreeRemoved {
		problems = append(problems, errors.New("a recorded checkout sweep names a checkout that was removed, and this one removed none"))
	}
	if sweptBranch && !s.BranchRemoved {
		problems = append(problems, errors.New("a recorded branch sweep names a branch that was deleted, and this one deleted none"))
	}
	if preservedWork := strings.TrimSpace(s.PreservedWorkRef); preservedWork != "" {
		// Only the sweep writes it, and it writes it as part of the removal, so a
		// record carrying one without the sweep describes a capture nothing did.
		if !sweptWorktree {
			problems = append(problems, errors.New("preserved_work_ref requires the checkout sweep that recorded it"))
		}
		// A branch here would be swept by the branch sweep and answer the
		// containment proofs the harness makes about run branches, which is exactly
		// what keeping the capture out of refs/heads avoids.
		if strings.HasPrefix(preservedWork, "refs/heads/") || !strings.HasPrefix(preservedWork, "refs/") {
			problems = append(problems, fmt.Errorf("preserved_work_ref %q must be a ref outside refs/heads", s.PreservedWorkRef))
		}
	}
	if s.PreservedWorkNotedAt != nil && strings.TrimSpace(s.PreservedWorkRef) == "" {
		problems = append(problems, errors.New("preserved_work_noted_at requires the preserved work its note names"))
	}
	if s.PreservedWorkNoteUndeliverable != "" && strings.TrimSpace(s.PreservedWorkRef) == "" {
		problems = append(problems, errors.New("preserved_work_note_undeliverable requires the preserved work its note names"))
	}
	if retiredBy != "" {
		if !ValidRunID(retiredBy) {
			problems = append(problems, fmt.Errorf("artifacts_retired_by %q is not a run identifier", s.ArtifactsRetiredBy))
		}
		if retiredBy == s.RunID {
			problems = append(problems, errors.New("a run does not supersede itself; artifacts it removed after its own promotion are recorded by that integration"))
		}
		if !s.WorktreeRemoved && !s.BranchRemoved {
			problems = append(problems, errors.New("a recorded retirement names what it removed, and this one removed neither artifact"))
		}
	}
	// A run is complete only once nothing is left to clean up; anything else is
	// still an outstanding-cleanup marker. A checkout kept on purpose is the
	// exception, because the record says so.
	if s.Integration != nil && s.Phase == PhaseComplete && s.KeptCheckout == "" && (!s.WorktreeRemoved || !s.BranchRemoved) {
		problems = append(problems, errors.New("complete phase requires both the worktree and branch to be removed"))
	}
	if err := s.Routing.Validate(); err != nil {
		problems = append(problems, err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid run state: %w", errors.Join(problems...))
	}
	return nil
}

// UsageLimitPaused reports how long this run has already committed to waiting
// out provider usage limits, which is what its remaining pause budget is
// measured against.
func (s State) UsageLimitPaused() time.Duration {
	return time.Duration(s.UsageLimitPausedSeconds) * time.Second
}

// RetryAttempts is how many recoverable failures this run has already waited out
// at one boundary. It is read off the durable record rather than off anything a
// process is holding, so a run picked up after a crash carries on from the
// backoff it had reached instead of starting the series again.
func (s State) RetryAttempts(boundary string) int {
	attempts := 0
	for _, retry := range s.Retries {
		if retry.Boundary == boundary {
			attempts++
		}
	}
	return attempts
}

// RetryWaited is how much of one boundary's recovery window this run has already
// committed, which is what the next wait is measured against. It is added to
// when a wait is committed rather than as it elapses, for the reason the usage
// limit's budget is: a restart part-way through a wait must not buy a fresh
// window.
func (s State) RetryWaited(boundary string) time.Duration {
	var waited time.Duration
	for _, retry := range s.Retries {
		if retry.Boundary == boundary {
			waited += retry.Delay()
		}
	}
	return waited
}

// GrantedRepairAttempts is how many further repair attempts triage has granted
// this run across every continuation of it.
func (s State) GrantedRepairAttempts() int {
	granted := 0
	for _, continuation := range s.RepairContinuations {
		granted += continuation.GrantedAttempts
	}
	return granted
}

// CarriedOutRepairAttempts is how much of the item's repair grant this run has
// actually consumed. It is the same sum as above minus the continuations whose
// round the environment refused, because a round handed an empty worktree bought
// the item nothing and must not read afterwards as a grant that was used.
//
// The two are deliberately not one number. This run's own budget still counts a
// refused continuation — the attempt slot was spent, and a run whose attempts
// and budget disagreed would hand a developer a prompt saying which attempt of
// how many this is and be wrong. What the item was charged is a different
// question, and it is this one.
func (s State) CarriedOutRepairAttempts() int {
	carried := 0
	for _, continuation := range s.RepairContinuations {
		if continuation.Returned {
			continue
		}
		carried += continuation.GrantedAttempts
	}
	return carried
}

// RepairContinuedSince reports a repair decided at or before a moment having
// been carried out on this run: a continuation somebody decided, handed back to
// the pipeline at or after that moment. A pending dispatch has not handed work
// back yet, and the harness carrying on a stall itself carried out nobody's
// decision.
//
// A round the environment refused afterwards still counts. Returning it changes
// what the item's grant spent (CarriedOutRepairAttempts), not whether the
// decision was carried out: the run went again and stopped again, and that later
// stop is a stoppage of its own, classified by the recovery rules as a first one
// would be rather than read as the earlier decision still owed.
func (s State) RepairContinuedSince(decidedAt time.Time) bool {
	for _, continuation := range s.RepairContinuations {
		if continuation.ByHarness || continuation.DispatchPending {
			continue
		}
		if !continuation.ContinuedAt.Before(decidedAt) {
			return true
		}
	}
	return false
}

// RepairDispatchPending reports an unserved transition on the current run. It
// remains in flight and holds its slot; the run lease, rather than this marker,
// decides whether another process may recover and dispatch it.
func (s State) RepairDispatchPending() bool {
	last := len(s.RepairContinuations) - 1
	if s.Status != StatusRunning || last < 0 {
		return false
	}
	continuation := s.RepairContinuations[last]
	return continuation.DispatchPending && !continuation.Returned && !continuation.ByHarness
}

// RepairSuccessNotePending reports an unconfirmed note from any continuation.
// Finishing the run or dispatching another continuation does not deliver it.
func (s State) RepairSuccessNotePending() bool {
	for _, continuation := range s.RepairContinuations {
		if continuation.SuccessNotePending {
			return true
		}
	}
	return false
}

// ContinuedStall reports a run the carry-out made live again to carry on a step
// the harness stopped, without charging another developer attempt. It is what
// such a run is recognized by afterwards, and it has to
// be the continuation rather than the environmental account of the stoppage:
// a run that is going again has not stopped, so that account is cleared as the
// re-entry is written, and the continuation is the half of the record that
// survives it.
//
// The most recent continuation is the whole of the answer, for the reason it is
// the whole of what a granted round can be given back from: an earlier one
// describes a re-entry this run has already been through.
func (s State) ContinuedStall() bool {
	last := len(s.RepairContinuations) - 1
	return last >= 0 && s.RepairContinuations[last].Stall
}

// ContinuedCheckStage reports the latest decided repair continuing the checks
// the stage bound stopped, without charging another developer attempt.
func (s State) ContinuedCheckStage() bool {
	last := len(s.RepairContinuations) - 1
	return last >= 0 && s.RepairContinuations[last].CheckStage
}

// ContinuedInFreshSession reports the latest decided repair starting a fresh
// developer session, because the run recorded none to re-enter.
func (s State) ContinuedInFreshSession() bool {
	last := len(s.RepairContinuations) - 1
	return last >= 0 && s.RepairContinuations[last].FreshSession != ""
}

// ReturnGrantedRound gives back the granted repair round the most recent
// continuation consumed, and reports whether there was one to give back. It is
// the run's half of settling an environmental round: the item's own record keeps
// the grant, and this is what stops the grant reading as carried out.
//
// The most recent continuation is the whole of what can be returned, because it
// is the one that bought the round now settling. An earlier one bought a round
// that was already judged on its own merits.
func (s *State) ReturnGrantedRound() bool {
	last := len(s.RepairContinuations) - 1
	// A settle asked twice for the same round finds the return already made: the
	// record is what the caller wanted it to be, and nothing more is given back.
	if last < 0 || s.RepairContinuations[last].Returned {
		return false
	}
	// A continuation the harness made itself spent no grant, so there is none
	// to give back.
	if s.RepairContinuations[last].ByHarness {
		return false
	}
	s.RepairContinuations[last].Returned = true
	return true
}

// RepairBudget is how many repair attempts this run may make in total: what the
// project configured, plus what triage has granted it since. It is derived here
// rather than at each reader because the two have to agree — the loop that stops
// spending and the prompt that tells a developer which attempt of how many this
// is are the same budget said twice, and a budget that read differently in the
// two would hand back an attempt describing itself as the last.
func (s State) RepairBudget(configured int) int {
	if configured < 0 {
		configured = 0
	}
	return configured + s.GrantedRepairAttempts()
}

// OperatorHeld reports how much of this run's elapsed time the operator's hold
// accounts for. It bounds nothing — nothing bounds an operator — and is the
// ledger's answer to why a run took as long as it did.
func (s State) OperatorHeld() time.Duration {
	return time.Duration(s.OperatorHeldSeconds) * time.Second
}

// PreservedWorkNotePending reports a retired checkout whose recovery note has
// neither reached its work item nor been recorded as having none to go on.
func (s State) PreservedWorkNotePending() bool {
	return s.PreservedWorkRef != "" && s.PreservedWorkNotedAt == nil && s.PreservedWorkNoteUndeliverable == ""
}

// Outstanding reports that a run still owes a step somebody has to take. A run
// that never reached a terminal status was interrupted mid-flight. A terminal
// run with nothing integrated owes nothing: its artifacts are deliberately
// preserved. An integrated one owes cleanup until it reaches the complete
// phase, because integration is what schedules the removal of the artifacts
// that produced it, and it owes the answer to a merge the forge queued for as
// long as that merge is unresolved — the forge performs it minutes after the
// run itself is over, and what it did with it has to be found out.
func (s State) Outstanding() bool {
	if s.SchedulingWaitClearFailure != "" {
		return true
	}
	// A note about the merge queue admission the run could not write is owed
	// until the change lands, whose own note on the item says the same and more.
	if s.MergeQueueNoteOwed != nil && s.Integration == nil {
		return true
	}
	if s.Retirement != nil {
		return s.Retirement.NotedAt == nil
	}
	if !s.Status.Terminal() {
		return true
	}
	if s.Integration == nil {
		return false
	}
	// A drop found and written down whose item and docket were not yet told is
	// owed the rest of that settlement, whichever way the change was promoted.
	if s.MergeDropUnsettled() {
		return true
	}
	if s.ConfigComparison != nil && s.ConfigComparison.Pending {
		return true
	}
	// A landing whose checks the record says are still running is owed a
	// settlement: the process running them either still holds the run, in which
	// case the sweep leaves it alone, or died, in which case the landing is
	// unverified and its checkout is standing.
	if s.LandingChecks != nil && !s.LandingChecks.Finished() {
		return true
	}
	queued := s.PullRequest != nil && s.PullRequest.MergeQueued
	// A landing through the pull request that ended with the forge neither having
	// merged it nor holding the merge landed nowhere: the run stopped and handed
	// the item to a person, and the harness owes it nothing until a re-arm queues
	// the merge again. Counting it outstanding would have every sweep settle it
	// against a local target it never meant to move.
	if s.Integration.ThroughPullRequest && !queued && (s.PullRequest == nil || !s.PullRequest.Merged) {
		return false
	}
	return s.Phase != PhaseComplete || queued
}

// AwaitingForge reports a promotion whose publication the forge has not
// finished: the run is over, its change is on the target branch, and the pull
// request that carries it to the remote is not recorded merged. A merge the
// forge still has queued is one of these, and so is one it dropped — the drop
// is the moment somebody has to be told about, and the waiting goes on until a
// person or a later sweep resolves it.
//
// It is deliberately not Outstanding above, which asks whether the harness still
// owes a step: a dropped merge stops the harness owing anything the moment the
// run is settled, and the publication is still not on the remote. The two are
// separate questions and reading one for the other is what let a settled run's
// unpublished promotion stop being counted anywhere.
func (s State) AwaitingForge() bool {
	if s.Retirement != nil {
		return false
	}
	if !s.Status.Terminal() || s.Integration == nil {
		return false
	}
	if s.PullRequest == nil {
		return s.PublicationUnrecorded()
	}
	// A publication handed back for a fresh run, or already superseded by its
	// landing, is not awaited: nothing is waiting on this request.
	if s.PullRequest.HandedBack != nil || s.PullRequest.Superseded != "" {
		return false
	}
	return !s.PullRequest.Merged
}

// lostPublicationAccount is the clause every account of an unrecorded
// publication carries, and the one thing that tells such a record from a local
// promotion: a purely local run promotes and records no request and no failure,
// so the record itself carries nothing else that says the run was publishing.
// The account is what the run writes in place of the request it does not hold,
// and it is written and read through the two functions below so a reader
// selects on exactly the sentence the writer wrote.
const lostPublicationAccount = "its record holds no pull request for branch"

// LostPublication is what a publishing run records about a promotion whose
// pull request it does not hold: the branch, because the branch is the one
// durable handle the forge can still be asked by, and the sweep, because the
// sweep is what turns the account into a request on the record.
func LostPublication(runID, workItemID, targetBranch, branch string) string {
	return fmt.Sprintf("run %s promoted %s into %s and %s %s, so nothing was asked of the forge; `yoyo reconcile` looks the request up on the forge by that branch, records it, and arms its merge",
		runID, workItemID, targetBranch, lostPublicationAccount, branch)
}

// PublicationUnrecorded reports a promotion whose record says it published and
// holds no request: the run is over, its change is on the target branch, its
// reviewer approved it, and what stands in place of the request is the account
// a publishing run writes when it reaches its promotion with none. It is the
// one reading the docket, the status line, and the recovering sweep all take
// of that record, so a promotion in this state is named everywhere a
// publication is before anything has asked the forge about it. The approving
// verdict is asked for as well as the promotion, because a reader that goes on
// to publish the change must not infer the approval from the promotion.
func (s State) PublicationUnrecorded() bool {
	return s.Status.Terminal() &&
		s.Integration != nil &&
		s.PullRequest == nil &&
		s.ReviewDecision == ReviewApprove &&
		strings.TrimSpace(s.Branch) != "" &&
		strings.Contains(s.PublishFailure, lostPublicationAccount)
}

// PublicationUnarmed reports a promotion whose record holds its pull request
// and says nothing ever asked the forge to merge it: the run is over, its change
// is promoted, its reviewer approved it, and the request is neither merged, nor
// queued, nor dropped, with no account of anything having gone wrong beside it.
// A merge the run asked for leaves one of those marks whichever way the forge
// answered, so a record without any of them is a merge nobody made.
//
// Until yoyodyne-ifd.429.31 this state was read as the operator's, and its only
// exit was a person merging the request on the forge. It is now what the docket
// puts to the development manager at once, what the re-arm verb arms on her
// decision, and what a re-run may hand back for a fresh run; this predicate is
// the one reading all three, and the status line, take of it.
//
// A request the forge has closed is excluded: there is nothing left on the forge
// to arm, so the one answer is a re-run, and PublicationUnasked is what says so.
func (s State) PublicationUnarmed() bool {
	return s.PublicationUnasked() && !s.PullRequest.Closed()
}

// PublicationUnasked is PublicationUnarmed with a request the forge closed kept
// in: a promotion whose request nothing ever asked the forge to merge, and that
// nobody has yet handed back for a fresh run. It is what the docket puts to the
// development manager and what a re-run may hand back; whether a re-arm is also
// offered is PublicationUnarmed's.
func (s State) PublicationUnasked() bool {
	if !s.Status.Terminal() || s.Integration == nil || s.PullRequest == nil {
		return false
	}
	published := s.PullRequest
	return s.ReviewDecision == ReviewApprove &&
		!published.Merged &&
		!published.MergeQueued &&
		published.HandedBack == nil &&
		s.MergeDrop == nil &&
		strings.TrimSpace(s.PublishFailure) == ""
}

// Discharges reports whether this run closes its work item. It is the one
// derivation every closure site reads — the run's own completion, the sweep that
// settles a queued merge, and the sweep that finishes an interrupted run — so a
// change that integrates cannot be closed by one of them and left open by
// another.
//
// Two readers of the same change answer it, and either one saying "this is not
// the work" leaves the item open. The developer's claim is one, and the
// reviewer's approval is the other: the claim decides by default and its default
// is the one nobody writes, so an approval that reads the change as evidence is
// the only thing standing between a diagnosis and the closure it would otherwise
// get. yoyodyne-ifd.284 is what that costs when the second reader has nowhere to
// say it.
//
// A release item's run never discharges it: its tag is still owed when its
// notes land (ReleaseTagOwed). Nor does a run that leaves environments its item
// names still to be checked: the criteria they serve were never judged, so the
// item stays open for the development manager (LeavesEnvironmentsToCheck).
func (s State) Discharges() bool {
	return s.LandingDischarges() && s.ApprovalDischarges() && !s.Escalated() && strings.TrimSpace(s.ReleaseTagOwed) == "" &&
		!s.LeavesEnvironmentsToCheck()
}

// OwesReleaseTag reports a run whose item is left open because its release
// notes landed and its tag is still owed. Whether the developer claimed the
// landing as the work or as evidence, and whether the reviewer approved it as
// either, does not change that: the notes are on the target branch, and the cut
// itself refuses notes that are not ready, so the item is parked in the form
// the release step cuts (releasecut.TagOwedParking). A raise, a raise for
// design, and a claim that could not be read are each something else.
func (s State) OwesReleaseTag() bool {
	return strings.TrimSpace(s.ReleaseTagOwed) != "" && !s.Escalated() && !s.RaisedForDesign() && s.LandingProblem == ""
}

// DiedBeforeClaiming reports a run that failed before it took its work item.
//
// It is the one failure that leaves nothing at all behind: no blocker, because
// the item was never taken and nothing could write one on it, and no branch or
// checkout, because the worktree is cut immediately after the claim. Everything
// that decides whether a failure is worth somebody's attention reads one of those
// two, so without this the whole class reads as nothing having happened — which
// is how yoyodyne-ifd.285 was dispatched twenty-nine times in twenty hours and
// reached no surface anybody looks at.
//
// The worktree is asked as well as the claim time because the claim time is a
// field yoyodyne-ifd.338 added: every record written before it carries none
// however far the run actually got, and a run with a checkout got past the claim
// whatever its record lost.
//
// It is here rather than beside either caller because two of them ask it — what
// the docket records, and whose move a reader is told follows — and two
// derivations of one fact are two answers about the same run.
func (s State) DiedBeforeClaiming() bool {
	return s.Status == StatusFailed &&
		s.WorkItemClaimedAt == nil &&
		strings.TrimSpace(s.WorktreePath) == "" &&
		strings.TrimSpace(s.Failure) != ""
}

// EndedBeforeClaiming reports a run that ended without succeeding before it took
// its work item: failed, cancelled or out of time, with no claim time and no
// checkout. It is DiedBeforeClaiming widened to the run that was cancelled or
// timed out on its way to the claim, such as a run whose tracker write marking
// the item taken failed and that was then stopped. Such a run never held the
// item, so a re-run claim spent on it bought nothing.
func (s State) EndedBeforeClaiming() bool {
	switch s.Status {
	case StatusFailed, StatusCancelled, StatusTimedOut:
	default:
		return false
	}
	return s.WorkItemClaimedAt == nil && strings.TrimSpace(s.WorktreePath) == ""
}

// DiedInItsOwnProcess reports a run that failed inside its own process, handing
// nobody a blocker and integrating nothing, with an account of what killed it.
//
// It is the ending that leaves a stoppage nothing announces. A run whose process
// was killed is settled by a sweep, which blocks the item when the change
// survives; a run that fails inside its own process deliberately writes no
// blocker, because the harness may yet resume it and a blocked item is one it
// would refuse to resume. The item is left claimed, the change is left on its
// branch, and every rule that decides whether a failure is worth somebody's
// attention by reading a blocker reads this as nothing having happened.
//
// It says nothing about whether the change survived, which is a separate
// question each caller asks its own way: the docket asks the run's own removal
// flags at the moment of the death, and the hold the pull reads asks the
// repository. It is here rather than beside either of them because both ask it,
// and two derivations of one fact are two answers about the same run.
func (s State) DiedInItsOwnProcess() bool {
	return s.Status == StatusFailed &&
		s.Integration == nil &&
		strings.TrimSpace(s.Failure) != ""
}

// Escalated reports a run either role ended by saying the work item cannot be
// met as it stands. Nothing is integrated on such a run, the item is parked, and
// what the run produced is a decision for the development manager.
//
// It is asked of the record rather than carried as a field of its own, because
// each role already writes the verb where its own vocabulary lives: the
// developer's is a landing outcome and the reviewer's is a review decision, and a
// third field would be a second answer either of them could contradict.
func (s State) Escalated() bool {
	return s.LandingOutcome == LandingEscalate || s.ReviewDecision == ReviewEscalate
}

// EscalatedBy names the role that raised it, and is empty on every run nobody
// escalated. The reviewer is answered for first because it is the later of the
// two readers: a developer that escalates ends the run before any review, so a
// record carrying the reviewer's verb is one the reviewer raised.
func (s State) EscalatedBy() domain.AgentRole {
	switch {
	case s.ReviewDecision == ReviewEscalate:
		return domain.RoleReviewer
	case s.LandingOutcome == LandingEscalate:
		return domain.RoleDeveloper
	default:
		return ""
	}
}

// EscalationReason is the account the role that raised it gave, in its own
// words. It is the whole of what the development manager decides from, so it is
// read from whichever channel the raiser wrote it in rather than summarized
// anywhere.
func (s State) EscalationReason() string {
	switch {
	case s.ReviewDecision == ReviewEscalate:
		return s.ReviewSummary
	case s.LandingOutcome == LandingEscalate:
		return s.LandingReason
	default:
		return ""
	}
}

// raiseParkingOpening is how the parking an unmeetable raise places on its item
// opens, up to the run identifier and after it. It is spelled once here because
// two packages read it: the run that raises writes it, and the conversation that
// releases the parking reads it back to know the release is the one that ends a
// raise rather than one that lifts somebody's deferral.
const (
	raiseParkingOpening = "yoyodyne run "
	raiseParkingRaised  = " raised this item as one that cannot be met as it stands"
)

// RaiseParking is the parking reason an unmeetable raise places on its item: the
// raising run, what that parking waits on, and the raiser's own account.
func RaiseParking(runID, account string) string {
	return raiseParkingOpening + runID + raiseParkingRaised +
		"; it is with the development manager to decide and is not to be started again until its owner amends and releases it or she retires the raise: " + account
}

// RaisedBy reports the run whose unmeetable raise placed a parking, and whether
// the parking is one at all. A parking anybody else wrote — a deferral, a run's
// evidence landing — reports nothing.
func RaisedBy(parking string) (string, bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(parking), raiseParkingOpening)
	if !found {
		return "", false
	}
	runID, _, found := strings.Cut(rest, raiseParkingRaised)
	if !found || !ValidRunID(runID) {
		return "", false
	}
	return runID, true
}

// LandingDischarges is the developer's half of the question above: whether what
// this run claimed about its own change closes the item.
//
// It answers no in exactly four cases: a claim of evidence, a claim that the
// item cannot be met as it stands, a raise that it waits on the architect's
// design, and a claim that arrived unreadable. Everything else discharges, which
// is every run that claimed nothing and every run recorded before this channel
// existed.
func (s State) LandingDischarges() bool {
	return s.LandingOutcome != LandingEvidence && s.LandingOutcome != LandingEscalate &&
		s.LandingOutcome != LandingNeedsDesign && s.LandingProblem == ""
}

// RaisedForDesign reports a run its developer ended by raising that the item
// waits on the architect's design (docs/designs/needs-design-gate.md). Nothing
// is integrated on such a run, and the item goes back open and labelled
// needs-design with the developer's question, which is LandingReason, rather
// than parked. It is not an escalation: nothing is put to the development
// manager, and the label is what holds the item.
func (s State) RaisedForDesign() bool {
	return s.LandingOutcome == LandingNeedsDesign
}

// ApprovalDischarges is the reviewer's half: whether the approval this change
// was integrated on is one that closes the item.
//
// A verdict that recorded nothing about what it approves discharges, which is
// every run reviewed before an approval said which it was, and every run whose
// change was never approved at all — the closure sites all ask this of a change
// that integrated, and nothing integrates without an approval.
func (s State) ApprovalDischarges() bool {
	return s.ReviewApproves != ApprovesEvidence
}

// LandingImpediment is the work item this run's landing named as what its own
// item now waits for, and is empty where the landing named nothing the harness
// could use. Whether a named one is usable was decided against the tracker when
// the claim was read, so this only reads the answer back.
//
// An item naming itself answers empty whatever is stored, which the validation
// above also refuses. The derivation is total on purpose: it decides where an
// integrated change's item goes, and a record that reached here malformed must
// take the parking rather than drive a dependency write the tracker refuses.
func (s State) LandingImpediment() string {
	impediment := strings.TrimSpace(s.LandingBlockedBy)
	if impediment == s.WorkItemID {
		return ""
	}
	return impediment
}

// Parks reports an item this run returns to the backlog parked, which is what an
// undischarged run does unless its landing named the impediment it waits for. It
// is derived here beside the closure so that both settlement sites — the run's
// own and the sweep that finishes an interrupted one — put the item in the same
// place.
//
// A claim that could not be read parks too. The marker would have come out of
// the same block the outcome did, so there is nothing to hold the item back with,
// and an item returned bare is one selection picks again immediately. So does an
// item the reviewer approved evidence for: the marker is the developer's channel
// and a reviewer has none, which leaves the parking as the only disposition that
// holds such an item back. And so does an escalated item, which carries no marker
// by contract: the parking is what holds it while the development manager
// decides, and her decision is what releases it.
//
// An item whose settlement found a reason to leave it open for a fresh run
// (LandingLeftOpen) is not parked either.
func (s State) Parks() bool {
	// A release owed its tag is parked for it whatever else its landing named,
	// because that parking is what the release step reads to cut it.
	if s.OwesReleaseTag() {
		return true
	}
	return !s.Discharges() && !s.RaisedForDesign() && s.LandingImpediment() == "" && strings.TrimSpace(s.LandingLeftOpen) == ""
}

// LandsEvidence reports a run that left its item open only because its change
// is evidence rather than the work: the developer claimed so, or the reviewer
// approved it so. An escalation, a raise for design, an unreadable claim, and a
// release still owed its tag are each something else, with their own parking.
func (s State) LandsEvidence() bool {
	if s.LandingProblem != "" || s.Escalated() || s.RaisedForDesign() || s.OwesReleaseTag() {
		return false
	}
	return s.LandingOutcome == LandingEvidence || (s.LandingDischarges() && !s.ApprovalDischarges())
}

// validateIndependentInvocations enforces what an integrated change claims: two
// separate provider invocations, each with its own recorded session and its own
// declared model selector. A missing or reused session identity means nothing
// independent was proven, so it must never appear alongside integration.
func (s State) validateIndependentInvocations() []error {
	if s.Document != nil {
		if strings.TrimSpace(s.ReviewSessionID) == "" || strings.TrimSpace(s.ReviewModel) == "" {
			return []error{errors.New("document integration requires an independent reviewer session and model")}
		}
		if s.Document.AuthorSession != "" && s.Document.AuthorSession == s.ReviewSessionID && s.Document.AuthorBackend == string(s.Backend) && s.Document.AuthorAccount == s.AccountAlias {
			return []error{errors.New("document integration cannot reuse the author session")}
		}
		return nil
	}
	if s.Headers != nil {
		// The harness wrote the change; the reviewer's session is the only
		// invocation there is.
		if strings.TrimSpace(s.ReviewSessionID) == "" || strings.TrimSpace(s.ReviewModel) == "" {
			return []error{errors.New("the weekly header landing requires an independent reviewer session and model")}
		}
		return nil
	}
	if s.OutsideFile != nil {
		// The harness fetched and wrote the change; the reviewer's session is the
		// only invocation there is.
		if strings.TrimSpace(s.ReviewSessionID) == "" || strings.TrimSpace(s.ReviewModel) == "" {
			return []error{errors.New("bringing a file in requires an independent reviewer session and model")}
		}
		return nil
	}
	var problems []error
	// Compare the normalized identifiers: two sessions that differ only in
	// surrounding whitespace are one session, and must not read as independent.
	developer := strings.TrimSpace(s.ProviderSessionID)
	reviewer := strings.TrimSpace(s.ReviewSessionID)
	if developer == "" || reviewer == "" {
		problems = append(problems, errors.New("integration requires recorded developer and reviewer session identifiers"))
	} else if developer == reviewer {
		problems = append(problems, errors.New("integration requires distinct developer and reviewer session identifiers"))
	} else if s.AuthoredBy(reviewer) {
		problems = append(problems, errors.New("integration requires a reviewer session that wrote no part of the change"))
	}
	if strings.TrimSpace(s.ProviderModel) == "" || strings.TrimSpace(s.ReviewModel) == "" {
		problems = append(problems, errors.New("integration requires recorded developer and reviewer model selectors"))
	}
	return problems
}

// Validate rejects integration evidence that cannot describe a real promotion.
func (i Integration) Validate() error {
	var problems []error
	if strings.TrimSpace(i.TargetBranch) == "" {
		problems = append(problems, errors.New("integration.target_branch is required"))
	} else if !validLocalBranch(i.TargetBranch) {
		problems = append(problems, errors.New("integration.target_branch must be a local branch name"))
	}
	for _, commit := range []struct {
		field string
		value string
	}{
		{field: "source_commit", value: i.SourceCommit},
		{field: "target_commit", value: i.TargetCommit},
		{field: "previous_target_commit", value: i.PreviousTargetCommit},
	} {
		if !commitPattern.MatchString(commit.value) {
			problems = append(problems, fmt.Errorf("integration.%s is invalid", commit.field))
		}
	}
	if i.SourceCommit != "" && i.SourceCommit == i.PreviousTargetCommit {
		problems = append(problems, errors.New("integration did not move the target"))
	}
	// Integration is fast-forward only: the target ends up at exactly the commit
	// the harness created. Any other pair describes a merge or a reset that this
	// harness never performs, so it is rejected rather than recorded.
	if i.SourceCommit != "" && i.TargetCommit != "" && i.SourceCommit != i.TargetCommit {
		problems = append(problems, errors.New("integration.target_commit must equal the fast-forwarded source_commit"))
	}
	return errors.Join(problems...)
}

// phaseOrder lists the phases in the order a run reaches them, so evidence can
// be checked against the step that must have produced it.
var phaseOrder = []Phase{
	PhaseDeveloping, PhaseChecking, PhaseReviewing,
	PhaseIntegrating, PhaseCompleting, PhaseCleaningUp, PhaseComplete,
}

// reached reports whether this phase is at or past the given one. An unknown
// phase reaches nothing: it is already rejected as invalid, and treating it as
// satisfying an ordering would let a malformed record pass a coherence check.
func (p Phase) reached(other Phase) bool {
	position := func(phase Phase) int {
		for index, candidate := range phaseOrder {
			if candidate == phase {
				return index
			}
		}
		return -1
	}
	self, target := position(p), position(other)
	return self >= 0 && target >= 0 && self >= target
}

// PhaseShown is a recorded phase as a surface prints it: the phase itself where
// this build knows it, and where it does not — one a newer build wrote — unknown
// with the value the record holds. It is for the read model's projections of a
// run, which surfaces print as they are; anything deciding from a phase reads
// State.Phase.
func PhaseShown(p Phase) Phase {
	if p == "" || p.Valid() {
		return p
	}
	return Phase("phase " + UnknownValueShown(string(p)))
}

func (p Phase) Valid() bool {
	switch p {
	case PhaseDeveloping, PhaseChecking, PhaseReviewing, PhaseIntegrating, PhaseCompleting, PhaseCleaningUp, PhaseComplete:
		return true
	default:
		return false
	}
}

func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusRunning, StatusSucceeded, StatusFailed, StatusCancelled, StatusTimedOut:
		return true
	default:
		return false
	}
}

func (s Status) Terminal() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusCancelled || s == StatusTimedOut
}

// InFlight reports a run that is still going: reserved and not yet ended,
// whatever phase it is in — a run integrating is as much in flight as one
// developing. It is the complement of Terminal over the valid statuses, and it
// is stated once, here, because three readers have to agree on it: the store's
// listing of incomplete runs, the status surface's count of running runs, and
// the scheduler's reading of which items hold a developer slot and an epic. A
// run that failed, whatever it left behind and whatever a person has yet to
// decide about it, is a record and not one of these.
func (s Status) InFlight() bool {
	return s == StatusPending || s == StatusRunning
}

// HoldsDeveloperSlot reports a run counted against
// execution.max_concurrent_developers: one in flight, not paused on work its
// item waits on, and not waiting for its epic (EpicWait), on the reading guard
// hold (ReadingGuardWait), or for the forge's checks on a pushed commit
// (CIWait), which give its slot back for the same reason. A dependency pause is recorded as the run exits, so the run
// behind it has no process and spends nothing until that work closes, and a slot
// it went on holding would be throughput lost for as long as the wait lasts — on
// 2026-09-27 that was nineteen hours beside a ready queue. It keeps its claim,
// its branch, its worktree, and its session, and is still in flight in every
// other sense: continuing it takes a slot again under the same limit, through
// Store.ReclaimSlot. The reservation, the scheduler's free slots, the triage
// actions' slot check, and the status's running line all count by this, so what
// each says is free is one fact. Each of them also leaves out a run whose
// worker's process is gone, which needs the store to ask, by the one rule
// Store.HoldsDeveloperSlotNow holds.
//
// A confirmed document's landing holds no developer slot either: it is counted
// against execution.document_landings instead (HoldsDocumentLanding), so a
// landing never waits on development and development never waits on a landing.
// Nor does a run that brings a file in, which is counted on its own
// (HoldsOutsideFileLanding).
//
// Nor does an approved change waiting at its merge step for GitHub to be
// reachable again (ForgeWait): no developer works on it while it waits, and an
// outage can last hours. Once GitHub answers it carries on with its merge
// without asking for a slot back, because the merge spends no provider and
// waiting for a slot would only hold back a change that is ready to land; the
// scheduler counts it again from then until the run ends.
func (s State) HoldsDeveloperSlot() bool {
	return s.Status.InFlight() && !s.AwaitsContinuation() && s.ForgeWait == nil && !s.HarnessAuthored()
}

// HoldsDocumentLanding reports a run counted against
// execution.document_landings: a confirmed document's landing in flight.
func (s State) HoldsDocumentLanding() bool {
	return s.Status.InFlight() && (s.Document != nil || s.Headers != nil)
}

// AwaitingMergeQueue reports a run whose approved change waits in a merge
// queue: the run ended once its change was admitted, and nothing has landed it
// or handed it back yet. Such a run holds its item's claim and no developer
// slot.
func (s State) AwaitingMergeQueue() bool {
	return s.MergeQueue != nil && s.Status == StatusSucceeded && s.Integration == nil
}

// SlotMoveUnrecorded reports a move to another developer slot the run's event
// log does not say yet.
func (s State) SlotMoveUnrecorded() bool {
	if s.SlotMoveSays() == "" {
		return false
	}
	return s.SlotMoveRecorded == nil || !s.SlotMoveRecorded.Equal(s.Routing.Slot.RecordedAt)
}

// updatesPullRequestBranch reports a run selected to update the pull request
// carried by the named branch, which is a branch an earlier run cut.
func (s State) updatesPullRequestBranch(branch string) bool {
	return s.Selection != nil && s.Selection.UpdatePullRequest != nil && s.Selection.UpdatePullRequest.Branch == branch
}
