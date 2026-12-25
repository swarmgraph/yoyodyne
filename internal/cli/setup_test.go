package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doctor"
	"github.com/mason-bryant/yoyodyne/internal/dolttool"
	"github.com/mason-bryant/yoyodyne/internal/dolttool/dolttooltest"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// The whole of what setup promises a newcomer: from a directory with nothing in
// it but their own code to an installation `yoyo doctor` calls healthy, having
// answered questions rather than read documents.
func TestSetupWalksABlankProjectToAnInstallationThatCanRunWork(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.trackerReady = false
	world.trackerRemote = ""
	// The tracker, the configuration, and where the tracker syncs: all three
	// proposed yes.
	world.answers = "\n\n\n"

	report := world.walk()

	if step := world.step(report, stepTracker); step.Status != setupDone {
		t.Fatalf("tracker step = %s (%s), want it initialized", step.Status, step.Summary)
	}
	if step := world.step(report, stepConfiguration); step.Status != setupDone {
		t.Fatalf("configuration step = %s (%s), want it written", step.Status, step.Summary)
	}
	if step := world.step(report, stepTrackerRemote); step.Status != setupDone {
		t.Fatalf("tracker-remote step = %s (%s), want it pointed at the project's Git remote", step.Status, step.Summary)
	}
	if world.trackerRemote != "file:///origin.git" {
		t.Errorf("the tracker syncs through %q, want this project's own Git remote", world.trackerRemote)
	}
	if !world.runner.ran("bd init") {
		t.Fatal("setup never initialized the tracker")
	}
	if _, err := config.LoadResolved(filepath.Join(world.project, config.DirectoryName, config.FileName)); err != nil {
		t.Fatalf("the configuration setup wrote does not load: %v", err)
	}
	// The end of the walk is a diagnosis rather than setup's own opinion of
	// itself, and on a project whose checks it read from a Makefile that
	// diagnosis has nothing left to complain about.
	if !report.Diagnosis.Healthy() {
		t.Fatalf("doctor did not pass at the end of setup:%s", renderSetupReport(report))
	}
	if report.Product != "calc" {
		t.Errorf("product = %q, want the project directory name", report.Product)
	}
}

// Running it again is the same command, and the second time it does nothing.
// This is the resumability bar too: setup keeps no record of its own, so a walk
// interrupted anywhere is resumed by running it again, and every step that was
// already true is reported as already true rather than repeated.
func TestSetupRunAgainReportsWhatIsAlreadyTrueAndChangesNothing(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.trackerReady = false
	world.answers = "\n\n"
	world.walk()

	path := filepath.Join(world.project, config.DirectoryName, config.FileName)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	// The second walk is given no answers at all: if it asks anything, it is
	// asking about something it should have found already done.
	world.answers = ""
	world.runner.commands = nil
	report := world.walk()

	for _, name := range []string{stepTracker, stepConfiguration, stepTrackerRemote} {
		if step := world.step(report, name); step.Status != setupAlready {
			t.Errorf("%s step = %s (%s), want it left alone", name, step.Status, step.Summary)
		}
	}
	if world.runner.ran("bd init") {
		t.Error("setup initialized the tracker a second time")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Error("setup rewrote a configuration that was already there")
	}
	if !report.Diagnosis.Healthy() {
		t.Fatalf("the second walk left the installation broken:%s", renderSetupReport(report))
	}
}

// The ordinary way a second machine arrives at a configured project:
// `.yoyodyne/config.yaml` is a committed file, so it is cloned rather than
// written, and nothing about that clone carries the tracker's own database or
// the remote it syncs through. A walk that only pointed the tracker somewhere
// while writing a configuration would never reach this case at all, which is
// what makes it a step of its own rather than something the write does on its
// way past.
func TestSetupPointsTheTrackerAtTheGitRemoteOnAProjectThatIsAlreadyConfigured(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.trackerReady = false
	world.answers = "\n\n"
	world.walk()

	// The clone: the configuration is there and committed, and this machine's
	// tracker has neither a database nor a remote.
	world.trackerReady = false
	world.trackerRemote = ""
	world.runner.commands = nil
	world.answers = "\n\n" // the tracker, and then where it syncs

	report := world.walk()

	if step := world.step(report, stepConfiguration); step.Status != setupAlready {
		t.Fatalf("configuration step = %s (%s), want the cloned one left alone", step.Status, step.Summary)
	}
	if step := world.step(report, stepTrackerRemote); step.Status != setupDone {
		t.Fatalf("tracker-remote step = %s (%s), want it converged on an already-configured project", step.Status, step.Summary)
	}
	if world.trackerRemote != "file:///origin.git" {
		t.Fatalf("the tracker syncs through %q, so this machine's backlog is its own", world.trackerRemote)
	}

	// And converged means converged: a third walk finds it done rather than
	// doing it again.
	world.answers = ""
	world.runner.commands = nil
	again := world.walk()
	if step := world.step(again, stepTrackerRemote); step.Status != setupAlready {
		t.Fatalf("tracker-remote step = %s (%s) on a third walk, want it left alone", step.Status, step.Summary)
	}
	if world.runner.ran("dolt remote add") {
		t.Error("setup configured a sync remote the tracker already held")
	}
}

// Asking what a machine needs is not consent to do it. This is the state that
// distinguishes a report from an act -- a configured project whose tracker
// answers and whose sync remote is not set, which is the one thing left that
// setup could carry out with no question answered -- so it is arranged
// deliberately rather than left to a blank directory where nothing is reachable
// anyway.
func TestSetupChangesNothingWhenItIsOnlyBeingAskedForAReport(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.trackerRemote = ""
	world.answers = "\nn\n" // configure the project, and decline the sync remote for now
	world.walk()
	if world.trackerRemote != "" {
		t.Fatalf("a declined sync remote was configured anyway: %q", world.trackerRemote)
	}

	// What `--json` without `--yes` leaves the walk as: nothing may be asked, so
	// nothing may be done.
	world.closed = true
	world.answers = ""
	world.runner.commands = nil
	report := world.walk()

	step := world.step(report, stepTrackerRemote)
	if step.Status != setupSkipped {
		t.Fatalf("tracker-remote step = %s (%s), want it left for a walk somebody answers", step.Status, step.Summary)
	}
	if step.Remedy == "" {
		t.Error("the step nobody was asked about says nothing about what would do it")
	}
	if world.runner.ran("dolt remote add") || world.trackerRemote != "" {
		t.Fatal("reading a report configured the tracker's sync remote")
	}
	// And the machine is otherwise exactly as it was: nothing here writes.
	for _, forbidden := range []string{"bd init", "add-generic-password"} {
		if world.runner.ran(forbidden) {
			t.Errorf("reading a report ran %q", forbidden)
		}
	}
}

// The questioner is where consent is decided, so the two states that decide it
// are pinned here rather than inferred from the walks above: --yes takes the
// answer setup proposes, and a walk nobody can answer declines everything --
// including the questions whose proposed answer is yes.
func TestQuestionerTakesDefaultsOnlyWhenItWasToldTo(t *testing.T) {
	t.Parallel()

	assuming := &questioner{out: io.Discard, defaults: true}
	if !assuming.confirm("proposed yes", true) || assuming.confirm("proposed no", false) {
		t.Error("--yes did not answer with what setup proposed")
	}

	unanswerable := &questioner{out: io.Discard, closed: true}
	if unanswerable.confirm("proposed yes", true) || unanswerable.confirm("proposed no", false) {
		t.Error("a question nobody could answer was taken as a yes")
	}
	if unanswerable.line("which channel?", "C1") != "" {
		t.Error("a line nobody typed was taken from the command line instead")
	}
}

// A configuration that does not load is somebody's work in progress. Setup will
// not regenerate it, because regenerating it is deleting their edits to fix a
// typo in them -- and the state matters more than it sounds, since it is exactly
// what an operator has in front of them when they reach for a setup command.
func TestSetupRefusesToOverwriteAConfigurationThatDoesNotLoad(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	directory := filepath.Join(world.project, config.DirectoryName)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	broken := "version: 1\nproduct:\n  id: calc\n  repository: .\nchecks: [oops\n"
	path := filepath.Join(directory, config.FileName)
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	world.answers = "y\ny\ny\ny\n" // every question answered yes; none of them may overwrite this
	report := world.walk()

	step := world.step(report, stepConfiguration)
	if step.Status != setupHandedOff {
		t.Fatalf("configuration step = %s (%s), want it handed back untouched", step.Status, step.Summary)
	}
	if step.Remedy == "" {
		t.Error("setup handed the configuration back without saying what to run")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(content) != broken {
		t.Fatalf("setup rewrote a configuration it could not read:\n%s", content)
	}
	// Doctor, at the end of the same walk, offers the same way out rather than
	// `yoyo init`, which would refuse this file or, forced, delete it.
	if finding := world.finding(report, "configuration"); finding.Remedy != step.Remedy {
		t.Errorf("doctor's remedy = %q, want setup's own %q", finding.Remedy, step.Remedy)
	}
}

// A configuration the repository's .gitignore keeps out of commits is said on
// the newcomer's path too, at the step that wrote it, and doctor's finding at
// the end of the walk carries the command that commits it.
func TestSetupSaysWhenTheConfigurationItWroteIsIgnored(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.ignoreRule = ".gitignore:1:.yoyodyne"
	world.answers = "y\ny\ny\ny\n"
	report := world.walk()

	step := world.step(report, stepConfiguration)
	if step.Status != setupDone {
		t.Fatalf("configuration step = %s (%s), want it written", step.Status, step.Summary)
	}
	for _, want := range []string{".gitignore:1:.yoyodyne", "unconfigured project"} {
		if !strings.Contains(step.Detail, want) {
			t.Errorf("configuration step detail = %q, want it to mention %q", step.Detail, want)
		}
	}
	finding := world.finding(report, "configuration-ignored")
	if finding.Status != doctor.StatusWarning || !strings.Contains(finding.Remedy, "add --force") {
		t.Errorf("configuration-ignored = %#v, want a warning carrying the commit command", finding)
	}
}

// The optional tier. Turning reporting on is three lines in a file the operator
// owns and has been editing, so it is edited rather than regenerated: everything
// they wrote, and every comment explaining what a value is for, survives it.
func TestSetupTurnsReportingOnByEditingTheConfigurationRatherThanRewritingIt(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.answers = "\n\n" // the tracker is ready, so these settle the configuration
	world.walk()

	path := filepath.Join(world.project, config.DirectoryName, config.FileName)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if err := os.WriteFile(path, append(before, []byte("\n# an operator's own note\n")...), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	// Reporting, the app already made, the channel, and then the two tokens.
	world.answers = "y\ny\nC0123456789\ny\n"
	report := world.walk()

	if step := world.step(report, stepSlack); step.Status != setupDone {
		t.Fatalf("slack step = %s (%s), want reporting turned on", step.Status, step.Summary)
	}
	resolved, err := config.LoadResolved(path)
	if err != nil {
		t.Fatalf("LoadResolved() error = %v", err)
	}
	if !resolved.Config.Slack.Enabled || resolved.Config.Slack.Channel != "C0123456789" {
		t.Fatalf("slack = %+v, want reporting into the channel that was named", resolved.Config.Slack)
	}
	edited, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	for _, kept := range []string{"# Yoyodyne project configuration.", "# an operator's own note"} {
		if !strings.Contains(string(edited), kept) {
			t.Errorf("editing the configuration lost %q:\n%s", kept, edited)
		}
	}
	if !report.Diagnosis.Healthy() {
		t.Fatalf("turning reporting on left the installation unable to run work:%s", renderSetupReport(report))
	}
}

// `yoyo init` writes the artifact-home indexes, so the installation that needs
// them written is the one that was configured before they existed -- which is
// every project already running. Setup is the repair half of what doctor reports.
func TestSetupWritesTheIndexesAProjectConfiguredEarlierNeverGot(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.answers = "\n\n"
	world.walk()

	// The state a project configured before this existed is actually in.
	designs := filepath.Join(world.project, "docs", "designs", "README.md")
	if err := os.RemoveAll(filepath.Join(world.project, "docs")); err != nil {
		t.Fatalf("RemoveAll() error = %v", err)
	}

	world.answers = "y\ny\nn\n" // write the indexes and the overview, and leave reporting off
	report := world.walk()

	step := world.step(report, stepArtifactReadmes)
	if step.Status != setupDone {
		t.Fatalf("artifact-readmes step = %s (%s), want the indexes written", step.Status, step.Summary)
	}
	content, err := os.ReadFile(designs)
	if err != nil {
		t.Fatalf("setup wrote no index for the designs home: %v", err)
	}
	for _, answer := range []string{"**Purpose.**", "**Owner.**", "**Editing by hand.**"} {
		if !strings.Contains(string(content), answer) {
			t.Errorf("the index setup wrote does not state %s:\n%s", answer, content)
		}
	}
	if !report.Diagnosis.Healthy() {
		t.Fatalf("the walk left the installation unable to run work:%s", renderSetupReport(report))
	}

	// And converged means converged: the next walk finds them and asks nothing.
	world.answers = "n\n"
	again := world.walk()
	if step := world.step(again, stepArtifactReadmes); step.Status != setupAlready {
		t.Fatalf("artifact-readmes step = %s (%s) on a second walk, want it left alone", step.Status, step.Summary)
	}
}

// An index somebody rewrote is their prose. Setup asks about replacing it
// separately from writing one that is not there, the question defaults to no,
// and a no leaves the file byte for byte -- setup does not overwrite what is
// already there, and an index somebody customized is exactly that rule's case.
func TestSetupDoesNotReplaceAnIndexSomebodyWroteWithoutBeingTold(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.answers = "\n\n"
	world.walk()

	decisions := filepath.Join(world.project, "docs", "decisions", "README.md")
	theirs := "# docs/decisions\n\nOurs, and it says nothing the template says.\n"
	if err := os.WriteFile(decisions, []byte(theirs), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	world.answers = "\nn\n" // take the proposed answer on the index, then decline reporting
	report := world.walk()

	step := world.step(report, stepArtifactReadmes)
	if step.Status != setupSkipped {
		t.Fatalf("artifact-readmes step = %s (%s), want the operator's own file left alone", step.Status, step.Summary)
	}
	if step.Remedy == "" {
		t.Error("the index that was left says nothing about what would finish it")
	}
	content, err := os.ReadFile(decisions)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(content) != theirs {
		t.Errorf("setup replaced an index somebody wrote:\n%s", content)
	}
}

// The tokens are namespaced by product, pasted at a terminal that does not show
// them, and written to owner-only files in the services folder. Every part is
// load-bearing: one person running several harnesses is the ordinary case, a
// token in an argument list or the walk's own output is a token in a
// scrollback, and a token in the login keychain is one any session can read.
func TestSetupStoresTheTokensAsOwnerOnlyFilesWithoutShowingOne(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.answers = "\ny\ny\nC0123456789\n\nxoxb-not-a-real-token\nxapp-not-a-real-token\n"
	report := world.walk()

	if step := world.step(report, stepSlackSecrets); step.Status != setupDone {
		t.Fatalf("slack-secrets step = %s (%s), want the pair stored", step.Status, step.Summary)
	}
	productID := domain.ProductID("calc")
	secrets, err := runstate.NewHarnessSecrets(world.stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{slack.BotSecret(productID): "xoxb-not-a-real-token", slack.AppSecret(productID): "xapp-not-a-real-token"} {
		value, err := secrets.Secret(context.Background(), name)
		if err != nil || value != want {
			t.Errorf("%s reads %q, %v; want the pasted token", name, value, err)
		}
		info, err := os.Stat(secrets.Path(name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v, %v; want a file readable by its owner alone", name, info, err)
		}
	}
	if world.runner.ran("add-generic-password") {
		t.Fatal("setup wrote to the login keychain")
	}
	if !world.runner.ran("stty -echo") || !world.runner.ran("stty echo") {
		t.Error("setup did not turn the terminal's echo off while the tokens were pasted and back on after")
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, invocation := range world.runner.commands {
		if strings.Contains(strings.Join(invocation, " "), "not-a-real-token") {
			t.Fatalf("a token was in an argument list: %v", invocation)
		}
	}
	if strings.Contains(string(encoded)+world.out.String(), "not-a-real-token") {
		t.Fatalf("a token was written out: %s", world.out.String())
	}
}

// A pair already stored belongs to whoever put it there. Overwriting one is how
// the second harness on a machine breaks the first, which is the whole reason
// the names carry the product.
func TestSetupLeavesAStoredTokenPairExactlyAsItIs(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	productID := domain.ProductID("calc")
	secrets, err := runstate.NewHarnessSecrets(world.stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{slack.BotSecret(productID), slack.AppSecret(productID)} {
		if err := secrets.Write(name, "theirs-"+name); err != nil {
			t.Fatal(err)
		}
	}

	world.answers = "\ny\ny\nC0123456789\n"
	report := world.walk()

	step := world.step(report, stepSlackSecrets)
	if step.Status != setupAlready {
		t.Fatalf("slack-secrets step = %s (%s), want the stored pair left alone", step.Status, step.Summary)
	}
	for _, name := range []string{slack.BotSecret(productID), slack.AppSecret(productID)} {
		if value, _ := secrets.Secret(context.Background(), name); value != "theirs-"+name {
			t.Fatalf("setup wrote over %s, which was already stored: %q", name, value)
		}
	}
}

// An empty file of the right name in the right place is what the documented way
// to make it leaves behind when the editor is closed without saving, and setup
// reporting it as a stored pair is a step reported as done over a sink that will
// not start. The walk and the diagnosis at the end of it are asserted together,
// because two surfaces disagreeing about one file is the defect rather than a
// detail of either.
func TestSetupDoesNotReportAnEmptySecretsFileAsSecretsStored(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	file := world.secretsFile("")
	world.slackChannel = "C0123456789"
	world.defaults = true

	report := world.walk()

	step := world.step(report, stepSlackSecrets)
	if step.Status != setupHandedOff {
		t.Fatalf("slack-secrets step = %s (%s), want the empty file left to somebody to fill in", step.Status, step.Summary)
	}
	// The names are what the sink says it wants when it dies, so a step that has
	// them is one somebody can act on.
	for _, want := range []string{slack.BotTokenVariable, slack.AppTokenVariable} {
		if !strings.Contains(step.Summary, want) {
			t.Errorf("slack-secrets summary = %q, want %q named", step.Summary, want)
		}
	}
	if !strings.Contains(step.Detail, file) {
		t.Errorf("slack-secrets detail = %q, want the file that is missing them named", step.Detail)
	}
	if step.Remedy == "" {
		t.Error("the step somebody still owes something on says nothing about what would do it")
	}
	finding := world.finding(report, "slack-secrets")
	if finding.Status != doctor.StatusWarning {
		t.Fatalf("doctor's slack-secrets = %s (%s), want it to agree with the step: %s", finding.Status, finding.Summary, renderSetupReport(report))
	}
}

// The other half: the file an operator finished is a stored pair, setup leaves it
// alone, and reading it to find that out puts nothing that was in it anywhere.
func TestSetupReportsAFilledSecretsFileAsAlreadyStored(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.secretsFile("export SLACK_BOT_TOKEN=xoxb-not-a-real-token\nexport SLACK_APP_TOKEN=xapp-not-a-real-token\n")
	world.slackChannel = "C0123456789"
	world.defaults = true

	report := world.walk()

	step := world.step(report, stepSlackSecrets)
	if step.Status != setupAlready {
		t.Fatalf("slack-secrets step = %s (%s), want the filled file read as a stored pair", step.Status, step.Summary)
	}
	if _, err := os.Stat(runstate.HarnessSecretFile(world.stateRoot, slack.BotSecret("calc"))); !os.IsNotExist(err) {
		t.Error("setup stored a pair the environment file already holds")
	}
	// The whole report rather than what a terminal shows of it, because `--json`
	// is what keeps this and a token in a detail nobody prints is still a token
	// in a file.
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	written := string(encoded) + world.out.String()
	for _, secret := range []string{"xoxb-not-a-real-token", "xapp-not-a-real-token"} {
		if strings.Contains(written, secret) {
			t.Fatalf("a stored token was written out: %s", written)
		}
	}
}

// A walk that answers itself is the other way this is used -- a second machine,
// a script, a colleague's checkout -- and naming the channel is how the optional
// tier is answered without being asked. Somebody is still at the terminal, which
// is why the tokens are still asked for here: what leaves them to a later walk
// is `--json`, below.
func TestSetupWalksTheOptionalTierWithoutAskingWhenTheChannelIsNamed(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.slackChannel = "C0123456789"
	world.defaults = true
	world.trackerReady = false
	// The tokens are the one thing nothing answers for the operator, so they
	// are pasted even here.
	world.answers = "xoxb-not-a-real-token\nxapp-not-a-real-token\n"

	report := world.walk()

	for _, name := range []string{stepTracker, stepConfiguration, stepSlack, stepSlackSecrets} {
		if step := world.step(report, name); step.Status != setupDone {
			t.Fatalf("%s step = %s (%s), want it carried out", name, step.Status, step.Summary)
		}
	}
	resolved, err := config.LoadResolved(filepath.Join(world.project, config.DirectoryName, config.FileName))
	if err != nil {
		t.Fatalf("LoadResolved() error = %v", err)
	}
	if resolved.Config.Slack.Channel != "C0123456789" {
		t.Fatalf("channel = %q, want the one named on the command line", resolved.Config.Slack.Channel)
	}
	if !report.Diagnosis.Healthy() {
		t.Fatalf("an unattended walk left the installation unable to run work:%s", renderSetupReport(report))
	}
}

// The one step that waits for a secret to be pasted, on a walk nobody is
// watching. `--json` is what puts a walk in this state, and skills/yoyo-setup/SKILL.md
// tells an agent that storing a Slack token is always left to a terminal the
// operator is at -- which is a promise that no token is asked for here, since
// waiting for one would hang an agent that had answered every other question
// with --yes.
func TestSetupLeavesTheTokensToAWalkSomebodyIsWatching(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.answers = "\n\n"
	world.walk()

	// The walk `--json --yes` is: every question answered with what setup
	// proposes, nothing written to anybody, and the channel named so the optional
	// tier is reached at all.
	world.slackChannel = "C0123456789"
	world.defaults = true
	world.unattended = true
	world.runner.commands = nil
	report := world.walk()

	if step := world.step(report, stepSlack); step.Status != setupDone {
		t.Fatalf("slack step = %s (%s), want the walk to have reached the tokens", step.Status, step.Summary)
	}
	step := world.step(report, stepSlackSecrets)
	if step.Status != setupHandedOff {
		t.Fatalf("slack-secrets step = %s (%s), want it left to a terminal somebody is at", step.Status, step.Summary)
	}
	if step.Remedy == "" {
		t.Error("the step nobody could be prompted for says nothing about what would do it")
	}
	if world.runner.ran("stty") {
		t.Fatal("setup prompted for a token on a terminal it was not writing to")
	}
	if _, err := os.Stat(runstate.HarnessSecretFile(world.stateRoot, slack.BotSecret("calc"))); !os.IsNotExist(err) {
		t.Fatal("setup stored a token on a walk nobody was at")
	}
}

// Every state setup can leave a step in without finishing it has to name what
// somebody would run. A step that says what is undone and not what to do about
// it is the failure this whole path exists to end, and it is the same promise
// doctor makes about a finding.
func TestEverySetupStepThatLeavesWorkCarriesACommand(t *testing.T) {
	t.Parallel()

	for name, arrange := range unfinishedSetups() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := newSetupWorld(t)
			arrange(world)
			report := world.walk()

			var unfinished int
			for _, step := range report.Steps {
				if step.Status == setupAlready || step.Status == setupDone {
					continue
				}
				unfinished++
				if strings.TrimSpace(step.Remedy) == "" {
					t.Fatalf("step %q is %s with nothing to run: %s", step.Step, step.Status, step.Summary)
				}
				if strings.HasSuffix(step.Remedy, ".") {
					t.Fatalf("step %q offers prose rather than a command: %q", step.Step, step.Remedy)
				}
			}
			if unfinished == 0 {
				t.Fatalf("%q finished every step, so this case is checking nothing:%s", name, renderSetupReport(report))
			}
		})
	}
}

// The states a walk stops short in. Two of them are the operator declining,
// which is not a failure and must not read as one; the rest are the machine.
func unfinishedSetups() map[string]func(*setupWorld) {
	return map[string]func(*setupWorld){
		"the tracker is not installed": func(w *setupWorld) {
			w.trackerReady = false
			w.missing["bd"] = true
			w.answers = "\n\n"
		},
		"bd refuses to initialize the project": func(w *setupWorld) {
			w.trackerReady = false
			w.runner.refuse("bd init")
			w.answers = "\n\n"
		},
		"the operator declines the tracker": func(w *setupWorld) {
			w.trackerReady = false
			w.answers = "n\nn\n"
		},
		"the operator declines the configuration": func(w *setupWorld) {
			w.answers = "n\n"
		},
		"the project has no Git remote for the tracker to sync through": func(w *setupWorld) {
			w.trackerRemote = ""
			w.gitRemote = ""
			w.answers = "\n"
		},
		"the operator declines the tracker's sync remote": func(w *setupWorld) {
			w.trackerRemote = ""
			w.answers = "\nn\n"
		},
		"bd will not say where the tracker syncs": func(w *setupWorld) {
			w.trackerRemote = ""
			w.runner.refuse("dolt remote list")
			w.answers = "\n"
		},
		"reporting is wanted and the Slack app does not exist yet": func(w *setupWorld) {
			w.answers = "\ny\nn\n"
		},
		"reporting is wanted and no channel is named": func(w *setupWorld) {
			w.answers = "\ny\ny\n\n"
		},
		"the tokens' folder is open to others, so their files are not written": func(w *setupWorld) {
			if err := os.MkdirAll(filepath.Join(w.stateRoot, "services"), 0o755); err != nil {
				w.t.Fatal(err)
			}
			os.Chmod(filepath.Join(w.stateRoot, "services"), 0o755)
			w.answers = "\ny\ny\nC0123456789\n\nxoxb-not-a-real-token\nxapp-not-a-real-token\n"
		},
		"the operator agrees to store the tokens and pastes nothing": func(w *setupWorld) {
			w.goos = "linux"
			w.answers = "\ny\ny\nC0123456789\n\n"
		},
		"nothing can be asked": func(w *setupWorld) {
			// A setup with no operator behind it -- a pipe, a CI job -- must
			// change nothing rather than take silence for consent.
			w.trackerReady = false
			w.answers = ""
		},
	}
}

// An unanswerable question is declined rather than assumed. Silence is not
// consent, and a setup that read it as consent would be a command that changes
// a machine nobody was sitting at.
func TestSetupChangesNothingWhenThereIsNobodyToAsk(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.trackerReady = false
	world.answers = ""

	report := world.walk()

	if world.runner.ran("bd init") {
		t.Error("setup initialized the tracker without being told to")
	}
	if _, err := os.Stat(filepath.Join(world.project, config.DirectoryName)); !os.IsNotExist(err) {
		t.Error("setup wrote a configuration without being told to")
	}
	if step := world.step(report, stepTracker); step.Status != setupSkipped {
		t.Fatalf("tracker step = %s (%s), want it skipped", step.Status, step.Summary)
	}
}

// A tracker store that is there and does not answer is handed back, and never
// initialized again, however willing the operator is.
func TestSetupNeverInitializesATrackerStoreThatIsThere(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.trackerReady = false
	world.answers = "\n\n\n"
	if err := os.MkdirAll(filepath.Join(world.project, ".beads", beads.EmbeddedDatabase, "calc"), 0o700); err != nil {
		t.Fatal(err)
	}

	report := world.walk()

	if world.runner.ran("bd init") {
		t.Fatal("setup ran bd init over a tracker store that is there")
	}
	step := world.step(report, stepTracker)
	if step.Status != setupHandedOff || strings.Contains(step.Remedy, "bd init") {
		t.Fatalf("tracker step = %s (%s, remedy %q), want it handed back without bd init", step.Status, step.Summary, step.Remedy)
	}
}

// The report a script reads carries the same account as the terminal does, and
// asking for it is not consent to change anything.
//
// This runs the command rather than a walk assembled in a test, because what it
// holds is a claim skills/yoyo-setup/SKILL.md makes about the command: that
// everything up to and including `yoyo setup --json` is read-only against the
// operator's repository. An agent following that document runs this first, with
// its session's own terminal on the other end of stdin, so a question asked here
// is not a wrong answer -- it is a command that never returns, in the hands of
// the one audience with nobody beside them to notice.
func TestSetupJSONAsksNothingAndChangesNothing(t *testing.T) {
	// The state root is redirected out of the real one because the diagnosis at
	// the end of the walk creates it, and this walk uses the tools this machine
	// actually has rather than a runner a test wrote.
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())

	// Both states a repository is in when somebody points this at it, because the
	// write each of them leaves setup to decline is a different step. The blank
	// one is where a newcomer's agent runs the command first, and the write it
	// declines there -- the project's own configuration -- is the largest one
	// setup makes.
	for name, tc := range map[string]struct {
		arrange func(*testing.T, string)
		// declined is the step this state gives setup something to write, which
		// has to be reported as left undone rather than never reached: the
		// filesystem shows the write did not happen, and this shows the report
		// an agent is the one reading said so.
		declined string
	}{
		"a repository with nothing configured in it yet": {
			arrange:  func(*testing.T, string) {},
			declined: stepConfiguration,
		},
		"a project configured before the artifact-home indexes existed": {
			arrange: func(t *testing.T, project string) {
				if _, err := initializeProject(initializeOptions{Directory: project, ProductID: "calc"}); err != nil {
					t.Fatalf("initializeProject() error = %v", err)
				}
				if err := os.RemoveAll(filepath.Join(project, "docs")); err != nil {
					t.Fatalf("RemoveAll() error = %v", err)
				}
			},
			declined: stepArtifactReadmes,
		},
	} {
		t.Run(name, func(t *testing.T) {
			project := filepath.Join(t.TempDir(), "calc")
			if err := os.MkdirAll(project, 0o755); err != nil {
				t.Fatalf("MkdirAll() error = %v", err)
			}
			tc.arrange(t, project)
			before := projectTree(t, project)

			stdin := &unreadInput{}
			var stdout, stderr bytes.Buffer
			code := runSetup(context.Background(), []string{"--directory", project, "--json"}, stdin, &stdout, &stderr, "test")

			if stdin.wasRead() {
				t.Fatal("setup --json read the operator's input, so an agent that ran it against a terminal would wait there forever")
			}
			if changed := describeTreeChange(before, projectTree(t, project)); changed != "" {
				t.Fatalf("setup --json changed the project it was only asked about:\n%s", changed)
			}
			if strings.Contains(stdout.String(), "[Y/n]") || strings.Contains(stdout.String(), "[y/N]") {
				t.Fatalf("a question reached the machine-readable report: %q", stdout.String())
			}

			// And the exit status is the other half of the same claim: 1 is the
			// diagnosis, so the report is on stdout to be read rather than a
			// failure to retry the command over.
			if code != 1 {
				t.Fatalf("code = %d, want 1 from the diagnosis of a project that cannot run work; stdout = %q", code, stdout.String())
			}
			var report setupReport
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("setup exited 1 without a report to act on: %v, stdout = %q", err, stdout.String())
			}
			if report.SchemaVersion != setupSchemaVersion || len(report.Steps) == 0 || len(report.Diagnosis.Findings) == 0 {
				t.Fatalf("the report on exit 1 is not one an agent could act on: %#v", report)
			}

			var declined setupStep
			for _, step := range report.Steps {
				if step.Step == tc.declined {
					declined = step
				}
			}
			if declined.Status != setupSkipped {
				t.Errorf("%s step = %s (%s), want the write it could not ask about left undone",
					tc.declined, declined.Status, declined.Summary)
			}
			if declined.Remedy == "" {
				t.Errorf("the %s step nobody was asked about says nothing about what would do it", tc.declined)
			}
		})
	}
}

// The other ways this command exits nonzero, kept apart from the diagnosis on
// purpose. An agent is told to read the report on exit 1, which is worth nothing
// if a command that never reached a diagnosis exits 1 too: it would go looking
// for a report on stdout that nothing wrote. These are every remaining nonzero
// return this command has that is not the diagnosis.
func TestSetupExitsTwoWhenItCouldNotDoWhatItWasAsked(t *testing.T) {
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())

	nowhere := filepath.Join(t.TempDir(), "nowhere")
	var stdout, stderr bytes.Buffer
	code := runSetup(context.Background(), []string{"--directory", nowhere, "--json"}, strings.NewReader(""), &stdout, &stderr, "test")

	if code != 2 {
		t.Fatalf("code = %d for a directory that is not there, want 2 rather than the status a diagnosis carries", code)
	}
	if strings.TrimSpace(stdout.String()) != "" {
		t.Fatalf("stdout = %q, want nothing an agent would read as a report", stdout.String())
	}
	if !strings.Contains(stderr.String(), nowhere) {
		t.Fatalf("stderr = %q, want it to name the directory that is not there", stderr.String())
	}

	// A flag it does not have, which the flag package refuses before the walk
	// begins.
	stdout.Reset()
	stderr.Reset()
	if code := runSetup(context.Background(), []string{"--repair", "--json"}, strings.NewReader(""), &stdout, &stderr, "test"); code != 2 {
		t.Fatalf("code = %d for a flag setup does not have, want 2", code)
	}
	if strings.TrimSpace(stdout.String()) != "" {
		t.Fatalf("stdout = %q, want nothing an agent would read as a report", stdout.String())
	}

	// And a report nothing could write, which is the one case where the walk did
	// happen and the exit status is all that is left to say so.
	stderr.Reset()
	code = runSetup(context.Background(), []string{"--directory", t.TempDir(), "--json"}, strings.NewReader(""), unwritable{}, &stderr, "test")
	if code != 2 {
		t.Fatalf("code = %d for a report that could not be written, want 2", code)
	}
	if strings.TrimSpace(stderr.String()) == "" {
		t.Error("setup gave up on the report without saying why on standard error")
	}
}

func TestSetupRefusesPositionalArguments(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if code := runSetup(context.Background(), []string{"everything"}, strings.NewReader(""), &stdout, &stderr, "test"); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "Usage: yoyo setup") {
		t.Fatalf("stderr = %q, want the usage", stderr.String())
	}
}

// unreadInput is the operator's terminal on a walk nobody is sitting at. It
// answers nothing and remembers being asked, because a read from it is the hang
// itself: a real terminal would block here rather than return.
type unreadInput struct{ read atomic.Bool }

func (i *unreadInput) Read([]byte) (int, error) {
	i.read.Store(true)
	return 0, io.EOF
}

func (i *unreadInput) wasRead() bool { return i.read.Load() }

// unwritable is stdout that takes nothing, which is the one way a report does
// not reach whoever asked for it however well the walk went.
type unwritable struct{}

func (unwritable) Write([]byte) (int, error) { return 0, errors.New("stdout is closed") }

// projectTree is every path under a directory and what is in it. "Changes
// nothing" is checked against the whole project rather than against the one
// directory a test thought to look in, since the write worth catching is the one
// nobody predicted.
func projectTree(t *testing.T, root string) map[string]string {
	t.Helper()

	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			tree[relative+string(filepath.Separator)] = ""
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tree[relative] = string(content)
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir() error = %v", err)
	}
	return tree
}

// describeTreeChange says what happened to a project, so a failure names the
// file rather than only reporting that something moved.
func describeTreeChange(before, after map[string]string) string {
	var changed []string
	for path, content := range after {
		was, found := before[path]
		switch {
		case !found:
			changed = append(changed, "wrote "+path)
		case was != content:
			changed = append(changed, "rewrote "+path)
		}
	}
	for path := range before {
		if _, found := after[path]; !found {
			changed = append(changed, "removed "+path)
		}
	}
	sort.Strings(changed)
	return strings.Join(changed, "\n")
}

// The block is written where there is none and edited where there is one, in
// each of the shapes a configuration that has been lived in actually has.
func TestRenderSlackSectionWritesOrEditsTheBlockInPlace(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		content string
		want    []string
		absent  []string
	}{
		"no block at all": {
			content: "version: 1\nchecks: []\n",
			want:    []string{"slack:", "  enabled: true", "  channel: C1"},
		},
		"a block that turned it off": {
			content: "version: 1\nslack:\n  enabled: false\n  channel: C0\nchecks: []\n",
			want:    []string{"  enabled: true", "  channel: C1", "checks: []"},
			absent:  []string{"enabled: false"},
		},
		"the commented example a generated file carries": {
			content: "approvals:\n  publishing: human\n\n# Reporting into Slack, off. Uncomment the block below.\n#\n# slack:\n#   enabled: true\n#   channel: C0123456789\n\nchecks: []\n",
			want:    []string{"  publishing: human", "slack:\n  enabled: true\n  channel: C1", "checks: []"},
			// The instruction to uncomment goes with the example it was about:
			// a file that both enables reporting and says to enable reporting is
			// one arguing with itself.
			absent: []string{"# slack:", "Uncomment the block below"},
		},
		"a block with the channel commented out": {
			content: "version: 1\nslack:\n  enabled: true\n  # channel: C0\nchecks: []\n",
			want:    []string{"  channel: C1", "  # channel: C0"},
		},
		"a block with its own comments and a blank line in it": {
			content: "version: 1\nslack:\n  # where it reports\n\n  enabled: false\nchecks: []\n",
			want:    []string{"  # where it reports", "  enabled: true", "  channel: C1", "checks: []"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rendered := renderSlackSection(tc.content, "C1")
			for _, want := range tc.want {
				if !strings.Contains(rendered, want) {
					t.Errorf("rendered configuration has no %q:\n%s", want, rendered)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(rendered, absent) {
					t.Errorf("rendered configuration still has %q:\n%s", absent, rendered)
				}
			}
			if strings.Count(rendered, "\nslack:")+strings.Count(rendered, "slack:\n")-strings.Count(rendered, "\nslack:\n") > 1 {
				t.Errorf("the configuration has more than one slack block:\n%s", rendered)
			}
		})
	}
}

// What setup edits is what init wrote, so the real generated file is what this
// is run against rather than a copy of its shape: a scaffold that moves its
// commented example otherwise leaves setup appending a second block beneath it,
// silently, in a file nobody re-reads after setup says it wrote one.
func TestRenderSlackSectionReplacesTheExampleTheScaffoldWrote(t *testing.T) {
	t.Parallel()

	scaffold, err := config.NewScaffold(config.BuiltinV1, config.ScaffoldOptions{ProductID: "example", Repository: "."})
	if err != nil {
		t.Fatalf("NewScaffold() error = %v", err)
	}
	rendered := renderSlackSection(string(scaffold.Config.Content), "C1")
	if !strings.Contains(rendered, "\nslack:\n  enabled: true\n  channel: C1\n") {
		t.Errorf("the block was not written:\n%s", rendered)
	}
	for _, absent := range []string{"# slack:", "#   channel: C0123456789", "Uncomment"} {
		if strings.Contains(rendered, absent) {
			t.Errorf("the commented example survives as %q:\n%s", absent, rendered)
		}
	}
	// The operators example is a different section and not setup's to touch.
	if !strings.Contains(rendered, "# operators:") {
		t.Errorf("the operators example was taken with it:\n%s", rendered)
	}

	// And what it wrote has to load, which is the only thing that proves the
	// edit landed at the left margin rather than inside something else.
	scaffold.Config.Content = []byte(rendered)
	directory := filepath.Join(t.TempDir(), config.DirectoryName)
	for _, file := range scaffold.Files() {
		path := filepath.Join(directory, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}
		if err := os.WriteFile(path, file.Content, 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
	}
	loaded, err := config.LoadResolved(filepath.Join(directory, config.FileName))
	if err != nil {
		t.Fatalf("LoadResolved() error = %v", err)
	}
	if !loaded.Config.Slack.Enabled || loaded.Config.Slack.Channel != "C1" {
		t.Errorf("slack = %+v, want reporting into C1", loaded.Config.Slack)
	}
}

// setupWorld is one machine a walk happens on: a project directory, the tools
// this machine has, and what the operator types.
type setupWorld struct {
	t             *testing.T
	project       string
	stateRoot     string
	goos          string
	runner        *setupRunner
	missing       map[string]bool
	trackerReady  bool
	trackerRemote string
	gitRemote     string
	slackChannel  string
	defaults      bool
	// closed is the walk with nobody behind it: what `--json` without `--yes`
	// puts the questioner in, and what an input that has run out reaches.
	closed bool
	// unattended is the other half of what `--json` sets, and it is separate
	// because `--json --yes` answers every question and still has nobody at the
	// terminal a token would be pasted at.
	unattended bool
	answers    string
	out        bytes.Buffer
	// executable is the binary a launch agent would run, and empty for a walk
	// that offers none; launchAgent is --launch-agent; environ is the shell the
	// walk runs in; agentLoaded is launchd holding the product's agent.
	executable  string
	launchAgent bool
	environ     []string
	agentLoaded bool
	// agentDisabled is launchd listing the product's agent as turned off.
	agentDisabled bool
	// dolt is the installer the walk is given, and nil for a walk that offers none.
	dolt *dolttool.Installer
	// ignoreRule is the rule Git answers with when asked whether the
	// configuration is ignored, in its own `<file>:<line>:<pattern>` form, and
	// empty for a configuration no rule reaches.
	ignoreRule string
	// tmutil is this machine having Time Machine's tool, excluded the folders
	// it keeps out, and temporary the system temporary folder the walk is given.
	tmutil    bool
	excluded  map[string]bool
	temporary string
}

func newSetupWorld(t *testing.T) *setupWorld {
	t.Helper()

	root := t.TempDir()
	project := filepath.Join(root, "calc")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	// A Makefile naming its own entry point is a project that tells `yoyo init`
	// what its gate is, which is what lets a walk reach a healthy diagnosis
	// without an operator editing anything.
	if err := os.WriteFile(filepath.Join(project, "Makefile"), []byte("check:\n\techo ok\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	world := &setupWorld{
		t:             t,
		project:       project,
		stateRoot:     filepath.Join(root, "state"),
		goos:          "darwin",
		missing:       map[string]bool{},
		trackerReady:  true,
		trackerRemote: "file:///origin.git",
		gitRemote:     "file:///origin.git",
		excluded:      map[string]bool{},
		temporary:     filepath.Join(root, "tmp"),
	}
	world.runner = &setupRunner{world: world, keychain: map[string]bool{}, refusals: map[string]bool{}}
	return world
}

func (w *setupWorld) walk() setupReport {
	w.t.Helper()

	walk := &setup{
		directory:    w.project,
		slackChannel: w.slackChannel,
		version:      "test",
		runner:       w.runner,
		lookPath:     w.lookPath,
		getenv:       w.getenv,
		homeDir:      func() (string, error) { return w.project, nil },
		goos:         w.goos,
		launchAgent:  w.launchAgent,
		environ:      w.environ,
		getuid:       func() int { return 501 },
		stdin:        strings.NewReader(w.answers),
		unattended:   w.unattended,
		dolt:         w.dolt,
		ask:          &questioner{reader: bufio.NewReader(strings.NewReader(w.answers)), out: &w.out, defaults: w.defaults, closed: w.closed},
	}
	if w.temporary != "" {
		walk.temporaryDirectory = func() string { return w.temporary }
	}
	if w.executable != "" {
		walk.executable = func() (string, error) { return w.executable, nil }
	}
	return walk.converge(context.Background())
}

func (w *setupWorld) step(report setupReport, name string) setupStep {
	w.t.Helper()

	for _, step := range report.Steps {
		if step.Step == name {
			return step
		}
	}
	w.t.Fatalf("setup never reached the %s step:%s", name, renderSetupReport(report))
	return setupStep{}
}

// finding is one check out of the diagnosis setup ends with, which is how a test
// asserts that the walk and doctor say the same thing about one machine.
func (w *setupWorld) finding(report setupReport, check string) doctor.Finding {
	w.t.Helper()

	for _, finding := range report.Diagnosis.Findings {
		if finding.Check == check {
			return finding
		}
	}
	w.t.Fatalf("the diagnosis has no %s finding:%s", check, renderSetupReport(report))
	return doctor.Finding{}
}

// secretsFile writes this project's environment file, which is where the pair
// lives on a machine with no keychain and which the launcher reads either way.
// The contents are the test's, because whether it holds both tokens, one, or
// nothing at all is the whole of what the states here differ by.
func (w *setupWorld) secretsFile(contents string) string {
	w.t.Helper()

	directory := filepath.Join(w.project, ".config", "yoyo", "calc")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		w.t.Fatalf("MkdirAll() error = %v", err)
	}
	path := filepath.Join(directory, "slack.env")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		w.t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}

// lookPath resolves what this machine has, enumerated rather than inverted so a
// missing tool is a state a test arranges by naming it.
func (w *setupWorld) lookPath(program string) (string, error) {
	installed := map[string]bool{"yoyo": true, "git": true, "bd": true, "claude": true, "gh": true, "make": true, "security": true}
	installed["tmutil"] = w.tmutil
	if !installed[program] || w.missing[program] {
		return "", errors.New(`exec: "` + program + `": executable file not found in $PATH`)
	}
	return filepath.Join("/usr/local/bin", program), nil
}

func (w *setupWorld) getenv(name string) string {
	if name == "YOYODYNE_STATE_HOME" {
		return w.stateRoot
	}
	return ""
}

// setupRunner answers the tools a walk uses, and remembers what they did to the
// machine: a tracker that was initialized answers afterwards, and a token that
// was stored is found afterwards. Convergence is the thing under test here, so a
// runner that forgot what the walk had already done could not test it.
type setupRunner struct {
	world    *setupWorld
	commands [][]string
	keychain map[string]bool
	refusals map[string]bool
}

func (r *setupRunner) refuse(match string) { r.refusals[match] = true }

func (r *setupRunner) ran(match string) bool {
	for _, invocation := range r.commands {
		if strings.Contains(strings.Join(invocation, " "), match) {
			return true
		}
	}
	return false
}

func (r *setupRunner) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	invocation := append([]string{filepath.Base(command.Name)}, command.Args...)
	r.commands = append(r.commands, invocation)
	joined := strings.Join(invocation, " ")
	if r.world.missing[filepath.Base(command.Name)] {
		return execution.ProcessResult{}, errors.New("executable file not found in $PATH")
	}
	for match := range r.refusals {
		if strings.Contains(joined, match) {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "refused: " + match}, nil
		}
	}

	switch {
	case strings.Contains(joined, "check-ignore"):
		if r.world.ignoreRule == "" {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1}, nil
		}
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: r.world.ignoreRule + "\t" + invocation[len(invocation)-1] + "\n"}, nil
	case strings.HasPrefix(joined, "launchctl print-disabled"):
		listing := "disabled services = {\n}\n"
		if r.world.agentDisabled {
			listing = "disabled services = {\n\t\"com.yoyodyne.supervisor.calc\" => disabled\n}\n"
		}
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: listing}, nil
	case strings.HasPrefix(joined, "launchctl enable"):
		r.world.agentDisabled = false
	case strings.HasPrefix(joined, "launchctl print"):
		if !r.world.agentLoaded {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 113, Stderr: "Could not find service"}, nil
		}
	case strings.HasPrefix(joined, "launchctl bootstrap"):
		if r.world.agentDisabled {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 5, Stderr: "Bootstrap failed: 5: Input/output error"}, nil
		}
		r.world.agentLoaded = true
	case strings.HasPrefix(joined, "launchctl bootout"):
		r.world.agentLoaded = false
	case joined == "bd stats":
		if !r.world.trackerReady {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "no beads database here"}, nil
		}
	case joined == "bd init":
		r.world.trackerReady = true
	case strings.HasPrefix(joined, "bd dolt remote list"):
		if r.world.trackerRemote == "" {
			return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "[]"}, nil
		}
		return execution.ProcessResult{
			Status: execution.ProcessSucceeded,
			Stdout: `[{"name":"origin","url":"` + r.world.trackerRemote + `"}]`,
		}, nil
	case strings.HasPrefix(joined, "bd dolt remote add"):
		r.world.trackerRemote = invocation[len(invocation)-1]
	case strings.Contains(joined, "remote get-url"):
		if r.world.gitRemote == "" {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 2, Stderr: "error: No such remote 'origin'"}, nil
		}
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: r.world.gitRemote}, nil
	case joined == "yoyo version":
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "test"}, nil
	case joined == "claude --version":
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "1.0.0"}, nil
	case joined == "claude auth status --json":
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: `{"loggedIn":true,"authMethod":"subscription"}`}, nil
	case strings.HasPrefix(joined, "security find-generic-password"):
		if !r.keychain[secretNameOf(command.Args)] {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 44, Stderr: "The specified item could not be found in the keychain."}, nil
		}
	case strings.HasPrefix(joined, "tmutil isexcluded"):
		folder := invocation[len(invocation)-1]
		if r.world.excluded[folder] {
			return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "[Excluded]    " + folder + "\n"}, nil
		}
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "[Included]    " + folder + "\n"}, nil
	case strings.HasPrefix(joined, "tmutil addexclusion"):
		r.world.excluded[invocation[len(invocation)-1]] = true
	case strings.HasPrefix(joined, "tmutil listlocalsnapshotdates"):
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "Snapshot dates for disk /:\n2026-12-24-090000\n2026-12-25-080000\n"}, nil
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded}, nil
}

func secretNameOf(args []string) string {
	for index, arg := range args {
		if arg == "-s" && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}

// renderSetupReport is what a failing test prints, so a failure says what the
// whole walk did rather than only the field that was compared.
func renderSetupReport(report setupReport) string {
	var built strings.Builder
	built.WriteString("\n")
	for _, step := range report.Steps {
		built.WriteString(string(step.Status) + "\t" + step.Step + "\t" + step.Summary + "\n")
		if step.Remedy != "" {
			built.WriteString("\t\tnext: " + step.Remedy + "\n")
		}
	}
	for _, finding := range report.Diagnosis.Findings {
		if finding.Status == "ok" {
			continue
		}
		built.WriteString(string(finding.Status) + "\t" + finding.Check + "\t" + finding.Summary + "\n")
	}
	return built.String()
}

// Asked for by name, the walk installs a launch agent whose program is the
// supervisor verb from this binary, loads it, and on a second walk reports it
// already installed — including from a shell with another PATH, which is not
// a reason to replace a working agent and restart the supervisor.
func TestSetupInstallsTheLaunchAgentThatStartsTheSupervisor(t *testing.T) {
	t.Parallel()
	world := newSetupWorld(t)
	world.defaults = true
	world.launchAgent = true
	world.executable = "/opt/calc/bin/yoyo"
	world.environ = []string{"PATH=/opt/homebrew/bin:/usr/bin", "SLACK_BOT_TOKEN=xoxb-secret"}

	report := world.walk()
	step := world.step(report, stepLaunchAgent)
	if step.Status != setupDone || !strings.Contains(step.Summary, "now starts with the machine") {
		t.Fatalf("launch-agent step = %+v, want it installed", step)
	}
	plist := filepath.Join(world.project, "Library", "LaunchAgents", "com.yoyodyne.supervisor.calc.plist")
	content, err := os.ReadFile(plist)
	if err != nil {
		t.Fatalf("the agent's property list was not written: %v", err)
	}
	for _, want := range []string{
		"<string>/opt/calc/bin/yoyo</string>\n    <string>start</string>\n    <string>--foreground</string>\n    <string>--config</string>",
		"<key>AbandonProcessGroup</key>\n  <true/>",
		"<key>RunAtLoad</key>\n  <true/>",
		"<key>SuccessfulExit</key>\n    <false/>",
		"supervisor/supervisor.log",
		"<string>/opt/homebrew/bin:/usr/bin</string>",
	} {
		if !strings.Contains(string(content), want) {
			t.Errorf("the property list lacks %q:\n%s", want, content)
		}
	}
	if strings.Contains(string(content), "xoxb") {
		t.Errorf("the property list carries a Slack token:\n%s", content)
	}
	if !world.runner.ran("launchctl bootstrap gui/501 " + plist) {
		t.Errorf("the agent was not loaded; ran %v", world.runner.commands)
	}

	world.environ = []string{"PATH=/usr/bin"}
	again := world.step(world.walk(), stepLaunchAgent)
	if again.Status != setupAlready {
		t.Errorf("a second walk from a shell with another PATH = %+v, want the agent already installed", again)
	}
	if world.runner.ran("launchctl bootout") {
		t.Errorf("a working agent was unloaded over its PATH")
	}

	// Run again where the agent is installed, as the health check's condition
	// for a missing agent says is safe: it says so and changes nothing — the
	// file is not rewritten and launchd is neither unloaded nor loaded again.
	world.environ = []string{"PATH=/opt/homebrew/bin:/usr/bin"}
	world.runner.commands = nil
	third := world.step(world.walk(), stepLaunchAgent)
	if third.Status != setupAlready || !strings.Contains(third.Summary, "already starts with the machine") {
		t.Errorf("a walk run again where the agent is installed = %+v, want it reported already installed", third)
	}
	if world.runner.ran("launchctl bootout") || world.runner.ran("launchctl bootstrap") {
		t.Errorf("a walk run again where the agent is installed drove launchd: %v", world.runner.commands)
	}
	if after, err := os.ReadFile(plist); err != nil || string(after) != string(content) {
		t.Errorf("a walk run again where the agent is installed rewrote its property list (%v):\n%s", err, after)
	}
}

// A walk answering itself does not leave a resident behind unless it was asked
// for by name, and says how to ask; a platform with no launchd hands the step
// off to `yoyo start`.
func TestSetupInstallsNoLaunchAgentUnaskedOrWithoutLaunchd(t *testing.T) {
	t.Parallel()
	world := newSetupWorld(t)
	world.defaults = true
	world.executable = "/opt/calc/bin/yoyo"

	step := world.step(world.walk(), stepLaunchAgent)
	if step.Status != setupSkipped || !strings.HasSuffix(step.Remedy, "--launch-agent") {
		t.Errorf("unasked launch-agent step = %+v, want it skipped naming --launch-agent", step)
	}
	if world.runner.ran("launchctl bootstrap") {
		t.Errorf("an agent was loaded that nobody asked for")
	}

	linux := newSetupWorld(t)
	linux.defaults = true
	linux.launchAgent = true
	linux.goos = "linux"
	linux.executable = "/opt/calc/bin/yoyo"
	if step := linux.step(linux.walk(), stepLaunchAgent); step.Status != setupHandedOff || step.Remedy != "yoyo start" {
		t.Errorf("launch-agent step on linux = %+v, want it handed off to yoyo start", step)
	}
}

// launchAgentRecord is the record the supervisor keeps the agent by, as the
// walk's state root holds it.
func (w *setupWorld) launchAgentRecord() runstate.LaunchAgentRecord {
	w.t.Helper()
	store, err := runstate.NewLaunchAgentStore(w.stateRoot, "calc")
	if err != nil {
		w.t.Fatal(err)
	}
	record, err := store.Read()
	if err != nil {
		w.t.Fatal(err)
	}
	return record
}

// A person's no is said to them before they give it, kept as a decline the
// supervisor honours, and cleared by `yoyo setup --launch-agent`, which says
// so and installs the agent.
func TestSetupRecordsAPersonsNoAndLaunchAgentClearsIt(t *testing.T) {
	t.Parallel()
	world := newSetupWorld(t)
	world.defaults = true
	world.walk()
	world.defaults = false
	world.executable = "/opt/calc/bin/yoyo"
	world.answers = strings.Repeat("n\n", 40)

	step := world.step(world.walk(), stepLaunchAgent)
	if step.Status != setupSkipped || !strings.Contains(step.Summary, "the supervisor will not install the launch agent either") || !strings.Contains(step.Detail, "your no is recorded") {
		t.Fatalf("a person's no = %+v, want it skipped and recorded", step)
	}
	if !strings.Contains(world.out.String(), "If you say no, the supervisor will not install it either. `yoyo setup --launch-agent` changes that later.") {
		t.Errorf("the walk did not say what a no means before asking:\n%s", world.out.String())
	}
	if record := world.launchAgentRecord(); record.Decline == nil || record.Decline.By != "yoyo setup" {
		t.Fatalf("decline = %+v, want one recorded by yoyo setup", record.Decline)
	}

	world.answers, world.defaults, world.launchAgent = "", true, true
	step = world.step(world.walk(), stepLaunchAgent)
	if step.Status != setupDone || !strings.Contains(step.Detail, "cleared the earlier no to the launch agent") {
		t.Fatalf("--launch-agent after a no = %+v, want it installed and the no cleared", step)
	}
	if record := world.launchAgentRecord(); record.Decline != nil {
		t.Errorf("decline = %+v after --launch-agent, want it cleared", record.Decline)
	}
	if !strings.Contains(step.Detail, "launchctl disable gui/$(id -u)/com.yoyodyne.supervisor.calc") {
		t.Errorf("detail = %q, want the removal command to turn the agent off too", step.Detail)
	}
}

// A walk answering itself records no decline, and says the supervisor
// installs the agent where services are on.
func TestSetupAnsweringItselfRecordsNoDecline(t *testing.T) {
	t.Parallel()
	world := newSetupWorld(t)
	world.defaults = true
	world.executable = "/opt/calc/bin/yoyo"

	step := world.step(world.walk(), stepLaunchAgent)
	if step.Status != setupSkipped || step.Summary != "calc does not start with the machine yet; the supervisor installs the launch agent when it starts, because services are turned on" {
		t.Fatalf("unasked launch-agent step = %+v", step)
	}
	if record := world.launchAgentRecord(); record.Decline != nil {
		t.Errorf("a walk answering itself recorded a decline: %+v", record.Decline)
	}
}

// --launch-agent turns an agent its owner turned off back on in launchd
// before loading it, and says it did; without it a walk answering itself
// leaves it off.
func TestSetupLaunchAgentTurnsATurnedOffAgentBackOn(t *testing.T) {
	t.Parallel()
	world := newSetupWorld(t)
	world.defaults = true
	world.executable = "/opt/calc/bin/yoyo"
	world.agentDisabled = true

	step := world.step(world.walk(), stepLaunchAgent)
	if step.Status != setupSkipped || !strings.Contains(step.Summary, "turned off, and the supervisor leaves it off") || world.runner.ran("launchctl enable") {
		t.Fatalf("unasked, over an agent turned off = %+v; ran %v", step, world.runner.commands)
	}

	world.launchAgent = true
	step = world.step(world.walk(), stepLaunchAgent)
	if step.Status != setupDone || !strings.Contains(step.Detail, "turned the launch agent back on in launchd") {
		t.Fatalf("--launch-agent over an agent turned off = %+v", step)
	}
	if !world.runner.ran("launchctl enable gui/501/com.yoyodyne.supervisor.calc") || world.agentDisabled || !world.agentLoaded {
		t.Errorf("the agent was not turned back on and loaded; ran %v", world.runner.commands)
	}
}

func TestSetupInstallsTheHarnessesDolt(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.defaults = true
	installer, serving := dolttooltest.Installer("darwin", "arm64", dolttooltest.Release(t, "darwin", "arm64", "dolt"))
	world.dolt = &installer

	report := world.walk()
	if step := world.step(report, stepDolt); step.Status != setupDone {
		t.Fatalf("dolt step = %s (%s: %s), want it installed", step.Status, step.Summary, step.Detail)
	}
	if finding := world.finding(report, "dolt"); finding.Status != doctor.StatusOK {
		t.Errorf("doctor says %q after setup installed it", finding.Summary)
	}
	if step := world.step(world.walk(), stepDolt); step.Status != setupAlready || len(serving.Requests) != 1 {
		t.Errorf("second walk: %s after %d downloads, want it left alone", step.Status, len(serving.Requests))
	}
}

func TestSetupDoesNotInstallADoltItWasNotToldToOrCannotVerify(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		arrange func(*setupWorld, *dolttooltest.Serving)
		want    setupStatus
		fetched int
	}{
		"nobody to ask": {func(w *setupWorld, _ *dolttooltest.Serving) { w.defaults, w.closed = false, true }, setupSkipped, 0},
		"another file":  {func(_ *setupWorld, s *dolttooltest.Serving) { s.Content = []byte("another file") }, setupHandedOff, 1},
		"no checksum":   {func(w *setupWorld, _ *dolttooltest.Serving) { w.dolt.Checksum = "" }, setupHandedOff, 0},
	} {
		world := newSetupWorld(t)
		world.defaults = true
		world.walk()
		installer, serving := dolttooltest.Installer("darwin", "arm64", dolttooltest.Release(t, "darwin", "arm64", "dolt"))
		world.dolt = &installer
		test.arrange(world, serving)

		report := world.walk()
		step := world.step(report, stepDolt)
		if step.Status != test.want || step.Remedy == "" || !strings.Contains(step.Summary, "opened directly") {
			t.Errorf("%s: dolt step = %+v, want %s saying the store is opened directly", name, step, test.want)
		}
		if len(serving.Requests) != test.fetched {
			t.Errorf("%s: %d downloads, want %d", name, len(serving.Requests), test.fetched)
		}
		if _, err := os.Lstat(dolttool.Path(world.stateRoot)); !os.IsNotExist(err) {
			t.Errorf("%s: a dolt is in the tools folder (%v)", name, err)
		}
		if !report.Diagnosis.Healthy() {
			t.Errorf("%s stopped work running:%s", name, renderSetupReport(report))
		}
	}
}

// A checkout whose state is recorded as kept somewhere else is refused before
// anything is read or downloaded, as every command that opens the state is.
func TestSetupInstallsNoDoltWhereTheCheckoutsStateIsKeptElsewhere(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.defaults = true
	world.walk()
	marker := filepath.Join(world.project, ".git", filepath.FromSlash(runstate.RootMarkerName))
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte(t.TempDir()+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The state this shell resolves holds a dolt, which must not be read as
	// the one this checkout's state holds.
	dolttooltest.Install(t, world.stateRoot)
	installer, serving := dolttooltest.Installer("darwin", "arm64", dolttooltest.Release(t, "darwin", "arm64", "dolt"))
	world.dolt = &installer

	step := world.step(world.walk(), stepDolt)
	if step.Status != setupHandedOff || !strings.Contains(step.Summary, "could not be resolved") {
		t.Errorf("dolt step = %+v, want the other state root refused", step)
	}
	if len(serving.Requests) != 0 {
		t.Errorf("downloaded %q", serving.Requests)
	}
}
