package ownership

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeStepFile(t *testing.T, root, name string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The paths a step names are the words that read as paths, and nothing that
// merely holds a slash.
func TestNamedPathsAreTheWordsThatReadAsPaths(t *testing.T) {
	t.Parallel()
	got := NamedPaths("Edit `.claude/settings.json`, then the folder .yoyodyne/roles/ and internal/config/grants.go; and/or on 11/22/2026 see https://example.com/a.b and docs/designs.")
	want := []string{".claude/settings.json", ".yoyodyne/roles/", "internal/config/grants.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NamedPaths() = %q, want %q", got, want)
	}
}

// A "protected-file" step is refused where a path it names does not exist,
// where it names a file a developer run may change, and where it names no file
// at all; a provider settings file or a role definition that is there passes.
func TestAProtectedFileStepNamesFilesThatExistAndOnlyAPersonMayChange(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeStepFile(t, root, ".claude/settings.json")
	writeStepFile(t, root, ".yoyodyne/roles/developer.yaml")
	writeStepFile(t, root, "internal/config/grants.go")
	world := StepWorld{Repository: root}

	for _, tc := range []struct {
		name, step string
		refusal    string
	}{
		{"a settings file that is there", "add the PreToolUse hook to .claude/settings.json by hand", ""},
		{"a role definition that is there", "change .yoyodyne/roles/developer.yaml to grant the path", ""},
		{"a role folder that is not there", "edit the role-definition folder .yoyodyne/roles/reviewer/ by hand", "does not exist in the repository"},
		{"a file a developer run may change", "edit internal/config/grants.go to widen the grant", "a developer run may change"},
		{"no file at all", "make the change by hand", "names no file"},
	} {
		err := CheckOperatorStep(OperatorProtectedFile, tc.step, nil, world)
		switch {
		case tc.refusal == "" && err != nil:
			t.Errorf("%s: CheckOperatorStep() = %v, want it to pass", tc.name, err)
		case tc.refusal != "" && (err == nil || !strings.Contains(err.Error(), tc.refusal)):
			t.Errorf("%s: CheckOperatorStep() = %v, want a refusal saying %q", tc.name, err, tc.refusal)
		}
	}

	// A person-only remedy's target is checked as a path the step names.
	remedy := &PersonOnlyRemedy{Reason: PersonProtectedFile, Target: ".claude/settings.local.json", Step: "add the hook by hand"}
	if err := CheckOperatorStep(OperatorProtectedFile, "the hook", remedy, world); err == nil || !strings.Contains(err.Error(), ".claude/settings.local.json does not exist") {
		t.Fatalf("CheckOperatorStep(remedy) = %v, want its missing target refused", err)
	}
	// With no repository to look in, only whether a person alone may change the
	// file is asked.
	if err := CheckOperatorStep(OperatorProtectedFile, "edit .claude/settings.local.json", nil, StepWorld{}); err != nil {
		t.Fatalf("CheckOperatorStep(no repository) = %v, want it to pass", err)
	}
	// The other reasons name nothing this can look at.
	if err := CheckOperatorStep(OperatorCredential, "log in again; see internal/config/grants.go", nil, world); err != nil {
		t.Fatalf("CheckOperatorStep(credential) = %v, want it to pass", err)
	}
}

// An "own-hold" request is refused once no hold the operator placed stands, and
// a hold that cannot be read is read as standing.
func TestAnOwnHoldRequestNeedsTheHoldToStand(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		stands  bool
		err     error
		refused bool
	}{
		{"the hold stands", true, nil, false},
		{"the hold is gone", false, nil, true},
		{"the hold cannot be read", false, errors.New("unreadable"), false},
	} {
		world := StepWorld{OwnHold: func() (bool, error) { return tc.stands, tc.err }}
		err := CheckOperatorStep(OperatorOwnHold, "lift the intake hold", nil, world)
		if (err != nil) != tc.refused {
			t.Errorf("%s: CheckOperatorStep() = %v, want refused %t", tc.name, err, tc.refused)
		}
	}
}

// A waiting request's paths are checked again only once it has waited three
// days; its hold is checked on every reading.
func TestAWaitingRequestIsCheckedAgainAfterThreeDays(t *testing.T) {
	t.Parallel()
	world := StepWorld{Repository: t.TempDir(), OwnHold: func() (bool, error) { return false, nil }}
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	step := "edit .yoyodyne/roles/developer.yaml by hand"
	if err := RecheckOperatorStep(OperatorProtectedFile, step, nil, now.Add(-71*time.Hour), now, world); err != nil {
		t.Fatalf("RecheckOperatorStep(71 hours) = %v, want it not checked yet", err)
	}
	if err := RecheckOperatorStep(OperatorProtectedFile, step, nil, now.Add(-73*time.Hour), now, world); err == nil {
		t.Fatal("RecheckOperatorStep(73 hours) = nil, want the missing file refused")
	}
	if err := RecheckOperatorStep(OperatorOwnHold, "lift the hold", nil, now.Add(-time.Minute), now, world); err == nil {
		t.Fatal("RecheckOperatorStep(own-hold) = nil, want a lifted hold refused at once")
	}
}

// A step asking the operator to restart part of the product is refused under
// every reason, because the product restarts its own parts (operating rule
// 6de828a8); a step that names a part without asking for a restart is not.
func TestAStepAskingTheOperatorForAProductRestartIsRefused(t *testing.T) {
	t.Parallel()
	for _, step := range []string{
		"restart the scheduler so it picks up the new build",
		"move Slack onto the new build by hand",
		"relaunch the dashboard",
		"run yoyo restart",
	} {
		for _, reason := range []OperatorReason{OperatorCredential, OperatorRepositorySetting, OperatorHumanGate} {
			if err := CheckOperatorStep(reason, step, nil, StepWorld{}); err == nil || !strings.Contains(err.Error(), "operating rule 6de828a8") {
				t.Errorf("CheckOperatorStep(%s, %q) = %v, want the restart refused", reason, step, err)
			}
		}
		if err := RecheckOperatorStep(OperatorCredential, step, nil, time.Time{}, time.Time{}, StepWorld{}); err == nil {
			t.Errorf("RecheckOperatorStep(%q) = nil, want a waiting restart request refused at once", step)
		}
	}
	for _, step := range []string{
		"log in to Slack again with the workspace account",
		"give the harness's forge token the right to merge",
	} {
		if err := CheckOperatorStep(OperatorCredential, step, nil, StepWorld{}); err != nil {
			t.Errorf("CheckOperatorStep(%q) = %v, want it to pass", step, err)
		}
	}
}

// The configuration sections a step names are the dotted keys that start with
// a section and a section's key followed by "section"; a key standing alone in
// prose, a path, and a word that only looks like a key name none.
func TestNamedSectionsAreDottedKeysAndSectionsCalledSo(t *testing.T) {
	t.Parallel()
	got := NamedSections("Set `intake.queries.slack-bugs.fields` and the execution section; its checks run as before, see .yoyodyne/config.yaml and notes.txt, then intake.queries.other.")
	want := []string{"intake", "execution"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NamedSections() = %q, want %q", got, want)
	}
}

// A "protected-file" step naming a section of the project's configuration
// passes where every section it names is one every role's write refuses, such
// as intake, and is refused where it names a section a developer run may change
// under a grant of the file, or the file with no section at all.
func TestAProtectedFileStepNamingAConfigurationSectionPassesOnlyForASectionNoRoleMayWrite(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeStepFile(t, root, ".yoyodyne/config.yaml")
	writeStepFile(t, root, ".claude/settings.json")
	world := StepWorld{Repository: root}

	for _, tc := range []struct {
		name, step string
		refusal    string
	}{
		{"an intake key in the configuration file", "change intake.queries.slack-bugs.fields in .yoyodyne/config.yaml to where the server now puts the messages", ""},
		{"the intake section named so", "rewrite the intake section of .yoyodyne/config.yaml by hand", ""},
		{"an intake key with no file named", "set intake.queries.slack-bugs.items to the new shape by hand", ""},
		{"the intake section beside a settings file", "add the hook to .claude/settings.json and set intake.queries.slack-bugs.items in .yoyodyne/config.yaml", ""},
		{"a section a role may write", "set execution.merge_queue in .yoyodyne/config.yaml to true", "the configuration section execution, which a developer run may change"},
		{"a writable section with no file named", "turn execution.merge_queue on by hand", "the configuration section execution, which a developer run may change"},
		{"intake beside a writable section", "change intake.queries.a.items and triage.stuck_merge_age in .yoyodyne/config.yaml", "the configuration section triage"},
		{"the configuration file and no section", "edit .yoyodyne/config.yaml by hand", "names the project's configuration and no section of it"},
		{"a configuration file that is not there", "change the intake section of .yoyodyne.yaml", ".yoyodyne.yaml does not exist in the repository"},
	} {
		err := CheckOperatorStep(OperatorProtectedFile, tc.step, nil, world)
		switch {
		case tc.refusal == "" && err != nil:
			t.Errorf("%s: CheckOperatorStep() = %v, want it to pass", tc.name, err)
		case tc.refusal != "" && (err == nil || !strings.Contains(err.Error(), tc.refusal)):
			t.Errorf("%s: CheckOperatorStep() = %v, want a refusal saying %q", tc.name, err, tc.refusal)
		}
	}

	// A remedy naming the section as its target is judged the same way.
	remedy := &PersonOnlyRemedy{Reason: PersonProtectedFile, Target: "intake.queries.slack-bugs", Step: "set its fields in .yoyodyne/config.yaml"}
	if err := CheckOperatorStep(OperatorProtectedFile, "the query's shape changed", remedy, world); err != nil {
		t.Fatalf("CheckOperatorStep(remedy naming intake) = %v, want it to pass", err)
	}
}
