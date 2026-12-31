package cli

// Where the schedule meets a role's conversation, and where an operator reads
// what the schedule produced.
//
// A recurring task is wired into the pull for the reason the stopped-work
// delivery beside it is: a firing is conversation turns, and the pull is where
// the harness is already deciding what to do next. It is deliberately not a
// separate daemon, a cron entry, or a launchd job. Every one of those is a second
// thing to install, a second thing to notice has died, and — worst of the three —
// a second invoker of a role, which the harness is the only thing that does.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/factoryflow"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/forgehygiene"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// recurringTrigger wires the schedule over parts that are already built, so a
// firing happens in the role's own recorded conversation and its report lands
// beside the run state everything else durable lives in.
//
// A project that schedules nothing gets no trigger at all rather than one with an
// empty schedule: the pull then does not carry the field, and nothing about a
// pass mentions a schedule that does not exist. It returns the interface rather
// than the concrete trigger so that "nothing scheduled" is a nil the pull can
// actually test — a typed nil pointer in an interface field is not nil, and the
// pass would call through it.
func recurringTrigger(parts components, configPath string, stderr io.Writer) orchestrator.ScheduleRecurring {
	instances := programManagerPasses(parts)
	architect := architectConfigured(parts.config)
	if len(parts.config.RecurringTasks) == 0 && len(instances) == 0 && !architect {
		return nil
	}
	trigger := &orchestrator.Trigger{
		// The schedule as this pull read the configuration, so a cadence changed
		// under a running session takes effect at the next pull like every other
		// configured value.
		Tasks: parts.config.RecurringTasks,
		// Where a firing is claimed and paced, so one task fires once per cadence
		// however many sessions are polling.
		Claims:       parts.store.Sweeps(),
		Availability: machineAvailability(parts),
		// Nothing is fired and nobody summoned while the state is being moved to
		// the new home.
		Moving: parts.moving,
		// Whether a pass may start under the epics the operator named.
		MayStart:     parts.mayStart(),
		WouldStart:   parts.wouldStart(),
		EpicsChanged: func() time.Time { return epicscope.ChangedAt(parts.stateRoot, parts.config.Product.ID) },
		// One reading of the tracker as each pass's account is recorded, so the
		// work items the account names are kept beside it.
		WorkItemTitles: func(ctx context.Context) *readmodel.WorkItemTitles {
			titles, _ := readmodel.ReadWorkItemTitles(ctx, readmodel.Sources{Tracker: parts.tracker(), TrackerTimeout: trackerCommandTimeout, TrackerPrefixes: []string{string(parts.config.Product.ID)}})
			return titles
		},
		Reports:            parts.store.Sweeps(),
		Roles:              roleConversation{configPath: configPath, stderr: stderr, config: parts.config},
		MissingReportLimit: parts.config.Execution.MissingReportLimit(),
		ConversationWork: sweepConversationWork{
			items:         withTrackerRecords(chatTracker(parts.runner, parts.repository), parts.trackerListings, parts.trackerSlowCalls),
			roots:         documentRoots(parts.config.Product, parts.repository),
			homes:         documentHomes(parts.config.Product),
			runs:          parts.store,
			conversations: publicationConversations(parts),
			followUps:     finishedFollowUps(parts),
		},
		// Where the note goes on an item first in a pass's order that the pass
		// did not take, so the item itself says it was passed over.
		ItemNotes:  trackerNotes{tracker: chatTracker(parts.runner, parts.repository)},
		Repository: parts.repository,
		// The same pause every run, turn, and delivery reads. A firing is a
		// provider invocation, so `yoyo pause` covers it exactly as it covers them.
		Holds: parts.holds,
		// And the provider answering nobody, so a firing due while it stands
		// records the wait rather than a turn that failed — and, once the probe
		// interval has passed, fires into it to find out whether it still does.
		Outages:     parts.outages,
		OutageProbe: parts.config.Execution.UsageLimitUnknownResetPause.Duration(),
		// And the usage windows the provider has refused a role's model in, so a
		// turn refused with a reset is not attempted before it, and one refused
		// with none is tried again on the same paced interval a run is.
		UsageLimits:       parts.usageLimits,
		CapacityServed:    parts.capacityServed,
		CapacityProbes:    parts.capacityProbes,
		UnknownResetProbe: parts.config.Execution.UsageLimitUnknownResetPause.Duration(),
		Endpoint:          roleEndpoint(parts.config),
		// Where a cadence that went unfired is said, as the harness's own report
		// in the pile every other report is in, so it reaches the operator the way
		// breakage does rather than only the sweep log somebody has to go and read.
		Breakage: parts.reports,
		Attribution: report.Attribution{
			ProductID:    parts.config.Product.ID,
			RepositoryID: string(parts.config.Product.RepositoryID),
			Build:        buildinfo.Commit(),
		},
		RecordFailures: func(ctx context.Context) error {
			return parts.store.Sweeps().RecordPassFailures(ctx, parts.reports,
				passFailureAttribution(parts.config), readmodel.FactoryFlowAgent(programManagerInstances(parts.config)))
		},
		PassFailures: func(role domain.AgentRole, agent string) string {
			return readmodel.RenderPassFailures(readmodel.Sources{Passes: parts.store.Sweeps(), Reports: parts.reports,
				ProgramManagers: programManagerInstances(parts.config)}, role, agent)
		},
		// The trial of starting developers on the cheaper model, read from the
		// one read model the command and the query read, for the development
		// manager who decides on it.
		ModelTrial: func() string {
			return readmodel.ReadModelTrial(readmodel.Sources{Runs: parts.store, CheaperFirst: parts.config.Execution.DeveloperCheaperFirst,
				ConflictResolutionModel: parts.config.Execution.ConflictResolutionModel}).PassSection()
		},
		// The files changes conflicted in, from the run index's account of the
		// runs handed back for a conflict, so she can link the open items that
		// will touch them.
		ConflictFiles: func() string {
			return readmodel.ConflictFilesSection(parts.store, time.Now())
		},
		// A fresh health observation before every pass of the development
		// manager's and of the factory-flow program manager's, over the records
		// `yoyo status` reads, whatever the pass's events say.
		Health: productHealth{parts: parts}.Deliver,
		// What a scheduled pass would be handed, read with no provider call, so a
		// scheduled firing with nothing new since its role's last completed pass
		// is skipped rather than started (orchestrator/passskip.go).
		Changes: passChangesFrom(parts),
		// The proposed changes, so a task that wakes a role owning documents puts
		// the undecided ones against them in the wake and records what the role
		// argued. The same log every run proposes into and `yoyo amendment`
		// decides from.
		Amendments: parts.amendments,
	}
	// The pile and what became of it, so a critical report is delivered to the
	// Lead Product Manager as a turn of its own the pull after it is filed, a pass
	// shown one cannot end complete while it stands unhandled, and a program
	// manager's report her passes have left standing is named as overdue.
	if parts.reports != nil {
		trigger.Pile = parts.reports
		// And the needs-a-human line `yoyo status` reads, so a role's decision
		// that needs the operator's hand and names no work item to end the need
		// is told to the Lead Product Manager once, for her to admit the
		// capability it lacks (orchestrator/missingcapability.go).
		trigger.CapabilityReports = parts.reports
		trigger.HandEntries = func(ctx context.Context) ([]readmodel.Attention, string) {
			standing := readmodel.ReadStanding(ctx, standingSources(configPath))
			return standing.NeedsHuman, standing.NeedsHumanProblem
		}
	}
	// While epic mode is on the three roles' passes are started by events of the
	// named epics, read from the same standing status shows (epicwake.go).
	trigger.EpicWakes = epicWakes{parts: parts, configPath: configPath}
	// The docket a development manager's pass carries, built by the docketer her
	// conversation builds it with and rendered by the section her conversation
	// renders, so the two never disagree about what is waiting on her.
	if parts.docket != nil {
		trigger.Docket = sweepDocket{
			docketer: docketerFrom(parts),
			items:    withTrackerRecords(chatTracker(parts.runner, parts.repository), parts.trackerListings, parts.trackerSlowCalls),
			window:   parts.docket,
			// The standing `yoyo status` reads, so what she is shown as waiting on
			// the operator is his needs-a-human line and not a second reading of it.
			standing: func() readmodel.Standing {
				return readmodel.ReadStanding(context.Background(), standingSources(configPath))
			},
		}
	}
	// The work the tracker closed, so a pass of the Lead Product Manager's audits
	// what landed since her last pass against the standing goals. The same
	// tracker her conversation admits the corrections into.
	trigger.ClosedWork = closedWork{
		items: withTrackerRecords(chatTracker(parts.runner, parts.repository), parts.trackerListings, parts.trackerSlowCalls),
	}
	// Where a pass's word that its role finished an item is recorded, and the
	// work finished that way read for the Lead Product Manager's heading
	// (orchestrator/finishedwork.go).
	trigger.FinishedWork = newFinishedWork(parts)
	// The items that do not say whether they build the document they name, or
	// whether they count as an epic, as `yoyo document builds` lists them.
	trigger.UnansweredBuilds = func(ctx context.Context) (string, error) {
		list, problem, err := unansweredBuilds(parts).Read(ctx)
		section := readmodel.UnansweredBuildsSection(list)
		if section != "" && problem != "" {
			section += "\n" + problem + "\n"
		}
		return section, err
	}
	// The latest release tag, the open release items with what each waits on,
	// and the open priority 0 work, so her pass is held to acting on each that
	// has waited more than seven days (orchestrator/overdue.go).
	trigger.WaitingWork = waitingWork{
		items:      withTrackerRecords(chatTracker(parts.runner, parts.repository), parts.trackerListings, parts.trackerSlowCalls),
		runs:       parts.store,
		runner:     parts.runner,
		repository: parts.repository,
	}
	// The documents written and not yet published, and the tracker, so the
	// architect's and the Lead Product Manager's passes are handed the ones that
	// overlap open work (orchestrator/documentoverlap.go).
	if store, err := runstate.NewConversationStore(parts.stateRoot, parts.config.Product.ID); err == nil {
		trigger.Unpublished = unpublishedDocuments{store: store, landed: artifactStore(parts.repository, parts.config.Product)}
		trigger.OpenWork = withTrackerRecords(chatTracker(parts.runner, parts.repository), parts.trackerListings, parts.trackerSlowCalls)
	}
	// The run records of the architect's documents that landed naming build
	// pieces, each of which wakes the Lead Product Manager to admit them, with
	// their pieces matched against the tracker above
	// (orchestrator/designlandingwake.go).
	trigger.DesignLandings = parts.store
	// The follow-ups for missing child links and the tree they were read from,
	// so one a day overdue wakes the parent's owner
	// (orchestrator/childlinkwake.go).
	if followUps, err := parts.store.FollowUps(); err == nil {
		trigger.LinkFollowUps, trigger.LinkTree = followUps, documentTreeAt(parts)
	}
	// Why no new work is starting, where pull requests waiting for a person to
	// merge are at their limit, so her sweep says what the status line says.
	trigger.WaitingPullRequests = func() string {
		waiting, _ := readmodel.WaitingPullRequestsOf(readmodel.Sources{
			Runs:                   parts.store,
			MaxWaitingPullRequests: parts.config.Execution.MaxWaitingPullRequests,
		})
		return readmodel.SayWaitingPullRequests(waiting, nil)
	}
	// The program manager instances, with the cursor each keeps over the
	// streams its triggers watch and the streams themselves, the requests for
	// their passes the operator and the Lead Product Manager make, and whether a
	// turn is already in flight on an instance's conversation, which prevents
	// an unfinished pass being mistaken for one whose process died.
	if len(instances) > 0 {
		trigger.Instances = instances
		trigger.Requests = parts.store.PassRequests()
		trigger.Cursors = parts.store.PassCursors()
		trigger.StopCauses = parts.store.StopCauses()
		trigger.Events = passEvents{runs: parts.store, repository: parts.repository, refresh: parts.tracker().RefreshExportIfDue}
		// What every pass opens with: the read model as `yoyo status` reads it.
		trigger.ReadModel = passReadModelFrom(parts)
		if conversations, err := runstate.NewConversationStore(parts.stateRoot, parts.config.Product.ID); err == nil {
			trigger.Conversations = instanceConversations{store: conversations}
		} else if stderr != nil {
			fmt.Fprintf(stderr, "the program manager instances' conversations could not be opened to ask whether a turn is in flight on one, so a pass is opened and recorded as unreachable where one is: %v\n", err)
		}
	}
	// The open items carrying the needs-design label, read from the export
	// admissions are read from, and which of them the architect has been woken
	// for, so adding the label by any path wakes her once, with a daily pass
	// behind it (orchestrator/needsdesignwake.go). Only where the project has an
	// architect to wake.
	if architect {
		trigger.NeedsDesign = needsDesignItems{repository: parts.repository, refresh: parts.tracker().RefreshExportIfDue}
		trigger.NeedsDesignWakes = parts.store.NeedsDesignWakes()
		trigger.NeedsDesignLabelled = parts.store.NeedsDesignLabelled()
		// The backlog in the order the scheduler pulls in, read as `yoyo status`
		// reads it, and the developer seats, so the wake lists the labelled items
		// in that order and puts one near the head to her again
		// (orchestrator/needsdesignorder.go).
		trigger.NeedsDesignQueue = func(ctx context.Context) (backlog.Queue, error) {
			queue, _, err := readmodel.Queue(ctx, standingSources(configPath))
			return queue, err
		}
		trigger.DeveloperSeats = parts.config.Execution.MaxConcurrentDevelopers
	}
	// The goals and the work serving them, and the record of each review, so
	// the daily review of unmet goals runs at 09:00 local time
	// (orchestrator/goalreview.go). It runs only where the Lead Product Manager
	// has a recurring task to deliver it through.
	trigger.GoalReview = goalReviewSource{
		repository: parts.repository,
		product:    parts.config.Product,
		items:      withTrackerRecords(chatTracker(parts.runner, parts.repository), parts.trackerListings, parts.trackerSlowCalls),
	}
	trigger.GoalReviews = parts.store.GoalReviews()
	// The scheduler's watch log and the run index, so the review is also
	// started once for each stretch in which developer slots have had nothing
	// to start for execution.goal_review_idle_after.
	if parts.watch != nil {
		trigger.IdleSessions = parts.watch
	}
	trigger.RunStarts = parts.store
	trigger.GoalReviewIdleAfter = parts.config.Execution.GoalReviewIdleAfterInForce()
	// The harness's own reading of the forge on the development manager's pass,
	// through the same client the publication path opens and merges requests
	// with, so what it lists is the repository runs publish into. The tracker
	// says which work is closed and the run records say which work each request
	// was opened for. The gate is the one the publication path itself opens a
	// request under — orchestrator.Pipeline.publishes, which is exactly
	// `approvals.publishing: automatic` and no other value: the only other mode,
	// `human`, pushes nothing and opens nothing, as the approvals table in
	// docs/guides/configuration/publishing.md says. A project under it has no requests of the
	// harness's on any forge, and a forge it may not even have is not read.
	// The factory-flow program manager's view of what she cannot read herself:
	// the harness's open pull requests, read through the same client, and the
	// documents waiting to land, read from the run store. The forge is read only
	// where the harness opens requests at all, for the reason given below.
	flow := factoryflow.Reader{Runs: parts.store, Landings: parts.config.Execution.DocumentLandingLimit()}
	if parts.mergeQueues != nil {
		flow.Queues = parts.mergeQueues
	}
	if parts.watch != nil {
		flow.Watch = parts.watch
	}
	if parts.config.Approvals.Publishing == domain.ApprovalAutomatic {
		flow.Forge = publish.GitHub{
			Runner:       parts.runner,
			Dir:          parts.repository,
			Remote:       parts.config.Execution.Remote,
			PushRemote:   parts.config.Execution.PushRemote,
			RedactValues: parts.redactValues,
		}
	}
	trigger.FactoryFlow = func(ctx context.Context) (string, []sweep.Finding, []string) {
		reading := flow.Read(ctx)
		return reading.Section, reading.Findings, reading.Problems
	}
	if parts.config.Approvals.Publishing == domain.ApprovalAutomatic {
		trigger.Forge = forgehygiene.Sweeper{
			Forge: publish.GitHub{
				Runner:       parts.runner,
				Dir:          parts.repository,
				Remote:       parts.config.Execution.Remote,
				PushRemote:   parts.config.Execution.PushRemote,
				RedactValues: parts.redactValues,
			},
			Tracker: parts.tracker(),
			Runs:    parts.store,
		}
	}
	return trigger
}

// architectConfigured reports a project with an agent in the architect's role,
// which is what the needs-design label has to wake.
func architectConfigured(cfg config.Config) bool {
	for _, agent := range cfg.Agents {
		if agent.Role == domain.RoleArchitect {
			return true
		}
	}
	return false
}

func passFailureAttribution(cfg config.Config) report.Attribution {
	return report.Attribution{ProductID: cfg.Product.ID, RepositoryID: string(cfg.Product.RepositoryID), Build: buildinfo.Commit()}
}

type sweepConversationWork struct {
	items interface {
		List(ctx context.Context, status string) ([]beads.WorkItem, error)
	}
	// roots is where the documents a waiting item cites are read from, and homes
	// the directories in them the project files its governed documents in, for
	// the snapshot of a ruling that stands (orchestrator/standingrulings.go).
	roots []string
	homes []string
	// runs is where whether the harness holds a publication item's document from
	// being sent is read (orchestrator.PublicationHeld); without it every
	// publication item is listed as work to take.
	runs orchestrator.PublicationRuns
	// conversations is where a document its role holds until a named item
	// closes, or kept until a waiting place frees, is read; nil asks neither.
	conversations orchestrator.PublicationConversations
	// followUps is where an item the role recorded finished is read, so it is
	// listed apart while it waits to be closed (finishedwork.go); nil asks
	// nothing and lists every such item as work to take.
	followUps followUpList
}

// publicationConversations is the conversations' records, read for a
// publication item's document held on one, and nil where they cannot be
// opened, which leaves those holds unasked and the item listed as work.
func publicationConversations(parts components) orchestrator.PublicationConversations {
	store, err := runstate.NewConversationStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	return store
}

// documentRoots is where an item's cited documents may be: the project's
// repository, and the repository its governed documents are kept in where that
// is another one.
func documentRoots(product config.Product, repository string) []string {
	roots := []string{repository}
	if intent := product.IntentRoot(repository); intent != repository {
		roots = append(roots, intent)
	}
	return roots
}

func documentHomes(product config.Product) []string {
	return []string{product.Specifications, product.Designs, product.Decisions, product.PartsHome(), product.GuidesHome(), product.Invariants}
}

// Read is the section a pass's turn carries and the items it names, in the
// order it names them: the section lists at most contextbundle's bound, and
// the pass is judged against what it was shown rather than what it was not.
// For a role that keeps standing rulings, an item whose ruling stands is left
// out of both and named in Standing. An item that waits only on its own open
// child items, as its role said on the pass carried names, or a publication
// item whose document the harness holds from being sent, or an item its role
// recorded finished, is listed apart from the work to take and recorded after
// it (docs/designs/waiting-apart-in-a-pass.md).
func (w sweepConversationWork) Read(ctx context.Context, role domain.AgentRole, standing orchestrator.StandingRulings, carried orchestrator.CarriedWaits) (orchestrator.ConversationWorkReading, error) {
	items, err := w.items.List(ctx, "")
	if err != nil {
		problem := fmt.Errorf("read the work waiting in the %s's conversation: %w", role.Title(), err)
		return orchestrator.ConversationWorkReading{Section: contextbundle.ConversationWorkSection(role, nil, problem.Error())}, problem
	}
	waiting := readmodel.ConversationWork(items, role)
	var reading orchestrator.ConversationWorkReading
	if orchestrator.KeepsStandingRulings(role) {
		kept := waiting[:0:0]
		for _, item := range waiting {
			// An item named first for this pass is put to it whatever its
			// ruling, because naming it is asking for this pass's step on it.
			if item.FirstInPassOf(role) != nil {
				kept = append(kept, item)
				continue
			}
			state := orchestrator.WaitingStateOf(item, role, w.citedContents(item))
			reading.States = append(reading.States, state)
			if state.Ruled && standing.Holds(state.Snapshot) {
				reading.Standing = append(reading.Standing, item.ID)
				continue
			}
			kept = append(kept, item)
		}
		waiting = kept
	}
	unfinished := map[string]struct{}{}
	children := map[string][]string{}
	for _, item := range items {
		if item.Status != "closed" {
			unfinished[item.ID] = struct{}{}
			if parent := strings.TrimSpace(item.Parent); parent != "" {
				children[parent] = append(children[parent], item.ID)
			}
		}
	}
	for parent := range children {
		slices.Sort(children[parent])
	}
	toTake, apart, says, entries := w.apart(role, waiting, carried, children)
	reading.Section = contextbundle.ConversationWorkSectionApart(role, toTake, says, apart, "")
	reading.Named = contextbundle.ConversationWorkNamed(role, toTake)
	reading.OpenChildren = map[string][]string{}
	for _, item := range contextbundle.ConversationWorkListed(toTake) {
		delivered := runstate.DeliveredWork{ID: item.ID, Priority: item.Priority, HeldOutside: heldOutside(item, unfinished)}
		if named := item.FirstInPassOf(role); named != nil {
			delivered.NamedFirst = named.Line()
		}
		if open := children[item.ID]; len(open) > 0 {
			reading.OpenChildren[item.ID] = open
		}
		reading.Items = append(reading.Items, delivered)
	}
	for _, waits := range contextbundle.ConversationWorkApartListed(apart) {
		reading.Items = append(reading.Items, entries[waits.Item.ID])
	}
	return reading, nil
}

// apart splits the waiting work into the work to take and the items listed
// apart from it, with the line said under an item back in the work to take and
// the pass record's entry for each item listed apart. An item named first for
// this pass is always work to take, because naming it asks for this pass's step.
func (w sweepConversationWork) apart(role domain.AgentRole, waiting []beads.WorkItem, carried orchestrator.CarriedWaits, children map[string][]string) ([]beads.WorkItem, []contextbundle.WaitingApart, map[string]string, map[string]runstate.DeliveredWork) {
	var toTake []beads.WorkItem
	var apart []contextbundle.WaitingApart
	says := map[string]string{}
	entries := map[string]runstate.DeliveredWork{}
	var followUps []followup.FollowUp
	var followUpsProblem error
	if w.followUps != nil {
		followUps, followUpsProblem = w.followUps.List()
	}
	for _, item := range waiting {
		if item.FirstInPassOf(role) != nil {
			toTake = append(toTake, item)
			continue
		}
		if waitsOn, sentBack := finishedApart(followUps, item.ID); waitsOn != "" {
			entry := runstate.DeliveredWork{ID: item.ID, Priority: item.Priority, Apart: true, HeldOutside: waitsOn}
			entries[item.ID] = entry
			apart = append(apart, contextbundle.WaitingApart{Item: item, WaitsOn: waitsOn})
			continue
		} else {
			says[item.ID] = sentBack
			// The unreadable record may be this item's own, and a later one than
			// a send-back that could be read.
			if followUpsProblem != nil {
				says[item.ID] = strings.TrimSpace(sentBack + " Whether you recorded it finished could not be fully read, so it is listed here: " + singleLine(followUpsProblem.Error()))
			}
		}
		if word, said := carried[item.ID]; said {
			if open := children[item.ID]; len(open) > 0 {
				bounded, more := runstate.BoundedChildren(open)
				entry := runstate.DeliveredWork{ID: item.ID, Priority: item.Priority, Apart: true,
					WaitsOnChildren: word.WaitsOnChildren, OpenChildren: bounded, MoreOpenChildren: more}
				entry.HeldOutside = orchestrator.WaitsOnChildrenSays(entry.Children(), more)
				entries[item.ID] = entry
				apart = append(apart, contextbundle.WaitingApart{Item: item, WaitsOn: entry.HeldOutside})
				continue
			}
			says[item.ID] = strings.TrimSpace(says[item.ID] + " " + orchestrator.ChildrenClosedSays(word))
		}
		if filed, found := orchestrator.DocumentFiledWrite(item.Notes); found && w.runs != nil {
			held, err := orchestrator.PublicationHeld(w.runs, w.conversations, item.ID, filed)
			switch {
			case err != nil:
				says[item.ID] = strings.TrimSpace(says[item.ID] + " Whether the harness holds its document from being sent could not be read, so it is listed here: " + err.Error())
			case held != "":
				entry := runstate.DeliveredWork{ID: item.ID, Priority: item.Priority, Apart: true, HeldOutside: held}
				entries[item.ID] = entry
				apart = append(apart, contextbundle.WaitingApart{Item: item, WaitsOn: held})
				continue
			}
		}
		toTake = append(toTake, item)
	}
	return toTake, apart, says, entries
}

// citedContents is the documents an item cites by file, as they stand in every
// root: each path with a digest of its content in each, or "missing" where a
// root has none, so a document that appears, changes, or goes away changes what
// is recorded; and orchestrator.UnreadableDocument where one could not be read.
func (w sweepConversationWork) citedContents(item beads.WorkItem) map[string]string {
	cited := map[string]string{}
	for _, path := range orchestrator.CitedDocuments(item, w.homes...) {
		var found []string
		unreadable := false
		for _, root := range w.roots {
			content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				found = append(found, "missing")
			case err != nil:
				unreadable = true
			default:
				found = append(found, orchestrator.DigestLines([]string{string(content)}))
			}
		}
		cited[path] = strings.Join(found, " ")
		if unreadable {
			cited[path] = orchestrator.UnreadableDocument
		}
	}
	return cited
}

// heldOutside is what outside the woken role holds an item, as the tracker
// records it: an unfinished item it depends on, read as the backlog reads one,
// or the tracker's own status of blocked. A parked item is never listed, so
// parking is not asked here. Empty where nothing does, which is the item whose
// passes are counted when they leave it (orchestrator/repeatleave.go).
func heldOutside(item beads.WorkItem, unfinished map[string]struct{}) string {
	if waiting := item.WaitingOn(unfinished); len(waiting) > 0 {
		return "it depends on " + strings.Join(waiting, ", ") + ", not yet finished"
	}
	if item.Status == "blocked" {
		return "the tracker records it as blocked"
	}
	return ""
}

// trackerNotes appends the harness's note to a work item, through the same
// tracker the pass's conversation acts through. AppendNotes adds to the notes
// and never replaces them. It also reads an item's notes, so a pass can see
// whether its note would only repeat the last one there.
type trackerNotes struct {
	tracker interface {
		Update(ctx context.Context, id string, change beads.WorkItemChange) (beads.WorkItem, error)
		Show(ctx context.Context, id string) (beads.WorkItem, error)
	}
}

// ItemNotes is the item's notes with their append boundaries where recorded.
func (n trackerNotes) ItemNotes(ctx context.Context, id string) (string, error) {
	item, err := n.tracker.Show(ctx, id)
	if err != nil {
		return "", err
	}
	return item.RecordedNotes(), nil
}

func (n trackerNotes) AppendNote(ctx context.Context, id, note string) error {
	_, err := n.tracker.Update(ctx, id, beads.WorkItemChange{AppendNotes: note})
	return err
}

// EndFirstInPass ends the request putting an item first in the role's next
// pass, once a pass of that role took it. The item is read first, so a request
// made again since to another role, or already ended, is left as it stands.
func (n trackerNotes) EndFirstInPass(ctx context.Context, id string, role domain.AgentRole, note string) error {
	item, err := n.tracker.Show(ctx, id)
	if err != nil {
		return err
	}
	if item.FirstInPassOf(role) == nil {
		return nil
	}
	_, err = n.tracker.Update(ctx, id, beads.WorkItemChange{PassFirst: &beads.PassFirst{}, AppendNotes: note})
	return err
}

// closedWork lists the work the tracker closed after a moment, for the Lead
// Product Manager's audit. It reads the closed listing and changes nothing.
type closedWork struct {
	items interface {
		List(ctx context.Context, status string) ([]beads.WorkItem, error)
	}
}

// Closed is the work closed after since, oldest first, at most limit of it. An
// item the tracker gives no close time for cannot be placed after any moment,
// so it is left out rather than listed on every pass.
func (w closedWork) Closed(ctx context.Context, since time.Time, limit int) (orchestrator.ClosedWork, error) {
	items, err := w.items.List(ctx, "closed")
	if err != nil {
		return orchestrator.ClosedWork{}, fmt.Errorf("list the closed work: %w", err)
	}
	var after []beads.WorkItem
	for _, item := range items {
		if item.ClosedAt.After(since) {
			after = append(after, item)
		}
	}
	slices.SortStableFunc(after, func(a, b beads.WorkItem) int {
		if c := a.ClosedAt.Compare(b.ClosedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	reading := orchestrator.ClosedWork{}
	if limit > 0 && len(after) > limit {
		reading.More = len(after) - limit
		after = after[:limit]
	}
	for _, item := range after {
		reading.Items = append(reading.Items, orchestrator.ClosedItem{
			ID:       item.ID,
			Title:    item.Title,
			ClosedAt: item.ClosedAt,
			Landed:   landedSummary(item),
		})
	}
	return reading, nil
}

// reviewSummaryLine opens the line a run's landing note carries the independent
// reviewer's account of the approved change on.
const reviewSummaryLine = "Review summary:"

// landedSummary is the account of what landed on an item: the last reviewer's
// summary its notes carry, which describes the change that was approved, and
// the reason the tracker closed it with where it carries none — the close of a
// conversation's item names the document revision it landed as.
func landedSummary(item beads.WorkItem) string {
	summary := ""
	for _, line := range strings.Split(item.Notes, "\n") {
		if rest, found := strings.CutPrefix(strings.TrimSpace(line), reviewSummaryLine); found && strings.TrimSpace(rest) != "" {
			summary = strings.TrimSpace(rest)
		}
	}
	if summary != "" {
		return summary
	}
	return strings.TrimSpace(item.CloseReason)
}

// sweepDocket is the triage docket as a scheduled pass of the development
// manager's carries it: built now, as her conversation builds it when it opens,
// and windowed and rendered by the same section, from the same walk position.
type sweepDocket struct {
	docketer interface {
		Build() (orchestrator.DocketBuild, error)
	}
	// items lists every work item the tracker holds, which is what says whose
	// entries are on closed work. Nil is a pass with no tracker to ask, and then
	// no entry is taken for dead and the window says so.
	items interface {
		List(ctx context.Context, status string) ([]beads.WorkItem, error)
	}
	// window is where the last docket window stopped, shared with her
	// conversation, so a pass resumes the walk past what she was last shown
	// wherever she was shown it. Nil starts every pass at the oldest stoppage.
	window docketWindow
	// standing reads the needs-a-human line, whose entries the operator moves
	// are carried beside the docket: her sweep is asked to check what appears to
	// wait on him and does not really need him, and the docket alone shows her
	// only what waits on her. Nil carries no such section.
	standing func() readmodel.Standing
	// now is the moment the ages are reckoned from; nil is the clock.
	now func() time.Time
}

func (d sweepDocket) StartPass(pending []triage.WindowPosition) orchestrator.RecurringDocketPass {
	return &sweepDocketPass{source: d, pending: pending}
}

type sweepDocketPass struct {
	source   sweepDocket
	shown    []triage.WindowPosition
	pending  []triage.WindowPosition
	next     contextbundle.DocketWindow
	complete bool
	known    []triage.Stoppage
}

func (p *sweepDocketPass) Window() string {
	window, problem, complete := p.read()
	p.next = window
	p.complete = complete
	p.remember(window, complete)
	rendered := window.Text
	if rendered == "" {
		rendered = "## Triage docket\n\nNothing is on the docket: no stoppage is waiting on a decision of yours.\n"
	}
	if problem != "" {
		rendered += "\n" + problem + "\n"
	}
	d := p.source
	if d.standing == nil {
		return rendered
	}
	now := time.Now()
	if d.now != nil {
		now = d.now()
	}
	standing := d.standing()
	// The brake's hold is put to her on every turn of every pass while it
	// stands, beside the docket rather than inside the record it is built
	// from, and a probe run out past its time is on the docket itself:
	// readmodel/heldline.go says why.
	if held := standing.HeldLine; held != nil {
		if entry := held.OverdueEntry(); entry != "" {
			rendered += "\nAlso stopped, though no run record has ended:\n" + entry
		}
		rendered += "\n" + held.Render()
	}
	if held := readmodel.RenderHeldDocuments(standing.DocumentsHeld); held != "" {
		rendered += "\n" + held
	}
	if standing.DocumentsHeldProblem != "" {
		rendered += "\n" + standing.DocumentsHeldProblem + "\n"
	}
	return rendered + "\n" + standing.RenderOperatorWaits(now)
}

func (p *sweepDocketPass) Delivered() string {
	for _, standing := range p.next.Listed {
		p.shown = append(p.shown, standing.At())
	}
	if p.complete {
		p.pending = nil
		for _, standing := range p.next.Unlisted {
			p.pending = append(p.pending, standing.At())
		}
	}
	// Unlike a prepared message a provider refused, an answered turn advances
	// the shared conversation walk. The pass's own seen set also covers urgent,
	// decided and waited entries, which do not advance that walk.
	if p.next.Position != nil && p.source.window != nil {
		if err := p.source.window.RecordWindowPosition(*p.next.Position); err != nil {
			return fmt.Sprintf("where this docket window stopped could not be recorded, so another conversation may start from the same place: %v", err)
		}
	}
	return ""
}

func (p *sweepDocketPass) Remaining() (runstate.DocketDelivery, string) {
	window, problem, complete := p.read()
	p.remember(window, complete)
	seen := make(map[triage.WindowPosition]bool, len(p.shown))
	for _, at := range p.shown {
		seen[at] = true
	}
	delivery := runstate.DocketDelivery{Delivered: len(p.shown)}
	for _, standing := range p.known {
		if seen[standing.At()] {
			continue
		}
		seen[standing.At()] = true
		// A stoppage she decided to wait on, whose wait still stands, asks
		// nothing of her until it runs out (triage.Stoppage.Waiting), so it is
		// listed where there is room and never holds the pass open for another
		// turn. Counting it kept passes turning through slices of waits alone,
		// each turn a provider session of its own; once the wait runs out the
		// stoppage is undecided again and is owed like any other.
		if standing.Waiting && !standing.Critical() {
			continue
		}
		delivery.Undelivered = append(delivery.Undelivered, standing.At())
		if delivery.Oldest == nil || standing.Since.Before(delivery.Oldest.Position.Since) {
			delivery.Oldest = &runstate.UndeliveredDocketEntry{Position: standing.At(),
				WorkItemID: standing.Entry.WorkItemID, WorkItemTitle: standing.Entry.WorkItemTitle, RunID: standing.Entry.RunID}
		}
	}
	if !complete {
		// An unreadable or partial first window still owes every entry the
		// last pass named, even where this pass has not managed to read it.
		for _, at := range p.pending {
			if seen[at] {
				continue
			}
			delivery.Undelivered = append(delivery.Undelivered, at)
			if delivery.Oldest == nil || at.Since.Before(delivery.Oldest.Position.Since) {
				delivery.Oldest = &runstate.UndeliveredDocketEntry{Position: at}
			}
		}
	}
	p.pending = delivery.Undelivered
	return delivery, problem
}

// remember drops absent entries only on a complete reading. A partial reading
// can add or refresh evidence, but cannot prove a known unread entry was settled.
func (p *sweepDocketPass) remember(window contextbundle.DocketWindow, complete bool) {
	current := append(append([]triage.Stoppage(nil), window.Listed...), window.Unlisted...)
	if complete {
		p.known = current
		return
	}
	byPosition := make(map[triage.WindowPosition]triage.Stoppage, len(current))
	for _, standing := range current {
		byPosition[standing.At()] = standing
	}
	for i, standing := range p.known {
		if refreshed, found := byPosition[standing.At()]; found {
			p.known[i] = refreshed
			delete(byPosition, standing.At())
		}
	}
	for _, standing := range current {
		if _, found := byPosition[standing.At()]; found {
			p.known = append(p.known, standing)
		}
	}
}

// read uses the same renderer as the conversation, refreshed between turns.
// A partial build says what it could not establish beside what it did find.
func (p *sweepDocketPass) read() (contextbundle.DocketWindow, string, bool) {
	d := p.source
	built, err := d.docketer.Build()
	err = errors.Join(err, built.Incomplete())
	listed := built.Listed()
	if err != nil && len(listed) == 0 {
		window := contextbundle.TriageDocketWindow(contextbundle.ProductRequest{TriageDocketUnavailable: err.Error()}, nil, nil)
		return window, fmt.Sprintf("the live docket could not be read, so which entries remain undelivered could not be established: %v", err), false
	}
	now := time.Now()
	if d.now != nil {
		now = d.now()
	}
	request := contextbundle.ProductRequest{TriageDocket: listed, TriageDocketAt: now}
	var problems []string
	if len(listed) > 0 {
		if d.items == nil {
			request.TriageDocketItemsUnavailable = "no tracker was given to this pass"
		} else if read, listErr := readDocketItems(context.Background(), d.items, "", docketItemIDs(listed)); listErr != nil {
			request.TriageDocketItemsUnavailable = listErr.Error()
		} else {
			request.TriageDocketItems = read.items
			request.TriageDocketItemsUnavailable = docketItemsUnknown(read)
			if read.cut != "" {
				problems = append(problems, "which docket entries are on closed work: "+read.cut)
			}
		}
		if d.window != nil {
			if position, readErr := d.window.WindowPosition(); readErr != nil {
				problems = append(problems, fmt.Sprintf("where the last docket window stopped could not be read, so this one starts at the oldest stoppage: %v", readErr))
			} else {
				request.TriageDocketPosition = position
			}
		}
	}
	window := contextbundle.TriageDocketWindow(request, p.shown, p.pending)
	if err != nil {
		problems = append(problems, fmt.Sprintf("The docket could only be built in part, so there may be stoppages it does not list: %v", err))
	}
	return window, strings.Join(problems, "; "), err == nil
}

// roleConversation is a role's own conversation, reached the way an operator
// reaches it: the recorded conversation resumed, one message sent, the reply
// read. Nothing about the turn is special — it is held under the same lease,
// recorded in the same log, charged to the same account, and reads the same
// persona as the conversation an operator opens by hand.
//
// That last part is the whole of why a scheduled wakeup is safe to do at all. A
// turn that read a different personality, or held a different authority, because
// something woke it on a timer would be a second version of a role nobody
// configured.
type roleConversation struct {
	configPath string
	// stderr is where opening the conversation says what it could not read, so a
	// session that started with a warning says so where the operator running it
	// can see it.
	stderr io.Writer
	// open is how the conversation is opened for a turn, and nil for every
	// trigger but a test's: production prepares and opens the operator's own
	// conversation with the task's model, waiting for its hold within the wait's
	// bound. ctx bounds the wait; running is called once the hold is taken and
	// returns the context the rest of the turn runs under, whose time limit
	// starts then. An opener that never calls it is taken to have begun running
	// when it returned.
	open func(ctx context.Context, running func() context.Context, role domain.AgentRole, agent, model string, options orchestrator.RecurringTurnOptions) (*chat.Session, *runstate.ConversationHold, *runstate.SweepConversationReplacement, error)
	// timeout is a test's shorter bound on a turn's running; production uses
	// the woken agent's turn limit. wait is a test's shorter bound on the wait
	// for the conversation; production uses the agent's message limit.
	timeout time.Duration
	wait    time.Duration
	// config is the configuration the trigger was built from, read for the
	// woken agent's turn limit.
	config config.Config
}

// Wake puts one message into a role's conversation and reads the account it gave
// of the pass.
//
// A conversation that could not be opened is reported as unreachable rather than
// as a failed firing, and the difference is what the caller records: nothing was
// asked, so the firing produced no account rather than a bad one. The ordinary
// reasons opening fails — the operator is mid-turn with the role, the provider is
// not signed in, no agent fills the role — are all of that kind.
//
// An answer with no sweep block is asked once for the block alone, under the
// same conversation hold, on every turn that leaves it out. An answer whose block the harness refused, for a
// missing field or any other part of its shape, is handed the refusal's reason
// and asked once a pass for the corrected block alone, under the same hold, and
// the corrected block is the turn's account. An unrecovered account fails the pass unless an
// earlier turn's account is kept (Trigger.run), and so does a request for it
// the provider failed or was cut off on.
//
// A task that names its own model has this turn ask for it, and only this turn:
// the conversation, its account, and its failover are the role's, and the next
// message anybody else sends into it asks for the role's model again.
//
// The turn is marked as the pass's, so what it writes on the pass's behalf — a
// program manager's lane report — is stamped with the pass as well as the turn,
// and a report it carried that was refused is on the pass's record beside
// whatever else the pass has to say about itself.
func (r roleConversation) Wake(ctx context.Context, role domain.AgentRole, agent, pass, model, message string, options orchestrator.RecurringTurnOptions) (orchestrator.Turn, error) {
	bound := r.timeout
	if bound <= 0 {
		bound = r.turnLimit(role, agent)
	}
	waitBound := r.wait
	if waitBound <= 0 {
		waitBound = r.waitLimit(role, agent)
	}
	// The turn's time limit starts once the turn holds the conversation, not
	// when it is asked for: a pass queued behind the operator or another
	// process's turn in the same conversation would otherwise spend its own
	// limit waiting and fail on its first turn having done nothing. The wait has
	// a bound of its own, the agent's message limit, which the configuration
	// holds longer than its turn limit, so a conversation nobody lets go of
	// still ends the wait, as a missed pass (passNotOpened).
	asked := time.Now()
	waitCtx, cancelWait := context.WithTimeout(ctx, waitBound)
	defer cancelWait()
	running := startRunning(ctx, bound, asked)
	defer func() { running.stop() }()
	session, lease, replacement, err := r.opener()(waitCtx, running.begin, role, agent, model, options)
	if err != nil {
		running.begin()
		return orchestrator.Turn{Waited: running.waited}, passNotOpened(err)
	}
	defer lease.Release()
	// An opener that never said when its wait ended — a test's — started
	// running when it returned.
	ctx = running.begin()
	// A pass an event of a named epic started is given only what its events
	// need; see chat's passcontext.go.
	if options.EpicEvents {
		session.ForEventPass(pass)
	} else {
		session.ForPass(pass)
	}
	// The stopped runs the pass was handed are the only ones its post-mortems
	// may count.
	session.HandStops(options.Stops)
	// The turn ran in a provider session of its own, and the conversation's is
	// put back before the hold is given up, so the next turn anybody opens
	// resumes the conversation's session rather than this turn's.
	defer func() {
		if err := session.EndPass(); err != nil {
			fmt.Fprintf(r.errors(), "yoyo: the %s's conversation session could not be put back after %s: %v\n", role, pass, err)
		}
	}()

	reply, err := session.Send(ctx, message)
	// The conversation and what the turn cost are carried whichever way it went: a
	// turn that failed still happened in a conversation somebody can go and read,
	// and the provider charged for it exactly as it charges for one that answered.
	evidence := session.Evidence()
	turn := orchestrator.Turn{
		Waited:            running.waited,
		FailureOutput:     session.FailureOutput(),
		Replacement:       replacement,
		ConversationID:    evidence.ConversationID,
		CostUSD:           session.TurnCostUSD(),
		Model:             servingModel(evidence),
		Effort:            evidence.Effort,
		ResolvedEffort:    evidence.ResolvedEffort,
		EffortDescription: evidence.EffortDescription,
		EffortReported:    evidence.EffortReported,
		// The criticals the conversation carried in of its own accord, so a pass
		// that ends complete over one of them is refused as complete.
		CriticalReports: session.CriticalReportsShown(),
		// What the turn saved into the role's memory and lane report, which a
		// turn that failed afterwards still saved: the pass's record says which
		// writes stood, and the pass run again is told not to make them twice.
		Saved: reply.Saved,
		// And the reports it filed and the work it admitted, the other two
		// traces a finding can leave: a pass that reports findings and leaves
		// none of the four is recorded as untraced.
		Wording:      reply.Wording,
		ReportsFiled: len(reply.Reports),
		Admitted:     reply.AdmittedWork(),
		ActedOn:      reply.ActedOnWork(),
		OtherActions: reply.OtherActions(),
		CarriedOut:   reply.CarriedOut,
		// And the items whose finished documents the conversation keeps held
		// for sending, which the pass's record says apart from items ruled.
		HeldForSending: heldForSending(session),
		// And how many documents it recorded, which says whether the pass moved
		// the work it was woken for forward.
		DocumentsWritten: reply.DocumentsWritten,
		Raised:           reply.Raised(),
		// And the times the provider compacted the session it ran in.
		Compactions: reply.ProviderCompactions,
	}
	if err != nil {
		turn.ProviderFailed = session.ProviderFailed()
		return turn, notWoken(err)
	}
	turn.Turns = 1
	if reply.PassStart != nil {
		turn.StartBytes = reply.PassStart.Bytes
	}
	turn.Result, turn.ResultProblem = readSweep(role, reply.Text)
	// latest is the reply whose block is the turn's account: the work's own
	// reply, or the one the request for a missing block drew.
	latest := reply.Text
	_, result, extraBlocks, extractErr := sweep.Extract(reply.Text)
	// A reply with more than one sweep block lost nothing, but the role is told
	// at the start of its next turn, so the slip is not repeated pass after pass.
	if extraBlocks != "" {
		if err := session.TellNextTurn(repeatedSweepNotice(extraBlocks)); err != nil {
			turn.ResultProblem = appendProblem(turn.ResultProblem, err.Error())
		}
	}
	if result == nil && extractErr == nil {
		// Keep the session and hold: another turn must not intervene between the
		// work and the request for its account, which is not one of the pass's
		// turns.
		turn.MissingReport, turn.ReportRetried = true, true
		recovered, recoveryErr := session.Send(ctx, sweep.ReportRequest())
		absorbFollowUp(&turn, session, recovered)
		if recoveryErr != nil {
			turn.FailureOutput = session.FailureOutput()
			turn.ProviderFailed = session.ProviderFailed()
			return turn, fmt.Errorf("the request for the missing closing report failed; the preceding reply's findings remain unrecorded: %w", recoveryErr)
		}
		latest = recovered.Text
		turn.Result, turn.ResultProblem = readSweep(role, recovered.Text)
		turn.MissingReport = turn.Result == nil
		if turn.MissingReport {
			turn.ResultProblem = appendProblem(turn.ResultProblem, "the closing report is still missing after the request for it, so this turn's findings remain unrecorded")
		}
		turn.ResultProblem = appendProblem(turn.ResultProblem, recovered.LaneReport.Refusal())
		for _, refused := range recovered.RefusedBlocks {
			turn.ResultProblem = appendProblem(turn.ResultProblem, refused)
		}
	}
	// An account refused for its shape is handed back with the refusal's own
	// words, once a pass, so a role that missed a required field is told which
	// one rather than failing the same way on every pass.
	if _, _, _, refusal := sweep.Extract(latest); refusal != nil && options.CorrectRefused {
		turn.RefusalCorrected = true
		corrected, correctionErr := session.Send(ctx, sweep.CorrectionRequest(refusal))
		absorbFollowUp(&turn, session, corrected)
		if correctionErr != nil {
			turn.FailureOutput = session.FailureOutput()
			turn.ProviderFailed = session.ProviderFailed()
			return turn, fmt.Errorf("the request to correct the refused closing report failed, so the preceding reply's findings remain unrecorded; the report was refused because %v: %w", refusal, correctionErr)
		}
		turn.Turns++
		result, problem := readSweep(role, corrected.Text)
		turn.Result = result
		switch {
		case result == nil:
			turn.ResultProblem = fmt.Sprintf("the %s's closing report was refused because %v, and the one request to correct it drew no report the harness could accept (%s), so this turn's findings remain unrecorded outside the conversation", role, refusal, problem)
		default:
			turn.ResultProblem = appendProblem(fmt.Sprintf("the %s's first closing report was refused because %v; the corrected report it gave on the one request to correct it is the one recorded", role, refusal), problem)
		}
		turn.ResultProblem = appendProblem(turn.ResultProblem, corrected.LaneReport.Refusal())
	}
	// A question the role put to a role it may not ask was handed back and the
	// rest of its reply carried out, so it is said beside the account and is
	// not a failed turn.
	for _, refused := range reply.RefusedAsks {
		turn.ResultProblem = appendProblem(turn.ResultProblem, refused)
	}
	for _, refused := range reply.RefusedBlocks {
		turn.ResultProblem = appendProblem(turn.ResultProblem, refused)
	}
	// A lane report or a report the turn carried that was not written — a digest
	// refused for its shape or for a pass that already filed one among them — is
	// on the pass's record beside whatever else the pass says about itself.
	for _, refusal := range []string{reply.LaneReport.Refusal(), reportNotFiled(reply.ReportProblem)} {
		if refusal == "" {
			continue
		}
		if turn.ResultProblem == "" {
			turn.ResultProblem = refusal
		} else {
			turn.ResultProblem += "; " + refusal
		}
	}
	return turn, nil
}

// absorbFollowUp adds what a request for the turn's account drew to the turn:
// its cost, and every write, report, admission, and action the reply made,
// which stand whatever the account it carried comes to.
func absorbFollowUp(turn *orchestrator.Turn, session *chat.Session, followUp chat.Reply) {
	turn.CostUSD += session.TurnCostUSD()
	turn.Saved = append(turn.Saved, followUp.Saved...)
	turn.Compactions = append(turn.Compactions, followUp.ProviderCompactions...)
	turn.Wording = append(turn.Wording, followUp.Wording...)
	turn.ReportsFiled += len(followUp.Reports)
	turn.Admitted = append(turn.Admitted, followUp.AdmittedWork()...)
	turn.ActedOn = append(turn.ActedOn, followUp.ActedOnWork()...)
	turn.OtherActions += followUp.OtherActions()
	turn.CarriedOut = append(turn.CarriedOut, followUp.CarriedOut...)
	turn.HeldForSending = heldForSending(session)
	turn.DocumentsWritten += followUp.DocumentsWritten
	turn.Raised += followUp.Raised()
	turn.CriticalReports = append(turn.CriticalReports, session.CriticalReportsShown()...)
	turn.Model = servingModel(session.Evidence())
}

// heldForSending maps each work item a document held for sending answers to
// that document, as the conversation keeps them now. Nil where none is held.
func heldForSending(session *chat.Session) map[string]string {
	var held map[string]string
	for _, document := range session.HeldDocuments() {
		for _, item := range document.Answers {
			if held == nil {
				held = map[string]string{}
			}
			if _, named := held[item]; !named {
				held[item] = document.WriteID
			}
		}
	}
	return held
}

// reportNotFiled is what the pass record says about a report block the turn
// carried that was not all filed, and nothing where it was.
func reportNotFiled(problem string) string {
	if strings.TrimSpace(problem) == "" {
		return ""
	}
	return "a report this turn carried was not filed: " + problem
}

// servingModel is the model a turn ran on: the alternate that served it where
// the provider moved it, and the model it asked for otherwise.
func servingModel(evidence chat.Evidence) string {
	if served := strings.TrimSpace(evidence.ServedModel); served != "" {
		return served
	}
	return strings.TrimSpace(evidence.RequestedModel)
}

// repeatedSweepNotice is what a role is told on its next turn about a reply
// that carried more than one sweep block.
func repeatedSweepNotice(note string) string {
	return "# Your last pass's reply carried more than one sweep block\n\n" +
		"Nothing was lost: " + note + ". Write the sweep block once, at the very end of your answer, after everything you ask the harness for.\n\n"
}

// readSweep reads the account a role gave of its pass out of what it answered,
// and what the record should say about it. The two are not exclusive: a reply
// that carried more than one block is read — the last block is its account —
// and the problem says so beside it, because a pass whose decisions were taken
// must not lose its record over a slip in the shape of the reply.
func readSweep(role domain.AgentRole, reply string) (*sweep.Result, string) {
	_, result, note, err := sweep.Extract(reply)
	switch {
	case err != nil:
		return nil, fmt.Sprintf("the %s answered with a sweep block the harness cannot read, so what the pass found is only in the conversation: %v", role, err)
	case result == nil:
		return nil, fmt.Sprintf("the %s answered in prose without a sweep block, so what the pass found is only in the conversation", role)
	case note != "":
		return result, fmt.Sprintf("the %s answered with more than one sweep block, which is not a failure: %s", role, note)
	default:
		return result, ""
	}
}

// notWoken marks the failures where the turn asked the role nothing, so what is
// recorded about the firing says so rather than claiming a pass that produced
// nothing. They are the same three the stopped-work delivery names, for the same
// reasons: a provider with no capacity never put the message in front of the
// role, and neither did one nobody is logged into or nobody can reach; a pause
// placed between the claim and the turn refused it before the provider was
// reached; and a cancellation is the harness's own death rather than anything
// about the role.
//
// Unlike the delivery, none of them gives anything back. A recurring task's
// cadence is not a budget of attempts at one specific thing: the next firing
// looks at everything this one would have, so it waits for the next cadence
// rather than being retried at once against a provider that is still out of
// capacity.
func notWoken(err error) error {
	// A message the harness refused, or a turn it could not assemble, never
	// reached the provider either — and unlike the refusals below it is not
	// waited out: the next firing composes the same message and meets the same
	// refusal, so the firing is recorded as failed with its cause.
	switch {
	case errors.Is(err, chat.ErrMessageRefused):
		return &orchestrator.NotStartedError{Cause: runstate.PreTurnMessageRefused, Err: err}
	case errors.Is(err, chat.ErrTurnUnassembled):
		return &orchestrator.NotStartedError{Cause: runstate.PreTurnContextUnassembled, Err: err}
	}
	// A turn whose reads the provider would not guard waits on the product's
	// reading guard hold, which lifts by itself (chat.ErrReadingGuardOff), so it
	// is the role never having been asked rather than a failed firing.
	var held *chat.OperatorHoldError
	if errors.Is(err, chat.ErrProviderCapacity) || errors.Is(err, chat.ErrProviderAway) || errors.Is(err, chat.ErrReadingGuardOff) || errors.As(err, &held) || errors.Is(err, chat.ErrTurnAbandoned) {
		return fmt.Errorf("%w: %w", orchestrator.ErrRoleUnreachable, err)
	}
	return err
}

// passNotOpened is a conversation that could not be opened for the turn. It is
// always unreachable — nothing was asked — and it is a firing that failed
// before its first turn as well, unless what stopped the opening was the
// provider answering nobody, the operator's pause, or a held conversation,
// which are waits with records of their own.
func passNotOpened(err error) error {
	unreachable := fmt.Errorf("%w: %w", orchestrator.ErrRoleUnreachable, err)
	var held *chat.OperatorHoldError
	if errors.Is(err, chat.ErrProviderCapacity) || errors.Is(err, chat.ErrProviderAway) || errors.As(err, &held) || errors.Is(err, chat.ErrTurnAbandoned) || errors.Is(err, context.Canceled) || errors.Is(err, runstate.ErrConversationHeld) {
		return unreachable
	}
	return &orchestrator.NotStartedError{Cause: runstate.PreTurnConversationUnopened, Err: unreachable}
}

// turnRunning is one turn's running time: the context its work runs under,
// whose time limit starts the first time begin is called, and how long the
// turn waited before that. begin is called once the turn holds its
// conversation, and again by Wake for an opener that never called it; every
// call after the first returns the same context.
type turnRunning struct {
	begin  func() context.Context
	stop   func()
	waited time.Duration
}

// startRunning is a turn's running time, asked for at asked and bounded by
// bound from whenever begin is first called.
func startRunning(parent context.Context, bound time.Duration, asked time.Time) *turnRunning {
	running := &turnRunning{stop: func() {}}
	var ctx context.Context
	running.begin = func() context.Context {
		if ctx == nil {
			running.waited = max(time.Since(asked), 0)
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(parent, bound)
			running.stop = cancel
		}
		return ctx
	}
	return running
}

// turnLimit is the woken agent's configured turn limit, which is the harness's
// figure for an agent that states none and for one the configuration does not
// name, whose opening is refused on its own account.
func (r roleConversation) turnLimit(role domain.AgentRole, agent string) time.Duration {
	if _, configured, err := conversationAgent(r.config, role, agent); err == nil {
		return configured.TimeLimits.TurnLimit()
	}
	return chat.DefaultTurnTimeout
}

// waitLimit bounds how long a woken agent's turn may wait for its conversation
// to be free: the agent's message limit, which the configuration refuses unless
// it is longer than the turn limit, so a pass can wait out a whole turn of
// somebody else's and still be taken. It is the harness's figure for an agent
// the configuration does not name.
func (r roleConversation) waitLimit(role domain.AgentRole, agent string) time.Duration {
	if _, configured, err := conversationAgent(r.config, role, agent); err == nil {
		return configured.TimeLimits.MessageLimit()
	}
	return config.DefaultMessageTimeLimit
}

func (r roleConversation) opener() func(context.Context, func() context.Context, domain.AgentRole, string, string, orchestrator.RecurringTurnOptions) (*chat.Session, *runstate.ConversationHold, *runstate.SweepConversationReplacement, error) {
	if r.open != nil {
		return r.open
	}
	return func(ctx context.Context, running func() context.Context, role domain.AgentRole, agent, model string, options orchestrator.RecurringTurnOptions) (*chat.Session, *runstate.ConversationHold, *runstate.SweepConversationReplacement, error) {
		prepared, err := prepareChat(ctx, role, agent, r.configPath, r.errors())
		if err != nil {
			return nil, nil, nil, err
		}
		if err := prepared.onModel(model); err != nil {
			return nil, nil, nil, err
		}
		// A scheduled pass waits for the hold like an operator's command, but
		// still defers a provider refusal to its next cadence instead of sleeping
		// through a usage window. Queueing and provider waiting are independent.
		hold, err := prepared.claim(ctx, true, r.errors())
		if err != nil {
			return nil, nil, nil, err
		}
		// The conversation is held, so the turn's time limit starts here.
		ctx = running()
		replacement, err := recurringReplacement(prepared.store, prepared.identity, options)
		if err != nil {
			return nil, nil, nil, errors.Join(err, hold.Release())
		}
		session, err := prepared.open(ctx, hold, replacement != nil, false, r.errors())
		if err != nil {
			return nil, nil, nil, errors.Join(err, hold.Release())
		}
		if replacement != nil {
			replacement.TookOver = session.TookOver()
		}
		return session, hold, replacement, nil
	}
}

// Called under the hold: another task or the operator may already have replaced
// the conversation, which ends the old conversation's missing-report count.
func recurringReplacement(store *runstate.ConversationStore, identity runstate.ConversationIdentity, options orchestrator.RecurringTurnOptions) (*runstate.SweepConversationReplacement, error) {
	if options.FreshAfter == "" {
		return nil, nil
	}
	current, err := store.Load(identity)
	if errors.Is(err, runstate.ErrNoConversation) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no new conversation was started for the pass: the record of the one it would replace could not be read, and is left as it is. Why it could not be read: %w", err)
	}
	if current.ConversationID != options.FreshAfter {
		return nil, nil
	}
	return &runstate.SweepConversationReplacement{Previous: current.ConversationID, Reason: options.FreshReason}, nil
}

func (r roleConversation) errors() io.Writer {
	if r.stderr == nil {
		return io.Discard
	}
	return r.stderr
}

// defaultRenderedSweeps bounds how many recorded sweeps a listing shows when
// nobody said. The most recent are kept rather than the oldest: what an operator
// usually wants from a schedule is what it has been doing lately.
//
// It is a default rather than a cap, which is the part worth stating. An hourly
// task fills twenty passes before the day is out, and the question these reports
// exist to answer — whether a week of fixes filed root-cause work or quietly
// repaired the same thing seven times — needs the week rather than the morning.
// So `--limit` widens it and `--limit 0` reads the whole log, and the listing
// says which of the two it is showing.
const defaultRenderedSweeps = 20

type sweepsOutput struct {
	Sweeps []runstate.Sweep `json:"sweeps"`
	// Unreadable are the lines of the log that would not decode. They are carried
	// beside the sweeps rather than raised as a failure for the reason the store
	// sets them aside: one torn write must not cost every report around it. They
	// are never left out, because a listing that quietly dropped records would be
	// worse than the failure it replaced.
	Unreadable []runstate.UnreadableSweep `json:"unreadable,omitempty"`
	Error      string                     `json:"error,omitempty"`
}

// readSweeps shows what the recurring tasks have produced. It is read-only: a
// sweep is written once and never revised, and nothing here fires one, retires
// one, or decides anything about what a pass found.
//
// It exists for the same reason `yoyo reports` does. A pass that runs at three in
// the morning tells nobody anything if reading it costs an interactive
// conversation with a provider behind it, and a schedule whose output is out of
// reach of anything scripted is one nobody will ever summarize.
func readSweeps(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("sweeps", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	task := flags.String("task", "", "show only this recurring task's sweeps (default: all of them)")
	limit := flags.Int("limit", defaultRenderedSweeps, "show this many of the most recent sweeps, or 0 for every one recorded")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "sweeps does not accept positional arguments: name a task with --task")
		printSweepsUsage(stderr)
		return 2
	}
	if *limit < 0 {
		fmt.Fprintln(stderr, "--limit cannot be negative; use 0 to read every recorded sweep")
		return 2
	}
	parts, err := buildComponents(*configPath)
	if err != nil {
		return reportSweepFailure(stdout, stderr, *jsonOutput, err)
	}
	// The unreadable lines come back beside the sweeps rather than instead of
	// them: a log with one torn write still holds every report around it, and
	// those are what somebody came here to read. What they cannot be is silent,
	// so they are shown either way.
	recorded, unreadable, err := parts.store.Sweeps().List()
	// A scan that failed part way through is not a listing lost. List returns what
	// it read before the failure, and those passes are exactly what somebody came
	// here for, so the failure is carried alongside them and said after them
	// rather than in place of them. The command still exits non-zero: what changes
	// is that a log which cannot be read to the end costs the reader the tail of
	// the pile instead of all of it. A failure that read nothing at all has
	// nothing to render and is reported on its own, as it always was.
	partial := err
	if partial != nil && len(recorded) == 0 && len(unreadable) == 0 {
		return reportSweepFailure(stdout, stderr, *jsonOutput, partial)
	}
	if named := strings.TrimSpace(*task); named != "" {
		filtered := make([]runstate.Sweep, 0, len(recorded))
		for _, entry := range recorded {
			if entry.Task == named {
				filtered = append(filtered, entry)
			}
		}
		recorded = filtered
	}
	// JSON is unbounded whatever --limit says, and always has been: it is what
	// something summarizing a week reads, and a bound there would be a bound on
	// what a script can see rather than on what fits a terminal.
	if *jsonOutput {
		out := sweepsOutput{Sweeps: recorded, Unreadable: unreadable}
		if partial != nil {
			out.Error = partial.Error()
		}
		if code := writeJSON(stdout, stderr, out); code != 0 {
			return code
		}
		if partial != nil {
			return 1
		}
		return 0
	}
	// A pass's account is a role's own words, and a role that named work by its
	// number alone is read here with each item's title beside it. A tracker
	// that cannot be listed costs the titles and nothing else.
	titles, _ := readmodel.ReadWorkItemTitles(context.Background(), readmodel.Sources{Tracker: parts.tracker(), TrackerTimeout: trackerCommandTimeout, TrackerPrefixes: []string{string(parts.config.Product.ID)}})
	fmt.Fprint(stdout, renderSweeps(recorded, unreadable, *limit, titles, readmodel.ReadTextTerms(parts.repository)))
	if partial != nil {
		// Said after the listing rather than before it, and on stderr, so what a
		// reader is looking at stays on stdout whole: the sweeps above are real
		// records, and what this adds is that there may be more of them than the
		// reading reached.
		fmt.Fprintf(stderr, "the sweep log could not be read to the end, so the listing above stops where the reading stopped rather than where the log does: %v\n", partial)
		return 1
	}
	return 0
}

func reportSweepFailure(stdout, stderr io.Writer, jsonOutput bool, err error) int {
	if jsonOutput {
		if code := writeJSON(stdout, stderr, sweepsOutput{Error: err.Error()}); code != 0 {
			return code
		}
		return 1
	}
	fmt.Fprintf(stderr, "sweeps failed: %v\n", err)
	return 1
}

// renderSweeps writes the pile most recent first, because what a reader wants
// from a schedule is usually what it has been doing lately.
//
// A limit of zero shows everything, and a listing that is showing part of the
// pile says so and says how to see the rest — the bound is what fits a terminal
// rather than what the log holds, and a reader who cannot tell the difference is
// a reader who thinks the schedule started yesterday.
func renderSweeps(recorded []runstate.Sweep, unreadable []runstate.UnreadableSweep, limit int, titles *readmodel.WorkItemTitles, wording ...*readmodel.TextTerms) string {
	var words *readmodel.TextTerms
	if len(wording) > 0 {
		words = wording[0]
	}
	var rendered strings.Builder
	// Said first, and said whether or not there is anything else to show: a log
	// that has lost a record is the thing a reader most needs to know before they
	// draw a conclusion from what is left.
	for _, torn := range unreadable {
		fmt.Fprintf(&rendered, "line %d of the sweep log could not be read, so one pass is missing from what follows: %s\n", torn.Line, torn.Problem)
	}
	if len(unreadable) > 0 {
		rendered.WriteString("\n")
	}
	if len(recorded) == 0 {
		rendered.WriteString("no recurring task has recorded a sweep yet\n")
		return rendered.String()
	}
	shown := recorded
	if limit > 0 && len(shown) > limit {
		shown = shown[len(shown)-limit:]
		fmt.Fprintf(&rendered, "%d sweep(s) recorded; the most recent %d follow. --limit reads further back, --limit 0 reads all of them\n\n",
			len(recorded), len(shown))
	}
	unresolved := 0
	for index := len(shown) - 1; index >= 0; index-- {
		// Each pass is cited on its own, so an item two passes both name is
		// shown with its state in each of them rather than only in the newer.
		said := renderSweep(shown[index])
		if shown[index].References == nil {
			// Only a pass recorded without its references can carry a short id
			// nobody resolved when it was written.
			unresolved += titles.Unresolved(said)
		}
		rendered.WriteString(words.Render(titles.Cite(said)))
		if index > 0 {
			rendered.WriteString("\n")
		}
	}
	if said := readmodel.UnresolvedSays(unresolved); said != "" {
		rendered.WriteString("\n" + said + "\n")
	}
	return rendered.String()
}

// renderSweep writes one pass: what it was, what it found, and what it needs.
// The questions come first among the findings for the reason the report exists —
// a report with no questions asks for nothing, and an operator reading these at
// leisure has to be able to see that at a glance.
func renderSweep(recorded runstate.Sweep) string {
	var rendered strings.Builder
	if recorded.HarnessPass() {
		return renderHarnessPass(recorded)
	}
	fmt.Fprintf(&rendered, "%s  %s (%s), %d turn(s)",
		recorded.StartedAt.UTC().Format(time.RFC3339), recorded.Task, recorded.Role, recorded.Turns)
	if recorded.CostUSD > 0 {
		fmt.Fprintf(&rendered, ", $%.4f", recorded.CostUSD)
	}
	if recorded.Model != "" {
		fmt.Fprintf(&rendered, ", on %s", recorded.Model)
	}
	rendered.WriteString("\n")
	// How long the pass stood due before it was taken, so a pass that waited on
	// another's reads as one that waited rather than as one that was on time.
	if waited, known := recorded.Waited(); known && recorded.Missed == nil {
		fmt.Fprintf(&rendered, "  fell due at %s and waited %s before it was taken\n",
			recorded.DueAt.UTC().Format(time.RFC3339), waited.Round(time.Second))
	}
	// And, apart from that, how long it waited for its conversation once taken
	// and how long it ran: only the running counts against a turn's time limit.
	if recorded.ConversationWait > 0 || recorded.Ran > 0 {
		fmt.Fprintf(&rendered, "  waited %s for its conversation to be free, then ran %s\n",
			recorded.ConversationWait.Round(time.Second), recorded.Ran.Round(time.Second))
	}
	// A summoned pass is said as one before anything it found: it is the pass
	// that ran because the line stopped, and a reader scanning the log for why
	// the hourly cadence has an extra entry in it is owed the answer first.
	if recorded.Summoned != "" {
		fmt.Fprintf(&rendered, "  summoned ahead of its schedule by %s\n", recorded.Summoned)
	}
	// A firing that never reached its first turn is said as the failed firing it
	// is, ahead of anything else: it is not a pass that found less, and it is not
	// partial, and the next firing will meet the same refusal.
	if recorded.NotStarted != "" {
		fmt.Fprintf(&rendered, "  FAILED FIRING: it failed before its first turn — %s\n", recorded.NotStarted.Describe())
	}
	// A skipped firing is said as one, with the sentence its record keeps, so it
	// reads as a decision not to spend rather than as a pass that reached nobody.
	if recorded.Skipped != nil {
		fmt.Fprintf(&rendered, "  SKIPPED: %s\n", recorded.Skipped.Reason)
	}
	if recorded.Failed && recorded.NotStarted == "" {
		rendered.WriteString("  FAILED PASS: it did not complete\n")
	}
	if quick := recorded.QuickStart; quick != nil {
		fmt.Fprintf(&rendered, "  started without the usual wait, because %s (%d of at most %d in a row)\n", quick.Reason.Describe(), quick.InARow, runstate.MaxQuickStarts)
	}
	if recorded.ReportRequests > 0 {
		fmt.Fprintf(&rendered, "  asked for a missing closing report %d time(s)\n", recorded.ReportRequests)
	} else if recorded.ReportRetried {
		rendered.WriteString("  asked for a missing closing report on this pass\n")
	}
	if recorded.Ended != "" {
		fmt.Fprintf(&rendered, "  ended because %s\n", recorded.Ended.Describe())
	}
	if next := recorded.NextStartedQuickly; next != nil {
		fmt.Fprintf(&rendered, "  the role's next pass started without the usual wait, at %s\n", next.UTC().Format(time.RFC3339))
	}
	if recorded.MissingReport && !recorded.Failed && recorded.Result != nil && !recorded.StoppedForRestart {
		rendered.WriteString("  its last turn gave no closing report, so the pass kept the account its earlier turns gave\n")
	}
	if recorded.StoppedForRestart {
		if recorded.Result != nil {
			rendered.WriteString("  stopped part-way so the harness could restart into a new build; it kept the account its earlier turns gave and is tried again on the new build\n")
		} else {
			rendered.WriteString("  stopped part-way so the harness could restart into a new build, before any turn gave its account; it is tried again on the new build\n")
		}
	}
	if replacement := recorded.ConversationReplacement; replacement != nil {
		fmt.Fprintf(&rendered, "  replaced conversation %s with %s: %s\n", replacement.Previous, recorded.ConversationID, replacement.Reason)
		if replacement.TookOver != "" {
			fmt.Fprintf(&rendered, "    %s\n", strings.ReplaceAll(replacement.TookOver, "\n", "\n    "))
		}
	}
	// A missed pass is said as one, naming the trigger that owed it, so a gap
	// reads as a pass owed rather than as a quiet one.
	if recorded.Missed != nil {
		how := "no pass followed it"
		if recorded.Missed.How == runstate.MissCancelled {
			how = "cancelled before it completed"
		} else if recorded.Missed.How == runstate.MissConversationHeld {
			how = "its wait for a held conversation ended before its first turn"
		}
		fmt.Fprintf(&rendered, "  MISSED PASS: its %s — %s\n", recorded.Missed.Trigger.Describe(), how)
	}
	// A program manager's pass says what it was handed, so a burst that woke the
	// instance once reads as one pass carrying the burst.
	if carried := describeCarried(recorded.Events); carried != "" {
		fmt.Fprintf(&rendered, "  carried %s since its last pass\n", carried)
	}
	// What the pass was handed of the work waiting in its role's conversation,
	// in the order it was handed, and which of it it took: the first item is
	// what the role was asked to reach first.
	if handed := describeDelivered(recorded); handed != "" {
		fmt.Fprintf(&rendered, "  %s\n", handed)
	}
	if left := describeRulingsStanding(recorded); left != "" {
		fmt.Fprintf(&rendered, "  %s\n", left)
	}
	// Each time the provider compacted a session the pass ran in, because the
	// detail it dropped is only in the conversation's record from then on.
	for _, compaction := range recorded.Compactions {
		fmt.Fprintf(&rendered, "  %s\n", describeCompaction(compaction))
	}
	if recorded.Result == nil && recorded.Skipped != nil {
		return rendered.String()
	}
	if recorded.Result == nil {
		fmt.Fprintf(&rendered, "  no account of this pass was recorded: %s\n", nonEmptySweepProblem(recorded.Problem))
		return rendered.String()
	}
	// The role's own words, with each short id it wrote shown as the full id it
	// named when the pass was recorded.
	account := recorded.ExpandedAccount()
	for _, question := range account.Questions {
		fmt.Fprintf(&rendered, "  ? %s\n", question)
	}
	if summary := strings.TrimSpace(account.Summary); summary != "" {
		fmt.Fprintf(&rendered, "  %s\n", summary)
	}
	for _, finding := range account.Findings {
		fmt.Fprintf(&rendered, "  - [%s] %s\n", finding.Disposition, finding.Issue)
		if detail := strings.TrimSpace(finding.Detail); detail != "" {
			fmt.Fprintf(&rendered, "      %s\n", detail)
		}
		if len(finding.Filed) > 0 {
			fmt.Fprintf(&rendered, "      filed: %s\n", strings.Join(finding.Filed, ", "))
		}
		if finding.SilentRepair() {
			fmt.Fprintf(&rendered, "      fixed with nothing filed for the root cause\n")
		}
	}
	// A pass whose findings left nothing outside its account says so under
	// them, because what it found is lost to the role at its next compaction.
	if recorded.Untraced {
		rendered.WriteString("  UNTRACED: it left no trace of these findings — no memory written, no lane report changed, no report filed, no work admitted; its next pass is told which they were\n")
	}
	// What the role recommended on the changes proposed to its own documents,
	// after the findings: it is the batch `yoyo amendment` decides from, and the
	// verdict is the role's argument rather than anything settled.
	for _, recommendation := range recorded.Result.Recommendations {
		verdict := string(recommendation.Verdict)
		if recommendation.Verdict == sweep.RecommendMerge && strings.TrimSpace(recommendation.Into) != "" {
			verdict += " into " + strings.TrimSpace(recommendation.Into)
		}
		fmt.Fprintf(&rendered, "  > recommends %s for %s\n", verdict, recommendation.Proposal)
		if reason := strings.TrimSpace(recommendation.Reason); reason != "" {
			fmt.Fprintf(&rendered, "      %s\n", reason)
		}
	}
	// What the pass found auditing closed work against the standing goals: every
	// item it checked, which goals, and what became of each violation.
	if len(recorded.Result.Audits) > 0 {
		fmt.Fprintf(&rendered, "  audited %d closed item(s) against the standing goals\n", len(recorded.Result.Audits))
	}
	for _, audit := range recorded.Result.Audits {
		fmt.Fprintf(&rendered, "  * %s %s, checked against %s\n", strings.ToUpper(string(audit.Finding)), audit.Item, strings.Join(audit.Goals, "; "))
		if detail := strings.TrimSpace(audit.Detail); detail != "" {
			fmt.Fprintf(&rendered, "      %s\n", detail)
		}
		switch {
		case strings.TrimSpace(audit.Correction) != "":
			fmt.Fprintf(&rendered, "      corrected by %s\n", strings.TrimSpace(audit.Correction))
		case audit.Deferred:
			rendered.WriteString("      deferred: this pass had admitted its corrections, so a later pass takes it\n")
		}
	}
	if recorded.Problem != "" {
		fmt.Fprintf(&rendered, "  %s\n", recorded.Problem)
	}
	return rendered.String()
}

// renderHarnessPass writes one pass of the supervisor's own maintenance: it
// woke no role, so the header says whose pass it was, and
// each step follows in the order it was taken with what became of it. A step
// that was skipped or failed is written in capitals, because a pass that did
// less than it was meant to is what a reader of these is looking for.
func renderHarnessPass(recorded runstate.Sweep) string {
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "%s  %s (the supervisor's own pass, no role woken)\n",
		recorded.StartedAt.UTC().Format(time.RFC3339), recorded.Task)
	if recorded.Result != nil {
		if summary := strings.TrimSpace(recorded.Result.Summary); summary != "" {
			fmt.Fprintf(&rendered, "  %s\n", summary)
		}
	}
	for _, step := range recorded.Steps {
		outcome := string(step.Outcome)
		if step.Outcome != runstate.StepRan {
			outcome = strings.ToUpper(outcome)
		}
		fmt.Fprintf(&rendered, "  - %s: %s", step.Name, outcome)
		if detail := strings.TrimSpace(step.Detail); detail != "" {
			fmt.Fprintf(&rendered, ", %s", detail)
		}
		rendered.WriteString("\n")
	}
	return rendered.String()
}

// describeCarried says how many events of each class a pass was handed, in the
// order the classes are defined, and nothing for a pass handed none.
func describeCarried(events map[string]int) string {
	var parts []string
	for _, class := range config.TriggerEvents {
		count := events[string(class)]
		switch {
		case count == 1:
			parts = append(parts, "1 "+strings.TrimSuffix(string(class), "s"))
		case count > 1:
			parts = append(parts, fmt.Sprintf("%d %s", count, class))
		}
	}
	return strings.Join(parts, ", ")
}

// maxRenderedDelivered is how many handed items a pass's entry names before it
// counts the rest; the first is the one the line is read for.
const maxRenderedDelivered = 5

// describeCompaction says when the provider compacted a pass's session, why
// where it said, and the sizes it reported.
func describeCompaction(compaction backend.ProviderCompaction) string {
	said := "the provider compacted the session at " + compaction.At.UTC().Format(time.RFC3339)
	switch {
	case compaction.BeforeTokens > 0 && compaction.AfterTokens > 0:
		said += fmt.Sprintf(", from %d tokens to %d", compaction.BeforeTokens, compaction.AfterTokens)
	case compaction.BeforeTokens > 0:
		said += fmt.Sprintf(", from %d tokens; it did not say how large the session was after", compaction.BeforeTokens)
	default:
		said += "; it reported no sizes"
	}
	if trigger := strings.TrimSpace(compaction.Trigger); trigger != "" {
		said += fmt.Sprintf(" (its reason: %s)", trigger)
	}
	return said
}

// describeDelivered says what a pass was handed, in order, with whether it took
// each, and nothing for a pass handed none. An item not taken is said in
// capitals, so the distinction survives a terminal that renders no emphasis.
func describeDelivered(recorded runstate.Sweep) string {
	if len(recorded.Delivered) == 0 {
		return ""
	}
	answered := recorded.Turns > 0 && recorded.Result != nil
	var toTake, apart []runstate.DeliveredWork
	for _, item := range recorded.Delivered {
		if item.Apart {
			apart = append(apart, item)
		} else {
			toTake = append(toTake, item)
		}
	}
	var said []string
	if len(toTake) > 0 {
		var named []string
		for index, item := range toTake {
			if index == maxRenderedDelivered {
				named = append(named, fmt.Sprintf("and %d further", len(toTake)-index))
				break
			}
			state := "taken"
			switch {
			case item.Taken:
			case !answered:
				state = "not acted on, and no account says why"
			case item.Reason != "":
				state = "NOT TAKEN — " + item.Reason
			default:
				state = "NOT TAKEN — no reason given"
			}
			named = append(named, fmt.Sprintf("%s (P%d) %s", item.ID, item.Priority, state))
		}
		said = append(said, fmt.Sprintf("handed %s of the work waiting in the %s's conversation, in order: %s",
			plural(len(toTake), "item", "items"), recorded.Role.Title(), strings.Join(named, "; ")))
	}
	if len(apart) > 0 {
		// Items listed apart from the work to take needed no "left" entry, so
		// they are said apart, with what each waits on, never as left.
		var named []string
		for index, item := range apart {
			if index == maxRenderedDelivered {
				named = append(named, fmt.Sprintf("and %d further", len(apart)-index))
				break
			}
			named = append(named, fmt.Sprintf("%s (P%d) %s", item.ID, item.Priority, item.HeldOutside))
		}
		said = append(said, fmt.Sprintf("listed %s apart from the work to take, needing no decision while it waits: %s",
			plural(len(apart), "item", "items"), strings.Join(named, "; ")))
	}
	return strings.Join(said, "; and ")
}

// describeRulingsStanding says which waiting items a pass was not handed
// because the role's ruling on each stands, and nothing for a pass that left
// none out.
func describeRulingsStanding(recorded runstate.Sweep) string {
	if len(recorded.RulingsStanding) == 0 {
		return ""
	}
	named := recorded.RulingsStanding
	if len(named) > maxRenderedDelivered {
		named = append(append([]string(nil), named[:maxRenderedDelivered]...), fmt.Sprintf("and %d further", len(recorded.RulingsStanding)-maxRenderedDelivered))
	}
	noun := "items"
	if len(recorded.RulingsStanding) == 1 {
		noun = "item"
	}
	return fmt.Sprintf("left out %d %s waiting in the %s's conversation because the %s's ruling on each stands and nothing about it had changed since it was dealt with: %s",
		len(recorded.RulingsStanding), noun, recorded.Role.Title(), recorded.Role.Title(), strings.Join(named, ", "))
}

func nonEmptySweepProblem(problem string) string {
	if trimmed := strings.TrimSpace(problem); trimmed != "" {
		return trimmed
	}
	return "nothing was recorded about what stopped it"
}

func printSweepsUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo sweeps [options]

What the recurring tasks found on their own schedule. A recurring task wakes a
role every so often to look at its own domain -- the development manager over
work that has stopped moving, say -- and nobody is watching those turns, so each
firing ends in a durable report. This is where they are read.

Each pass leads with the questions it could not settle itself, because that is
the only part of a report that asks for anything: a report with no questions
needs no attention. Below them come the pass's summary and what it found, each
finding with what the role did about it -- fixed, filed, consulted, or left --
and the work it filed for the root cause. A fix that filed nothing is named as
one, which is the whole of what a run of these reports is read for.

A finding has to leave a trace outside the account on the same pass: a memory
written, a lane report changed, a report filed, or work admitted. A pass whose
findings left none is marked UNTRACED; its task's next pass is told which
findings they were, and until then "yoyo status" shows it waiting on the role.

Each pass's header names the model its turns ran on: the task's own where it
names one with "model", the role's configured model where it does not, and the
alternate where the provider moved the turn. "yoyo status --spend" sums the
same records by task and model.

On a development manager's pass some findings are the harness's own: the open
pull requests the forge is holding for work that is closed, or for a branch the
target already carries. Each is stated once, as left, and closing it is
somebody's decision rather than the harness's.

On a pass of a role that owns documents -- the architect over the designs and
decisions, the product manager over the product home -- the harness puts the
undecided changes other roles proposed to those documents in front of it,
oldest first and at most ten a pass. The role decides the ones against its own
documents with its "amendment" action, which records the decision under its
own authority, and you are told afterwards. On a change to the brief or the
goals that does not say it is consistent with their intent, which is yours to
decide, the account carries what it recommended instead: approve, decline, or
merge with another, with the reason. Those are shown after the findings. A
recommendation settles nothing: "yoyo amendment approve" and "yoyo amendment
decline" record your decision, under the owner's authority. Each pass's batch
of the changes you decide is said to you once, directly, as one decision list,
and "yoyo status" names it until every proposal in it is decided.

Four outcomes look alike and are not: a pass that found nothing shows its own
summary and no findings, which on a healthy harness is most of them; a pass that
produced no account says so and names what stopped it; a pass stopped by its
turn bound is recorded as partial, so it is never mistaken for a finished one;
and a firing that failed before its first turn -- a message the harness
refused, a conversation that would not open, a turn that would not assemble --
is marked FAILED FIRING with its cause. A task that fails that way twice in a
row is also on "yoyo status"'s needs-a-human line and said in the channel, and
the first firing that takes a turn ends that pre-turn signal; a product pass
finding raised after three failures clears only when the pass next carries out
its work. A pass that carried out its actions and says more is waiting is
partial, not failed, and ends a run of failures; so is one whose reply wrote its
report block more than once, which is read by the last.

A product pass that fails three times in a row also files one finding in the
report pile. The factory-flow program manager watches and must answer it in
her next pass and existing digest; the development manager resolves the cause.
When the development manager's own pass fails, the factory-flow program manager
answers and resolves it; when that program manager's own pass fails, or none is
configured, the Lead Product Manager does. Without a factory-flow instance, the
development manager watches other roles' failures too. The finding carries the
end of what the failed session printed. The same
finding appears in status and the dashboard's Factory problems section, with
its failure count kept current, each line leading with what went wrong in
ordinary words. Only that pass carrying out its work clears it, recording
the total failures in the report handling log. A report handling naming a
person-only remedy names the operator with the exact step.

A missed pass is marked MISSED PASS with the trigger that owed it: a schedule
or an instance's events that no pull took for a whole interval, or a pass
cancelled before it completed because the session carrying it stopped.

A pass handed the work waiting in its role's conversation says what it was
handed, in order, with each item's priority and whether the pass took it. The
first item is the one the role was asked to reach first; where the pass did not
take it, the harness also writes a note on that item, and "yoyo status" names it
on the role's line under "Recurring passes over conversation work".

A program manager instance's passes are listed under the instance's name, and
a pass its events woke -- landings, admissions, stoppages since its last pass
-- says how many of each it carried under its header.

A pass the intake brake summoned ahead of its schedule says so under its header,
naming what tripped the brake. It is the development manager's sweep fired the
moment the line stopped, with the blocked runs in front of her, and it counts as
a firing: the schedule runs on from it.

The twenty most recent passes are shown by default, which for an hourly task is
under a day. "--limit 200" reads further back and "--limit 0" reads every pass
recorded, which is what the question these reports exist for actually needs: a
week of them, read together, is how filed root-cause work is told from the same
thing quietly repaired seven times. "--json" is never bounded and always carries
the whole log.

A line of the log that will not decode -- a write a crash interrupted -- is named
and set aside rather than failing the listing, so one torn record never costs the
reports around it.

It is read-only. A sweep is written once and never revised, and nothing here
fires one, retires one, or decides anything about what a pass found. Which tasks
run, how often, and what they are told is configuration; see the recurring tasks
section of docs/guides/configuration/agents.md.

Options:
  --config <path>   configuration file (default: the nearest .yoyodyne/config.yaml)
  --task <name>     show only this recurring task's sweeps
  --limit <n>       show this many of the most recent passes (default 20, 0 for all)
  --json            emit machine-readable JSON`)
}

// roleEndpoint is what a recurring turn asks the provider for: the agent
// configured for the role, or the program manager instance named, with the
// alternate it fails over to.
func roleEndpoint(cfg config.Config) func(domain.AgentRole, string) (readmodel.AgentEndpoint, bool) {
	endpoints := agentEndpoints(cfg)
	return func(role domain.AgentRole, agent string) (readmodel.AgentEndpoint, bool) {
		if agent == "" {
			agent = agentNameForRole(cfg, role)
		}
		for _, endpoint := range endpoints {
			if endpoint.Name == agent && agent != "" {
				return endpoint, true
			}
		}
		return readmodel.AgentEndpoint{}, false
	}
}

// unpublishedDocuments lists the documents every role's conversation keeps
// waiting to be published, held for sending or not, less those the repository's
// documents show have landed or been replaced by a revision landed since
// (runstate.StillUnpublished). It reads the records and the documents and
// changes nothing.
type unpublishedDocuments struct {
	store  *runstate.ConversationStore
	landed artifactLoader
}

// artifactLoader is the part of a document store that loads the documents as
// the repository holds them.
type artifactLoader interface {
	Load() (artifact.Set, error)
}

func (d unpublishedDocuments) Unpublished() ([]runstate.PendingWrite, error) {
	conversations, err := d.store.Recorded()
	if err != nil {
		return nil, err
	}
	if d.landed == nil {
		return runstate.UnpublishedWrites(conversations), nil
	}
	// Documents that will not load leave every recorded revision listed, as it
	// was before landed ones were left out: one listed twice is a pass's
	// nuisance, and none listed would hide every overlap.
	set, err := d.landed.Load()
	if err != nil {
		return runstate.UnpublishedWrites(conversations), nil
	}
	return runstate.StillUnpublished(conversations, set.Find), nil
}
