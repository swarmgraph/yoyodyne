package config

import (
	"fmt"
	"strings"
)

// The values a role may apply to the project's configuration, held in Go so no
// configuration can widen the list (docs/designs/portable-agent-configuration.md,
// section 6). A value may be applied by a role when it changes how work is done
// and never who may do it or what reaches the machine; every key not listed
// here stays the operator's, and a role's write to it is refused before
// anything is prepared.
//
// Each entry is a key path in SchemaKeys' form, with "*" standing for a name
// the file chooses; a key is applicable when it is an entry or lies under one.
var roleApplicableKeys = []string{
	"checks",
	"landing_checks",
	"main_checks",
	"main_forge_checks",
	"execution.developer_models",
	"execution.developer_slots",
	// Which model is which kind, which items start on the cheaper one, and
	// which labels are added to the fixed high risk list: each chooses a model
	// and nothing else, and the bounds that matter are held in code
	// (cheaperfirst.go). The development manager decides them
	// (docs/designs/reducing-what-the-factory-costs.md, section 8).
	"execution.model_kinds",
	"execution.developer_cheaper_first",
	"execution.high_risk_labels",
	// Which model kind reviews code and which reviews a document publication:
	// it chooses a model and never who reviews, and a code review below the
	// stronger model is refused in code (reviewermodels.go).
	"execution.reviewer_models",
	// Which model kind a run's first attempt at a small conflict is tried on:
	// it chooses a model and nothing else, and which attempts it may reach is
	// held in code (conflictmodel.go).
	"execution.conflict_resolution_model",
	// How long the reading helper may run and how much of its answer comes
	// back: bounds held in code (repositoryask.go), and never which roles hold
	// it, which is the role bundles' in Go.
	"execution.repository_ask",
	"recurring_tasks.*.every",
	"recurring_tasks.*.model",
	"execution.check_timeout",
	"execution.check_stage_timeout",
	"execution.landing_check_timeout",
	"execution.repair_attempts_before_replan",
	"execution.integration_retries_before_reconciliation",
	"execution.transient_relaunches_before_blocking",
	"execution.forge_check_interval",
	"execution.main_check_interval",
	"execution.main_forge_wait_limit",
	// How long developers may have nothing to start before the review of unmet
	// goals starts: one of the numeric limits the development manager decides
	// (docs/designs/unmet-goal-review.md, section 1), held to its least value
	// on load (goalreviewidle.go).
	"execution.goal_review_idle_after",
	// How many continues the harness makes on its own in an hour while the
	// development manager is unavailable: a numeric limit she sets under
	// section 6 of portable agent configuration, held to its range on load
	// (harnessrecovery.go). It bounds the harness and grants nothing.
	"execution.harness_recovery_per_hour",
	// The free space below which low disk space is warned of and new work is
	// held: numeric limits the development manager sets under section 6 of
	// portable agent configuration (docs/designs/low-disk-space.md, section
	// 2), held to their bounds on load (diskspace.go).
	"execution.disk_low_free_gib",
	"execution.disk_hold_free_gib",
	// How long an agent's turns and calls may take changes how work is done and
	// never what the agent may do; every value is held to its range on load.
	"agents.*.time_limits",
	// The limits on the reviewer's copy of a change change how large a change
	// may be and never who reviews it; each is held to the bounds
	// internal/gitworktree keeps, on load (docs/decisions/review-size-limits.md).
	"review_limits",
	// How large a work item should be is planning advice for the management
	// roles; no check refuses a change for it, and each point is held to the
	// bounds workitemsize.go keeps, on load (docs/decisions/work-item-size.md).
	"work_items.size",
}

// operatorKeyReasons says why a key that is never a role's is the operator's,
// for the keys whose refusal is worth explaining beyond the general one.
var operatorKeyReasons = map[string]string{
	"install":            "an install step is a command the harness runs with network access, and what it fetches and runs decides what reaches this machine",
	"environments":       "an environment's check and test are commands the harness runs on this machine, and what they run decides what this machine does",
	"mcp":                "an MCP server is a program the harness runs, or an address it reaches, on a role's behalf, and which tools of it may be called decides what can leave this machine",
	"intake":             "a scheduled query decides which tool the harness calls with nobody watching, whose messages can start work, and who is asked about them",
	"review_threads":     "the review_threads section decides which channel the harness posts to and whose replies it tells, through an MCP tool that acts outside the harness",
	"agents.*.mcp_tools": "which MCP tools an agent may ask the harness to call decides what that agent can reach outside the harness",
}

// RoleMayApply refuses a role's write to a configuration key that is not the
// role's to apply, naming the key and saying the value stays the operator's. A
// key is written as the configuration file writes it, dotted, with a list
// entry as "[]" or its position: "install", "recurring_tasks.sweep.every".
func RoleMayApply(key string) error {
	segments := roleKeySegments(key)
	if len(segments) == 0 {
		return fmt.Errorf("a role's write names no configuration key")
	}
	for _, applicable := range roleApplicableKeys {
		if roleKeyUnder(segments, strings.Split(applicable, ".")) {
			return nil
		}
	}
	said := strings.Join(segments, ".")
	if len(segments) >= 3 && segments[0] == "agents" && segments[2] == "mcp_tools" {
		return fmt.Errorf("%s is refused for a role's write: the value stays the operator's to set, because %s", said, operatorKeyReasons["agents.*.mcp_tools"])
	}
	if reason, named := operatorKeyReasons[segments[0]]; named {
		return fmt.Errorf("%s is refused for a role's write: the value stays the operator's to set, because %s", said, reason)
	}
	return fmt.Errorf("%s is refused for a role's write: the value stays the operator's to set, because a role may apply only values that change how work is done and never who may do it", said)
}

func roleKeySegments(key string) []string {
	var segments []string
	for _, segment := range strings.Split(strings.TrimSpace(key), ".") {
		if segment = strings.TrimSpace(segment); segment != "" {
			segments = append(segments, segment)
		}
	}
	return segments
}

// roleKeyUnder reports whether a key is pattern or lies under it.
func roleKeyUnder(key, pattern []string) bool {
	if len(key) < len(pattern) {
		return false
	}
	for index, segment := range pattern {
		if segment != SchemaAnyKey && segment != key[index] {
			return false
		}
	}
	return true
}
