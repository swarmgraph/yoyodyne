package artifact

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const partsHome = config.DefaultParts

// partBody is a part description with every section, in order, each with a
// line under it.
func partBody(sections ...string) string {
	if len(sections) == 0 {
		sections = PartSections()
	}
	var body strings.Builder
	body.WriteString("\n# The merge queue\n")
	for _, section := range sections {
		body.WriteString("\n## " + section + "\n\nWhat is true of it now.\n")
	}
	return body.String()
}

func partStore(t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	store.Homes = append(store.Homes, partsHome)
	store.KindHomes = map[Kind]string{KindPart: partsHome, KindDesign: designsHome}
	return store
}

// A part description with its six sections in order loads as a document of
// the part kind, owned by the architect and governed as her designs are, and
// it need not trace to the brief.
func TestAPartDescriptionWithItsSixSectionsLoads(t *testing.T) {
	t.Parallel()

	store := partStore(t)
	write(t, store, partsHome+"/merge-queue.md", withHeader(document("merge-queue", "part", "The merge queue", nil, "active"), []string{"internal/orchestrator"}, "")+partBody())
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 0 || len(set.ReferenceProblems) != 0 {
		t.Fatalf("problems = %v, reference problems = %v", set.Problems, set.ReferenceProblems)
	}
	loaded, found := set.Find("merge-queue")
	if !found || loaded.Kind != KindPart || strings.Join(loaded.Covers, ",") != "internal/orchestrator" {
		t.Fatalf("loaded = %#v, found = %v", loaded, found)
	}
	if owner, placed := Owner(KindPart); !placed || owner != domain.RoleArchitect {
		t.Fatalf("Owner(part) = %q, %v", owner, placed)
	}
	if setting, _, governed := (Policy{}).Setting(KindPart); !governed || setting != "approvals.designs" {
		t.Fatalf("Setting(part) = %q, %v", setting, governed)
	}
	if err := Authorize(domain.RoleDeveloper, KindPart); err == nil {
		t.Fatal("Authorize(developer, part) = nil; a developer corrects one in a reviewed change, never through the write action")
	}
}

// A part description missing a section, with its sections out of order, or
// over the size limit is refused by the document check, which is the set's own
// list of files it could not read, naming what is wrong.
func TestAPartDescriptionMissingASectionOrTooLargeIsRefused(t *testing.T) {
	t.Parallel()

	sections := PartSections()
	oversized := partBody() + "\n" + strings.Repeat("x", MaxPartBytes) + "\n"
	cases := []struct {
		name   string
		body   string
		reason string
	}{
		{"missing", partBody(sections[0], sections[1], sections[2], sections[3], sections[4]), `no section "Known traps"`},
		{"out of order", partBody(sections[1], sections[0], sections[2], sections[3], sections[4], sections[5]), `section "Rules that must hold" comes after`},
		{"too large", oversized, "limit is 16384"},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store := partStore(t)
			write(t, store, partsHome+"/merge-queue.md", document("merge-queue", "part", "The merge queue", nil, "active")+test.body)
			set, err := store.Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if _, found := set.Find("merge-queue"); found {
				t.Fatal("a part description that breaks its contract was loaded")
			}
			if len(set.Problems) != 1 || !strings.Contains(set.Problems[0].Reason, test.reason) {
				t.Fatalf("problems = %v, want one naming %q", set.Problems, test.reason)
			}
		})
	}
}

// Headings are matched by their words, whatever their level, case, or closing
// full stop, and other headings may stand between them.
func TestPartSectionsAreMatchedByTheirWords(t *testing.T) {
	t.Parallel()

	body := "\n# Part\n\n### what the part does.\n\nText.\n\n## Rules that must hold\n\n### A rule of its own\n\n## What it connects to\n\n## Where its code is\n\n```\n## Known traps\n```\n\n## How to test it\n\n## Known Traps\n"
	if err := PartProblems(body); err != nil {
		t.Fatalf("PartProblems() = %v", err)
	}
	if err := PartProblems("\n# Part\n\n```\n## Known traps\n```\n"); err == nil || !strings.Contains(err.Error(), `no section "Known traps"`) {
		t.Fatalf("a heading inside fenced code counted as a section: %v", err)
	}
}

// The write action refuses a part description that breaks its contract, at
// creation and at amendment, so the architect is told before anything lands.
func TestWritingAPartDescriptionHoldsItToItsSections(t *testing.T) {
	t.Parallel()

	store := partStore(t)
	draft := Draft{ID: "merge-queue", Kind: KindPart, Title: "The merge queue", Covers: []string{"internal/orchestrator"}, Directory: partsHome, Body: partBody(PartSections()[:5]...), Reason: "describe the part"}
	if _, err := store.Create(domain.RoleArchitect, draft, moment()); err == nil || !strings.Contains(err.Error(), "Known traps") {
		t.Fatalf("Create() error = %v, want the missing section named", err)
	}
	draft.Body = partBody()
	if _, err := store.Create(domain.RoleArchitect, draft, moment()); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	shorter := partBody(PartSections()[1:]...)
	if _, err := store.Amend(domain.RoleArchitect, "merge-queue", Amendment{Body: &shorter, Reason: "drop a section"}, moment()); err == nil || !strings.Contains(err.Error(), "What the part does") {
		t.Fatalf("Amend() error = %v, want the missing section named", err)
	}
	section := "Nothing surprising."
	if _, err := store.Amend(domain.RoleArchitect, "merge-queue", Amendment{Body: &section, Section: "Known traps", Reason: "say what traps there are"}, moment()); err != nil {
		t.Fatalf("Amend() of one section error = %v", err)
	}
}
