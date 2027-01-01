package drawing_test

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// boxOf is the box of an agent by its configured name.
func (d drawn) boxOf(t *testing.T, name string) readmodel.PictureBox {
	t.Helper()
	at := slices.IndexFunc(d.picture.Boxes, func(b readmodel.PictureBox) bool { return b.Name == name })
	if at < 0 {
		t.Fatalf("no box for %q", name)
	}
	return d.picture.Boxes[at]
}

// The model set for some of an agent's work is shown as it is now, wherever it
// is set, under an identifier that stays when the model changes.
func TestABoxShowsEachOtherModelConfiguredNow(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ settings, box, when string }{
		"a slot":                 {"execution:\n  developer_slots:\n    - routing:\n        enabled: true\n        primary: {model: MODEL}\n        alternate: {model: opus}\n", "developer", "in developer slot 1"},
		"a slot's second choice": {"execution:\n  developer_slots:\n    - routing:\n        enabled: true\n        primary: {model: opus}\n        alternate: {model: MODEL}\n", "developer", "in developer slot 1, when the slot's first model has no capacity"},
		"a label":                {"execution:\n  developer_models:\n    - label: small\n      model: MODEL\n", "developer", "on work labeled small"},
		"a fallback":             {"agents:\n  architect:\n    failover: {enabled: true, model: MODEL}\n", "architect", "when its own model has no capacity"},
		"a developer's fallback": {"agents:\n  developer:\n    failover: {enabled: true, model: MODEL}\n", "developer", "in a conversation, when its own model has no capacity"},
		"its own passes":         {"agents:\n" + programManager("night-watch", "night-lane", "    triggers: {every: 90m, model: MODEL}\n"), "night-watch", "on its own passes"},
		"a recurring task":       {"recurring_tasks:\n  look: {role: architect, every: 45m, enabled: true, prompt: look, model: MODEL}\n", "architect", "on the recurring task look"},
	} {
		identifiers := map[string]bool{}
		for model, old := range map[string]string{"first-model": "second-model", "second-model": "first-model"} {
			d := draw(t, shipped+strings.ReplaceAll(test.settings, "MODEL", model))
			for _, line := range d.boxOf(t, test.box).Models {
				if line.Model == model {
					identifiers[line.ID] = true
					if line.When != test.when || line.Setting == "" {
						t.Errorf("%s: %s is used %q and set by %q, want %q", name, model, line.When, line.Setting, test.when)
					}
				}
			}
			for surface, says := range d.each() {
				said := squeeze(html.UnescapeString(tags.ReplaceAllString(says, " ")))
				if strings.Count(said, squeeze(model+", served by claude-code, "+test.when)) != 1 {
					t.Errorf("%s: the %s does not show %s once", name, surface, model)
				}
				if strings.Contains(said, old) {
					t.Errorf("%s: the %s still shows %s", name, surface, old)
				}
			}
		}
		if len(identifiers) != 1 {
			t.Errorf("%s: the line is named %v, want one identifier whatever the model", name, identifiers)
		}
	}
}

// A setting that is off, or that nothing would follow, gives no line, and one
// that reaches only some of the work says which.
func TestAModelIsListedOnlyForTheWorkItIsUsedFor(t *testing.T) {
	t.Parallel()
	const (
		paired = "    - routing: {enabled: true, primary: {model: pair-one}, alternate: {model: pair-two}}\n"
		three  = "agents:\n  developer: {instances: 3}\n"
		slots  = three + "execution:\n  max_concurrent_developers: 3\n  developer_slots:\n"
		queue  = "approvals: {integration: automatic}\nexecution:\n  merge_queue: true\n  reviewer_models: {shadow_merge_queue: lightest}\n"

		fallback   = "agents:\n  reviewer:\n    failover: {enabled: true, model: haiku}\n"
		fallsBack  = "when its own model has no capacity, except on reviews of changes no developer made"
		before     = " before they join the merge queue"
		queueAgain = "on a second review in the merge queue, which decides nothing"
	)
	first, second := "in developer slot 1", "in developer slot 1, when the slot's first model has no capacity"
	for name, test := range map[string]struct {
		settings, box string
		want          []string
	}{
		"nothing else":             {"", "developer", nil},
		"a fallback that is off":   {"agents:\n  architect:\n    failover: {enabled: false, model: sonnet}\n", "architect", nil},
		"a task that is off":       {"recurring_tasks:\n  look: {role: architect, every: 45m, enabled: false, prompt: look, model: sonnet}\n", "architect", nil},
		"a task with no model":     {"recurring_tasks:\n  look: {role: architect, every: 45m, enabled: true, prompt: look}\n", "architect", nil},
		"a label used twice":       {"execution:\n  developer_models: [{label: small, model: sonnet}, {label: big, model: opus}]\n", "developer", []string{"sonnet on work labeled small", "opus on work labeled big"}},
		"a slot's second, off":     {"execution:\n  developer_slots:\n    - routing: {enabled: false, primary: {model: pair-one}, alternate: {model: pair-two}}\n", "developer", []string{"pair-one " + first}},
		"a label beside one slot":  {slots + paired + "  developer_models: [{label: small, model: sonnet}]\n", "developer", []string{"pair-one " + first, "pair-two " + second, "sonnet on work labeled small, except in developer slot 1"}},
		"a label no slot can use":  {"execution:\n  max_concurrent_developers: 1\n  developer_slots:\n" + paired + "  developer_models: [{label: small, model: sonnet}]\n", "developer", []string{"pair-one " + first, "pair-two " + second}},
		"starting cheaper":         {"execution:\n  developer_cheaper_first: {enabled: true}\n", "developer", []string{"sonnet on the first attempt of every second run that may start on a cheaper model", "opus on the other runs that may start on a cheaper model, and after a cheaper first attempt fails its checks or its review"}},
		"small conflicts":          {"execution:\n  conflict_resolution_model: cheaper\n", "developer", []string{"sonnet on a first attempt at a small conflict", "opus on every second such attempt, while the two models are compared"}},
		"conflicts on the better":  {"execution:\n  conflict_resolution_model: stronger\n", "developer", []string{"opus on a first attempt at a small conflict"}},
		"smaller sessions":         {"agents:\n  developer: {subagents: {enabled: true}}\n", "developer", []string{"sonnet in the smaller sessions it hands coding to"}},
		"smaller sessions, a slot": {"agents:\n  developer: {instances: 3, subagents: {enabled: true}}\nexecution:\n  max_concurrent_developers: 3\n  developer_slots:\n    - subagents: {enabled: false}\n    - subagents: {model: haiku}\n", "developer", []string{"sonnet in the smaller sessions it hands coding to, except in developer slots 1 and 2", "haiku in the smaller sessions it hands coding to, in developer slot 2"}},
		"reviews of documents":     {"execution:\n  reviewer_models: {documents: cheaper}\n", "reviewer", []string{"sonnet on reviews of documents"}},
		"reviews with a fallback":  {fallback + "execution:\n  reviewer_models: {documents: cheaper}\n", "reviewer", []string{"haiku " + fallsBack, "sonnet on reviews of documents"}},
		"the same with a queue":    {fallback + strings.Replace(queue, "shadow_merge_queue: lightest", "documents: cheaper", 1), "reviewer", []string{"haiku " + fallsBack + before, "sonnet on reviews of documents" + before}},
		"a fallback, compared":     {fallback + "execution:\n  reviewer_models: {compare_documents: true}\n", "reviewer", []string{"haiku " + fallsBack, "sonnet on a second review of each document, which decides nothing"}},
		"a fallback elsewhere, second queue review": {strings.Replace(fallback, "model: haiku", "provider: codex, model: gpt-6.1-sol", 1) + strings.Replace(queue, "  merge_queue: true\n", "  merge_queue: true\n  model_kinds: {codex: {lightest: gpt-6-astra}}\n", 1), "reviewer",
			[]string{"gpt-6.1-sol " + fallsBack + before, "haiku " + queueAgain, "gpt-6-astra " + queueAgain + ", where the review that counts is made on its fallback"}},
		"a fallback that is the second's model": {fallback + queue, "reviewer", []string{"haiku " + fallsBack + before, "haiku " + queueAgain}},
		"a review to compare":                   {"execution:\n  reviewer_models: {compare_documents: true}\n", "reviewer", []string{"sonnet on a second review of each document, which decides nothing"}},
		"a second queue review":                 {queue, "reviewer", []string{"haiku on a second review in the merge queue, which decides nothing"}},
		"the same with no queue":                {strings.Replace(queue, "merge_queue: true", "merge_queue: false", 1), "reviewer", nil},
		"a kind, for its passes":                {"agents:\n" + programManager("night-watch", "night-lane", "    triggers: {every: 90m, model: lightest}\n"), "night-watch", []string{"haiku on its own passes"}},
		"a kind the project names":              {"execution:\n  model_kinds: {claude-code: {cheaper: named-here}}\n  reviewer_models: {documents: cheaper}\n", "reviewer", []string{"named-here on reviews of documents"}},
	} {
		lines := draw(t, shipped+test.settings).boxOf(t, test.box).Models
		var got []string
		for _, line := range lines[1:] {
			got = append(got, line.Model+" "+line.When)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: beside its own model it lists\n%q, want\n%q", name, got, test.want)
		}
		if want := map[bool]string{true: "for all its work", false: "for all work not named below"}[len(test.want) == 0]; lines[0].When != want {
			t.Errorf("%s: its own model is used %q, want %q", name, lines[0].When, want)
		}
	}
}

// A run on a provider that does not offer smaller sessions goes without them,
// so a line names only a provider that offers them, and the setting that is in
// the file.
func TestSmallerSessionsAreListedOnlyWhereTheProviderOffersThem(t *testing.T) {
	t.Parallel()
	const (
		when   = "in the smaller sessions it hands coding to"
		agents = "agents.developer.subagents"
		claude = "{provider: claude-code, model: pair-claude}"
		codex  = "{provider: codex, model: gpt-6-astra}"
		other  = "{provider: codex, model: gpt-6.1-sol}"
		on     = "agents:\n  developer: {instances: 2, subagents: {enabled: true}}\n"
		onCode = "agents:\n  developer: {instances: 2, backend: codex, model: gpt-6-astra, MORE}\n"
	)
	slotTwo := func(routing, more string) string {
		return "execution:\n  max_concurrent_developers: 2\n  developer_slots:\n    - {}\n    - routing: " + routing + "\n" + more
	}
	pair := func(primary, alternate string) string {
		return "{enabled: true, primary: " + primary + ", alternate: " + alternate + "}"
	}
	elsewhere := "sonnet on claude-code " + when + ", except in developer slot 2, set by " + agents
	second := "sonnet on claude-code " + when + ", in developer slot 2, when the slot's first model has no capacity, set by "
	for name, test := range map[string]struct {
		settings string
		want     []string
	}{
		"both on codex":               {on + slotTwo(pair(codex, other), ""), []string{elsewhere}},
		"codex, then claude-code":     {on + slotTwo(pair(codex, claude), ""), []string{elsewhere, second + agents}},
		"claude-code, then codex":     {on + slotTwo(pair(claude, codex), ""), []string{"sonnet on claude-code " + when + ", set by " + agents}},
		"the second switched off":     {on + slotTwo("{enabled: false, primary: "+codex+", alternate: "+claude+"}", ""), []string{elsewhere}},
		"the slot's own setting":      {on + slotTwo(pair(codex, claude), "      subagents: {model: haiku}\n"), []string{elsewhere, strings.Replace(second, "sonnet", "haiku", 1) + "execution.developer_slots slot 2.subagents"}},
		"a slot beside codex":         {strings.Replace(onCode, "MORE", "subagents: {enabled: false}", 1) + slotTwo(pair(claude, codex), "      subagents: {enabled: true}\n"), []string{"sonnet on claude-code " + when + ", in developer slot 2, set by execution.developer_slots slot 2.subagents"}},
		"a fallback for conversation": {strings.Replace(onCode, "MORE", "subagents: {enabled: true}, failover: {enabled: true, provider: claude-code, model: opus}", 1) + "execution: {max_concurrent_developers: 2}\n", nil},
	} {
		var got []string
		for _, line := range draw(t, shipped+test.settings).boxOf(t, "developer").Models {
			if strings.Contains(line.When, when) {
				got = append(got, line.Model+" on "+string(line.Provider)+" "+line.When+", set by "+line.Setting)
			}
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: it lists\n%q, want\n%q", name, got, test.want)
		}
	}
}

// aboutModelsOrWhen is the words in the last two names of a key that say it
// names a model, or decides when an agent runs.
var aboutModelsOrWhen = regexp.MustCompile(`(^|[._])(models?|backend|provider|reader|failover|subagents|cheaper|stronger|lightest|every|interval|enabled|disabled|triggers|when|after|poll|idle|prefer|dedicated|concurrent|weekly|role|hold|cooldown|pause)([._]|$)`)

// shownBy is a configuration for each such setting the picture shows, and the
// words it gives, which the shipped configuration's picture does not have.
var shownBy = []struct {
	settings string
	words    map[string]string
}{
	{"agents:\n  architect: {backend: codex, model: gpt-6-astra, model_version: gpt-6.1-sol, effort: high, failover: {enabled: true, provider: claude-code, model: other-model}}\n", map[string]string{
		"agents.*.backend":           "served by codex",
		"agents.*.model":             "model: gpt-6-astra",
		"agents.*.model_version":     "version gpt-6.1-sol",
		"agents.*.failover.enabled":  "when its own model has no capacity",
		"agents.*.failover.model":    "model: other-model",
		"agents.*.failover.provider": "other-model, served by claude-code",
	}},
	{"agents:\n" + programManager("night-watch", "night-lane", "    triggers: {every: 90m, on: [landings], model: own-model}\n"), map[string]string{
		"agents.*.triggers.every": "set to run every 1 hour 30 minutes",
		"agents.*.triggers.on":    "on landings",
		"agents.*.triggers.model": "own-model, served by claude-code, on its own passes",
	}},
	{"recurring_tasks:\n  look: {role: architect, every: 50m, enabled: true, prompt: look, model: look-model}\n", map[string]string{
		"recurring_tasks.*.enabled": "the recurring task look wakes it",
		"recurring_tasks.*.every":   "wakes it every 50 minutes",
		"recurring_tasks.*.role":    "the recurring task look wakes it",
		"recurring_tasks.*.model":   "look-model, served by claude-code, on the recurring task look",
	}},
	{`agents:
  developer: {instances: 2, subagents: {enabled: true, model: hand-model}}
execution:
  max_concurrent_developers: 2
  model_kinds: {claude-code: {cheaper: cheap-model, stronger: strong-model}}
  developer_models: [{label: small, model: small-model}]
  developer_cheaper_first: {enabled: true}
  conflict_resolution_model: cheaper
  developer_slots:
    - routing:
        enabled: true
        primary: {provider: claude-code, model: one-model, model_version: one-model-1}
        alternate: {provider: codex, model: gpt-6-astra, model_version: gpt-6.1-sol}
      subagents: {enabled: true, model: slot-model}
`, map[string]string{
		"agents.*.subagents.enabled":                                   "in the smaller sessions it hands coding to",
		"agents.*.subagents.model":                                     "model: hand-model",
		"execution.model_kinds.*.cheaper":                              "model: cheap-model",
		"execution.model_kinds.*.stronger":                             "model: strong-model",
		"execution.developer_models.[].label":                          "on work labeled small",
		"execution.developer_models.[].model":                          "model: small-model",
		"execution.developer_cheaper_first.enabled":                    "every second run that may start on a cheaper model",
		"execution.conflict_resolution_model":                          "on a first attempt at a small conflict",
		"execution.developer_slots.[].routing.enabled":                 "when the slot's first model has no capacity",
		"execution.developer_slots.[].routing.primary.model":           "model: one-model",
		"execution.developer_slots.[].routing.primary.model_version":   "version one-model-1",
		"execution.developer_slots.[].routing.primary.provider":        "one-model-1, served by claude-code, in developer slot 1",
		"execution.developer_slots.[].routing.alternate.model":         "model: gpt-6-astra",
		"execution.developer_slots.[].routing.alternate.model_version": "version gpt-6.1-sol",
		"execution.developer_slots.[].routing.alternate.provider":      "served by codex, in developer slot 1",
		"execution.developer_slots.[].subagents.enabled":               "hands coding to, in developer slot 1",
		"execution.developer_slots.[].subagents.model":                 "model: slot-model",
	}},
	{"approvals: {integration: automatic}\nexecution:\n  merge_queue: true\n  model_kinds: {claude-code: {lightest: light-model}}\n  reviewer_models: {documents: cheaper, shadow_merge_queue: lightest}\n" + intake, map[string]string{
		"execution.model_kinds.*.lightest":             "model: light-model",
		"execution.reviewer_models.documents":          "on reviews of documents",
		"execution.reviewer_models.shadow_merge_queue": "on a second review in the merge queue",
		"intake.queries.*.reader":                      "haiku, served by claude-code, on messages from outside",
	}},
	{"execution:\n  reviewer_models: {compare_documents: true}\n", map[string]string{
		"execution.reviewer_models.compare_documents": "on a second review of each document",
	}},
}

// notShown is each such setting the picture leaves out, and why.
var notShown = map[string]string{
	"execution.server_overload_pause":               "how long a run waits for a busy provider, not when it starts",
	"execution.blocked_runs_before_intake_hold":     "when new work stops being started after runs have stopped; the arrow that follows is drawn",
	"execution.brake_cooldown":                      "how long new work is held after runs have stopped, not when an agent is set to run",
	"execution.disk_hold_free_gib":                  "how little disk space holds new work back, not when an agent is set to run",
	"execution.usage_limit_in_process_pause":        "how long a run waits for a provider with no capacity, not when it starts",
	"execution.usage_limit_max_pause":               "how long a run waits for a provider with no capacity, not when it starts",
	"execution.usage_limit_unknown_reset_pause":     "how long a run waits for a provider with no capacity, not when it starts",
	"services.maintenance.tracker_cleanup.max_hold": "how long tidying up may take; no agent runs for it",
	"agents.*.role":                                 "the box is the role's; it says neither a model nor a time",
	"agents.*.disabled":                             "an agent switched off is left out of the configuration, and has no box",
	"agents.*.failover.account":                     "an account is never shown",
	"agents.*.failover.effort":                      "how hard a model works, not which one it is",
	"agents.*.subagents.effort":                     "how hard a model works, not which one it is",
	"agents.*.time_limits.provider_call":            "how long a call may take, not when it starts",
	"agents.*.triggers.full_pass_every":             "whether a pass that is due may be skipped; a note says the harness decides at the time",
	"agents.*.triggers.skip_when_unchanged":         "whether a pass that is due may be skipped; a note says the harness decides at the time",
	"recurring_tasks.*.full_pass_every":             "whether a pass that is due may be skipped",
	"recurring_tasks.*.skip_when_unchanged":         "whether a pass that is due may be skipped",
	"accounts.*.provider":                           "an account is never shown",
	"accounts.*.weekly_budget_usd":                  "an account is never shown",
	"codex.model_provider.base_url":                 "the address a provider is reached at, not a model",
	"codex.model_provider.name":                     "the name of the service behind a provider, not a model",
	"codex.model_provider.requires_openai_auth":     "how a provider is signed in to, not a model",
	"codex.model_provider.wire_api":                 "how a provider is spoken to, not a model",
	"conversation.refresh_after_landings":           "when a conversation is given a fresh account of the repository, not when it runs",
	"documents.upkeep_weekly_budget":                "how much a week may be spent on keeping documents true, not who does it or on what",
	"execution.batch_pull_request.enabled":          "how changes are published together; no agent runs for it",
	"execution.brake_probe_overdue_after":           "when a late trial run is reported",
	"execution.build_move_interval":                 "accepted and does nothing",
	"execution.ci_checks.enabled":                   "whether the checks of the repository's host are waited for; no agent runs them",
	"execution.developer_cheaper_first.labels":      "which work may start on the cheaper model; the line says that some may",
	"execution.developer_cheaper_first.priorities":  "which work may start on the cheaper model; the line says that some may",
	"execution.developer_cheaper_first.trial_runs":  "when the comparison of the two models is due; runs take turns before and after it",
	"execution.developer_slots.[].dedicated":        "which work a slot takes, not its model",
	"execution.developer_slots.[].prefer":           "which work a slot takes first, not its model",
	"execution.factory_stall_after":                 "when a factory that has stopped is reported",
	"execution.forge_check_interval":                "how often the repository's host is asked for news; no agent runs for it",
	"execution.goal_review_idle_after":              "when the goals are reviewed because developers had nothing to start; a review is a further pass by roles whose boxes are drawn, on their own models",
	"execution.main_check_interval":                 "how often the harness runs the project's checks; no agent runs for it",
	"execution.max_concurrent_developers":           "how many developer runs there may be at once, not when one starts",
	"execution.merge_queue_step_overdue_after":      "when a late step is reported",
	"execution.reviewer_models.code":                "accepts only the reviewer's own model, which the box shows",
	"execution.scheduling_wait_problem_after":       "when a long wait is reported",
	"execution.work_poll":                           "how often the harness looks for work to start; a run starts when there is some",
	"intake.queries.*.every":                        "how often the harness collects messages; the reader runs on the ones that come",
	"path_checks.[].needs_provider_clis":            "what a check needs on the machine",
	"review_threads.check_every":                    "how often the harness looks for threads to answer; no time of an agent's own",
	"services.dashboard.enabled":                    "whether the dashboard runs",
	"services.maintenance.enabled":                  "whether the harness tidies up; no agent runs for it",
	"services.maintenance.every":                    "how often the harness tidies up; no agent runs for it",
	"services.maintenance.tracker_cleanup.every":    "how often the harness tidies up; no agent runs for it",
	"services.scheduler.enabled":                    "whether the scheduler is started by itself; the picture is of the configuration, whatever is running",
	"services.slack.enabled":                        "whether the connection to Slack runs",
	"slack.enabled":                                 "whether Slack is used",
	"team.enabled":                                  "whether several people's factories share the work",
}

func TestEverySettingThatNamesAModelOrSaysWhenAnAgentRunsIsAccountedFor(t *testing.T) {
	t.Parallel()
	usual := squeeze(draw(t, shipped).text)
	shown := map[string]bool{}
	for _, example := range shownBy {
		d := draw(t, shipped+example.settings)
		for key, words := range example.words {
			shown[key] = true
			if !strings.Contains(squeeze(d.text), squeeze(words)) || strings.Contains(usual, squeeze(words)) {
				t.Errorf("%s: %q should be in the picture where it is set and nowhere else:\n%s", key, words, d.text)
			}
		}
	}
	accepted := map[string]bool{}
	for _, key := range config.SchemaKeys() {
		accepted[strings.TrimSuffix(key, "."+config.SchemaItem)] = true
	}
	for key := range accepted {
		section := false
		for other := range accepted {
			section = section || strings.HasPrefix(other, key+".")
		}
		names := slices.DeleteFunc(strings.Split(key, "."), func(name string) bool { return name == config.SchemaItem || name == config.SchemaAnyKey })
		last := strings.Join(names[max(0, len(names)-2):], ".")
		if section || !aboutModelsOrWhen.MatchString(last) {
			continue
		}
		if !shown[key] && notShown[key] == "" {
			t.Errorf("%s names a model or decides when an agent runs: show it in the picture, or say in notShown why not", key)
		}
	}
	for key := range notShown {
		if shown[key] || !accepted[key] {
			t.Errorf("%s is listed as not shown, and it is shown or is no setting", key)
		}
	}
	for key := range shown {
		if !accepted[key] {
			t.Errorf("%s is listed as shown and is no setting", key)
		}
	}
}
