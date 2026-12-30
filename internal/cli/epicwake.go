package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// epicWakes starts the three roles' passes from the events of the named epics
// while epic mode is on (docs/designs/epic-mode-design.md, section 9, "When each
// role runs"): which are owed is read from the standing status shows
// (readmodel.EpicWakeEvents), and internal/epicwake paces them. While epic mode
// is off nothing is read or written. Inside the scheduler that standing is the
// picture it keeps between pulls (parts.kept), not one built at every pull.
type epicWakes struct {
	parts      components
	configPath string
}

func (e epicWakes) Owed(ctx context.Context) (orchestrator.EpicWakeDue, error) {
	product := e.parts.config.Product.ID
	record, err := epicscope.Read(e.parts.stateRoot, product)
	if err != nil || !record.On() {
		return orchestrator.EpicWakeDue{}, err
	}
	on := orchestrator.EpicWakeDue{On: true}
	view, err := epicprogress.Read(e.parts.stateRoot, product, record)
	if err != nil {
		return on, err
	}
	if e.parts.reports == nil {
		return on, errors.New("the reports are not wired, so what waits on each role cannot be read")
	}
	reports, err := e.parts.reports.List()
	if err != nil {
		return on, fmt.Errorf("read the reports: %w", err)
	}
	handlings, err := e.parts.reports.Handlings()
	if err != nil {
		return on, fmt.Errorf("read what became of the reports: %w", err)
	}
	// The picture is the one the scheduler keeps, built again only after five
	// minutes, a report filed or handled, a pass or run it started ending, or a
	// change to the named epics (keptstanding.go).
	standing := e.parts.kept.forEvents(ctx, e.configPath, standingKey(record, reports, handlings))
	// Where an epic stands not being read is not its steps being settled: the
	// events are kept as they are until a reading can say.
	if standing.Epics == nil {
		return on, errors.New("where the named epics stand could not be read")
	}
	for _, open := range standing.Epics.Open {
		if open.State == "" {
			return on, fmt.Errorf("where epic %s stands could not be worked out: %s", open.WorkItemID, open.Problem)
		}
	}
	store, err := epicwake.Open(e.parts.stateRoot, product, time.Now)
	if err != nil {
		return on, err
	}
	// A question owed the operator about a document kept waiting is filed before
	// the events are read; one that could not be filed is tried at the next pull.
	if err := e.askHeldDocuments(standing.Epics.HeldDocuments, reports); err != nil {
		on.Problems = append(on.Problems, fmt.Sprintf("the question to you about a document kept waiting for the epics could not be filed, and is tried again at the next pull: %v", err))
	}
	// The conversation that wrote a document the operator answered about is told
	// his answer; one that could not be told is told at the next pull.
	if conversations, err := runstate.NewConversationStore(e.parts.stateRoot, product); err != nil {
		on.Problems = append(on.Problems, fmt.Sprintf("the conversations could not be opened to tell a document's writer your answer about it, and are tried again at the next pull: %v", err))
	} else if err := tellAnswers(e.parts.stateRoot, product, record, conversations, time.Now()); err != nil {
		on.Problems = append(on.Problems, fmt.Sprintf("a document's writer could not yet be told your answer about it, and is told at the next pull: %v", err))
	}
	events := readmodel.EpicWakeEvents(standing.Epics, record, view, reports, handlings)
	on.Due, err = store.Owed(events)
	if err != nil {
		return on, err
	}
	paced, err := epicwake.Read(e.parts.stateRoot, product)
	if err != nil {
		return on, err
	}
	on.Waiting = paced.Waiting()
	on.Epics, on.Reports = epicBriefs(record, view, standing.Epics), eventReports(events, reports)
	on.HeldForDevelopmentManager = readmodel.RenderHeldDocuments(standing.DocumentsHeld)
	return on, nil
}

// epicBriefs is what a pass an event started is told of each open epic: its
// title, its description as copied when the operator named it, the title of
// each item, from the copy the operator's act kept or, for a piece that joined,
// as the read model names it, and what its checks found once one has not passed.
func epicBriefs(record epicscope.Record, view epicprogress.View, standing *readmodel.Epics) map[string]orchestrator.EpicBrief {
	titles := map[string]string{}
	for _, open := range standing.Open {
		titles[open.WorkItemID] = open.Title
	}
	briefs := map[string]orchestrator.EpicBrief{}
	for _, epic := range record.OpenEpics() {
		brief := orchestrator.EpicBrief{Title: titles[epic.WorkItemID], Description: epic.Description, Items: map[string]string{}}
		for _, member := range epic.Members {
			if member.Text != nil {
				brief.Items[member.WorkItemID] = member.Text.Title
			}
		}
		for _, item := range view.Items(epic) {
			if _, named := brief.Items[item]; !named {
				brief.Items[item] = ""
			}
		}
		// Once a check has not passed, every check's findings go with the epic, so
		// a role woken to decide after one reads what each found and the commit it
		// read rather than the epic's notes.
		entry, _ := view.Entry(epicprogress.Of(epic))
		if slices.ContainsFunc(entry.Checks, func(check epicprogress.Check) bool { return !check.Passed() }) {
			brief.Checks = epicprogress.ChecksSaid(epic, entry)
		}
		briefs[epic.WorkItemID] = brief
	}
	return briefs
}

// eventReports is each report that is one of the events, by its identifier.
func eventReports(events []epicwake.Event, reports []report.Report) map[string]report.Report {
	wanted := map[string]bool{}
	for _, event := range events {
		if event.Report != "" {
			wanted[event.Report] = true
		}
	}
	found := map[string]report.Report{}
	for _, reported := range reports {
		if wanted[reported.ID] {
			found[reported.ID] = reported
		}
	}
	return found
}

// carriesEpicWork answers whether a role has a conversation a pass for an
// epic's event could be taken in: an enabled recurring task that wakes it, which
// is what such a pass is a firing of (orchestrator's taskOf). Work sent back to
// a role without one would wait on nobody, so internal/epicwake refuses it.
func carriesEpicWork(tasks map[string]config.RecurringTask) func(domain.AgentRole) bool {
	return func(role domain.AgentRole) bool {
		for _, task := range tasks {
			if task.Enabled && task.Role == role {
				return true
			}
		}
		return false
	}
}

// conversationEpicSendBack wires the Lead Product Manager's sending back of epic
// work that moved up to her, for her conversation and for no other. It writes
// the same record `yoyo epic send-back` writes, and names her as the sender.
func conversationEpicSendBack(parts components, role domain.AgentRole) chat.EpicSendBack {
	if role != domain.RoleProductManager {
		return nil
	}
	return epicSendBack{stateRoot: parts.stateRoot, product: parts.config.Product.ID, tasks: parts.config.RecurringTasks}
}

type epicSendBack struct {
	stateRoot string
	product   domain.ProductID
	tasks     map[string]config.RecurringTask
}

func (s epicSendBack) SendBack(workItemID, reason string) ([]epicwake.Kept, error) {
	store, err := epicwake.Open(s.stateRoot, s.product, time.Now)
	if err != nil {
		return nil, err
	}
	return store.SendBack(workItemID, reason, epicwake.SentByLeadProductManager, carriesEpicWork(s.tasks))
}

func (e epicWakes) Woken(role domain.AgentRole, pass string, events []epicwake.Kept) error {
	store, err := epicwake.Open(e.parts.stateRoot, e.parts.config.Product.ID, time.Now)
	if err != nil {
		return err
	}
	if err := store.Woken(role, pass, events); err != nil {
		return err
	}
	return e.heldDocumentsWoken(pass, events)
}

func (e epicWakes) Ended(pass string, fired orchestrator.Fired) error {
	store, err := epicwake.Open(e.parts.stateRoot, e.parts.config.Product.ID, time.Now)
	if err != nil {
		return err
	}
	ended := store.EndedWith(pass, epicwake.Ended{
		CostUSD: fired.CostUSD, Known: orchestrator.EpicWakeKnown(fired), Turns: fired.Turns, SentBytes: fired.SentBytes,
		OutOfTurns: fired.OutOfTurns, Documents: fired.Documents,
	})
	return errors.Join(ended, maystart.DocumentPassEnded(e.parts.stateRoot, e.parts.config.Product.ID, pass, time.Now()))
}
