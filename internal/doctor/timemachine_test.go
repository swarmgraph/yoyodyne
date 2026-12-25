package doctor

import (
	"os"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/timemachine"
)

// timeMachineFolders makes the folders the factory churns in this world and
// returns them, as a first run would leave them.
func (w *world) timeMachineFolders() []timemachine.Folder {
	w.t.Helper()
	resolved, err := w.load()
	if err != nil {
		w.t.Fatalf("load() error = %v", err)
	}
	folders := TimeMachineFolders(resolved, w.stateRoot, w.temporary)
	for _, folder := range folders {
		if err := os.MkdirAll(folder.Path, 0o755); err != nil {
			w.t.Fatal(err)
		}
	}
	return folders
}

func TestDoctorSaysPlainlyWhichFolderTimeMachineStillKeeps(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	world.tmutil = true
	folders := world.timeMachineFolders()
	if len(folders) != 4 {
		t.Fatalf("folders = %+v, want four", folders)
	}
	world.runner.reply("isexcluded", succeeded("[Excluded]    somewhere\n"))
	world.runner.reply("isexcluded "+folders[2].Path, succeeded("[Included]    "+folders[2].Path+"\n"))
	world.runner.reply("listlocalsnapshotdates", succeeded("Snapshot dates for disk /:\n2026-12-24-130000\n2026-12-25-080000\n"))

	finding, found := findingFor(world.diagnose(), "time-machine")
	if !found || finding.Status != StatusWarning {
		t.Fatalf("time-machine = %+v, want a warning", finding)
	}
	if !strings.Contains(finding.Summary, "not excluded from Time Machine: "+folders[2].What+" ("+folders[2].Path+")") {
		t.Errorf("summary %q does not name the folder that is not excluded", finding.Summary)
	}
	for _, other := range []timemachine.Folder{folders[0], folders[1], folders[3]} {
		if strings.Contains(finding.Summary, other.Path) {
			t.Errorf("summary %q names %s, which is excluded", finding.Summary, other.Path)
		}
	}
	if finding.Remedy != "tmutil addexclusion "+shellQuote(folders[2].Path) {
		t.Errorf("remedy = %q", finding.Remedy)
	}
	if !strings.Contains(finding.Detail, "2 local snapshots, the oldest from 13:00") {
		t.Errorf("detail %q does not say the local snapshots", finding.Detail)
	}

	world.runner.reply("isexcluded "+folders[2].Path, succeeded("[Excluded]    "+folders[2].Path+"\n"))
	finding, _ = findingFor(world.diagnose(), "time-machine")
	if finding.Status != StatusOK || !strings.Contains(finding.Summary, "every folder") {
		t.Fatalf("time-machine = %+v, want ok once every folder is excluded", finding)
	}
}

func TestDoctorSaysNothingAboutTimeMachineWithoutTmutil(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	world.timeMachineFolders()
	report := world.diagnose()
	if finding, found := findingFor(report, "time-machine"); found {
		t.Fatalf("time-machine = %+v on a machine without tmutil", finding)
	}
	for _, command := range world.runner.commands {
		if strings.Contains(strings.Join(command, " "), "tmutil") {
			t.Fatalf("tmutil was asked on a machine without it: %v", command)
		}
	}
}
