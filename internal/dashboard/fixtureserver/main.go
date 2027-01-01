// Command fixtureserver serves the dashboard page over the fixtures under
// internal/dashboard/testdata/fixtures, one dashboard per scenario, so the
// page can be looked at in a browser in every state without a harness behind
// it. It is what a rendered capture of each section in each state is taken
// from, and it is deliberately not part of `yoyo`: it reads fixtures rather than
// a state root, and nothing about it is a surface.
//
//	go run ./internal/dashboard/fixtureserver [-json] [-scenario name]... [-workflow file] [fixture directory]
//
// It prints one line per scenario — the scenario, the URL, and the token that
// page asks for — and serves until interrupted. -scenario, given once or more,
// serves only the scenarios it names. -json prints each line as
// {"scenario":"...","url":"...","token":"..."} instead, for a program to read,
// and then the server also stops when its standard input closes: the browser
// tests under internal/dashboard/browser start it that way. Each scenario is a dashboard of
// its own on a port of its own, bound to loopback with the same server and the
// same policy `yoyo dashboard` uses, so what the browser shows is what the
// product shows and the policy is exercised on the way.
//
// One scenario, long, is not read from fixtures as they are: it is built when
// the server starts from the busy sample, with every list the page draws as
// rows made as long as a real one gets (long.go).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/machinedash"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// scenario is one dashboard's worth of answers: which fixture each reading is
// served from, or that the reading never answers, or that it is refused.
type scenario struct {
	standing   string
	throughput string
	spend      string
	// pending is a dashboard whose readings never answer, which is what the
	// loading states are looked at under.
	pending bool
	// refused is a dashboard whose state cannot be read at all.
	refused string
	// long is the long sample (long.go), built from the busy sample's
	// fixtures rather than named ones.
	long bool
	// documents is the fixture the Design Documents page's reading is served
	// from, in place of `documents.json`.
	documents string
	// epics is the fixture the standing's mode and open epics are served
	// from, in place of what the standing fixture says of them.
	epics string
	// workItems serves the invented work items (workitems.go), and
	// workItemsOld the same from an older listing, the latest having failed.
	workItems, workItemsOld bool
	// oneDashboard serves the scenario through the one dashboard
	// (onedashboard.go), and says that dashboard's address and token.
	oneDashboard bool
	// workflow is the configuration file the Workflow page is drawn from, empty
	// for the sample's own.
	workflow string
}

// scenarios are the same pairings testdata/render.js renders, so a capture and
// a render of one name show one state, and the long sample, which only the
// browser tests open.
var scenarios = map[string]scenario{
	"quiet":      {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet"},
	"busy":       {standing: "standing-busy", throughput: "throughput-busy", spend: "spend-busy"},
	"held":       {standing: "standing-held", throughput: "throughput-busy", spend: "spend-busy"},
	"roles":      {standing: "standing-roles", throughput: "throughput-busy", spend: "spend-busy"},
	"degraded":   {standing: "standing-degraded", throughput: "throughput-degraded", spend: "spend-busy"},
	"unreadable": {standing: "standing-unreadable", throughput: "throughput-unreadable", spend: "spend-unreadable"},
	"loading":    {pending: true},
	"long":       {long: true},
	// documents is the quiet dashboard with a document tree on its Design
	// Documents page, and the documents its lines link to under documents/.
	"documents": {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", documents: "documents-tree"},
	// documents-waiting is the documents scenario with things waiting on the
	// operator, for the list on one document's page: two documents each
	// replacing a section, a proposed change to a whole document, a step only
	// a person can take, a directive, and a role's proposed change the list
	// leaves out. documents-unreadable is the same with the line unreadable,
	// and documents-decisions-unreadable with only the decisions unreadable.
	"documents-waiting":              {standing: "standing-documents-waiting", throughput: "throughput-quiet", spend: "spend-quiet", documents: "documents-tree"},
	"documents-unreadable":           {standing: "standing-unreadable", throughput: "throughput-quiet", spend: "spend-quiet", documents: "documents-tree"},
	"documents-decisions-unreadable": {standing: "standing-decisions-unreadable", throughput: "throughput-quiet", spend: "spend-quiet", documents: "documents-tree"},
	// documents-labels is the quiet dashboard with a document in every state a
	// label can have (labels.go).
	"documents-labels": {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", documents: labelSample},
	// documents-epics is documents-labels in epic mode, with the epics its
	// documents belong to (epicSample).
	"documents-epics": {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", documents: labelSample, epics: "epics-cards"},
	// epics is the quiet dashboard in epic mode with three open epics as
	// cards: one with work running, one with everything done and a long
	// history, and one waiting on the operator; goal is the quiet dashboard
	// with epic mode off.
	"epics": {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", epics: "epics-cards"},
	"goal":  {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", epics: "epics-off"},
	// work-items is the quiet dashboard with an item in every state and detail
	// in its view of the work items, and work-items-old the same out of date.
	// Every other sample whose tracker could be read has the same items where
	// its standing admits work, and none where it admits nothing.
	"work-items":     {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", workItems: true},
	"work-items-old": {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", workItems: true, workItemsOld: true},
	// one-dashboard is the work-items dashboard as the factory yoyodyne of a
	// real one dashboard, at /factories/yoyodyne/.
	"one-dashboard": {standing: "standing-quiet", throughput: "throughput-quiet", spend: "spend-quiet", workItems: true, oneDashboard: true},
	"refused":       {refused: "the state root could not be resolved: open /Users/somebody/Library/Application Support/Yoyodyne/state: permission denied"},
}

// fixtureReader is a read model that answers from fixtures. A work item is
// answered from the item fixtures by id — `item-<id>.json` — so every card a
// scenario's page can open has a fixture behind it, and an id with none is the
// tracker holding nothing under it. A program manager's report is answered the
// same way from `report-<agent>.json`.
type fixtureReader struct {
	dir        string
	standing   readmodel.Standing
	throughput readmodel.Throughput
	spend      readmodel.Spend
	pending    bool
	refused    error
	// documents names the fixture DesignDocuments answers from, empty for
	// `documents.json`.
	documents string
	// workflow is the configuration file the Workflow page is drawn from, empty
	// for the sample's own, workflow.yaml.
	workflow string
	// aliases is the original of every identifier and name the long sample
	// gave a repeat, so the card or report opened on a repeat is the one it
	// repeats.
	aliases map[string]string
}

func (r fixtureReader) WorkItem(ctx context.Context, id string) (readmodel.WorkItem, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.WorkItem{}, ctx.Err()
	}
	if r.refused != nil {
		return readmodel.WorkItem{}, r.refused
	}
	var item readmodel.WorkItem
	if original, ok := r.aliases[id]; ok {
		item, err := r.WorkItem(ctx, original)
		item.ID = id
		return item, err
	}
	if err := load(r.dir, "item-"+id, &item); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if r.standing.WorkItems != nil {
				for _, row := range r.standing.WorkItems.Items {
					if row.ID == id {
						return readmodel.WorkItem{ObservedAt: r.standing.ObservedAt, ID: id, Title: row.Title, Status: "in_progress", Priority: row.Priority}, nil
					}
				}
			}
			return readmodel.WorkItem{}, fmt.Errorf("%w: no fixture item-%s.json", readmodel.ErrNoSuchWorkItem, id)
		}
		return readmodel.WorkItem{}, err
	}
	return item, nil
}

// ProgramManagerReport answers an instance's report from the report fixtures by
// name — `report-<agent>.json` — and a name with none is the read model knowing
// no such instance.
func (r fixtureReader) ProgramManagerReport(ctx context.Context, agent string) (readmodel.ProgramManagerReport, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.ProgramManagerReport{}, ctx.Err()
	}
	if r.refused != nil {
		return readmodel.ProgramManagerReport{}, r.refused
	}
	var answer readmodel.ProgramManagerReport
	if original, ok := r.aliases[agent]; ok {
		answer, err := r.ProgramManagerReport(ctx, original)
		answer.Instance.Agent = agent
		return answer, err
	}
	if err := load(r.dir, "report-"+agent, &answer); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return readmodel.ProgramManagerReport{}, fmt.Errorf("%w: no fixture report-%s.json", readmodel.ErrNoSuchProgramManager, agent)
		}
		return readmodel.ProgramManagerReport{}, err
	}
	return answer, nil
}

func (r fixtureReader) Standing(ctx context.Context) (readmodel.Standing, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.Standing{}, ctx.Err()
	}
	return r.standing, r.refused
}

func (r fixtureReader) Throughput(ctx context.Context) (readmodel.Throughput, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.Throughput{}, ctx.Err()
	}
	return r.throughput, r.refused
}

func (r fixtureReader) Spend(ctx context.Context) (readmodel.Spend, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.Spend{}, ctx.Err()
	}
	return r.spend, r.refused
}

// Backlog answers from `backlog.json` where the fixtures hold one, and with an
// empty backlog where they do not, so every scenario serves the route.
func (r fixtureReader) Backlog(ctx context.Context) (readmodel.Backlog, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.Backlog{}, ctx.Err()
	}
	if r.refused != nil {
		return readmodel.Backlog{}, r.refused
	}
	var answer readmodel.Backlog
	if err := load(r.dir, "backlog", &answer); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return readmodel.Backlog{Items: []readmodel.BacklogItem{}}, nil
		}
		return readmodel.Backlog{}, err
	}
	return answer, nil
}

// DesignDocuments answers from `documents.json` where the fixtures hold one,
// and with an empty reading where they do not, so every scenario serves the
// route.
func (r fixtureReader) DesignDocuments(ctx context.Context) (readmodel.DesignDocuments, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.DesignDocuments{}, ctx.Err()
	}
	if r.refused != nil {
		return readmodel.DesignDocuments{}, r.refused
	}
	if r.documents == labelSample {
		answer := labelledReading()
		answer.LabelTree()
		return answer, nil
	}
	var answer readmodel.DesignDocuments
	name := "documents"
	if r.documents != "" {
		name = r.documents
	}
	if err := load(r.dir, name, &answer); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return readmodel.DesignDocuments{Documents: []readmodel.DesignDocument{}}, nil
		}
		return readmodel.DesignDocuments{}, err
	}
	// A revision this sample has waiting on the operator is his on the tree too.
	for _, waiting := range r.standing.NeedsHuman {
		for at := range answer.Tree {
			if waiting.DocumentApproval != nil && waiting.Mover.IsOperator() && answer.Tree[at].ID == waiting.DocumentApproval.Document {
				answer.Tree[at].Stage.Yours = true
			}
		}
	}
	answer.LabelTree()
	return answer, nil
}

// historyFolder is where the fixtures hold a document's landed changes: the
// document's file as each left it, named <seconds since 1970>-<commit>.md.
func (r fixtureReader) historyFolder(path string) string {
	return filepath.Join(r.dir, "documents", "history", strings.TrimSuffix(filepath.Base(path), ".md"))
}

// DocumentLandings answers a document's landed changes from its history
// folder, newest first. A document with none has no landed change.
func (r fixtureReader) DocumentLandings(ctx context.Context, _, path string, limit int) ([]doccoverage.Commit, error) {
	entries, err := os.ReadDir(r.historyFolder(path))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	commits := []doccoverage.Commit{}
	for _, entry := range entries {
		seconds, commit, _ := strings.Cut(strings.TrimSuffix(entry.Name(), ".md"), "-")
		at, err := strconv.ParseInt(seconds, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("the landed change %s: %w", entry.Name(), err)
		}
		commits = append(commits, doccoverage.Commit{ID: commit, At: time.Unix(at, 0).UTC()})
	}
	sort.Slice(commits, func(i, j int) bool { return commits[i].At.After(commits[j].At) })
	return commits[:min(limit, len(commits))], ctx.Err()
}

// DocumentText answers one document's file as its history folder holds it at an
// earlier commit, and otherwise from the fixtures' documents folder by its file
// name, whatever the commit. A file with none is Git holding nothing at that
// path.
func (r fixtureReader) DocumentText(ctx context.Context, commit, path string) ([]byte, error) {
	if r.pending {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if r.refused != nil {
		return nil, r.refused
	}
	if r.documents == labelSample {
		return labelledText(path)
	}
	if held, err := filepath.Glob(filepath.Join(r.historyFolder(path), "*-"+commit+".md")); err == nil && len(held) == 1 {
		return os.ReadFile(held[0])
	}
	return os.ReadFile(filepath.Join(r.dir, "documents", filepath.Base(path)))
}

// WaitingOverlaps answers from the fixtures' waiting-overlaps.json, by document;
// one it does not name has no change waiting.
func (r fixtureReader) WaitingOverlaps(ctx context.Context, document string) (readmodel.WaitingOverlaps, error) {
	answers := map[string]readmodel.WaitingOverlaps{}
	if err := load(r.dir, "waiting-overlaps", &answers); err != nil {
		return readmodel.WaitingOverlaps{}, err
	}
	return answers[document], ctx.Err()
}

// WaitingChanges answers from the changes the same file gives.
func (r fixtureReader) WaitingChanges(ctx context.Context, document string) ([]readmodel.WaitingChange, error) {
	waiting, err := r.WaitingOverlaps(ctx, document)
	return waiting.Changes, err
}

// WorkItemTitles answers from the title each item-<id>.json holds.
func (r fixtureReader) WorkItemTitles(ctx context.Context) (*readmodel.WorkItemTitles, error) {
	held, err := filepath.Glob(filepath.Join(r.dir, "item-*.json"))
	if err != nil {
		return nil, err
	}
	items := make([]beads.WorkItem, len(held))
	for i, path := range held {
		if err := load(r.dir, strings.TrimSuffix(filepath.Base(path), ".json"), &items[i]); err != nil {
			return nil, err
		}
	}
	return readmodel.NewWorkItemTitles(items), ctx.Err()
}

// deliveryFixture is what delivery-records.json holds: the work linked to the
// sample documents' passages, the epics it is in and what landed for it.
type deliveryFixture struct {
	Items []struct {
		ID, Title, Status, Notes string
		AdmittedBy               domain.AgentRole `json:"admitted_by"`
	}
	Epics  []readmodel.EpicItems
	Goals  []goal.Goal
	Merges []doccoverage.Merge
	Older  int
	// Landed is the merge queue's record of a landing for each item.
	Landed map[string]doccoverage.Commit
}

// DeliveryRecords answers from delivery-records.json, and each record holds
// nothing where the fixtures have none.
func (r fixtureReader) DeliveryRecords() readmodel.DeliveryRecords {
	held := sync.OnceValues(func() (deliveryFixture, error) {
		var fixture deliveryFixture
		if err := load(r.dir, "delivery-records", &fixture); err != nil && !errors.Is(err, os.ErrNotExist) {
			return deliveryFixture{}, err
		}
		return fixture, nil
	})
	return readmodel.DeliveryRecords{
		Items: func(context.Context) ([]beads.WorkItem, error) {
			fixture, err := held()
			var items []beads.WorkItem
			for _, each := range fixture.Items {
				item := beads.WorkItem{ID: each.ID, Title: each.Title, Status: each.Status, Notes: each.Notes}
				item.Origin.AdmittedBy = each.AdmittedBy
				items = append(items, item)
			}
			return items, err
		},
		Epics: func() ([]readmodel.EpicItems, error) { fixture, err := held(); return fixture.Epics, err },
		Goals: func() (goal.Set, error) {
			fixture, err := held()
			return goal.Set{Sources: []string{"sample-goals"}, Goals: fixture.Goals}, err
		},
		Queues: func() (readmodel.MergeQueues, error) {
			fixture, err := held()
			return fixtureQueues{landed: fixture.Landed}, err
		},
		Merges: func(context.Context, string, int) ([]doccoverage.Merge, int, error) {
			fixture, err := held()
			return fixture.Merges, fixture.Older, err
		},
	}
}

// verificationFixture is what verification-records.json holds: the runs of the
// checks on main and each document's latest check. A document's landed changes
// and the runs are in one order, by commit, oldest first, in Commits.
type verificationFixture struct {
	Commits   []string
	Runs      []runstate.MainCheckRun
	Documents map[string]doccoverage.CheckResult
}

// VerificationRecords answers from verification-records.json, and each record
// holds nothing where the fixtures have none.
func (r fixtureReader) VerificationRecords() readmodel.VerificationRecords {
	held := sync.OnceValues(func() (verificationFixture, error) {
		var fixture verificationFixture
		if err := load(r.dir, "verification-records", &fixture); err != nil && !errors.Is(err, os.ErrNotExist) {
			return verificationFixture{}, err
		}
		return fixture, nil
	})
	return readmodel.VerificationRecords{
		MainChecks: func() (readmodel.RecordedMainChecks, error) {
			fixture, err := held()
			return readmodel.RecordedMainChecks{Runs: fixture.Runs}, err
		},
		AtOrAfter: func(_ context.Context, given, commit string) (bool, error) {
			fixture, err := held()
			return slices.Index(fixture.Commits, commit) >= slices.Index(fixture.Commits, given), err
		},
		DocumentChecks: func() (map[string]doccoverage.CheckResult, error) {
			fixture, err := held()
			return fixture.Documents, err
		},
	}
}

// fixtureQueues is one merge queue holding a landing for each item given.
type fixtureQueues struct {
	readmodel.MergeQueues
	landed map[string]doccoverage.Commit
}

func (q fixtureQueues) Keys() ([]runstate.MergeQueueKey, error) {
	return []runstate.MergeQueueKey{{TargetBranch: "main"}}, nil
}

func (q fixtureQueues) Entries(runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error) {
	var entries []runstate.MergeQueueEntry
	for item := range q.landed {
		entries = append(entries, runstate.MergeQueueEntry{EntryID: item, WorkItemID: item})
	}
	return entries, nil
}

func (q fixtureQueues) Landing(_ runstate.MergeQueueKey, item string) (runstate.MergeQueueLanding, bool, error) {
	landed, found := q.landed[item]
	return runstate.MergeQueueLanding{Completion: &runstate.MergeQueueCompletion{Landed: landed.ID, QueueAt: landed.At}}, found, nil
}

// Delivery answers no scenario's delivery page yet: that page is drawn by its
// own work, and until then every scenario's delivery reading is the empty one.
func (r fixtureReader) Delivery(ctx context.Context) (readmodel.Delivery, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.Delivery{}, ctx.Err()
	}
	return readmodel.Delivery{}, r.refused
}

// WorkflowPicture is drawn from a configuration file, loaded as the harness
// loads one and read again each time, so a test may change it.
func (r fixtureReader) WorkflowPicture(ctx context.Context) (readmodel.WorkflowPicture, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.WorkflowPicture{}, ctx.Err()
	}
	if r.refused != nil {
		return readmodel.WorkflowPicture{}, r.refused
	}
	path := r.workflow
	if path == "" {
		path = filepath.Join(r.dir, "workflow.yaml")
	}
	// No definition a test's file names has been activated.
	activations := func(config.Resolved) (config.RoleActivationCheck, error) {
		return func(config.RoleDefinition) error { return errors.New("not activated") }, nil
	}
	loaded, unread, err := config.LoadForDrawing(path, activations)
	if err != nil {
		return readmodel.WorkflowPicture{}, err
	}
	picture := readmodel.ReadWorkflowPicture(loaded, unread, chat.MayGive)
	picture.Steps = readmodel.ReadRunSteps(loaded, unread, orchestrator.DeliverySteps(loaded, path), chat.MayGive)
	return picture, nil
}

// Accomplishment answers from `accomplishment.json` where the fixtures hold
// one, and with an empty reading where they do not, so every scenario serves
// the route.
func (r fixtureReader) Accomplishment(ctx context.Context) (readmodel.Accomplishment, error) {
	if r.pending {
		<-ctx.Done()
		return readmodel.Accomplishment{}, ctx.Err()
	}
	if r.refused != nil {
		return readmodel.Accomplishment{}, r.refused
	}
	var answer readmodel.Accomplishment
	if err := load(r.dir, "accomplishment", &answer); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return readmodel.Accomplishment{Roles: []readmodel.RoleAccomplishment{}, Weeks: []readmodel.WeekAccomplishment{}}, nil
		}
		return readmodel.Accomplishment{}, err
	}
	return answer, nil
}

func load(dir, name string, into any) error {
	body, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}

func reader(dir string, s scenario) (dashboard.Reader, error) {
	r := fixtureReader{dir: dir, workflow: s.workflow, pending: s.pending, documents: s.documents}
	if s.refused != "" {
		r.refused = errors.New(s.refused)
	}
	if s.long {
		sample, err := buildLong(dir)
		if err != nil {
			return nil, fmt.Errorf("the long sample: %w", err)
		}
		r.aliases = sample.aliases
		if err := decode(sample.standing, &r.standing); err != nil {
			return nil, fmt.Errorf("the long sample's standing: %w", err)
		}
		if err := decode(sample.throughput, &r.throughput); err != nil {
			return nil, fmt.Errorf("the long sample's throughput: %w", err)
		}
		if err := decode(sample.spend, &r.spend); err != nil {
			return nil, fmt.Errorf("the long sample's spend: %w", err)
		}
		r.standing.WorkItems = longWorkItems(r.standing.ObservedAt)
		return r, nil
	}
	if s.standing != "" {
		if err := load(dir, s.standing, &r.standing); err != nil {
			return nil, err
		}
	}
	if s.documents != "" {
		items, err := r.DeliveryRecords().Items(context.Background())
		if err != nil {
			return nil, err
		}
		r.standing.NameServedPassages(items)
	}
	if s.epics != "" {
		r.standing.Epics = &readmodel.Epics{}
		if err := load(dir, s.epics, r.standing.Epics); err != nil {
			return nil, err
		}
	}
	switch {
	case s.workItems || r.standing.Admitted > 0:
		r.standing.WorkItems = everyWorkItem(r.standing.ObservedAt)
	case s.standing != "" && r.standing.NotStartableProblem == "":
		r.standing.WorkItems = noWorkItems(r.standing.ObservedAt)
	}
	if s.documents == labelSample && s.epics != "" {
		nameEpicSample(&r.standing)
	} else if s.documents != "" {
		r.standing.NameDocumentWork(nil, nil, nil, nil)
	}
	if s.workItemsOld {
		failed := r.standing.ObservedAt
		r.standing.TrackerListing = &readmodel.TrackerListingAge{TakenAt: failed.Add(-20 * time.Minute), Failure: "the tracker is locked by another command", FailedAt: &failed}
	}
	if s.throughput != "" {
		if err := load(dir, s.throughput, &r.throughput); err != nil {
			return nil, err
		}
	}
	if s.spend != "" {
		if err := load(dir, s.spend, &r.spend); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// options are what the command line asked for: where the fixtures are, which
// scenarios to serve, and whether to say where each is in lines a program reads.
type options struct {
	dir       string
	json      bool
	scenarios []string
	// workflow is the configuration file to draw the Workflow page from.
	workflow string
}

// scenarioNames collects -scenario, which may be given more than once.
type scenarioNames []string

func (n *scenarioNames) String() string { return strings.Join(*n, ",") }

func (n *scenarioNames) Set(name string) error {
	if _, ok := scenarios[name]; !ok {
		return fmt.Errorf("no scenario is called %q; the scenarios are %s", name, strings.Join(allScenarios(), ", "))
	}
	*n = append(*n, name)
	return nil
}

func allScenarios() []string {
	names := make([]string, 0, len(scenarios))
	for name := range scenarios {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// parseOptions reads the command line, saying on stderr what is wrong with it
// where something is.
func parseOptions(args []string, stderr io.Writer) (options, error) {
	flags := flag.NewFlagSet("fixtureserver", flag.ContinueOnError)
	flags.SetOutput(stderr)
	asJSON := flags.Bool("json", false, "print one JSON line per scenario, {\"scenario\",\"url\",\"token\"}, for a program to read, and stop when standard input closes")
	var named scenarioNames
	flags.Var(&named, "scenario", "serve only this scenario; may be given more than once")
	workflow := flags.String("workflow", "", "the configuration file the Workflow page is drawn from (default: workflow.yaml among the fixtures)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: fixtureserver [-json] [-scenario name]... [-workflow file] [fixture directory]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	opts := options{
		dir:       filepath.Join("internal", "dashboard", "testdata", "fixtures"),
		json:      *asJSON,
		scenarios: allScenarios(),
		workflow:  *workflow,
	}
	if flags.NArg() > 1 {
		err := fmt.Errorf("one fixture directory at most, not %d", flags.NArg())
		fmt.Fprintln(stderr, err)
		flags.Usage()
		return options{}, err
	}
	if flags.NArg() == 1 {
		opts.dir = flags.Arg(0)
	}
	if len(named) > 0 {
		seen := map[string]bool{}
		opts.scenarios = opts.scenarios[:0]
		for _, name := range named {
			if !seen[name] {
				seen[name] = true
				opts.scenarios = append(opts.scenarios, name)
			}
		}
	}
	return opts, nil
}

// served is the line -json prints for one scenario.
type served struct {
	Scenario string `json:"scenario"`
	URL      string `json:"url"`
	Token    string `json:"token"`
}

// run serves every scenario opts names until ctx ends, saying where each is on
// out as it starts listening. A scenario that cannot start stops the ones
// already started and is the error returned.
func run(ctx context.Context, opts options, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Two servers at most for one scenario: its dashboard and the one dashboard.
	stopped := make(chan error, 2*len(opts.scenarios))
	serving := 0
	wait := func() []error {
		var problems []error
		for ; serving > 0; serving-- {
			if err := <-stopped; err != nil {
				problems = append(problems, err)
			}
		}
		return problems
	}
	fail := func(err error) error {
		cancel()
		return errors.Join(append([]error{err}, wait()...)...)
	}
	encoder := json.NewEncoder(out)
	for _, name := range opts.scenarios {
		sample := scenarios[name]
		sample.workflow = opts.workflow
		model, err := reader(opts.dir, sample)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", name, err))
		}
		server, err := dashboard.New("yoyodyne", model)
		if err != nil {
			return fail(err)
		}
		url, err := server.Listen(0)
		if err != nil {
			return fail(err)
		}
		token := server.Token()
		var through *machinedash.Server
		if scenarios[name].oneDashboard {
			if through, url, token, err = throughTheOneDashboard(server); err != nil {
				return fail(fmt.Errorf("%s: %w", name, err))
			}
		}
		go func() { stopped <- server.Serve(ctx) }()
		serving++
		if through != nil {
			go func() { stopped <- through.Serve(ctx) }()
			serving++
		}
		if opts.json {
			err = encoder.Encode(served{Scenario: name, URL: url, Token: token})
		} else {
			_, err = fmt.Fprintf(out, "%-11s %s  token %s\n", name, url, token)
		}
		if err != nil {
			return fail(err)
		}
	}
	if !opts.json {
		fmt.Fprintln(out, "serving every scenario until interrupted; paste each token into its page")
	}
	<-ctx.Done()
	return errors.Join(wait()...)
}

func main() {
	opts, err := parseOptions(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if opts.json {
		// A program that started the server holds its standard input open, so
		// the server ends with that program however it ends, rather than
		// outliving a test run that was killed before it could stop it.
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			stop()
		}()
	}
	if err := run(ctx, opts, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
