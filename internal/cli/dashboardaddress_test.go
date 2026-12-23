package cli

// These tests are the evidence for `yoyo dashboard address` and for the record
// an act through the one dashboard leaves on the factory's own records.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// addressProject is a project set to serve the one dashboard, under a state
// root of the test's own, and its dashboard records.
func addressProject(t *testing.T, serve string) (string, *runstate.DashboardStore) {
	t.Helper()
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, validConfig+"services:\n  dashboard:\n    serve: "+serve+"\noperators:\n  mason:\n    git_email: mason@example.com\n    grants: [own-intent]\n")
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		t.Fatal(err)
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		t.Fatal(err)
	}
	records, err := runstate.NewDashboardStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	return configPath, records
}

// startServing records one supervised start serving the one dashboard on a
// port, under this test process, with the secret it published.
func startServing(t *testing.T, records *runstate.DashboardStore, port int, secret string, at time.Time) (*runstate.Lease, string) {
	t.Helper()
	startID, err := runstate.NewDashboardStartID()
	if err != nil {
		t.Fatal(err)
	}
	if err := records.RecordStart(runstate.DashboardStart{StartID: startID, PID: os.Getpid(), Build: "build-" + secret[:4], Port: 8765, StartedAt: at}); err != nil {
		t.Fatal(err)
	}
	if _, err := records.PublishMachineSecret(secret); err != nil {
		t.Fatal(err)
	}
	lease, err := records.Register(runstate.DashboardInstance{StartID: startID, PID: os.Getpid(), Build: "build-" + secret[:4], StartedAt: at, Port: port, MachinePort: port, Supervised: true, ReadyAt: at})
	if err != nil {
		t.Fatal(err)
	}
	return lease, startID
}

func runAddress(t *testing.T, configPath string) (int, dashboardAddress, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := RunContext(context.Background(), []string{"dashboard", "address", "--config", configPath, "--json"}, &stdout, &stderr, "test")
	var answer dashboardAddress
	if code == 0 {
		if err := json.Unmarshal(stdout.Bytes(), &answer); err != nil {
			t.Fatalf("answer %q: %v", stdout.String(), err)
		}
	}
	return code, answer, stderr.String()
}

func TestDashboardAddressGivesThePortTheSecretTheBuildAndTheStart(t *testing.T) {
	// Not parallel: the state root and the process's role are set here.
	t.Setenv(execution.AgentRoleVariable, "")
	configPath, records := addressProject(t, "both")

	code, answer, stderr := runAddress(t, configPath)
	if code != 0 || answer.Serving || !strings.Contains(answer.Why, "no dashboard the product's supervisor started is serving it") {
		t.Fatalf("before any start: %d %+v %s", code, answer, stderr)
	}

	at := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	first := strings.Repeat("a1", 32)
	lease, startID := startServing(t, records, 41001, first, at)
	code, answer, stderr = runAddress(t, configPath)
	if code != 0 || !answer.Serving || answer.Port != 41001 || answer.Secret != first || answer.Build != "build-a1a1" || !answer.StartedAt.Equal(at) || !answer.Ready || answer.Product != "yoyodyne" {
		t.Fatalf("serving: %d %+v %s", code, answer, stderr)
	}

	// A restart publishes its own secret over the first, and the address gives
	// the later start's port and secret; the first secret is given out no more.
	second := strings.Repeat("b2", 32)
	laterLease, _ := startServing(t, records, 41002, second, at.Add(time.Minute))
	if err := records.Unregister(lease, startID); err != nil {
		t.Fatal(err)
	}
	defer laterLease.Release()
	code, answer, _ = runAddress(t, configPath)
	if code != 0 || answer.Port != 41002 || answer.Secret != second {
		t.Fatalf("after a restart: %d %+v", code, answer)
	}

	// Without --json the secret is not printed; where it is kept is.
	var stdout, errs bytes.Buffer
	if code := RunContext(context.Background(), []string{"dashboard", "address", "--config", configPath}, &stdout, &errs, "test"); code != 0 || strings.Contains(stdout.String(), second) || !strings.Contains(stdout.String(), records.MachineSecretPath()) {
		t.Fatalf("plain answer: %d %q %q", code, stdout.String(), errs.String())
	}
}

func TestDashboardAddressSaysWhyAFactoryServingItsOwnPageAloneIsNotServing(t *testing.T) {
	t.Setenv(execution.AgentRoleVariable, "")
	configPath, _ := addressProject(t, "own")
	code, answer, stderr := runAddress(t, configPath)
	if code != 0 || answer.Serving || answer.Secret != "" || !strings.Contains(answer.Why, `services.dashboard.serve is "own"`) {
		t.Fatalf("own: %d %+v %s", code, answer, stderr)
	}
}

// An unstated serve is named as the default it is, and never as a choice the
// project made: with no director it says the director does not run the one
// dashboard, and with the director running it says machine is the default
// and that the supervisor has not yet started a dashboard serving it.
func TestDashboardAddressNamesAnUnstatedServeAsTheDefault(t *testing.T) {
	t.Setenv(execution.AgentRoleVariable, "")
	previous := config.OneDashboardRuns
	t.Cleanup(func() { config.OneDashboardRuns = previous })
	for _, tc := range []struct {
		director bool
		want     string
	}{
		{director: false, want: "services.dashboard.serve is not stated, and the director does not run the one dashboard for this machine home"},
		{director: true, want: "services.dashboard.serve is not stated, so it is machine by default while the director runs the one dashboard"},
	} {
		config.OneDashboardRuns = func() bool { return tc.director }
		configPath, _ := addressProject(t, "")
		code, answer, stderr := runAddress(t, configPath)
		if code != 0 || answer.Serving || !strings.Contains(answer.Why, tc.want) || strings.Contains(answer.Why, `serve is ""`) || strings.Contains(answer.Why, `serve is "own"`) {
			t.Fatalf("director %t: %d %+v %s", tc.director, code, answer, stderr)
		}
	}
}

func TestDashboardAddressIsRefusedToARolesProcess(t *testing.T) {
	t.Setenv(execution.AgentRoleVariable, string(domain.RoleDeveloper))
	configPath, records := addressProject(t, "machine")
	lease, _ := startServing(t, records, 41003, strings.Repeat("c3", 32), time.Now().UTC())
	defer lease.Release()
	var stdout, stderr bytes.Buffer
	code := RunContext(context.Background(), []string{"dashboard", "address", "--config", configPath, "--json"}, &stdout, &stderr, "test")
	if code != 1 || strings.Contains(stdout.String(), "c3c3") || !strings.Contains(stderr.String(), "yoyo dashboard address is refused from a process the harness launched for the developer") {
		t.Fatalf("a role's process: %d %q %q", code, stdout.String(), stderr.String())
	}
}

// An act through the one dashboard is recorded on the factory's own record of
// the operator's hand steps, naming the person, the namespace and the one
// dashboard; one on the dashboard's own port is left to the verb's own record.
func TestAnActThroughTheOneDashboardIsRecordedAsThePersons(t *testing.T) {
	t.Setenv(execution.AgentRoleVariable, "")
	configPath, _ := addressProject(t, "both")
	var stderr bytes.Buffer
	own := dashboard.WithActing(context.Background(), dashboard.Acting{Person: "mason", Namespace: config.NamespaceDashboardToken})
	noteActThroughMachine(own, configPath, &stderr, intervention.KindApprove, "document document-4.1", "approved document document-4.1")
	through := dashboard.WithActing(context.Background(), dashboard.Acting{Person: "mason", Namespace: config.NamespaceDashboardToken, ThroughMachine: true})
	noteActThroughMachine(through, configPath, &stderr, intervention.KindApprove, "document document-4.1", "approved document document-4.1")
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		t.Fatal(err)
	}
	store, err := interventionStoreOf(resolved)
	if err != nil {
		t.Fatal(err)
	}
	events, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want the one act through the one dashboard", events)
	}
	event := events[0]
	if event.By != "mason" || event.Via != dashboard.ThroughMachine || event.Kind != intervention.KindApprove ||
		!strings.Contains(event.Said, "as mason, known by the dashboard_token namespace, through the one dashboard") {
		t.Fatalf("event = %+v", event)
	}
}
