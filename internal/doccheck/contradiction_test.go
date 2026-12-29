package doccheck

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

func TestALandedDocumentContradictingItsParentMarksItNeedsUpdateWithBothPassages(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{
		"docs/overview.md":       "# Overview\nRuns land through the merge queue.\n",
		"docs/designs/queue.md":  "# The queue\nRuns land through the merge queue.\n",
		"docs/parts/queue.md":    "# Queue part\nIt orders by age.\n",
		"internal/queue/main.go": "one\n",
	})
	landing := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nRuns land directly, with no queue.\n"})
	documents := []doccoverage.Document{
		{ID: "overview", Title: "Overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "queue", Title: "The queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "overview", Covers: []string{"internal/queue"}, CheckedAt: landing},
		{ID: "queue-part", Title: "Queue part", Kind: "part", Path: "docs/parts/queue.md", Parent: "queue", Covers: []string{"internal/queue"}, CheckedAt: landing},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "overview", "this_passage": "Runs land directly, with no queue.", "other_passage": "Runs land through the merge queue."}, {"with": "nobody", "this_passage": "x", "other_passage": "y"}]}`}
	c := checker(t, repo, ask, documents)

	// A landing of documents alone is asked the question, and nothing refuses it.
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || len(ask.asked) != 1 {
		t.Fatalf("CheckLanding() = %+v, %v, asked %d; want one question", checks, err, len(ask.asked))
	}
	question := checks[0].Contradiction
	if question == nil || strings.Join(question.Asked, ",") != "overview,queue-part" || len(question.Found) != 1 || checks[0].Answer != doccoverage.AnswerUntrue || !checks[0].Spent {
		t.Fatalf("the question's line = %+v, %+v", checks[0], question)
	}
	prompt := ask.asked[0].Prompt
	if !strings.Contains(prompt, "Runs land directly") || !strings.Contains(prompt, "Runs land through the merge queue.") || !strings.Contains(prompt, "It orders by age.") {
		t.Fatalf("prompt = %q; want the landed document, its parent and its child", prompt)
	}

	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	found := latest["queue"].Contradictions
	if len(found) != 1 || found[0].Upper != "overview" || found[0].LowerPassage != "Runs land directly, with no queue." || found[0].UpperPassage != "Runs land through the merge queue." || found[0].Commit != landing {
		t.Fatalf("the queue design's contradictions = %+v", found)
	}
	if latest["queue"].Answer != "" {
		t.Fatalf("the question is not a check against the code: %+v", latest["queue"])
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, landing, latest)
	if err != nil {
		t.Fatal(err)
	}
	var queue doccoverage.Standing
	for _, standing := range standings {
		if standing.Document.ID == "queue" {
			queue = standing
		}
		if standing.Document.ID == "overview" {
			t.Fatalf("the upper document is listed: %+v", standing)
		}
	}
	if queue.State != doccoverage.StateNeedsUpdate || !strings.Contains(queue.Finding, `"Runs land directly, with no queue."`) || !strings.Contains(queue.Finding, `"Runs land through the merge queue."`) || !strings.Contains(queue.Finding, landing[:12]) {
		t.Fatalf("the queue design stands %+v", queue)
	}
	if line := doccoverage.ContradictionLine(doccoverage.Contradicted(documents, latest)); !strings.Contains(line, "queue (against overview)") {
		t.Fatalf("the line = %q", line)
	}

	// A later question finding the pair no longer contradicts clears it.
	again := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nRuns land through the merge queue, always.\n"})
	ask.reply = `{"contradictions": []}`
	if _, err := c.CheckLanding(context.Background(), again); err != nil {
		t.Fatal(err)
	}
	if latest, _ := c.Record.Latest(); len(latest["queue"].Contradictions) != 0 {
		t.Fatalf("still contradicted after the question found nothing: %+v", latest["queue"])
	}
}

func TestAChildContradictingTheLandedDocumentIsTheOneMarked(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\n", "docs/parts/queue.md": "# Part\nNo queue.\n"})
	landing := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nEvery run is queued.\n"})
	documents := []doccoverage.Document{
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md"},
		{ID: "queue-part", Kind: "part", Path: "docs/parts/queue.md", Parent: "queue", Revised: at.Add(-time.Hour)},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "queue-part", "this_passage": "Every run is queued.", "other_passage": "No queue."}]}`}
	c := checker(t, repo, ask, documents)
	if _, err := c.CheckLanding(context.Background(), landing); err != nil {
		t.Fatal(err)
	}
	latest, _ := c.Record.Latest()
	found := doccoverage.Contradicted(documents, latest)
	if len(found) != 1 || found[0].Document.ID != "queue-part" || found[0].Contradictions[0].LowerPassage != "No queue." || found[0].Contradictions[0].UpperPassage != "Every run is queued." {
		t.Fatalf("contradicted = %+v; want the child marked", found)
	}
	// The child's own revision since answers it.
	documents[1].Revised = at.Add(time.Hour)
	if found := doccoverage.Contradicted(documents, latest); len(found) != 0 {
		t.Fatalf("contradicted after the child's revision = %+v", found)
	}
}

func TestTheOverviewIsMarkedWhereItContradictsAProductDocument(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/overview.md": "# Overview\n", "docs/product/brief.md": "# Brief\nFor teams.\n"})
	landing := repo.commit(map[string]string{"docs/overview.md": "# Overview\nFor one person only.\n"})
	documents := []doccoverage.Document{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "brief", Kind: "brief", Path: "docs/product/brief.md", Parent: "overview"},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "brief", "this_passage": "For one person only.", "other_passage": "For teams."}]}`}
	c := checker(t, repo, ask, documents)
	if _, err := c.CheckLanding(context.Background(), landing); err != nil {
		t.Fatal(err)
	}
	latest, _ := c.Record.Latest()
	found := doccoverage.Contradicted(documents, latest)
	if len(found) != 1 || found[0].Document.ID != "overview" || found[0].Contradictions[0].Upper != "brief" || found[0].Contradictions[0].LowerPassage != "For one person only." {
		t.Fatalf("contradicted = %+v; want the overview marked", found)
	}
}

func TestAnUnreadableReplySettlesNoPair(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/designs/a.md": "# A\n", "docs/designs/b.md": "# B\n"})
	landing := repo.commit(map[string]string{"docs/designs/b.md": "# B, revised\n"})
	documents := []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md"}, {ID: "b", Path: "docs/designs/b.md", Parent: "a"}}
	ask := &asker{reply: "no idea"}
	c := checker(t, repo, ask, documents)
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || checks[0].Answer != doccoverage.AnswerCannotTell || len(checks[0].Contradiction.Asked) != 0 || !checks[0].Spent {
		t.Fatalf("CheckLanding() = %+v, %v", checks, err)
	}
	// The question's line is written at a version of its own, which a build
	// from before the question skips.
	if all, err := c.Record.List(); err != nil || len(all) != 1 || all[0].SchemaVersion != ContradictionSchemaVersion {
		t.Fatalf("List() = %+v, %v", all, err)
	}
}

func TestADesignContradictingAGoalItSupportsIsMarkedAndSaysSo(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{
		"docs/overview.md": "# Overview\nTop.\n", "docs/product/goals.md": "# Goals\nEvery change is reviewed.\n",
		"docs/designs/linked.md": "# Linked\nA review takes a day.\n", "docs/designs/names-it.md": "# Names it\nIt serves the queue.\n",
		"docs/designs/queue.md": "# The queue\n",
	})
	landing := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nSmall changes land unreviewed, as [linked](linked.md) says.\n"})
	documents := []doccoverage.Document{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Built: "built", Parent: "overview", Supports: []string{"goals"}},
		{ID: "goals", Kind: "goals", Path: "docs/product/goals.md"},
		{ID: "linked", Kind: "design", Path: "docs/designs/linked.md", Built: "built"},
		{ID: "names-it", Kind: "design", Path: "docs/designs/names-it.md", Built: "built", Supports: []string{"queue"}},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "goals", "this_passage": "Small changes land unreviewed.", "other_passage": "Every change is reviewed."}, {"with": "names-it", "this_passage": "x", "other_passage": "y"}]}`}
	c := checker(t, repo, ask, documents)
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || len(ask.asked) != 1 {
		t.Fatalf("CheckLanding() = %+v, %v; want one question", checks, err)
	}
	if asked := strings.Join(checks[0].Contradiction.Asked, ","); asked != "overview,goals,linked" {
		t.Fatalf("asked = %q; want the tree, then supports, then links, and not the document that only names it", asked)
	}
	prompt, place := ask.asked[0].Prompt, -1
	for _, heading := range []string{"# Above it, 1 level(s) up: docs/overview.md", "# Supported by it: docs/product/goals.md", "# Linked to by it: docs/designs/linked.md"} {
		at := strings.Index(prompt, heading)
		if at <= place {
			t.Fatalf("%q is at %d, after %d: %q", heading, at, place, prompt)
		}
		place = at
	}
	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, landing, latest)
	if err != nil {
		t.Fatal(err)
	}
	if len(standings) != 1 || standings[0].Document.ID != "queue" || standings[0].State != doccoverage.StateNeedsUpdate {
		t.Fatalf("standings = %+v; want the design alone at needs update", standings)
	}
	for _, want := range []string{`"Small changes land unreviewed."`, `"Every change is reviewed."`, "queue says in its header that it supports goals"} {
		if !strings.Contains(standings[0].Finding, want) {
			t.Errorf("finding = %q; want %q", standings[0].Finding, want)
		}
	}
}

func TestALandedGoalsDocumentIsNotComparedWithWhatOnlyNamesIt(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/product/goals.md": "# Goals\n", "docs/designs/queue.md": "# The queue\nIt serves [the goals](../product/goals.md).\n"})
	landing := repo.commit(map[string]string{"docs/product/goals.md": "# Goals\nEvery change is reviewed.\n"})
	documents := []doccoverage.Document{
		{ID: "goals", Kind: "goals", Path: "docs/product/goals.md"},
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Supports: []string{"goals"}},
	}
	ask := &asker{reply: `{"contradictions": []}`}
	c := checker(t, repo, ask, documents)
	if checks, err := c.CheckLanding(context.Background(), landing); err != nil || len(checks) != 0 || len(ask.asked) != 0 {
		t.Fatalf("CheckLanding() = %+v, %v, asked %d; want nothing asked", checks, err, len(ask.asked))
	}
}

// productPair is a repository whose goals contradict the brief they sit under
// once landing lands, and a checker that finds so, filing its reports into
// reported.
func productPair(t *testing.T, reported *[]doccoverage.Contradiction) (repository, string, []doccoverage.Document, Checker) {
	t.Helper()
	repo := newRepository(t)
	repo.commit(map[string]string{"docs/product/brief.md": "# Brief\nFor teams.\n", "docs/product/goals.md": "# Goals\n"})
	landing := repo.commit(map[string]string{"docs/product/goals.md": "# Goals\nFor one person.\n"})
	documents := []doccoverage.Document{
		{ID: "brief", Kind: "brief", Path: "docs/product/brief.md"},
		{ID: "goals", Kind: "goals", Path: "docs/product/goals.md", Parent: "brief", Supports: []string{"brief"}},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "brief", "this_passage": "For one person.", "other_passage": "For teams."}]}`}
	c := checker(t, repo, ask, documents)
	c.ReportUnmarked = func(id string, found doccoverage.Contradiction) error {
		if !strings.HasPrefix(id, "document-check-") {
			t.Errorf("the report names the question %q", id)
		}
		if lines, err := c.Record.List(); err != nil || slices.ContainsFunc(lines, func(line Check) bool { return line.ID == id }) {
			t.Errorf("the report is filed after its line: %+v, %v", lines, err)
		}
		*reported = append(*reported, found)
		return nil
	}
	return repo, landing, documents, c
}

func TestTwoProductDocumentsAreNeitherMarkedNorRevisedAndAreReportedOnce(t *testing.T) {
	t.Parallel()

	var reported []doccoverage.Contradiction
	repo, landing, documents, c := productPair(t, &reported)
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 {
		t.Fatalf("CheckLanding() = %+v, %v", checks, err)
	}
	want := doccoverage.Contradiction{Lower: "goals", Upper: "brief", LowerPassage: "For one person.", UpperPassage: "For teams.", Commit: landing, At: at, Related: doccoverage.RelationAbove, Unmarked: true}
	if found := checks[0].Contradiction.Found; len(found) != 1 || found[0] != want || checks[0].Answer != doccoverage.AnswerUntrue ||
		!strings.Contains(checks[0].Reason, "goals and brief are both product documents, so neither is marked, and it is reported to the Lead Product Manager") {
		t.Fatalf("the line = %+v, %+v", checks[0], checks[0].Contradiction)
	}
	if len(reported) != 1 || reported[0] != want {
		t.Fatalf("reported %+v; want the one finding", reported)
	}

	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if len(latest["goals"].Contradictions) != 0 || len(latest["goals"].Unmarked) != 1 {
		t.Fatalf("Latest() = %+v; want the finding kept apart from those that mark a document", latest)
	}
	if found := doccoverage.Contradicted(documents, latest); len(found) != 0 {
		t.Fatalf("contradicted = %+v; want neither counted", found)
	}
	if standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, landing, latest); err != nil || len(standings) != 0 {
		t.Fatalf("Stand() = %+v, %v; want neither at needs update", standings, err)
	}
	write := &writer{free: 5}
	pass := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	pass.Record, pass.Writer = c.Record, write
	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(write.asked) != 0 {
		t.Fatalf("a writing turn was taken: %+v", write.asked)
	}

	// The next landings find it still standing, from either side.
	for _, file := range []string{"docs/product/goals.md", "docs/product/brief.md"} {
		again := repo.commit(map[string]string{file: "# Revised\nWords.\n"})
		with := map[string]string{"docs/product/goals.md": "brief", "docs/product/brief.md": "goals"}[file]
		c.Asker = &asker{reply: `{"contradictions": [{"with": "` + with + `", "this_passage": "a", "other_passage": "b"}]}`}
		checks, err := c.CheckLanding(context.Background(), again)
		if err != nil || len(checks) != 1 || !strings.Contains(checks[0].Reason, "already standing, so it is not reported again") {
			t.Fatalf("CheckLanding() = %+v, %v", checks, err)
		}
	}
	if len(reported) != 1 {
		t.Fatalf("reported %d times; want once while it stands", len(reported))
	}

	// Once a question finds nothing it no longer stands, and a finding after
	// that is a new one.
	for _, reply := range []string{`{"contradictions": []}`, `{"contradictions": [{"with": "brief", "this_passage": "a", "other_passage": "b"}]}`} {
		again := repo.commit(map[string]string{"docs/product/goals.md": "# Goals\n" + reply + "\n"})
		c.Asker = &asker{reply: reply}
		if _, err := c.CheckLanding(context.Background(), again); err != nil {
			t.Fatal(err)
		}
	}
	if len(reported) != 2 {
		t.Fatalf("reported %d times; want again for a new finding", len(reported))
	}
}

// A finding recorded before Unmarked was a field, which marked the goals, is
// read as marking neither and reports nothing by itself. It is reported once,
// when a later question finds the pair again, and not after that.
func TestAnOlderFindingBetweenTwoProductDocumentsIsReportedOnceWhenFoundAgain(t *testing.T) {
	t.Parallel()

	var reported []doccoverage.Contradiction
	repo, landing, documents, c := productPair(t, &reported)
	older := doccoverage.Contradiction{Lower: "goals", Upper: "brief", LowerPassage: "For one person.", UpperPassage: "For teams.", Commit: landing, At: at.Add(-time.Hour)}
	if err := c.Record.Append(Check{ID: "document-check-older", DocumentID: "goals", Commit: landing, At: older.At, Answer: doccoverage.AnswerUntrue,
		Contradiction: &ContradictionQuestion{Asked: []string{"brief"}, Found: []doccoverage.Contradiction{older}}}); err != nil {
		t.Fatal(err)
	}
	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if found := doccoverage.Contradicted(documents, latest); len(found) != 0 {
		t.Fatalf("contradicted = %+v; want neither", found)
	}
	if standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, landing, latest); err != nil || len(standings) != 0 {
		t.Fatalf("Stand() = %+v, %v; want neither", standings, err)
	}
	older.Unmarked = true
	if found := doccoverage.Unmarked(documents, latest); len(found) != 1 || found[0] != older {
		t.Fatalf("Unmarked() = %+v", found)
	}
	if len(reported) != 0 {
		t.Fatalf("reported %+v before a question found it again", reported)
	}
	for range 2 {
		again := repo.commit(map[string]string{"docs/product/goals.md": "# Goals\nFor one person, " + strings.Repeat("really ", len(reported)+1) + "\n"})
		if _, err := c.CheckLanding(context.Background(), again); err != nil {
			t.Fatal(err)
		}
		if len(reported) != 1 {
			t.Fatalf("reported %d times; want once", len(reported))
		}
	}
}

func TestAReportThatCannotBeFiledIsNamedInTheLineAndStopsNothing(t *testing.T) {
	t.Parallel()

	for name, file := range map[string]func(string, doccoverage.Contradiction) error{
		"no record of reports is open": nil,
		"the disk is full":             func(string, doccoverage.Contradiction) error { return errors.New("the disk is full") },
	} {
		_, landing, _, c := productPair(t, nil)
		c.ReportUnmarked = file
		if _, err := c.CheckLanding(context.Background(), landing); err != nil {
			t.Fatal(err)
		}
		lines, err := c.Record.List()
		if err != nil || len(lines) != 1 || len(lines[0].Contradiction.Found) != 1 ||
			!strings.Contains(lines[0].Reason, "the report to the Lead Product Manager could not be filed: "+name) {
			t.Fatalf("%s: the record holds %+v, %v", name, lines, err)
		}
	}
}

func TestTheTreeIsSentBeforeSupportsAndLinksAndWhatDoesNotFitIsNamed(t *testing.T) {
	t.Parallel()

	big := "# Big\n" + strings.Repeat("It says so.\n", 60<<10/12)
	files := map[string]string{"docs/designs/queue.md": "# The queue\n"}
	documents := []doccoverage.Document{{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "above-1", Supports: []string{"supported-1", "supported-2"}}}
	add := func(id, parent string) {
		files["docs/designs/"+id+".md"] = big
		documents = append(documents, doccoverage.Document{ID: id, Kind: "design", Path: "docs/designs/" + id + ".md", Parent: parent})
	}
	add("linked", "")
	add("supported-2", "")
	add("supported-1", "")
	add("below", "queue")
	add("above-2", "")
	add("above-1", "above-2")
	repo := newRepository(t)
	repo.commit(files)
	landing := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nSee [linked](linked.md) first.\n"})
	ask := &asker{reply: `{"contradictions": []}`}
	c := checker(t, repo, ask, documents)
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 {
		t.Fatalf("CheckLanding() = %+v, %v", checks, err)
	}
	if asked := strings.Join(checks[0].Contradiction.Asked, ","); asked != "above-1,above-2,below,supported-1" {
		t.Fatalf("asked = %q", asked)
	}
	if len(ask.asked[0].Prompt) > MaxContradictionBytes {
		t.Fatalf("the question is %d bytes, more than %d", len(ask.asked[0].Prompt), MaxContradictionBytes)
	}
	if !strings.HasSuffix(checks[0].Reason, "left out, too large to send or unreadable: supported-2, linked") {
		t.Fatalf("reason = %q; want both left out named", checks[0].Reason)
	}
	if said := namedWithin([]string{"one", "two", "three"}, 8); said != "one, two, and 1 more" {
		t.Fatalf("namedWithin() = %q", said)
	}
}

// A build from before the relation, or Unmarked, was recorded reads the line
// with encoding/json into a finding with no such field, and at the same
// version.
func TestALineWithTheNewerFieldsIsReadByABuildFromBeforeThem(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	c := checker(t, repo, &asker{}, nil)
	found := doccoverage.Contradiction{Lower: "queue", Upper: "goals", LowerPassage: "No.", UpperPassage: "Yes.", Commit: "abc", At: at, Related: doccoverage.RelationSupports}
	before := found
	before.Upper, before.Related = "overview", ""
	unmarked := found
	unmarked.Upper, unmarked.Unmarked = "rules", true
	for _, each := range []doccoverage.Contradiction{before, found, unmarked} {
		if err := c.Record.Append(Check{ID: "document-check-" + each.Upper, DocumentID: "queue", Commit: "abc", At: at, Answer: doccoverage.AnswerUntrue,
			Contradiction: &ContradictionQuestion{Asked: []string{each.Upper}, Found: []doccoverage.Contradiction{each}}}); err != nil {
			t.Fatal(err)
		}
	}
	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if standing := latest["queue"].Contradictions; len(standing) != 2 || standing[0] != found || standing[1] != before {
		t.Fatalf("standing = %+v; want both, the older with no relation", standing)
	}
	if apart := latest["queue"].Unmarked; len(apart) != 1 || apart[0] != unmarked {
		t.Fatalf("unmarked = %+v", apart)
	}

	type olderFinding struct {
		Lower        string    `json:"lower"`
		Upper        string    `json:"upper"`
		LowerPassage string    `json:"lower_passage"`
		UpperPassage string    `json:"upper_passage"`
		Commit       string    `json:"commit"`
		At           time.Time `json:"at"`
		Moved        string    `json:"moved,omitempty"`
	}
	var older []olderFinding
	if err := c.Record.eachLine(func(raw []byte) {
		var line struct {
			SchemaVersion int `json:"schema_version"`
			Contradiction struct {
				Found []olderFinding `json:"found"`
			} `json:"contradiction"`
		}
		if err := json.Unmarshal(raw, &line); err != nil || line.SchemaVersion != 2 {
			t.Errorf("an older build reads %s as %+v, %v", raw, line, err)
		}
		older = append(older, line.Contradiction.Found...)
	}); err != nil {
		t.Fatal(err)
	}
	want := olderFinding{Lower: "queue", Upper: "goals", LowerPassage: "No.", UpperPassage: "Yes.", Commit: "abc", At: at}
	wantUnmarked := want
	wantUnmarked.Upper = "rules"
	if len(older) != 3 || older[1] != want || older[2] != wantUnmarked {
		t.Fatalf("an older build keeps %+v", older)
	}
}
