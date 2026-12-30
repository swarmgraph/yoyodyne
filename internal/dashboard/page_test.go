package dashboard

// These tests are the evidence for the page: its ten sections, each with an
// empty, a loading, and an error state beside its ready one, and the four
// shown only where there is something to list, rendered from the read model
// and from nothing else.
//
// The page is drawn by its own script, which a Go test cannot run. So the
// script is run under Node, against the fixtures under testdata/fixtures, by
// testdata/render.js, and what it leaves in the document is held to the renders
// under testdata/renders — one page per scenario, which a reviewer opens in a
// browser beside the stylesheet or reads as text.
//
// A machine without Node therefore fails the render test rather than skipping
// it: the page's only behavioural evidence is the comparison against those
// renders, and a run that quietly passes without making it reports a green
// suite for a page nothing drew. The one environment that skips is one that
// declares its own absence of Node in YOYODYNE_NODE_UNAVAILABLE, which nothing
// here sets and which is therefore a statement somebody made about the
// environment they built. The fixture-shape and route tests below hold either
// way.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var updateRenders = flag.Bool("update-renders", false, "rewrite the rendered pages under testdata/renders from the fixtures")

// sections are the ten the page always carries, by the id each carries in the
// shell, in the order the dashboard page design pass sets
// (docs/designs/dashboard-design.md, under "The sections, in order"): what
// waits on the operator,
// the owner summary, Running now, the runs in flight waiting, where the work
// stands, what waits on a decision, the problems, the spend, what finished,
// and the program managers.
var sections = []string{"yours", "summary", "live", "paused", "pipeline", "waiting", "factory", "spend", "throughput", "managers"}

// shownWhenPresent are the sections the page shows only where the product has
// what they list, and hides otherwise, so a page without them is the page it
// was before they existed: the open epics, shown only in epic mode, the
// reports not yet handled, the merge queues, the
// operator's interventions, the items he raised on purpose, the MCP calls, and the intake queries. Each opens hidden in its loading
// state, carries the same four states as the rest, and is left out of a
// scenario's render and matrix while it is hidden.
var shownWhenPresent = []string{"epics", "reports", "queues", "interventions", "raised", "mcp", "intake"}

// pageOrder is every section in the order the page carries them.
var pageOrder = []string{"yours", "epics", "summary", "live", "paused", "pipeline", "waiting", "factory", "reports", "queues", "spend", "throughput", "managers", "interventions", "raised", "mcp", "intake"}

// popups are the four dialogs the page opens over the sections: a grouping —
// of the pipeline listed by title, or of the attention line listed by what
// waits — one thing's card, a work item's or an attention entry's, one
// program manager instance's current lane report, and what waits on the
// operator's own approve or decline, one at a time.
var popups = []string{"grouping", "card", "report", "decide"}

// sectionStates are the states every section has, each a child the panel
// shows when its data-state names it. A pop-up has the same four, and is
// closed besides.
var sectionStates = []string{"loading", "error", "empty", "ready"}

// fixture reads one fixture as the JSON the server would have sent.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "fixtures", name+".json"))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return body
}

// strict decodes JSON refusing any field the Go type does not carry, which is
// what holds a hand-written fixture to the read model's actual shape.
func strict(t *testing.T, name string, body []byte, into any) {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		t.Fatalf("fixture %s is not the read model's shape: %v", name, err)
	}
}

// The shell carries the ten sections and the four hidden ones,
// and each of them carries its four states with the lines the script fills, so
// a section the script has not reached yet says it is reading rather than
// being blank.
func TestTheShellCarriesEverySectionEachWithItsStates(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, body := w.get("/", nil)
	for _, id := range sections {
		if !strings.Contains(body, `<section id="`+id+`" class="panel `+id+`" data-state="loading"`) {
			t.Fatalf("the shell lacks section %q opening in its loading state:\n%s", id, body)
		}
		for _, state := range sectionStates {
			if !strings.Contains(body, `class="section-`+state+`"`) {
				t.Fatalf("the shell lacks a %s state:\n%s", state, body)
			}
		}
		for _, line := range []string{"-problem", "-remedy", "-empty"} {
			if !strings.Contains(body, `id="`+id+line+`"`) {
				t.Fatalf("section %q lacks its %s line:\n%s", id, line, body)
			}
		}
	}
	for _, id := range shownWhenPresent {
		if !strings.Contains(body, `<section id="`+id+`" class="panel `+id+`" data-state="loading" aria-labelledby="`+id+`-heading" hidden>`) {
			t.Fatalf("the shell lacks section %q opening hidden in its loading state:\n%s", id, body)
		}
		for _, line := range []string{"-problem", "-remedy", "-empty"} {
			if !strings.Contains(body, `id="`+id+line+`"`) {
				t.Fatalf("section %q lacks its %s line:\n%s", id, line, body)
			}
		}
	}
	if panels := len(sections) + len(shownWhenPresent); strings.Count(body, `class="panel `) != panels {
		t.Fatalf("the shell carries %d panels, not %d:\n%s", strings.Count(body, `class="panel `), panels, body)
	}
	// The two pop-ups are dialogs, closed to begin with, each with the same four
	// states a section has and a button that closes it.
	for _, id := range popups {
		if !strings.Contains(body, `<div id="`+id+`" class="popup" role="dialog" aria-modal="true" aria-labelledby="`+id+`-heading" data-state="loading" hidden>`) {
			t.Fatalf("the shell lacks the %s pop-up, closed and a dialog:\n%s", id, body)
		}
		for _, line := range []string{"-problem", "-remedy", "-empty", "-close", "-backdrop", "-heading"} {
			if !strings.Contains(body, `id="`+id+line+`"`) {
				t.Fatalf("pop-up %q lacks its %s:\n%s", id, line, body)
			}
		}
	}
	if strings.Count(body, `class="popup"`) != len(popups) {
		t.Fatalf("the shell carries %d pop-ups, not %d:\n%s", strings.Count(body, `class="popup"`), len(popups), body)
	}
	// Closed means not shown: the stylesheet gives a pop-up a display of its
	// own, which on its own would beat the user agent's `[hidden]` rule and
	// show both dialogs over the page on load, so it holds the attribute off
	// itself — the render driver prunes by attribute and cannot see this.
	_, stylesheet := w.get("/assets/dashboard.css", nil)
	for _, rule := range []string{"[hidden] {\n  display: none !important;\n}", ".popup[hidden] {\n  display: none;\n}"} {
		if !strings.Contains(stylesheet, rule) {
			t.Fatalf("the stylesheet lacks %q, so a closed pop-up would be shown:\n%s", rule, stylesheet)
		}
	}
}

// services.dashboard.hide_summary leaves the owner summary out of the page:
// no panel, heading, or period buttons, and the other sections in the order
// they always had. Left unset, the page is the one it always was. Hiding it
// touches the page alone: /api/summary still answers the token.
func TestTheSummaryIsLeftOutOfThePageWhereTheConfigurationHidesIt(t *testing.T) {
	t.Parallel()
	// order is the panels' ids as the page carries them, first to last.
	order := func(body string) string {
		var found []string
		for _, part := range strings.Split(body, `<section id="`)[1:] {
			if id, rest, ok := strings.Cut(part, `"`); ok && strings.HasPrefix(rest, ` class="panel `) {
				found = append(found, id)
			}
		}
		return strings.Join(found, " ")
	}
	all := strings.Join(pageOrder, " ")

	shown := serve(t, stubReader{standing: standingWith("title")})
	_, body := shown.get("/", nil)
	if got := order(body); got != all {
		t.Fatalf("with the summary shown, the sections are %v, want %v", got, all)
	}
	if strings.Contains(body, "{{") || strings.Contains(body, "HideSummary") {
		t.Fatalf("the template's condition reached the page:\n%s", body)
	}

	hidden := serve(t, stubReader{standing: standingWith("title")})
	hidden.server.HideSummary(true)
	_, body = hidden.get("/", nil)
	if got, want := order(body), strings.Replace(all, " summary", "", 1); got != want {
		t.Fatalf("with the summary hidden, the sections are %v, want %v", got, want)
	}
	for _, gone := range []string{`id="summary`, ">Summary<", "summary-today", "summary-week"} {
		if strings.Contains(body, gone) {
			t.Fatalf("with the summary hidden the page still carries %q:\n%s", gone, body)
		}
	}
	if panels := len(sections) + len(shownWhenPresent) - 1; strings.Count(body, `class="panel `) != panels {
		t.Fatalf("with the summary hidden the page carries %d panels, want %d", strings.Count(body, `class="panel `), panels)
	}
	if response, body := hidden.get("/api/summary?since=today", bearer(hidden.server.Token())); response.StatusCode != http.StatusOK {
		t.Fatalf("with the summary hidden from the page, /api/summary answered %d %s", response.StatusCode, body)
	}
}

// Every fixture the page is rendered from is the read model's own shape: a
// field the model does not carry is refused, so the renders cannot drift from
// what the server actually sends.
func TestTheFixturesAreTheReadModelsShape(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(filepath.Join("testdata", "fixtures"))
	if err != nil {
		t.Fatal(err)
	}
	standings, throughputs, spends, items, reports, summaries := 0, 0, 0, 0, 0, 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		body := fixture(t, name)
		switch {
		case strings.HasPrefix(name, "standing-"):
			var standing readmodel.Standing
			strict(t, name, body, &standing)
			// A line that could be read is a list, empty rather than absent; a line
			// that could not is absent, as the server sends it, so the page's
			// handling of both is what the renders exercise. The item lists follow
			// the queue the same way, and name what the counts count.
			if standing.ObservedAt.IsZero() || (standing.RunningProblem == "") != (standing.Running != nil) || (standing.NotStartableProblem == "") != (standing.NotStartable != nil) {
				t.Fatalf("fixture %s is not a standing as the server sends one: %+v", name, standing)
			}
			if (standing.NotStartableProblem == "") != (standing.AdmittedItems != nil) || (standing.NotStartableProblem == "") != (standing.StartableItems != nil) ||
				(standing.AdmittedItems != nil && len(standing.AdmittedItems) != standing.Admitted) || (standing.StartableItems != nil && len(standing.StartableItems) != standing.Startable) {
				t.Fatalf("fixture %s names items the counts do not count: admitted %d over %d, startable %d over %d", name, standing.Admitted, len(standing.AdmittedItems), standing.Startable, len(standing.StartableItems))
			}
			// A queued change marked as a problem carries the owner and reason the
			// read model's registry gives it, so a render shows no other owner.
			for _, marked := range readmodel.MergeQueueOverdue(standing.MergeQueues) {
				if overdue := marked.QueueOverdue; overdue.Mover != marked.Mover || overdue.OwnerReason != marked.Ownership.ReasonSays() {
					t.Fatalf("fixture %s marks entry %s as %q's because %q, and the read model says %q because %q", name, marked.ID, overdue.Mover, overdue.OwnerReason, marked.Mover, marked.Ownership.ReasonSays())
				}
			}
			standings++
		case strings.HasPrefix(name, "throughput-"):
			var throughput readmodel.Throughput
			strict(t, name, body, &throughput)
			if len(throughput.Windows) != 2 || throughput.Windows[0].Label != "today" || throughput.Windows[1].Label != "last 7 days" {
				t.Fatalf("fixture %s does not carry the two windows: %+v", name, throughput)
			}
			for _, window := range throughput.Windows {
				if (throughput.RunsProblem == "") != (window.LandedItems != nil) || (window.LandedItems != nil && len(window.LandedItems) != window.Landed) {
					t.Fatalf("fixture %s names %d landed runs in %q against a count of %d", name, len(window.LandedItems), window.Label, window.Landed)
				}
			}
			throughputs++
		case strings.HasPrefix(name, "spend-"):
			var spend readmodel.Spend
			strict(t, name, body, &spend)
			// The two windows the box shows, in the order it shows them and with
			// the rolling one said to be rolling; and the month behind them,
			// which is a list where it could be read and absent where it could
			// not, as the server sends it.
			if len(spend.Windows) != 2 || spend.Windows[0].Label != "last 24 hours" || !spend.Windows[0].Rolling ||
				spend.Windows[1].Label != "last 7 days" || spend.Windows[1].Rolling {
				t.Fatalf("fixture %s does not carry the two windows: %+v", name, spend)
			}
			if (spend.Problem == "") != (spend.Days != nil) || (spend.Days != nil && len(spend.Days) != 30) {
				t.Fatalf("fixture %s names %d days beside a problem of %q", name, len(spend.Days), spend.Problem)
			}
			spends++
		case strings.HasPrefix(name, "summary-"):
			var summary readmodel.OwnerSummary
			strict(t, name, body, &summary)
			// Every answer is present, with its lines a list, and each line
			// carries the words every surface prints for it.
			for _, answer := range []readmodel.SummaryAnswer{summary.Landed, summary.Published, summary.Moving, summary.Blocked, summary.Failures, summary.Decisions, summary.Cost} {
				if answer.Heading == "" || answer.Says == "" || answer.Entries == nil {
					t.Fatalf("fixture %s carries an answer the summary never sends: %+v", name, answer)
				}
				for _, entry := range answer.Entries {
					if entry.Line == "" {
						t.Fatalf("fixture %s carries a line with no words: %+v", name, entry)
					}
				}
			}
			summaries++
		case strings.HasPrefix(name, "item-"):
			var item readmodel.WorkItem
			strict(t, name, body, &item)
			// The fixture is the item it is named for, with every field the card
			// labels present — the lists empty rather than absent — and its run
			// either carried or accounted for.
			if item.ID != strings.TrimPrefix(name, "item-") || item.ObservedAt.IsZero() || item.Labels == nil {
				t.Fatalf("fixture %s is not a work item as the server sends one: %+v", name, item)
			}
			items++
		case strings.HasPrefix(name, "report-"):
			var answer readmodel.ProgramManagerReport
			strict(t, name, body, &answer)
			// The fixture is the instance it is named for, with its lists empty
			// rather than absent, as the server sends it, and a report where the
			// instance says one was written.
			instance := answer.Instance
			if instance.Agent != strings.TrimPrefix(name, "report-") || answer.ObservedAt.IsZero() || instance.Blockers == nil || instance.Claims == nil || instance.RestartRequests == nil ||
				(answer.Report != nil) != (instance.ReportWrittenAt != nil) || (answer.Report != nil && answer.Report.Remaining == nil) {
				t.Fatalf("fixture %s is not a program manager's report as the server sends one: %+v", name, answer)
			}
			reports++
		case strings.HasPrefix(name, "accomplishment-"):
			var answer readmodel.Accomplishment
			strict(t, name, body, &answer)
			// The fixture is a reading over a range, with every list the listing
			// reads present, as the server sends one.
			if answer.From == "" || answer.To == "" || answer.Roles == nil || answer.Weeks == nil || answer.Reviews == nil || answer.ReviewOutcomes == nil || answer.Completed == nil {
				t.Fatalf("fixture %s is not what the spend accomplished as the server sends it: %+v", name, answer)
			}
		case strings.HasPrefix(name, "documents-"):
			// The Design Documents page's reading, with a tree whose every line
			// names its own page, as the server sends it.
			var answer readmodel.DesignDocuments
			strict(t, name, body, &answer)
			if answer.Commit == "" || answer.Documents == nil || answer.Held == nil || len(answer.Tree) == 0 {
				t.Fatalf("fixture %s is not the Design Documents page's reading as the server sends it: %+v", name, answer)
			}
			for _, line := range answer.Tree {
				if line.Address != readmodel.DocumentAddress(line.ID) {
					t.Fatalf("fixture %s: %s links to %q, not its own page", name, line.ID, line.Address)
				}
			}
		case name == "waiting-overlaps":
			// The changes waiting on each document and the work they overlap.
			var overlaps map[string]readmodel.WaitingOverlaps
			strict(t, name, body, &overlaps)
			for document, waiting := range overlaps {
				if waiting.Waiting == 0 || len(waiting.Work)+len(waiting.Changes) == 0 {
					t.Fatalf("fixture %s names %s, which has nothing waiting that overlaps work or says what it affects", name, document)
				}
			}
		case name == "delivery-records":
			// The records the sample documents' delivery is read from, whose shape
			// is the sample data server's own. A link names a document by its id.
			if !strings.Contains(string(body), "Serves passage: sample-goals p1.1 at revision ") {
				t.Fatalf("fixture %s links no work to the sample goals", name)
			}
		case name == "verification-records":
			// The recorded checks the sample documents' evidence is read from, each
			// run one the record would take.
			var records struct{ Runs []runstate.MainCheckRun }
			if err := json.Unmarshal(body, &records); err != nil || len(records.Runs) == 0 {
				t.Fatalf("fixture %s holds no recorded run: %v", name, err)
			}
			for _, run := range records.Runs {
				if err := run.Validate(); err != nil {
					t.Fatalf("fixture %s: %v", name, err)
				}
			}
		case strings.HasPrefix(name, "epics-"):
			// The mode and the open epics, which the scenarios put in a standing,
			// as the server sends them: the mode in status's words, and each open
			// epic with its members and progress in status's words too.
			var epics readmodel.Epics
			strict(t, name, body, &epics)
			if epics.Mode == "" || epics.ModeSays == "" || (epics.Mode == epicscope.ModeGoal) != (len(epics.Open) == 0) {
				t.Fatalf("fixture %s is not the mode as the server sends it: %+v", name, epics)
			}
			for _, open := range epics.Open {
				if open.MembersSays == "" || open.OpenMembers != open.Running+open.Ready+open.Waiting || len(open.Progress) == 0 {
					t.Fatalf("fixture %s carries an open epic the server never sends: %+v", name, open)
				}
			}
		case strings.HasPrefix(name, "stalls-"):
			// Stalls the product recorded, each beside the watch sessions whose
			// last word it carries, which `yoyo status` prints rather than the page
			// (TestYoyoStatusSaysEachStallInTheReadersZone).
			var stalls []stallSample
			strict(t, name, body, &stalls)
			if len(stalls) == 0 {
				t.Fatalf("fixture %s carries no stall", name)
			}
		default:
			t.Fatalf("fixture %s is none of a standing, a summary, a throughput, a spend, an accomplishment, an item, a report, a documents reading, the work waiting changes overlap, the records a delivery and a check are read from, the mode and its epics, or a list of stalls", name)
		}
	}
	if standings < 4 || throughputs < 3 || spends < 3 || items < 3 || reports < 3 || summaries < 3 {
		t.Fatalf("expected the standing, throughput, spend, item, report, and summary fixtures, found %d, %d, %d, %d, %d, and %d", standings, throughputs, spends, items, reports, summaries)
	}
}

// The owner summary is served to the token and to nobody else, made from the
// standing, the throughput, and the spend the dashboard already holds, for the
// period asked; a period that is not one is refused, and a reading that could
// not be had costs the answers made from it rather than the summary.
func TestServesTheOwnerSummaryToTheTokenAlone(t *testing.T) {
	t.Parallel()
	var throughput readmodel.Throughput
	strict(t, "throughput-busy", fixture(t, "throughput-busy"), &throughput)
	var spend readmodel.Spend
	strict(t, "spend-busy", fixture(t, "spend-busy"), &spend)
	w := serve(t, stubReader{standing: standingWith("title"), throughput: throughput, spend: spend})

	response, body := w.get("/api/summary?since=week", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("summary with the token: %d %s", response.StatusCode, body)
	}
	var summary readmodel.OwnerSummary
	if err := json.Unmarshal([]byte(body), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Period != readmodel.SummaryWeek || summary.Landed.Unread || summary.Cost.Unread || summary.Moving.Unread {
		t.Fatalf("the summary over the week: %+v", summary)
	}
	if response, _ := w.get("/api/summary", bearer(w.server.Token())); response.StatusCode != http.StatusOK {
		t.Fatalf("summary with no period: %d", response.StatusCode)
	}
	if response, body := w.get("/api/summary?since=yesterday", bearer(w.server.Token())); response.StatusCode != http.StatusBadRequest || strings.Contains(body, "yesterday") {
		t.Fatalf("summary for a period that is not one: %d %s", response.StatusCode, body)
	}
	if response, body := w.get("/api/summary", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "landed") {
		t.Fatalf("summary without the token: %d %s", response.StatusCode, body)
	}

	broken := serve(t, stubReader{failure: errors.New("the state root could not be resolved")})
	response, body = broken.get("/api/summary", bearer(broken.server.Token()))
	if response.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &summary) != nil || !summary.Landed.Unread || !summary.Cost.Unread || !summary.Decisions.Unread {
		t.Fatalf("summary over unreadable state: %d %s", response.StatusCode, body)
	}
}

// The throughput is served as JSON to the token and to nobody else, refused
// whole when the state cannot be read, and carries what the read model said
// about each window — including which source it could not read.
func TestServesTheThroughputToTheTokenAlone(t *testing.T) {
	t.Parallel()
	var throughput readmodel.Throughput
	strict(t, "throughput-degraded", fixture(t, "throughput-degraded"), &throughput)
	w := serve(t, stubReader{standing: standingWith("title"), throughput: throughput})

	response, body := w.get("/api/throughput", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("throughput with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{`"label":"today"`, `"label":"last 7 days"`, `"landed":4`, `"landed_items":[{"run_id"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("throughput lacks %s: %s", expected, body)
		}
	}
	if strings.Contains(body, "runs_problem") || strings.Contains(body, "cost_usd") {
		t.Fatalf("the throughput reports a problem it did not have, or a cost the spend owns: %s", body)
	}
	if response, body := w.get("/api/throughput", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "landed") {
		t.Fatalf("throughput without the token: %d %s", response.StatusCode, body)
	}
	if response, _ := w.get("/api/throughput", all(bearer(w.server.Token()), withHost("evil.test"))); response.StatusCode != http.StatusForbidden {
		t.Fatalf("throughput to a foreign host: %d", response.StatusCode)
	}
	if response, _ := w.request(http.MethodPost, "/api/throughput", bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("throughput POST: %d", response.StatusCode)
	}

	broken := serve(t, stubReader{failure: errors.New("the state root could not be resolved")})
	response, body = broken.get("/api/throughput", bearer(broken.server.Token()))
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, `"error":"the state root could not be resolved"`) || strings.Contains(body, "windows") {
		t.Fatalf("throughput over unreadable state: %d %s", response.StatusCode, body)
	}
}

// The spend is served as JSON to the token and to nobody else, refused whole
// when the state cannot be read, and carries what the read model said about
// each window and about the month behind them.
func TestServesTheSpendToTheTokenAlone(t *testing.T) {
	t.Parallel()
	var spend readmodel.Spend
	strict(t, "spend-busy", fixture(t, "spend-busy"), &spend)
	w := serve(t, stubReader{standing: standingWith("title"), spend: spend})

	response, body := w.get("/api/spend", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("spend with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{
		`"label":"last 24 hours"`, `"rolling":true`, `"label":"last 7 days"`, `"since_day":"2026-09-13"`,
		`"cost_usd":1232.58`, `"unpriced":1`, `"floor":true`, `"reaches":"2026-09-01"`,
		`"days":[{"day":"2026-09-19"`, `"reached":false`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("the spend lacks %s: %s", expected, body)
		}
	}
	if strings.Contains(body, "problem") {
		t.Fatalf("a source that was read is reported as a problem: %s", body)
	}
	if response, body := w.get("/api/spend", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "cost_usd") {
		t.Fatalf("spend without the token: %d %s", response.StatusCode, body)
	}
	if response, _ := w.get("/api/spend", all(bearer(w.server.Token()), withHost("evil.test"))); response.StatusCode != http.StatusForbidden {
		t.Fatalf("spend to a foreign host: %d", response.StatusCode)
	}
	if response, _ := w.request(http.MethodPost, "/api/spend", bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("spend POST: %d", response.StatusCode)
	}

	broken := serve(t, stubReader{failure: errors.New("the state root could not be resolved")})
	response, body = broken.get("/api/spend", bearer(broken.server.Token()))
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, `"error":"the state root could not be resolved"`) || strings.Contains(body, "windows") {
		t.Fatalf("spend over unreadable state: %d %s", response.StatusCode, body)
	}
}

// The delivery measures are served as JSON to the token and to nobody else,
// with their age, and refused whole when the state cannot be read.
func TestServesTheDeliveryMeasuresToTheTokenAlone(t *testing.T) {
	t.Parallel()
	count := 2
	delivery := readmodel.Delivery{Zone: readmodel.DeliveryZoneName, Days: []readmodel.DeliveryPeriod{{
		Label:  "2026-10-19",
		Merges: readmodel.DeliveryMerges{Count: &count},
		Tokens: readmodel.DeliveryTokens{DeliveryMeasure: readmodel.DeliveryMeasure{NotRecorded: "nothing was wired to read the usage the provider reported"}},
	}}}
	w := serve(t, stubReader{standing: standingWith("title"), delivery: delivery})

	response, body := w.get("/api/delivery", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("delivery with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{`"zone":"America/Los_Angeles"`, `"label":"2026-10-19"`, `"count":2`, `"not_recorded":"nothing was wired to read the usage the provider reported"`, `"snapshot":`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("the delivery measures lack %s: %s", expected, body)
		}
	}
	if response, body := w.get("/api/delivery", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "zone") {
		t.Fatalf("delivery without the token: %d %s", response.StatusCode, body)
	}
	if response, _ := w.request(http.MethodPost, "/api/delivery", bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("delivery POST: %d", response.StatusCode)
	}

	broken := serve(t, stubReader{failure: errors.New("the state root could not be resolved")})
	response, body = broken.get("/api/delivery", bearer(broken.server.Token()))
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, `"error":"the state root could not be resolved"`) || strings.Contains(body, "days") {
		t.Fatalf("delivery over unreadable state: %d %s", response.StatusCode, body)
	}
}

// What the spend accomplished is served as JSON to the token and to nobody
// else, with its age, and refused whole when the state cannot be read.
func TestServesWhatTheSpendAccomplishedToTheTokenAlone(t *testing.T) {
	t.Parallel()
	accomplishment := readmodel.Accomplishment{Zone: readmodel.DeliveryZoneName, From: "2026-09-28", To: "2026-10-25", Roles: []readmodel.RoleAccomplishment{{
		Role: "development-manager", CostUSD: 345, Management: true, Passes: 4,
		Outcomes: []readmodel.OutcomeShare{{Outcome: string(readmodel.PassUnblocked), Says: readmodel.PassUnblocked.Describe(), Count: 1, Share: 0.25}},
	}}}
	w := serve(t, stubReader{standing: standingWith("title"), accomplishment: accomplishment})

	response, body := w.get("/api/accomplishment", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("accomplishment with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{`"from":"2026-09-28"`, `"role":"development-manager"`, `"outcome":"unblocked-delivery"`, `"says":"unblocked delivery"`, `"share":0.25`, `"snapshot":`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("the accomplishment lacks %s: %s", expected, body)
		}
	}
	if response, body := w.get("/api/accomplishment", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "role") {
		t.Fatalf("accomplishment without the token: %d %s", response.StatusCode, body)
	}
	if response, _ := w.request(http.MethodPost, "/api/accomplishment", bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("accomplishment POST: %d", response.StatusCode)
	}

	broken := serve(t, stubReader{failure: errors.New("the state root could not be resolved")})
	response, body = broken.get("/api/accomplishment", bearer(broken.server.Token()))
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, `"error":"the state root could not be resolved"`) || strings.Contains(body, "roles") {
		t.Fatalf("accomplishment over unreadable state: %d %s", response.StatusCode, body)
	}
}

// The vocabularies the page reads are the model's own, held at compile time
// where the page's evidence is read: a refusal's kind is the queue's HoldKind
// and not a type of this package's or the model's, a run's stage is the
// model's Stage, and the ledger the throughput is priced from is the stream
// store `yoyo status --spend` prices — the same type, satisfying the same
// interface, so the page cannot be handed a second pricing.
var (
	_ backlog.HoldKind = readmodel.Refused{}.Kind
	_ readmodel.Stage  = readmodel.RunningRun{}.Stage
	_ readmodel.Mover  = readmodel.Attention{}.Mover
	_ readmodel.Ledger = (*runstate.StreamStore)(nil)
	_ readmodel.Runs   = (*runstate.Store)(nil)
)

// The movers the page names are the model's vocabulary, every one of them, in
// the model's order, and in the model's words, so the list of everything
// waiting orders its entries by the value each carries rather than by a
// reading of the sentence beside it, lists the operator's first because the
// model puts it first, and names each mover as the terminal does.
func TestTheListOfWhatWaitsOrdersByTheModelsMovers(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, script := w.get("/assets/dashboard.js", nil)
	var named []readmodel.Mover
	labels := map[readmodel.Mover]string{}
	for _, line := range strings.Split(script, "\n") {
		if !strings.Contains(line, `{ mover: "`) {
			continue
		}
		parts := strings.Split(line, `"`)
		if len(parts) < 5 {
			t.Fatalf("the script's mover line does not carry a token and a label: %q", line)
		}
		named = append(named, readmodel.Mover(parts[1]))
		labels[readmodel.Mover(parts[1])] = parts[3]
	}
	movers := readmodel.Movers()
	if len(named) != len(movers) {
		t.Fatalf("the script names %d movers, and the model's vocabulary holds %d: %v against %v", len(named), len(movers), named, movers)
	}
	for i, mover := range movers {
		if named[i] != mover {
			t.Fatalf("the script's mover %d is %q, and the model's is %q", i, named[i], mover)
		}
		if labels[mover] != mover.Possessive() {
			t.Fatalf("the script names %q as %q, and the model says %q", mover, labels[mover], mover.Possessive())
		}
	}
	// The ordering reads each entry's mover and nothing else of the entry: the
	// two sentences beside it are shown on the entry's card, never parsed.
	if !strings.Contains(script, "moverRank(entry.mover)") {
		t.Fatalf("the list of what waits does not order by each entry's mover from the model:\n%s", script)
	}
	_, ranking, found := strings.Cut(script, "function moverRank(")
	if !found {
		t.Fatalf("the script has no moverRank:\n%s", script)
	}
	ranking, _, _ = strings.Cut(ranking, "\n  }")
	if strings.Contains(ranking, "whose") || strings.Contains(ranking, "what") {
		t.Fatalf("the ordering reads the mover off the sentence beside it rather than the value the model carries:\n%s", ranking)
	}
}

// The list and card use the label supplied by the read model, which owns the
// vocabulary and its plain wording. The page keeps no second kind registry.
func TestTheEntryCardsAreHeadedByTheModelsKinds(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, script := w.get("/assets/dashboard.js", nil)
	for _, expected := range []string{`add("Kind", entry.label)`, `heading.textContent = entry.label`, `label: each.entry.label`} {
		if !strings.Contains(script, expected) {
			t.Fatalf("the list and card must read the model's label: missing %s", expected)
		}
	}
	// The card is drawn from the entries the standing carries, and from
	// nothing the page fetches: the tracker and the amendment store are never
	// read for it.
	// The sentences it shows are the ones the model titled, each work item
	// beside its title, where the model could title one.
	for _, expected := range []string{"standing.needs_human.filter", "entry.amendment", "entry.owed_step", "entry.executor", "entry.said_what", "entry.said_whose"} {
		if !strings.Contains(script, expected) {
			t.Fatalf("the script does not read %q from the standing:\n%s", expected, script)
		}
	}
	for _, forbidden := range []string{`"/api/amendments`, `"/api/attention`, `"/api/needs`} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("the script fetches an entry through %q rather than reading the standing:\n%s", forbidden, script)
		}
	}
}

// The program managers section and the report card read the instances the
// standing carries and the report the model serves, and nothing else. That
// every status the model holds has words and a colour is held by
// TestThePagesWordsCoverTheReadModelsValues.
func TestTheProgramManagersSectionReadsTheModel(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, script := w.get("/assets/dashboard.js", nil)
	for _, expected := range []string{"standing.program_managers", "standing.program_managers_problem", `"/api/program-managers/" + encodeURIComponent(agent)`, "instance.stale_says", "instance.blockers", "instance.claims", "instance.missed_pass", "miss.what"} {
		if !strings.Contains(script, expected) {
			t.Fatalf("the script does not read %q from the model:\n%s", expected, script)
		}
	}
}

// Where the work stands reads the model's own figures: the startable count
// arrives on the standing, and the script keeps no list of phases and makes
// no subtraction of one line from another to get it.
func TestThePipelineReadsTheModelsCountAndFold(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, script := w.get("/assets/dashboard.js", nil)
	// The groupings list what the model names — the admitted items, the
	// startable ones, and the landed runs — rather than assembling a list from
	// the other lines.
	for _, expected := range []string{"standing.startable", `item.kind === "stalled"`, "standing.admitted_items", "standing.startable_items", "period.landed_items", `"/api/items/" + encodeURIComponent(id)`} {
		if !strings.Contains(script, expected) {
			t.Fatalf("the script does not read %q from the model:\n%s", expected, script)
		}
	}
	for _, forbidden := range []string{`"checking"`, `"cleaning_up"`, `"completing"`, "standing.admitted -"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("the script derives what the model provides, through %q:\n%s", forbidden, script)
		}
	}
}

// nodeDecision is what to do about Node on the machine a render was asked for:
// run the script under the Node at Path, skip saying Skip, or fail saying Fail.
// Exactly one of the three is ever set. It is a value rather than three calls on
// a *testing.T so that every path is reachable from a test — the failing one
// most of all, which cannot be exercised by letting it fail for real.
type nodeDecision struct {
	Path string
	Skip string
	Fail string
}

// decideNode reads the machine the way the render test needs it read.
//
// Node being installed settles it, whatever anything declares: a declaration is
// a statement that an environment has no Node, and one that has it can draw the
// page. Node being absent is a failure unless that environment declared the
// absence itself, which is the whole of what stands between a missing tool and a
// suite that passes without ever running the page's script.
func decideNode(lookPath func(string) (string, error), getenv func(string) string) nodeDecision {
	if node, err := lookPath(NodeProgram); err == nil {
		return nodeDecision{Path: node}
	}
	if declared := strings.TrimSpace(getenv(NodeUnavailableVariable)); declared != "" {
		return nodeDecision{Skip: fmt.Sprintf(
			"%s is not on the PATH and %s says this environment deliberately has none (%q), so the page's script was not run here; the renders under testdata/renders are the last run's evidence",
			NodeProgram, NodeUnavailableVariable, declared)}
	}
	return nodeDecision{Fail: fmt.Sprintf(
		"%s is not on the PATH, so the page's script was never run and the renders under testdata/renders were never compared — this suite passing would say nothing about the page. Install %s, which %s names as a development dependency for the dashboard, or, if this environment is meant to have none, set %s to say which environment that is",
		NodeProgram, NodeProgram, NodeDocumentation, NodeUnavailableVariable)}
}

// renderer is the Node the render test runs the page's script under, or the end
// of that test one way or the other.
func renderer(t *testing.T) string {
	t.Helper()
	switch decision := decideNode(exec.LookPath, os.Getenv); {
	case decision.Path != "":
		return decision.Path
	case decision.Skip != "":
		t.Skip(decision.Skip)
	default:
		t.Fatal(decision.Fail)
	}
	return ""
}

// How the render test decides whether it can run is itself evidence, because the
// decision is what a green suite means: a machine without Node fails and says
// what to do about it, and only an environment that declares its own absence
// skips.
func TestARenderWithoutNodeFailsUnlessDeclaredUnavailable(t *testing.T) {
	t.Parallel()

	installed := func(string) (string, error) { return "/usr/local/bin/node", nil }
	absent := func(program string) (string, error) {
		return "", fmt.Errorf("exec: %q: executable file not found in $PATH", program)
	}
	nothingDeclared := func(string) string { return "" }
	declaring := func(value string) func(string) string {
		return func(name string) string {
			if name == NodeUnavailableVariable {
				return value
			}
			return ""
		}
	}

	t.Run("a machine with Node renders", func(t *testing.T) {
		t.Parallel()
		decision := decideNode(installed, nothingDeclared)
		if decision.Path != "/usr/local/bin/node" {
			t.Fatalf("decideNode() = %+v, want the Node it found", decision)
		}
	})

	// A declaration is about an environment that has no Node. One that has Node
	// anyway draws the page rather than taking the declaration's word for it,
	// which is what keeps a variable exported in a shell profile from silently
	// standing the evidence down on the machine the checks run on.
	t.Run("a machine with Node renders although it declares otherwise", func(t *testing.T) {
		t.Parallel()
		decision := decideNode(installed, declaring("an old export nobody cleared"))
		if decision.Path == "" || decision.Skip != "" {
			t.Fatalf("decideNode() = %+v, want the Node it found and no skip", decision)
		}
	})

	t.Run("a declared absence skips and quotes the declaration", func(t *testing.T) {
		t.Parallel()
		decision := decideNode(absent, declaring("this container is built without Node"))
		if decision.Skip == "" || decision.Path != "" || decision.Fail != "" {
			t.Fatalf("decideNode() = %+v, want a skip alone", decision)
		}
		for _, named := range []string{NodeUnavailableVariable, "this container is built without Node"} {
			if !strings.Contains(decision.Skip, named) {
				t.Errorf("skip = %q, want it to name %q", decision.Skip, named)
			}
		}
	})

	// An empty declaration declares nothing. A variable exported with no value
	// is the shape a half-written sandbox leaves behind, and reading it as a
	// declaration would be the silence this arrangement exists to end, reachable
	// by accident.
	t.Run("an empty declaration is no declaration", func(t *testing.T) {
		t.Parallel()
		for _, value := range []string{"", "   "} {
			decision := decideNode(absent, declaring(value))
			if decision.Fail == "" || decision.Skip != "" {
				t.Fatalf("decideNode() with %q declared = %+v, want a failure", value, decision)
			}
		}
	})

	t.Run("an undeclared absence fails and names the way out", func(t *testing.T) {
		t.Parallel()
		decision := decideNode(absent, nothingDeclared)
		if decision.Fail == "" || decision.Path != "" || decision.Skip != "" {
			t.Fatalf("decideNode() = %+v, want a failure alone", decision)
		}
		// The failure has to name the tool that is missing, the document that
		// says to install it, and the declaration that is the other way out.
		// Anything less is a red run somebody has to go and diagnose.
		for _, named := range []string{NodeProgram, NodeDocumentation, NodeUnavailableVariable} {
			if !strings.Contains(decision.Fail, named) {
				t.Errorf("failure = %q, want it to name %q", decision.Fail, named)
			}
		}
	})
}

// The page's script draws every section in every state from the fixtures, and
// what it draws is what the renders under testdata/renders hold. Each of the
// ten sections reaches each of its four states in at least one scenario, each
// section shown only where there is something to list is hidden, ready, and
// unreadable in at least one each, each
// of the three pop-ups reaches each of its four and is closed in another, the
// page reaches its own four, and no scenario sets a style or sends the token
// anywhere but as a bearer to this origin — render.js refuses both.
// openGroup is a group of the Blocked list drawn open: its folding button
// says it is expanded.
var openGroup = regexp.MustCompile(`data-fold="blocked:[^"]*" aria-expanded="true"`)

func TestThePageRendersEverySectionInEveryState(t *testing.T) {
	node := renderer(t)
	out := t.TempDir()
	if *updateRenders {
		out = filepath.Join("testdata", "renders")
	}
	command := exec.CommandContext(context.Background(), node, filepath.Join("testdata", "render.js"), "--out", out)
	// The renders carry clock times, so they are rendered in one timezone
	// whatever machine renders them.
	command.Env = append(os.Environ(), "TZ=UTC")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("render.js: %v\n%s", err, output)
	}

	var matrix map[string]struct {
		Page     string            `json:"page"`
		Sections map[string]string `json:"sections"`
		Popups   map[string]string `json:"popups"`
	}
	rendered, err := os.ReadFile(filepath.Join(out, "matrix.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rendered, &matrix); err != nil {
		t.Fatalf("matrix.json: %v\n%s", err, rendered)
	}
	reached := map[string]map[string]bool{}
	pageStates := map[string]bool{}
	for scenario, result := range matrix {
		pageStates[result.Page] = true
		for _, id := range sections {
			state, present := result.Sections[id]
			if !present {
				t.Fatalf("scenario %s says nothing about section %s", scenario, id)
			}
			if reached[id] == nil {
				reached[id] = map[string]bool{}
			}
			reached[id][state] = true
		}
		for _, id := range shownWhenPresent {
			state, present := result.Sections[id]
			if !present {
				state = "hidden"
			}
			if reached[id] == nil {
				reached[id] = map[string]bool{}
			}
			reached[id][state] = true
		}
		for _, id := range popups {
			state, present := result.Popups[id]
			if !present {
				t.Fatalf("scenario %s says nothing about the %s pop-up", scenario, id)
			}
			if reached[id] == nil {
				reached[id] = map[string]bool{}
			}
			reached[id][state] = true
		}
	}
	for _, id := range sections {
		for _, state := range sectionStates {
			if !reached[id][state] {
				t.Errorf("no scenario renders section %s in its %s state", id, state)
			}
		}
		// A section with nothing in it leaves its place for the line at the
		// foot, except Waiting on you, whose being empty is news, and the
		// summary, whose period is chosen on it.
		if hidden := reached[id]["hidden"]; hidden == (id == "yours" || id == "summary") {
			t.Errorf("section %s hidden with nothing in it in some scenario: %t", id, hidden)
		}
		// The summary alone can be left out of the page, by
		// services.dashboard.hide_summary, and one scenario serves it so.
		if absent := reached[id]["absent"]; absent != (id == "summary") {
			t.Errorf("section %s left out of the page in some scenario: %t", id, absent)
		}
	}
	// A section shown only where there is something to list is hidden, ready,
	// or unreadable; it is never shown loading or empty, because then there is
	// nothing it could say that the page does not already. Open epics is the
	// exception: it is shown while epic mode is on, is empty in its place only
	// where no epic was open in a reading now out of date, and is never unreadable, because a record of the epics that
	// cannot be read says no mode, and the section is then not shown at all.
	for _, id := range shownWhenPresent {
		reaches, never := []string{"hidden", "error", "ready"}, []string{"loading", "empty"}
		if id == "epics" {
			reaches, never = []string{"hidden", "empty", "ready"}, []string{"loading", "error"}
		}
		for _, state := range reaches {
			if !reached[id][state] {
				t.Errorf("no scenario leaves section %s %s", id, state)
			}
		}
		for _, state := range never {
			if reached[id][state] {
				t.Errorf("a scenario shows section %s %s, which it never is while shown", id, state)
			}
		}
	}
	for _, id := range popups {
		for _, state := range append([]string{"closed"}, sectionStates...) {
			if !reached[id][state] {
				t.Errorf("no scenario leaves the %s pop-up %s", id, state)
			}
		}
	}
	for _, state := range []string{"signin", "loading", "error", "ready"} {
		if !pageStates[state] {
			t.Errorf("no scenario leaves the page in its %s state", state)
		}
	}

	// The words, not just the states: what the fixtures say has to land on the
	// page as text, and a zero must never stand in for a line that could not be
	// read.
	page := func(scenario string) string {
		body, err := os.ReadFile(filepath.Join(out, scenario+".html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	for scenario, expectations := range map[string][]string{
		// A run whose clean-up was handed to the development manager is listed
		// among the leftovers of finished work, in a group that opens folded, and
		// not counted as stalled.
		"run-steps": {"Stalled (3): work that should be moving and is not", `data-fold="problems:leftover" aria-expanded="false"`, "Cleanup after finished work (1): on closed items, or cleanups handed to the development manager; none of it counts as stalled", `<span class="state-word tone-plain">cleanup after finished work</span>`, "handed to the development manager in report report-0123456789abcdef0123456789abcdef", "Next tried after ",
			"the development manager's — a clean-up of this run failed the same way on three maintenance passes in a row and was handed to her; her `retry-cleanup` has the next pass try it again"},
		"pass-failures":            {`<h2 id="factory-heading">Problems</h2>`, "Not working (1): a part of the harness is down, a task keeps failing, or a record cannot be read", `<span class="state-word tone-wrong">not working</span>`, "maintenance has failed 5 times", "Oct 4, 12:00 UTC; latest Oct 4, 12:20 UTC", "5 runs spent on it", "none admitted yet", "factory-flow program manager factory-flow-pm", "development manager resolves the cause"},
		"pass-failures-unreadable": {"product pass failures could not be read whole: permission denied"},
		// Each queued change by identifier and title, in the read model's words
		// for where it stands: a change verified but not landed, and one whose
		// landing nothing has confirmed, never read as landed.
		"queues": {
			"Merge queues",
			"Merge queue for main: 3 waiting to land; 2 left the queue",
			"Last pass: waiting — landing waits while another process lands a change on main",
			"3. Say on the run which check the stage is on (yoyodyne-ifd.230) — verified, not landed yet, in the harness's own queue",
			"4. Name the target branch in the landing line (yoyodyne-ifd.231) — uncertain whether it landed, in the harness's own queue — landing attempt 1 asked for moving main onto the candidate",
			"5. Keep the reviewer's summary on the card (yoyodyne-ifd.232) — waiting, in the harness's own queue",
			// A change handed back has left the queue: it is counted with the
			// ones that landed and listed after the ones waiting, never among them.
			"6. Say the merge queue's figures for the day (yoyodyne-ifd.226) — handed back, in the harness's own queue — sent back to its run for repair",
			"2. Name the stale program managers on the channel (yoyodyne-ifd.222) — landed, in the harness's own queue — landed on main as 4b825dc642cb, confirmed on the target",
		},
		// A queued change the read model marked as a problem, under the owner it
		// names: a stop that repeats is the development manager's, with the
		// repetition and the reason; one only a person can clear is the
		// operator's, with that reason said; and a step past its bound is the
		// development manager's with no stop to count.
		"queues-stopped": {
			"Problem, the development manager's to move: stopped the queue the same way on 3 passes in a row since 13:57 UTC; it stops because a locked checkout record names a folder that is gone; waiting on somebody finding and clearing",
			"Problem, the operator's to move, because it takes a credential or account only a person holds: stopped the queue the same way on 4 passes in a row since 13:56 UTC; it stops because the forge refused the harness's token access; waiting on the step only a person can take",
			"Problem, the development manager's to move: waiting on the queue's worker beginning to land it",
			// The queue's last pass names who acts on its stop and what the stop is.
			"Last pass: stopped, and the development manager's to act on — a locked checkout record names a folder that is gone",
			"Last pass: stopped, and the operator's to act on: only a person can, for a credential or account only a person holds — the forge refused the harness's token access",
		},
		// What waits on the operator is the first section, open on load, its
		// count in its heading and in the header's one link to it; the
		// summary's decisions answer is not drawn, because this is that answer.
		"decisions": {
			`<a id="yours-link" class="page-link yours-link" href="#yours">Waiting on you: 3</a>`,
			`<span id="yours-heading-count" class="heading-count">: 3</span>`,
			`<button class="grouping-open" type="button" data-decide="list">Read each decision whole and decide, one at a time</button>`,
			// The Blocked list in the read model's groups: what waits on the
			// operator in the first section, open, each entry with every answer
			// it takes; every other group in Waiting on a decision, folded, its
			// name and count shown.
			`<div class="blocked-group blocked-group-yours blocked-yours" data-blocked-group="yours">`,
			`data-fold="blocked:yours" aria-expanded="true">Each with the step you can take</button>`,
			"It asks: Approve or decline the proposed change amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d?",
			`<code class="blocked-command">yoyo amendment approve amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d</code>`,
			`<code class="blocked-command">yoyo amendment decline amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d --reason "&lt;why&gt;"</code>`,
			`<div class="blocked-group blocked-group-architect" data-blocked-group="architect">`,
			"Waiting on the Lead Product Manager: 1",
			// A report not yet handled is never in the Blocked list: it is in
			// its own list after it, with its own count, and is never said to
			// be blocked.
			`<div class="report-groups" data-report-groups>`,
			`data-fold="reports" aria-expanded="false">Reports not yet handled: 1</button>`,
			`<li class="report-group report-group-product-manager" data-report-group="product-manager">`,
			`data-fold="report:product-manager" aria-expanded="false">For the Lead Product Manager: 1</button>`,
			"For the Lead Product Manager: 1",
			`<span class="state-word tone-waiting">report not yet handled</span>`,
			// The decisions window's controls are on the operator's entries too.
			`data-decide="amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d" data-decide-step="approve">Approve</button>`,
			`data-decide="amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d" data-decide-step="decline">Decline</button>`,
			`data-decide="document:product-manager:document-2328.1" data-decide-step="ask">Ask about it first</button>`,
		},
		// A concern, the second decision in the window's list, is shown whole,
		// with the command that answers it, and offers no approve or decline.
		"decide-next": {
			"How to answer",
			"answer c4807.1 &lt;your answer&gt;",
			"The whole concern",
			"It asks: Should the goals admit hosted billing, or is it out of scope?",
		},
		// The document's pop-up opens with its account above the whole text.
		"decide-document": {
			"<dt>Before</dt>",
			"<dd>The local dashboard is read-only and can direct nothing.</dd>",
			"<dt>If you decline</dt>",
			"<dt>The whole document</dt>",
		},
		"queues-unreadable": {"Could not be read: the merge queues could not all be listed: decode the merge queue 7d2f0c41: unexpected end of JSON input"},
		// Each tool by name and how its calls ended, from the counts alone; the
		// record's content is never in the standing, so it cannot be here.
		"mcp-calls": {
			"MCP calls",
			"7 MCP call(s) in the last 24 hours: 4 made, 2 refused, 1 outcome not known",
			"mail.search (read): 4 made",
			"mail.send (act): 1 refused, 1 outcome not known",
			"asked for a tool not on the caller's list: 1 refused",
			"1 act call(s) in the record may or may not have happened",
		},
		"mcp-calls-unreadable": {"Could not be read: the record of MCP calls could not be read: read the MCP call record 20260919-4242.jsonl: permission denied"},
		// Each intake query by its name and the line the read model writes for
		// it, the words yoyo status prints; the standing carries no message's
		// text, sender or link.
		"intake-queries": {
			"Intake messages",
			"Intake queries: 2",
			"slack-bugs: read up to 2026-09-19 06:50 PDT; 12 message(s) recorded; ended: 4 started work, 5 ignored, 1 could not start; 2 of them ignored because the sender is not listed; 2 waiting (1 to be read, 1 with a question open)",
			"3 minute(s) skipped as too large to read",
			"1 question(s) waiting on you, a step only you can take because you reserved the query's questions for yourself",
			"ideas: not switched on yet; 0 message(s) recorded",
		},
		"intake-queries-unreadable": {"Could not be read: the intake record could not be read: read the intake record in /state/intake: permission denied"},
		"busy": {
			// Each run names the developer slot it is in and what that slot
			// prefers, a slot with no preference included.
			`<p class="card-slot">In developer slot 1, which prefers the reliability label.</p>`,
			`<p class="card-slot">In developer slot 2, which prefers the usability, product or performance labels.</p>`,
			`<p class="card-slot">In developer slot 3, which prefers no label.</p>`,
			// Each account's provider usage at the top of Spend, in the model's
			// own sentence, and an account with none said in words.
			"default: 41% of the week used (fable 62%), resets 2026-09-24 20:00 PDT",
			"pool-b: no reading yet",
			"Dashboard 3 of 3: the page, five sections, with its empty, loading, and error states",
			"cost unknown (its event log is gone)",
			"approved, resuming integration",
			// A run waiting to try an install step again says, in place of its
			// phase, which step and the local time of the next try.
			`the install step "npm packages" failed on dependency files that have installed on this machine before, so the cause is most likely the network or the package registry; trying again at 07:05 PDT (try 1 of 3)`,
			// The effort level beside the model it was asked of.
			"claude-code · claude-opus-5 · medium effort · account pool-b",
			// The held-back work by what it waits on, each pile with its next step
			// and whose it is, and what else holds it beside the piles; the ready
			// work waiting for a slot counted apart from it; and whether any of it
			// is the operator's.
			"waits on the development manager's decision about a stopped run",
			"next: she decides what becomes of each stopped run: a repair, a re-run, a wait, a re-scope, or an escalation; whose: the development manager's",
			"waits on the harness carrying out a decision already recorded",
			"is done in the Lead Product Manager's conversation, not by a run",
			"is parked by the Lead Product Manager",
			`<span class="stage-detail">awaiting a decision: 1, awaiting carry-out: 1</span>`,
			`<span class="stage-unit">3 ready, waiting for a developer slot; 3 slots, all taken</span>`,
			`<p id="pipeline-note" class="footnote">Nothing here is the operator's: only a change to the fundamental goals or an act only a person can perform is, and nothing here waits on one.</p>`,
			// What waits on the operator is counted once, in the first section's
			// heading, and the header's link says the same count. Everything
			// waiting on anybody is listed from Waiting on a decision by "List
			// the N items", the one place that whole is counted.
			`<a id="yours-link" class="page-link yours-link" href="#yours">Waiting on you: 2</a>`,
			`<span id="yours-heading-count" class="heading-count">: 2</span>`,
			`<button class="grouping-open stage-list" type="button" data-grouping="attention">List the 11 items</button>`,
			"22 runs reached the target branch",
			// A stopped run is said as what it ended as, never as a wait it is
			// still in.
			"9 stopped on a blocker, 3 cancelled",
			"Stops by cause",
			"operator-stop: 3, provider-idle: 1, repair-budget: 9, unknown: 4",
			"at least $1,232.58 from 452 invocations",
			"1 exchange record could not be read, so the cost is at least this much",
			// What is broken, stalled, or degraded, one heading per kind with how
			// many are under it; provider capacity listed as slowed, each run
			// and conversation with the registry's owner; what is blocked in the
			// Blocked list's groups in its own section; and the one entry that is
			// the operator's marked as his in words.
			"Stalled (1): work that should be moving and is not",
			`<h2 id="waiting-heading">Waiting on a decision</h2>`,
			"Slowed (4): work running slower or limited, including work held until the AI provider has capacity",
			// A test that keeps passing only when run again is slowed work, the
			// development manager's, named with its file, how many times, and the
			// last time in local time with the zone named.
			"the test TestTheWatcherSeesTheWrite in internal/watch/watch_test.go failed and then passed only when run again 3 times since 2026-09-15 03:00 PDT, the last at 2026-09-19 02:12 PDT",
			"the development manager's — each time, the check counted as passed and nothing stopped",
			`<span class="state-word tone-wrong">waiting on a decision, yours</span>`,
			"the harness's — nothing needs doing: the run asks the provider again by itself",
			"the development manager's — the run stopped and its item is back with the development manager",
			"2 waiting behind it; stood 8 days 5 hours; money not recorded",
			"none admitted yet",
		},
		// Each run names its developer slot and what that slot prefers, a slot
		// with no preference says so, and an idle slot is still listed.
		"slots": {
			`<p class="card-slot">In developer slot 1, which prefers the reliability label.</p>`,
			`<li class="slot-idle">Developer slot 2 is free and prefers the usability, product or performance labels.</li>`,
			`<li class="slot-idle">Developer slot 3 is free and prefers no label.</li>`,
		},
		// In epic mode with nothing in the named epics ready, the free slots are
		// said as free for that reason, and not as a problem.
		"slots-epics": {
			`data-fold="slots-for-epics" aria-expanded="true">Why the free developer slots take nothing in epic mode</button>`,
			`<ul id="slots-for-epics" class="slots-idle">`,
			`<li class="slot-idle">2 developer slots are free because nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts. This is not a problem; the members wait on:</li>`,
			`<li class="slot-idle">In yoyodyne-ifd.429: Review threads (yoyodyne-ifd.429.3) has a change waiting on GitHub's checks</li>`,
			`<li class="slot-idle">In yoyodyne-ifd.430: none of its 2 members still to do is ready to start</li>`,
		},
		"slots-idle": {
			`<li class="slot-idle">Developer slot 1 is free and prefers the reliability label.</li>`,
			`<li class="slot-idle">Developer slot 2 is free and prefers the usability, product or performance labels.</li>`,
			`<li class="slot-idle">Developer slot 3 is free and prefers no label.</li>`,
			"no run is being worked on, and no conversation has a turn in flight.",
		},
		// The reports line yoyo status prints, and under it each addressee's
		// figures in the model's words.
		"unhandled-reports": {
			`data-fold="unhandled-reports" aria-expanded="true">Reports, and who each waits on</button>`,
			`<ul id="unhandled-reports" class="usage-limits">`,
			"Reports: 34 unhandled, 1 of them critical (development manager 27, Lead Product Manager 4, no role named 3); no pass reads those for the Lead Product Manager or those naming no role; read them with yoyo reports",
			"development manager: 27 unhandled, 1 of them critical; a recurring pass reads them",
			"Lead Product Manager: 4 unhandled; no pass reads them",
			"no role named: 3 unhandled; no pass reads them",
		},
		"grouping-slots": {"developing, 15 minutes elapsed, in developer slot 1, which prefers the reliability label"},
		// Every slot held, one run in its checks, a document publication with no
		// phase, and two runs waiting on GitHub's checks: the figure is the read
		// model's, counting developers out of the slots and the publication
		// apart; the run in its checks says so; the publication is titled as
		// what it is and said as starting; each wait is drawn once, in Waiting,
		// and only the one GitHub has decided as a problem.
		"running-figure": {
			"<span>Developer slots: 3 of 3 developer slots taken: 2 developing, 1 in its checks; 1 document publication. </span>",
			`<button class="grouping-open stage-list" type="button" data-grouping="running">List the 3 items</button>`,
			`aria-expanded="true">Runs and turns being worked on (4)</button>`,
			`<span class="state-word tone-working">running the checks</span>`,
			`<span class="card-kind">document publication</span>`,
			`<span class="state-word tone-working">starting, no phase recorded yet</span>`,
			`<h3 class="card-title">document forward-progress (Forward progress)</h3>`,
			`<li class="card card-wait tone-waiting edge-waits">`,
			`<span class="state-word tone-waiting">not being worked on</span>`,
			`<p class="card-waits">Waiting on GitHub's checks (check) on commit 0123456789ab; since 2026-09-19 04:05 PDT.</p>`,
			`<li class="card card-wait card-wait-decided tone-wrong edge-waits">`,
			`<p class="card-waits">GitHub's checks have answered: every required check passed; nothing has taken the change up yet, and the harness moves it next; since 2026-09-19 05:05 PDT.</p>`,
			`<p class="problem">GitHub has decided (every required check passed`,
			`aria-expanded="true">Runs in flight not being worked on (2)</button>`,
		},
		// The mix of November 24, 2026, with every other kind of wait beside
		// it: Running now draws the one run in its checks and counts only it;
		// Waiting draws the rest, each saying what it waits on and since when,
		// a run with no process saying so.
		"waiting": {
			`aria-expanded="true">Runs and turns being worked on (1)</button>`,
			"<span>Developer slots: 2 of 3 developer slots taken: 1 in its checks, 1 held by a run in Waiting. </span>",
			`aria-expanded="true">Runs in flight not being worked on (11)</button>`,
			`<p class="card-waits">Waiting on GitHub's checks (test, race, vet) on commit 1a2b3c4d5e00; since 2026-11-23 12:57 PST.</p>`,
			`<p class="card-waits">Waiting on other work it depends on: (P1) The tracker reads labels (yoyodyne-ifd.432.2); since 2026-11-24 06:00 PST.</p>`,
			`<p class="card-waits">Waiting on its item being in an epic the operator named, or epic mode being turned off; since 2026-11-24 07:00 PST.</p>`,
			`<p class="card-waits">Its review is waiting on the hold on reviews on claude-code`,
			`<p class="card-waits">Approved and waiting for GitHub to be reachable again`,
			`<p class="card-waits">Waiting on the shared remote: the shared remote has not taken this run's review round`,
			`<p class="card-waits">No process is working on it: no process holds it`,
		},
		"grouping-running-figure": {"running the checks, 50 minutes elapsed, in developer slot 1, which prefers no label"},
		// With nothing in them, the sections leave their places and the line at
		// the foot names them; Waiting on you keeps its place and says so.
		"quiet": {`<p id="yours-empty" class="empty">Nothing waits on you.</p>`, `<p id="empty-sections" class="empty-sections" tabindex="-1">Nothing to show in: Running now, Waiting, Where the work stands, Waiting on a decision, Problems, Spend, What finished, Program managers.</p>`},
		// The same page read once and not again since: each section keeps its
		// place, says when it was read, and is not named in the line, and
		// Waiting on you never says that nothing waits on him now.
		"quiet-old": {`<p id="yours-empty" class="empty">Nothing waited on you at 14:05 UTC, when this was last read. That reading is out of date, so something may wait on you now.</p>`, `href="#yours">Waiting on you: the last reading is out of date</a>`, `<p id="empty-sections" class="empty-sections" tabindex="-1" hidden></p>`, `<p id="epics-empty" class="empty">Every epic you named has ended. That was read at 14:05 UTC and is out of date, so it may not be so now.</p>`, "Nothing waits on a decision by a role, on other work, or on the harness. That was read at", "Nothing is being worked on, and no conversation has a turn in flight. That was read at", "No run in flight is waiting on anything. That was read at", "The backlog is empty: nothing is admitted. That was read at", "Nothing ran in the last 7 days", "Nothing is recorded as spent: no run, conversation, branch review, side thread, or exchange here has a priced record.", "Nothing is down, stalled, or slowed, and no work is held on provider capacity. That was read at", "No instance of the program manager role is configured, and none has a restart request open. That was read at"},
		// What waits on the operator could not be read, so it is said as that
		// and never as nothing waiting, and the queue could not be read.
		"degraded":   {`<p id="yours-problem" class="problem">Could not be read: the recorded directives could not be read`, `<a id="yours-link" class="page-link yours-link" href="#yours">Waiting on you: could not be read</a>`, `<p id="pipeline-problem" class="problem">Could not be read: the admitted work could not be read`},
		"unreadable": {"Could not be read: the recorded runs could not be read: open runs: input/output error", "Could not be read: the spend could not be read: open streams: input/output error", "yoyo doctor says whether bd answers in this checkout"},
		// Nothing waits on the operator and everything waits on a role or the
		// harness: the commonest real case. Waiting on you is one line, and
		// every role's wait is in Waiting on a decision.
		"roles": {
			`<a id="yours-link" class="page-link yours-link" href="#yours">Waiting on you: 0</a>`,
			`<p id="yours-empty" class="empty">Nothing waits on you.</p>`,
			`<button class="grouping-open stage-list" type="button" data-grouping="attention">List the 6 items</button>`,
			// A management role that is unavailable is listed in the managers
			// section in the read model's sentence; one that is available is not.
			"the development manager has been unavailable since 2026-09-19 05:02 PDT: its last 3 passes each ended without completing",
		},
		"held": {
			`<p id="banner" class="banner" role="status">Every role is paused`, "Slowed (4): work running slower or limited, including work held until the AI provider has capacity", "every role is held by the provider's usage limit, since 2026-09-19 05:02 PDT, until 2026-09-19 11:50 PDT", "are ready and nothing is choosing work: Paused on the provider's usage limit until 2026-09-19 11:50 PDT", "next: the harness asks again when the provider's usage limit resets; whose: nobody's", "Nothing here is the operator's: only a change to the fundamental goals or an act only a person can perform is", "the harness is choosing nothing: Paused on the provider's usage limit until 2026-09-19 11:50 PDT",
			// One thing waiting, the provider holding every role, and it is the
			// harness's rather than the operator's: the registry gives it to the
			// harness, which resumes the roles when the limit resets.
			`<p id="yours-empty" class="empty">Nothing waits on you.</p>`, `<button class="grouping-open stage-list" type="button" data-grouping="attention">List the 1 item</button>`,
			// Each item the page lists is named as the read model names it: its
			// priority and labels, its title, and its id; one the tracker does not
			// hold says so.
			`data-item="yoyodyne-ifd.212">(P2, observability) Recurring tasks say when a firing was skipped (yoyodyne-ifd.212)</button>`,
			`data-item="yoyodyne-ifd.230">yoyodyne-ifd.230 (not in the tracker)</button>`,
		},
		// A failed poll backs the page off: it says when it asks again, later
		// than its ordinary clock.
		"stale": {`class="freshness freshness-stale">this reading is out of date; why is said under the header<`, "so this is the reading from 14:05 UTC, and the page asks again in 20 seconds, less often while the dashboard answers slowly or not at all"},
		// The age of the snapshot each answer was served from: said beside the
		// moment it was observed while it is fresh, said with how long the read
		// took where that is longer than the interval, marked stale without a
		// warning during routine lag, and said with the failure beside it where
		// the dashboard's latest build failed. The render driver also checks
		// just below, at, and just above the page's own age-warning threshold.
		"snapshot":      {`id="read-ago">, 4 seconds ago<`, `class="freshness">asks again every 10 seconds<`},
		"snapshot-old":  {`class="freshness freshness-stale">this reading is out of date: the dashboard is reading it more slowly than its clock asks<`, `<p id="stale" class="stale" role="status" hidden></p>`},
		"snapshot-slow": {`id="read-ago">, 1 minute ago, by a reading that took 58 seconds<`, `class="freshness">asks again every 10 seconds<`, `<p id="stale" class="stale" role="status" hidden></p>`},
		"snapshot-failed": {
			`class="freshness freshness-stale">this reading is out of date; why is said under the header<`, "The dashboard's last reading of the standing failed — bd list timed out after 30s — so what is shown is the reading taken 34 seconds ago.",
			`<p id="throughput-stale" class="stale" role="status">The dashboard's last reading of the throughput failed — the state root could not be resolved — so what is shown is the reading taken 1 minute ago.</p>`,
		},
		// The tracker listing the open and ready work came from: said with the
		// time it was taken, and where the latest listing failed, said as the
		// last good one with its time beside the failure.
		"listing": {`class="freshness">open and ready work as the tracker listed it at Sep 18, 14:04 UTC; asks again every 10 seconds<`},
		"listing-failed": {
			`class="freshness freshness-stale">this reading is out of date; why is said under the header<`,
			"The tracker's latest listing of open and ready work failed at Sep 18, 14:04 UTC — the listing of every item: bd list timed out after 30s — so the open and ready work shown is the tracker's last good listing, taken at Sep 18, 14:02 UTC.",
		},
		"throughput-stale": {`class="freshness freshness-stale">this reading is out of date; why is said under the header<`, "The last reading failed for the throughput", `<p id="throughput-stale" class="stale" role="status">The last reading failed`},
		// The spend box while the month is still being priced, and after a poll
		// that failed on a page that had already been drawn: the figures it had
		// stay, marked stale, rather than the box going blank.
		"spend-pending": {`<section id="spend" class="panel spend" data-state="loading"`, "Pricing the last thirty days…"},
		"spend-stale":   {`class="freshness freshness-stale">this reading is out of date; why is said under the header<`, "The last reading failed for the spend", `<p id="spend-stale" class="stale" role="status">The last reading failed`, "at least $191.53 from 84 invocations"},
		// The month behind the box: one line per local day, newest first, with
		// the by-kind split beside each; the days the log does not reach saying
		// so rather than reading as zero; and the two lines that are not days —
		// the spend with no moment, and the records that could not be priced.
		"spend-days": {
			`<h2 id="grouping-heading" class="popup-title">Spend by day (32 lines)</h2>`,
			"one line per local day for the past 30 days, newest first, priced from the spend log",
			`<span class="grouping-title grouping-day">2026-09-19</span>`,
			"$92.00 from 31 invocations — $57.04 on 19 runs, $27.60 on 9 conversations, $4.60 on 2 branch reviews, $2.76 on 1 exchange",
			`<span class="grouping-title grouping-day">2026-09-08</span>`, "nothing spent",
			`<li class="grouping-item grouping-day-unreached">`,
			`<span class="grouping-title grouping-day">2026-08-21</span>`, "no priced record reaches this far back",
			"$4.25 from 2 invocations whose moment could not be read, counted in every window above and on no day here",
			"1 exchange record could not be read, so every figure here and above is at least what it says",
		},
		"spend-days-empty": {`<h2 id="grouping-heading" class="popup-title">Spend by day</h2>`, `<p id="grouping-empty" class="empty">Nothing is recorded as spent: no run, conversation, branch review, side thread, or exchange here has a priced record.</p>`},
		"spend-days-error": {`<h2 id="grouping-heading" class="popup-title">Spend by day</h2>`, "the spend could not be read: open streams: input/output error", "yoyo status --spend 30 prices the same records"},
		"refused":          {"permission denied", "yoyo doctor says what cannot be read"},
		"wrong-token":      {"that is not the token this dashboard printed when it started"},
		// The card: every field under a plain label, the run in the terminal's
		// words, and a field the item has nothing in saying so.
		"card": {
			// The card is headed with the item in the operator's form, as the
			// read model names it.
			`<h2 id="card-heading" class="popup-title">(P1, dashboard) Dashboard 3 of 3: the page, five sections, with its empty, loading, and error states (yoyodyne-ifd.141.3)</h2>`,
			"<dt>Id</dt>", "<dt>Title</dt>", "<dt>Status</dt>", "<dt>Held by</dt>", "<dt>Priority</dt>", "<dt>Labels</dt>", "<dt>Parent</dt>", "<dt>Description</dt>", "<dt>Design</dt>", "<dt>Acceptance criteria</dt>", "<dt>Notes</dt>", "<dt>Run</dt>",
			`<span class="state-word tone-working">being worked on</span>`, "<dd>a running run, run-c07d6849e1f55fd7b982600b8f97a303</dd>", "<dd>P1 (0 is the most urgent, 4 the least)</dd>", "<dd>dashboard</dd>", "<dd>yoyodyne-ifd.141</dd>",
			`<p class="card-run-flight">in flight — developing, 12 minutes elapsed, $3.41 so far, in developer slot 1, which prefers the reliability label</p>`,
			"branch: yoyodyne/yoyodyne-ifd-141-3/c07d6849",
			"developer session: 0f2c41ab-7e05-4c3d-9a1b-6e8f0d2a4c71",
		},
		"card-loading": {"Reading the work item…", `<h2 id="card-heading" class="popup-title">yoyodyne-ifd.201</h2>`},
		"card-missing": {`<p id="card-empty" class="empty">No work item is recorded under yoyodyne-ifd.212`},
		"card-refused": {"Could not be read: the work item could not be read: bd show failed", "yoyo status yoyodyne-ifd.230 says the same thing at the terminal"},
		// The grouping: the items behind a figure, by title, each a button that
		// opens its card, with the pipeline's own word for it beside.
		"grouping": {
			`<h2 id="grouping-heading" class="popup-title">Held back (6 items)</h2>`,
			`<button class="item-open grouping-title" type="button" data-item="yoyodyne-ifd.200">Slack threads carry the item's title</button>`,
			`<span class="grouping-detail">waiting on yoyodyne-ifd.199</span>`,
			`data-item="yoyodyne-ifd.219"`,
		},
		"grouping-landed": {`Landed last 7 days (4 items)`, "from 2026-09-13, local days, newest first", `data-item="yoyodyne-ifd.439"`, "landed 13:41 UTC", `data-item="yoyodyne-ifd.435"`},
		"grouping-empty":  {`<h2 id="grouping-heading" class="popup-title">Startable</h2>`, "the harness is choosing nothing: Paused on the provider's usage limit until 2026-09-19 11:50 PDT", `<p id="grouping-empty" class="empty">No admitted item is startable.</p>`},
		"grouping-error":  {`<h2 id="grouping-heading" class="popup-title">Admitted</h2>`, "Could not be read: the admitted work could not be read: bd list", "yoyo doctor says whether bd answers in this checkout"},
		// The card over the grouping it was opened from: a stopped run with its
		// change preserved, said as `yoyo status` says it.
		"grouping-card": {
			`<h2 id="grouping-heading" class="popup-title">Held back: waits on the development manager's decision about a stopped run (1 item)</h2>`,
			"next: she decides what becomes of each stopped run", `data-item="yoyodyne-ifd.153"`,
			// Each held item says since when, in the reader's zone — the renders are
			// drawn in UTC — and how long before the reading that was.
			"held since Sep 10, 08:00 UTC, 9 days 6 hours ago; run run-5035c832 stopped on it",
			`<h2 id="card-heading" class="popup-title">Triage names the phase a run stopped in</h2>`,
			`<p class="card-run-preserved">preserved: stopped, in review — work preserved</p>`,
			"reason: review: the reviewer asked for repair 3 times",
			// The fields the item's record does not hold are named together in
			// the card's one last line rather than a row each.
			"<dt>Not recorded</dt>\n              <dd>Held by, Relevant goals — goals the change must not break, Parent</dd>",
			"cost $18.62",
		},
		// The Needs-a-human list: every entry by what it is, in the terminal's
		// words, with its kind and who it is waiting on, the operator's first, and
		// each a button that opens its card.
		"attention": {
			`<h2 id="grouping-heading" class="popup-title">What is waiting, and on whom (11 things)</h2>`,
			`data-entry="human-gate:signing-key"`,
			`<button class="item-open grouping-title" type="button" data-entry="directive:directive-4f2c">directive directive-4f2c is unresolved: which branch does this land on?</button>`,
			`<button class="item-open grouping-title" type="button" data-entry="owed-step:run-2b6f0d3e8a1c4f7b9e5d2a8c6f1b3e70">cleanup of the branch and worktree for yoyodyne-ifd.222 is not finished</button>`,
			`data-entry="amendment:amendment-3f9a1c2e8b7d4f6a9c1e2b3d4f5a6b7c"`, `data-entry="amendment:amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d"`,
			`data-entry="conversation-carried-item:yoyodyne-ifd.188"`, `data-entry="held-work:decision"`, `data-entry="held-work:carry-out"`, `data-entry="report:"`,
			`<span class="item-id">proposed document change</span>`, `<span class="grouping-detail">the architect's — decided from its conversation with the amendment action, and the operator is told afterwards; nothing reaches the document until it is decided</span>`, `<span class="grouping-detail">the harness's — the decision is made, and what is outstanding is the harness acting on it</span>`,
		},
		"attention-empty": {`<h2 id="grouping-heading" class="popup-title">What is waiting, and on whom</h2>`, `<p id="grouping-empty" class="empty">Nothing waits on the operator or anybody else.</p>`},
		"attention-error": {`<h2 id="grouping-heading" class="popup-title">What is waiting, and on whom</h2>`, "Could not be read: the recorded directives could not be read: open directives: permission denied"},
		// An amendment's card: the target document, the proposer, the proposed
		// change, and why, whole, with the item the proposer was working on
		// opening its own card.
		"attention-amendment": {
			`<h2 id="card-heading" class="popup-title">proposed document change</h2>`,
			"<dt>What</dt>", "<dt>Waiting on</dt>", "<dt>Kind</dt>", "<dt>Mover</dt>",
			"<dd>the architect's — decided from its conversation with the amendment action, and the operator is told afterwards; nothing reaches the document until it is decided</dd>",
			"<dt>Document</dt>", "<dd>v1-harness-design</dd>", "<dt>Document kind</dt>", "<dd>design</dd>", "<dt>Owner</dt>", "<dd>architect</dd>",
			"<dt>Proposed by</dt>", "<dd>developer (agent developer)</dd>", "<dt>In run</dt>", "<dd>run-5c1e9b2d7a4f3e8c6b0d1f2a3c4e5b6d</dd>",
			`<button class="item-open item-id" type="button" data-item="yoyodyne-ifd.210">yoyodyne-ifd.210</button>`,
			"<dt>Proposed change</dt>", "<dd>The design should say that configuration selects sequence and never grants authority.</dd>",
			"<dt>Why</dt>", "<dd>The invariant exists and the design does not cite it.</dd>",
			"<dt>Raised</dt>", "<dd>11:20 UTC</dd>", "<dd>amendment-3f9a1c2e8b7d4f6a9c1e2b3d4f5a6b7c</dd>",
			// The ownership registry's answer, from the read model: what ends the
			// entry and what that needs, and no operator's reason on an entry that
			// is not his.
			"<dt>What ends it</dt>", "<dd>decide the proposed change from its conversation</dd>", "<dt>What that needs</dt>", "<dd>amendment action</dd>",
		},
		// A step only a person can take is the operator's, and its card says
		// which reason on his closed list makes it his, what ends it, and what
		// that needs, all from the read model's answer.
		"attention-human-gate": {
			`<h2 id="card-heading" class="popup-title">person's step waiting</h2>`,
			"<dt>Why the operator's</dt>", "<dd>a step the work item reserves for a person</dd>",
			"<dt>What ends it</dt>", "<dd>take the step and record it</dd>",
			"<dt>What that needs</dt>", "<dd>yoyo gate record</dd>",
		},
		// An owed step's card: the run, the item, where it stopped, and the
		// command that settles it, in the terminal's sentence.
		"attention-owed-step": {
			`<h2 id="card-heading" class="popup-title">run not finished</h2>`,
			"<dd>the harness's — `yoyo reconcile` finishes the run's cleanup and records it</dd>",
			"<dt>Run</dt>", "<dd>run-2b6f0d3e8a1c4f7b9e5d2a8c6f1b3e70</dd>",
			`data-item="yoyodyne-ifd.222"`, "<dt>Ended</dt>", "<dd>succeeded</dd>", "<dt>Stage</dt>", "<dd>cleaning up after itself</dd>",
		},
		// A carried item's card: the item and the role.
		"attention-carried-item": {
			`<h2 id="card-heading" class="popup-title">work in conversation</h2>`,
			`<dd>yoyodyne-ifd.188 is admitted for "conversation:product-manager" rather than a developer run</dd>`,
			`<button class="item-open item-id" type="button" data-item="yoyodyne-ifd.188">yoyodyne-ifd.188</button>`,
			"<dt>Executor</dt>", "<dd>conversation:product-manager</dd>", "<dt>Role</dt>", "<dd>product-manager</dd>", "<dd>the Lead Product Manager's</dd>",
		},
		// The item's own card, opened from the entry's.
		"attention-carried-item-card": {`<h2 id="card-heading" class="popup-title">The goals document gains a legibility clause</h2>`, "<dd>Executor: conversation:product-manager.</dd>",
			"<dt>Last pass</dt>", "it did NOT take this item — no reason given</dd>"},
		// A poll after the card was opened finds the entry settled, and the
		// list empty; and one that finds the line unreadable says so on both.
		// Decline on a Blocked entry opens that decision with its reason asked for.
		"decide-from-blocked":  {`<textarea id="decide-reason"></textarea>`, "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d"},
		"attention-settled":    {`<p id="grouping-empty" class="empty">Nothing waits on the operator or anybody else.</p>`, "This entry is no longer waiting: it was settled since the page last read where the harness stands, at 14:15 UTC."},
		"attention-unreadable": {`<p id="grouping-problem" class="problem">Could not be read: the recorded directives could not be read`, `<p id="card-problem" class="problem">Could not be read: the recorded directives could not be read`},
		// The count of work outside the open epics is the Blocked list's
		// group's, said once in its heading, though the needs-a-human line marks
		// fewer of its entries outside.
		"outside-epics": {"Outside the open epics: 3"},
		// Free slots beside ready items with a reason on record are said with
		// what is under way and what the items wait for.
		"ready-behind-work": {"No developer is working right now; 2 pieces are at GitHub's checks and 1 is landing. ",
			"3 developer slots are free; 3 ready items wait: it changes the same files as work-one", "each ready item waits for something, and Held back says what"},
		"ready-at-pull-request-limit": {"2 ready items wait: 2 pull requests are waiting (the limit is 2)", "whose: the harness"},
		"ready-unknown-reason":        {"2 ready items wait: the moon is in the wrong phase", "next: nothing this build can name: the scheduler looks again at its next pull</span>"},
		// While epic mode is on, a report no pass will start for is in its
		// list's own group outside the open epics, uncounted, under its
		// sentence; a critical one stays under its role, marked critical; and
		// an entry inside an open epic whose role is woken for nothing says so.
		// The operator's interventions, in their own section where any is
		// recorded: the day and each week as the model words them; and a log
		// that could not be read, said as that.
		"interventions": {
			`<h2 id="interventions-heading">The operator's interventions</h2>`,
			"recorded time 20m, estimated time 5m, total time 25m",
			"two weeks before: 1 ask, no messages, no hand steps",
		},
		// The items the operator raised on purpose, in their own section where
		// any carries the label: one line each, with his words and what it
		// stands ahead of, as the model words it; and a tracker that could not
		// be read, said as that.
		"raised": {
			`<h2 id="raised-heading">Items the operator raised on purpose</h2>`,
			"Raised items (2)",
			`(P1, raised-by-operator) MCP calls through the harness (yoyodyne-ifd.435.40); raised by him at 2026-09-10 08:57 PDT, saying "speed up the MCP pieces"; it stands ahead of 2 items waiting in the queue now; his last word on it was 8 days ago`,
			"(P0, raised-by-operator) The goals document gains a legibility clause (yoyodyne-ifd.188), being worked on; it carries the raised-by-operator label but no note saying when he raised it",
		},
		"raised-unreadable":        {`<p id="raised-problem" class="problem">Could not be read: the items the operator raised could not be read: list open work items: bd timed out</p>`},
		"interventions-unreadable": {`<p id="interventions-problem" class="problem">Could not be read: the intervention log could not be read: open interventions.jsonl: permission denied</p>`},
		"outside-epics-reports": {
			"Reports not yet handled: 1, not counting 1 outside the open epics",
			"For the development manager: 1",
			`<span class="state-word tone-wrong">critical report not yet handled</span>`,
			"Outside the open epics: 1. These start no pass while epic mode is on: each names no work in an open epic and is not critical.",
			"This waits on the architect, but nothing will start the architect's pass for it; the harness has to be fixed",
			// The same entry is on the list of what is broken, with its sentence.
			`<p class="held-reason">This waits on the architect, but nothing will start the architect's pass for it; the harness has to be fixed.</p>`,
		},
	} {
		body := page(scenario)
		for _, expected := range expectations {
			if !strings.Contains(body, expected) {
				t.Errorf("the %s render lacks %q", scenario, expected)
			}
		}
	}
	// The header says which mode the factory is in, in the sentence `yoyo
	// status` prints after "Mode: ", and names no epic: in epic mode each open
	// epic is a card in the section Open epics, straight after Waiting on you,
	// and in goal mode that section is not shown. A page read in one mode and
	// read again in the other says only the mode it was read in last.
	epicModeSays := `<p id="factory-mode-says" class="factory-mode-says">Mode: epic mode; only work in the epics you named starts</p>`
	goalModeSays := `<p id="factory-mode-says" class="factory-mode-says">Mode: goal mode; epic mode is off, so the factory works the whole backlog in priority order</p>`
	epicCarded := []string{
		`<section id="epics" class="panel epics" data-state="ready" aria-labelledby="epics-heading">`,
		`<article class="epic-card tone-working" id="epic-yoyodyne-ifd.428" data-epic="yoyodyne-ifd.428" aria-labelledby="epic-yoyodyne-ifd.428-title">`,
		`<span class="epic-card-name">Local services the harness runs for itself</span>`,
		`<span class="epic-counts">3 of 5 done, 1 running, 1 ready</span>`,
		`<span class="epic-row-title">Keep the tracker's password in the services folder</span>`,
		`<span class="state-word tone-wrong">Waiting on you.</span>`,
		`aria-expanded="true">Waiting on the operator: 1</button>`,
		`<li class="epic-row">The dashboard says which mode the factory is in (yoyodyne-uei7b) waits for your answer</li>`,
	}
	for scenario, epicMode := range map[string]bool{"mode-epic": true, "mode-turned-on": true, "mode-goal": false, "mode-changed": false} {
		body := page(scenario)
		says, other := goalModeSays, epicModeSays
		if epicMode {
			says, other = epicModeSays, goalModeSays
		}
		if !strings.Contains(body, says) || strings.Contains(body, other) {
			t.Errorf("the %s render does not say the mode it was last read in, and that alone", scenario)
		}
		header := strings.Index(body, "</header>")
		if header < 0 || strings.Index(body, says) > header {
			t.Errorf("the %s render does not say the mode in the header", scenario)
		}
		if header >= 0 && strings.Contains(body[:header], "yoyodyne-ifd.428") {
			t.Errorf("the %s render names an epic in the header", scenario)
		}
		for _, carded := range epicCarded {
			if strings.Contains(body, carded) != epicMode {
				t.Errorf("the %s render carries %q: %t, want %t", scenario, carded, !epicMode, epicMode)
			}
		}
		if strings.Contains(body, `id="epic-progress"`) || strings.Contains(body, `id="factory-epics"`) {
			t.Errorf("the %s render still carries the header's list of epics or their progress at the foot of the page", scenario)
		}
	}
	// The cards: one with work running, one with everything done whose long
	// history is folded under one control, closed on load, with each list in it
	// showing ten rows before its Show all; and one waiting on the operator,
	// whose group of waits comes first. A figure that could not be counted is
	// said as that, never a bar or a zero; with no epic open the section says
	// so on one line.
	cards := page("epic-cards")
	for _, expected := range []string{
		`<span id="epics-heading-count" class="heading-count">: 3</span>`,
		`<progress class="epic-bar" max="7" value="3" aria-label="3 of 7 done"></progress>`,
		`<span class="epic-counts">3 of 7 done, 2 running, 1 ready, 1 waiting</span>`,
		`aria-expanded="true">Running now: 2</button>`,
		`<p class="epic-cost">Cost: $41.20 in provider reported cost; no limit is set.</p>`,
		`<p class="epic-counts epic-all-done">Everything in it is done: 50 of 50 members.</p>`,
		`aria-expanded="false">History: 20 taken out, 3 joined without you, 44 counted done, 1 left after delivery</button>`,
		`<div class="epic-history-body" hidden>`,
		`aria-expanded="true">Taken out by you: 20</button>`,
		`aria-expanded="true">Joined without you: 3 of the 12 that may</button>`,
		`aria-expanded="true">How members were counted as done: 44</button>`,
		`data-show-all="epic-yoyodyne-ep2-landed">Show all 44</button>`,
		`<p class="epic-cost">Cost: $312.75 in provider reported cost, of a limit of $400.00. Not counted in it, because their cost is unknown in whole or in part: 2 runs.</p>`,
		`<p class="epic-cost">Cost: $18.50 in provider reported cost, of a limit of $20.00.</p>`,
	} {
		if !strings.Contains(cards, expected) {
			t.Errorf("the epic-cards render lacks %q", expected)
		}
	}
	yoursAt := strings.Index(cards, `aria-expanded="true">Waiting on the operator: 2</button>`)
	architectAt := strings.Index(cards, `aria-expanded="true">Waiting on the architect: 1</button>`)
	if yoursAt < 0 || architectAt < 0 || yoursAt > architectAt {
		t.Errorf("the epic-cards render does not list the operator's waits first, then the architect's (%d, %d)", yoursAt, architectAt)
	}
	if summary, epics := strings.Index(cards, `<section id="summary"`), strings.Index(cards, `<section id="epics"`); epics < 0 || summary < epics || epics < strings.Index(cards, `<section id="yours"`) {
		t.Errorf("the epic-cards render does not put Open epics straight after Waiting on you")
	}
	if uncounted := page("epics-uncounted"); !strings.Contains(uncounted, `<p class="epic-uncounted">Its members could not be counted: the tracker could not be listed: bd list timed out after 2m0s</p>`) || strings.Contains(uncounted, `class="epic-bar"`) || strings.Contains(uncounted, "0 of ") {
		t.Errorf("the epics-uncounted render does not say why its members could not be counted in place of a bar")
	}
	if none := page("epics-none-open"); strings.Contains(none, `<section id="epics"`) || !strings.Contains(none, `tabindex="-1">Nothing to show in: Open epics.</p>`) {
		t.Errorf("the epics-none-open render does not name Open epics in the line at the foot in place of its section")
	}
	// A standing that says nothing of the mode leaves the header silent on it.
	if body := page("busy"); !strings.Contains(body, `<div id="factory-mode" class="factory-mode" hidden>`) || strings.Contains(body, "Mode: ") {
		t.Errorf("the busy render, whose standing says nothing of the mode, says one")
	}

	// What waits on the operator is the first section and opens on load;
	// every other group of the Blocked list is in Waiting on a decision and
	// folded when the page loads. With nothing waiting on him, the first
	// section is one line and draws no group.
	for scenario, yours := range map[string]bool{"decisions": true, "busy": true, "roles": false} {
		body := page(scenario)
		groups := strings.Count(body, `<div class="blocked-group`)
		if groups == 0 || strings.Count(body, `data-blocked-group="`) != groups {
			t.Errorf("the %s render draws no Blocked groups, or draws one as something else", scenario)
		}
		open := openGroup.FindAllString(body, -1)
		if yours && (len(open) != 1 || !strings.Contains(open[0], `"blocked:yours"`)) {
			t.Errorf("the %s render opens %v on load, not what waits on the operator alone", scenario, open)
		}
		if !yours && len(open) != 0 {
			t.Errorf("the %s render opens %v on load", scenario, open)
		}
		first := strings.Index(body, `data-blocked-group="`)
		if yours != (first >= 0 && strings.HasPrefix(body[first:], `data-blocked-group="yours"`)) {
			t.Errorf("the %s render does not put what waits on the operator first, or draws it with nothing in it", scenario)
		}
		if at, waiting := strings.Index(body, `<section id="yours"`), strings.Index(body, `<section id="waiting"`); at < 0 || waiting < at || (yours && (first < at || first > waiting)) {
			t.Errorf("the %s render does not open on what waits on the operator", scenario)
		}
	}
	// The held items are listed oldest hold first, in the order the model gave
	// them. The two held waits are two piles now, so the order is read where
	// both are listed: the whole of what is held back.
	if held := page("grouping"); !strings.Contains(held, "held since 11:05 UTC") || strings.Index(held, "held since Sep 10") > strings.Index(held, "held since 11:05 UTC") {
		t.Errorf("what is held back does not list the oldest hold first")
	}
	for _, scenario := range []string{"degraded", "unreadable"} {
		if body := page(scenario); strings.Contains(body, `<span class="figure">0</span>`) || strings.Contains(body, "Waiting on you: 0") {
			t.Errorf("the %s render counts an unreadable line as zero", scenario)
		}
	}
	// A closed pop-up is not in the render at all: a page scenario carries no
	// pop-up, a pop-up scenario carries the pop-ups it left open over the page
	// it names rather than that page again, and the one that closed both with
	// Escape carries neither.
	for _, scenario := range []string{"busy", "closed", "attention-closed", "report-closed"} {
		if strings.Contains(page(scenario), `class="popup"`) {
			t.Errorf("the %s render carries a pop-up nobody opened", scenario)
		}
	}
	for scenario, beneath := range map[string]string{"card": "busy", "grouping-error": "busy", "closed": "busy", "attention-amendment": "busy", "attention-error": "busy", "spend-days": "busy", "report": "busy"} {
		if body := page(scenario); strings.Contains(body, `class="panel `) || !strings.Contains(body, "the "+beneath+" render") {
			t.Errorf("the %s render does not stand alone over the %s render", scenario, beneath)
		}
	}
	// Every item the busy page names opens a card, from Running now and from
	// every grouping: the title and the id of each running item, and each entry
	// of a grouping, carry the item they open.
	for _, id := range []string{"yoyodyne-ifd.141.3", "yoyodyne-ifd.201", "yoyodyne-ifd.212", "yoyodyne-ifd.230"} {
		if strings.Count(page("busy"), `data-item="`+id+`"`) != 2 {
			t.Errorf("the busy render does not open %s from both its title and its id", id)
		}
	}
	for _, key := range []string{"admitted", "held", "startable", "running", "landed:today", "landed:week", "pile:held-decision", "pile:held-carry-out", "pile:directive", "attention", "spend:days"} {
		if !strings.Contains(page("busy"), `data-grouping="`+key+`"`) {
			t.Errorf("the busy render has nothing that opens the %s grouping", key)
		}
	}
	// Two groups of one kind each open their own list: its title, and its items
	// and no other group's.
	for scenario, list := range map[string]struct {
		title string
		items []string
	}{
		"grouping-first-reason":  {"Held back: are ready and sequenced behind work in flight that they would race (2 items)", []string{"item-a", "item-b"}},
		"grouping-second-reason": {"Held back: is ready, and the scheduler says why they have not started: held: the moon is in the wrong phase (1 item)", []string{"item-c"}},
		"grouping-first-parent":  {"Held back: is blocked through parent-one, which waits on work-one and holds back the items under it (1 item)", []string{"item-d"}},
		"grouping-second-parent": {"Held back: are blocked through parent-two, which waits on work-two and holds back the items under it (2 items)", []string{"item-e", "item-f"}},
	} {
		body := page(scenario)
		if !strings.Contains(body, `<h2 id="grouping-heading" class="popup-title">`+list.title+`</h2>`) {
			t.Errorf("the %s render is not titled %q", scenario, list.title)
		}
		for _, id := range []string{"item-a", "item-b", "item-c", "item-d", "item-e", "item-f"} {
			if listed := strings.Contains(body, `data-item="`+id+`"`); listed != slices.Contains(list.items, id) {
				t.Errorf("the %s render lists %s: %t, want %t", scenario, id, listed, !listed)
			}
		}
	}
	// A section whose one source could not be read says why in its error
	// state and offers no list of what it could not read; the spend, which
	// was read, still opens its month.
	for key, offered := range map[string]bool{"admitted": false, "held": false, "startable": false, "attention": false, "spend:days": true} {
		if strings.Contains(page("degraded"), `data-grouping="`+key+`"`) != offered {
			t.Errorf("the degraded render offers the %s list: %t, want %t", key, !offered, offered)
		}
	}
	// Every entry of the busy list opens a card, and every card's entry key is
	// one the list carries: the attention render names each key once as an
	// opener, and the amendment card names the item its proposer was working
	// on as an opener of its own.
	if strings.Count(page("attention"), `data-entry="`) != 11 {
		t.Errorf("the attention render does not open a card on each of the 11 entries")
	}
	// The list carries the needs-a-human line's two heads, the operator's own
	// first and a role's decision that needs his hand after it, and the entry
	// carrying a hand is under the second and never under the first.
	attention := page("attention")
	yours := strings.Index(attention, `<li class="grouping-head">Yours to decide (1)</li>`)
	hand := strings.Index(attention, `<li class="grouping-head">A role's decision that needs your hand (1)`)
	handEntry := strings.Index(attention, `data-entry="document-approval:chat-a06587022b9caf04cbbb20d8f6fe8c13/document-412.1"`)
	if yours < 0 || hand < yours || handEntry < hand {
		t.Errorf("the attention render does not put the hand entry under its own head after the operator's")
	}
	// The document waits because the project's approval setting for its kind
	// asks for a person, so its card names that setting and no work item.
	handCard := strings.Join(strings.Fields(page("attention-hand")), " ")
	if !strings.Contains(handCard, "<dt>Why it waits on you</dt>") || !strings.Contains(handCard, "approval setting for that kind of document") || !strings.Contains(handCard, "<dt>What stops the wait</dt>") || !strings.Contains(handCard, "What to type") {
		t.Errorf("the hand entry's card does not say what to type, the approval setting it waits on, and what stops the wait")
	}
	// The Blocked list says the same of it: what stops the wait, not a fix to
	// come.
	blocked := strings.Join(strings.Fields(page("busy")), " ")
	if !strings.Contains(blocked, "<dt>What stops the wait</dt> <dd>changing that setting") {
		t.Errorf("the Blocked list's row for a document waiting on its approval setting does not say what stops the wait")
	}
	for _, false_ := range []string{"yoyodyne-ifd.433.21", "no work item is admitted yet", "Ends once this lands", "What the harness cannot yet do"} {
		if strings.Contains(handCard, false_) {
			t.Errorf("the card of a document waiting on its approval setting says %q, as if a fix were still to come", false_)
		}
	}
	// A finished document to be put in place says where it goes, and waits since
	// it waited for that rather than since it was written.
	placementCard := strings.Join(strings.Fields(page("attention-placement")), " ")
	for _, said := range []string{"<dt>Goes to repository</dt> <dd>/work/intent</dd>", "<dt>Goes to file</dt> <dd>docs/designs/ownership-and-the-operator.md</dd>", "<dt>Waiting since</dt> <dd>Sep 18, 07:30 UTC</dd>"} {
		if !strings.Contains(placementCard, said) {
			t.Errorf("the placement card does not say %q", said)
		}
	}
	if !strings.Contains(page("attention-amendment"), `data-item="yoyodyne-ifd.210"`) {
		t.Errorf("the amendment card does not open the item its proposer was working on")
	}
	// Every instance the busy page lists opens its current report.
	for _, agent := range []string{"docs-pgm", "factory-pgm", "writing-pgm"} {
		if strings.Count(page("busy"), `data-report="`+agent+`"`) != 1 {
			t.Errorf("the busy render does not open %s's report from its row", agent)
		}
	}
	// A blocked instance is drawn by who it waits on, under the one word: red
	// and double on the operator alone, red and dotted on the operator and
	// somebody else, amber and dotted on somebody else alone. Its report card's
	// word has the same colour.
	for agent, drawn := range map[string][2]string{"access-pgm": {"wrong", "edge-yours"}, "release-pgm": {"wrong", "edge-waits"}, "writing-pgm": {"waiting", "edge-waits"}} {
		row, _, found := strings.Cut(page("managers-blocked"), `<h3 class="held-title">`+agent+`</h3>`)
		row = row[strings.LastIndex(row, "<li")+len("<li"):]
		if !found || !strings.Contains(row, `class="held manager tone-`+drawn[0]+` `+drawn[1]+`"`) || !strings.Contains(row, `<span class="state-word tone-`+drawn[0]+`">blocked</span>`) {
			t.Errorf("%s is not drawn as %s and %s: %s", agent, drawn[0], drawn[1], row)
		}
	}
	if !strings.Contains(page("report-blocked-on-you"), `<span class="state-word tone-wrong">blocked</span>`) {
		t.Errorf("the report card of a program manager blocked on the operator does not say so in red")
	}
	// A report card ends with what it shows and never with a file path: the
	// fixtures carry report_path, and none of it reaches a card a person reads.
	for _, scenario := range []string{"report", "report-blocked", "report-blocked-on-you", "report-unwritten"} {
		body := page(scenario)
		if strings.Contains(body, "Report file") || strings.Contains(body, "report.json") || strings.Contains(body, "/Users/somebody") {
			t.Errorf("the %s render shows the report's file path to a person", scenario)
		}
	}
	// A missed pass is said on the instance's row in the words `yoyo status`
	// uses for it, under the working word it does not change, and the card gives
	// it a field of its own: what owed it and how it was missed, when, the
	// cause, and the harness as the one to move.
	var busy readmodel.Standing
	strict(t, "standing-busy", fixture(t, "standing-busy"), &busy)
	var missed *readmodel.ProgramManagerMiss
	for _, instance := range busy.ProgramManagers {
		if instance.Agent == "docs-pgm" {
			missed = instance.MissedPass
		}
	}
	if missed == nil {
		t.Fatal("the busy fixture's docs-pgm carries no missed pass, so nothing here shows the page drawing one")
	}
	row := html.UnescapeString(page("busy"))
	for _, words := range []string{
		"its scheduled pass was cancelled before it completed at 13:45 UTC — the harness's — " + missed.Says,
	} {
		if !strings.Contains(row, words) {
			t.Errorf("the busy render does not say docs-pgm's missed pass on its row: want %q", words)
		}
	}
	// Every instance's row opens with the three lists, saying none where a list
	// is empty, ahead of its lane.
	for _, words := range []string{
		`<dt>Completed</dt> <dd>none in the last 24 hours</dd> </div> <div class="figure-row"> <dt>Handed off</dt> <dd>none in the last 24 hours</dd> </div> <div class="figure-row"> <dt>Blocked on a human</dt> <dd>none</dd> </div> <div class="figure-row"> <dt>Lane</dt>`,
	} {
		if !strings.Contains(strings.Join(strings.Fields(row), " "), words) {
			t.Errorf("the busy render's program manager rows do not open with the three lists: want %q", words)
		}
	}
	card := html.UnescapeString(strings.Join(strings.Fields(page("report-unwritten")), " "))
	for _, words := range []string{
		"<dt>Missed pass</dt>",
		"<li>its scheduled pass was cancelled before it completed</li>",
		"<li>at 13:45 UTC, recorded missed at 13:50 UTC</li>",
		"<li>cause: " + missed.Says + "</li>",
		"<li>the harness's move: its next completed pass ends this</li>",
	} {
		if !strings.Contains(card, words) {
			t.Errorf("the docs-pgm report card does not show its missed pass: want %q", words)
		}
	}
	// The three lists a lane report opens with come first on the card, each as
	// a list with one line per entry named by what it is, ahead of the summary
	// the instance wrote as prose.
	opening := html.UnescapeString(strings.Join(strings.Fields(page("report")), " "))
	completedAt, handedAt, blockedAt, statusAt, summaryAt := strings.Index(opening, "<dt>Completed</dt>"), strings.Index(opening, "<dt>Handed off</dt>"),
		strings.Index(opening, "<dt>Blocked on a human</dt>"), strings.Index(opening, "<dt>Status</dt>"), strings.Index(opening, "<dt>Summary</dt>")
	if completedAt < 0 || !(completedAt < handedAt && handedAt < blockedAt && blockedAt < statusAt && statusAt < summaryAt) {
		t.Errorf("the factory-pgm report card does not open with Completed, Handed off, and Blocked on a human ahead of its status and summary")
	}
	for _, words := range []string{
		"<li>\u201cRetire the operator's maintenance job\u201d (yoyodyne-ifd.434.9) — closed, 11:20 UTC</li>",
		"<li>\u201cMove the checkout timeout out of the hot path\u201d (yoyodyne-ifd.434.12) — admitted, to a developer, 07:58 UTC</li>",
		"<li>exchange-0123456789abcdef — asked: is developer slot 2 stuck?, to the development manager, 07:50 UTC</li>",
		"<li>\u201cRead the forge job logs behind pull request 866\u201d (yoyodyne-ifd.434.15): grant the harness's token read access to the repository's Actions — a repository setting the harness's token cannot change; since Sep 18, 16:40 UTC; cleared when the act is recorded on report-00000000000000000000000000000077</li>",
	} {
		if !strings.Contains(opening, words) {
			t.Errorf("the factory-pgm report card does not list %q", words)
		}
	}
	if card := strings.Join(strings.Fields(page("report")), " "); !strings.Contains(card, "none since its last completed pass") {
		t.Error("the factory-pgm report card does not say it has no missed pass")
	}
	// The same model fields reach both the list and the opened card for a red
	// queued merge, unfinished cleanup, and a merge the forge dropped. Live
	// checks appear only in Running, never among ended-run attention.
	var steps readmodel.Standing
	strict(t, "standing-run-steps", fixture(t, "standing-run-steps"), &steps)
	if !strings.Contains(page("run-steps"), "Checks still running") || strings.Contains(page("attention-run-steps"), "run-live") {
		t.Error("live checks must be running, absent from attention")
	}
	// A wait on GitHub's checks is never titled a developer run or drawn as a
	// run with no process, however old; a publication is never listed among the
	// developer runs; and the no-process drawing is kept for a run parked on
	// nothing.
	figure := page("running-figure")
	if strings.Count(figure, `<span class="card-kind">developer run</span>`) != 3 || strings.Contains(figure, "card-run-no-process") || strings.Contains(figure, "No process can be found") {
		t.Error("the running-figure page titles a wait or a publication as a developer run, or draws a wait as a run with no process")
	}
	if strings.Count(figure, `<p class="problem">GitHub has decided`) != 1 {
		t.Error("only the wait GitHub has decided is drawn as a problem")
	}
	if listed := page("grouping-running-figure"); strings.Contains(listed, "forward-progress") || strings.Contains(listed, "yoyodyne-ifd.420.1") {
		t.Error("the list of developer runs carries the publication or a wait")
	}
	if !strings.Contains(page("degraded"), "card-run-no-process") {
		t.Error("a run with no process and no wait has lost its drawing")
	}
	// Running now and Waiting never draw the same run, and a run with no
	// process is drawn in Waiting, saying so.
	waiting := page("waiting")
	drawn := func(id string) string {
		_, after, _ := strings.Cut(waiting, `<section id="`+id+`"`)
		body, _, _ := strings.Cut(after, "</section>")
		return body
	}
	live, held := drawn("live"), drawn("paused")
	for _, run := range []string{"run-ci-0", "run-ci-4", "run-dep", "run-epic", "run-guard", "run-forge", "run-remote", "run-dead"} {
		if strings.Contains(live, run) || !strings.Contains(held, run) {
			t.Errorf("run %s is not drawn in Waiting alone", run)
		}
	}
	if !strings.Contains(live, "run-432-1") || strings.Contains(held, "run-432-1") {
		t.Error("the run in its checks is not drawn in Running now alone")
	}
	if !strings.Contains(held, "card-run-no-process") {
		t.Error("the run with no process is not drawn as one in Waiting")
	}
	if len(steps.NeedsHuman) != 4 {
		t.Fatal("expected cleanup and dropped-merge decisions to be separate entries")
	}
	for _, entry := range steps.NeedsHuman {
		wantMover := readmodel.MoverHarness
		wantLabel := "merge stuck"
		if entry.Kind == readmodel.AttentionPublication {
			wantMover = readmodel.MoverDevelopmentManager
		}
		if entry.Kind == readmodel.AttentionOwedStep && (entry.OwedStep.PullRequest == nil || !entry.OwedStep.PullRequest.MergeQueued) {
			wantLabel = "run not finished"
		}
		if entry.Mover != wantMover || entry.Label() != wantLabel {
			t.Fatalf("wrong mover or label: %+v", entry)
		}
		scenario := "attention-" + entry.ID
		if entry.ID == "run-dropped" && entry.Kind == readmodel.AttentionOwedStep {
			scenario += "-cleanup"
		}
		card := page(scenario)
		list := page("attention-run-steps")
		for _, words := range []string{entry.What(), entry.Whose(), entry.Label()} {
			if !strings.Contains(card, words) || !strings.Contains(list, words) {
				t.Errorf("%s: list and card must both carry %q", entry.ID, words)
			}
		}
		if !strings.Contains(strings.Join(strings.Fields(card), " "), `<dt>Kind</dt> <dd>`+entry.Label()+`</dd>`) {
			t.Errorf("%s: card must show the label", entry.ID)
		}
	}
	// Only an entry the registry gives the operator says why it is his.
	if strings.Contains(page("attention-amendment"), "Why the operator's") {
		t.Error("the amendment card says why it is the operator's, and the registry gives it to the architect")
	}
	// The card acts on nothing: every button on it opens or closes a pop-up.
	for _, scenario := range []string{"attention-amendment", "attention-owed-step", "attention-carried-item", "attention-human-gate", "report", "report-blocked", "report-blocked-on-you"} {
		for _, button := range strings.Split(page(scenario), "<button")[1:] {
			if !strings.Contains(button, `data-item="`) && !strings.Contains(button, `data-entry="`) && !strings.Contains(button, `data-grouping="`) && !strings.Contains(button, `-close"`) {
				t.Errorf("the %s render carries a button that neither opens nor closes a pop-up: %.120s", scenario, button)
			}
		}
	}
	// A condition refusing every new run start opens the summary, in the read
	// model's line, ahead of the answers; with none standing the line is hidden.
	stopped := html.UnescapeString(page("summary-stopped"))
	line := "No new run can start: uncommitted changes in the primary checkout (.yoyodyne/config.yaml); commit or stash to release (since 17:48 PDT)"
	at, answers := strings.Index(stopped, line), strings.Index(stopped, `id="summary-answers"`)
	if at < 0 || answers < 0 || at > answers {
		t.Errorf("the summary-stopped render does not open its summary with the stop (line at %d, answers at %d)", at, answers)
	}
	if !strings.Contains(stopped, "waiting on the harness") {
		t.Error("the summary-stopped render does not say who can clear the stop")
	}
	if !strings.Contains(page("busy"), `id="summary-stopped" class="summary-stopped" role="alert" hidden>`) || strings.Contains(page("busy"), "No new run can start") {
		t.Error("the busy render shows a stop of every run start that its summary does not carry")
	}
	if strings.Contains(page("held"), "the harness pulls next") {
		t.Errorf("the held render offers items the harness pulls next under a banner saying it is choosing nothing")
	}
	// A run the harness stopped is never told it asks again, and there is no
	// section of provider capacity apart from the problems.
	for _, scenario := range []string{"busy", "held"} {
		problems := page(scenario)
		if at := strings.Index(problems, `<section id="factory"`); at >= 0 {
			problems = problems[at:]
			if end := strings.Index(problems[1:], "<section "); end >= 0 {
				problems = problems[:end+1]
			}
		}
		for _, entry := range strings.Split(problems, `<li class="held problem problem-degraded`)[1:] {
			if strings.Contains(entry, " stopped on ") && strings.Contains(entry, "asks the provider again by itself") {
				t.Errorf("the %s render tells a stopped run it asks again", scenario)
			}
		}
		if strings.Contains(page(scenario), "Provider capacity") || strings.Contains(page(scenario), `id="capacity"`) {
			t.Errorf("the %s render still carries a provider capacity section", scenario)
		}
	}
	// Every render is a document a browser opens as the page: the doctype, the
	// html element, and nothing of the driver's own.
	for scenario := range matrix {
		if body := page(scenario); !strings.HasPrefix(body, "<!doctype html>\n<html lang=\"en\">") || strings.Contains(body, "#document") {
			t.Errorf("the %s render is not a plain document:\n%.200s", scenario, body)
		}
	}

	if *updateRenders {
		return
	}
	entries, err := os.ReadDir(filepath.Join("testdata", "renders"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		expected, err := os.ReadFile(filepath.Join("testdata", "renders", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		actual, err := os.ReadFile(filepath.Join(out, entry.Name()))
		if err != nil {
			t.Fatalf("render.js did not write %s, which testdata/renders holds: %v", entry.Name(), err)
		}
		if !bytes.Equal(expected, actual) {
			t.Errorf("%s differs from the render under testdata/renders; run `go test ./internal/dashboard -run TestThePageRendersEverySectionInEveryState -update-renders` and review the change", entry.Name())
		}
	}
	for scenario := range matrix {
		if _, err := os.Stat(filepath.Join("testdata", "renders", scenario+".html")); err != nil {
			t.Errorf("scenario %s has no render under testdata/renders; run with -update-renders", scenario)
		}
	}
}

// The item card shows the run's routing in the read model's own lines, the
// ones `yoyo status <item>` prints, and words none of it itself.
func TestTheCardShowsTheRunsRoutingInTheModelsLines(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, script := w.get("/assets/dashboard.js", nil)
	if !strings.Contains(script, "run.routing.says.forEach") {
		t.Fatalf("the card does not show the routing's lines:\n%s", script)
	}
}
