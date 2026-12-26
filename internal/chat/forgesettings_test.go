package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// fakeForge answers every reading with the settings the operator's assistant
// read by hand on October 21, 2026, and counts the readings.
type fakeForge struct{ reads int }

func (f *fakeForge) RepositorySettings(_ context.Context, branch string) (publish.RepositorySettings, error) {
	f.reads++
	if branch == "" {
		branch = "main"
	}
	return publish.RepositorySettings{
		Forge: "github", Branch: branch, DefaultBranch: "main", ReadAt: time.Date(2026, 10, 21, 16, 0, 0, 0, time.UTC),
		BranchProtection: true, RequiredChecks: []string{"build"},
		Rulesets: []publish.RulesetReading{{ID: 7, Name: "main merge queue", Enforcement: "active", Rules: []string{"merge_queue", "pull_request"}}},
	}, nil
}

// A handling naming the operator for a repository setting that only asks him
// to confirm one is refused with what the harness read, and nothing is
// recorded; one asking him for a change is recorded with the setting's current
// value beside it.
func TestAHandlingNamingTheOperatorForARepositorySettingCarriesTheReading(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		reason  string
		refusal string
	}{
		{name: "confirm only", reason: "confirm that main requires GitHub's merge queue",
			refusal: "asks the operator only to confirm a repository setting"},
		{name: "a change", reason: "remove the merge_queue rule from the main merge queue ruleset so the harness can merge again"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reports := &fakeReports{}
			seedReports(t, reports, collectedReport("report-00000000000000000000000000000002", report.SeverityWarning, "main requires the merge queue", 2))
			provider := &fakeBackend{results: []backendapi.RunResult{
				{SessionID: "session-1", FinalText: trackerReply("Recording it.",
					`{"action":"handle","report":"report-00000000000000000000000000000002","needs":"operator","operator_reason":"repository-setting","reason":"`+tc.reason+`"}`)},
				{SessionID: "session-1", FinalText: "Recorded."},
				{SessionID: "session-1", FinalText: "Nothing more."},
			}}
			forge := &fakeForge{}
			options := testOptions(t, provider)
			options.Reports, options.Tracker, options.ForgeSettings = reports, &fakeTracker{}, forge
			reply, err := openTestSession(t, options).Send(context.Background(), "deal with the report")
			if err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if len(reply.Actions) != 1 {
				t.Fatalf("actions = %#v, want one", reply.Actions)
			}
			if forge.reads != 1 {
				t.Fatalf("the forge was read %d times, want once", forge.reads)
			}
			if tc.refusal != "" {
				failure := reply.Actions[0].Failure
				if reply.Actions[0].Applied || len(reports.handled) != 0 {
					t.Fatalf("handlings = %#v, want nothing recorded", reports.handled)
				}
				if !strings.Contains(failure, tc.refusal) || !strings.Contains(failure, `ruleset "main merge queue" (active)`) {
					t.Fatalf("refusal = %q, want it to say %q and carry the reading", failure, tc.refusal)
				}
				return
			}
			if !reply.Actions[0].Applied || len(reports.handled) != 1 {
				t.Fatalf("actions = %#v, handlings = %#v, want it recorded", reply.Actions, reports.handled)
			}
			recorded := reports.handled[0].Reason
			if !strings.HasPrefix(recorded, tc.reason) || !strings.Contains(recorded, "What the harness read of the repository's settings") ||
				!strings.Contains(recorded, `branch protection on main (the default branch): on, requiring the checks "build"`) {
				t.Fatalf("recorded reason = %q, want the change followed by the current settings", recorded)
			}
		})
	}
}

// A role that holds the grant asks for the settings with one block and is
// handed them as a list; the operator is told only that it read them.
func TestARoleReadsTheRepositorySettingsOnTheForge(t *testing.T) {
	t.Parallel()
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Reading the settings.\n\n" + ForgeSettingsFence + "\n{\"branch\":\"main\",\"why\":\"report 9ddf6ca6\"}\n```"},
		{SessionID: "session-1", FinalText: "Main requires the merge queue; nothing to ask the operator."},
	}}
	forge := &fakeForge{}
	options := testOptions(t, provider)
	options.ForgeSettings = forge
	reply, err := openTestSession(t, options).Send(context.Background(), "does main require the merge queue?")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.ForgeSettings) != 1 || reply.ForgeSettings[0].Problem != "" || reply.ForgeSettings[0].Branch != "main" || forge.reads != 1 {
		t.Fatalf("readings = %#v after %d reads, want one answered", reply.ForgeSettings, forge.reads)
	}
	if len(provider.requests) < 2 {
		t.Fatalf("requests = %d, want the reading handed back", len(provider.requests))
	}
	handed := provider.requests[1].Prompt
	for _, want := range []string{"# The repository's settings on the forge", "- the forge's merge queue is required on main", `requiring the checks "build"`} {
		if !strings.Contains(handed, want) {
			t.Fatalf("handed back %q, want it to contain %q", handed, want)
		}
	}
}
