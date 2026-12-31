package readmodel

// Whether one agreed passage has been checked, for the verification panel on
// the page for its document, and the same state in the delivery and impact
// panels (docs/designs/verification-made-real.md, rulings 3 to 5). The evidence
// is named in the document's header, and each entry's result is read from the
// record of the checks on main, or from the records of judgments and
// observations (passageevidence.go). All of it is worked out on every read and kept
// nowhere.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The four states of a passage, as they are shown.
const (
	PassageVerified   = "Verified"
	PassagePartlyMet  = "Partly met"
	PassageNotMet     = "Not met"
	PassageNotChecked = "Not checked"
)

// How one piece of evidence stands, as it is shown.
const (
	EvidencePassed     = "Passed"
	EvidenceFailed     = "Failed"
	EvidenceNotChecked = "Not checked"
)

// Why a piece of evidence is not checked, in words.
const (
	ReasonNoResult    = "no result yet"
	ReasonOlder       = "its latest result is older than the wording"
	ReasonCouldNotRun = "the check could not run"
	ReasonSkipped     = "the check was skipped"
	ReasonUnread      = "a source could not be read"
	ReasonRefused     = "a read was refused"
)

// VerificationRecords is what a passage's state is read from besides the
// documents. Each is asked for only where a passage needs it, and one that
// fails is said in the answer.
type VerificationRecords struct {
	MainChecks func() (RecordedMainChecks, error)
	// AtOrAfter says whether a commit on main is the given one or a later one.
	AtOrAfter func(ctx context.Context, given, commit string) (bool, error)
	// DocumentChecks is each document's latest check against the code.
	DocumentChecks func() (map[string]doccoverage.CheckResult, error)
	// Results is every judgment and observation recorded, and Approvals the
	// reviewer's approvals of changes that landed for work serving the passage
	// asked about, each oldest first.
	Results   func() ([]doccheck.EvidenceResult, error)
	Approvals func(ctx context.Context, passage goal.ServedPassage) ([]PassageApproval, error)
}

// RecordedMainChecks is the checks the configuration declares for main, on this
// machine and on the forge, and their recorded runs, oldest first.
type RecordedMainChecks struct {
	Here, Forge []string
	Runs        []runstate.MainCheckRun
}

// PassageStanding is one of the four states and the reason for it in words.
type PassageStanding struct {
	State string `json:"state"`
	Says  string `json:"says"`
}

// PassageEvidence is one piece of evidence and how it stands.
type PassageEvidence struct {
	Name string                `json:"name"`
	Kind artifact.EvidenceKind `json:"kind,omitempty"`
	// What is the kind of evidence and what the entry names, in words.
	What  string `json:"what"`
	State string `json:"state"`
	// Reason is one of the reasons above, for one not checked.
	Reason string `json:"reason,omitempty"`
	Says   string `json:"says"`
	// At is when the result was recorded, Commit what it was taken at, and Of
	// which branch it checked and where it ran.
	At     time.Time `json:"at,omitzero"`
	Commit string    `json:"commit,omitempty"`
	Of     string    `json:"of,omitempty"`
	URL    string    `json:"url,omitempty"`
	// again says a record it is read from could not be read this time, so
	// another read may give its result.
	again bool
}

// PassageConflict is a recorded contradiction this passage may be one side of.
type PassageConflict struct {
	Says    string    `json:"says"`
	Other   string    `json:"other"`
	Address string    `json:"address,omitempty"`
	At      time.Time `json:"at"`
}

// PassageVerification is what the verification panel shows for one passage.
type PassageVerification struct {
	Commit  string `json:"commit"`
	Passage string `json:"passage"`
	// Agreed says the passage is agreed. Evidence is named for no other, so for
	// any other there is nothing here.
	Agreed bool `json:"agreed"`
	// Changed is the revision that last changed the passage's words, which the
	// owner's judgment of them names. It is always sent, since 0 is the
	// revision that created the document.
	Changed  int               `json:"changed"`
	Standing *PassageStanding  `json:"standing,omitempty"`
	Evidence []PassageEvidence `json:"evidence"`
	// Description is the document's own check against the code. It never counts
	// toward the state, and is nil for a document that describes no code
	// yet or at all.
	Description *PassageEvidence `json:"description,omitempty"`
	// Conflicts are possible ones, which never change the state.
	Conflicts []PassageConflict `json:"conflicts,omitempty"`
	// InWords is the evidence the newest edit recorded as already true gave in
	// words, which nothing checked.
	InWords string `json:"in_words,omitempty"`
	// Unread is each record that could not be read, in words.
	Unread []string `json:"unread,omitempty"`
}

// ReadPassageVerification is how the passage of the document id names, given by
// its identity or its address, stands at the commit the reading was taken at.
// landings and read, and the errors for a document or passage that is not
// there, are as for ReadPassageDelivery.
func ReadPassageVerification(ctx context.Context, reading DesignDocuments, id, passage string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records VerificationRecords) (PassageVerification, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return PassageVerification{}, ErrNoSuchDocument
	}
	read = readOnce(read)
	now := readVersion(ctx, reading.Commit, line, read)
	if now.problem != "" {
		return PassageVerification{}, fmt.Errorf("read %s at %s: %s", line.Path, shortCommit(reading.Commit), now.problem)
	}
	here, found := now.passageNamed(passage)
	if !found && now.headerProblem != "" && ValidPassageIdentity(passage) {
		return PassageVerification{}, fmt.Errorf("the header of %s, which records its passages' identities, could not be read at %s: %s", line.Path, shortCommit(reading.Commit), now.headerProblem)
	}
	if !found {
		return PassageVerification{}, ErrNoSuchPassage
	}
	verification := PassageVerification{Commit: reading.Commit, Passage: passage, Agreed: here.Agreed, Changed: here.Changed, Evidence: []PassageEvidence{}}
	if !here.Agreed {
		return verification, nil
	}
	v := verifying{commit: reading.Commit, line: line, now: now, landings: landings, read: read, records: records}
	verification.Evidence = v.evidence(ctx, here)
	standing := v.standing(verification.Evidence)
	verification.Standing = &standing
	verification.Description = v.description()
	for _, conflict := range documentConflicts(ctx, reading, line, now.passages, read) {
		if conflict.Passage == here.Address {
			verification.Conflicts = append(verification.Conflicts, PassageConflict{Other: conflict.Other, Address: conflict.OtherAddress, At: conflict.At,
				Says: fmt.Sprintf("A check of the documents found that this passage may contradict %s, which says: “%s”", conflict.Other, conflict.There)})
		}
	}
	outcomes, err := ReadPassageOutcomes(ctx, reading, id, here.Address, landings, read,
		func(context.Context) (*WorkItemTitles, error) { return &WorkItemTitles{unreadable: true}, nil })
	if err != nil {
		verification.Unread = append(verification.Unread, "what became of its edits: "+err.Error())
	}
	verification.Unread = append(verification.Unread, outcomes.Unread...)
	for _, edit := range outcomes.Edits {
		if edit.Outcome == artifact.OutcomeAlreadyTrue && edit.Names != "" {
			// An outcome that names entries is answered by their results above.
			if len(edit.Evidence) == 0 {
				verification.InWords = fmt.Sprintf("Revision %d recorded this passage as already true and gave its evidence in words: “%s” Nothing checked that evidence, so it does not count toward the state.", edit.Revision, edit.Names)
			}
			break
		}
	}
	return verification, ctx.Err()
}

// passageNamed is the passage with an identity or an address.
func (v *documentVersion) passageNamed(name string) (artifact.PassageReading, bool) {
	at := slices.IndexFunc(v.passages, func(each artifact.PassageReading) bool {
		return each.Address == name || each.ID != "" && each.ID == name
	})
	if at < 0 {
		return artifact.PassageReading{}, false
	}
	return v.passages[at], true
}

// verifying is one reading of how a document's passages stand.
type verifying struct {
	commit   string
	line     TreeDocument
	now      *documentVersion
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error)
	read     func(ctx context.Context, commit, path string) ([]byte, error)
	records  VerificationRecords
	// versions is the documents read so far, by commit and path, and nil where
	// they are not kept.
	versions map[string]*documentVersion
	// main is the record of the checks on main, once it has been asked for.
	main    *RecordedMainChecks
	mainErr error
	// results is the judgments and observations, once they have been asked for,
	// and approved the approvals for the passage whose evidence is being read.
	results  readOnceFor[doccheck.EvidenceResult]
	approved readOnceFor[PassageApproval]
}

// remembering is v answering each question to Git once, for a reading of many
// passages.
func (v verifying) remembering() *verifying {
	landings, after := v.landings, v.records.AtOrAfter
	type listed struct {
		commits []doccoverage.Commit
		err     error
	}
	histories := map[string]listed{}
	v.landings = func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error) {
		key := fmt.Sprintf("%s %d %s", commit, limit, path)
		if _, asked := histories[key]; !asked {
			commits, err := landings(ctx, commit, path, limit)
			histories[key] = listed{commits, err}
		}
		return histories[key].commits, histories[key].err
	}
	answers := map[[2]string]bool{}
	v.records.AtOrAfter = func(ctx context.Context, given, commit string) (bool, error) {
		key := [2]string{given, commit}
		answer, asked := answers[key]
		if asked {
			return answer, nil
		}
		answer, err := after(ctx, given, commit)
		if err == nil {
			answers[key] = answer
		}
		return answer, err
	}
	v.read = readOnce(v.read)
	v.versions = map[string]*documentVersion{}
	return &v
}

// of is v reading another document's passages, with what it has been told of
// the records kept.
func (v *verifying) of(line TreeDocument, now *documentVersion) *verifying {
	other := *v
	other.line, other.now = line, now
	return &other
}

// version is the document as commit left it.
func (v *verifying) version(ctx context.Context, commit string) *documentVersion {
	key := commit + " " + v.line.Path
	if held := v.versions[key]; held != nil {
		return held
	}
	version := readVersion(ctx, commit, v.line, v.read)
	if v.versions != nil {
		v.versions[key] = version
	}
	return version
}

// passageStanding is the state alone.
func (v *verifying) passageStanding(ctx context.Context, here artifact.PassageReading) *PassageStanding {
	standing := v.standing(v.evidence(ctx, here))
	return &standing
}

// standing works out one of the four states from how each piece of evidence
// stands (ruling 5).
func (v *verifying) standing(evidence []PassageEvidence) PassageStanding {
	if v.now.headerProblem != "" {
		return PassageStanding{State: PassageNotChecked, Says: "The document's header, which names the evidence for its passages, could not be read, so what is named for this passage is not known: " + v.now.headerProblem + "."}
	}
	if len(evidence) == 0 {
		return PassageStanding{State: PassageNotChecked, Says: "No evidence is named for this passage yet, so nothing has been checked for it."}
	}
	var passed, failed, unchecked int
	var reasons []string
	for _, each := range evidence {
		switch each.State {
		case EvidencePassed:
			passed++
		case EvidenceFailed:
			failed++
		default:
			unchecked++
			if !slices.Contains(reasons, each.Reason) {
				reasons = append(reasons, each.Reason)
			}
		}
	}
	state := PassagePartlyMet
	switch {
	case passed == len(evidence):
		state = PassageVerified
	case passed == 0 && failed > 0:
		state = PassageNotMet
	case passed == 0:
		state = PassageNotChecked
	}
	var said []string
	for _, count := range []struct {
		of   int
		says string
	}{{passed, "passed"}, {failed, "failed"}, {unchecked, plural(unchecked, "is", "are") + " not checked (" + strings.Join(reasons, "; ") + ")"}} {
		if count.of > 0 {
			said = append(said, fmt.Sprintf("%d %s", count.of, count.says))
		}
	}
	return PassageStanding{State: state, Says: fmt.Sprintf("Of %s named for this passage, %s.", counted(len(evidence), "piece of evidence", "pieces of evidence"), strings.Join(said, ", "))}
}

// evidence is each piece of evidence the header names for a passage and how it
// stands.
func (v *verifying) evidence(ctx context.Context, here artifact.PassageReading) []PassageEvidence {
	evidence := []PassageEvidence{}
	if v.now.headerProblem != "" {
		return evidence
	}
	v.approved = readOnceFor[PassageApproval]{}
	entries := v.now.header.EvidenceFor(here.ID)
	published := publishedWording{revision: here.Changed}
	if slices.ContainsFunc(entries, func(entry artifact.EvidenceEntry) bool { return entry.Kind != artifact.EvidenceOutside }) {
		published = v.published(ctx, here.Changed)
	}
	for _, entry := range entries {
		each := PassageEvidence{Name: entry.Name, Kind: entry.Kind, State: EvidenceNotChecked, Reason: ReasonNoResult}
		switch entry.Kind {
		case artifact.EvidenceCheck:
			each.What = "A check of the main branch: " + entry.Names
			if entry.Test != "" {
				each.What += ", for the test " + entry.Test + " in it"
			}
			v.check(ctx, entry, published, &each)
		case artifact.EvidenceJudgment:
			each.What = "A judgment: " + entry.Names
			each.Says = "No judgment of it is recorded."
			v.recordedResult(ctx, entry, published, &each)
		default:
			each.What = "Something outside the repository: " + entry.Names + ", which the " + entry.Reader.Title() + " can read"
			each.Says = "The " + entry.Reader.Title() + " has recorded no reading of it."
			v.recordedResult(ctx, entry, published, &each)
		}
		evidence = append(evidence, each)
	}
	return evidence
}

// publishedWording is where the wording of a passage as it now stands was
// published: the revision that changed it, and the oldest commit known to hold
// it. problem is why an older commit may hold it too.
type publishedWording struct {
	revision int
	commit   string
	problem  string
}

// published finds the commit that published a revision, reading the document's
// landed changes from the newest back until one is older than that revision.
func (v *verifying) published(ctx context.Context, revision int) publishedWording {
	published := publishedWording{revision: revision}
	commits, err := v.landings(ctx, v.commit, v.line.Path, MaxOutcomeCommits+1)
	if err != nil {
		published.problem = "the document's history could not be read: " + err.Error()
		return published
	}
	oldest := -1
	for _, commit := range commits[:min(len(commits), MaxOutcomeCommits)] {
		version := v.version(ctx, commit.ID)
		if unread := version.problem + version.headerProblem; unread != "" {
			published.problem = fmt.Sprintf("the document could not be read as the change at %s left it: %s", shortCommit(commit.ID), unread)
			continue
		}
		if version.revision < revision {
			return published
		}
		oldest, published.commit, published.problem = version.revision, commit.ID, ""
	}
	if oldest != revision && published.problem == "" {
		published.problem = fmt.Sprintf("the document's history, as far back as it is read, does not reach revision %d, which last changed this passage", revision)
	}
	return published
}

// notRead marks a piece of evidence not checked because a source of its result
// could not be read, or refused the read.
func (e *PassageEvidence) notRead(source string, err error) {
	e.again = true
	e.State, e.Reason, e.Says = EvidenceNotChecked, ReasonUnread, source+" could not be read: "+err.Error()+"."
	if errors.Is(err, fs.ErrPermission) {
		e.Reason, e.Says = ReasonRefused, source+" refused the read: "+err.Error()+"."
	}
}

// check reads the result of the check an entry names: the latest run of it, on
// this machine or on the forge, on a commit at or after the one that published
// the passage's wording (rulings 3 and 4). A run that could not run never stands
// over a result for the same commit, as in runstate.ReadMainCheckStanding.
func (v *verifying) check(ctx context.Context, entry artifact.EvidenceEntry, published publishedWording, each *PassageEvidence) {
	if v.main == nil && v.mainErr == nil {
		var recorded RecordedMainChecks
		if recorded, v.mainErr = v.records.MainChecks(); v.mainErr == nil {
			v.main = &recorded
		}
	}
	if v.mainErr != nil {
		each.notRead("The record of the checks on main", v.mainErr)
		return
	}
	resultIn := func(run runstate.MainCheckRun) *runstate.MainCheckResult {
		at := slices.IndexFunc(run.Checks, func(check runstate.MainCheckResult) bool { return check.Command == entry.Names })
		if at < 0 {
			return nil
		}
		return &run.Checks[at]
	}
	ended := func(result *runstate.MainCheckResult) bool {
		return result != nil && result.Outcome != runstate.MainCheckCouldNotRun
	}
	runs := map[runstate.MainCheckSource]bool{
		runstate.MainCheckFromHere:  slices.Contains(v.main.Here, entry.Names),
		runstate.MainCheckFromForge: slices.Contains(v.main.Forge, entry.Names),
	}
	type commitOf struct {
		from   runstate.MainCheckSource
		commit string
	}
	settled := map[commitOf]bool{}
	for _, run := range v.main.Runs {
		if result := resultIn(run); result != nil {
			runs[run.From] = true
			settled[commitOf{run.From, run.Commit}] = settled[commitOf{run.From, run.Commit}] || ended(result)
		}
	}
	var older *runstate.MainCheckRun
	past := map[runstate.MainCheckSource]bool{}
	for i := len(v.main.Runs) - 1; i >= 0; i-- {
		run := v.main.Runs[i]
		result := resultIn(run)
		// A run that got no result for any check says something of this one; a
		// run of others alone says nothing of it.
		if !runs[run.From] || run.Commit == "" || result == nil && len(run.Checks) > 0 || !ended(result) && settled[commitOf{run.From, run.Commit}] {
			continue
		}
		// Main only moves forward, so once one run of a source is older than the
		// wording, so is every earlier one.
		if !past[run.From] && published.commit != "" {
			after, err := v.records.AtOrAfter(ctx, published.commit, run.Commit)
			if err != nil {
				each.notRead("The history of main", err)
				return
			}
			if after {
				each.ran(entry, run, result)
				return
			}
			past[run.From] = true
		}
		if older == nil && ended(result) {
			older = &run
		}
	}
	switch {
	case older != nil && published.problem != "":
		each.Reason = ReasonUnread
		each.Says = "Whether its latest result is newer than this passage's wording is not known, because " + published.problem + "."
	case older != nil:
		each.ran(entry, *older, resultIn(*older))
		each.Says = fmt.Sprintf("It %s, but revision %d has changed this passage since, so that result does not count.", resultIn(*older).Outcome.Words(), published.revision)
		each.State, each.Reason = EvidenceNotChecked, ReasonOlder
	case !runs[runstate.MainCheckFromHere] && !runs[runstate.MainCheckFromForge]:
		each.Says = "The project declares no check by this name for its main branch, and none is recorded."
	default:
		each.Says = "It has not run on main since this wording was published."
	}
}

// ran records how a run of the entry's check ended. A nil result is a run that
// got none for any check.
func (e *PassageEvidence) ran(entry artifact.EvidenceEntry, run runstate.MainCheckRun, result *runstate.MainCheckResult) {
	e.At, e.Commit = run.EndedAt, run.Commit
	where := "on this machine"
	if run.From == runstate.MainCheckFromForge {
		where = "on the forge"
	}
	e.Of = fmt.Sprintf("the %s branch, %s", run.Branch, where)
	detail := run.Detail
	if result != nil {
		detail, e.URL = result.Detail, result.URL
	}
	because := ""
	if detail != "" {
		because = ": " + strings.TrimSuffix(detail, ".")
	}
	// A reading of the forge records its cause as a whole sentence, which is said
	// as it stands rather than after the same words again.
	recorded := func(otherwise string) string {
		if detail == "" {
			return otherwise
		}
		return strings.ToUpper(detail[:1]) + strings.TrimSuffix(detail[1:], ".") + "."
	}
	switch {
	case result == nil && run.From == runstate.MainCheckFromForge:
		e.Reason, e.Says = ReasonUnread, recorded("The forge could not be read.")
	case result != nil && result.Skipped:
		e.Reason, e.Says = ReasonSkipped, recorded("The forge skipped it.")
	case result == nil || result.Outcome == runstate.MainCheckCouldNotRun:
		e.Reason, e.Says = ReasonCouldNotRun, "It could not run"+because+"."
	case result.Outcome == runstate.MainCheckPassed:
		e.State, e.Reason, e.Says = EvidencePassed, "", "It passed."
		if entry.Test != "" {
			e.Says = "The test " + entry.Test + " was passed as part of its check."
		}
		if result.FirstRun != nil {
			e.Says += " Its failing tests failed first and passed when they were run once more."
		}
	default:
		e.State, e.Reason, e.Says = EvidenceFailed, "", "It failed"+because+"."
		if len(result.FailingTests) > 0 {
			e.Says = "It failed. The tests it named: " + strings.Join(result.FailingTests, ", ") + "."
		}
	}
}

// The states of a document's own check against the code, none of them one a
// passage may have.
const (
	DescriptionChecked   = "Checked as a description only"
	DescriptionUntrue    = "Description found out of date"
	DescriptionUncertain = "Could not tell"
)

// description is the document's latest check against the code, which never
// counts toward a passage's state, or nil where it describes no code or is a
// plan nothing of which is built, which is never said to be checked against it.
func (v *verifying) description() *PassageEvidence {
	built := v.line.Built
	if built == "" {
		built = string(v.now.header.Built)
	}
	if len(v.now.header.Covers) == 0 || doccoverage.Planned(built) {
		return nil
	}
	each := &PassageEvidence{What: "This document against the code it describes", State: EvidenceNotChecked, Reason: ReasonNoResult, Says: "No check of it is recorded."}
	checks, err := v.records.DocumentChecks()
	if err != nil {
		each.notRead("The record of document checks", err)
		return each
	}
	check := checks[v.line.ID]
	if !check.Answer.Valid() {
		return each
	}
	each.Reason, each.At, each.Commit, each.Of = "", check.At, check.Commit, "the main branch"
	switch check.Answer {
	case doccoverage.AnswerStillTrue:
		each.State, each.Says = DescriptionChecked, "It was checked against the code and found still true."
	case doccoverage.AnswerUntrue:
		each.State, each.Says = DescriptionUntrue, "It was checked against the code and found no longer true: "+check.Reason
	default:
		each.State, each.Says = DescriptionUncertain, "It was checked against the code and the check could not tell: "+check.Reason
	}
	return each
}
