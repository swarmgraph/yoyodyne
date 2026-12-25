package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doctor"
	"github.com/mason-bryant/yoyodyne/internal/timemachine"
)

// churningFolders makes every folder setup keeps out of Time Machine, as a
// first run would, and returns them.
func churningFolders(t *testing.T, world *setupWorld) []timemachine.Folder {
	t.Helper()
	resolved, err := config.LoadResolved(filepath.Join(world.project, config.DirectoryName, config.FileName))
	if err != nil {
		t.Fatalf("LoadResolved() error = %v", err)
	}
	folders := doctor.TimeMachineFolders(resolved, world.stateRoot, world.temporary)
	if len(folders) != 4 {
		t.Fatalf("folders = %+v, want the run checkouts, scratch, build cache and temporary folders", folders)
	}
	for _, folder := range folders {
		if err := os.MkdirAll(folder.Path, 0o755); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}
	}
	return folders
}

func TestSetupExcludesTheFactorysChurningFoldersFromTimeMachine(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.defaults = true
	world.walk() // writes the configuration the folders are read from
	world.tmutil = true
	folders := churningFolders(t, world)

	report := world.walk()
	step := world.step(report, stepTimeMachine)
	if step.Status != setupDone {
		t.Fatalf("time-machine step = %+v, want every folder excluded", step)
	}
	for _, folder := range folders {
		if !world.excluded[folder.Path] {
			t.Errorf("%s (%s) was not excluded; ran %v", folder.What, folder.Path, world.runner.commands)
		}
		if !strings.Contains(step.Summary, folder.Path) {
			t.Errorf("summary %q does not name %s", step.Summary, folder.Path)
		}
	}
	finding := world.finding(report, "time-machine")
	if finding.Status != doctor.StatusOK {
		t.Fatalf("time-machine finding = %+v, want ok after setup excluded every folder", finding)
	}
	if !strings.Contains(finding.Detail, "2 local snapshots, the oldest from") {
		t.Errorf("time-machine detail %q does not count the local snapshots", finding.Detail)
	}

	again := world.step(world.walk(), stepTimeMachine)
	if again.Status != setupAlready {
		t.Fatalf("second time-machine step = %+v, want already", again)
	}
}

// A refusal is said with the command that does it by hand, and the walk goes
// on to the diagnosis, which says the same folders are still kept.
func TestSetupSaysATimeMachineRefusalAndGoesOn(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.defaults = true
	world.walk()
	world.tmutil = true
	folders := churningFolders(t, world)
	world.runner.refuse("addexclusion " + folders[1].Path)

	report := world.walk()
	step := world.step(report, stepTimeMachine)
	if step.Status != setupHandedOff {
		t.Fatalf("time-machine step = %+v, want it handed off for the refused folder", step)
	}
	if step.Remedy != "tmutil addexclusion "+shellQuote(folders[1].Path) {
		t.Errorf("remedy = %q, want the command for the refused folder alone", step.Remedy)
	}
	if !strings.Contains(step.Summary, "excluded ") || !strings.Contains(step.Detail, "refused") {
		t.Errorf("step = %+v, want the folders excluded and the refusal said", step)
	}
	if !world.excluded[folders[0].Path] || !world.excluded[folders[3].Path] {
		t.Errorf("a refusal stopped the folders after it being excluded: %v", world.excluded)
	}
	finding := world.finding(report, "time-machine")
	if finding.Status != doctor.StatusWarning || !strings.Contains(finding.Summary, folders[1].Path) {
		t.Fatalf("time-machine finding = %+v, want a warning naming %s", finding, folders[1].Path)
	}
}

// A folder no run has made yet is left for a later walk rather than created.
func TestSetupLeavesATimeMachineFolderThatIsNotThereYet(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.defaults = true
	world.walk()
	world.tmutil = true
	folders := churningFolders(t, world)
	if err := os.Remove(folders[0].Path); err != nil {
		t.Fatal(err)
	}

	step := world.step(world.walk(), stepTimeMachine)
	if step.Status != setupDone || !strings.Contains(step.Detail, "not there yet") || !strings.Contains(step.Detail, folders[0].Path) {
		t.Fatalf("time-machine step = %+v, want the missing folder said and the rest excluded", step)
	}
	if _, err := os.Stat(folders[0].Path); !os.IsNotExist(err) {
		t.Errorf("setup created %s (%v)", folders[0].Path, err)
	}
}

// Without tmutil there is no Time Machine, and neither the walk nor the
// diagnosis says anything about it.
func TestSetupSaysNothingAboutTimeMachineWithoutTmutil(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.defaults = true
	world.walk()
	churningFolders(t, world)

	report := world.walk()
	for _, step := range report.Steps {
		if step.Step == stepTimeMachine {
			t.Fatalf("setup reported a time-machine step without tmutil: %+v", step)
		}
	}
	for _, finding := range report.Diagnosis.Findings {
		if finding.Check == "time-machine" {
			t.Fatalf("doctor reported a time-machine finding without tmutil: %+v", finding)
		}
	}
	if world.runner.ran("tmutil") {
		t.Fatalf("tmutil was asked on a machine without it: %v", world.runner.commands)
	}
}
