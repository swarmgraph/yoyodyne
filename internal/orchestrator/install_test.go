package orchestrator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// npmTestCheck is the check an npm project's developer runs first: it passes
// only where the packages the install step puts in node_modules are there.
const npmTestCheck = "sh scripts/test-packages.sh"

// npmProjectRepository is the TypeScript fixture made into a project whose
// checks need packages a fresh checkout lacks: a package.json and lock file
// tracked by Git, node_modules ignored by it, and a check that fails without
// the package installed. files adds to or replaces what the project carries.
func npmProjectRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	repository := filepath.Join(t.TempDir(), "npm-project")
	if err := os.CopyFS(repository, os.DirFS(nonGoFixture)); err != nil {
		t.Fatalf("CopyFS(%q) error = %v", nonGoFixture, err)
	}
	project := map[string]string{
		".gitignore":                   "node_modules/\n",
		"package.json":                 `{"name":"npm-project","version":"1.0.0","private":true,"dependencies":{"greeting":"file:vendor/greeting"}}` + "\n",
		"package-lock.json":            `{"name":"npm-project","lockfileVersion":3,"requires":true,"packages":{}}` + "\n",
		"vendor/greeting/package.json": `{"name":"greeting","version":"1.0.0","main":"index.js"}` + "\n",
		"vendor/greeting/index.js":     "module.exports = 'hello';\n",
		"scripts/test-packages.sh":     "#!/bin/sh\nset -eu\nif [ ! -f node_modules/greeting/package.json ]; then\n  echo 'node_modules/greeting is missing: the packages were not installed' >&2\n  exit 1\nfi\necho 'greeting is installed'\n",
		// What `npm ci` does with a lock file naming one package, for a machine
		// that may not have npm: it fetches into the cache it is told and puts
		// the package in node_modules.
		"scripts/npm-ci.sh": "#!/bin/sh\nset -eu\n: \"${YOYODYNE_INSTALL_CACHE:?the install cache was not named}\"\nmkdir -p \"$YOYODYNE_INSTALL_CACHE/_cacache\" node_modules/greeting\nprintf fetched > \"$YOYODYNE_INSTALL_CACHE/_cacache/greeting\"\ncp vendor/greeting/package.json vendor/greeting/index.js node_modules/greeting/\necho 'added 1 package in 1s'\n",
	}
	for name, content := range files {
		project[name] = content
	}
	for name, content := range project {
		target := filepath.Join(repository, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runPipelineGit(t, repository, "init", "-b", "main")
	runPipelineGit(t, repository, "config", "user.name", "Yoyodyne Test")
	runPipelineGit(t, repository, "config", "user.email", "yoyodyne@example.invalid")
	disablePipelineMaintenance(t, repository)
	t.Cleanup(func() { removeLinkedPipelineWorktrees(t, repository) })
	runPipelineGit(t, repository, "add", ".")
	runPipelineGit(t, repository, "commit", "-m", "initial")
	return repository
}

// npmProjectPipeline is the fixture's pipeline with the npm step declared, the
// developer's first check added, and a state directory to keep the cache in.
func npmProjectPipeline(t *testing.T, repository string, tracker *orchestratortest.Tracker, provider *orchestratortest.Backend, run string) (Pipeline, *runstate.Store) {
	t.Helper()
	pipeline, store := nonGoFixturePipeline(t, repository, tracker, provider)
	pipeline.StateRoot = t.TempDir()
	pipeline.Config.Checks = append(pipeline.Config.Checks, npmTestCheck)
	pipeline.Config.Install = []config.InstallStep{{
		Name:      "npm packages",
		Run:       run,
		Inputs:    []string{"package.json", "package-lock.json"},
		Outputs:   []string{"node_modules"},
		TimeLimit: config.Duration(5 * time.Minute),
	}}
	return pipeline, store
}

func npmProjectItem(id string) *orchestratortest.Tracker {
	return &orchestratortest.Tracker{Item: beads.WorkItem{
		ID:                 id,
		Title:              "Add a farewell greeting",
		Description:        "Follow docs/design.md",
		AcceptanceCriteria: "src/farewell.ts exports farewell()",
		Status:             "open",
	}}
}

// developerRunsItsFirstCheck is a developer whose first act is the project's
// check before any edit, as the rule on verifying before submitting asks; it
// keeps what that check said, then makes its change.
func developerRunsItsFirstCheck(firstCheck *string, firstCheckErr *error) func(backend.RunRequest) error {
	return func(request backend.RunRequest) error {
		if *firstCheck == "" && *firstCheckErr == nil {
			command := exec.Command("/bin/sh", "-c", npmTestCheck)
			command.Dir = request.WorkingDirectory
			output, err := command.CombinedOutput()
			*firstCheck, *firstCheckErr = string(output), err
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "src", "farewell.ts"), []byte(nonGoSource("  ")), 0o600)
	}
}

// A project declaring an npm step has it run in the run's worktree after the
// worktree is made and before the developer's first turn: the developer's
// first check finds node_modules, the step alone is told the cache folder kept
// for the project under the state directory, the run records the step, and
// what the step installed reaches no commit.
func TestAnNpmProjectsDeveloperFindsItsPackagesInstalledOnItsFirstCheck(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, nil)
	tracker := npmProjectItem("npm-project-1")
	var firstCheck string
	var firstCheckErr error
	provider := orchestratortest.RoleBackend(developerRunsItsFirstCheck(&firstCheck, &firstCheckErr), approveVerdict)
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, "sh scripts/npm-ci.sh")

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if firstCheckErr != nil || !strings.Contains(firstCheck, "greeting is installed") {
		t.Fatalf("the developer's first check = %q, %v; want it to find node_modules/greeting", firstCheck, firstCheckErr)
	}
	if outcome.Status != runstate.StatusSucceeded || !outcome.WorkItemClosed {
		t.Fatalf("Run() outcome = %#v", outcome)
	}

	developerRequests := provider.RequestsForRole(domain.RoleDeveloper)
	if len(developerRequests) != 1 {
		t.Fatalf("developer invocations = %d, want 1", len(developerRequests))
	}
	prompt := developerRequests[0].Prompt
	for _, want := range []string{"# This project's dependencies", "npm packages: installs node_modules from package.json, package-lock.json", "not installed within the same turn", "before the checks that judge your change and before your next repair round"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("developer prompt does not say %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "YOYODYNE_INSTALL_CACHE") {
		t.Fatalf("developer prompt names the install cache, which only the step is told:\n%s", prompt)
	}

	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Install) != 1 {
		t.Fatalf("install records = %#v, want the one step", state.Install)
	}
	record := state.Install[0]
	want, err := installDigest(repository, []string{"package.json", "package-lock.json"})
	if err != nil {
		t.Fatal(err)
	}
	if record.Name != "npm packages" || record.InputDigest != want || record.Result != runstate.InstallPassed || record.StartedAt.IsZero() || record.DurationMilliseconds < 0 {
		t.Fatalf("install record = %#v, want the step, digest %s, and a pass", record, want)
	}
	if record.Directory != state.WorktreePath {
		t.Fatalf("install record directory = %q, want the run's worktree %q", record.Directory, state.WorktreePath)
	}
	if !strings.Contains(record.Output, "added 1 package") {
		t.Fatalf("install record output = %q, want what the step printed", record.Output)
	}

	root, err := filepath.EvalSymlinks(pipeline.StateRoot)
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(root, filepath.FromSlash(home.InstallCacheDirectoryWithin(root, string(pipeline.Config.Product.ID))))
	if content, err := os.ReadFile(filepath.Join(cache, "_cacache", "greeting")); err != nil || string(content) != "fetched" {
		t.Fatalf("install cache %s holds %q, %v; want what the step fetched into it", cache, content, err)
	}
	if info, err := os.Stat(cache); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("install cache %s = %v, %v; want a folder only the harness's user may open", cache, info, err)
	}
	worktree, err := filepath.EvalSymlinks(state.WorktreePath)
	if err == nil && strings.HasPrefix(cache+string(filepath.Separator), worktree+string(filepath.Separator)) {
		t.Fatalf("install cache %s is inside the run's worktree %s", cache, worktree)
	}

	if files := gitOutput(t, repository, "ls-files", "node_modules"); strings.TrimSpace(files) != "" {
		t.Fatalf("the integrated change carries %q; nothing the step installed may reach a commit", files)
	}
}

// npmOffline is what every npm command in these tests carries so that it makes
// no network connection. --offline alone does not do that: npm still asks
// registry.npmjs.org whether a newer npm exists, once per fresh cache, and each
// test's cache is fresh. Inside a developer run's sandbox that request is
// refused, and npm's own defaults wait five minutes for a fetch and retry it,
// which is how `make test` came to be reported waiting ten minutes on it. So the update
// check is turned off, and any fetch a later npm adds fails at once rather
// than waiting, which fails this test naming the npm step.
const npmOffline = "--offline --no-update-notifier --fetch-retries=0 --fetch-timeout=10000 --no-audit --no-fund"

// npmNoCompileCache is set for every npm command in these tests so that npm
// exits once its work is done. npm turns on Node's compile cache, which Node
// writes under TMPDIR as the process exits, after npm has printed that it
// finished: hundreds of files, each renamed into place. A check's TMPDIR is a
// new empty folder, so an install step writes the whole of it every time, and
// where renames are slow that outlasts the install many times over and runs
// into the step's time limit. It has nothing to do with what is installed.
const npmNoCompileCache = "NODE_DISABLE_COMPILE_CACHE=1"

// The same project, installed by npm itself, offline, from a package the
// project carries: what the operator's own projects declare. It needs npm, so
// a machine without it skips it; the test above holds the harness's side of it
// either way. It needs no network, so it runs the same inside a developer
// run's sandbox as anywhere else.
func TestAnNpmCiStepInstallsBeforeTheDeveloperStarts(t *testing.T) {
	t.Parallel()

	npm, err := exec.LookPath("npm")
	if err != nil {
		t.Skipf("npm is not installed here: %v", err)
	}
	// The lock file npm itself writes for the project, made offline with a
	// cache of the test's own so nothing in the user's npm cache is touched.
	// It is given a minute, so a step that waits on something is ended and
	// named rather than holding the package's tests.
	scratch := t.TempDir()
	project := filepath.Join(scratch, "lock")
	if err := os.MkdirAll(filepath.Join(project, "vendor", "greeting"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"package.json":                 `{"name":"npm-project","version":"1.0.0","private":true,"dependencies":{"greeting":"file:vendor/greeting"}}` + "\n",
		"vendor/greeting/package.json": `{"name":"greeting","version":"1.0.0","main":"index.js"}` + "\n",
		"vendor/greeting/index.js":     "module.exports = 'hello';\n",
	} {
		if err := os.WriteFile(filepath.Join(project, filepath.FromSlash(name)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lockContext, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	lock := exec.CommandContext(lockContext, npm, append([]string{"install", "--package-lock-only", "--cache", filepath.Join(scratch, "cache")}, strings.Fields(npmOffline)...)...)
	lock.Dir = project
	lock.Env = append(os.Environ(), npmNoCompileCache)
	if output, err := lock.CombinedOutput(); lockContext.Err() != nil {
		t.Fatalf("npm install --package-lock-only did not finish within a minute offline; it should need no network: %s", output)
	} else if err != nil {
		t.Skipf("npm could not write a lock file offline here, so npm ci cannot be asked: %v: %s", err, output)
	}
	lockFile, err := os.ReadFile(filepath.Join(project, "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}

	repository := npmProjectRepository(t, map[string]string{"package-lock.json": string(lockFile)})
	tracker := npmProjectItem("npm-project-2")
	var firstCheck string
	var firstCheckErr error
	provider := orchestratortest.RoleBackend(developerRunsItsFirstCheck(&firstCheck, &firstCheckErr), approveVerdict)
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, npmNoCompileCache+` npm ci --cache "$YOYODYNE_INSTALL_CACHE" `+npmOffline)
	// The step's own limit is five minutes, which is the operator's figure for a
	// real install; an offline install of one carried package takes well under a
	// second, so this one is held to a minute.
	pipeline.Config.Install[0].TimeLimit = config.Duration(time.Minute)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	state, loadErr := store.Load(outcome.RunID)
	if loadErr != nil {
		t.Fatalf("Load() error = %v", loadErr)
	}
	if len(state.Install) != 1 || state.Install[0].Result != runstate.InstallPassed {
		t.Fatalf("install records = %#v, want npm ci to have passed", state.Install)
	}
	if firstCheckErr != nil || !strings.Contains(firstCheck, "greeting is installed") {
		t.Fatalf("the developer's first check = %q, %v; want it to find node_modules/greeting", firstCheck, firstCheckErr)
	}
	if outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("Run() outcome = %#v", outcome)
	}
}

// A step that fails on the dependency files the run started from, which no run
// on this machine has ever installed, is the step's or the machine's to fix: the
// run is held for the development manager before any developer turn, with what
// the step printed on the record and the item's blocker, the worktree kept, no
// try again, and no repair attempt spent.
func TestAnInstallStepThatNeverWorkedHereHoldsTheRunBeforeTheDeveloperStarts(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, nil)
	tracker := npmProjectItem("npm-project-3")
	provider := orchestratortest.RoleBackend(func(backend.RunRequest) error { return nil }, approveVerdict)
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, "echo 'npm error code ENOTFOUND: registry.npmjs.org could not be reached' >&2; exit 1")
	pipeline.Sleep = func(context.Context, time.Duration) error {
		t.Error("the harness waited to try again a step that has never installed here")
		return nil
	}

	outcome, _ := pipeline.Run(context.Background(), tracker.Item.ID)
	if got := len(provider.RequestsForRole(domain.RoleDeveloper)); got != 0 {
		t.Fatalf("developer invocations = %d, want none after the install step failed", got)
	}
	if outcome.Status == runstate.StatusSucceeded || outcome.WorkItemClosed {
		t.Fatalf("Run() outcome = %#v, want the run stopped", outcome)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Install) != 1 || state.Install[0].Result != runstate.InstallFailed || state.Install[0].ExitCode != 1 {
		t.Fatalf("install records = %#v, want the one failure and no try again", state.Install)
	}
	if !strings.Contains(state.Install[0].Output, "ENOTFOUND") {
		t.Fatalf("install output = %q, want what the step printed", state.Install[0].Output)
	}
	assertInstallHeld(t, state, tracker, runstate.CauseInstallNeverWorked, "never installed on this machine")
	if !strings.Contains(tracker.BlockReason, "before any developer turn") {
		t.Fatalf("blocker = %q, want it to say the run was held before any developer turn", tracker.BlockReason)
	}
}

// assertInstallHeld holds a run's record and its item to an install step's
// hold for the development manager: blocked naming the step and the case, the
// cause recorded as outside the work, the worktree kept, and no repair attempt
// or wait left on the record.
func assertInstallHeld(t *testing.T, state runstate.State, tracker *orchestratortest.Tracker, cause runstate.EnvironmentalCause, says string) {
	t.Helper()
	if state.StopClass != cause.StopClass() || state.Environmental == nil || state.Environmental.Cause != cause {
		t.Fatalf("stop class %q, environmental %#v; want %q", state.StopClass, state.Environmental, cause)
	}
	if state.RepairAttempts != 0 {
		t.Fatalf("repair attempts = %d, want none spent", state.RepairAttempts)
	}
	if state.InstallWait != nil {
		t.Fatalf("install wait = %#v, want none left on a held run", state.InstallWait)
	}
	if !strings.Contains(state.Failure, `"npm packages"`) || !strings.Contains(state.Failure, says) || !strings.Contains(state.Failure, "held for the development manager") {
		t.Fatalf("failure = %q, want it to name the step and say %q", state.Failure, says)
	}
	if !tracker.Blocked || !strings.Contains(tracker.BlockReason, "npm packages") || !strings.Contains(tracker.BlockReason, "ENOTFOUND") || !strings.Contains(tracker.BlockReason, "no repair attempt was spent") {
		t.Fatalf("blocked = %v, blocker = %q; want the item blocked naming the step and what it printed", tracker.Blocked, tracker.BlockReason)
	}
	if _, err := os.Stat(state.WorktreePath); err != nil {
		t.Fatalf("worktree %s: %v, want it kept", state.WorktreePath, err)
	}
}

// installedBeforeOnThisMachine records that the fixture's npm step installed
// the dependency files repository carries, as an earlier run on this machine
// would have left it.
func installedBeforeOnThisMachine(t *testing.T, pipeline Pipeline, repository string) {
	t.Helper()
	digest, err := installDigest(repository, []string{"package.json", "package-lock.json"})
	if err != nil {
		t.Fatal(err)
	}
	if err := pipeline.recordInstalled("npm packages", digest); err != nil {
		t.Fatalf("recordInstalled() error = %v", err)
	}
}

// A step that fails on dependency files that installed on this machine before
// is the network's or the registry's: the harness waits five minutes and tries
// again, saying on the status line which step and when, and a try that passes
// lets the developer start as if nothing had happened, with no repair spent.
func TestAnInstallStepThatInstalledBeforeIsTriedAgainAfterFiveMinutes(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, nil)
	tracker := npmProjectItem("npm-project-5")
	var firstCheck string
	var firstCheckErr error
	provider := orchestratortest.RoleBackend(developerRunsItsFirstCheck(&firstCheck, &firstCheckErr), approveVerdict)
	// The registry answers from the second try on.
	marker := filepath.Join(t.TempDir(), "tried")
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, "if [ ! -f '"+marker+"' ]; then touch '"+marker+"'; echo 'npm error code ETIMEDOUT' >&2; exit 1; fi; sh scripts/npm-ci.sh")
	installedBeforeOnThisMachine(t, pipeline, repository)
	clock := &movableClock{at: time.Now()}
	pipeline.Clock = clock
	var slept time.Duration
	var waiting []runstate.InstallWait
	var line string
	pipeline.Sleep = func(_ context.Context, duration time.Duration) error {
		if slept == 0 {
			running, err := store.Incomplete()
			if err != nil || len(running) != 1 || running[0].InstallWait == nil {
				t.Errorf("runs in flight while waiting = %#v, %v; want the one run with its wait recorded", running, err)
			} else {
				waiting = append(waiting, *running[0].InstallWait)
				line = readmodel.ReadStanding(context.Background(), readmodel.Sources{Runs: store, Now: clock.Now}).Running[0].Install
			}
		}
		slept += duration
		clock.advance(duration)
		return nil
	}

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("Run() outcome = %#v, want the run to carry on once the step installed", outcome)
	}
	if slept != runstate.InstallRetryInterval {
		t.Fatalf("waited %s before trying again, want %s", slept, runstate.InstallRetryInterval)
	}
	if len(waiting) != 1 || waiting[0].Name != "npm packages" || waiting[0].Retry != 1 {
		t.Fatalf("waits recorded = %#v, want the first try again of the npm step", waiting)
	}
	next := waiting[0].NextAt.Local().Format("15:04 MST")
	if !strings.Contains(line, `"npm packages"`) || !strings.Contains(line, "trying again at "+next) || !strings.Contains(line, "network or the package registry") {
		t.Fatalf("status line while waiting = %q, want it to name the step, the cause, and %s", line, next)
	}
	if firstCheckErr != nil || !strings.Contains(firstCheck, "greeting is installed") {
		t.Fatalf("the developer's first check = %q, %v; want it to find node_modules/greeting", firstCheck, firstCheckErr)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Install) != 2 || state.Install[0].Result != runstate.InstallFailed || state.Install[1].Result != runstate.InstallPassed {
		t.Fatalf("install records = %#v, want a failure and then a pass", state.Install)
	}
	if state.InstallWait != nil || state.RepairAttempts != 0 {
		t.Fatalf("install wait %#v, repair attempts %d; want the wait cleared and no repair spent", state.InstallWait, state.RepairAttempts)
	}
}

// Once every try again has failed too, the run is held for the development
// manager with its work kept, never ended on the first failure, and no repair
// attempt spent.
func TestAnInstallStepThatKeepsFailingOnFilesThatInstalledBeforeIsHeldAfterThreeTries(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, nil)
	tracker := npmProjectItem("npm-project-6")
	provider := orchestratortest.RoleBackend(func(backend.RunRequest) error { return nil }, approveVerdict)
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, "echo 'npm error code ENOTFOUND: registry.npmjs.org could not be reached' >&2; exit 1")
	installedBeforeOnThisMachine(t, pipeline, repository)
	clock := &movableClock{at: time.Now()}
	pipeline.Clock = clock
	var slept time.Duration
	pipeline.Sleep = func(_ context.Context, duration time.Duration) error {
		slept += duration
		clock.advance(duration)
		return nil
	}

	outcome, _ := pipeline.Run(context.Background(), tracker.Item.ID)
	if got := len(provider.RequestsForRole(domain.RoleDeveloper)); got != 0 {
		t.Fatalf("developer invocations = %d, want none while the step cannot install", got)
	}
	if want := runstate.InstallRetries * runstate.InstallRetryInterval; slept != want {
		t.Fatalf("waited %s in all, want %s: %d tries again, %s apart", slept, want, runstate.InstallRetries, runstate.InstallRetryInterval)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Install) != runstate.InstallRetries+1 {
		t.Fatalf("install records = %d, want the first try and %d more", len(state.Install), runstate.InstallRetries)
	}
	assertInstallHeld(t, state, tracker, runstate.CauseInstallUnavailable, "installed on this machine before")
	if !strings.Contains(tracker.BlockReason, "tried the step 4 times, 5m0s apart") {
		t.Fatalf("blocker = %q, want it to say how many times the step was tried", tracker.BlockReason)
	}
}

// What has installed on this machine is kept per step and per input digest,
// once each, among the product's records under the state directory, and a
// state directory with no record yet is a machine nothing has installed on.
func TestWhatHasInstalledOnThisMachineIsKeptPerStepAndDigest(t *testing.T) {
	t.Parallel()

	pipeline := Pipeline{StateRoot: t.TempDir()}
	pipeline.Config.Product.ID = "npm-project"
	digest := "sha256:" + strings.Repeat("a", 64)
	if known, err := pipeline.installedBefore("npm packages", digest); err != nil || known {
		t.Fatalf("installedBefore() on a fresh machine = %v, %v; want false", known, err)
	}
	for range 2 {
		if err := pipeline.recordInstalled("npm packages", digest); err != nil {
			t.Fatalf("recordInstalled() error = %v", err)
		}
	}
	if known, err := pipeline.installedBefore("npm packages", digest); err != nil || !known {
		t.Fatalf("installedBefore() after a pass = %v, %v; want true", known, err)
	}
	for _, other := range [][2]string{{"pip packages", digest}, {"npm packages", "sha256:" + strings.Repeat("b", 64)}} {
		if known, _ := pipeline.installedBefore(other[0], other[1]); known {
			t.Fatalf("installedBefore(%q, %s) = true, want only the pair that passed", other[0], other[1])
		}
	}
	root, err := filepath.EvalSymlinks(pipeline.StateRoot)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(home.InstalledFileWithin(root, "npm-project"))))
	if err != nil || strings.Count(string(content), "\n") != 1 {
		t.Fatalf("installed record = %q, %v; want the one pair once", content, err)
	}
}

// Which case a failure is, decided from the recorded digests: inputs the run
// changed are the change's, unchanged inputs that installed here before are
// outside the work, and unchanged inputs that never installed here are the
// step's or the machine's.
func TestAnInstallFailureIsSortedByWhoseItIs(t *testing.T) {
	t.Parallel()

	started, changed := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	worktree := "/worktrees/run"
	first := runstate.InstallRun{Name: "npm packages", Directory: worktree, InputDigest: started, Result: runstate.InstallPassed}
	afterTheChange := runstate.InstallRun{Name: "npm packages", Directory: worktree, InputDigest: changed, Result: runstate.InstallFailed}
	history := []runstate.InstallRun{first, afterTheChange}
	if got := startingInstallDigest(afterTheChange, history); got != started {
		t.Fatalf("starting digest = %s, want the first run's in that checkout %s", got, started)
	}
	if got := runstate.SortInstallFailure(afterTheChange, startingInstallDigest(afterTheChange, history), true); got != runstate.InstallCauseChange {
		t.Fatalf("a failure on inputs the run changed sorted as %q, want the change's", got)
	}

	again := runstate.InstallRun{Name: "npm packages", Directory: worktree, InputDigest: started, Result: runstate.InstallFailed}
	if got := runstate.SortInstallFailure(again, startingInstallDigest(again, history), true); got != runstate.InstallCauseOutside {
		t.Fatalf("a failure on unchanged inputs that installed before sorted as %q, want outside the work", got)
	}

	fresh := runstate.InstallRun{Name: "npm packages", Directory: "/worktrees/other", InputDigest: changed, Result: runstate.InstallFailed}
	if got := runstate.SortInstallFailure(fresh, startingInstallDigest(fresh, nil), false); got != runstate.InstallCauseNeverInstalled {
		t.Fatalf("a failure on unchanged inputs that never installed here sorted as %q, want never installed", got)
	}
}

// A project that declares no step is told nothing about one.
func TestNoInstallStepAddsNothingToTheDevelopersPrompt(t *testing.T) {
	t.Parallel()

	if got := withInstallSection("the prompt\n", nil); got != "the prompt\n" {
		t.Fatalf("withInstallSection(no steps) = %q, want the prompt unchanged", got)
	}
}

// The digest follows the inputs' content and nothing else, and an input a
// change removed is digested as missing rather than refused.
func TestTheInstallDigestFollowsTheInputsContent(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", "{}")
	write("package-lock.json", "{}")
	inputs := []string{"package.json", "package-lock.json"}
	first, err := installDigest(directory, inputs)
	if err != nil {
		t.Fatal(err)
	}
	write("unrelated.txt", "x")
	if again, _ := installDigest(directory, inputs); again != first {
		t.Fatalf("digest changed with a file that is not an input: %s then %s", first, again)
	}
	write("package-lock.json", `{"lockfileVersion":3}`)
	changed, err := installDigest(directory, inputs)
	if err != nil || changed == first {
		t.Fatalf("digest = %s, %v after the lock file changed, want a new one", changed, err)
	}
	if err := os.Remove(filepath.Join(directory, "package-lock.json")); err != nil {
		t.Fatal(err)
	}
	if missing, err := installDigest(directory, inputs); err != nil || missing == changed || missing == first {
		t.Fatalf("digest without the lock file = %s, %v, want a third digest", missing, err)
	}
}

// What a record keeps of a step's output is its last 200 lines, and of those
// the last 16 KiB.
func TestAnInstallRecordKeepsTheEndOfTheOutput(t *testing.T) {
	t.Parallel()

	var lines []string
	for index := range 500 {
		lines = append(lines, "line "+strings.Repeat("x", index%3)+string(rune('a'+index%26)))
	}
	tail := runstate.InstallOutputTail(lines)
	if got := strings.Count(tail, "\n") + 1; got != runstate.InstallOutputLines {
		t.Fatalf("kept %d lines, want %d", got, runstate.InstallOutputLines)
	}
	if !strings.HasSuffix(tail, lines[len(lines)-1]) {
		t.Fatalf("tail does not end on the last line")
	}
	long := []string{strings.Repeat("é", 20000)}
	if got := runstate.InstallOutputTail(long); len(got) > runstate.MaxInstallOutputBytes || !strings.HasPrefix(got, "é") {
		t.Fatalf("tail of a long line = %d bytes starting %q, want at most %d starting on a whole character", len(got), got[:2], runstate.MaxInstallOutputBytes)
	}
}

// lockedNpmProject is the npm fixture whose install copies the lock file into
// what it installs, and whose check fails unless what is installed was
// installed from the lock file as it stands: a check that tells a fresh install
// from a stale one.
var lockedNpmProject = map[string]string{
	"scripts/npm-ci.sh":        "#!/bin/sh\nset -eu\n: \"${YOYODYNE_INSTALL_CACHE:?the install cache was not named}\"\nmkdir -p node_modules/greeting\ncp vendor/greeting/package.json vendor/greeting/index.js node_modules/greeting/\ncp package-lock.json node_modules/.installed-lock\necho 'added 1 package in 1s'\n",
	"scripts/test-packages.sh": "#!/bin/sh\nset -eu\nif ! cmp -s package-lock.json node_modules/.installed-lock; then\n  echo 'node_modules was not installed from package-lock.json as it stands' >&2\n  exit 1\nfi\necho 'greeting is installed'\n",
}

// changedLock is the lock file a developer's change writes.
const changedLock = `{"name":"npm-project","lockfileVersion":3,"requires":true,"packages":{"":{"dependencies":{"greeting":"file:vendor/greeting"}}}}` + "\n"

// installedFromLock reports whether what is installed in worktree was installed
// from its lock file as it stands.
func installedFromLock(t *testing.T, worktree string) bool {
	t.Helper()
	lock, err := os.ReadFile(filepath.Join(worktree, "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(filepath.Join(worktree, "node_modules", ".installed-lock"))
	return err == nil && string(installed) == string(lock)
}

// A run whose change rewrites the lock file has the step run again in its
// worktree before the checks that judge the change, so they judge it with what
// it asks for installed. The repair round the reviewer asks for after it finds
// the step in place and the inputs unchanged, so neither it nor the checks
// after it install anything again.
func TestARunThatChangesTheLockFileIsInstalledAgainBeforeItsChecks(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, lockedNpmProject)
	tracker := npmProjectItem("npm-project-4")
	attempts := 0
	var freshAtRepair bool
	var installsAtRepair int
	var store *runstate.Store
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		if attempts == 2 {
			freshAtRepair = installedFromLock(t, request.WorkingDirectory)
			if state, err := store.Load(pipelineRunID); err == nil {
				installsAtRepair = len(state.Install)
			}
			return os.WriteFile(filepath.Join(request.WorkingDirectory, "src", "farewell.ts"), []byte(nonGoSource("  ")), 0o600)
		}
		if err := os.WriteFile(filepath.Join(request.WorkingDirectory, "package-lock.json"), []byte(changedLock), 0o644); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "src", "farewell.ts"), []byte(nonGoSource("  ")), 0o600)
	}, repairVerdict, approveVerdict)
	pipeline, runs := npmProjectPipeline(t, repository, tracker, provider, "sh scripts/npm-ci.sh")
	store = runs

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Status != runstate.StatusSucceeded || attempts != 2 {
		t.Fatalf("Run() outcome = %#v after %d developer attempts, want a success after one repair", outcome, attempts)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Install) != 2 {
		t.Fatalf("install records = %#v, want one before the developer started and one before the checks that judged the new lock file", state.Install)
	}
	first, second := state.Install[0], state.Install[1]
	if first.InputDigest == second.InputDigest || second.Result != runstate.InstallPassed || second.Directory != state.WorktreePath {
		t.Fatalf("install records = %#v, want the second in the worktree, passed, on the changed lock file's digest", state.Install)
	}
	if !freshAtRepair || installsAtRepair != 2 {
		t.Fatalf("at the repair round, installed from the lock file = %v with %d install records; want the install the checks were given, and none added", freshAtRepair, installsAtRepair)
	}
}

// A repair round the checks never reached — the gate in front of them refused
// the change — has the step run again before the developer's next turn, so the
// developer's own checks in that turn find what the changed lock file asks for.
// The checks after it find it in place and install nothing more.
func TestARepairRoundAfterTheLockFileChangedStartsWithAFreshInstall(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, lockedNpmProject)
	tracker := npmProjectItem("npm-project-5")
	attempts := 0
	var freshAtRepair bool
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		if attempts == 2 {
			freshAtRepair = installedFromLock(t, request.WorkingDirectory)
			if err := os.RemoveAll(filepath.Join(request.WorkingDirectory, "docs", "product")); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(request.WorkingDirectory, "src", "farewell.ts"), []byte(nonGoSource("  ")), 0o600)
		}
		if err := os.WriteFile(filepath.Join(request.WorkingDirectory, "package-lock.json"), []byte(changedLock), 0o644); err != nil {
			return err
		}
		return writeUpstream(t, request.WorkingDirectory, "docs/product/brief.md", "a brief the run preferred\n")
	}, approveVerdict)
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, "sh scripts/npm-ci.sh")

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Status != runstate.StatusSucceeded || attempts != 2 {
		t.Fatalf("Run() outcome = %#v after %d developer attempts, want a success after the refused paths were repaired", outcome, attempts)
	}
	if !freshAtRepair {
		t.Fatal("the repair round began with packages installed from the lock file the change replaced")
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Install) != 2 || state.Install[0].InputDigest == state.Install[1].InputDigest {
		t.Fatalf("install records = %#v, want one before the developer started and one before the repair round, and none before the checks", state.Install)
	}
}

// A step is due in a checkout where no successful run of it is recorded there,
// where the inputs' digest differs from the one that run recorded, or where an
// output is missing, and nowhere else.
func TestAnInstallStepIsDueOnlyWhereItsInputsChangedOrAnOutputIsMissing(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	step := config.InstallStep{Name: "npm packages", Inputs: []string{"package-lock.json"}, Outputs: []string{"node_modules"}}
	passed := runstate.InstallRun{Name: step.Name, Directory: directory, InputDigest: "sha256:a", Result: runstate.InstallPassed}
	failed := passed
	failed.InputDigest, failed.Result = "sha256:b", runstate.InstallFailed
	elsewhere := passed
	elsewhere.Directory = filepath.Join(directory, "other")

	for _, test := range []struct {
		name    string
		records []runstate.InstallRun
		digest  string
		want    bool
	}{
		{name: "nothing recorded", digest: "sha256:a", want: true},
		{name: "recorded in another checkout only", records: []runstate.InstallRun{elsewhere}, digest: "sha256:a", want: true},
		{name: "inputs unchanged and outputs present", records: []runstate.InstallRun{passed}, digest: "sha256:a", want: false},
		{name: "inputs changed", records: []runstate.InstallRun{passed}, digest: "sha256:c", want: true},
		{name: "a later failure is not a success", records: []runstate.InstallRun{passed, failed}, digest: "sha256:b", want: true},
		{name: "a later failure leaves the last success standing", records: []runstate.InstallRun{passed, failed}, digest: "sha256:a", want: false},
	} {
		got, err := installDue(test.records, step, directory, test.digest)
		if err != nil || got != test.want {
			t.Errorf("%s: installDue() = %v, %v; want %v", test.name, got, err, test.want)
		}
	}
	if err := os.Remove(filepath.Join(directory, "node_modules")); err != nil {
		t.Fatal(err)
	}
	if got, err := installDue([]runstate.InstallRun{passed}, step, directory, "sha256:a"); err != nil || !got {
		t.Errorf("installDue() with the output missing = %v, %v; want it due", got, err)
	}
}

// A change to a step's input is a change to every check after the step: the
// gate is told the whole module, and every path check runs whatever its list
// covers. A change that touches no input chooses its checks as before.
func TestAChangeToAnInstallInputIsAChangeToEveryCheck(t *testing.T) {
	t.Parallel()

	steps := []config.InstallStep{{Name: "npm packages", Inputs: []string{"package.json", "./package-lock.json"}, Outputs: []string{"node_modules"}}}
	if reason := installInputChanged(steps, []string{"src/farewell.ts"}); reason != "" {
		t.Fatalf("installInputChanged(no input) = %q, want nothing", reason)
	}
	reason := installInputChanged(steps, []string{"src/farewell.ts", "package-lock.json"})
	if !strings.Contains(reason, "package-lock.json") || !strings.Contains(reason, `"npm packages"`) {
		t.Fatalf("installInputChanged(the lock file) = %q, want it to name the input and the step", reason)
	}
	configured := []config.PathCheck{
		{Command: "sh scripts/check-readme.sh", Paths: "scripts/readme.paths"},
		{Command: "sh scripts/check-docs.sh", Paths: "scripts/docs.paths"},
	}
	already := []addedCheck{{command: "sh scripts/check-readme.sh", paths: "scripts/readme.paths", reason: "the change touches README.md"}}
	added := withEveryPathCheck(configured, already, reason)
	if len(added) != 2 || added[0].reason != "the change touches README.md" || added[1].command != "sh scripts/check-docs.sh" || added[1].reason != reason {
		t.Fatalf("withEveryPathCheck() = %#v, want the check already added kept and the other added for the install input", added)
	}
}

// An install step the run's own change broke is the change's to repair: before
// the checks it is handed back to the developer as a failed check, with what the
// step printed, and spends one repair round. The developer's next turn is not
// stopped by it, and once the change mends the lock file the checks pass.
func TestAnInstallTheChangeBrokeIsHandedBackAsAFailedCheck(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, map[string]string{
		"scripts/npm-ci.sh": "#!/bin/sh\nset -eu\nif grep -q broken package-lock.json; then\n  echo 'npm error code EJSONPARSE: package-lock.json could not be read' >&2\n  exit 1\nfi\nmkdir -p node_modules/greeting\ncp vendor/greeting/package.json vendor/greeting/index.js node_modules/greeting/\necho 'added 1 package in 1s'\n",
	})
	tracker := npmProjectItem("npm-project-6")
	attempts := 0
	var repairPrompt string
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		lock := `{"name":"npm-project","broken":true}` + "\n"
		if attempts == 2 {
			repairPrompt = request.Prompt
			lock = changedLock
		}
		if err := os.WriteFile(filepath.Join(request.WorkingDirectory, "package-lock.json"), []byte(lock), 0o644); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "src", "farewell.ts"), []byte(nonGoSource("  ")), 0o600)
	}, approveVerdict)
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, "sh scripts/npm-ci.sh")

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Status != runstate.StatusSucceeded || attempts != 2 || outcome.RepairAttempts != 1 {
		t.Fatalf("Run() outcome = %#v after %d developer attempts, want a success after one repair round", outcome, attempts)
	}
	for _, want := range []string{"npm packages", "EJSONPARSE"} {
		if !strings.Contains(repairPrompt, want) {
			t.Fatalf("the repair prompt does not say %q:\n%s", want, repairPrompt)
		}
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if state.Environmental != nil || state.InstallWait != nil {
		t.Fatalf("run state = %#v, want nothing held for the development manager", state)
	}
	results := []runstate.InstallResult{}
	for _, record := range state.Install {
		results = append(results, record.Result)
	}
	if len(results) < 3 || results[0] != runstate.InstallPassed || results[1] != runstate.InstallFailed || results[len(results)-1] != runstate.InstallPassed {
		t.Fatalf("install results = %v, want a pass before the developer, the change's failure before the checks, and a pass once it was mended", results)
	}
}

// A step due again before the checks on dependency files the run did not
// change — here the developer removed what the step installed — that fails
// there is the network's or the registry's, as it is before the developer
// starts: it is tried again five minutes later rather than handed back to the
// developer, and a try that passes lets the checks go ahead with no repair
// round spent.
func TestAnInstallStepBeforeTheChecksOnUnchangedFilesIsTriedAgainNotHandedBack(t *testing.T) {
	t.Parallel()

	repository := npmProjectRepository(t, nil)
	tracker := npmProjectItem("npm-project-7")
	attempts := 0
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		if err := os.RemoveAll(filepath.Join(request.WorkingDirectory, "node_modules")); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "src", "farewell.ts"), []byte(nonGoSource("  ")), 0o600)
	}, approveVerdict)
	// The registry fails the second time the step runs, which is the first try
	// before the checks, and answers again from the third.
	count := filepath.Join(t.TempDir(), "runs")
	pipeline, store := npmProjectPipeline(t, repository, tracker, provider, "echo x >> '"+count+"'; if [ \"$(wc -l < '"+count+"' | tr -d ' ')\" = 2 ]; then echo 'npm error code ETIMEDOUT' >&2; exit 1; fi; sh scripts/npm-ci.sh")
	clock := &movableClock{at: time.Now()}
	pipeline.Clock = clock
	var slept time.Duration
	pipeline.Sleep = func(_ context.Context, duration time.Duration) error {
		slept += duration
		clock.advance(duration)
		return nil
	}

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Status != runstate.StatusSucceeded || attempts != 1 || outcome.RepairAttempts != 0 {
		t.Fatalf("Run() outcome = %#v after %d developer attempts, want a success with no repair round", outcome, attempts)
	}
	if slept != runstate.InstallRetryInterval {
		t.Fatalf("waited %s before trying again, want %s", slept, runstate.InstallRetryInterval)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	results := []runstate.InstallResult{}
	for _, record := range state.Install {
		results = append(results, record.Result)
	}
	if len(results) != 3 || results[0] != runstate.InstallPassed || results[1] != runstate.InstallFailed || results[2] != runstate.InstallPassed {
		t.Fatalf("install results = %v, want a pass before the developer, a failure before the checks, and a pass on the try again", results)
	}
	if state.InstallWait != nil || state.Environmental != nil {
		t.Fatalf("install wait %#v, environmental %#v; want neither left on a run that went on", state.InstallWait, state.Environmental)
	}
}
