package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// An Android emulator declared as a project's test helper, as the runs guide's
// example declares it: installed for the whole machine by a person, and
// checked where the harness runs, because the developer session's restrictions
// refuse what the emulator reads before it starts.
const androidHowToInstall = "Install the Android command line tools, then run: sdkmanager 'emulator' 'platform-tools' 'system-images;android-35;google_apis;arm64-v8a'"

func androidEmulator(where config.EnvironmentPlace, check string) config.Environment {
	return config.Environment{Name: "android emulator", Machine: true, HowToInstall: androidHowToInstall, Where: where, Check: check, Test: "true"}
}

// A declared emulator whose check starts it, installs an app and launches it
// is confirmed: the run goes on to the developer, and nothing is still to be
// checked.
func TestADeclaredAndroidEmulatorThatStartsIsConfirmed(t *testing.T) {
	t.Parallel()

	tracker := environmentItem("android-emulator-1", "Environments: android emulator (criteria 1, 2)")
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "src", "farewell.ts"), []byte(nonGoSource("  ")), 0o600)
	}, approveVerdict)
	pipeline, store, _ := environmentPipeline(t, tracker, provider, []config.Environment{
		androidEmulator(config.EnvironmentInHarness, "echo 'emulator-5554 booted'; echo 'app installed and launched'"),
	})

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := len(provider.RequestsForRole(domain.RoleDeveloper)); got == 0 {
		t.Fatal("the developer was never invoked, want the run to go on")
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Environments) != 1 || !state.Environments[0].Passed() || state.Environments[0].Where != "harness" || state.Environments[0].Refusal != "" {
		t.Fatalf("environments = %#v, want the emulator confirmed where the harness runs", state.Environments)
	}
	if !strings.Contains(state.Environments[0].Output, "app installed and launched") {
		t.Fatalf("output = %q, want what the check printed", state.Environments[0].Output)
	}
	if says := state.EnvironmentsStillToCheckSays(); says != "" {
		t.Fatalf("still to check says %q, want nothing", says)
	}
}

// A declared emulator that is not installed holds the item before any
// developer turn, and what the run says, and the hold, name the criteria it
// blocks and quote the instruction a person follows on this machine.
func TestADeclaredAndroidEmulatorThatIsMissingNamesThePersonsStep(t *testing.T) {
	t.Parallel()

	tracker := environmentItem("android-emulator-2", "Environments: android emulator (criteria 1, 2)")
	provider := orchestratortest.RoleBackend(func(backend.RunRequest) error { return nil }, approveVerdict)
	pipeline, store, _ := environmentPipeline(t, tracker, provider, []config.Environment{
		androidEmulator(config.EnvironmentInHarness, "echo 'sh: emulator: command not found' >&2; exit 127"),
	})

	outcome, _ := pipeline.Run(context.Background(), tracker.Item.ID)
	if got := len(provider.RequestsForRole(domain.RoleDeveloper)); got != 0 {
		t.Fatalf("developer invocations = %d, want none", got)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Environments) != 1 || state.Environments[0].Result != runstate.EnvironmentFailed || state.Environments[0].ExitCode != 127 || state.Environments[0].Refusal != "" {
		t.Fatalf("environments = %#v, want the emulator failed with no refusal named", state.Environments)
	}
	says := state.EnvironmentsMissingSays()
	for _, want := range []string{`"android emulator"`, "criteria 1, 2", "a person has to install on this machine", androidHowToInstall} {
		if !strings.Contains(says, want) {
			t.Errorf("held says %q, want it to say %q", says, want)
		}
	}
	for _, want := range []string{"criteria 1, 2", "emulator: command not found", "A person has to run this on this machine", androidHowToInstall} {
		if !strings.Contains(tracker.BlockReason, want) {
			t.Errorf("blocker = %q, want it to say %q", tracker.BlockReason, want)
		}
	}
}

// A declared emulator checked under the developer session's restrictions is
// refused there: the emulator stops on the processor's features it cannot
// read. The run is held before any developer turn, and what the run says, and
// the hold, say in plain words why it could not run and that a person has to
// declare it where the harness runs.
func TestADeclaredAndroidEmulatorRefusedByTheDevelopersRestrictionsSaysWhy(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the developer session's restrictions are reproduced only on macOS")
	}

	tracker := environmentItem("android-emulator-3", "Environments: android emulator (criterion 1)")
	provider := orchestratortest.RoleBackend(func(backend.RunRequest) error { return nil }, approveVerdict)
	pipeline, store, recorded := environmentPipeline(t, tracker, provider, []config.Environment{
		androidEmulator(config.EnvironmentInDeveloper, "echo 'Incompatible processor. This Qt build requires the following features:'; echo '    neon'; exit 132"),
	})

	outcome, _ := pipeline.Run(context.Background(), tracker.Item.ID)
	if got := len(provider.RequestsForRole(domain.RoleDeveloper)); got != 0 {
		t.Fatalf("developer invocations = %d, want none", got)
	}
	if len(recorded.wrapped) != 1 || !strings.Contains(recorded.wrapped[0].Args[1], `(deny sysctl-read (sysctl-name-prefix "hw.optional."))`) {
		t.Fatalf("wrapped = %#v, want the check under the developer's restrictions, which refuse the processor's features", recorded.wrapped)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Environments) != 1 || state.Environments[0].Where != "developer" || state.Environments[0].ExitCode != 132 || !strings.Contains(state.Environments[0].Refusal, "where: harness") {
		t.Fatalf("environments = %#v, want the emulator refused under the developer's restrictions, saying why", state.Environments)
	}
	says := state.EnvironmentsMissingSays()
	for _, want := range []string{`"android emulator"`, "criterion 1", "refuse reading the processor's features", "a person has to change this environment to where: harness"} {
		if !strings.Contains(says, want) {
			t.Errorf("held says %q, want it to say %q", says, want)
		}
	}
	for _, want := range []string{"It could not run where it was checked", "where: harness", "Incompatible processor"} {
		if !strings.Contains(tracker.BlockReason, want) {
			t.Errorf("blocker = %q, want it to say %q", tracker.BlockReason, want)
		}
	}
}
