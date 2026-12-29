package runstate

// What the merge queue's worker verified, kept beside the queue's record:
// docs/designs/merge-queue-design.md, sections 6.1 and 7. An
// admitted entry is verified as a generation — one candidate built from one
// target base and the entry's approved head — and the protected-path gate, the
// checks and the review are each recorded against that generation's binding, a
// digest of everything that makes the candidate what it is. Evidence recorded against one binding
// is no evidence about another, so a generation whose base, heads, candidate,
// content, check configuration, or author changes is a new generation that
// earns its own checks and review from nothing.
//
// The record is one file per entry, written whole by the queue's worker and
// by nothing else: a write presents the worker lease for the queue, so two
// processes never write one entry's generations, and a write cannot be made by
// a caller that does not hold the queue. A save that fails is read back before
// it is answered, as an admission's is.
//
// Nothing here builds a candidate, runs a check, or asks for a review; the
// orchestrator's merge queue worker does those and records them here. Nothing
// here moves a branch either: a verified generation is evidence that a later
// promotion reads, under the promotion lease, and checks again then.

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// MergeQueueGenerationSchemaVersion is 1 and has never changed.
const MergeQueueGenerationSchemaVersion = 1

// maxMergeQueueGenerations bounds how many generations one entry keeps. Each
// one is a candidate the target moved out from under, so an entry past this is
// one the target never stops moving under, and that is somebody's to look at
// rather than a record to grow without end.
const maxMergeQueueGenerations = 200

// maxMergeQueueEvidenceText bounds the free text a piece of evidence carries:
// a reviewer's summary, or why a stage did not finish.
const maxMergeQueueEvidenceText = 4 << 10

// maxMergeQueueRefusedPaths bounds the refused paths a generation records,
// as a replay conflict's paths are bounded.
const maxMergeQueueRefusedPaths = MaxConflictedPaths

// maxMergeQueueLaunches bounds the processes one generation records: one per
// configured check and one review, each attempt, for as many attempts as a
// generation that keeps being interrupted plausibly takes.
const maxMergeQueueLaunches = 500

// maxMergeQueueInstalls bounds a generation's install records: one for each
// declared step in each checkout its stages use, the candidate's and its
// base's, with room for a project that declares many steps.
const maxMergeQueueInstalls = 64

// MergeQueueCheckConfiguration is the checks a generation is verified by: the
// commands the project configured, in order, and a digest of them. A
// configuration that changes is a different gate, so the digest is part of a
// generation's binding.
type MergeQueueCheckConfiguration struct {
	Commands []string `json:"commands"`
	Digest   string   `json:"digest"`
	// Declared is the list the project declared for the queue
	// (config.MergeQueueChecks) and its digest, recorded beside what the
	// candidate was checked by so a reader sees the declaration and not only its
	// outcome; Commands is that list and anything the queue added to this
	// candidate's run besides. Nil where the project declares none and every
	// configured check is run whole. It is not part of what Same compares: the
	// commands and their digest already are the checks.
	Declared *MergeQueueDeclaredChecks `json:"declared,omitempty"`
	// ForgeChecks is the forge's required checks that stand in for the full
	// local run, set only where checks on CI chose the quick local checks as
	// Commands ("GitHub's required checks as the queue's full check" in
	// docs/designs/merge-queue-landing-through-github.md). A candidate verified
	// by such a configuration lands only where those checks passed on its own
	// commit (Gate). They are part of the digest, so a configuration that adds
	// or drops them is a different check set.
	ForgeChecks []string `json:"forge_checks,omitempty"`
}

// NewMergeQueueForgeConfiguration records the quick local checks a candidate
// is verified by where the forge's required checks stand in for the rest:
// commands is what runs on this machine, quick the project's short list it was
// drawn from, and forge the required checks the candidate's own commit must
// pass on the forge.
func NewMergeQueueForgeConfiguration(commands, quick, forge []string) MergeQueueCheckConfiguration {
	configuration := NewMergeQueueDeclaredConfiguration(commands, quick)
	configuration.ForgeChecks = append([]string(nil), forge...)
	configuration.Digest = configuration.digest()
	return configuration
}

// digest is what the configuration's Digest must be: its commands', and with
// the forge's required checks covered too where it names any.
func (c MergeQueueCheckConfiguration) digest() string {
	commands := checkConfigurationDigest(c.Commands)
	if len(c.ForgeChecks) == 0 {
		return commands
	}
	sum := sha256.New()
	writeBound(sum, "merge-queue-checks-with-forge/1")
	writeBound(sum, commands)
	for _, name := range c.ForgeChecks {
		writeBound(sum, name)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// MergeQueueDeclaredChecks is a project's declared list of queue checks.
type MergeQueueDeclaredChecks struct {
	Commands []string `json:"commands"`
	Digest   string   `json:"digest"`
}

// NewMergeQueueDeclaredConfiguration records the checks a candidate is verified
// by where the project declared a list: commands is what runs, declared the
// project's list, which commands may add to.
func NewMergeQueueDeclaredConfiguration(commands, declared []string) MergeQueueCheckConfiguration {
	configuration := NewMergeQueueCheckConfiguration(commands)
	configuration.Declared = &MergeQueueDeclaredChecks{Commands: append([]string(nil), declared...), Digest: checkConfigurationDigest(declared)}
	return configuration
}

// NewMergeQueueCheckConfiguration records a project's configured checks.
func NewMergeQueueCheckConfiguration(commands []string) MergeQueueCheckConfiguration {
	return MergeQueueCheckConfiguration{Commands: append([]string(nil), commands...), Digest: checkConfigurationDigest(commands)}
}

// Adding is the configuration with each of commands it does not already run
// added after its own, in the order given, and its digest made again. It is
// how a candidate of several entries runs every check any of its entries
// needs: each entry's checks are chosen as they would be alone and the first
// entry's are added to. What the configuration declared, and the forge's
// required checks, are kept as they were.
func (c MergeQueueCheckConfiguration) Adding(commands []string) MergeQueueCheckConfiguration {
	out := c
	out.Commands = slices.Clone(c.Commands)
	added := false
	for _, command := range commands {
		if !slices.Contains(out.Commands, command) {
			out.Commands = append(out.Commands, command)
			added = true
		}
	}
	if !added {
		return c
	}
	out.Digest = out.digest()
	return out
}

// Same reports whether two configurations are the same checks in the same
// order.
func (c MergeQueueCheckConfiguration) Same(other MergeQueueCheckConfiguration) bool {
	if c.Digest != other.Digest || len(c.Commands) != len(other.Commands) {
		return false
	}
	for index := range c.Commands {
		if c.Commands[index] != other.Commands[index] {
			return false
		}
	}
	return true
}

func checkConfigurationDigest(commands []string) string {
	sum := sha256.New()
	writeBound(sum, "merge-queue-checks/1")
	for _, command := range commands {
		writeBound(sum, command)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// writeBound writes one field length-first, so no two lists of fields digest
// alike by moving text across a boundary.
func writeBound(sum interface{ Write([]byte) (int, error) }, field string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(field)))
	_, _ = sum.Write(length[:])
	_, _ = sum.Write([]byte(field))
}

// MergeQueueGeneration is one candidate for one admitted entry and what was
// learned about it. Everything above CreatedAt is the generation's binding and
// is fixed when the generation is recorded; the evidence below it is added as
// the worker earns it.
type MergeQueueGeneration struct {
	// Number is the generation's place among its entry's, from 1.
	Number     uint64 `json:"number"`
	EntryID    string `json:"entry_id"`
	EntryOrder uint64 `json:"entry_order"`
	// TargetBranch and TargetBase are the target the candidate was built on, as
	// the authoritative branch stood when it was read.
	TargetBranch string `json:"target_branch"`
	TargetBase   string `json:"target_base"`
	// Heads are the approved heads merged onto the base, in the order they were
	// merged, one for each entry of Entries.
	Heads []string `json:"heads"`
	// Entries are the entries the candidate carries, in the order their heads
	// were merged; the first is always the one EntryID names. It is absent on a
	// generation recorded before it was kept, which is read as a list of one
	// (CandidateEntries, mergequeuecandidateentries.go).
	Entries []MergeQueueCandidateEntry `json:"entries,omitempty"`
	// CallsRecordedUnder is the run whose lines of the cost log hold the
	// provider calls made for this candidate, such as its review: the first
	// entry's. A call made for a candidate of several entries lists every
	// entry's run with its share on that one line (spendshares.go). It is fixed
	// when the generation is recorded, and absent on one recorded before it was
	// kept, whose calls were recorded under its entry's run.
	CallsRecordedUnder string `json:"calls_recorded_under,omitempty"`
	// Candidate is the commit the checks and the review judge, and Content is
	// its tree: what a promotion would put on the target.
	Candidate string `json:"candidate"`
	Content   string `json:"content"`
	// Checks is the configured checks the candidate is verified by.
	Checks MergeQueueCheckConfiguration `json:"check_configuration"`
	// AuthorSession is the provider session that wrote the entry's change, which
	// the candidate's reviewer must not be.
	AuthorSession string `json:"author_session"`
	// OtherAuthors are the other sessions that wrote part of the change, such as
	// the one that wrote it before a conflict was resolved in a new session. No
	// reviewer may be any of them either.
	OtherAuthors []string `json:"other_author_sessions,omitempty"`
	// CreatedAt is when the generation was recorded, which is before any check
	// ran on it.
	CreatedAt time.Time `json:"created_at"`

	// BuiltAhead is set on a candidate the worker built and checked while the
	// entry ahead of it was still being verified: its TargetBase is that
	// entry's candidate, not a commit the target has held. It can land only
	// once the target is exactly that commit. It is fixed when the generation
	// is recorded; it is not part of the binding because TargetBase already
	// is.
	BuiltAhead *MergeQueueAhead `json:"built_ahead,omitempty"`

	// Selection is which rule chose the entry this candidate was built for, and
	// why, in ordinary words. It is fixed when the generation is recorded, is
	// not part of the binding, and is absent on a generation recorded before
	// the queue kept it.
	Selection *MergeQueueSelection `json:"selection,omitempty"`

	// Checkout is where the candidate was checked out for its checks. It is
	// where the candidate is, not what it is, so it is not part of the binding.
	Checkout string `json:"checkout,omitempty"`
	// LastSequence is the last event written to the generation's own event
	// stream, which its checks and its review append to.
	LastSequence uint64 `json:"last_sequence,omitempty"`
	// Paths, CheckRun and Review are the three parts of the candidate's gate:
	// the protected-path gate asked of exactly what would land, the configured
	// checks, and an independent review.
	Paths    *MergeQueuePathEvidence   `json:"paths,omitempty"`
	CheckRun *MergeQueueCheckEvidence  `json:"checks,omitempty"`
	Review   *MergeQueueReviewEvidence `json:"review,omitempty"`
	// CIChecks is what the harness read of the forge's required checks on the
	// candidate commit, where the project has checks on CI switched on. It
	// stands in for the full local run only where CIChecksCount says it counts;
	// it is never part of the binding and never replaces the configured checks'
	// own record.
	CIChecks *MergeQueueCIEvidence `json:"ci_checks,omitempty"`
	// ForgePush is the candidate pushed to the forge for its required checks,
	// where they stand in for the full local run (Checks.ForgeChecks).
	ForgePush *MergeQueueForgePush `json:"forge_push,omitempty"`
	// ForgePushWait is the worker waiting for GitHub to be reachable again to
	// push this candidate for its required checks, after a try could not reach
	// it: the step, how many tries have failed since when, and when the next
	// is due. Only the worker's push writes it, with the rest of the
	// generation, and a try GitHub answers takes it off.
	ForgePushWait *MergeQueueGitHubWait `json:"forge_push_wait,omitempty"`
	// BaseCheck is a check that failed on the candidate, asked of the target at
	// the candidate's base, which is what says whether the failure is the
	// change's or the target's (ClassifyMergeQueueFailure in the orchestrator).
	BaseCheck *MergeQueueBaseEvidence `json:"base_check,omitempty"`
	// Interruptions are attempts at a stage that earned nothing and were set
	// aside: started and never ended, or ended without a result. Each is kept so
	// a reader can see why a stage ran twice.
	Interruptions []MergeQueueInterruption `json:"interruptions,omitempty"`
	// MachineWaits are what the generation's checks have spent waiting for a
	// machine that could not start programs (machinewait.go).
	MachineWaits []MachineWait `json:"machine_waits,omitempty"`
	// ReviewRouting is where this candidate's review stands on the reviewer's
	// endpoint pair, kept across the attempts set aside above. The candidate's
	// review is one logical operation: it moves from the primary to the alternate
	// at most once, and stays there. It is absent for a project whose reviewer
	// has no fallback, and a new generation, which is a new candidate, starts
	// without it.
	ReviewRouting *MergeQueueReviewRouting `json:"review_routing,omitempty"`
	// ShadowReview is the candidate's review made a second time on another
	// model for the trial execution.reviewer_models.shadow_merge_queue runs. It
	// decides nothing and is never evidence (mergequeueshadow.go).
	ShadowReview *MergeQueueShadowReview `json:"shadow_review,omitempty"`
	// Launches are the processes the generation's checks and review were
	// started as, each written down before it could do any work. They are what
	// a later worker reads, beside the stage's hold, to tell whether a process
	// an earlier worker started is still running before it starts another.
	Launches []MergeQueueLaunch `json:"launches,omitempty"`
	// Install is the last successful run of each of the project's declared
	// install steps in each checkout the generation's stages ran the project's
	// code in, without its output: what says whether a step is due again there
	// (docs/designs/project-dependencies-in-runs.md). It is not evidence about
	// the candidate and is not part of the binding.
	Install []InstallRun `json:"install,omitempty"`
	// Invalidated is set once the generation can no longer be promoted, and is
	// never cleared: a generation that stopped being promotable is replaced by a
	// new one rather than revived.
	Invalidated *MergeQueueInvalidation `json:"invalidated,omitempty"`
	// Split is the failed candidate cut into parts, written in the same save
	// as its invalidation and never changed after (mergequeuesplit.go). It is
	// nil on every other generation.
	Split *MergeQueueSplit `json:"split,omitempty"`
}

// Binding is the digest every piece of this generation's evidence names. A
// change to any field it covers changes it, so evidence recorded against one
// generation never answers for another.
func (g MergeQueueGeneration) Binding() string {
	sum := sha256.New()
	writeBound(sum, "merge-queue-generation/1")
	writeBound(sum, g.EntryID)
	writeBound(sum, fmt.Sprint(g.EntryOrder))
	writeBound(sum, g.TargetBranch)
	writeBound(sum, g.TargetBase)
	writeBound(sum, fmt.Sprint(len(g.Heads)))
	for _, head := range g.Heads {
		writeBound(sum, head)
	}
	writeBound(sum, g.Candidate)
	writeBound(sum, g.Content)
	writeBound(sum, g.Checks.Digest)
	writeBound(sum, g.AuthorSession)
	// Written only where there are some, so a generation recorded before other
	// authors were keeps its binding.
	for _, author := range g.OtherAuthors {
		writeBound(sum, author)
	}
	// A list of one says nothing EntryID and Heads do not, so only a candidate
	// of several entries writes its list, and every other generation keeps the
	// binding it had before the list was kept.
	if len(g.Entries) > 1 {
		writeBound(sum, "merge-queue-candidate-entries/1")
		for _, entry := range g.Entries {
			writeBound(sum, entry.EntryID)
			writeBound(sum, fmt.Sprint(entry.EntryOrder))
			writeBound(sum, entry.RunID)
			writeBound(sum, entry.WorkItemID)
			writeBound(sum, entry.Head)
		}
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// AuthoredBy reports a session that wrote any part of the entry's change.
func (g MergeQueueGeneration) AuthoredBy(session string) bool {
	return session == g.AuthorSession || slices.Contains(g.OtherAuthors, session)
}

// MergeQueueAhead is the candidate a generation was built on while that
// candidate's own entry was still being verified, and where the target stood
// then. While the target is still at OnTarget the candidate ahead may yet land;
// once the target is at the candidate itself it has landed as that commit; at
// anything else it did not, and the generation built on it can never land.
type MergeQueueAhead struct {
	EntryID    string `json:"entry_id"`
	Generation uint64 `json:"generation"`
	Candidate  string `json:"candidate"`
	OnTarget   string `json:"on_target"`
}

// MergeQueueSelection is the order rule that chose an entry for its candidate
// to be built, and why it chose it.
type MergeQueueSelection struct {
	// Rule names the rule in a few words.
	Rule string `json:"rule"`
	// Why says in ordinary words why that rule chose this entry, which entries
	// it went ahead of, and whether the tracker could not be read when it did.
	Why string `json:"why"`
	// Document says the entry chosen is a document entry. A choice made after
	// this candidate lands reads it to learn whether the last candidate the
	// queue landed was a document candidate, so a restart does not change that
	// choice.
	Document bool `json:"document,omitempty"`
	// PlacedFirst says the Lead Product Manager's placement of the entry's work
	// item first among its priority decided the choice.
	PlacedFirst bool `json:"placed_first,omitempty"`
	// DocumentPassedOver says documents were waiting and the document rule was
	// passed over for this choice, because the last candidate the queue landed
	// was a document candidate and ordinary code was waiting.
	DocumentPassedOver bool `json:"document_passed_over,omitempty"`
	// SharedWith are the further code entries that share the chosen entry's
	// candidate, in the order they were chosen, and NotShared each waiting
	// entry passed over for it with the reason
	// (docs/designs/merge-queue-design.md, section 5.2). The candidate is built,
	// checked, reviewed and landed with the chosen entry and every entry in
	// SharedWith together; the generation's Entries list them as applied, and
	// leaves out one whose head would not merge, which is handed back alone.
	// Both are empty on a
	// choice that considered no other entry, which is every choice with
	// execution.merge_queue_code_batch at 1 and every choice recorded before the
	// setting existed.
	//
	// On a document choice (Document), SharedWith are instead the further
	// document entries the candidate carries with the chosen entry, which are
	// built, checked, reviewed and landed with it, and NotShared each waiting
	// document left for the next document candidate with the reason
	// (section 5.1, "Waiting documents land together", of
	// docs/designs/merge-queue-design.md).
	SharedWith []string                  `json:"shared_with,omitempty"`
	NotShared  []MergeQueueNotSharedWith `json:"not_shared,omitempty"`
}

// MergeQueueNotSharedWith is one waiting entry a choice passed over for the
// chosen entry's candidate, and why it waits for a later one.
type MergeQueueNotSharedWith struct {
	EntryID string `json:"entry_id"`
	Reason  string `json:"reason"`
}

func (s *MergeQueueSelection) validate() error {
	problems := []error{mergeQueueText("selection rule", s.Rule, true), mergeQueueText("selection reason", s.Why, true)}
	for _, id := range s.SharedWith {
		if !mergeQueueEntryIDPattern.MatchString(id) {
			problems = append(problems, fmt.Errorf("the selection names %q as sharing the candidate, which is no entry id", id))
		}
	}
	for _, passed := range s.NotShared {
		if !mergeQueueEntryIDPattern.MatchString(passed.EntryID) {
			problems = append(problems, fmt.Errorf("the selection names %q as passed over, which is no entry id", passed.EntryID))
		}
		problems = append(problems, mergeQueueText("the reason an entry was not shared", passed.Reason, true))
	}
	return errors.Join(problems...)
}

// Same reports two selections that say the same thing.
func (s MergeQueueSelection) Same(other MergeQueueSelection) bool {
	return s.Rule == other.Rule && s.Why == other.Why && s.Document == other.Document && s.PlacedFirst == other.PlacedFirst &&
		s.DocumentPassedOver == other.DocumentPassedOver && slices.Equal(s.SharedWith, other.SharedWith) && slices.Equal(s.NotShared, other.NotShared)
}

func (a *MergeQueueAhead) validate(base string) error {
	var problems []error
	if !mergeQueueEntryIDPattern.MatchString(a.EntryID) || a.Generation == 0 {
		problems = append(problems, errors.New("the candidate it was built ahead on names no generation of an entry"))
	}
	if a.Candidate != base {
		problems = append(problems, fmt.Errorf("it was built ahead on %q, and its base is %q", a.Candidate, base))
	}
	if !commitPattern.MatchString(a.OnTarget) {
		problems = append(problems, fmt.Errorf("the target it was built ahead from, %q, is not a full commit id", a.OnTarget))
	}
	return errors.Join(problems...)
}

// MovedOffReason is why the generation stops being promotable when the target
// is found off its base: a candidate built ahead on another entry's candidate
// stops because that candidate did not land as itself, and any other because
// the target moved.
func (g MergeQueueGeneration) MovedOffReason() MergeQueueInvalidationReason {
	if g.BuiltAhead != nil {
		return MergeQueueBaseNotLanded
	}
	return MergeQueueTargetMoved
}

// EventStream names the generation's own event stream: what its checks and
// its review emit, apart from the run that made the change, whose own stream
// ended when it was admitted.
func (g MergeQueueGeneration) EventStream() string {
	return fmt.Sprintf("%s-generation-%d", g.EntryID, g.Number)
}

// MergeQueueStage names one half of a candidate's gate.
type MergeQueueStage string

const (
	MergeQueueStageChecks MergeQueueStage = "checks"
	MergeQueueStageReview MergeQueueStage = "review"
	// MergeQueueStageBase is a check that failed on the candidate run again on
	// the target at the candidate's base.
	MergeQueueStageBase MergeQueueStage = "base-check"
)

func (s MergeQueueStage) valid() bool {
	return s == MergeQueueStageChecks || s == MergeQueueStageReview || s == MergeQueueStageBase
}

// MergeQueuePathEvidence is the protected-path gate asked of a generation's
// candidate: every path the candidate changes against its base, less what the
// entry's work item grants. A candidate with any path refused earns nothing,
// whatever its checks and review say.
type MergeQueuePathEvidence struct {
	Binding   string    `json:"binding"`
	CheckedAt time.Time `json:"checked_at"`
	// Changed is how many paths the candidate changes against its base.
	Changed int `json:"changed"`
	// Refused is every changed path the gate refuses, and empty where it
	// refuses none.
	Refused []string `json:"refused,omitempty"`
}

// MergeQueueBaseEvidence is one check that failed on a candidate, asked of the
// target at the candidate's base. A candidate's failure is the change's only
// where the target is known to pass the same check at that base; where the
// target fails it too, the failure is the target's.
type MergeQueueBaseEvidence struct {
	Binding    string     `json:"binding"`
	Base       string     `json:"base"`
	Command    string     `json:"command"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// Passed is the check passing on the base by its own exit.
	Passed   bool `json:"passed,omitempty"`
	ExitCode int  `json:"exit_code,omitempty"`
	// KnownFrom says the base's result was known without running the check
	// again, and how: the base is a candidate this queue verified and landed
	// under the checks configured now.
	KnownFrom string `json:"known_from,omitempty"`
	// Problem is why the check judged nothing on the base: stopped, unable to
	// run, or a runner that failed. Evidence with a problem says nothing.
	Problem string `json:"problem,omitempty"`
	// RedItem is the unfinished work item that records the target red on this
	// check, found or filed once the base failed it.
	RedItem string `json:"red_item,omitempty"`
}

// Settled reports base evidence that says something: finished, with nothing
// that stopped it from judging.
func (b *MergeQueueBaseEvidence) Settled() bool {
	return b != nil && b.FinishedAt != nil && b.Problem == ""
}

// WaitsOnTarget reports a generation whose failing check fails on the target
// at its base as well. Nothing about the change can pass that check until the
// target moves, so the entry steps aside for the entries behind it — one of
// which may be the change that makes the target pass again — and is built
// afresh once the target has moved.
//
// A required check the forge failed on the candidate, after every local check
// passed, is read the same way where the forge failed it at the base too in no
// test the change touches (MergeQueueCIEvidence.TargetFailsToo). Without that,
// an entry whose forge check fails on the target as well would stay first in
// the order on every pass, and nothing behind it, the fix included, could go.
func (g MergeQueueGeneration) WaitsOnTarget() bool {
	if g.Invalidated != nil {
		return false
	}
	base := g.BaseCheck
	if base.Settled() && !base.Passed && base.Base == g.TargetBase && base.Binding == g.Binding() {
		return true
	}
	ci := g.CIChecks
	return ci != nil && len(g.Checks.ForgeChecks) > 0 && ci.Binding == g.Binding() && ci.Commit == g.Candidate &&
		ci.Base == g.TargetBase && g.quickChecksPassed() && ci.TargetFailsToo()
}

// quickChecksPassed reports every check this machine ran on the candidate
// finished and passed, so what is left to judge it by is the forge's checks.
func (g MergeQueueGeneration) quickChecksPassed() bool {
	run := g.CheckRun
	if run == nil || run.FinishedAt == nil || run.Problem != "" || run.Binding != g.Binding() || len(run.Results) != len(g.Checks.Commands) {
		return false
	}
	for _, result := range run.Results {
		if !result.Passed {
			return false
		}
	}
	return true
}

// MergeQueueCheckEvidence is one run of the configured checks over a
// generation's candidate. It is written when the checks start, with no
// FinishedAt, and again when they end, so a worker that died between the two
// leaves a record that says the checks began and earned nothing.
//
// Each check that passes is added to Results as it passes, before the stage
// ends, so a stage cut off part-way leaves on the record which of its checks
// had already passed. Those results are bound to the generation — its exact
// candidate and its check list — so the next attempt at the stage on the same
// generation keeps them and runs only the rest (MergeQueueInterruption.Passed).
type MergeQueueCheckEvidence struct {
	Binding    string                  `json:"binding"`
	StartedAt  time.Time               `json:"started_at"`
	FinishedAt *time.Time              `json:"finished_at,omitempty"`
	Results    []MergeQueueCheckResult `json:"results,omitempty"`
	// Problem is why the checks ended without a result for every command: the
	// runner failed, or the stage was stopped. Checks with a problem earn
	// nothing whatever their results say.
	Problem string `json:"problem,omitempty"`
	// Kept names the checks whose results this attempt took from the attempt
	// set aside before it, on the same generation, rather than running them.
	Kept []string `json:"kept,omitempty"`
	// RunWhole is why this attempt ran every check although an earlier attempt
	// on the same generation had been set aside: the record of what passed on
	// it could not be used. Empty where results were kept, or none had passed.
	RunWhole string `json:"run_whole,omitempty"`
}

// MergeQueueCheckResult is how one configured check ended over a candidate.
type MergeQueueCheckResult struct {
	Command  string `json:"command"`
	Passed   bool   `json:"passed"`
	ExitCode int    `json:"exit_code"`
	// Status is how the check's process ended, in the execution package's words.
	Status string `json:"status"`
	// CouldNotRun is the reason a check gave for judging nothing. A check that
	// judged nothing earned nothing, so a candidate with one is not verified.
	CouldNotRun string `json:"could_not_run,omitempty"`
	// FailingTests is, for a check that failed and that the project declares a
	// reading for (failing_tests), its failing tests each with its file in one
	// line, or why the failure could not be read that way
	// (checks.FailingTests.Describe). The hand-back of a candidate the check
	// failed carries it, so the developer is told which tests failed.
	FailingTests string `json:"failing_tests,omitempty"`
	// Failure is, for a check that ran to its own end and failed, its failing
	// tests judged against the candidate's changed paths and the end of its
	// output (MergeQueueFailedCheck). It is nil for every other result, and on
	// a record written before it was kept.
	Failure *MergeQueueFailedCheck `json:"failure,omitempty"`
}

// MergeQueueReviewEvidence is one independent review of a generation's
// candidate, written when it is asked for and again when it is answered.
type MergeQueueReviewEvidence struct {
	Binding    string     `json:"binding"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// Decision is the reviewer's verdict, in the review package's words, and
	// empty where none was reached.
	Decision      string `json:"decision,omitempty"`
	SessionID     string `json:"session_id,omitempty"`
	Model         string `json:"model,omitempty"`
	ResolvedModel string `json:"resolved_model,omitempty"`
	// Provider and AccountAlias are the endpoint the review was made on, and
	// Choice says whether that was the reviewer pair's primary or its alternate.
	// All three are empty for a review made without a pair.
	Provider     domain.Backend `json:"provider,omitempty"`
	AccountAlias string         `json:"account_alias,omitempty"`
	Choice       EndpointChoice `json:"choice,omitempty"`
	Summary      string         `json:"summary,omitempty"`
	// Findings is every finding of the verdict as the reviewer wrote it. A review
	// recorded before they were kept holds only the summary.
	Findings []Finding `json:"findings,omitempty"`
	// RefusedEntries are the entries of a candidate of several that the
	// reviewer refused by name, in the order the candidate applied them, on a
	// repair verdict. It is empty on a repair of the candidate as a whole, and
	// on every review of a candidate of one entry
	// (mergequeuecandidateentries.go, RefusedCandidateEntries).
	RefusedEntries []string `json:"refused_entries,omitempty"`
	// Problem is why the review ended without a verdict.
	Problem string `json:"problem,omitempty"`
	// Unreadable is a review the reviewer answered with a reply no verdict could
	// be read from. It is set only beside a Problem saying what was wrong with
	// the reply, and it is what the queue counts before it hands the entry back
	// rather than asking yet again.
	Unreadable bool `json:"unreadable,omitempty"`
	// Identical is set where no review session was run for this candidate,
	// because its files are identical to the approved head the run's own review
	// approved: that review already judged exactly this content, so its approval
	// is recorded here as the candidate's review, with the session and model that
	// made it. It is nil on every review a reviewer made of the candidate itself.
	Identical *MergeQueueIdenticalApproval `json:"identical_to_approved,omitempty"`
}

// MergeQueueIdenticalApproval names the earlier review a candidate's review
// stands on where the candidate's files are identical to the head it approved.
// Only a candidate of one entry is covered: a candidate of several carries
// files no single approval judged.
type MergeQueueIdenticalApproval struct {
	// RunID is the run whose review approved ApprovedHead.
	RunID string `json:"run_id"`
	// ApprovedHead is the head that review approved, and ApprovedTree its tree
	// as Git recorded it when the candidate was built.
	ApprovedHead string `json:"approved_head"`
	ApprovedTree string `json:"approved_tree"`
	// Candidate is the candidate commit and CandidateTree its tree, which is
	// ApprovedTree: the two trees being identical is why no review was run.
	Candidate     string `json:"candidate"`
	CandidateTree string `json:"candidate_tree"`
}

// Says is the review that was not run, in plain words, naming the earlier one.
func (e *MergeQueueReviewEvidence) Says() string {
	if e == nil || e.Identical == nil {
		return ""
	}
	return fmt.Sprintf("no new review was run, because the candidate's files are identical to %s, which run %s's review approved in reviewer session %s",
		shortCommit(e.Identical.ApprovedHead), e.Identical.RunID, e.SessionID)
}

func (a *MergeQueueIdenticalApproval) validate(g MergeQueueGeneration, decision string) error {
	var problems []error
	if err := mergeQueueText("run carrying the earlier approval", a.RunID, true); err != nil {
		problems = append(problems, err)
	}
	if len(g.Heads) != 1 {
		problems = append(problems, fmt.Errorf("the candidate merges %d heads, and an earlier approval stands only for a candidate of one", len(g.Heads)))
	} else if g.Heads[0] != a.ApprovedHead {
		problems = append(problems, fmt.Errorf("the earlier approval names head %q, which the candidate does not merge", a.ApprovedHead))
	}
	if a.Candidate != g.Candidate || a.CandidateTree != g.Content {
		problems = append(problems, fmt.Errorf("the earlier approval names candidate %q with files %q, and this candidate is %q with files %q", a.Candidate, a.CandidateTree, g.Candidate, g.Content))
	}
	if a.ApprovedTree != a.CandidateTree {
		problems = append(problems, fmt.Errorf("the earlier approval was of files %q, and the candidate's are %q", a.ApprovedTree, a.CandidateTree))
	}
	if decision != "approve" {
		problems = append(problems, fmt.Errorf("an earlier approval is recorded with the decision %q", decision))
	}
	return errors.Join(problems...)
}

// MergeQueueReviewRouting is the endpoint a candidate's review is on and the
// one switch it may make. Selected is the primary until the review moves, and
// the alternate from then on; the switch is never made twice and never undone.
type MergeQueueReviewRouting struct {
	Selected EndpointChoice `json:"selected"`
	// SwitchedAt, Trigger and Evidence are set once the review has moved to its
	// alternate: when, whether for a classified usage limit or a primary already
	// known to be limited, and what showed it.
	SwitchedAt *time.Time    `json:"switched_at,omitempty"`
	Trigger    SwitchTrigger `json:"trigger,omitempty"`
	Evidence   string        `json:"evidence,omitempty"`
	// Waiting says why the review is waiting on the endpoint it has selected,
	// in words a person reads; empty when it is not.
	Waiting string `json:"waiting,omitempty"`
}

// MergeQueueInterruption is one attempt at a stage that earned nothing and was
// set aside for another: one a later worker found started and never ended, or
// one that ended without a result for every check or without a verdict.
type MergeQueueInterruption struct {
	Stage     MergeQueueStage `json:"stage"`
	StartedAt time.Time       `json:"started_at"`
	FoundAt   time.Time       `json:"found_at"`
	// Problem is why a finished attempt earned nothing, and empty for one that
	// never finished.
	Problem string `json:"problem,omitempty"`
	// Binding and Passed are, for an attempt at the checks, the generation the
	// attempt's checks were recorded against and the checks that had passed on
	// it before it was set aside. The next attempt on the same generation keeps
	// those results and runs only the other checks. An interruption written
	// before passed checks were kept carries neither.
	Binding string                  `json:"binding,omitempty"`
	Passed  []MergeQueueCheckResult `json:"passed,omitempty"`
	// Unreadable is, for an attempt at the review, a reply no verdict could be
	// read from (MergeQueueReviewEvidence.Unreadable), kept so the count of such
	// replies survives the attempt being set aside.
	Unreadable bool `json:"unreadable,omitempty"`
}

func sameInterruption(a, b MergeQueueInterruption) bool {
	return a.Stage == b.Stage && a.StartedAt.Equal(b.StartedAt) && a.FoundAt.Equal(b.FoundAt) &&
		a.Problem == b.Problem && a.Binding == b.Binding && sameCheckResults(a.Passed, b.Passed) && a.Unreadable == b.Unreadable
}

// UnreadableReviews counts the replies to this generation's review that no
// verdict could be read from: those set aside, and the review standing now
// where it is one. A readable verdict ends the review stage, so every one
// counted came before any verdict on this candidate.
func (g MergeQueueGeneration) UnreadableReviews() int {
	count := 0
	for _, interruption := range g.Interruptions {
		if interruption.Stage == MergeQueueStageReview && interruption.Unreadable {
			count++
		}
	}
	if g.Review != nil && g.Review.FinishedAt != nil && g.Review.Unreadable {
		count++
	}
	return count
}

// MergeQueueLaunch is one process a stage of a generation was started as.
type MergeQueueLaunch struct {
	Stage MergeQueueStage `json:"stage"`
	// Command is the check the process runs, and empty for the review.
	Command      string    `json:"command,omitempty"`
	Host         string    `json:"host"`
	PID          int       `json:"pid"`
	ProcessGroup int       `json:"process_group"`
	StartedAt    time.Time `json:"started_at"`
}

// MergeQueueInvalidationReason says why a generation stopped being one a
// promotion could use.
type MergeQueueInvalidationReason string

const (
	// MergeQueueTargetMoved is the target branch moving off the generation's
	// base. It says nothing about the change, so it is never charged to the
	// change: the entry is built again on the new target and verified afresh.
	MergeQueueTargetMoved MergeQueueInvalidationReason = "target_moved"
	// MergeQueueChecksChanged is the project's configured checks changing.
	MergeQueueChecksChanged MergeQueueInvalidationReason = "check_configuration_changed"
	// MergeQueueCandidateLost is a candidate commit the repository no longer
	// holds, so nothing could be checked or promoted from it.
	MergeQueueCandidateLost MergeQueueInvalidationReason = "candidate_lost"
	// MergeQueueBaseNotLanded is a candidate built ahead on another entry's
	// candidate (MergeQueueAhead) whose base did not land as that commit: the
	// entry ahead failed, was withdrawn or handed back, or landed as another
	// commit, or the target moved some other way. Like a moved target it says
	// nothing about the change and is never charged to it.
	MergeQueueBaseNotLanded MergeQueueInvalidationReason = "base_not_landed"
	// MergeQueueReviewedFilesDiffer is a candidate whose review is an earlier
	// approval of identical files (MergeQueueIdenticalApproval), found under the
	// promotion lease, with both trees read from Git again just before landing,
	// to carry files that differ from the approved head's. The approval does not
	// answer for it, so it is built again and earns a review of its own; it is
	// never charged to the change.
	MergeQueueReviewedFilesDiffer MergeQueueInvalidationReason = "reviewed_files_differ"
	// MergeQueueEntriesRefused is a candidate of several entries whose review
	// refused some of them by name. Those entries are handed back on their own
	// records; the rest, refused by nobody, are built again without them and
	// earn their checks and review afresh, and nothing is charged to them.
	//
	// The same reason sets aside a candidate one of whose entries left the
	// queue before it landed — superseded, withdrawn, or newly held — and then
	// MergeQueueInvalidation.Left names them. It is the reason, rather than a
	// new one, because a build that does not know Left still reads it and does
	// the right thing: builds the entry again without them and charges nothing.
	MergeQueueEntriesRefused MergeQueueInvalidationReason = "entries_refused"
	// MergeQueueCandidateSplit is a document candidate of several entries that
	// failed a check, or whose review refused it as a whole. Nothing says which
	// change failed, so no entry is handed back for it and none is charged:
	// each entry's landing record is marked to be tried alone
	// (MergeQueueTryAlone), and each is then built, checked and reviewed as a
	// candidate of its own, in the order the failed candidate applied them.
	MergeQueueCandidateSplit MergeQueueInvalidationReason = "split"
)

func (r MergeQueueInvalidationReason) valid() bool {
	return r == MergeQueueTargetMoved || r == MergeQueueChecksChanged || r == MergeQueueCandidateLost || r == MergeQueueBaseNotLanded || r == MergeQueueReviewedFilesDiffer || r == MergeQueueEntriesRefused || r == MergeQueueCandidateSplit
}

// MergeQueueInvalidation is when and why a generation stopped being
// promotable, and what was seen instead.
type MergeQueueInvalidation struct {
	Reason MergeQueueInvalidationReason `json:"reason"`
	// ObservedTarget is where the target stood when the generation was
	// invalidated, where that is the reason.
	ObservedTarget string    `json:"observed_target,omitempty"`
	At             time.Time `json:"at"`
	// Left are the entries that left the queue while the candidate carrying
	// them waited to land, for a candidate set aside for that
	// (MergeQueueEntriesRefused), and empty otherwise.
	Left []string `json:"left,omitempty"`
}

// MergeQueueGateError is a generation that is not verified, and why.
type MergeQueueGateError struct {
	Generation uint64
	Reason     string
}

func (e MergeQueueGateError) Error() string {
	return fmt.Sprintf("merge queue generation %d is not verified: %s", e.Generation, e.Reason)
}

// Gate reports whether this generation's candidate earned promotion under the
// checks configured now: the protected-path gate was asked of this binding and
// refused none of the paths it changes, every configured check ran to its own
// end and passed over this binding, and an independent reviewer approved this
// binding. Any missing,
// unfinished, mismatched, or failed part refuses, and so does a generation
// already invalidated. It is the only question a promotion asks of
// a generation, and the promotion asks it again under its own lease.
func (g MergeQueueGeneration) Gate(configured MergeQueueCheckConfiguration) error {
	refuse := func(format string, args ...any) error {
		return MergeQueueGateError{Generation: g.Number, Reason: fmt.Sprintf(format, args...)}
	}
	if err := g.validateBinding(); err != nil {
		return refuse("its record is not a whole generation: %v", err)
	}
	if err := g.validateEntries(); err != nil {
		return refuse("its list of entries does not hold together: %v", err)
	}
	if g.Invalidated != nil {
		return refuse("it was invalidated (%s)", g.Invalidated.Reason)
	}
	if !g.Checks.Same(configured) {
		return refuse("it was verified by checks %s, and the project now configures %s", g.Checks.Digest, configured.Digest)
	}
	binding := g.Binding()
	// The candidate is a revision no run's own gate saw, so the protected-path
	// gate's answer about it is evidence the landing needs like the checks and
	// the review (integration-requires-revision-bound-evidence). The worker
	// records it before anything runs on the candidate; the promotion asks the
	// gate again under its own lease besides.
	paths := g.Paths
	switch {
	case paths == nil:
		return refuse("no protected-path check was recorded")
	case paths.Binding != binding:
		return refuse("its protected-path check was recorded against another generation")
	case len(paths.Refused) > 0:
		return refuse("it changes protected paths its work item does not grant: %s", strings.Join(paths.Refused, ", "))
	}
	checks := g.CheckRun
	switch {
	case checks == nil:
		return refuse("no checks were recorded")
	case checks.Binding != binding:
		return refuse("its checks were recorded against another generation")
	case checks.FinishedAt == nil:
		return refuse("its checks never finished")
	case checks.Problem != "":
		return refuse("its checks did not complete: %s", checks.Problem)
	case len(checks.Results) != len(g.Checks.Commands):
		return refuse("%d of %d configured checks have a result", len(checks.Results), len(g.Checks.Commands))
	}
	for index, result := range checks.Results {
		switch {
		case result.Command != g.Checks.Commands[index]:
			return refuse("check %d is %q where %q is configured", index+1, result.Command, g.Checks.Commands[index])
		case result.CouldNotRun != "":
			return refuse("%s could not run: %s", result.Command, result.CouldNotRun)
		case !result.Passed:
			return refuse("%s did not pass", result.Command)
		}
	}
	// Where only the quick checks ran here, the forge's required checks on this
	// exact commit are the rest of the full check, and nothing lands without
	// them. The workflow digest is the one recorded with the reading: the
	// candidate is one commit, so its workflow files cannot change under it.
	if forge := g.Checks.ForgeChecks; len(forge) > 0 {
		digest := ""
		if g.CIChecks != nil {
			digest = g.CIChecks.WorkflowDigest
		}
		if counts, why := g.CIChecksCount(forge, digest, g.TargetBase); !counts {
			return refuse("only the quick checks ran here, and the forge's required checks do not stand in for the rest: %s", why)
		}
	}
	verdict := g.Review
	switch {
	case verdict == nil:
		return refuse("no independent review was recorded")
	case verdict.Binding != binding:
		return refuse("its review was recorded against another generation")
	case verdict.FinishedAt == nil:
		return refuse("its review never finished")
	case verdict.Problem != "":
		return refuse("its review did not complete: %s", verdict.Problem)
	case verdict.Decision != "approve":
		return refuse("its reviewer decided %q, not approve", verdict.Decision)
	case strings.TrimSpace(verdict.SessionID) == "" || strings.TrimSpace(verdict.Model) == "":
		return refuse("its review recorded no session or model")
	case g.AuthoredBy(verdict.SessionID):
		return refuse("its reviewer is a session that wrote the change")
	}
	// An earlier approval answers for the candidate only where the files it
	// approved are the candidate's files, and Content is in the binding.
	if identical := verdict.Identical; identical != nil {
		if err := identical.validate(g, verdict.Decision); err != nil {
			return refuse("its review stands on an earlier approval that does not answer for it: %v", err)
		}
	}
	return nil
}

// validateBinding checks the fields the binding covers.
func (g MergeQueueGeneration) validateBinding() error {
	var problems []error
	if g.Number == 0 {
		problems = append(problems, errors.New("generation numbers start at 1"))
	}
	if !mergeQueueEntryIDPattern.MatchString(g.EntryID) {
		problems = append(problems, fmt.Errorf("entry id %q is not a merge queue entry id", g.EntryID))
	}
	if g.EntryOrder == 0 {
		problems = append(problems, errors.New("entry order starts at 1"))
	}
	if !validLocalBranch(g.TargetBranch) {
		problems = append(problems, fmt.Errorf("target branch %q is not a local branch name", g.TargetBranch))
	}
	for field, value := range map[string]string{"target base": g.TargetBase, "candidate": g.Candidate, "content": g.Content} {
		if !commitPattern.MatchString(value) {
			problems = append(problems, fmt.Errorf("%s %q is not a full object id", field, value))
		}
	}
	if len(g.Heads) == 0 {
		problems = append(problems, errors.New("a candidate merges at least one head"))
	}
	for _, head := range g.Heads {
		if !commitPattern.MatchString(head) {
			problems = append(problems, fmt.Errorf("head %q is not a full commit id", head))
		}
	}
	if len(g.Checks.Commands) == 0 {
		problems = append(problems, errors.New("a candidate is verified by at least one configured check"))
	}
	if g.Checks.Digest != g.Checks.digest() {
		problems = append(problems, errors.New("the check configuration's digest is not its commands'"))
	}
	if err := mergeQueueText("author session", g.AuthorSession, true); err != nil {
		problems = append(problems, err)
	}
	for _, author := range g.OtherAuthors {
		if err := mergeQueueText("other author session", author, true); err != nil {
			problems = append(problems, err)
		}
	}
	if g.CreatedAt.IsZero() {
		problems = append(problems, errors.New("creation time is required"))
	}
	if g.BuiltAhead != nil {
		if err := g.BuiltAhead.validate(g.TargetBase); err != nil {
			problems = append(problems, err)
		}
	}
	if g.Selection != nil {
		if err := g.Selection.validate(); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

// validate checks a whole generation: its binding, and that every piece of
// evidence it carries names that binding. Evidence about another binding is
// never written, so it is never there to be mistaken for this one's.
func (g MergeQueueGeneration) validate() error {
	problems := []error{g.validateBinding()}
	binding := g.Binding()
	if g.Paths != nil {
		if g.Paths.Binding != binding || g.Paths.CheckedAt.IsZero() || g.Paths.Changed < len(g.Paths.Refused) {
			problems = append(problems, errors.New("its protected-path check is not a whole record of this generation"))
		}
		if len(g.Paths.Refused) > maxMergeQueueRefusedPaths {
			problems = append(problems, fmt.Errorf("%d refused paths exceeds the %d a generation keeps", len(g.Paths.Refused), maxMergeQueueRefusedPaths))
		}
		for _, refused := range g.Paths.Refused {
			if refused == "" || len(refused) > maxMergeQueueEvidenceText {
				problems = append(problems, errors.New("a refused path is empty or exceeds its bound"))
			}
		}
	}
	if base := g.BaseCheck; base != nil {
		if base.Binding != binding || base.Base != g.TargetBase || base.StartedAt.IsZero() || mergeQueueText("base check command", base.Command, true) != nil {
			problems = append(problems, errors.New("its base check is not a whole record of this generation's base"))
		}
		if len(base.Problem) > maxMergeQueueEvidenceText || len(base.KnownFrom) > maxMergeQueueEvidenceText || mergeQueueText("red item", base.RedItem, false) != nil {
			problems = append(problems, errors.New("its base check's text exceeds its bound"))
		}
	}
	if g.CheckRun != nil {
		if g.CheckRun.Binding != binding {
			problems = append(problems, errors.New("its checks name another generation"))
		}
		if g.CheckRun.StartedAt.IsZero() {
			problems = append(problems, errors.New("its checks record no start"))
		}
		if len(g.CheckRun.Problem) > maxMergeQueueEvidenceText || len(g.CheckRun.RunWhole) > maxMergeQueueEvidenceText {
			problems = append(problems, errors.New("its checks' problem exceeds its bound"))
		}
		if len(g.CheckRun.Kept) > len(g.Checks.Commands) {
			problems = append(problems, errors.New("its checks keep more results than it has checks"))
		}
		for _, result := range g.CheckRun.Results {
			if len(result.CouldNotRun) > maxMergeQueueEvidenceText {
				problems = append(problems, errors.New("the reason a check gave for not running exceeds its bound"))
			}
			if len(result.FailingTests) > maxMergeQueueEvidenceText {
				problems = append(problems, errors.New("a check's failing tests exceed their bound"))
			}
			if result.Failure != nil && (result.Passed || result.Failure.Command != result.Command) {
				problems = append(problems, errors.New("a check's failure is recorded beside a pass, or names another check"))
			}
			if err := result.Failure.validate(); err != nil {
				problems = append(problems, err)
			}
		}
	}
	if g.CIChecks != nil {
		if err := g.CIChecks.validate(binding); err != nil {
			problems = append(problems, err)
		}
	}
	if g.ForgePush != nil {
		if err := g.ForgePush.validate(binding, g.Candidate); err != nil {
			problems = append(problems, err)
		}
	}
	if g.ForgePushWait != nil {
		if err := g.ForgePushWait.validate(); err != nil {
			problems = append(problems, fmt.Errorf("its wait for GitHub to push the candidate: %w", err))
		} else if g.ForgePushWait.EntryID != g.EntryID {
			problems = append(problems, fmt.Errorf("its wait for GitHub to push the candidate names entry %q, not its own", g.ForgePushWait.EntryID))
		}
	}
	if g.Review != nil {
		if g.Review.Binding != binding {
			problems = append(problems, errors.New("its review names another generation"))
		}
		if g.Review.StartedAt.IsZero() {
			problems = append(problems, errors.New("its review records no start"))
		}
		if len(g.Review.Summary) > maxMergeQueueEvidenceText || len(g.Review.Problem) > maxMergeQueueEvidenceText {
			problems = append(problems, errors.New("its review's text exceeds its bound"))
		}
		if g.Review.Unreadable && (g.Review.Problem == "" || g.Review.Decision != "") {
			problems = append(problems, errors.New("its review is marked unreadable without the problem that made it so, or beside a verdict"))
		}
		if identical := g.Review.Identical; identical != nil {
			if err := identical.validate(g, g.Review.Decision); err != nil {
				problems = append(problems, fmt.Errorf("its review stands on an earlier approval that does not answer for it: %w", err))
			}
		}
		if err := g.validateRefusedEntries(); err != nil {
			problems = append(problems, err)
		}
	}
	if routing := g.ReviewRouting; routing != nil {
		if routing.Selected != EndpointPrimary && routing.Selected != EndpointAlternate {
			problems = append(problems, fmt.Errorf("its review routing selects %q", routing.Selected))
		}
		if (routing.Selected == EndpointAlternate) != (routing.SwitchedAt != nil) {
			problems = append(problems, errors.New("its review routing selects the alternate only through a recorded switch"))
		}
		if len(routing.Evidence) > maxMergeQueueEvidenceText || len(routing.Waiting) > maxMergeQueueEvidenceText {
			problems = append(problems, errors.New("its review routing's text exceeds its bound"))
		}
	}
	if len(g.Install) > maxMergeQueueInstalls {
		problems = append(problems, fmt.Errorf("%d install records exceeds the %d a generation keeps", len(g.Install), maxMergeQueueInstalls))
	}
	for _, install := range g.Install {
		if err := install.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("an install record is not whole: %w", err))
		} else if install.Result != InstallPassed || install.Output != "" {
			problems = append(problems, fmt.Errorf("the install record of %q is not a successful run kept without its output", install.Name))
		}
	}
	if len(g.Launches) > maxMergeQueueLaunches {
		problems = append(problems, fmt.Errorf("%d launches exceeds the %d a generation keeps", len(g.Launches), maxMergeQueueLaunches))
	}
	for _, launch := range g.Launches {
		if !launch.Stage.valid() || launch.PID <= 0 || launch.StartedAt.IsZero() ||
			len(launch.Command) > maxMergeQueueEvidenceText || mergeQueueText("launch host", launch.Host, true) != nil {
			problems = append(problems, fmt.Errorf("a launch of the %s is not a whole record of a process", launch.Stage))
		}
	}
	problems = append(problems, validateMachineWaits(g.MachineWaits)...)
	for _, interruption := range g.Interruptions {
		if len(interruption.Problem) > maxMergeQueueEvidenceText {
			problems = append(problems, errors.New("an interruption's problem exceeds its bound"))
		}
		if !interruption.Stage.valid() {
			problems = append(problems, fmt.Errorf("interrupted stage %q is not one of the stages a generation has", interruption.Stage))
		}
		if len(interruption.Passed) > len(g.Checks.Commands) || (len(interruption.Passed) > 0 && interruption.Stage != MergeQueueStageChecks) {
			problems = append(problems, errors.New("an interruption keeps more passed checks than its stage has"))
		}
		if interruption.Unreadable && interruption.Stage != MergeQueueStageReview {
			problems = append(problems, fmt.Errorf("an interruption of the %s is marked as an unreadable review reply", interruption.Stage))
		}
		for _, passed := range interruption.Passed {
			if !passed.Passed || len(passed.CouldNotRun) > maxMergeQueueEvidenceText {
				problems = append(problems, errors.New("an interruption keeps a check that did not pass"))
			}
		}
	}
	if g.Invalidated != nil {
		if !g.Invalidated.Reason.valid() {
			problems = append(problems, fmt.Errorf("invalidation reason %q is not one this build knows", g.Invalidated.Reason))
		}
		if g.Invalidated.At.IsZero() {
			problems = append(problems, errors.New("invalidation time is required"))
		}
		for _, left := range g.Invalidated.Left {
			if !mergeQueueEntryIDPattern.MatchString(left) || g.Invalidated.Reason != MergeQueueEntriesRefused {
				problems = append(problems, fmt.Errorf("the invalidation names %q as an entry that left the candidate, which is no entry it can name", left))
			}
		}
	}
	if g.Split != nil {
		if err := g.Split.validate(g); err != nil {
			problems = append(problems, err)
		}
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("merge queue generation %d: %w", g.Number, err)
	}
	return nil
}

// MergeQueueGenerations is one entry's record: every generation built for it,
// in order.
type MergeQueueGenerations struct {
	SchemaVersion int                    `json:"schema_version"`
	ProductID     domain.ProductID       `json:"product_id"`
	Repository    string                 `json:"repository"`
	TargetBranch  string                 `json:"target_branch"`
	EntryID       string                 `json:"entry_id"`
	Generations   []MergeQueueGeneration `json:"generations"`
}

func (r MergeQueueGenerations) validate(productID domain.ProductID, key MergeQueueKey, entryID string) error {
	var problems []error
	if r.SchemaVersion != MergeQueueGenerationSchemaVersion {
		problems = append(problems, fmt.Errorf("merge queue generations schema version %d is not supported", r.SchemaVersion))
	}
	if r.ProductID != productID || r.Repository != key.Repository || r.TargetBranch != key.TargetBranch || r.EntryID != entryID {
		problems = append(problems, fmt.Errorf("the record is for entry %s of %s on %q, not entry %s of %s on %q",
			r.EntryID, r.TargetBranch, r.Repository, entryID, key.TargetBranch, key.Repository))
	}
	if len(r.Generations) > maxMergeQueueGenerations {
		problems = append(problems, fmt.Errorf("%d generations exceeds the %d an entry keeps", len(r.Generations), maxMergeQueueGenerations))
	}
	for index, generation := range r.Generations {
		if err := generation.validate(); err != nil {
			problems = append(problems, err)
			continue
		}
		if generation.Number != uint64(index+1) {
			problems = append(problems, fmt.Errorf("generation %d is recorded in place %d", generation.Number, index+1))
		}
		if generation.EntryID != entryID || generation.TargetBranch != key.TargetBranch {
			problems = append(problems, fmt.Errorf("generation %d belongs to another entry", generation.Number))
		}
		// Only the newest generation may stand: each one before it was replaced
		// because it stopped being promotable, so at most one is live at once.
		if index < len(r.Generations)-1 && generation.Invalidated == nil {
			problems = append(problems, fmt.Errorf("generation %d was replaced without being invalidated", generation.Number))
		}
	}
	return errors.Join(problems...)
}

// ErrMergeQueueWorkerLeaseRequired is a generation write made without the
// worker lease for its queue.
var ErrMergeQueueWorkerLeaseRequired = errors.New("only the merge queue's worker records its generations, and the lease presented is not that queue's worker lease")

// ErrMergeQueueGenerationSaveUncertain is a generation write that failed in a
// way that does not say whether it landed, and whose readback could not
// settle it either. The worker settles it by reading the record again before
// it does anything that depends on it.
var ErrMergeQueueGenerationSaveUncertain = errors.New("the merge queue generation may or may not have been saved, and reading it back did not say")

// MergeQueueGenerationConflictError is a write that would change what a
// recorded generation already says in a way a generation never changes.
type MergeQueueGenerationConflictError struct {
	Generation uint64
	Reason     string
}

func (e MergeQueueGenerationConflictError) Error() string {
	return fmt.Sprintf("merge queue generation %d cannot be recorded: %s", e.Generation, e.Reason)
}

// Generations reports every generation recorded for one entry, oldest first.
// An entry nothing has been built for has none; a record that cannot be read
// is an error, never an empty list.
func (s *MergeQueueStore) Generations(key MergeQueueKey, entryID string) ([]MergeQueueGeneration, error) {
	if err := key.validate(); err != nil {
		return nil, fmt.Errorf("merge queue: %w", err)
	}
	if !mergeQueueEntryIDPattern.MatchString(entryID) {
		return nil, fmt.Errorf("entry id %q is not a merge queue entry id", entryID)
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return nil, fmt.Errorf("pin the merge queue state root: %w", err)
	}
	defer root.Close()
	queueRoot, err := root.OpenDirectory(path.Join(filepath.ToSlash(s.directory()), key.directory()))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open the merge queue for %s: %w", key.TargetBranch, err)
	}
	defer queueRoot.Close()
	record, err := s.loadGenerations(queueRoot, key, entryID, false)
	if err != nil {
		return nil, err
	}
	return record.Generations, nil
}

// RecordGeneration writes one generation of an entry: a new one, numbered one
// past the last and recorded only once every earlier one is invalidated, or a
// recorded one with evidence added. A recorded generation's binding is never
// rewritten, its evidence is never moved to another binding, a stage that
// finished is never replaced, and an invalidation is never withdrawn; a write
// that would do any of those is refused with MergeQueueGenerationConflictError.
//
// The worker lease for the queue is what a caller presents to write: the
// worker is the one process working the queue, and holding its lease is what
// makes this record one nobody else is writing.
func (s *MergeQueueStore) RecordGeneration(worker *Lease, key MergeQueueKey, generation MergeQueueGeneration) error {
	if err := key.validate(); err != nil {
		return fmt.Errorf("merge queue: %w", err)
	}
	if worker == nil || worker.file == nil || worker.label != mergeQueueWorkerLabel || worker.scope != key.directory() {
		return ErrMergeQueueWorkerLeaseRequired
	}
	if err := generation.validate(); err != nil {
		return err
	}
	if err := generation.validateEntries(); err != nil {
		return err
	}
	if generation.TargetBranch != key.TargetBranch {
		return fmt.Errorf("merge queue generation %d is for %s, not %s", generation.Number, generation.TargetBranch, key.TargetBranch)
	}
	queueRoot, err := s.openQueue(key)
	if err != nil {
		return err
	}
	defer queueRoot.Close()
	record, err := s.loadGenerations(queueRoot, key, generation.EntryID, true)
	if err != nil {
		return err
	}
	count := uint64(len(record.Generations))
	switch {
	case generation.Number == count+1:
		if count > 0 && record.Generations[count-1].Invalidated == nil {
			return MergeQueueGenerationConflictError{Generation: generation.Number, Reason: fmt.Sprintf("generation %d still stands and has to be invalidated first", count)}
		}
		record.Generations = append(record.Generations, generation)
	case generation.Number >= 1 && generation.Number <= count:
		if err := revisable(record.Generations[generation.Number-1], generation); err != nil {
			return err
		}
		record.Generations[generation.Number-1] = generation
	default:
		return MergeQueueGenerationConflictError{Generation: generation.Number, Reason: fmt.Sprintf("the entry has %d generations, so the next is %d", count, count+1)}
	}
	if err := record.validate(s.productID, key, generation.EntryID); err != nil {
		return err
	}
	encoded, err := encodeRecord("merge queue generations", record)
	if err != nil {
		return err
	}
	if len(encoded) > maxEncodedStateBytes {
		return StopError{Class: StopStateBound, Cause: fmt.Errorf("the merge queue generations for entry %s would be %d bytes, limit is %d", generation.EntryID, len(encoded), maxEncodedStateBytes)}
	}
	name := generationsRecordName(generation.EntryID)
	saveErr := s.saveGenerations(queueRoot, name, encoded)
	if saveErr == nil {
		// Which runs its review charges is kept with it (queuereviewprice.go).
		s.indexReview(queueRoot, key, generation)
		return nil
	}
	// Whether a failed write landed is what the record says, as it is for an
	// admission: a rename can succeed and the directory sync behind it fail.
	landed, readErr := s.readGenerationsBack(queueRoot, name)
	if errors.Is(readErr, fs.ErrNotExist) {
		return fmt.Errorf("save merge queue generation %d of entry %s: %w; reading it back found no record", generation.Number, generation.EntryID, saveErr)
	}
	if readErr != nil {
		return fmt.Errorf("%w: save: %w; readback: %w", ErrMergeQueueGenerationSaveUncertain, saveErr, readErr)
	}
	if string(landed) == string(encoded) {
		s.indexReview(queueRoot, key, generation)
		return nil
	}
	return fmt.Errorf("save merge queue generation %d of entry %s: %w; reading it back found it was not saved", generation.Number, generation.EntryID, saveErr)
}

// revisable refuses a write that changes what a generation already says
// rather than adding to it.
func revisable(recorded, revised MergeQueueGeneration) error {
	conflict := func(reason string) error {
		return MergeQueueGenerationConflictError{Generation: recorded.Number, Reason: reason}
	}
	if recorded.Binding() != revised.Binding() || !recorded.CreatedAt.Equal(revised.CreatedAt) {
		return conflict("its binding is fixed when it is recorded")
	}
	if (recorded.BuiltAhead == nil) != (revised.BuiltAhead == nil) || (recorded.BuiltAhead != nil && *recorded.BuiltAhead != *revised.BuiltAhead) {
		return conflict("what it was built ahead on is fixed when it is recorded")
	}
	if !slices.Equal(recorded.Entries, revised.Entries) {
		return conflict("the entries its candidate carries are fixed when it is recorded")
	}
	if recorded.CallsRecordedUnder != revised.CallsRecordedUnder {
		return conflict("the run its calls are recorded under is fixed when it is recorded")
	}
	if (recorded.Selection == nil) != (revised.Selection == nil) || (recorded.Selection != nil && !recorded.Selection.Same(*revised.Selection)) {
		return conflict("the rule that chose its entry is fixed when it is recorded")
	}
	if recorded.Invalidated != nil && (revised.Invalidated == nil || !sameInvalidation(*revised.Invalidated, *recorded.Invalidated)) {
		return conflict("an invalidation is never withdrawn or rewritten")
	}
	// A split is written with the invalidation it explains, and never after.
	if recorded.Invalidated != nil && ((recorded.Split == nil) != (revised.Split == nil) || (recorded.Split != nil && !recorded.Split.same(*revised.Split))) {
		return conflict("a split is written with its candidate's invalidation and never changed")
	}
	// A finished stage that reached a result is never replaced; one that ended
	// without one earned nothing, and is set aside for another attempt.
	if recorded.CheckRun != nil && recorded.CheckRun.FinishedAt != nil && recorded.CheckRun.Problem == "" && !sameCheckEvidence(recorded.CheckRun, revised.CheckRun) {
		return conflict("its checks finished, and finished checks are never replaced")
	}
	if recorded.Review != nil && recorded.Review.FinishedAt != nil && recorded.Review.Problem == "" && !sameReviewEvidence(recorded.Review, revised.Review) {
		return conflict("its review finished, and a finished review is never replaced")
	}
	if recorded.Paths != nil && !samePathEvidence(recorded.Paths, revised.Paths) {
		return conflict("its protected-path check is recorded, and is never replaced")
	}
	if recorded.BaseCheck.Settled() && !sameBaseEvidence(recorded.BaseCheck, revised.BaseCheck) {
		return conflict("its base check finished, and a finished base check is never replaced")
	}
	if revised.LastSequence < recorded.LastSequence {
		return conflict("its event stream never goes backwards")
	}
	if len(revised.Launches) < len(recorded.Launches) {
		return conflict("a launch is never removed")
	}
	for index, launch := range recorded.Launches {
		if revised.Launches[index] != launch {
			return conflict("a launch is never rewritten")
		}
	}
	if len(revised.Interruptions) < len(recorded.Interruptions) {
		return conflict("an interruption is never removed")
	}
	for index, interruption := range recorded.Interruptions {
		if !sameInterruption(revised.Interruptions[index], interruption) {
			return conflict("an interruption is never rewritten")
		}
	}
	return nil
}

func sameCheckEvidence(a, b *MergeQueueCheckEvidence) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Binding != b.Binding || !a.StartedAt.Equal(b.StartedAt) || !sameTime(a.FinishedAt, b.FinishedAt) || a.Problem != b.Problem || len(a.Results) != len(b.Results) ||
		!slices.Equal(a.Kept, b.Kept) || a.RunWhole != b.RunWhole {
		return false
	}
	return sameCheckResults(a.Results, b.Results)
}

func sameReviewEvidence(a, b *MergeQueueReviewEvidence) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Binding == b.Binding && a.StartedAt.Equal(b.StartedAt) && sameTime(a.FinishedAt, b.FinishedAt) &&
		a.Decision == b.Decision && a.SessionID == b.SessionID && a.Model == b.Model &&
		a.ResolvedModel == b.ResolvedModel && a.Summary == b.Summary && a.Problem == b.Problem &&
		a.Provider == b.Provider && a.AccountAlias == b.AccountAlias && a.Choice == b.Choice && a.Unreadable == b.Unreadable && slices.Equal(a.Findings, b.Findings) &&
		(a.Identical == nil) == (b.Identical == nil) && (a.Identical == nil || *a.Identical == *b.Identical)
}

func samePathEvidence(a, b *MergeQueuePathEvidence) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Binding != b.Binding || !a.CheckedAt.Equal(b.CheckedAt) || a.Changed != b.Changed || len(a.Refused) != len(b.Refused) {
		return false
	}
	for index := range a.Refused {
		if a.Refused[index] != b.Refused[index] {
			return false
		}
	}
	return true
}

// sameBaseEvidence compares a finished base check with its revision, which
// may add the red item it was found or filed under and nothing else.
func sameBaseEvidence(a, b *MergeQueueBaseEvidence) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.RedItem != "" && a.RedItem != b.RedItem {
		return false
	}
	return a.Binding == b.Binding && a.Base == b.Base && a.Command == b.Command && a.StartedAt.Equal(b.StartedAt) &&
		sameTime(a.FinishedAt, b.FinishedAt) && a.Passed == b.Passed && a.ExitCode == b.ExitCode &&
		a.KnownFrom == b.KnownFrom && a.Problem == b.Problem
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// VerifiedGeneration is the generation of an entry a promotion may use: the
// newest one, when it passes its gate under the checks configured now. Every
// other answer is an error saying why there is none, and a
// MergeQueueGateError where a generation exists and has not earned it.
func (s *MergeQueueStore) VerifiedGeneration(key MergeQueueKey, entryID string, configured MergeQueueCheckConfiguration) (MergeQueueGeneration, error) {
	generations, err := s.Generations(key, entryID)
	if err != nil {
		return MergeQueueGeneration{}, err
	}
	if len(generations) == 0 {
		return MergeQueueGeneration{}, fmt.Errorf("entry %s has no candidate generation recorded", entryID)
	}
	latest := generations[len(generations)-1]
	if err := latest.Gate(configured); err != nil {
		return MergeQueueGeneration{}, err
	}
	return latest, nil
}

func generationsRecordName(entryID string) string {
	return "generations-" + entryID + ".json"
}

func (s *MergeQueueStore) loadGenerations(queueRoot *repowrite.PinnedRoot, key MergeQueueKey, entryID string, strict bool) (MergeQueueGenerations, error) {
	encoded, err := readGenerations(queueRoot, generationsRecordName(entryID))
	if errors.Is(err, fs.ErrNotExist) {
		return MergeQueueGenerations{
			SchemaVersion: MergeQueueGenerationSchemaVersion, ProductID: s.productID,
			Repository: key.Repository, TargetBranch: key.TargetBranch, EntryID: entryID,
		}, nil
	}
	if err != nil {
		return MergeQueueGenerations{}, fmt.Errorf("read the merge queue generations of entry %s: %w", entryID, err)
	}
	return s.decodeGenerations(encoded, key, entryID, strict)
}

func (s *MergeQueueStore) decodeGenerations(encoded []byte, key MergeQueueKey, entryID string, strict bool) (MergeQueueGenerations, error) {
	var record MergeQueueGenerations
	var err error
	if strict {
		err = decodeStrictly(encoded, &record)
	} else {
		var unknown []string
		unknown, err = decodeTolerating(encoded, &record)
		noteUnknownFields("merge queue generations", unknown)
	}
	if err != nil {
		return MergeQueueGenerations{}, fmt.Errorf("decode the merge queue generations of entry %s: %w", entryID, err)
	}
	if err := record.validate(s.productID, key, entryID); err != nil {
		return MergeQueueGenerations{}, fmt.Errorf("the merge queue generations of entry %s: %w", entryID, err)
	}
	return record, nil
}

func (s *MergeQueueStore) saveGenerations(queueRoot *repowrite.PinnedRoot, name string, encoded []byte) error {
	if s.saveGeneration != nil {
		return s.saveGeneration(queueRoot, name, encoded)
	}
	if err := queueRoot.WriteFile(name, encoded, 0o600, false); err != nil {
		return err
	}
	return queueRoot.Sync()
}

func (s *MergeQueueStore) readGenerationsBack(queueRoot *repowrite.PinnedRoot, name string) ([]byte, error) {
	if s.readGenerationBack != nil {
		return s.readGenerationBack(queueRoot, name)
	}
	return readGenerations(queueRoot, name)
}

func readGenerations(queueRoot *repowrite.PinnedRoot, name string) ([]byte, error) {
	encoded, err := queueRoot.ReadFile(name)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxEncodedStateBytes {
		return nil, fmt.Errorf("the merge queue generations record is %d bytes, which exceeds the %d byte bound", len(encoded), maxEncodedStateBytes)
	}
	return encoded, nil
}

// MergeQueueCIEvidence is the forge's required checks as the harness read them
// for a generation's candidate commit (docs/designs/merge-queue-landing-through-github.md,
// "GitHub's required checks as the queue's full check"). Commit is the commit
// asked about, which is always the generation's candidate and never the pull
// request's head; Base is the target the candidate was built on, and
// TargetAtRead is where the target stood when the read ended. Checks holds one
// entry for each required check, whatever its result, so a reader sees what
// was missing, pending or neutral rather than only that something was.
type MergeQueueCIEvidence struct {
	Binding string    `json:"binding"`
	ReadAt  time.Time `json:"read_at"`
	Commit  string    `json:"commit"`
	Base    string    `json:"base"`
	// TargetAtRead is the target branch's commit when the read ended.
	TargetAtRead string `json:"target_at_read"`
	// Required is the forge's checks the configuration said must pass.
	Required []string          `json:"required"`
	Checks   []CICheckEvidence `json:"checks"`
	// WorkflowDigest is the digest of the forge's workflow files at Commit,
	// recorded only where every required check passed.
	WorkflowDigest string `json:"workflow_digest,omitempty"`
	// AtBase is the forge's result, on the candidate's base commit, of each
	// required check that failed on the candidate, read when it failed: what
	// says whether the failure is the change's or the target's, as a local
	// check's base check does (BaseCheck).
	AtBase []CICheckEvidence `json:"at_base,omitempty"`
	// Failures is, for each required check that failed on the candidate, what
	// GitHub's log of its job says: the failing tests it names, each with its
	// package and judged against the candidate's paths, and the end of the log
	// with secrets removed, or why the log could not be read. The hand-back of
	// a candidate the forge failed carries the one for its failing check.
	Failures []MergeQueueFailedCheck `json:"failures,omitempty"`
	// FellBack is why the forge's checks could not settle this candidate — one
	// that ended without judging it, or one still unfinished past the wait
	// limit — so the entry's next candidate runs the full local checks instead.
	// It is empty where they settled or are still being waited for.
	FellBack string `json:"fell_back,omitempty"`
}

// FailedOnForge is the required checks the forge recorded as failed on the
// candidate commit itself, in the order read.
func (e *MergeQueueCIEvidence) FailedOnForge() []string {
	if e == nil {
		return nil
	}
	var failed []string
	for _, check := range e.Checks {
		if check.Result == "failed" && check.Commit == e.Commit {
			failed = append(failed, check.Name)
		}
	}
	return failed
}

// ChecksStarted is when the forge began running the first required check on
// the candidate, zero where none had begun at the reading, and the checks it
// had not begun to run: not created yet, or waiting for a machine to run them.
// A check that ended has begun, whether or not its start was read.
func (e *MergeQueueCIEvidence) ChecksStarted() (time.Time, []string) {
	if e == nil {
		return time.Time{}, nil
	}
	var first time.Time
	var unstarted []string
	for _, check := range e.Checks {
		if !check.StartedAt.IsZero() && check.Commit == e.Commit {
			if first.IsZero() || check.StartedAt.Before(first) {
				first = check.StartedAt
			}
			continue
		}
		if check.Result == "not started" || check.Result == "pending" {
			unstarted = append(unstarted, check.Name)
		}
	}
	return first, unstarted
}

// FailureOf is what GitHub's log said about a required check that failed on
// the candidate, and nil where it was not read.
func (e *MergeQueueCIEvidence) FailureOf(name string) *MergeQueueFailedCheck {
	if e == nil {
		return nil
	}
	for index := range e.Failures {
		if e.Failures[index].Command == name {
			failure := e.Failures[index]
			return &failure
		}
	}
	return nil
}

// ResultAtBase is a required check's result on the candidate's base, and
// false where it was not read.
func (e *MergeQueueCIEvidence) ResultAtBase(name string) (string, bool) {
	if e == nil {
		return "", false
	}
	for _, check := range e.AtBase {
		if check.Name == name && check.Commit == e.Base {
			return check.Result, true
		}
	}
	return "", false
}

// FailureTouchesChange reports a required check that failed on the candidate
// in a test GitHub's log puts in a directory the change touches. Such a failure
// is the change's to answer whatever the check did at the candidate's base: a
// target that fails the same check elsewhere says nothing about a test the
// change itself reaches.
func (e *MergeQueueCIEvidence) FailureTouchesChange(name string) bool {
	failure := e.FailureOf(name)
	return failure != nil && failure.ForgeTests != nil && failure.ForgeTests.TouchesChange()
}

// TargetFailsToo reports a candidate whose first required check to fail on it
// failed on the forge at the candidate's base as well, in no test the change
// touches: the target's failure, which the entry waits out as it does a local
// check its base fails (MergeQueueGeneration.WaitsOnTarget).
func (e *MergeQueueCIEvidence) TargetFailsToo() bool {
	failed := e.FailedOnForge()
	if len(failed) == 0 {
		return false
	}
	result, read := e.ResultAtBase(failed[0])
	return read && result == "failed" && !e.FailureTouchesChange(failed[0])
}

// MergeQueueForgePush is a candidate pushed to the forge so its required
// checks run on it, and the pull request that carries it. The promotion pushes
// the same commit to the same branch later, which changes nothing.
type MergeQueueForgePush struct {
	Binding     string    `json:"binding"`
	Branch      string    `json:"branch"`
	Commit      string    `json:"commit"`
	PushedAt    time.Time `json:"pushed_at"`
	PullRequest int       `json:"pull_request,omitempty"`
	URL         string    `json:"url,omitempty"`
}

func (p *MergeQueueForgePush) validate(binding, candidate string) error {
	var problems []error
	if p.Binding != binding || p.PushedAt.IsZero() {
		problems = append(problems, errors.New("its push to the forge is not a whole record of this generation"))
	}
	if p.Commit != candidate {
		problems = append(problems, fmt.Errorf("its push to the forge names %q, not the candidate", p.Commit))
	}
	if len(p.Branch) > maxMergeQueueEvidenceText || len(p.URL) > maxMergeQueueEvidenceText {
		problems = append(problems, errors.New("its push to the forge names a branch or address past its bound"))
	}
	return errors.Join(problems...)
}

func (e *MergeQueueCIEvidence) validate(binding string) error {
	var problems []error
	if e.Binding != binding || e.ReadAt.IsZero() {
		problems = append(problems, errors.New("its forge check reading is not a whole record of this generation"))
	}
	for field, value := range map[string]string{"commit": e.Commit, "base": e.Base, "target at read": e.TargetAtRead} {
		if !commitPattern.MatchString(value) {
			problems = append(problems, fmt.Errorf("its forge check reading's %s %q is not a full commit id", field, value))
		}
	}
	if len(e.Required) == 0 || len(e.Required) > maxMergeQueueCIChecks || len(e.Checks) > maxMergeQueueCIChecks {
		problems = append(problems, fmt.Errorf("its forge check reading names %d required and %d read checks, and a generation keeps between 1 and %d", len(e.Required), len(e.Checks), maxMergeQueueCIChecks))
	}
	for _, name := range e.Required {
		if len(name) > maxMergeQueueEvidenceText {
			problems = append(problems, errors.New("a required check's name exceeds its bound"))
		}
	}
	if len(e.AtBase) > maxMergeQueueCIChecks {
		problems = append(problems, fmt.Errorf("its forge check reading names %d checks at the base, and a generation keeps at most %d", len(e.AtBase), maxMergeQueueCIChecks))
	}
	for _, check := range append(slices.Clone(e.Checks), e.AtBase...) {
		if len(check.Name) > maxMergeQueueEvidenceText || len(check.Result) > maxMergeQueueEvidenceText {
			problems = append(problems, errors.New("a forge check's text exceeds its bound"))
		}
	}
	if len(e.FellBack) > maxMergeQueueEvidenceText {
		problems = append(problems, errors.New("why the forge's checks could not settle exceeds its bound"))
	}
	if len(e.Failures) > maxMergeQueueCIChecks {
		problems = append(problems, fmt.Errorf("its forge check reading records %d failed checks' logs, and a generation keeps at most %d", len(e.Failures), maxMergeQueueCIChecks))
	}
	for index := range e.Failures {
		if err := e.Failures[index].validate(); err != nil {
			problems = append(problems, fmt.Errorf("a failed forge check: %w", err))
		}
	}
	return errors.Join(problems...)
}

// maxMergeQueueCIChecks bounds the required checks a generation records.
const maxMergeQueueCIChecks = 64

// CIChecksCount reports whether the forge's required checks stand as this
// generation's full check, and says why not when they do not. All of these
// must hold: a reading was recorded for exactly this candidate and binding,
// every required check now configured passed on that commit (a missing,
// pending, failed, cancelled, skipped or neutral one did not), the digest of
// the workflow files recorded with the result is the one the forge gives now,
// and the target was at the generation's recorded base when the reading ended
// and is still there at targetNow. A candidate built ahead on another entry's
// candidate never counts: its base was never a commit the target held.
//
// It judges evidence the harness itself read; the quick local checks and the
// independent review are still Gate's.
func (g MergeQueueGeneration) CIChecksCount(required []string, workflowDigest, targetNow string) (bool, string) {
	evidence := g.CIChecks
	switch {
	case evidence == nil:
		return false, "the forge's checks were never read for the candidate"
	case g.BuiltAhead != nil:
		return false, "the candidate was built ahead on another entry's candidate, whose base the target never held"
	case evidence.Binding != g.Binding():
		return false, "the forge's checks were read for another generation"
	case evidence.Commit != g.Candidate:
		return false, "the forge's checks were read for a commit other than the candidate"
	case evidence.Base != g.TargetBase || evidence.TargetAtRead != g.TargetBase:
		return false, "the target had moved off the candidate's base when the checks were read"
	case targetNow != g.TargetBase:
		return false, "the target has moved off the candidate's base since the checks were read"
	}
	// The reason named is the first check short of a pass, ahead of the digest a
	// reading that did not pass never records.
	for _, check := range evidence.Checks {
		if check.Result != "passed" || check.Commit != g.Candidate {
			return false, fmt.Sprintf("%s did not pass on the candidate commit (%s)", check.Name, check.Result)
		}
	}
	wait := CIWaitEnd{Commit: evidence.Commit, Passed: true, Checks: evidence.Checks, WorkflowDigest: evidence.WorkflowDigest}
	return wait.CountsFor(g.Candidate, required, workflowDigest)
}
