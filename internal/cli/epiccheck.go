package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccheck"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/maincheck"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// epicChecks makes the check of the whole epic (internal/epiccheck) for this
// product, in a session of its own with the reviewer agent's model, account and
// provider, once status shows every member of a named epic done.
type epicChecks struct {
	parts  components
	runner execution.ProcessRunner
	// standing reads the whole standing status shows, and is
	// readmodel.ReadStanding where nil. A test counts it.
	standing func(ctx context.Context, sources readmodel.Sources) readmodel.Standing
}

// epicCheckSource marks what the harness writes in a check's event log, before
// the call and after it, which is what a check is looked up in.
const epicCheckSource = "harness.epic-check"

func epicChecksFrom(parts components) orchestrator.ScheduleEpicChecks {
	if parts.branchReviews == nil || agentNameForRole(parts.config, domain.RoleReviewer) == "" {
		return nil
	}
	return epicChecks{parts, parts.runner, nil}
}

// Owed answers no while the operator has paused what the harness spends.
func (e epicChecks) Owed(ctx context.Context) (bool, error) {
	if _, held, err := e.parts.holds.Held(); err != nil || held {
		return false, err
	}
	due, err := e.due(ctx)
	return len(due) > 0, err
}

// dueCheck is an epic whose check is owed, and each member status counted done
// by what its close recorded, a tie to the item that delivered it or that its work
// changes no file, at the same reading.
type dueCheck struct {
	epicscope.Epic
	delivered map[string]readmodel.EpicLandedCommit
}

// due is each open epic whose check the harness owes, from the same reading of
// where the epic stands that status shows. That reading is built only where an
// open epic's own records say a check may be owed (mayBeDue), so an idle pull
// does not rebuild the whole standing.
func (e epicChecks) due(ctx context.Context) ([]dueCheck, error) {
	record, err := epicscope.Read(e.parts.stateRoot, e.parts.config.Product.ID)
	if err != nil || !record.On() {
		return nil, err
	}
	if !e.mayBeDue(ctx, record) {
		return nil, nil
	}
	var standing readmodel.Standing
	if e.standing != nil {
		standing = e.standing(ctx, standingSources(e.parts.configPath))
	} else {
		// The picture the epic events built at this pull where they did, so one
		// pull never builds it twice; a fresh one otherwise (keptstanding.go).
		standing = e.parts.kept.forCheck(ctx, e.parts.configPath, e.standingKey(record))
	}
	if standing.Epics == nil {
		return nil, nil
	}
	var due []dueCheck
	for _, open := range standing.Epics.Open {
		if epic, named := record.Named(open.WorkItemID); named && epic.Open() && open.CheckDue() {
			owed := dueCheck{Epic: epic, delivered: map[string]readmodel.EpicLandedCommit{}}
			for _, landed := range open.Landed {
				if landed.DeliveredBy != "" || landed.NoFile != nil {
					owed.delivered[landed.WorkItemID] = landed
				}
			}
			due = append(due, owed)
		}
	}
	return due, nil
}

// standingKey is what a picture the check builds is kept under for the epic
// events. Reports that cannot be read give a key nothing matches, so the events
// build their own.
func (e epicChecks) standingKey(record epicscope.Record) string {
	if e.parts.reports == nil {
		return ""
	}
	reports, err := e.parts.reports.List()
	if err != nil {
		return ""
	}
	handlings, err := e.parts.reports.Handlings()
	if err != nil {
		return ""
	}
	return standingKey(record, reports, handlings)
}

// mayBeDue reports whether any open epic the operator named may owe its check of
// the whole epic, read from its progress, its items' runs and, where those leave
// it open, its members in the tracker (readmodel.EpicCheckMayBeOwed). Whatever
// cannot be read answers yes, so the whole standing decides as it always did.
func (e epicChecks) mayBeDue(ctx context.Context, record epicscope.Record) bool {
	view, err := epicprogress.Read(e.parts.stateRoot, e.parts.config.Product.ID, record)
	if err != nil || e.parts.store == nil {
		return true
	}
	tracker := e.parts.tracker()
	reads := readmodel.EpicCheckReads{
		Runs: e.parts.store.Runs,
		Items: func(ids []string) (map[string]beads.WorkItem, error) {
			bounded, cancel := context.WithTimeout(ctx, trackerCommandTimeout)
			defer cancel()
			return tracker.ShowMany(bounded, ids)
		},
	}
	for _, epic := range record.OpenEpics() {
		if latest, _ := record.Named(epic.WorkItemID); !latest.NamedAt.Equal(epic.NamedAt) {
			continue
		}
		if may, err := readmodel.EpicCheckMayBeOwed(epic, view, reads); err != nil || may {
			return true
		}
	}
	return false
}

// Check makes each check that is owed, or finishes one begun under the same
// identifier. Where another process is making them it does nothing.
func (e epicChecks) Check(ctx context.Context) (cost float64, err error) {
	store, err := e.parts.epicProgress()
	if err != nil {
		return 0, err
	}
	release, held, err := store.Alone()
	if err != nil || !held {
		return 0, err
	}
	defer release()
	due, err := e.due(ctx)
	if err != nil {
		return 0, err
	}
	checker, err := e.checker()
	if err != nil {
		return 0, err
	}
	checker.Judge = func(ctx context.Context, request epiccheck.Request) (string, error) {
		return e.judge(ctx, request, func(line runstate.Spend) { cost += line.AmountUSD })
	}
	var problems []error
	for _, owed := range due {
		epic := owed.Epic
		naming := epicprogress.Of(epic)
		given, id, err := e.given(ctx, epic, owed.delivered)
		if err == nil {
			_, _, err = checker.Check(ctx, naming, id, given)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("epic %s: %w", epic.WorkItemID, err))
		}
	}
	return cost, errors.Join(problems...)
}

func (e epicChecks) checker() (epiccheck.Checker, error) {
	store, err := e.parts.epicProgress()
	if err != nil {
		return epiccheck.Checker{}, err
	}
	cfg := e.parts.config
	commands := slices.Compact(append(append([]string(nil), cfg.Checks...), cfg.LandingChecks...))
	runs, err := runstate.NewMainCheckStore(e.parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return epiccheck.Checker{}, err
	}
	git := e.git()
	return epiccheck.Checker{
		Progress:        store,
		MayStart:        e.parts.wouldStart(),
		LookUp:          e.lookUp,
		Commands:        commands,
		Queued:          e.queued,
		Recorded:        runs.List,
		RunChecks:       e.runChecks,
		TestPaths:       environmentTestPaths(cfg),
		Changed:         git.ChangedBetween,
		Show:            git.Show,
		TestEnvironment: e.testEnvironment,
		Holds:           git.OnBranch,
	}, nil
}

// git reads the product's repository.
func (e epicChecks) git() doccoverage.Git {
	return doccoverage.Git{Process: e.parts.runner, Directory: e.parts.repository}
}

// testEnvironment runs the declared environment named name's test on commit for
// the check of the whole epic, in a worktree of its own: the install steps the
// environment needs first, in the order the project declares them, told the
// project's package cache folder as a run's are, and then the test under its
// own time limit. The checks runner holds both to the machine's limit on how
// many of the same heavy command run at once. An environment the project no
// longer declares, or declares with no test, could not run.
func (e epicChecks) testEnvironment(ctx context.Context, commit, name string) (runstate.MainCheckResult, string, error) {
	cfg := e.parts.config
	at := slices.IndexFunc(cfg.Environments, func(environment config.Environment) bool {
		return strings.TrimSpace(environment.Name) == name
	})
	if at < 0 {
		return runstate.MainCheckResult{Outcome: runstate.MainCheckCouldNotRun, Detail: "the project no longer declares this environment, so there is no test to run"}, "", nil
	}
	environment := cfg.Environments[at]
	test := maincheck.EnvironmentTest{Command: strings.TrimSpace(environment.Test), TimeLimit: environment.Limit()}
	for _, step := range cfg.Install {
		if slices.Contains(environment.Needs, step.Name) {
			test.Installs = append(test.Installs, maincheck.InstallStep{Name: step.Name, Command: step.Run, TimeLimit: step.Limit()})
		}
	}
	if len(test.Installs) > 0 {
		root, err := repowrite.NewRoot(e.parts.stateRoot)
		if err == nil {
			test.Cache, err = root.MakeDirectory(home.InstallCacheDirectoryWithin(root.Path(), string(cfg.Product.ID)), 0o700)
		}
		if err != nil {
			return runstate.MainCheckResult{Command: test.Command, Outcome: runstate.MainCheckCouldNotRun, Detail: "the package cache folder the install steps are told could not be made: " + err.Error()}, "", nil
		}
	}
	return e.checkout().TestOn(ctx, commit, "test-"+commit, test)
}

// environmentTestPaths is, by environment, the paths file of the path check
// whose command is that environment's test: the files the test covers, which is
// what says whether its pass on one commit stands for another. An environment
// whose test no path check runs has none.
func environmentTestPaths(cfg config.Config) map[string]string {
	paths := map[string]string{}
	for _, environment := range cfg.Environments {
		test := strings.TrimSpace(environment.Test)
		for _, check := range cfg.PathChecks {
			if test != "" && strings.TrimSpace(check.Command) == test {
				paths[environment.Name] = check.Paths
				break
			}
		}
	}
	return paths
}

// queued is every merge queue candidate that landed as the commit it was checked
// on, with its finished check run. A queue whose record cannot be read gives
// nothing, so the checks are run instead, which is never wrong.
func (e epicChecks) queued() ([]epiccheck.Queued, error) {
	store, err := runstate.NewMergeQueueStore(e.parts.stateRoot, e.parts.config.Product.ID)
	if err != nil {
		return nil, err
	}
	keys, _ := store.Keys()
	var landed []epiccheck.Queued
	for _, key := range keys {
		entries, err := store.Entries(key)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			landing, found, err := store.Landing(key, entry.EntryID)
			if err != nil || !found {
				continue
			}
			generations, err := store.Generations(key, entry.EntryID)
			if err != nil {
				continue
			}
			landed = append(landed, queuedOf(landing, generations)...)
		}
	}
	return landed, nil
}

// queuedOf is each attempt of a landing whose generation's own candidate is the
// commit that landed and whose checks finished with a result for every command.
// A candidate the forge combined into a commit of its own was not checked as the
// commit that landed, so it gives none.
func queuedOf(landing runstate.MergeQueueLanding, generations []runstate.MergeQueueGeneration) []epiccheck.Queued {
	var landed []epiccheck.Queued
	for _, attempt := range landing.Attempts {
		if attempt.Landed == nil {
			continue
		}
		at := slices.IndexFunc(generations, func(generation runstate.MergeQueueGeneration) bool { return generation.Number == attempt.Generation })
		if at < 0 {
			continue
		}
		generation := generations[at]
		run := generation.CheckRun
		if generation.Candidate != attempt.Landed.Commit || run == nil || run.FinishedAt == nil || run.Problem != "" {
			continue
		}
		queued := epiccheck.Queued{Commit: generation.Candidate, CheckSet: generation.Checks.Digest, At: *run.FinishedAt}
		for _, result := range run.Results {
			check := runstate.MainCheckResult{Command: result.Command, Outcome: runstate.MainCheckFailed, Detail: result.FailingTests}
			switch {
			case result.Passed:
				check.Outcome, check.Detail = runstate.MainCheckPassed, ""
			case result.CouldNotRun != "":
				check.Outcome, check.Detail = runstate.MainCheckCouldNotRun, result.CouldNotRun
			case check.Detail == "":
				check.Detail = fmt.Sprintf("it ended %s with exit code %d", result.Status, result.ExitCode)
			}
			queued.Checks = append(queued.Checks, check)
		}
		landed = append(landed, queued)
	}
	return landed
}

// checkout runs the checks in a worktree of the commit's own under the product's
// state, with the runner and limits every landing check runs under. Each failing
// test's output is kept in a folder of its own beside it, under the limits and
// masking of the scheduled check of the target branch (internal/maincheck).
func (e epicChecks) checkout() *maincheck.Check {
	cfg := e.parts.config
	return &maincheck.Check{
		Repository: e.parts.repository,
		Remote:     cfg.Execution.Remote,
		WorkRoot:   filepath.Join(home.ProductDirectory(e.parts.stateRoot, string(cfg.Product.ID)), "epic-check"),
		OutputRoot: filepath.Join(home.ProductDirectory(e.parts.stateRoot, string(cfg.Product.ID)), "epic-check-output"),
		// Masked in the kept output, as the checks runner masks them.
		RedactValues: e.parts.redactValues,
		Git:          e.parts.runner,
		Checks: checks.Runner{
			Process:           e.parts.runner,
			Timeout:           cfg.Execution.LandingCheckTimeout.Duration(),
			RedactValues:      e.parts.redactValues,
			HiddenExecutables: providerExecutables(cfg),
			Permits:           heavyCheckPermits(cfg, e.parts.stateRoot, e.parts.runner),
			FailingTests:      cfg.FailingTests,
			StateRoot:         e.parts.stateRoot,
		},
		CheckTimeout: cfg.Execution.LandingCheckTimeout.Duration(),
		Product:      cfg.Product.ID,
		Now:          time.Now,
	}
}

func (e epicChecks) runChecks(ctx context.Context, commit string, commands []string) ([]runstate.MainCheckResult, error) {
	checkout := e.checkout()
	checkout.Commands = commands
	return checkout.RunOn(ctx, commit, "check-"+commit)
}

// given is what the check of epic reads, and the identifier it is made under: the
// one begun and not finished, with the commits it read where those hold every
// member's landed change (epiccheck.Absent), or a new one reading the target
// branch's head, or each approved head where changes were handed over.
// delivered is each member counted done by its tie, which is given that tie with
// the tied item's landed change as its own, or because its work changes no file,
// which is given that record.
func (e epicChecks) given(ctx context.Context, epic epicscope.Epic, delivered map[string]readmodel.EpicLandedCommit) (epiccheck.Given, string, error) {
	record, err := epicscope.Read(e.parts.stateRoot, e.parts.config.Product.ID)
	if err != nil {
		return epiccheck.Given{}, "", err
	}
	view, err := epicprogress.Read(e.parts.stateRoot, e.parts.config.Product.ID, record)
	if err != nil {
		return epiccheck.Given{}, "", err
	}
	entry, _ := view.Entry(epicprogress.Of(epic))
	items, err := beads.ReadExport(e.parts.repository, nil)
	if err != nil {
		return epiccheck.Given{}, "", fmt.Errorf("read the tracker's item export: %w", err)
	}
	given := epiccheck.Given{Epic: epic, Entry: entry, Titles: map[string]string{}}
	children := map[string][]string{}
	for _, item := range items {
		given.Titles[item.ID] = item.Title
		if parent := item.DecomposedFrom(); parent != "" {
			children[parent] = append(children[parent], item.ID)
		}
	}
	for _, id := range view.Items(epic) {
		if epic.TakenOut(id) {
			continue
		}
		// A member done because the children it holds are is given with each
		// child's change as part of its own, at any depth; the children are not
		// members, and the sessions that wrote them may not make the check either.
		seen := map[string]bool{}
		for _, part := range slices.Concat([]string{id}, descendants(id, children, seen)) {
			runs, err := e.parts.store.Runs(part)
			if err != nil {
				return epiccheck.Given{}, "", fmt.Errorf("read the runs of %s: %w", part, err)
			}
			title := given.Titles[part]
			if part != id {
				title = fmt.Sprintf("%s, part of %s", title, id)
			}
			member, handed := memberOf(part, title, runs)
			if err := e.tiedChange(view, delivered[part], &member); err != nil {
				return epiccheck.Given{}, "", err
			}
			noFileWork(view, delivered[part], &member)
			given.Members = append(given.Members, member)
			given.Environments = append(given.Environments, epiccheck.EnvironmentsPassed(part, runs)...)
			if handed {
				given.HandedOver = true
				given.Commits = append(given.Commits, member.Change)
			}
		}
	}
	if err := e.takenOutEnvironments(epic, children, &given); err != nil {
		return epiccheck.Given{}, "", err
	}
	// The heads handed over now, before a check under way puts back the ones it read.
	given.Again = given.HandedOver && entry.Repaired(epic, given.Commits)
	id, underway := entry.CheckUnderway()
	if underway {
		if commits := entry.CheckCommits(id); len(commits) > 0 {
			resumed := given
			resumed.Commits = commits
			// A check begun while the epic looked done for a while, and owed
			// again once members added since had landed, recorded a commit that
			// holds none of their changes. It is not resumed there: a new one
			// reads the target branch as it is now.
			missing, err := epiccheck.Absent(ctx, e.git().OnBranch, resumed)
			if err != nil {
				return epiccheck.Given{}, "", err
			}
			if len(missing) == 0 {
				return resumed, id, nil
			}
			if id, err = runstate.NewBranchReviewID(); err != nil {
				return epiccheck.Given{}, "", err
			}
		}
	} else if id, err = runstate.NewBranchReviewID(); err != nil {
		return epiccheck.Given{}, "", err
	}
	if !given.HandedOver {
		head, err := e.checkout().Head(ctx)
		if err != nil {
			return epiccheck.Given{}, "", fmt.Errorf("read the target branch: %w", err)
		}
		given.Commits = []string{head}
	}
	return given, id, nil
}

// tiedChange gives a member counted done by its tie the tied item's landed change
// and the reason the closing role gave, and counts the sessions of that item's
// runs among the member's, since its work is now the epic's.
func (e epicChecks) tiedChange(view epicprogress.View, counted readmodel.EpicLandedCommit, member *epiccheck.Member) error {
	tie, tied := view.Tie(member.WorkItemID)
	if counted.DeliveredBy == "" || !tied || tie.DeliveredBy != counted.DeliveredBy {
		return nil
	}
	member.Delivered = &epiccheck.Delivered{By: tie.DeliveredBy, Commit: counted.Commit, Document: counted.Document, Reason: tie.Reason}
	runs, err := e.parts.store.Runs(tie.DeliveredBy)
	if err != nil {
		return fmt.Errorf("read the runs of %s, which delivered %s: %w", tie.DeliveredBy, member.WorkItemID, err)
	}
	for _, run := range runs {
		member.Sessions = append(member.Sessions, run.ProviderSessionID, run.ReviewSessionID)
	}
	return nil
}

// noFileWork gives a member counted done because its close recorded that its work
// changes no file that record: which role finished it and what each role said.
func noFileWork(view epicprogress.View, counted readmodel.EpicLandedCommit, member *epiccheck.Member) {
	recorded, found := view.NoFileClose(member.WorkItemID)
	if counted.NoFile == nil || !found {
		return
	}
	member.NoFile = &epiccheck.NoFile{FinishedBy: recorded.FinishedBy, Finished: recorded.Finished, ClosedBy: recorded.Role, Reason: recorded.Reason}
}

// takenOutEnvironments adds the environments that passed where the harness runs
// the declared checks in runs of each item the operator took out of the epic, and
// of every child it holds. Such an item is not a member and its change is not
// read, but a step a person took on this machine stays taken when the item that
// recorded the proof leaves the epic (epiccheck.Environment).
func (e epicChecks) takenOutEnvironments(epic epicscope.Epic, children map[string][]string, given *epiccheck.Given) error {
	read := map[string]bool{}
	for _, removal := range epic.Removed {
		id := removal.WorkItemID
		if read[id] || !epic.TakenOut(id) {
			continue
		}
		read[id] = true
		for _, part := range slices.Concat([]string{id}, descendants(id, children, map[string]bool{})) {
			runs, err := e.parts.store.Runs(part)
			if err != nil {
				return fmt.Errorf("read the runs of %s, taken out of the epic: %w", part, err)
			}
			for _, passed := range epiccheck.EnvironmentsPassed(part, runs) {
				passed.TakenOut = id
				given.Environments = append(given.Environments, passed)
			}
		}
	}
	return nil
}

// descendants is every child an item holds in the tracker, at any depth, in order.
func descendants(id string, children map[string][]string, seen map[string]bool) []string {
	seen[id] = true
	var below []string
	for _, child := range slices.Sorted(slices.Values(children[id])) {
		if !seen[child] {
			below = append(below, child)
			below = append(below, descendants(child, children, seen)...)
		}
	}
	return below
}

// memberOf is one member as the check is given it, from its latest run that is its
// work: the commit its change landed as, or the approved head handed over, and its
// review; and every session that wrote or reviewed it. handed is a change still
// waiting on a person's merge.
func memberOf(id, title string, runs []runstate.State) (epiccheck.Member, bool) {
	member := epiccheck.Member{WorkItemID: id, Title: title, Review: "no review is recorded"}
	var work *runstate.State
	for i, run := range runs {
		member.Sessions = append(member.Sessions, run.ProviderSessionID, run.ReviewSessionID)
		if run.Discharges() && (work == nil || run.StartedAt.After(work.StartedAt)) {
			work = &runs[i]
		}
	}
	if work == nil {
		return member, false
	}
	member.Review = fmt.Sprintf("%s: %s", work.ReviewDecision, strings.TrimSpace(work.ReviewSummary))
	handed := false
	switch {
	case work.Integration != nil && work.Integration.TargetCommit != "":
		member.Change = work.Integration.TargetCommit
	case work.PullRequest != nil && work.PullRequest.MergeCommit != "":
		member.Change = work.PullRequest.MergeCommit
	case work.PullRequest != nil && work.PullRequest.Merged && work.PullRequest.ForgeMergeCommit != "":
		// The commit the forge names as a merge made outside the harness, which
		// after a squash or rebase is the only one of its commits the target holds.
		member.Change = work.PullRequest.ForgeMergeCommit
	case work.PullRequest != nil && work.PullRequest.HeadCommit != "":
		member.Change, handed = work.PullRequest.HeadCommit, !work.PullRequest.Merged
	case work.ReviewDecision == runstate.ReviewApprove && work.ReviewHeadCommit != "" && work.ReviewHeadCommit != work.ReviewBaseCommit:
		// An approved head a person brought onto the target branch by hand, which
		// is how the read model counts it landed.
		member.Change = work.ReviewHeadCommit
	}
	return member, handed
}

// ended is what the harness writes of a check's call once it has ended: the
// recorded answer, or why nothing answered. Failed is that a session was started,
// so the call may have cost something.
type ended struct {
	Recorded string `json:"recorded,omitempty"`
	Refused  string `json:"refused,omitempty"`
	Failed   bool   `json:"failed,omitempty"`
}

// maxCheckFailures is how many sessions may end without answering one check
// before nothing more is sent for it and the development manager decides, as for
// any call whose result cannot be known.
const maxCheckFailures = 6

// checkLog is how a check's log stands: the last sequence, how many sessions
// ended without answering, and what the last ending said.
type checkLog struct {
	sequence uint64
	failures int
	looked   epicprogress.Looked
	recorded string
}

func readCheckLog(events []execution.Event) checkLog {
	log := checkLog{looked: epicprogress.NotSent}
	for _, event := range events {
		log.sequence = max(log.sequence, event.Sequence)
		if event.Source != epicCheckSource {
			continue
		}
		var end ended
		switch {
		case event.Type == execution.EventReviewStarted:
			log.looked, log.recorded = epicprogress.CannotTell, ""
		case json.Unmarshal(event.Payload, &end) == nil && end.Recorded != "":
			log.looked, log.recorded = epicprogress.Found, end.Recorded
		default:
			log.looked, log.recorded = epicprogress.NotSent, ""
			if end.Failed {
				log.failures++
			}
		}
	}
	return log
}

// permission is the budget's leave to send a check again.
func (l checkLog) permission() budget.Permission {
	return budget.Decide(budget.Spent{Turns: l.failures}, budget.Limits{Turns: maxCheckFailures}).Permission
}

// lookUp finds what became of a check that was reserved: its answer where the log
// kept one, never sent where nothing was sent or a session ended without an answer
// and another may be sent, and cannot tell where a session was started and nothing
// came back, or no further session may be sent.
func (e epicChecks) lookUp(id string) (string, epicprogress.Looked, error) {
	events, err := e.parts.branchReviews.LoadEvents(id)
	if err != nil {
		return "", epicprogress.CannotTell, nil
	}
	log := readCheckLog(events)
	if log.looked == epicprogress.NotSent && !log.permission().Granted() {
		return fmt.Sprintf("%d sessions ended without answering", log.failures), epicprogress.CannotTell, nil
	}
	return log.recorded, log.looked, nil
}

// judge makes one check in a new session that is never resumed and may use no
// tool. It asks internal/budget's leave first, which is refused once
// maxCheckFailures sessions ended without answering, and records a usage limit
// the provider met, naming the check, which has neither a run nor a conversation.
func (e epicChecks) judge(ctx context.Context, request epiccheck.Request, spent func(runstate.Spend)) (string, error) {
	parts, cfg := e.parts, e.parts.config
	events, err := parts.branchReviews.LoadEvents(request.ID)
	if err != nil {
		return "", err
	}
	before := readCheckLog(events)
	if !before.permission().Granted() {
		return "", errors.New("no further session may be started for the check")
	}
	sequence := before.sequence
	write := func(kind execution.EventType, payload any) error {
		event, err := execution.NewEvent(request.ID, sequence+1, time.Now(), kind, epicCheckSource, payload)
		if err == nil {
			err = parts.branchReviews.AppendEvent(event)
		}
		if err == nil {
			sequence++
		}
		return err
	}
	if err := write(execution.EventReviewStarted, nil); err != nil {
		return "", fmt.Errorf("record that the check is sent: %w", err)
	}
	name := agentNameForRole(cfg, domain.RoleReviewer)
	reviewer := cfg.Agents[name]
	account, err := cfg.AgentAccountEndpoint(parts.stateRoot, name)
	if err != nil {
		return "", errors.Join(err, write(execution.EventReviewCompleted, ended{Refused: err.Error()}))
	}
	provider := spend.Metered{
		Provider: providerBackendIn(cfg, parts.stateRoot, reviewer.Backend, e.runner, account.Directory),
		Log:      parts.spend,
		ToolUse:  parts.toolUse(),
		Recorded: spent,
		Attribution: spend.Attribution{ProductID: cfg.Product.ID, Agent: name, Phase: runstate.SpendPhaseReview, AccountAlias: account.Alias,
			ConfigRevision: cfg.Revision(), Backend: reviewer.Backend, BranchReviewID: request.ID, Billing: cfg.AccountBilling(account.Alias)},
	}
	result, err := provider.Run(ctx, backend.RunRequest{
		RunID: request.ID, Role: domain.RoleReviewer, WorkingDirectory: parts.repository,
		Prompt: execution.NewRedactor(parts.redactValues...).Redact(request.Prompt), SystemPrompt: request.System,
		Model: reviewer.Model, Effort: cfg.InvocationEffort(reviewer, reviewer.Model), AllowedTools: []string{},
		Timeout: reviewer.TimeLimits.ReviewLimit(), LastSequence: sequence, RedactValues: parts.redactValues,
		EventSink: func(event execution.Event) error {
			sequence = max(sequence, event.Sequence)
			return parts.branchReviews.AppendEvent(event)
		},
		AccountAlias: account.Alias, AccountConfigDir: account.Directory,
		// The adapter asks the budget, with the account the request carries as
		// its process starts, whether this call may be charged to it.
		AskBudget: cfg.AskBudget(operatorPause(parts.holds)),
	})
	if limit := result.UsageLimit; limit != nil && (err != nil || result.IsError) && parts.usageLimits != nil {
		refusal := runstate.UsageLimitExhaustion{SchemaVersion: runstate.UsageLimitSchemaVersion, ProductID: cfg.Product.ID, At: time.Now().UTC(),
			Waiting: "the check of the whole of a named epic, " + request.ID, Kind: limit.Kind, AccountAlias: account.Alias, Model: strings.TrimSpace(reviewer.Model)}
		if !limit.ResetsAt.IsZero() {
			resets := limit.ResetsAt.UTC()
			refusal.ResetsAt = &resets
		}
		if recordErr := parts.usageLimits.Record(refusal); recordErr != nil {
			err = errors.Join(err, fmt.Errorf("record the provider's refusal: %w", recordErr))
		}
	}
	if err == nil && result.IsError {
		err = errors.New("the checking session failed: " + result.DescribeFailure())
	}
	if err != nil {
		// A call the provider refused costs nothing and is sent again; one whose
		// session started may have cost something and counts toward the limit on
		// sessions for this check.
		// Nor does one the operator's pause kept from starting: the check stays
		// owed and is sent once the pause lifts.
		failed := budget.PausedBy(err) == nil && result.UsageLimit == nil && result.ServerOverload == nil && result.ProviderOutage == nil && (result.SessionID != "" || result.LastEvent != 0)
		return "", errors.Join(err, write(execution.EventReviewCompleted, ended{Refused: err.Error(), Failed: failed}))
	}
	says, err := epiccheck.Recorded(result.FinalText, result.SessionID)
	if err != nil {
		return "", errors.Join(err, write(execution.EventReviewCompleted, ended{Refused: err.Error()}))
	}
	if err := write(execution.EventReviewCompleted, ended{Recorded: says}); err != nil {
		return "", fmt.Errorf("record the answer: %w", err)
	}
	return says, nil
}
