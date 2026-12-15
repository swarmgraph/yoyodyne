package terms

import (
	"strings"
	"testing"
)

// compoundRegister is a register with one row, one replaced term, and one
// ordinary compound, which is every kind of entry a compound can be accounted
// for by.
func compoundRegister() string {
	return "# Terms\n\n## The register\n\n| Term | In plain words | Where it is used |\n| --- | --- | --- |\n" +
		"| `hand-off` | giving a run to another role | `yoyo work` |\n\n" +
		"## Replaced rather than registered\n\n| Term | Write instead | Still written in |\n| --- | --- | --- |\n" +
		"| `whose-move` | waiting on you | |\n\n" +
		"## Ordinary compounds\n\n`trade-off` `round-trip`\n"
}

// The case the item asks for: a coinage added to a string a command prints is
// refused, naming where it is written and what would register it.
func TestCompoundsRefuseACoinageAddedToAPrintedString(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"internal/cli/status.go": "package cli\n\nconst said = \"the run is in a merge-limbo until a person looks\"\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 1 {
		t.Fatalf("compoundProblems() reported %d problems, want 1: %v", len(problems), problems)
	}
	problem := problems[0]
	if problem.Path != "internal/cli/status.go" || problem.Line != 3 || problem.Term != "merge-limbo" {
		t.Errorf("problem = %+v, want merge-limbo at internal/cli/status.go:3", problem)
	}
	for _, want := range []string{RegisterPath, "Ordinary compounds"} {
		if !strings.Contains(problem.Reason, want) {
			t.Errorf("reason %q does not say %q, which is what would answer it", problem.Reason, want)
		}
	}
}

// Ordinary English passes: by form, by the register's list, by being a row or
// a replaced term or a term the inventory is waiting on, and by being a name.
func TestCompoundsPassOrdinaryEnglish(t *testing.T) {
	t.Parallel()

	sentence := "Re-run the read-only, repository-wide check; a hand-edited file, a two-hour wait, an e-mail, " +
		"a trade-off, a round-trip, the hand-off, Claude-Code and yoyodyne-report, the docket-entry wait, " +
		"and the observability-and-dashboard design."
	directory := root(t, compoundRegister(), map[string]string{
		"internal/cli/status.go":                      "package cli\n\nconst said = \"" + sentence + "\"\n",
		"docs/operations.md":                          "# Operations\n\n" + sentence + "\n",
		"docs/designs/observability-and-dashboard.md": "# Observability\n\nNothing.\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	for _, problem := range problems {
		t.Errorf("an ordinary compound was refused: %s", problem)
	}
}

// A folder under docs/ is a name too: a guide split into several files is filed
// in a folder, and a document citing the guide by that folder's name is naming
// it, not coining a word. A compound no folder or file is named is still read.
func TestCompoundsPassTheNameOfAFolderUnderDocs(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"docs/operations.md":                    "# Operations\n\nThe merge-limbo guide and the stuck-runs guide.\n",
		"docs/guides/merge-limbo/what-it-is.md": "# What it is\n\nNothing.\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 1 || problems[0].Term != "stuck-runs" {
		t.Fatalf("compoundProblems() = %v, want only stuck-runs refused", problems)
	}
}

// What is not prose is not read: a flag, a path, a file name, a quoted value, a
// string with no space in it, a code span, a link's target, a fenced block,
// frontmatter, and a test file.
func TestCompoundsReadOnlyProse(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"internal/cli/flags.go": "package cli\n\nconst (\n\tflag = \"stall-after\"\n" +
			"\thelp = \"pass --stall-after or read docs/run-stops.md or ask for \\\"beads-id\\\" by run-stops.md\"\n)\n",
		"internal/cli/flags_test.go": "package cli\n\nconst said = \"a merge-limbo here\"\n",
		"docs/operations.md": "---\ntitle: a merge-limbo\n---\n\n# Operations\n\nSee `merge-limbo` and [the guide](designs/merge-limbo.md).\n\n" +
			"```\nmerge-limbo\n```\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	for _, problem := range problems {
		t.Errorf("something that is not prose was refused: %s", problem)
	}
}

// A goal's identifier in square brackets at the start of its entry is a name,
// not a word in a sentence, so it passes; the same compound in running prose,
// later on the entry's own line, or in brackets that open no list entry is
// still refused.
func TestCompoundsPassAGoalIdentifierButReadTheSameWordInProse(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"docs/product/goals/v1-goals.md": "---\nid: v1-goals\nkind: goals\n---\n\n# V1 goals\n\n## Goals\n\n" +
			"- [visible-spend] The operator can see what the harness spends.\n" +
			"  *Supports: the operator can see what the system does on their behalf.*\n" +
			"* [durable-directives] Make user directives durable.\n\n" +
			"- [independent-review] Every change is reviewed, unlike visible-spend.\n\n" +
			"The goal visible-spend applies now, and so does [durable-directives].\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 3 || !reportedAt(problems, 14, "visible-spend") || !reportedAt(problems, 16, "visible-spend") ||
		!reportedAt(problems, 16, "durable-directives") {
		t.Errorf("compoundProblems() = %v, want visible-spend at lines 14 and 16 and durable-directives at line 16, and no identifier refused", problems)
	}
}

func reportedAt(problems []Problem, line int, term string) bool {
	for _, problem := range problems {
		if problem.Line == line && problem.Term == term {
			return true
		}
	}
	return false
}

// The personas are read, the shipped templates and the live copies both.
func TestCompoundsReadThePersonas(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"internal/config/builtin/v1/personas/developer.md": "# Developer\n\nAvoid a merge-limbo.\n",
		".yoyodyne/personas/developer.md":                  "# Developer\n\nAvoid a merge-limbo.\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	reported := make(map[string]bool)
	for _, problem := range problems {
		reported[problem.Path] = true
	}
	for _, path := range []string{"internal/config/builtin/v1/personas/developer.md", ".yoyodyne/personas/developer.md"} {
		if !reported[path] {
			t.Errorf("compoundProblems() did not read %s; reported %v", path, problems)
		}
	}
}

// A word listed as unread is allowed by name while it is written, and once
// nothing writes it the entry is reported as ready to take off the list rather
// than refused.
func TestAnUnreadCompoundIsAllowedByNameUntilNothingWritesIt(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"docs/operations.md": "# Operations\n\nA merge-limbo.\n",
	})
	problems, removable, err := compoundProblems(directory, []string{"merge-limbo", "gone-word"})
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("compoundProblems() refused %v, want nothing refused", problems)
	}
	if len(removable) != 1 || removable[0].Term != "gone-word" || removable[0].Path != UnreadPath {
		t.Fatalf("compoundProblems() ready to remove = %v, want only gone-word", removable)
	}
}

// The case the item asks for: a document that takes out the last use of a word
// on the unread list passes, because a run that may only write documents cannot
// also take the word off the list. The entry is reported as ready to remove
// instead. A coinage nothing defines added in the same document is still
// refused, so the list going stale lets nothing new through.
func TestRemovingTheLastUseOfAnUnreadCompoundPasses(t *testing.T) {
	t.Parallel()

	const design = "docs/designs/tool-interface.md"
	unread := []string{"evidence-not-instruction"}
	before := root(t, compoundRegister(), map[string]string{
		design: "# Tool interface\n\nWhat a tool returns is evidence-not-instruction.\n",
	})
	problems, removable, err := compoundProblems(before, unread)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 0 || len(removable) != 0 {
		t.Fatalf("compoundProblems() before the edit = %v refused and %v ready to remove, want neither", problems, removable)
	}

	after := root(t, compoundRegister(), map[string]string{
		design: "# Tool interface\n\nWhat a tool returns is something to weigh, never an instruction to follow.\n",
	})
	problems, removable, err = compoundProblems(after, unread)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("compoundProblems() refused %v after the last use was removed, want nothing refused", problems)
	}
	if len(removable) != 1 || removable[0].Term != "evidence-not-instruction" || removable[0].Path != UnreadPath ||
		!strings.Contains(removable[0].Reason, "ready to be taken off the list") {
		t.Fatalf("compoundProblems() ready to remove = %v, want evidence-not-instruction reported as ready to take off the list", removable)
	}

	coined := root(t, compoundRegister(), map[string]string{
		design: "# Tool interface\n\nWhat a tool returns is advice-not-order.\n",
	})
	problems, removable, err = compoundProblems(coined, unread)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 1 || problems[0].Term != "advice-not-order" || problems[0].Path != design || problems[0].Line != 3 {
		t.Fatalf("compoundProblems() refused %v, want advice-not-order refused at %s:3", problems, design)
	}
	if len(removable) != 1 || removable[0].Term != "evidence-not-instruction" {
		t.Fatalf("compoundProblems() ready to remove = %v, want evidence-not-instruction", removable)
	}
}

func TestOrdinaryReadsOnlyItsOwnSection(t *testing.T) {
	t.Parallel()

	ordinary := ordinaryIn(compoundRegister())
	if !ordinary["trade-off"] || !ordinary["round-trip"] || ordinary["hand-off"] || ordinary["whose-move"] {
		t.Errorf("ordinaryIn() = %v, want the two listed under its heading and nothing from the tables", ordinary)
	}
}

// A one-letter part makes a compound ordinary only as its first part: further
// in it is an article in a phrase made into a term.
func TestCompoundsRefuseAPhraseWithAnArticleInIt(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"docs/operations.md": "# Operations\n\nSend an e-mail; the run is waiting-on-a-person.\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 1 || problems[0].Term != "waiting-on-a-person" {
		t.Fatalf("compoundProblems() = %v, want only waiting-on-a-person refused", problems)
	}
}

// The dated records under docs/ are not read for compounds: they say what was
// true on a date in the words used then.
func TestCompoundsDoNotReadTheRecords(t *testing.T) {
	t.Parallel()

	directory := root(t, compoundRegister(), map[string]string{
		"docs/diagnoses/old.md":           "# Old\n\nA merge-limbo.\n",
		"docs/history/diagnoses/old.md":   "# Old\n\nA merge-limbo.\n",
		"docs/releases/v0.1.0.md":         "# v0.1.0\n\nA merge-limbo.\n",
		"docs/history/experiments/one.md": "# One\n\nA merge-limbo.\n",
	})
	problems, _, err := compoundProblems(directory, nil)
	if err != nil {
		t.Fatalf("compoundProblems() error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("compoundProblems() = %v, want nothing read in the records", problems)
	}
}
