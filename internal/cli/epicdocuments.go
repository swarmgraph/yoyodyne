package cli

// The open epics a conversation's documents are judged against while epic mode
// is on (internal/chat/epicdocuments.go). The code a member touches is found as
// docs/designs/design-document-upkeep.md, section 3, says: the paths its text
// and the documents answering it name, and the paths its runs changed.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// epicDocumentScope satisfies chat.EpicDocuments for one product.
type epicDocumentScope struct {
	parts   components
	tracker interface {
		ShowMany(ctx context.Context, ids []string) (map[string]beads.WorkItem, error)
	}
}

func conversationEpicDocuments(parts components, tracker beads.Client) epicDocumentScope {
	return epicDocumentScope{parts: parts, tracker: tracker}
}

func (e epicDocumentScope) DocumentScope(ctx context.Context, role domain.AgentRole, code bool) (maystart.Scope, error) {
	record, err := epicscope.Read(e.parts.stateRoot, e.parts.config.Product.ID)
	if err != nil || !record.On() {
		return maystart.Scope{}, err
	}
	view, err := epicprogress.Read(e.parts.stateRoot, e.parts.config.Product.ID, record)
	if err != nil {
		return maystart.Scope{}, err
	}
	open := record.OpenEpics()
	var ids []string
	for _, epic := range open {
		ids = append(ids, epic.WorkItemID)
		ids = append(ids, view.Items(epic)...)
	}
	items, err := e.tracker.ShowMany(ctx, ids)
	if err != nil {
		return maystart.Scope{}, err
	}
	touches := e.touches(code)
	scope := maystart.Scope{On: true}
	for _, epic := range open {
		entry := maystart.ScopeEpic{ID: epic.WorkItemID, Title: items[epic.WorkItemID].Title}
		var members []beads.WorkItem
		for _, id := range view.Items(epic) {
			if item, found := items[id]; found && item.Status != "closed" {
				members = append(members, item)
			}
		}
		backlog.Sort(members)
		for _, item := range members {
			entry.Members = append(entry.Members, maystart.ScopeMember{
				ID:        item.ID,
				Title:     item.Title,
				ForWriter: role == domain.RoleArchitect && item.HasLabel(domain.NeedsDesignLabel) || item.Executor.Role() == role,
				Touches:   touches(ctx, item),
			})
		}
		scope.Epics = append(scope.Epics, entry)
	}
	return scope, nil
}

// touches is how the code a member touches is found, or nothing where it is
// not wanted. Documents that cannot be read name no paths, and a run whose
// change cannot be read adds none: what is found is what is compared.
func (e epicDocumentScope) touches(code bool) func(context.Context, beads.WorkItem) []string {
	if !code {
		return func(context.Context, beads.WorkItem) []string { return nil }
	}
	root := e.parts.repository
	var documents []doccoverage.Document
	if set, err := artifact.StoreFor(root, e.parts.config.Product).Load(); err == nil {
		documents = doccoverage.Documents(set, invariant.Set{})
	}
	exists := func(relative string) bool {
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(relative)))
		return err == nil
	}
	git := doccoverage.Git{Process: e.parts.runner, Directory: root}
	return func(ctx context.Context, item beads.WorkItem) []string {
		paths := doccoverage.NamedPaths([]string{item.Title, item.Description, item.Design, item.AcceptanceCriteria, item.Notes}, documents, exists)
		if e.parts.store == nil {
			return paths
		}
		runs, err := e.parts.store.Runs(item.ID)
		if err != nil {
			return paths
		}
		for _, run := range runs {
			changed := runChanged(ctx, git, run)
			for _, file := range changed {
				if !slices.Contains(paths, file) {
					paths = append(paths, file)
				}
			}
		}
		return paths
	}
}

// runChanged is the files a run's change touched, from the commit it started on
// to the last commit the harness made in it, and none where either is unknown.
func runChanged(ctx context.Context, git doccoverage.Git, run runstate.State) []string {
	base, head := strings.TrimSpace(run.BaseCommit), strings.TrimSpace(run.HarnessCommit)
	if base == "" || head == "" || run.Document != nil {
		return nil
	}
	files, err := git.ChangedBetween(ctx, base, head)
	if err != nil {
		return nil
	}
	return files
}
