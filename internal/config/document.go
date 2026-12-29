package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/research"
)

// configDocument is the on-disk shape of a configuration layer. Every field is
// a pointer so a layer can distinguish "not supplied, inherit it" from
// "supplied, replace it". Unknown keys are rejected by the decoder rather than
// silently ignored, so a typo in an override fails closed instead of leaving
// the inherited value quietly in place.
type configDocument struct {
	Version   *int               `yaml:"version"`
	Extends   *string            `yaml:"extends"`
	Product   *productDocument   `yaml:"product"`
	Execution *executionDocument `yaml:"execution"`
	Triage    *triageDocument    `yaml:"triage"`
	Exchange  *exchangeDocument  `yaml:"exchange"`
	// Conversation is absent from every file written before the picture's age
	// was measured, which leaves those projects at the harness default: the
	// measurement is not something a layer opts into, only something it times.
	Conversation *conversationDocument `yaml:"conversation"`
	Research     *researchDocument     `yaml:"research"`
	OutsideFiles *outsideFilesDocument `yaml:"outside_files"`
	ReviewLimits *reviewLimitsDocument `yaml:"review_limits"`
	// WorkItems is absent from every file written before the size range
	// existed, which leaves those projects at the defaults. Each point
	// overrides an inherited one on its own.
	WorkItems *workItemsDocument `yaml:"work_items"`
	// MCP replaces an inherited section entirely rather than merging into it, for
	// the reason the accounts mapping does: which programs the harness runs and
	// which addresses it reaches on a role's behalf is one statement, and a server
	// assembled half from one layer and half from another is one nobody declared.
	// It decodes straight into the effective type for the same reason.
	MCP *MCP `yaml:"mcp"`
	// Intake replaces an inherited section entirely, for the reason mcp does.
	Intake *intakeDocument `yaml:"intake"`
	// Documents is merged key by key, as product is.
	Documents *documentsDocument `yaml:"documents"`
	// Release replaces an inherited section entirely (release.go).
	Release *releaseDocument `yaml:"release"`
	// ReviewThreads replaces an inherited section entirely, for the same reason:
	// a thread assembled half from one layer and half from another is one nobody
	// declared.
	ReviewThreads *ReviewThreads     `yaml:"review_threads"`
	Intent        *intentDocument    `yaml:"intent"`
	Team          *teamDocument      `yaml:"team"`
	Approvals     *approvalsDocument `yaml:"approvals"`
	Checks        *[]string          `yaml:"checks"`
	// LandingChecks replaces an inherited list entirely rather than merging into
	// it, for the reason Checks does: what runs after a landing is one
	// statement, and a list half from a bundle and half from a project is not the
	// list either layer wrote.
	LandingChecks *[]string `yaml:"landing_checks"`
	// DocumentChecks replaces an inherited list entirely, for the same reason.
	DocumentChecks *[]string `yaml:"document_checks"`
	// MainChecks replaces an inherited list entirely, for the same reason.
	MainChecks *[]string `yaml:"main_checks"`
	// MainForgeChecks replaces an inherited list entirely, for the same reason.
	MainForgeChecks *[]string `yaml:"main_forge_checks"`
	// MergeQueueChecks replaces an inherited list entirely, for the same reason.
	MergeQueueChecks *[]string `yaml:"merge_queue_checks"`
	// MergeQueueRaceCheck is one command, so it replaces an inherited one.
	MergeQueueRaceCheck *string `yaml:"merge_queue_race_check"`
	// PathChecks replaces an inherited list entirely, for the same reason.
	PathChecks *[]PathCheck `yaml:"path_checks"`
	// Install replaces an inherited list entirely, for the same reason.
	Install *[]InstallStep `yaml:"install"`
	// Environments replaces an inherited list entirely, for the same reason.
	Environments *[]Environment `yaml:"environments"`
	// FailingTests replaces an inherited list entirely, for the same reason.
	FailingTests *[]checks.TestReading    `yaml:"failing_tests"`
	Agents       map[string]agentDocument `yaml:"agents"`
	// Operators replaces an inherited mapping entirely rather than merging into
	// it, for the reason the check list does and the allow-list it absorbed did:
	// who may act is a decision, and a mapping silently assembled from two layers
	// is not the mapping either layer wrote. It decodes straight into the
	// effective type because there is no per-field override to distinguish.
	Operators *map[string]Operator `yaml:"operators"`
	// Accounts replaces an inherited mapping entirely rather than merging into
	// it, for the reason the operators mapping does: what accounts exist is one
	// statement, and a mapping half from a bundle and half from a project is not
	// the set of accounts either layer named. It decodes straight into the
	// effective type because there is no per-field override to distinguish.
	Accounts *map[string]Account `yaml:"accounts"`
	// Providers replaces an inherited mapping entirely rather than merging into
	// it, for the reason the accounts mapping does: which providers a project may
	// name is one statement, and a provider assembled half from a bundle and half
	// from a project is a dialect nobody wrote. It decodes straight into the
	// effective type because there is no per-field override to distinguish.
	Providers *map[string]backend.ProviderPlugin `yaml:"providers"`
	// Codex replaces an inherited section entirely, for the reason the providers
	// mapping does: what a role is given beside its prompt is one statement.
	Codex      *backend.CodexSettings `yaml:"codex"`
	ClaudeCode *backend.NamedContext  `yaml:"claude_code"`
	Slack      *slackDocument         `yaml:"slack"`
	// Services is the parts of the product and whether each runs. Each entry
	// overrides field by field, the way execution does: a layer that switches
	// the dashboard on has said nothing about its port, and should not have to
	// restate the port to keep it. The set of services is the struct's rather
	// than a mapping, so a name that is not one of them is refused by the
	// decoder like any other unknown key — and named as a service that does not
	// exist, by unknownServices, rather than as a Go field.
	Services *servicesDocument `yaml:"services"`
	// RecurringTasks replaces an inherited mapping entirely rather than merging
	// into it, for the reason the accounts mapping does: what the harness does on
	// a cadence is one statement, and a schedule half from a bundle and half from
	// a project is one nobody wrote. It decodes straight into the effective type
	// because there is no per-field override to distinguish — and because every
	// field of a task is required reading together: a cadence inherited under a
	// prompt somebody replaced is the one shape this must not be able to make.
	RecurringTasks *map[string]RecurringTask `yaml:"recurring_tasks"`
}

type productDocument struct {
	ID             *domain.ProductID    `yaml:"id"`
	RepositoryID   *domain.RepositoryID `yaml:"repository_id"`
	Repository     *string              `yaml:"repository"`
	Specifications *string              `yaml:"specifications"`
	Invariants     *string              `yaml:"invariants"`
	Designs        *string              `yaml:"designs"`
	Decisions      *string              `yaml:"decisions"`
	// ShippedDocumentation is replaced as a whole list rather than concatenated,
	// for the reason checks is: a silently merged list is not the description
	// either layer wrote down.
	ShippedDocumentation *[]string `yaml:"shipped_documentation"`
	// CodeFolders is replaced as a whole list, as ShippedDocumentation is.
	CodeFolders *[]string `yaml:"code_folders"`
}

type executionDocument struct {
	MaxConcurrentDevelopers                *int      `yaml:"max_concurrent_developers"`
	DocumentLandings                       *int      `yaml:"document_landings"`
	RepairAttemptsBeforeReplan             *int      `yaml:"repair_attempts_before_replan"`
	IntegrationRetriesBeforeReconciliation *int      `yaml:"integration_retries_before_reconciliation"`
	TransientRelaunchesBeforeBlocking      *int      `yaml:"transient_relaunches_before_blocking"`
	WorktreeRoot                           *string   `yaml:"worktree_root"`
	Remote                                 *string   `yaml:"remote"`
	PushRemote                             *string   `yaml:"push_remote"`
	UpstreamBranch                         *string   `yaml:"upstream_branch"`
	UsageLimitMaxPause                     *Duration `yaml:"usage_limit_max_pause"`
	UsageLimitInProcessPause               *Duration `yaml:"usage_limit_in_process_pause"`
	UsageLimitUnknownResetPause            *Duration `yaml:"usage_limit_unknown_reset_pause"`
	ServerOverloadPause                    *Duration `yaml:"server_overload_pause"`
	CheckTimeout                           *Duration `yaml:"check_timeout"`
	CheckStageTimeout                      *Duration `yaml:"check_stage_timeout"`
	LandingCheckTimeout                    *Duration `yaml:"landing_check_timeout"`
	WorkPoll                               *Duration `yaml:"work_poll"`
	ForgeCheckInterval                     *Duration `yaml:"forge_check_interval"`
	MainCheckInterval                      *Duration `yaml:"main_check_interval"`
	MainForgeWaitLimit                     *Duration `yaml:"main_forge_wait_limit"`
	GoalReviewIdleAfter                    *Duration `yaml:"goal_review_idle_after"`
	HarnessRecoveryPerHour                 *int      `yaml:"harness_recovery_per_hour"`
	DiskLowFreeGiB                         *int      `yaml:"disk_low_free_gib"`
	DiskHoldFreeGiB                        *int      `yaml:"disk_hold_free_gib"`
	RedeployDrainLimit                     *Duration `yaml:"redeploy_drain_limit"`
	// BuildMoveInterval is the least time between two moves onto a new build
	// that the harness once kept. It is still accepted so a file naming it
	// loads, and nothing reads it: every part now moves onto a new build
	// together (Resolved.NoLongerRead).
	BuildMoveInterval                     *Duration `yaml:"build_move_interval"`
	BuildCacheLimitGiB                    *int      `yaml:"build_cache_limit_gib"`
	TempLeftoverAgeHours                  *int      `yaml:"temp_leftover_age_hours"`
	FactoryStallAfter                     *Duration `yaml:"factory_stall_after"`
	CouldNotRunBeforeStatus               *int      `yaml:"could_not_run_before_status"`
	UsageWindowDegradedPercent            *int      `yaml:"usage_window_degraded_percent"`
	MissingReportsBeforeFreshConversation *int      `yaml:"missing_reports_before_fresh_conversation"`
	BlockedRunsBeforeIntakeHold           *int      `yaml:"blocked_runs_before_intake_hold"`
	MaxWaitingPullRequests                *int      `yaml:"max_waiting_pull_requests"`
	SchedulingWaitProblemAfter            *Duration `yaml:"scheduling_wait_problem_after"`
	BrakeCooldown                         *Duration `yaml:"brake_cooldown"`
	BrakeEscalationCycles                 *int      `yaml:"brake_escalation_cycles"`
	BrakeProbeOverdueAfter                *Duration `yaml:"brake_probe_overdue_after"`
	// DeveloperSlots is what each developer slot prefers, one entry per slot in
	// slot order. A supplied list replaces an inherited one wholesale rather than
	// merging with it, the way the check list does: which slot prefers what is one
	// statement, and a list half from a bundle and half from a project is a
	// preference nobody wrote down. Absent leaves every slot preferring nothing,
	// which is what every file written before slots could prefer anything means.
	DeveloperSlots *[]domain.DeveloperSlot `yaml:"developer_slots"`
	// HeavyChecks is each heavy check with how many may run at once, and a
	// check named with no number is given DefaultHeavyCheckLimit. A supplied
	// map replaces an inherited one wholesale, the way the check list does:
	// which checks are heavy is one statement.
	HeavyChecks *map[string]*int `yaml:"heavy_checks"`
	// HeavyChecksTotal is how many heavy checks of every kind may run at once.
	// Absent is the sum of the counts, whatever layer supplied them.
	HeavyChecksTotal *int `yaml:"heavy_checks_total"`
	// RunProcessLimit is the most processes one run may hold. Absent is an
	// eighth of what the machine allows one user.
	RunProcessLimit *int `yaml:"run_process_limit"`
	// DeveloperModels is the label-to-model mapping a run's developer invocations
	// are resolved against. A supplied list replaces an inherited one wholesale
	// for the reason the slot list does: the order is what decides which of an
	// item's labels wins, and an order half from a bundle and half from a project
	// is one nobody wrote down. Absent leaves every run on the developer's
	// configured model, which is what every file written before this means.
	DeveloperModels *[]DeveloperModelRule `yaml:"developer_models"`
	// ModelKinds inherits provider by provider: a layer naming a provider
	// replaces what an earlier layer named for it, and leaves the others.
	ModelKinds map[domain.Backend]ModelKindNames `yaml:"model_kinds"`
	// DeveloperCheaperFirst inherits key by key; its two lists replace an
	// inherited list wholesale, as the check lists do.
	DeveloperCheaperFirst *cheaperFirstDocument `yaml:"developer_cheaper_first"`
	// HighRiskLabels replaces an inherited list wholesale. Whatever it says,
	// the four fixed labels still apply.
	HighRiskLabels *[]string `yaml:"high_risk_labels"`
	// ReviewerModels inherits key by key (reviewermodels.go).
	ReviewerModels *reviewerModelsDocument `yaml:"reviewer_models"`
	// ConflictResolutionModel replaces an inherited value (conflictmodel.go).
	ConflictResolutionModel *ModelKind `yaml:"conflict_resolution_model"`
	// RepositoryAsk inherits key by key.
	RepositoryAsk *repositoryAskDocument `yaml:"repository_ask"`
	// DeclarativeDelivery is absent from every file written before it existed and
	// from every file whose project is content with the default. A layer that does
	// not supply it leaves the harness default in force, which is the declarative
	// path; a layer that writes `false` is a project rolling back to the legacy
	// one.
	DeclarativeDelivery *bool `yaml:"declarative_delivery"`
	// MergeQueue is absent from every file written before the merge queue
	// existed, which leaves it off: a layer that does not supply it integrates
	// approved work the way runs always have.
	MergeQueue *bool `yaml:"merge_queue"`
	// MergeQueueStepOverdueAfter is absent from every file written before it
	// existed, which leaves the default of two hours.
	MergeQueueStepOverdueAfter *Duration `yaml:"merge_queue_step_overdue_after"`
	// MergeQueueCodeBatch is absent from every file written before it existed,
	// which leaves the default of four.
	MergeQueueCodeBatch *int `yaml:"merge_queue_code_batch"`
	// CIChecks is absent from every file written before checks on CI existed,
	// which leaves it off. Each key inherits on its own, except that the two
	// lists replace an inherited list wholesale, as the check lists do.
	CIChecks *ciChecksDocument `yaml:"ci_checks"`
	// BatchPullRequest is absent from every file written before the batch route
	// existed, which leaves it off.
	BatchPullRequest *batchPullRequestDocument `yaml:"batch_pull_request"`
}

type cheaperFirstDocument struct {
	Enabled    *bool     `yaml:"enabled"`
	Labels     *[]string `yaml:"labels"`
	Priorities *[]int    `yaml:"priorities"`
	TrialRuns  *int      `yaml:"trial_runs"`
}

type reviewerModelsDocument struct {
	Documents        *ModelKind `yaml:"documents"`
	Code             *ModelKind `yaml:"code"`
	CompareDocuments *bool      `yaml:"compare_documents"`
	ShadowMergeQueue *ModelKind `yaml:"shadow_merge_queue"`
}

type ciChecksDocument struct {
	Enabled   *bool     `yaml:"enabled"`
	Local     *[]string `yaml:"local"`
	Required  *[]string `yaml:"required"`
	WaitLimit *Duration `yaml:"wait_limit"`
}

type triageDocument struct {
	StuckMergeAge   *Duration `yaml:"stuck_merge_age"`
	ReviewRoundsCap *int      `yaml:"review_rounds_cap"`
	// RepairGrantAttempts is absent from most files. A layer that does not
	// supply it leaves the grant to follow execution.repair_attempts_before_replan,
	// which is a derivation rather than an inherited value: it tracks whatever
	// the effective repair budget turns out to be rather than whatever it was
	// when some layer underneath was written.
	RepairGrantAttempts *int `yaml:"repair_grant_attempts"`
}

type exchangeDocument struct {
	MaxRounds *int `yaml:"max_rounds"`
}

type conversationDocument struct {
	RefreshAfterLandings *int `yaml:"refresh_after_landings"`
}

// researchDocument is absent from every file written before research existed,
// which is what leaves the capability off for them: a layer supplying no sources
// permits none, and that is the state a project stays in until its operator
// names one.
type researchDocument struct {
	// Sources replaces an inherited list wholesale rather than adding to it, the
	// way the check list and the work-item exemptions do: what the harness may
	// reach outside this machine is one statement, and a list half from a bundle
	// and half from a project is a reach nobody decided.
	Sources           *[]research.Source `yaml:"sources"`
	MaxQueriesPerTurn *int               `yaml:"max_queries_per_turn"`
	Timeout           *Duration          `yaml:"timeout"`
}

// outsideFilesDocument is absent from every file written before pinned outside
// files existed, which leaves those projects fetching nothing.
type outsideFilesDocument struct {
	// Hosts replaces an inherited list wholesale, for the reason research
	// sources do.
	Hosts    *[]string `yaml:"hosts"`
	MaxBytes *int64    `yaml:"max_bytes"`
}

// reviewLimitsDocument is absent from every file written before a project
// could set the limits on the reviewer's copy of a change, which leaves those
// projects at the defaults. Each limit overrides an inherited one on its own.
type reviewLimitsDocument struct {
	DiffKiB *int `yaml:"diff_kib"`
	FileKiB *int `yaml:"file_kib"`
	Files   *int `yaml:"files"`
}

type workItemsDocument struct {
	Size *workItemSizeDocument `yaml:"size"`
}

type workItemSizeDocument struct {
	CombineBelow *int `yaml:"combine_below"`
	TargetLow    *int `yaml:"target_low"`
	TargetHigh   *int `yaml:"target_high"`
	SplitAbove   *int `yaml:"split_above"`
}

type approvalsDocument struct {
	Brief   *domain.ApprovalMode `yaml:"brief"`
	Goals   *domain.ApprovalMode `yaml:"goals"`
	Designs *domain.ApprovalMode `yaml:"designs"`
	// WorkItems is absent from files written before per-item approval became a
	// policy rather than the only behavior. A layer that does not supply it
	// leaves the harness default in place, which is the per-item gate such a
	// file was written for.
	WorkItems *domain.ApprovalMode `yaml:"work_items"`
	// WorkItemExemptions replaces an inherited list wholesale rather than adding
	// to it, the way the check list does and unlike the Slack avatars: the list is
	// one statement about how far a project's gate comes down, and half of one
	// operator's answer joined to half of another's is a policy nobody decided.
	WorkItemExemptions *[]domain.WorkItemClass `yaml:"work_item_exemptions"`
	Integration        *domain.ApprovalMode    `yaml:"integration"`
	Publishing         *domain.ApprovalMode    `yaml:"publishing"`
	// Releases is absent from every file written before the harness could cut
	// a release, and a layer that does not supply it leaves the harness default
	// of a person cutting it in place.
	Releases *domain.ApprovalMode `yaml:"releases"`
}

// slackDocument deliberately has no operators key. A file that still carries one
// is refused by the decoder, which names the key and the line it is on, because
// who may steer the harness now lives in the top-level operators mapping — and
// an allow-list left under `slack` would be an authority decision nothing reads.
type slackDocument struct {
	Enabled *bool              `yaml:"enabled"`
	Channel *string            `yaml:"channel"`
	Avatars *map[string]string `yaml:"avatars"`
}

type servicesDocument struct {
	Slack       *serviceDocument            `yaml:"slack"`
	Dashboard   *dashboardServiceDocument   `yaml:"dashboard"`
	Scheduler   *serviceDocument            `yaml:"scheduler"`
	Maintenance *maintenanceServiceDocument `yaml:"maintenance"`
}

type maintenanceServiceDocument struct {
	Enabled        *bool                   `yaml:"enabled"`
	Every          *Duration               `yaml:"every"`
	TrackerCleanup *trackerCleanupDocument `yaml:"tracker_cleanup"`
	TrackerLimits  *trackerLimitsDocument  `yaml:"tracker_limits"`
}

type trackerLimitsDocument struct {
	StoreMegabytes *int `yaml:"store_megabytes"`
	ListingSeconds *int `yaml:"listing_seconds"`
}

type trackerCleanupDocument struct {
	Every          *Duration `yaml:"every"`
	GrownMegabytes *int      `yaml:"grown_megabytes"`
	MaxHold        *Duration `yaml:"max_hold"`
}

type serviceDocument struct {
	Enabled *bool `yaml:"enabled"`
}

type dashboardServiceDocument struct {
	Enabled *bool   `yaml:"enabled"`
	Port    *int    `yaml:"port"`
	Bind    *string `yaml:"bind"`
	// AllowedHosts replaces an inherited list wholesale rather than adding to
	// it, the way the check list does: which hosts may reach the page is one
	// statement, and half of one layer's answer joined to half of another's is
	// a set nobody decided.
	AllowedHosts *[]string             `yaml:"allowed_hosts"`
	Token        *DashboardTokenSource `yaml:"token"`
	HideSummary  *bool                 `yaml:"hide_summary"`
	Editor       *string               `yaml:"editor"`
	Serves       *DashboardServe       `yaml:"serve"`
}

type agentDocument struct {
	Role    *domain.AgentRole `yaml:"role"`
	Backend *domain.Backend   `yaml:"backend"`
	Model   *string           `yaml:"model"`
	// ModelVersion is the exact version this agent's turns ask for. It overrides
	// on its own rather than with the model, because the two are separate answers:
	// a layer pinning a version over an inherited family alias is saying which
	// version of that same family to ask for, and a layer that had to restate the
	// alias to say it would be re-choosing the family by accident. Stating it
	// empty removes an inherited pin, which is how an alias is put back to
	// floating.
	ModelVersion *string `yaml:"model_version"`
	// Effort overrides on its own, like the model version: it is one value, and
	// stating it empty removes an inherited level so the provider resolves its
	// own again.
	Effort *string `yaml:"effort"`
	// Account is absent from most files. A layer that does not supply it leaves
	// the agent assigned to the project's single account, which is a derivation
	// rather than an inherited value: it follows whatever account the effective
	// mapping turns out to declare rather than whatever some layer underneath was
	// written against.
	Account   *string `yaml:"account"`
	Instances *int    `yaml:"instances"`
	// Persona replaces an inherited persona completely rather than merging into
	// it, because half of one persona and half of another is guidance nobody
	// wrote.
	Persona *personaDocument `yaml:"persona"`
	// Failover replaces an inherited failover block completely, for the reason
	// the persona does: the enablement and the alternate are one answer, and a
	// layer that switched failover on over an alternate some layer underneath
	// named would be serving this agent's turns from a model nobody chose for it.
	Failover *failoverDocument `yaml:"failover"`
	// Subagents replaces an inherited sub-agent block completely, for the
	// reason the failover block does: whether sub-agents are on and the model
	// they run on are one answer.
	Subagents *subagentsDocument `yaml:"subagents"`
	// Conversations is whether this agent queues a question its main thread
	// cannot take yet or holds it on a side thread. It overrides on its own, like
	// the model version and unlike the failover block, because it is one value
	// rather than an answer in two halves. Stating it empty removes an inherited
	// choice and puts the agent back to queueing.
	Conversations *ConversationMode `yaml:"conversations"`
	// TimeLimits replaces an inherited block whole, for the reason the failover
	// block does: a turn limit and the message limit it has to be shorter than
	// are one answer, and a layer raising one over a limit some layer underneath
	// set would be checked against a figure it never wrote.
	TimeLimits *TimeLimits `yaml:"time_limits"`
	// Lane, Remit, and Triggers are a program manager instance's, and are refused
	// on an agent of any other role when the effective configuration is validated.
	// The lane overrides on its own, as one value; the remit replaces an inherited
	// one completely, for the reason the persona does; and the triggers replace
	// the inherited block whole, for the reason the failover block does — the
	// cadence and the events are one answer about when a pass is taken.
	Lane     *string          `yaml:"lane"`
	Remit    *personaDocument `yaml:"remit"`
	Triggers *Triggers        `yaml:"triggers"`
	// MCPTools replaces an inherited list wholesale, for the reason the mcp
	// section does: what an agent may ask for is one statement.
	MCPTools *[]string `yaml:"mcp_tools"`
	// Tools replaces an inherited list wholesale, for the reason mcp_tools
	// does: which tools an agent keeps is one statement. It narrows and never
	// widens (agenttools.go).
	Tools *AgentTools `yaml:"tools"`
	// Disabled removes an inherited agent. It is explicit so a project never
	// loses an agent by accidentally omitting it.
	Disabled *bool `yaml:"disabled"`
}

// overridesFields reports whether an agent entry supplies anything besides
// disabled, which is how a contradictory "remove it and also configure it"
// entry is detected.
func (d agentDocument) overridesFields() bool {
	return d.Role != nil || d.Backend != nil || d.Model != nil || d.ModelVersion != nil || d.Effort != nil || d.Account != nil ||
		d.Instances != nil || d.Persona != nil || d.Failover != nil || d.Subagents != nil || d.Conversations != nil ||
		d.TimeLimits != nil || d.Lane != nil || d.Remit != nil || d.Triggers != nil || d.MCPTools != nil || d.Tools != nil
}

type personaDocument struct {
	Version *string `yaml:"version"`
	Path    *string `yaml:"path"`
}

type failoverDocument struct {
	Effort  *string `yaml:"effort"`
	Enabled *bool   `yaml:"enabled"`
	Model   *string `yaml:"model"`
	// Provider and Account say where the alternate is served. Both are optional
	// and both default to this agent's own, so a block that names only a model is
	// the same failover it always was — one alternate model on the provider the
	// agent already runs on.
	Provider *domain.Backend `yaml:"provider"`
	Account  *string         `yaml:"account"`
}

func decodeDocument(reader io.Reader) (configDocument, error) {
	return decodeDocumentAt(reader, "", nil, nil)
}

// decodeDocumentAt is decodeDocument for a file kept at path, where a build
// older than the file leaves out the settings it does not know rather than
// refusing the file (see newersettings.go). An empty path and a nil older are a
// reader that cannot tell, and refuse every unknown key. The settings left out
// are said on log, once each for the life of the process.
func decodeDocumentAt(reader io.Reader, path string, older olderBuild, log io.Writer) (configDocument, error) {
	// The source is held rather than streamed so a file that fails the strict
	// decode can be read a second time to tell an unknown key from a retired one.
	source, err := io.ReadAll(reader)
	if err != nil {
		return configDocument{}, fmt.Errorf("decode config: %w", err)
	}
	document, err := decodeSource(source)
	if err == nil {
		return document, nil
	}
	if refusal := misplacedStateRoot(source); refusal != "" {
		return configDocument{}, errors.New(refusal)
	}
	if migration := retiredSlackOperators(source); migration != "" {
		return configDocument{}, errors.New(migration)
	}
	if pruned, leftOut, build := withoutNewerSettings(source, older); len(leftOut) > 0 {
		document, prunedErr := decodeSource(pruned)
		if prunedErr == nil {
			sayNewerSettings(log, path, build, leftOut)
			return document, nil
		}
	}
	if refusal := unknownServices(source); refusal != "" {
		return configDocument{}, errors.New(refusal)
	}
	return configDocument{}, err
}

// decodeSource decodes one configuration document strictly, refusing every key
// the document types do not name.
func decodeSource(source []byte) (configDocument, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	decoder.KnownFields(true)

	var document configDocument
	if err := decoder.Decode(&document); err != nil {
		if errors.Is(err, io.EOF) {
			return configDocument{}, errors.New("decode config: configuration is empty")
		}
		return configDocument{}, fmt.Errorf("decode config: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return configDocument{}, errors.New("decode config: multiple YAML documents are not supported")
		}
		return configDocument{}, fmt.Errorf("decode config: %w", err)
	}
	return document, nil
}

// retiredSlackOperators reports the migration a file still carrying the old
// allow-list needs, and the empty string for a file that failed to decode for
// any other reason. The decoder's own answer for the key is "field operators not
// found", which is true and useless: somebody who wrote that key wrote a
// decision about who may steer the harness, so the refusal says where that
// decision lives now rather than leaving them to find it.
//
// It runs only after the strict decode has already failed, and it is lenient
// about everything else in the file, because the only question left is whether
// the reason is worth a better answer.
func retiredSlackOperators(source []byte) string {
	var retired struct {
		Slack *struct {
			Operators *[]string `yaml:"operators"`
		} `yaml:"slack"`
	}
	if err := yaml.Unmarshal(source, &retired); err != nil {
		return ""
	}
	if retired.Slack == nil || retired.Slack.Operators == nil {
		return ""
	}
	return fmt.Sprintf(`decode config: slack.operators has moved to the top-level operators mapping, `+
		`where each human binds their identifier namespaces and the grants attach to the human rather than to any one of them. `+
		`The Slack allow-list is derived from it now — the humans granted %q who bound a slack_member_id — so delete the key and write, beside "slack":

operators:
  <your-name>:
    slack_member_id: %s
    grants:
      - %s
`, GrantDirectWork, exampleSlackMemberID, GrantDirectWork)
}

// MachineFileName is the machine's own settings file, `~/.yoyodyne/machine.yaml`.
// The state root is set there and nowhere else.
const MachineFileName = home.MachineFileName

// misplacedStateRoot reports the refusal for a project file that sets the state
// root, and the empty string for a file that failed to decode for any other
// reason. Where the harness keeps its state is a fact about one machine, and a
// project file is committed and read on every machine that checks it out, so the
// key is refused by name and the refusal says where it belongs.
//
// It runs only after the strict decode has already failed, and it is lenient
// about everything else in the file, for the reason retiredSlackOperators is.
func misplacedStateRoot(source []byte) string {
	var lenient map[string]any
	if err := yaml.Unmarshal(source, &lenient); err != nil {
		return ""
	}
	key := ""
	execution, _ := lenient["execution"].(map[string]any)
	if _, set := lenient["state_root"]; set {
		key = "state_root"
	} else if _, set := execution["state_root"]; set {
		key = "execution.state_root"
	} else {
		return ""
	}
	return fmt.Sprintf("decode config: %s is not a project setting: where the harness keeps its state describes one machine, "+
		"and a project configuration is committed and read on every machine that checks it out. "+
		"Delete it here and set state_root in ~/%s/%s, "+
		"or export %s for one shell", key, home.DirectoryName, MachineFileName, home.StateHomeVariable)
}

// exampleSlackMemberID is the shape of a member id, for a refusal that shows the
// entry to write rather than describing it.
const exampleSlackMemberID = "U0123456789"

// unknownServices reports the refusal for a file whose services section names
// something that is not a service, and the empty string for a file that failed
// to decode for any other reason. The decoder's own answer is "field x not
// found in type config.servicesDocument", which is true and names a Go type
// rather than the four things the section may hold; somebody who wrote a fifth
// was either mistyping one of them or expecting a part the product does not
// have, and either way the four are what they need to see.
//
// It runs only after the strict decode has already failed, and it is lenient
// about everything else in the file, for the reason retiredSlackOperators is.
func unknownServices(source []byte) string {
	var lenient struct {
		Services map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal(source, &lenient); err != nil || lenient.Services == nil {
		return ""
	}
	var unknown []string
	for name := range lenient.Services {
		if !knownService(name) {
			unknown = append(unknown, fmt.Sprintf("%q", name))
		}
	}
	if len(unknown) == 0 {
		return ""
	}
	sort.Strings(unknown)
	return fmt.Sprintf("decode config: services names %s, which is not a service the product has; the services are %s",
		strings.Join(unknown, " and "), describeServiceNames())
}
