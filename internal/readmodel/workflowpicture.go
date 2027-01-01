package readmodel

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/rolecapability"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// The reading behind the picture of the workflow: the roles this project
// configures, the model each runs on, how a change lands, and who hands work to
// whom (docs/designs/workflow-diagrams.md). Every surface that draws the
// workflow draws this and nothing else.
//
// It states no fact of its own. Who hands what to whom is the list of handoffs,
// whether an agent may is the permission its conversation checks, and which agent
// does a role's work, which models serve it and how a change lands are the
// configuration's own functions. It reads a loaded configuration and writes nothing.
//
// It carries no account, token, channel, person, path or command, so nothing
// that draws it can show one.

// PictureBoxKind is what a box stands for.
type PictureBoxKind string

const (
	PictureOperator       PictureBoxKind = "operator"
	PictureReader         PictureBoxKind = "reader"
	PictureAgent          PictureBoxKind = "agent"
	PictureProgramManager PictureBoxKind = "program-manager"
	PictureLanding        PictureBoxKind = "landing"
	// PictureStep and PictureEnd are the steps of a run and the ways it can end
	// (RunSteps), which stand in a picture of their own.
	PictureStep PictureBoxKind = "step"
	PictureEnd  PictureBoxKind = "end"
)

// PictureModel is one model a box's agent is served by.
type PictureModel struct {
	// ID names the line for good, whatever model it comes to say.
	ID       string         `json:"id"`
	Model    string         `json:"model"`
	Version  string         `json:"version,omitempty"`
	Provider domain.Backend `json:"provider"`
	// Setting is the key of the configuration the line came from.
	Setting string `json:"setting"`
	// When is the work the model is used for.
	When string `json:"when"`
}

// PicturePermission is one thing an agent may do, in a plain sentence.
type PicturePermission struct {
	ID    capability.Capability `json:"id"`
	Words string                `json:"words"`
}

// PictureBox is one party to the workflow.
type PictureBox struct {
	// ID names the box for good. An agent's is made from its configured name.
	ID   string         `json:"id"`
	Kind PictureBoxKind `json:"kind"`
	// Title is who it is in words, and Called is how a sentence names it.
	Title  string `json:"title"`
	Called string `json:"called"`
	// Name is an agent's configured name, Definition the role definition of the
	// project's own it fills, and Lane a program manager's lane.
	Name       string `json:"name,omitempty"`
	Definition string `json:"definition,omitempty"`
	Lane       string `json:"lane,omitempty"`
	// By says who does a step.
	By     string         `json:"by,omitempty"`
	Models []PictureModel `json:"models,omitempty"`
	// Responsible is what an agent's role decides, and May what it may do.
	Responsible string              `json:"responsible,omitempty"`
	May         []PicturePermission `json:"may,omitempty"`
	// InRun is an agent that works inside a run.
	InRun bool `json:"in_run,omitempty"`
	// Says is what else is true of the box, a sentence each.
	Says []string `json:"says,omitempty"`
	// Settings are the keys of the configuration the box came from.
	Settings []string `json:"settings,omitempty"`
	// Unread is that something the box is drawn from could not be read, which
	// Says says in words.
	Unread bool `json:"unread,omitempty"`
}

// PictureHandoff is one handoff between two boxes. Each is kept by itself: two
// that join the same boxes are drawn as one line only when they are drawn.
type PictureHandoff struct {
	// ID names it for good: the entry of the list and the two boxes.
	ID       string          `json:"id"`
	Entry    handoffs.ID     `json:"entry"`
	From     string          `json:"from"`
	To       string          `json:"to"`
	Words    string          `json:"words"`
	Paths    []handoffs.Path `json:"paths"`
	Settings []string        `json:"settings,omitempty"`
}

// WorkflowPicture is the whole reading, in the order it is drawn.
type WorkflowPicture struct {
	Boxes    []PictureBox     `json:"boxes"`
	Handoffs []PictureHandoff `json:"handoffs"`
	// DrawnFrom says which configuration this is.
	DrawnFrom string `json:"drawn_from"`
	// Notes are said about the picture as a whole.
	Notes []string `json:"notes"`
	// Steps is the steps of a run, drawn below the roles. ReadRunSteps reads
	// them, because only the code that runs work holds their definition.
	Steps RunSteps `json:"steps"`
}

// MayGive is whether a configured agent may hand work over by an act. The
// conversations answer it (chat.MayGive); this package cannot ask them itself,
// because they read this one.
type MayGive func(config.AgentConfig, handoffs.Giver) bool

const (
	operatorBox = "operator"
	readerBox   = "reader"
	landingBox  = "landing"
)

func agentBox(name string) string { return "agent:" + name }

// ReadWorkflowPicture is the picture of a loaded configuration. What of it could
// not be read is said in the box it belongs to, and the rest is drawn.
func ReadWorkflowPicture(c config.Config, unread config.Unread, mayGive MayGive) WorkflowPicture {
	r := pictureReading{config: c, unread: unread, mayGive: mayGive, agents: agentsInOrder(c)}
	return WorkflowPicture{Boxes: r.boxes(), Handoffs: r.handoffs(), Notes: r.notes(),
		DrawnFrom: "Drawn from the configuration file as it is now. Which configuration the scheduler has loaded is not known."}
}

// unreadWords end what a box that could not be read says. They give no value
// from the file.
const unreadWords = "could not be read. Arrows to and from it may be missing. The command yoyo config validate says what is wrong."

type pictureReading struct {
	config  config.Config
	unread  config.Unread
	mayGive MayGive
	// agents is every configured agent's name, in the order of the boxes.
	agents []string
}

// agentsInOrder puts the roles that decide before those that work inside a run,
// and the program managers between the two, each by role and then by name.
func agentsInOrder(c config.Config) []string {
	place := func(name string) int {
		agent := c.Agents[name]
		at := slices.Index(domain.Roles(), agent.Role)
		switch {
		case worksInRun(agent):
			at += 200
		case agent.Role == domain.RoleProgramManager:
			at += 100
		}
		return at
	}
	return slices.SortedFunc(maps.Keys(c.Agents), func(a, b string) int {
		return cmp.Or(cmp.Compare(place(a), place(b)), cmp.Compare(a, b))
	})
}

func worksInRun(agent config.AgentConfig) bool {
	return agent.Holds(capability.WorktreeMutate) || agent.Holds(capability.ReviewVerdict)
}

func (r pictureReading) boxes() []PictureBox {
	boxes := []PictureBox{{ID: operatorBox, Kind: PictureOperator, Title: "The operator", Called: "the operator"}}
	if r.config.Intake.Declared() || r.unread.Setting("intake.queries") {
		boxes = append(boxes, r.reader())
	}
	for _, name := range r.agents {
		boxes = append(boxes, r.agent(name))
	}
	return append(boxes, r.landing())
}

func (r pictureReading) reader() PictureBox {
	box := PictureBox{ID: readerBox, Kind: PictureReader, Title: "The reader of outside messages", Called: "the reader of outside messages",
		Settings: []string{"intake.queries"}}
	if r.unread.Setting(box.Settings...) {
		box.Unread, box.Says = true, []string{"The settings for outside messages " + unreadWords}
		return box
	}
	for _, name := range slices.Sorted(maps.Keys(r.config.Intake.Queries)) {
		reader := r.config.Intake.Queries[name].Reader
		same := func(line PictureModel) bool {
			return line.Model == reader.Model && line.Provider == reader.Provider
		}
		if !slices.ContainsFunc(box.Models, same) {
			// The setting leaves out the query's name, which is not shown.
			box.Models = append(box.Models, PictureModel{ID: "intake.queries." + name + ".reader", Model: reader.Model, Provider: reader.Provider,
				Setting: "intake.queries", When: "on messages from outside"})
		}
	}
	if len(box.Models) > 1 {
		for i := range box.Models {
			box.Models[i].When = "on some of the messages from outside"
		}
	}
	return box
}

func (r pictureReading) agent(name string) PictureBox {
	agent := r.config.Agents[name]
	key := "agents." + name
	if slices.Contains(r.unread.Agents, name) {
		box := PictureBox{ID: agentBox(name), Kind: PictureAgent, Title: startUpper(agent.Role.Title()), Called: r.called(name), Name: name,
			InRun: worksInRun(agent), Settings: []string{key}, Unread: true, Says: []string{"Something set for this agent " + unreadWords}}
		if agent.Role == domain.RoleProgramManager {
			box.Kind = PictureProgramManager
		}
		if agent.Role == "" {
			box.Title = "Agent whose role could not be read"
		}
		return box
	}
	box := PictureBox{ID: agentBox(name), Kind: PictureAgent, Title: startUpper(agent.Role.Title()), Called: r.called(name), Name: name,
		InRun: worksInRun(agent), Settings: []string{key}, May: r.may(name)}
	models, settings, unread := r.agentModels(name)
	box.Models, box.Settings = models, append(box.Settings, settings...)
	if unread != "" {
		box.Unread, box.Says = true, []string{unread}
	}
	if bundle, known := rolecapability.MustDefault().Bundle(agent.Role); known {
		box.Responsible = startUpper(bundle.Owns) + "."
	}
	if agent.Definition != nil {
		box.Definition = agent.Definition.Name
	}
	if agent.Role == domain.RoleProgramManager {
		box.Kind, box.Lane = PictureProgramManager, r.config.AgentLane(name)
		box.Says = append(box.Says, setToRun(agent.Triggers))
	}
	if name == r.config.AgentNameForRole(agent.Role) {
		for _, task := range r.config.RecurringTaskNames() {
			if set := r.config.RecurringTasks[task]; set.Enabled && set.Role == agent.Role {
				box.Says = append(box.Says, "the recurring task "+task+" wakes it every "+spokenInterval(set.Every.Duration()))
				box.Settings = append(box.Settings, "recurring_tasks."+task)
			}
		}
		if agent.Holds(capability.ExchangeAnswer) {
			if askers := r.askers(name); len(askers) > 0 {
				box.Says = append(box.Says, "may be asked a question by "+saidTogether(askers))
			}
		}
		if handoffs.Of(ownership.Resolve(ownership.KindReports, ownership.Record{}).Owner) == handoffs.Role(agent.Role) {
			box.Says = append(box.Says, "any role's reports reach it")
		}
	}
	return box
}

// called is how a sentence names an agent: by its role, and by its name too
// where the role alone would not say which agent is meant.
func (r pictureReading) called(name string) string {
	role := r.config.Agents[name].Role
	if role == "" {
		return "the agent " + name
	}
	said := "the " + role.Title()
	for other, agent := range r.config.Agents {
		if role == domain.RoleProgramManager || agent.Role == role && other != name {
			return said + " " + name
		}
	}
	return said
}

// askers is the roles whose agents may put a question to another, an agent's
// own role left out unless another agent fills it.
func (r pictureReading) askers(answering string) []string {
	var askers []string
	for _, name := range r.agents {
		agent := r.config.Agents[name]
		said := "the " + agent.Role.Title()
		if agent.Role == domain.RoleProgramManager {
			said = "a program manager"
		}
		if name != answering && agent.Holds(capability.ExchangeAsk) && !slices.Contains(askers, said) {
			askers = append(askers, said)
		}
	}
	return askers
}

func setToRun(triggers config.Triggers) string {
	var when []string
	if triggers.Every != 0 {
		when = append(when, "every "+spokenInterval(triggers.Every.Duration()))
	}
	if len(triggers.On) > 0 {
		events := make([]string, len(triggers.On))
		for i, event := range triggers.On {
			events[i] = string(event)
		}
		when = append(when, "on "+saidTogether(events))
	}
	if len(when) == 0 {
		return "runs only when asked"
	}
	return "set to run " + strings.Join(when, ", and ")
}

func spokenInterval(every time.Duration) string {
	var said []string
	for _, unit := range []struct {
		size time.Duration
		name string
	}{{time.Hour, "hour"}, {time.Minute, "minute"}, {time.Second, "second"}} {
		if count := every / unit.size; count > 0 {
			every -= count * unit.size
			plural := "s"
			if count == 1 {
				plural = ""
			}
			said = append(said, fmt.Sprintf("%d %s%s", count, unit.name, plural))
		}
	}
	return strings.Join(said, " ")
}

// queueSetting is named only where changes land through the merge queue: one
// nobody uses is mentioned nowhere.
const queueSetting = "execution.merge_queue"

// landing is the box for how a change lands, in the words for the way the
// settings give.
func (r pictureReading) landing() PictureBox {
	c := r.config
	box := PictureBox{ID: landingBox, Kind: PictureLanding, Title: "How a change lands", Called: "how a change lands",
		Settings: []string{"approvals.integration", "approvals.publishing"}}
	if r.unread.Setting(append([]string{queueSetting}, box.Settings...)...) {
		box.Unread, box.Says = true, []string{"A setting for how a change lands " + unreadWords}
		return box
	}
	way := c.ChangeLands(false)
	box.Says = []string{landingWords[way]}
	if way == config.MergeQueueLands {
		box.Settings = append(box.Settings, queueSetting)
	}
	if apart := c.ChangeLands(true); c.Intent.Repository != "" && apart != way {
		box.Says = append(box.Says, intentLandingWords[apart])
		box.Settings = append(box.Settings, "intent.repository")
	}
	// The harness records no landing of a branch a person merges, so it follows
	// none of those into the team's branch.
	if c.Execution.NamesTeamBranch() && way != config.PersonMergesBranch {
		box.Says = append(box.Says, "The team then merges it into its own branch.")
		box.Settings = append(box.Settings, "execution.upstream_branch")
	}
	return box
}

var landingWords = map[config.ChangeLanding]string{
	config.HarnessLands:            "The harness puts an approved change on the target branch.",
	config.MergeQueueLands:         "An approved change joins the merge queue, which lands it.",
	config.PersonMergesPullRequest: "The harness opens a pull request for an approved change, and a person merges it.",
	config.PersonMergesBranch:      "An approved change stays on its own branch, for a person to merge. No pull request is opened.",
}

// intentLandingWords are for a change to the project's separate intent
// repository, where it lands another way than the rest.
var intentLandingWords = map[config.ChangeLanding]string{
	config.HarnessLands:       "A change to the separate repository for the product's documents never joins the queue: the harness puts it on that repository's target branch.",
	config.PersonMergesBranch: "A change to the separate repository for the product's documents has no pull request: it stays on its own branch, for a person to merge.",
}

// handoffs is the list of handoffs as this configuration has it: each entry in
// use, from every box that may give it to every box that takes it.
func (r pictureReading) handoffs() []PictureHandoff {
	var drawn []PictureHandoff
	for _, entry := range handoffs.All() {
		settings := []string(nil)
		if entry.When != nil {
			settings = entry.When.Settings
		}
		// Whether it is in use cannot be told from a setting nobody could read.
		if r.unread.Setting(settings...) || !entry.InUse(r.config) {
			continue
		}
		if r.config.ChangeLands(false) != config.MergeQueueLands {
			settings = slices.DeleteFunc(slices.Clone(settings), func(key string) bool { return key == queueSetting })
		}
		for _, named := range namedBy(entry) {
			for _, from := range r.givers(entry, named) {
				for _, to := range r.takers(entry.Takes.To(named)) {
					id := fmt.Sprintf("%s:%s>%s", entry.ID, from, to)
					if from == to || r.ownDocument(entry, from, named) ||
						slices.ContainsFunc(drawn, func(h PictureHandoff) bool { return h.ID == id }) {
						continue
					}
					drawn = append(drawn, PictureHandoff{ID: id, Entry: entry.ID, From: from, To: to, Words: entry.Words, Paths: entry.Paths, Settings: settings})
				}
			}
		}
	}
	return drawn
}

// namedBy is the roles the work of an entry may itself name, where who gives or
// takes it turns on that: the roles an item may be carried by, or the roles that
// own documents. It is one empty role for any other entry.
func namedBy(entry handoffs.Entry) []domain.AgentRole {
	var roles []domain.AgentRole
	if entry.Takes.Kind == ownership.KindCarriedItem {
		for _, executor := range domain.WorkItemExecutors {
			roles = append(roles, executor.Role())
		}
		return roles
	}
	for _, kind := range artifact.Kinds() {
		if owner, owned := artifact.Owner(kind); owned && !slices.Contains(roles, owner) {
			roles = append(roles, owner)
		}
	}
	turnsOnOwner := entry.Gives.Party == handoffs.DocumentOwner
	for _, role := range roles {
		turnsOnOwner = turnsOnOwner || entry.Takes.To(role) != entry.Takes.To(roles[0])
	}
	if turnsOnOwner {
		return roles
	}
	return []domain.AgentRole{""}
}

// ownDocument is a change proposed to a document the giver's own role owns,
// which it makes itself rather than proposing.
func (r pictureReading) ownDocument(entry handoffs.Entry, from string, owner domain.AgentRole) bool {
	return entry.Takes.Kind == ownership.KindAmendment && owner != "" && r.roleOf(from) == owner
}

func (r pictureReading) roleOf(box string) domain.AgentRole {
	name, isAgent := strings.CutPrefix(box, "agent:")
	if !isAgent {
		return ""
	}
	return r.config.Agents[name].Role
}

func (r pictureReading) givers(entry handoffs.Entry, named domain.AgentRole) []string {
	if entry.Gives.Act == "" {
		return r.takers(entry.Gives.In(named).Party)
	}
	var givers []string
	for _, name := range r.agents {
		if r.mayGive(r.config.Agents[name], entry.Gives) {
			givers = append(givers, agentBox(name))
		}
	}
	return givers
}

// takers is the boxes a party is: one for the operator, the reader and a
// landing, and for a role the one agent that does its work, except that each
// program manager has work of its own.
func (r pictureReading) takers(party handoffs.Party) []string {
	switch party {
	case handoffs.Operator:
		return []string{operatorBox}
	case handoffs.Reader:
		return []string{readerBox}
	case handoffs.Landing:
		return []string{landingBox}
	}
	role := domain.AgentRole(party)
	if role == domain.RoleProgramManager {
		var each []string
		for _, name := range slices.Sorted(maps.Keys(r.config.ProgramManagerPasses())) {
			each = append(each, agentBox(name))
		}
		return each
	}
	if name := r.config.AgentNameForRole(role); name != "" {
		return []string{agentBox(name)}
	}
	return nil
}

func (r pictureReading) notes() []string {
	var notes []string
	if len(r.config.ProgramManagerPasses()) > 0 {
		notes = append(notes, "A program manager is shown with when it is set to run. The harness decides at the time whether a pass starts.")
	}
	if !r.unread.Setting("approvals.publishing") && r.config.OpensPullRequests(false) {
		notes = append(notes, "Where the repository has no remote of the configured name, a run opens no pull request.")
	}
	return append(notes,
		"What an agent puts to the operator comes back to it as an approval, a refusal or an answer. No arrow is drawn for that.",
		"Short sessions the harness runs for itself, such as the helper that answers a question about the repository, are not drawn. They take no work from a role and hand none on.")
}

func startUpper(words string) string {
	if words == "" {
		return words
	}
	return strings.ToUpper(words[:1]) + words[1:]
}

func saidTogether(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}
