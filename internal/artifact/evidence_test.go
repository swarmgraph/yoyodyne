package artifact

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const evidenceHeader = "evidence:\n" +
	"    - name: lending check\n" +
	"      passage: p1.1\n" +
	"      kind: check\n" +
	"      names: make race\n" +
	"      test: TestLending\n" +
	"    - name: reads well\n" +
	"      passage: p1.1\n" +
	"      kind: judgment\n" +
	"      names: Whether the notice reads clearly\n" +
	"    - name: forge limit\n" +
	"      passage: p0.2\n" +
	"      kind: outside\n" +
	"      names: The forge\n" +
	"      reader: development-manager\n"

var wantEvidence = []EvidenceEntry{
	{Name: "lending check", Passage: "p1.1", Kind: EvidenceCheck, Names: "make race", Test: "TestLending"},
	{Name: "reads well", Passage: "p1.1", Kind: EvidenceJudgment, Names: "Whether the notice reads clearly"},
	{Name: "forge limit", Passage: "p0.2", Kind: EvidenceOutside, Names: "The forge", Reader: domain.RoleDevelopmentManager},
}

func requireEvidence(t *testing.T, content string) {
	t.Helper()
	recorded, err := ParseDocument([]byte(content))
	if err != nil || !reflect.DeepEqual(recorded.Evidence, wantEvidence) || !strings.Contains(content, evidenceHeader) {
		t.Fatalf("evidence changed: %+v, %v\n%s", recorded.Evidence, err, content)
	}
}

// Evidence in a header is written back exactly as read by each write that
// rewrites the header, whether or not it changes the text.
func TestAHeadersEvidenceIsReadAndWrittenBackUnchanged(t *testing.T) {
	t.Parallel()

	reworded := "# Lending\n\nOther words.\n"
	built := BuiltProposed
	for name, change := range map[string]func(Store) error{
		"a revision of the text": func(store Store) error {
			_, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Body: &reworded, Reason: "reworded"}, moment())
			return err
		},
		"a revision of the header": func(store Store) error {
			_, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Built: &built, Reason: "placed"}, moment())
			return err
		},
		"an approval": func(store Store) error {
			_, err := store.Approve("lending", "approved in conversation", moment())
			return err
		},
		"a retire": func(store Store) error {
			_, err := store.Retire(domain.RoleArchitect, "lending", "replaced", moment())
			return err
		},
	} {
		store, _ := outcomesStore(t, evidenceHeader+outcomesShortForm)
		if err := change(store); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		requireEvidence(t, readFile(t, store, loadLending(t, store).Path))
	}

	store, _ := outcomesStore(t, evidenceHeader+outcomesShortForm)
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, Write{Action: WriteRevise, ID: "lending", Body: outcomesBody, Built: BuiltProposed, Reason: "placed"},
		Policy{Designs: domain.ApprovalAutomatic}, "confirmed by the harness", moment())
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v", ok, err)
	}
	requireEvidence(t, confirmed.Content)
}

func TestEvidenceAHeaderMayNotCarryIsRefused(t *testing.T) {
	t.Parallel()

	entry := EvidenceEntry{Name: "lending check", Passage: "p1.1", Kind: EvidenceCheck, Names: "make race"}
	with := func(change func(*EvidenceEntry)) []EvidenceEntry {
		changed := entry
		change(&changed)
		return []EvidenceEntry{changed}
	}
	many := func(count, passages int) []EvidenceEntry {
		var entries []EvidenceEntry
		for i := range count {
			each := entry
			each.Name, each.Passage = fmt.Sprint("check ", i), fmt.Sprintf("p1.%d", i%passages)
			entries = append(entries, each)
		}
		return entries
	}
	for _, each := range []struct {
		entries []EvidenceEntry
		want    string
	}{
		{many(MaxEvidence, MaxEvidence/MaxPassageEvidence), ""},
		{many(MaxEvidence+1, MaxEvidence), "evidence has 101 entries, limit is 100"},
		{many(MaxPassageEvidence+1, 1), "one more than the 10 entries"},
		{[]EvidenceEntry{entry, entry}, "is used twice"},
		{with(func(e *EvidenceEntry) { e.Name = " " }), "name is required"},
		{with(func(e *EvidenceEntry) { e.Names = "" }), "names is required"},
		{with(func(e *EvidenceEntry) { e.Passage = "goals/1" }), "passage \"goals/1\" must be p"},
		{with(func(e *EvidenceEntry) { e.Kind = "review" }), "kind \"review\" must be one of"},
		{with(func(e *EvidenceEntry) { e.Names = strings.Repeat("x", MaxReasonBytes+1) }), "names is 1025 bytes, limit is 1024"},
		{with(func(e *EvidenceEntry) { e.Kind = EvidenceOutside }), "reader is required for outside evidence"},
		{with(func(e *EvidenceEntry) { e.Kind, e.Test = EvidenceJudgment, "TestLending" }), "test is only for a check"},
	} {
		problems := Artifact{Evidence: each.entries}.evidenceProblems()
		if each.want == "" && len(problems) != 0 || each.want != "" && (len(problems) != 1 || !strings.Contains(problems[0].Error(), each.want)) {
			t.Errorf("problems = %v, want %q", problems, each.want)
		}
	}
}

// No role can name evidence yet, so a block that tries is refused, not dropped.
func TestADocumentBlockThatNamesEvidenceIsRefused(t *testing.T) {
	t.Parallel()

	reply := WriteFence + "\n" + `{"documents":[{"action":"revise","id":"lending","body":"# Lending\n","reason":"r","evidence":[{"name":"a","passage":"p1.1","kind":"check","names":"make race"}]}]}` + "\n```"
	if _, _, err := ExtractWrites(reply); err == nil || !strings.Contains(err.Error(), `unknown field "evidence"`) {
		t.Fatalf("a block naming evidence was not refused: %v", err)
	}
}
