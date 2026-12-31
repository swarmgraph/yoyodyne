package readmodel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// Status says how many documents were found wrong and how many need a review, and
// which has waited longest, in the words `yoyo document behind` prints, and says
// plainly when none is due.
func TestTheDocumentsDueLineCountsBothStatesAndNamesTheOldest(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 11, 22, 8, 0, 0, 0, time.UTC)
	standing := doccoverage.Standing{State: doccoverage.StateNeedsUpdate, CodeState: doccoverage.StateNeedsUpdate}
	oldest := DesignDocument{ID: "queue-order", State: standing.State, StandsSays: standing.StandsSays(), DueSince: since}
	due := DesignDocuments{Due: 3, NeedsUpdate: 2, NeedsReview: 1, Documents: []DesignDocument{oldest}, Oldest: &oldest}
	line := due.Line()
	for _, says := range []string{"documents due: " + doccoverage.FoundWrongSays(2) + ", " + doccoverage.NeedReviewSays(1) + ";", "2 found wrong, 1 need a review", "the longest waiting is queue-order, Behind the code (since " + since.Local().Format("Jan 2, 2006"), "`yoyo document behind`"} {
		if !strings.Contains(line, says) {
			t.Errorf("line %q does not say %q", line, says)
		}
	}
	for _, stored := range []string{"needs update", "need an update"} {
		if strings.Contains(line, stored) {
			t.Errorf("line %q says %q", line, stored)
		}
	}
	unknown := DesignDocument{ID: "lease", State: doccoverage.StateNeedsReview, StandsSays: "needs review"}
	if line := (DesignDocuments{Due: 1, NeedsReview: 1, Oldest: &unknown}).Line(); !strings.Contains(line, "with no record of when it was last true") {
		t.Errorf("line = %q", line)
	}
	if line := (DesignDocuments{Current: 2}).Line(); line != "documents due: none; all 2 that cover code are current" {
		t.Errorf("line = %q", line)
	}
}

// Code no part description covers is due a part description, so the one list
// counts it beside the documents, outside the document homes and within the
// code folders, and the status line points at the command that names it.
func TestCodeWithNoPartDescriptionIsCountedOnTheListOfDocumentsDue(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	day := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for name, content := range map[string]string{
		"internal/queue/order.go": "one\n", "internal/queue/age.go": "one\n", "internal/lease/lease.go": "one\n",
		"scripts/tool.sh": "echo\n", "docs/parts/lease.md": "the lease\n",
	} {
		full := filepath.Join(repository, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	designDocumentsGit(t, repository, day, "init", "-q", "-b", "main")
	designDocumentsGit(t, repository, day, "add", "-A")
	designDocumentsGit(t, repository, day, "commit", "-q", "-m", "start")
	checked := designDocumentsGit(t, repository, day, "rev-parse", "HEAD")

	documents := []doccoverage.Document{
		{ID: "lease", Title: "The lease", Kind: "part", Path: "docs/parts/lease.md", Covers: []string{"internal/lease"}, CheckedAt: checked, Built: "built"},
	}
	reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Documents:     func() ([]doccoverage.Document, error) { return documents, nil },
		Git:           doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		CodeFolders:   []string{"internal"},
		DocumentHomes: []string{"docs/parts"},
		Now:           func() time.Time { return day },
	})
	if err != nil {
		t.Fatalf("ReadDesignDocuments() error = %v", err)
	}
	// The two queue files are code no part description covers; the lease is
	// covered, the script is outside the code folders, and the part
	// description itself is in a document home.
	if reading.UncoveredCode != 2 || reading.Due != 0 || reading.Current != 1 {
		t.Fatalf("reading = %#v", reading)
	}
	want := "documents due: none; all 1 that cover code are current; 2 code files have no part description, which `yoyo document uncovered` lists"
	if line := reading.Line(); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	if line := (DesignDocuments{Due: 1, NeedsUpdate: 1, UncoveredCode: 1}).Line(); !strings.HasSuffix(line, "`yoyo document behind` lists them; 1 code file has no part description, which `yoyo document uncovered` names") {
		t.Fatalf("line = %q", line)
	}
}

// Status says the week's budget for document upkeep under the documents due,
// and once it is spent that the documents due wait for the next week.
func TestTheBudgetLineSaysDocumentsDueWaitOnceItIsSpent(t *testing.T) {
	t.Parallel()
	next := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	spent := DesignDocuments{Due: 4, Budget: &doccheck.Budget{LimitUSD: 20, SpentUSD: 21, NextWeek: next}}
	line := spent.BudgetLine()
	for _, says := range []string{"spent", "documents due wait until the next week begins", next.Local().Format("Mon Jan 2"), "4 document(s) due wait for it"} {
		if !strings.Contains(line, says) {
			t.Errorf("line %q does not say %q", line, says)
		}
	}
	if line := (DesignDocuments{Due: 4, Budget: &doccheck.Budget{LimitUSD: 20, SpentUSD: 5}}).BudgetLine(); !strings.Contains(line, "$15.00 left this week") || strings.Contains(line, "wait") {
		t.Errorf("line = %q", line)
	}
	if line := (DesignDocuments{BudgetProblem: "the spend log could not be read"}).BudgetLine(); line != "the spend log could not be read" {
		t.Errorf("line = %q", line)
	}
	if line := (DesignDocuments{}).BudgetLine(); line != "" {
		t.Errorf("line = %q, want nothing where the budget was not asked for", line)
	}
}

// Status says when the architect's document upkeep conversation has no place
// left for a waiting document, which stops the scheduled pass's writing but
// not its checks, and says nothing otherwise.
func TestTheUpkeepLineSaysThePassWritesNothingWhenTheConversationIsFull(t *testing.T) {
	t.Parallel()
	line := (DesignDocuments{Due: 3, UpkeepFull: true}).UpkeepLine()
	for _, says := range []string{"all 8 places for waiting documents taken", "writes no revision", "still checks the documents that need review", "3 document(s) due stay listed"} {
		if !strings.Contains(line, says) {
			t.Errorf("line %q does not say %q", line, says)
		}
	}
	if line := (DesignDocuments{Due: 3}).UpkeepLine(); line != "" {
		t.Errorf("line = %q, want nothing while there is room", line)
	}
	if line := (DesignDocuments{UpkeepProblem: "the record could not be read"}).UpkeepLine(); line != "the record could not be read" {
		t.Errorf("line = %q", line)
	}
}

// Status shows the line on checks missed where the rounds were read, what
// could not be read where they were not, and nothing where they were not
// asked for.
func TestTheMissedChecksLineIsShownWhereTheRoundsWereRead(t *testing.T) {
	t.Parallel()
	missed := doccheck.MissedChecks{Behind: 2, Rounds: 1, Checks: 5}
	if line := (DesignDocuments{MissedChecks: &missed}).MissedChecksLine(); line != missed.Line() || !strings.Contains(line, "2 documents are behind the code") {
		t.Errorf("line = %q", line)
	}
	if line := (DesignDocuments{MissedChecksProblem: "the rounds could not be read"}).MissedChecksLine(); line != "the rounds could not be read" {
		t.Errorf("line = %q", line)
	}
	if line := (DesignDocuments{}).MissedChecksLine(); line != "" {
		t.Errorf("line = %q, want nothing where the rounds were not asked for", line)
	}
}
