package chat

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repositoryread"
)

// heldEvidence answers the evidence checks from what it holds.
type heldEvidence struct {
	checks, tests, alreadyTrue []string
}

func (h heldEvidence) DeclaredChecks() ([]string, error) { return h.checks, nil }

func (h heldEvidence) InTrackedFile(_ context.Context, text string) (bool, error) {
	return slices.Contains(h.tests, text), nil
}

func (h heldEvidence) AlreadyTrueNames(context.Context, artifact.Artifact, string, string, string) ([]string, error) {
	return h.alreadyTrue, nil
}

// evidenced is a revision of the lending design in wording alone, carrying
// these evidence changes.
func evidenced(changes ...artifact.EvidenceChange) artifact.Write {
	write := rewording(artifact.OutcomeWordingOnly, "")
	write.Impact, write.Evidence = nil, changes
	return write
}

func checkEntry(names, test string) artifact.EvidenceChange {
	return artifact.EvidenceChange{EvidenceEntry: artifact.EvidenceEntry{Name: "loan length", Passage: "p0.1", Kind: artifact.EvidenceCheck, Names: names, Test: test}}
}

// lendingWithEvidence names one entry for the design's passage and returns the
// landings of a target branch holding it.
func lendingWithEvidence(t *testing.T, store artifact.Store, repository string, entry artifact.EvidenceEntry) *fakeLandings {
	t.Helper()
	body := settlingBody
	if _, err := store.Amend(domain.RoleArchitect, "lending", artifact.Amendment{Body: &body, Reason: "name its evidence", Evidence: []artifact.EvidenceChange{{EvidenceEntry: entry}}}, fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(repository, "docs/designs/lending.md"))
	if err != nil {
		t.Fatal(err)
	}
	return &fakeLandings{commit: landedCommit, target: map[string]string{"docs/designs/lending.md": string(content)}}
}

func TestEvidenceNamingACheckOrATestNobodyHoldsIsHandedBack(t *testing.T) {
	t.Parallel()

	facts := heldEvidence{checks: []string{"make test"}, tests: []string{"TestALoanIsAFortnight"}}
	for name, test := range map[string]struct {
		facts EvidenceFacts
		entry artifact.EvidenceChange
		says  string
	}{
		"a declared check and its test": {facts, checkEntry("make test", "TestALoanIsAFortnight"), ""},
		"a check nobody declares":       {facts, checkEntry("make tests", ""), `names the check "make tests", which the project's configuration does not declare for its main branch; it declares make test`},
		"a test in no tracked file":     {facts, checkEntry("make test", "TestNobodyWrote"), `names the test "TestNobodyWrote", which appears in no file Git tracks on the main branch`},
		"nothing to check it against":   {nil, checkEntry("make test", ""), "could not be checked"},
	} {
		session := settlingSession(t)
		session.options.Evidence = test.facts
		err := session.refuseWrites(context.Background(), []artifact.Write{evidenced(test.entry)})
		if test.says == "" && err != nil || test.says != "" && (err == nil || !strings.Contains(err.Error(), test.says)) {
			t.Errorf("%s: %v, want %q", name, err, test.says)
		}
	}
}

// An already-true outcome leaves the header once a later revision lands, so
// what it names is read from the document's history.
func TestEvidenceAnEarlierAlreadyTrueOutcomeNamesIsNotTakenAway(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		named []string
		says  string
	}{
		"still named":    {[]string{"loan length"}, `evidence removes "loan length", which the "already-true" outcome of passage p0.1 still names`},
		"named no more":  {nil, ""},
		"another's name": {[]string{"loan notice"}, ""},
	} {
		options, repository := documentOptions(t, &fakeBackend{})
		options.Role, options.Agent = domain.RoleArchitect, "architect"
		store := options.Documents.(artifact.Store)
		openEdit(t, store)
		options.DocumentLandings = lendingWithEvidence(t, store, repository, checkEntry("make test", "").EvidenceEntry)
		options.Evidence = heldEvidence{checks: []string{"make test"}, alreadyTrue: test.named}
		session := openTestSession(t, options)
		write := evidenced(artifact.EvidenceChange{EvidenceEntry: artifact.EvidenceEntry{Name: "loan length"}, Remove: true})
		err := session.refuseWrites(context.Background(), []artifact.Write{write})
		if test.says == "" && err != nil || test.says != "" && (err == nil || !strings.Contains(err.Error(), test.says)) {
			t.Errorf("%s: %v, want %q", name, err, test.says)
		}
	}
}

func TestTheCardSaysWhatEvidenceARevisionNames(t *testing.T) {
	t.Parallel()

	session := settlingSession(t)
	session.options.Evidence = heldEvidence{checks: []string{"make test"}, tests: []string{"TestALoanIsAFortnight"}}
	writeJoined(t, session, evidenced(checkEntry("make test", "TestALoanIsAFortnight")))
	if shown := strings.Join(session.Writes()[0].body(), "\n"); !strings.Contains(shown, "evidence added for passage p0.1: loan length, the check make test, for the test TestALoanIsAFortnight") {
		t.Fatalf("the card shows\n%s", shown)
	}
}

// keptResults keeps what it is handed.
type keptResults struct{ results []doccheck.EvidenceResult }

func (k *keptResults) AppendEvidence(result doccheck.EvidenceResult) error {
	k.results = append(k.results, result)
	return nil
}

var readRecordedAs = regexp.MustCompile(`The harness recorded this as (\S+), which`)

// A role is told the identifier of each read made for it, and an observation
// rests on one. An observation by a role the entry does not name, or resting on
// a read the harness did not record, is refused and nothing is kept.
func TestARoleRecordsWhatItObservedOnlyOnAReadTheHarnessMade(t *testing.T) {
	t.Parallel()

	const asked = "Reading it.\n\n" + repositoryread.Fence + "\n" + `{"requests":[{"action":"read","path":"forge.yaml","why":"the loan length"}]}` + "\n```"
	observe := func(entry, read string) string {
		return trackerReply("Recording it.", `{"action":"observed","document":"lending","entry":"`+entry+`","decision":"failed","read":"`+read+`","reason":"the file says a month"}`)
	}
	for name, test := range map[string]struct {
		reader      domain.AgentRole
		entry, read string
		says        string
	}{
		"its own entry on its own read": {domain.RoleDevelopmentManager, "forge length", "", ""},
		"another role's entry":          {domain.RoleArchitect, "forge length", "", "is read by the architect, and you are the development manager"},
		"a read nobody made":            {domain.RoleDevelopmentManager, "forge length", "t900.1", `recorded no read "t900.1" for you in this conversation`},
		"an entry not in the document":  {domain.RoleDevelopmentManager, "forge colour", "", `names no evidence called "forge colour"`},
	} {
		provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: asked}, {SessionID: "session-1", FinalText: "Read."}}}
		options, repository := documentOptions(t, provider)
		store := options.Documents.(artifact.Store)
		openEdit(t, store)
		options.DocumentLandings = lendingWithEvidence(t, store, repository, artifact.EvidenceEntry{Name: "forge length", Passage: "p0.1", Kind: artifact.EvidenceOutside, Names: "the forge's loan setting", Reader: test.reader})
		options.Role, options.Agent = domain.RoleDevelopmentManager, "development-manager"
		options.Tracker = &fakeTracker{items: map[string]beads.WorkItem{}}
		options.RepositoryReader = &fakeRepositoryReader{results: []repositoryread.Result{{Action: repositoryread.ActionRead, Path: "forge.yaml", Commit: landedCommit, Content: "loan: month\n", Size: 12}}}
		kept := &keptResults{}
		options.EvidenceResults = kept
		session := openTestSession(t, options)
		if _, err := session.Send(context.Background(), "Look at the forge."); err != nil {
			t.Fatal(err)
		}
		told := readRecordedAs.FindStringSubmatch(provider.requests[1].Prompt)
		if told == nil {
			t.Fatalf("%s: the role is not told the read's identifier:\n%s", name, provider.requests[1].Prompt)
		}
		read := test.read
		if read == "" {
			read = told[1]
		}
		provider.results = append(provider.results, backendapi.RunResult{SessionID: "session-1", FinalText: observe(test.entry, read)}, backendapi.RunResult{SessionID: "session-1", FinalText: "Done."})
		reply, err := session.Send(context.Background(), "Record it.")
		if err != nil || len(reply.Actions) != 1 {
			t.Fatalf("%s: %+v, %v", name, reply.Actions, err)
		}
		outcome := reply.Actions[0]
		if test.says != "" {
			if outcome.Applied || len(kept.results) != 0 || !strings.Contains(outcome.Failure, test.says) {
				t.Errorf("%s: %+v, kept %+v, want %q", name, outcome, kept.results, test.says)
			}
			continue
		}
		if !outcome.Applied || len(kept.results) != 1 {
			t.Fatalf("%s: %+v, kept %+v", name, outcome, kept.results)
		}
		if got := kept.results[0]; got.Held || got.Read != read || got.Role != domain.RoleDevelopmentManager || got.Passage != "p0.1" || got.Revision != 2 || got.Commit != landedCommit || got.Words != "the file says a month" {
			t.Errorf("%s: kept %+v", name, got)
		}
	}
}
