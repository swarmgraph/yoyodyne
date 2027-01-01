package readmodel

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Every model an agent may be served by, and when. Which model each setting
// comes to is asked of the configuration's own functions, the same ones a run or
// a conversation asks. A setting that is off, or that nothing would ever follow,
// gives no line.
//
// The resolved endpoints also carry an account, and what they say of where a
// value came from may name one. Only the model, its version and its provider are
// taken from them.

// agentModels is the lines of one agent, its own model first, and the other
// settings they came from beside each line's own.
func (r pictureReading) agentModels(name string) (models []PictureModel, settings []string, unread string) {
	c, agent := r.config, r.config.Agents[name]
	key := "agents." + name
	own := PictureModel{ID: key + ".model", Model: agent.Model, Version: agent.ModelVersion, Provider: agent.Backend, Setting: key + ".model"}
	lines := &modelLines{}

	works := name == c.AgentNameForRole(agent.Role)
	if alternate := agent.Failover.Alternate(); alternate != "" {
		when := "when its own model has no capacity"
		// A developer run falls back only on a developer slot's second choice.
		if agent.Role == domain.RoleDeveloper {
			when = "in a conversation, when its own model has no capacity"
		}
		// A run whose change the harness wrote, such as a document's, waits for
		// the reviewer's model instead.
		if works && agent.Role == domain.RoleReviewer {
			when += ", except on reviews of changes no developer made" + r.beforeQueue()
		}
		lines.add(key+".failover.model", alternate, "", agent.Failover.AlternateProvider(agent.Backend), key+".failover", when)
	}
	if model := c.ProgramManagerPasses()[name].Triggers.ModelSelector(); model != "" {
		lines.add(key+".triggers.model", model, "", agent.Backend, key+".triggers.model", "on its own passes")
		lines.kindNamed(agent.Triggers.ModelSelector(), model)
	}
	if works {
		for _, task := range c.RecurringTaskNames() {
			if set := c.RecurringTasks[task]; set.Enabled && set.Role == agent.Role && set.ModelSelector() != "" {
				setting := "recurring_tasks." + task + ".model"
				lines.add(setting, set.ModelSelector(), "", agent.Backend, setting, "on the recurring task "+task)
			}
		}
		switch agent.Role {
		case domain.RoleDeveloper:
			unread = r.developerModels(name, agent, lines)
		case domain.RoleReviewer:
			r.reviewerModels(agent, lines)
		}
	}

	own.When = "for all its work"
	if len(lines.models) > 0 {
		own.When = "for all work not named below"
	}
	if lines.kinds {
		settings = append(settings, "execution.model_kinds")
	}
	return append([]PictureModel{own}, lines.models...), settings, unread
}

type modelLines struct {
	models []PictureModel
	// kinds is whether any line's setting names a kind of model rather than a
	// model, which execution.model_kinds then decides.
	kinds bool
}

func (l *modelLines) add(id, model, version string, provider domain.Backend, setting, when string) {
	l.models = append(l.models, PictureModel{ID: id, Model: strings.TrimSpace(model), Version: version, Provider: provider, Setting: setting, When: when})
}

// kindNamed notes a selector that came to another model than it says.
func (l *modelLines) kindNamed(selector, model string) { l.kinds = l.kinds || selector != model }

// developerModels adds what a developer's runs are served by. A slot with its
// own pair of models uses that pair whatever the work is, so the settings that
// choose by the work reach only the slots without one.
func (r pictureReading) developerModels(name string, agent config.AgentConfig, lines *modelLines) (unread string) {
	c, execution := r.config, r.config.Execution
	capacity := execution.MaxConcurrentDevelopers
	var paired []int
	served := map[int][]domain.Backend{}
	for slot := 1; slot <= min(capacity, len(execution.DeveloperSlots)); slot++ {
		if execution.DeveloperSlots[slot-1].Routing == nil {
			continue
		}
		paired = append(paired, slot)
		served[slot] = nil
		pair, err := (config.Resolved{Config: c}).ResolveDeveloperEndpoints(slot, name, nil)
		if err != nil {
			unread = "The models of a developer slot " + unreadWords
			continue
		}
		served[slot] = []domain.Backend{pair.Primary.Endpoint.Provider}
		// An entry of a list is written as the configuration's own refusals write it.
		setting := fmt.Sprintf("execution.developer_slots slot %d.routing", slot)
		lines.add(setting+".primary", pair.Primary.Model, pair.Primary.ModelVersion, pair.Primary.Endpoint.Provider, setting,
			fmt.Sprintf("in developer slot %d", slot))
		if pair.Enabled && pair.Alternate != nil {
			served[slot] = append(served[slot], pair.Alternate.Endpoint.Provider)
			lines.add(setting+".alternate", pair.Alternate.Model, pair.Alternate.ModelVersion, pair.Alternate.Endpoint.Provider, setting,
				fmt.Sprintf("in developer slot %d, when the slot's first model has no capacity", slot))
		}
	}
	if len(paired) < capacity {
		outside := exceptSlots(paired)
		for i, rule := range execution.DeveloperModels {
			// The first rule for a label is the one a run follows.
			if slices.IndexFunc(execution.DeveloperModels, func(r config.DeveloperModelRule) bool { return r.Label == rule.Label }) < i {
				continue
			}
			version := ""
			if rule.Model == agent.Model {
				version = agent.ModelVersion
			}
			lines.add("execution.developer_models."+rule.Label, rule.Model, version, agent.Backend, "execution.developer_models", "on work labeled "+rule.Label+outside)
		}
		r.cheaperModels(agent, lines, outside)
	}
	r.smallerSessions(name, agent, lines, served)
	return unread
}

// cheaperModels adds the two settings that try the provider's cheaper model
// beside its stronger one. Neither does anything where the provider names no
// cheaper model, and where it names no stronger one the agent's own stands in.
func (r pictureReading) cheaperModels(agent config.AgentConfig, lines *modelLines, outside string) {
	execution := r.config.Execution
	cheaper, hasCheaper := execution.ModelOfKind(agent.Backend, config.ModelKindCheaper)
	stronger, hasStronger := execution.ModelOfKind(agent.Backend, config.ModelKindStronger)
	if !hasStronger {
		stronger = agent.Model
	}
	both := func(setting, onCheaper, onStronger string) {
		lines.add(setting+".cheaper", cheaper, "", agent.Backend, setting, onCheaper+outside)
		lines.add(setting+".stronger", stronger, "", agent.Backend, setting, onStronger+outside)
		lines.kinds = true
	}
	if execution.DeveloperCheaperFirst.Enabled && hasCheaper {
		both("execution.developer_cheaper_first", "on the first attempt of every second run that may start on a cheaper model",
			"on the other runs that may start on a cheaper model, and after a cheaper first attempt fails its checks or its review")
	}
	const conflicts = "execution.conflict_resolution_model"
	switch kind, _ := execution.ConflictModelKind(); {
	case kind == config.ModelKindCheaper && hasCheaper:
		both(conflicts, "on a first attempt at a small conflict", "on every second such attempt, while the two models are compared")
	case kind == config.ModelKindStronger:
		lines.add(conflicts+".stronger", stronger, "", agent.Backend, conflicts, "on a first attempt at a small conflict"+outside)
		lines.kinds = true
	}
}

// smallerSessions adds the model a developer hands coding to, and the lines of
// each slot where that comes to something else. served is the providers of each
// slot with its own pair, first choice first. A provider that does not offer
// such sessions serves its runs without them, so it has no line. Outside those
// slots a run is served by the developer's own provider alone: its failover is
// for conversations, which have no such sessions.
func (r pictureReading) smallerSessions(name string, agent config.AgentConfig, lines *modelLines, served map[int][]domain.Backend) {
	if agent.Posture() == backend.PostureReadOnly {
		return
	}
	type session struct {
		model    string
		provider domain.Backend
		// second is whether only the slot's second model is served there.
		second bool
	}
	in := func(slot int) (sessions []session) {
		setting := r.config.DeveloperSubagents(name, slot)
		if !setting.Enabled {
			return nil
		}
		providers, paired := served[slot]
		if !paired {
			providers = []domain.Backend{agent.Backend}
		}
		for i, provider := range providers {
			if slices.Index(providers, provider) == i && r.config.ProviderOffersSubagents(provider) {
				sessions = append(sessions, session{setting.Model, provider, i > 0})
			}
		}
		return sessions
	}
	// Slot 0 is a run in no slot, which the agent's own setting covers.
	usual := in(0)
	var apart []int
	for slot := 1; slot <= min(r.config.Execution.MaxConcurrentDevelopers, len(r.config.Execution.DeveloperSlots)); slot++ {
		if !slices.Equal(in(slot), usual) {
			apart = append(apart, slot)
		}
	}
	const when = "in the smaller sessions it hands coding to"
	agents := "agents." + name + ".subagents"
	if len(apart) < r.config.Execution.MaxConcurrentDevelopers {
		for _, its := range usual {
			lines.add(agents+".model", its.model, "", its.provider, agents, when+exceptSlots(apart))
		}
	}
	for _, slot := range apart {
		own := fmt.Sprintf("execution.developer_slots slot %d.subagents", slot)
		setting := own
		if stated := r.config.Execution.DeveloperSlots[slot-1].Subagents; stated == nil || *stated == (domain.SlotSubagents{}) {
			setting = agents
		}
		for _, its := range in(slot) {
			id, where := own+".model", fmt.Sprintf("%s, in developer slot %d", when, slot)
			if its.second {
				id, where = own+".alternate.model", where+", when the slot's first model has no capacity"
			}
			lines.add(id, its.model, "", its.provider, setting, where)
		}
	}
}

func exceptSlots(slots []int) string {
	if len(slots) == 0 {
		return ""
	}
	numbers := make([]string, len(slots))
	for i, slot := range slots {
		numbers[i] = fmt.Sprint(slot)
	}
	if len(slots) == 1 {
		return ", except in developer slot " + numbers[0]
	}
	return ", except in developer slots " + saidTogether(numbers)
}

// beforeQueue ends the words for a review a run makes where the merge queue then
// makes its own review on other terms.
func (r pictureReading) beforeQueue() string {
	if r.config.ChangeLands(false) == config.MergeQueueLands {
		return " before they join the merge queue"
	}
	return ""
}

// reviewerModels adds the reviews made on another model than the reviewer's own.
func (r pictureReading) reviewerModels(agent config.AgentConfig, lines *modelLines) {
	const settings = "execution.reviewer_models."
	alternate := agent.Failover.Alternate()
	for _, review := range []struct {
		document   bool
		name, when string
	}{{true, "documents", "on reviews of documents"}, {false, "code", "on reviews of code"}} {
		choice := r.config.ReviewerModelFor(agent, review.document)
		if choice.Kind == config.ModelKindStronger {
			continue
		}
		// A reviewer with a fallback reviews on its own model or the fallback,
		// whatever the kind of change, everywhere but in the run that publishes
		// a document: that run records no such pair.
		if alternate != "" {
			if !review.document {
				continue
			}
			review.when += r.beforeQueue()
		}
		lines.add(settings+review.name, choice.Model, "", agent.Backend, settings+review.name, review.when)
		lines.kinds = true
	}
	if model, on := r.config.DocumentComparisonModel(agent); on {
		lines.add(settings+"compare_documents", model, "", agent.Backend, settings+"compare_documents", "on a second review of each document, which decides nothing")
		lines.kinds = true
	}
	if r.config.ChangeLands(false) != config.MergeQueueLands {
		return
	}
	const shadow, when = settings + "shadow_merge_queue", "on a second review in the merge queue, which decides nothing"
	model, on := r.config.MergeQueueShadowModel(agent.Backend, agent.Model)
	if on {
		lines.add(shadow, model, "", agent.Backend, shadow, when)
		lines.kinds = true
	}
	if alternate == "" {
		return
	}
	// The second review is made on the provider of the review that counts, which
	// may be the fallback's.
	provider := agent.Failover.AlternateProvider(agent.Backend)
	if second, also := r.config.MergeQueueShadowModel(provider, alternate); also && (!on || second != model || provider != agent.Backend) {
		lines.add(shadow+".failover", second, "", provider, shadow, when+", where the review that counts is made on its fallback")
		lines.kinds = true
	}
}
