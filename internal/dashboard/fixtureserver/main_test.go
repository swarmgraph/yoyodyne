package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// Every scenario loads from the fixtures and answers the way its name says: a
// fixture-backed one with the fixture, the pending one never, the refused one
// with its refusal. A scenario that named a fixture nobody wrote would fail at
// the terminal, which is later than a test.
func TestEveryScenarioLoadsAndAnswersAsNamed(t *testing.T) {
	dir := filepath.Join("..", "testdata", "fixtures")
	for name, s := range scenarios {
		model, err := reader(dir, s)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		standing, err := model.Standing(ctx)
		cancel()
		switch {
		case s.pending:
			if err == nil {
				t.Fatalf("%s answered a standing when it should never answer", name)
			}
		case s.refused != "":
			if err == nil || err.Error() != s.refused {
				t.Fatalf("%s refused with %v, not %q", name, err, s.refused)
			}
		default:
			if err != nil || standing.ObservedAt.IsZero() {
				t.Fatalf("%s: standing %+v, %v", name, standing, err)
			}
			throughput, err := model.Throughput(context.Background())
			if err != nil || len(throughput.Windows) != 2 {
				t.Fatalf("%s: throughput %+v, %v", name, throughput, err)
			}
			// Every item the standing names has a card behind it, so a page on
			// this scenario can open any of them, and an id nobody wrote a fixture
			// for is the tracker holding nothing.
			for _, run := range standing.Running {
				if item, err := model.WorkItem(context.Background(), run.WorkItemID); err != nil || item.ID != run.WorkItemID {
					t.Fatalf("%s: running item %s has no fixture card: %+v, %v", name, run.WorkItemID, item, err)
				}
			}
			for _, refused := range standing.NotStartable {
				if item, err := model.WorkItem(context.Background(), refused.WorkItemID); err != nil || item.ID != refused.WorkItemID {
					t.Fatalf("%s: refused item %s has no fixture card: %+v, %v", name, refused.WorkItemID, item, err)
				}
			}
			for _, startable := range standing.StartableItems {
				if item, err := model.WorkItem(context.Background(), startable.WorkItemID); err != nil || item.ID != startable.WorkItemID {
					t.Fatalf("%s: startable item %s has no fixture card: %+v, %v", name, startable.WorkItemID, item, err)
				}
			}
			// So does every item an entry of the attention line names, because
			// the entry's card opens it.
			for _, entry := range standing.NeedsHuman {
				if entry.WorkItemID == "" {
					continue
				}
				if item, err := model.WorkItem(context.Background(), entry.WorkItemID); err != nil || item.ID != entry.WorkItemID {
					t.Fatalf("%s: the item %s the %s entry names has no fixture card: %+v, %v", name, entry.WorkItemID, entry.Kind, item, err)
				}
			}
			if _, err := model.WorkItem(context.Background(), "nobody-wrote-this"); !errors.Is(err, readmodel.ErrNoSuchWorkItem) {
				t.Fatalf("%s: an id with no fixture = %v, want ErrNoSuchWorkItem", name, err)
			}
		}
	}
}

// -json prints one line per scenario -scenario names, in the order named and
// nothing else, each a URL the dashboard answers at with the token it prints;
// the server stops when its context ends.
func TestTheJSONOptionSaysWhereEachNamedScenarioIsServed(t *testing.T) {
	opts, err := parseOptions([]string{"-json", "-scenario", "quiet", "-scenario", "busy", "-scenario", "quiet", filepath.Join("..", "testdata", "fixtures")}, io.Discard)
	if err != nil {
		t.Fatalf("parseOptions() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reading, writing := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, opts, writing)
		writing.Close()
	}()

	lines := bufio.NewScanner(reading)
	var got []served
	for len(got) < 2 && lines.Scan() {
		var line map[string]string
		if err := json.Unmarshal(lines.Bytes(), &line); err != nil || len(line) != 3 {
			t.Fatalf("line %q is not one scenario's JSON, its scenario, URL and token: %v", lines.Text(), err)
		}
		got = append(got, served{Scenario: line["scenario"], URL: line["url"], Token: line["token"]})
	}
	if len(got) != 2 || got[0].Scenario != "quiet" || got[1].Scenario != "busy" {
		t.Fatalf("lines = %+v, want quiet then busy, once each", got)
	}
	for _, line := range got {
		if !strings.HasPrefix(line.URL, "http://127.0.0.1:") || line.Token == "" {
			t.Fatalf("line %+v names no loopback URL or no token", line)
		}
		request, err := http.NewRequest(http.MethodGet, line.URL+"api/standing", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+line.Token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("%s: %v", line.Scenario, err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: the standing with the printed token answered %s", line.Scenario, response.Status)
		}
	}

	cancel()
	// Whatever else run writes before it returns is read, so it is never
	// stuck writing to a pipe nobody reads.
	go func() { _, _ = io.Copy(io.Discard, reading) }()
	if err := <-done; err != nil {
		t.Fatalf("run() after its context ended = %v", err)
	}
}

// Without -json the lines are the ones meant for a person, and without
// -scenario every scenario is served.
func TestWithoutOptionsEveryScenarioIsServedInLinesForAPerson(t *testing.T) {
	opts, err := parseOptions(nil, io.Discard)
	if err != nil {
		t.Fatalf("parseOptions() error = %v", err)
	}
	if opts.json || len(opts.scenarios) != len(scenarios) || opts.dir != filepath.Join("internal", "dashboard", "testdata", "fixtures") {
		t.Fatalf("options = %+v, want every scenario, lines for a person, the checkout's fixtures", opts)
	}
}

// A scenario nobody wrote is refused by name before anything is served.
func TestAScenarioNobodyWroteIsRefused(t *testing.T) {
	_, err := parseOptions([]string{"-scenario", "nobody-wrote-this"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), `"nobody-wrote-this"`) || !strings.Contains(err.Error(), "quiet") {
		t.Fatalf("parseOptions() error = %v, want the name refused and the scenarios listed", err)
	}
}
