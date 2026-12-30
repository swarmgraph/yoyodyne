package maincheck_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

const lendingPassage = "Lending goals (goals), under “Goals”: “A tool is lent for three weeks.”"

// The one report of a failure names each agreed passage a failing check is
// evidence for, asked for the checks that failed at the commit they failed on.
func TestTheReportOfAFailureNamesTheAgreedPassagesItBreaks(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.git.head = brokenCommit
	f.check.Commands = []string{"make vet", "make race"}
	f.checks.results = []checks.Result{passing("make vet"), failing("make race", "something broke\n")}
	f.check.Passages = func(_ context.Context, commit string, failed []string) ([]string, error) {
		if commit != brokenCommit || !slices.Equal(failed, []string{"make race"}) {
			t.Errorf("asked for %q at %s", failed, commit)
		}
		return []string{lendingPassage, "another"}, nil
	}
	f.look(t)
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 || filed[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v, %v; want the one critical report", filed, err)
	}
	if want := "What failed is the evidence for these agreed passages, which the product now breaks: " + lendingPassage + "; another."; !strings.Contains(filed[0].Message, want) {
		t.Errorf("the report does not say %q:\n%s", want, filed[0].Message)
	}
}

func TestTheReportOfAForgeFailureNamesTheAgreedPassagesItBreaks(t *testing.T) {
	f, reader := newForgeFixture(t)
	f.git.head = brokenCommit
	at := f.now.Add(-20 * time.Minute)
	reader.checks[brokenCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckFailed, at), forgeCheck("test", publish.CheckPassed, at)}
	f.check.Passages = func(_ context.Context, _ string, failed []string) ([]string, error) {
		return []string{lendingPassage + strings.Join(failed, ",")}, errors.New("the header of docs/a.md: bad")
	}
	f.lookForge(t)
	filed, _ := f.reports.List()
	if len(filed) != 1 {
		t.Fatalf("reports = %+v; want one", filed)
	}
	for _, want := range []string{lendingPassage + "race.", "could not all be read: the header of docs/a.md: bad."} {
		if !strings.Contains(filed[0].Message, want) {
			t.Errorf("the report does not say %q:\n%s", want, filed[0].Message)
		}
	}
}

// Neither many passages nor many failing tests push the passages out of the
// report, and those left out are counted.
func TestAReportWithMuchToSayStillNamesThePassages(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.git.head = brokenCommit
	f.check.Commands, f.checks.results = nil, nil
	for check := range 6 {
		output := ""
		for test := range 20 {
			output += fmt.Sprintf("--- FAIL: TestAQueue%s%d (0.01s)\n", strings.Repeat("Long", 15), test)
		}
		command := fmt.Sprintf("make check%d", check)
		f.check.Commands = append(f.check.Commands, command)
		f.checks.results = append(f.checks.results, failing(command, output))
	}
	f.check.Passages = func(context.Context, string, []string) ([]string, error) {
		return slices.Repeat([]string{lendingPassage}, 40), nil
	}
	f.look(t)
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 || !strings.Contains(filed[0].Message, lendingPassage) || !strings.Contains(filed[0].Message, " more.") || len(filed[0].Message) > report.MaxMessageBytes {
		t.Fatalf("reports = %+v, %v", filed, err)
	}
}
