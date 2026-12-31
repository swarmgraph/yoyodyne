package runstate

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// structuredStrings are the strings in the run record that are not free text:
// identifiers, commits, paths, and enumerations, each held to a shape or a value
// set somewhere or minted by the harness itself, and none of them a sentence a
// provider, a forge, or an agent phrases. A string belongs here only if that is
// true of it. Anything else belongs in State.recordedTexts, where it is bounded.
//
// Keys name a string by its place in the record, with [] standing for any
// element of a list.
var structuredStrings = map[string]string{
	"outside_file.record":                              "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.record_digest":                       "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"headers.target_commit":                            "a validated commit, document id or path, each bounded by HeaderLanding.Validate",
	"headers.moves[].document_id":                      "a validated commit, document id or path, each bounded by HeaderLanding.Validate",
	"headers.moves[].path":                             "a validated commit, document id or path, each bounded by HeaderLanding.Validate",
	"headers.moves[].from":                             "a validated commit, document id or path, each bounded by HeaderLanding.Validate",
	"headers.moves[].to":                               "a validated commit, document id or path, each bounded by HeaderLanding.Validate",
	"headers.moves[].built":                            "one of the three built values, refused otherwise by HeaderLanding.Validate",
	"headers.moves[].built_from":                       "one of the three built values, refused otherwise by HeaderLanding.Validate",
	"headers.moves[].part_of[]":                        "a document id, at most MaxHeaderChain of them, each bounded by HeaderLanding.Validate",
	"outside_file.target_commit":                       "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.for":                                 "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.url":                                 "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.version":                             "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.fetched.final_url":                   "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.fetched.sha256":                      "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.record":                      "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.record_digest":               "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.target_commit":               "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.for":                         "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.url":                         "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.version":                     "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.fetched.final_url":           "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"outside_file.license.fetched.sha256":              "validated pinned record identity, address, or checksum, each bounded by OutsideFileLanding.Validate",
	"document.candidate.artifact.id":                   "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.kind":                 "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.supports[]":           "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.covers[]":             "validated covered path, bounded in length and count by artifact.Validate",
	"document.candidate.artifact.checked_at":           "validated full commit id, checked by artifact.Validate",
	"document.candidate.artifact.built":                "one of three fixed values, or left out, checked by artifact.Validate",
	"document.candidate.artifact.status":               "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.revisions[].action":   "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.revisions[].by":       "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.revisions[].intent":   "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.approvals[].policy":   "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.approvals[].by":       "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.path":                 "validated publication identity, policy, or author attribution",
	"document.candidate.before":                        "validated publication identity, policy, or author attribution",
	"document.candidate.from":                          "validated publication identity, policy, or author attribution",
	"document.conversation_id":                         "validated publication identity, policy, or author attribution",
	"document.write_id":                                "validated publication identity, policy, or author attribution",
	"document.owner":                                   "validated publication identity, policy, or author attribution",
	"document.author_session":                          "validated publication identity, policy, or author attribution",
	"document.author_backend":                          "validated publication identity, policy, or author attribution",
	"document.author_model":                            "validated publication identity, policy, or author attribution",
	"document.author_account":                          "validated publication identity, policy, or author attribution",
	"document.author_config_revision":                  "validated publication identity, policy, or author attribution",
	"document_retry.next":                              "the run identifier the harness minted for the next attempt",
	"document_decision.decision":                       "one of the two document decisions",
	"document_decision.retried_as":                     "the run identifier the harness minted for the retry",
	"document.answers[]":                               "validated as work item identifiers",
	"document.covering[]":                              "validated as work item identifiers",
	"document.for_child_links[]":                       "validated as document identifiers",
	"document.released.decision":                       "validated as a release",
	"document.retried.from_run":                        "matched against the run id pattern",
	"document.count_restarted.previous_commit":         "matched against the commit pattern",
	"document.count_restarted.new_commit":              "matched against the commit pattern",
	"document.candidate.artifact.parent":               "validated identifier, checked by artifact.Validate",
	"document.candidate.artifact.passages[].id":        "validated passage identity, checked by artifact.Validate",
	"document.candidate.artifact.passages[].at":        "validated passage address, bounded in length and count by artifact.Validate",
	"document.candidate.artifact.passages[].words":     "a passage's first words, bounded in length and count by artifact.Validate",
	"document.candidate.artifact.base.changed.action":  "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.base.changed.by":      "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.base.changed.intent":  "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.base.amended.action":  "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.base.amended.by":      "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.base.amended.intent":  "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.base.approved.policy": "validated publication identity, policy, or author attribution",
	"document.candidate.artifact.base.approved.by":     "validated publication identity, policy, or author attribution",

	// What became of each edit to an agreed passage.
	"document.candidate.settle.revision.action":                   "validated publication identity, policy, or author attribution",
	"document.candidate.settle.revision.by":                       "validated publication identity, policy, or author attribution",
	"document.candidate.settle.revision.intent":                   "validated publication identity, policy, or author attribution",
	"document.candidate.settle.revision.outcomes[].passage":       "validated passage identity, checked by artifact.Validate",
	"document.candidate.settle.revision.outcomes[].outcome":       "one of seven fixed words, checked by artifact.Validate",
	"document.candidate.settle.edits[].passage":                   "validated passage identity, checked by artifact.ConfirmedDocument.Validate",
	"document.candidate.settle.edits[].outcome":                   "one of seven fixed words, checked by artifact.ConfirmedDocument.Validate",
	"document.candidate.artifact.open_edits[].passage":            "validated passage identity, checked by artifact.Validate",
	"document.candidate.artifact.open_edits[].next":               "validated role identifier, checked by artifact.Validate",
	"document.candidate.artifact.settled[].passage":               "validated passage identity, checked by artifact.Validate",
	"document.candidate.artifact.settled[].outcome":               "one of seven fixed words, checked by artifact.Validate",
	"document.candidate.artifact.evidence[].passage":              "validated passage identity, checked by artifact.Validate",
	"document.candidate.artifact.evidence[].kind":                 "one of three fixed words, checked by artifact.Validate",
	"document.candidate.artifact.evidence[].reader":               "validated identifier, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].outcomes[].passage":  "validated passage identity, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].outcomes[].outcome":  "one of seven fixed words, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.outcomes[].passage": "validated passage identity, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.outcomes[].outcome": "one of seven fixed words, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.outcomes[].passage": "validated passage identity, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.outcomes[].outcome": "one of seven fixed words, checked by artifact.Validate",

	// What an account of impact names (artifact/impact.go).
	"document.candidate.settle.revision.impact.passages[].passage":                  "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.settle.revision.impact.passages[].answers[].document":       "bounded name of a document, checked by artifact.Validate",
	"document.candidate.settle.revision.impact.passages[].answers[].passage":        "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.settle.revision.impact.passages[].answers[].item":           "bounded name of a work item, checked by artifact.Validate",
	"document.candidate.settle.revision.impact.passages[].answers[].reason":         "one of four fixed words, checked by artifact.Validate",
	"document.candidate.settle.revision.impact.question.reason":                     "one of four fixed words, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].impact.passages[].passage":             "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].impact.passages[].answers[].document":  "bounded name of a document, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].impact.passages[].answers[].passage":   "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].impact.passages[].answers[].item":      "bounded name of a work item, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].impact.passages[].answers[].reason":    "one of four fixed words, checked by artifact.Validate",
	"document.candidate.artifact.revisions[].impact.question.reason":                "one of four fixed words, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.impact.passages[].passage":            "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.impact.passages[].answers[].document": "bounded name of a document, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.impact.passages[].answers[].passage":  "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.impact.passages[].answers[].item":     "bounded name of a work item, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.impact.passages[].answers[].reason":   "one of four fixed words, checked by artifact.Validate",
	"document.candidate.artifact.base.changed.impact.question.reason":               "one of four fixed words, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.impact.passages[].passage":            "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.impact.passages[].answers[].document": "bounded name of a document, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.impact.passages[].answers[].passage":  "bounded name of a passage, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.impact.passages[].answers[].item":     "bounded name of a work item, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.impact.passages[].answers[].reason":   "one of four fixed words, checked by artifact.Validate",
	"document.candidate.artifact.base.amended.impact.question.reason":               "one of four fixed words, checked by artifact.Validate",

	"retirement.run_id":                                     "the validated run whose publication superseded this run",
	"retirement.commit":                                     "the validated confirmed merge revision",
	"retirement.target_branch":                              "a validated local target branch",
	"retirement.prior_status":                               "the validated status before retirement",
	"reconcile_findings[].step":                             "a validated settlement step",
	"config_comparison.target_commit":                       "a validated compared revision",
	"config_comparison.previous_target_commit":              "the integration's validated previous revision",
	"config_comparison.mismatches[].service":                "the recorded service name",
	"config_comparison.mismatches[].build":                  "the revision reported by the running service",
	"config_comparison.mismatches[].config_path":            "the configuration's absolute path",
	"config_comparison.mismatches[].keys[]":                 "names of configuration keys",
	"config_comparison.template_mismatches[].service":       "the recorded service name",
	"config_comparison.template_mismatches[].build":         "the revision reported by the running service",
	"config_comparison.template_mismatches[].config_path":   "the configuration's absolute path",
	"config_comparison.template_mismatches[].template_path": "the shipped template's path",
	"config_comparison.template_mismatches[].keys[]":        "names of configuration keys",

	"standing_reports_offered[]": "validated as report ids",
	"left_processes[].reported":  "the id of the report the harness filed about the process (report.Collect mints it)",

	"run_id":                                    "matched against the run id pattern",
	"product_id":                                "a validated identifier",
	"repository_id":                             "an identifier the configuration names",
	"work_item_id":                              "the tracker's identifier",
	"document_item":                             "the tracker's identifier, checked by Validate",
	"work_item_labels[]":                        "the tracker's label identifiers",
	"selection.by":                              "who chose the work, in the harness's fixed vocabulary",
	"selection.lift.run_id":                     "matched against the run id pattern",
	"selection.lift.branch":                     "a branch name the harness cut, bounded where the selection is validated",
	"lifted_commit":                             "matched against the commit pattern",
	"lift_skipped":                              "one of the LiftSkip values, refused otherwise by State.Validate",
	"backend":                                   "an enumeration",
	"account_alias":                             "matched against the account alias pattern",
	"config_revision":                           "matched against the configuration revision pattern",
	"build":                                     "matched against the revision pattern",
	"worker.build":                              "matched against the revision pattern",
	"worker.run_id":                             "refused unless it is the record's own run id",
	"earlier_program.worker.build":              "matched against the revision pattern",
	"earlier_program.worker.run_id":             "refused unless it is the record's own run id",
	"recovery_requests[].id":                    "a plain request identifier the caller made up, held to its shape",
	"recovery_requests[].digest":                "a digest the harness computed",
	"recovery_requests[].action":                "one of the closed list of recovery actions",
	"recovery_requests[].observation":           "held to the health observation identifier's shape",
	"recovery_requests[].by":                    "a validated role",
	"recovery_requests[].outcome":               "an enumeration",
	"recovery_hold.request_id":                  "a plain request identifier, held to its shape",
	"recovery_hold.owner":                       "one of the managing roles",
	"recovery_continuation.request_id":          "a plain request identifier, held to its shape",
	"repair_continuations[].recovery_request":   "a plain request identifier, held to its shape",
	"recovery_continuation.action":              "one of the two actions the work session carries out",
	"workflow_instance_id":                      "a validated identifier",
	"provider_session_id":                       "the provider's session identifier",
	"provider_model":                            "a model selector",
	"subagents.model":                           "a model selector, validated when the configuration loads",
	"subagents.effort":                          "an effort level from the configuration, validated against the provider's sub-agent levels",
	"subagents.origin":                          "the configuration key that decided the setting, which the harness words",
	"subagents.instruction.build":               "matched against the revision pattern",
	"provider_model_usage[].model":              "the provider's model identifier",
	"provider_resolved_model":                   "the provider's model identifier",
	"provider_resolved_effort":                  "provider-reported effort, with absence recorded separately",
	"provider_loaded.skills[].source":           "one of the adapter's fixed source words",
	"provider_loaded.plugins[].source":          "one of the adapter's fixed source words",
	"provider_loaded.instructions[].source":     "one of the adapter's fixed source words",
	"review_loaded.skills[].source":             "one of the adapter's fixed source words",
	"review_loaded.plugins[].source":            "one of the adapter's fixed source words",
	"review_loaded.instructions[].source":       "one of the adapter's fixed source words",
	"provider_loaded.settings_sources[].source": "one of the adapter's fixed source words",
	"provider_loaded.connectors[].source":       "one of the adapter's fixed source words",
	"review_loaded.settings_sources[].source":   "one of the adapter's fixed source words",
	"review_loaded.connectors[].source":         "one of the adapter's fixed source words",
	"review_resolved_effort":                    "provider-reported effort, with absence recorded separately",
	"provider_effort":                           "an effort level from the configuration, validated against the provider's levels",
	"developer_model":                           "a model selector from the configuration",
	"cheaper_first.arm":                         "one of the trial's fixed arms",
	"cheaper_first.start_model":                 "a model selector from the configuration",
	"cheaper_first.stronger_model":              "a model selector from the configuration",
	"cheaper_first.first_review":                "a review decision from the fixed vocabulary",
	"cheaper_first.move.from":                   "a model selector from the configuration",
	"cheaper_first.move.to":                     "a model selector from the configuration",
	"cheaper_first.attempts[].model":            "a model selector from the configuration",
	"conflict_model.handback":                   "a hand-back id the harness minted",
	"conflict_model.arm":                        "one of the trial's fixed sides",
	"conflict_model.model":                      "a model selector from the configuration",
	"conflict_model.first_review":               "a review decision from the fixed vocabulary",
	"status":                                    "an enumeration",
	"phase":                                     "an enumeration",
	"stop_class":                                "an enumeration, refused at the save when it names no class",
	"worktree_path":                             "a path the harness cut",
	"home_migration.from_worktree_path":         "a path the harness cut, kept as it was recorded",
	"home_migration_undone.from_worktree_path":  "a path the harness moved a worktree to, kept as it was recorded",
	"branch":                                               "a branch name the harness cut",
	"base_commit":                                          "matched against the commit pattern",
	"harness_commit":                                       "matched against the commit pattern",
	"artifacts_retired_by":                                 "a run id",
	"preserved_work_ref":                                   "a ref the harness names",
	"target_branch":                                        "a local branch name",
	"repository":                                           "empty or the one name RepositoryIntent",
	"intent_commit":                                        "matched against the commit pattern",
	"project_commit":                                       "matched against the commit pattern",
	"review_session_id":                                    "the provider's session identifier",
	"review_model":                                         "a model selector",
	"review_resolved_model":                                "the provider's model identifier",
	"review_effort":                                        "an effort level from the configuration, validated against the provider's levels",
	"review_base_commit":                                   "matched against the commit pattern",
	"review_head_commit":                                   "matched against the commit pattern",
	"review_decision":                                      "an enumeration",
	"review_approves":                                      "an enumeration",
	"landing_outcome":                                      "an enumeration",
	"landing_blocked_by":                                   "a work item identifier resolved against the tracker",
	"review_finding_details[].severity":                    "an enumeration",
	"review_finding_details[].disposition":                 "an enumeration",
	"review_finding_details[].absent":                      "a repository-relative path validated by review.Finding.Validate and checked against the repository evidence",
	"check_failure.command":                                "a configured command or the names of recorded forge checks",
	"process_stops[].whose":                                "a role's name, or check",
	"process_stops[].ended":                                "an enumeration",
	"process_stops[].left[].listening[]":                   "never read for a stop over the process limit",
	"process_stops[].left[].reported":                      "never set on a stop over the process limit",
	"machine_waits[].commit":                               "matched against the commit pattern",
	"machine_waits[].command":                              "a configured command",
	"untouched_reruns[].stage":                             "one of the two check stages, checked by UntouchedRerun.Validate",
	"untouched_reruns[].commit":                            "matched against the commit pattern",
	"untouched_reruns[].command":                           "a configured command",
	"untouched_reruns[].outcome":                           "an enumeration",
	"untouched_reruns[].base.commit":                       "matched against the commit pattern",
	"untouched_reruns[].base.outcome":                      "an enumeration",
	"check_failure.forge_head_commit":                      "matched against the commit pattern",
	"check_failure.local_promotion.target_branch":          "a local branch name",
	"check_failure.local_promotion.source_commit":          "matched against the commit pattern",
	"check_failure.local_promotion.target_commit":          "matched against the commit pattern",
	"check_failure.local_promotion.previous_target_commit": "matched against the commit pattern",
	"stops[].step":                                         "an enumeration",
	"stops[].candidate":                                    "matched against the commit pattern",
	"stops[].reason":                                       "an enumeration, kept as written where a newer build wrote it",
	"stops[].cause":                                        "an enumeration",
	"stops[].what_failed.cause":                            "an enumeration, kept as written where a newer build wrote it",
	"stops[].what_failed.step":                             "an enumeration",
	"stops[].what_failed.kind":                             "an enumeration",
	"stops[].what_failed.item":                             "the tracker's identifier, copied from work_item_id",
	"stops[].evidence.findings[].severity":                 "an enumeration",
	"stops[].evidence.findings[].disposition":              "an enumeration",
	"stops[].evidence.findings[].absent":                   "a repository-relative path validated by review.Finding.Validate and checked against the repository evidence",
	"check_failure.review_before.decision":                 "an enumeration",
	"check_failure.review_before.reviewed_commit":          "matched against the commit pattern",
	"check_failure.review_before.findings[].severity":      "an enumeration",
	"check_failure.review_before.findings[].disposition":   "an enumeration",
	"check_failure.review_before.findings[].absent":        "a repository-relative path validated by review.Finding.Validate and checked against the repository evidence",
	"path_refusal.review_before.decision":                  "an enumeration",
	"path_refusal.review_before.reviewed_commit":           "matched against the commit pattern",
	"path_refusal.review_before.findings[].severity":       "an enumeration",
	"path_refusal.review_before.findings[].disposition":    "an enumeration",
	"path_refusal.review_before.findings[].absent":         "a repository-relative path validated by review.Finding.Validate and checked against the repository evidence",
	"repair_continuations[].superseded_check_failure.review_before.decision":               "an enumeration",
	"repair_continuations[].superseded_check_failure.review_before.reviewed_commit":        "matched against the commit pattern",
	"repair_continuations[].superseded_check_failure.review_before.findings[].severity":    "an enumeration",
	"repair_continuations[].superseded_check_failure.review_before.findings[].disposition": "an enumeration",
	"repair_continuations[].superseded_check_failure.review_before.findings[].absent":      "a repository-relative path validated by review.Finding.Validate and checked against the repository evidence",
	"check_failure.queue_review.decision":                                                  "an enumeration",
	"check_failure.queue_review.reviewed_commit":                                           "matched against the commit pattern",
	"check_failure.queue_review.findings[].severity":                                       "an enumeration",
	"check_failure.queue_review.findings[].disposition":                                    "an enumeration",
	"check_failure.queue_review.findings[].absent":                                         "a repository-relative path validated by review.Finding.Validate and checked against the repository evidence",
	"repair_continuations[].superseded_check_failure.queue_review.decision":                "an enumeration",
	"repair_continuations[].superseded_check_failure.queue_review.reviewed_commit":         "matched against the commit pattern",
	"repair_continuations[].superseded_check_failure.queue_review.findings[].severity":     "an enumeration",
	"repair_continuations[].superseded_check_failure.queue_review.findings[].disposition":  "an enumeration",
	"repair_continuations[].superseded_check_failure.queue_review.findings[].absent":       "a repository-relative path validated by review.Finding.Validate and checked against the repository evidence",
	"item_at_start.title":                                                                    "a SHA-256 digest, validated by ItemAtStart.Validate",
	"item_at_start.description":                                                              "a SHA-256 digest, validated by ItemAtStart.Validate",
	"item_at_start.design":                                                                   "a SHA-256 digest, validated by ItemAtStart.Validate",
	"item_at_start.acceptance_criteria":                                                      "a SHA-256 digest, validated by ItemAtStart.Validate",
	"item_at_start.notes":                                                                    "a SHA-256 digest, validated by ItemAtStart.Validate",
	"repair_continuations[].superseded_check_failure.command":                                "a configured command or the names of recorded forge checks",
	"repair_continuations[].superseded_check_failure.forge_head_commit":                      "matched against the commit pattern",
	"repair_continuations[].superseded_check_failure.local_promotion.target_branch":          "a local branch name",
	"repair_continuations[].superseded_check_failure.local_promotion.source_commit":          "matched against the commit pattern",
	"repair_continuations[].superseded_check_failure.local_promotion.target_commit":          "matched against the commit pattern",
	"repair_continuations[].superseded_check_failure.local_promotion.previous_target_commit": "matched against the commit pattern",
	"check_stage.command":                                                                    "a command the configuration declares",
	"checks_passed.content":                                                                  "a digest the worktree manager computes over the change",
	"developer_summary.content":                                                              "a digest the worktree manager computes over the change",
	"earlier_developer_summaries[].content":                                                  "a digest the worktree manager computes over the change",
	"checks_passed.commit":                                                                   "the harness commit the record already holds",
	"checks_passed.check_set":                                                                "a digest of the check commands the configuration declares",
	"check_stage_continuations[].commit":                                                     "the harness commit the record already holds",
	"checks_passed.commands[]":                                                               "commands the configuration declares",
	"checks_passed.could_not_run[].command":                                                  "a command the configuration declares",
	"checks_passed.ran[].command":                                                            "a command the configuration declares",
	"checks_passed.ran[].status":                                                             "a process status the runner names",
	"check_stage.ran[]":                                                                      "commands the configuration declares",
	"check_stage.kept[]":                                                                     "commands the configuration declares",
	"kept_checks.content":                                                                    "a digest the worktree manager computes over the change",
	"kept_checks.commit":                                                                     "the harness commit the record already holds",
	"kept_checks.checks[].command":                                                           "a command the configuration declares",
	"kept_checks.checks[].status":                                                            "a process status the runner names",
	"check_stage.could_not_run[].command":                                                    "a command the configuration declares",
	"check_stage.permit_wait.check":                                                          "a heavy check name the configuration declares",
	"landing_checks.permit_wait.check":                                                       "a heavy check name the configuration declares",
	"check_stage_continuations[].command":                                                    "a command the configuration declares",
	"landing_checks.commit":                                                                  "the integrated commit the harness recorded",
	"landing_checks.target_branch":                                                           "a local branch name",
	"landing_checks.checks[].command":                                                        "a command the configuration declares",
	"landing_checks.filed_work_item":                                                         "the tracker's identifier",
	"path_refusal.paths[]":                                                                   "repository paths the change touched, bounded in number",
	"path_refusal.grants[]":                                                                  "paths the work item granted, bounded in number",
	"review_bound_refusal.files[]":                                                           "a repository path with the size check's own measurements, written by the harness and bounded in number",
	"verification.probe.outcome":                                                             "an enumeration",
	"verification.checks[].outcome":                                                          "an enumeration",
	"refused_amendments[].role":                                                              "a validated role identifier",
	"amendments[].role":                                                                      "a validated role identifier",
	"amendments[].artifact":                                                                  "an artifact id the amendment channel resolved",
	"amendments[].id":                                                                        "an amendment identifier",
	"amendments[].folded_into":                                                               "an amendment identifier",
	"install[].directory":                                                                    "the checkout the harness ran the step in",
	"install[].input_digest":                                                                 "a sha256 digest, validated by InstallRun.Validate",
	"install[].result":                                                                       "an InstallResult, validated by InstallRun.Validate",
	"environments[].result":                                                                  "an EnvironmentResult, validated by EnvironmentCheck.Validate",
	"environments[].where":                                                                   "developer or harness, validated by EnvironmentCheck.Validate",
	"environments[].commit":                                                                  "a validated commit",
	"environment_tests[].result":                                                             "an EnvironmentResult, validated by EnvironmentCheck.Validate",
	"environment_tests[].where":                                                              "developer or harness, validated by EnvironmentCheck.Validate",
	"environment_tests[].commit":                                                             "a validated commit",
	"starting_target.target_branch":                                                          "a local branch name, validated by StartingTarget.Validate",
	"starting_target.commit":                                                                 "a validated commit",
	"starting_target.remote_commit":                                                          "a validated commit",
	"stale_block_clear.outcome":                                                              "an enumeration",
	"stale_block_clear.status":                                                               "a tracker status value",
	"environmental.cause":                                                                    "an enumeration",
	"slot_release.refusal":                                                                   "an enumeration",
	"environmental.provider_stop":                                                            "an enumeration",
	"environmental.round_charged_by":                                                         "a run id",
	"integration_stop.cause":                                                                 "an enumeration",
	"integration_stop.phase":                                                                 "an enumeration",
	"replay_conflict.handback":                                                               "a hand-back id the harness makes",
	"replay_conflict.approved.base_commit":                                                   "matched against the commit pattern",
	"replay_conflict.approved.head_commit":                                                   "matched against the commit pattern",
	"replay_conflict.approved.review_session_id":                                             "a provider session id",
	"replay_conflict.approved.approves":                                                      "an enumeration",
	"author_sessions[].session_id":                                                           "a provider session id",
	"author_sessions[].work":                                                                 "an enumeration",
	"author_sessions[].handback":                                                             "a hand-back id the harness makes",
	"reconciliation.handback":                                                                "a hand-back id the harness makes",
	"conflict_handbacks[].id":                                                                "a merge queue entry id, or one made from the run id and a number",
	"conflict_handbacks[].from":                                                              "an enumeration",
	"conflict_handbacks[].target_branch":                                                     "a local branch name",
	"conflict_handbacks[].target_commit":                                                     "matched against the commit pattern",
	"conflict_handbacks[].head_commit":                                                       "matched against the commit pattern",
	"conflict_handbacks[].paths[]":                                                           "repository paths that conflict, bounded in number",
	"conflict_spending.handback":                                                             "a hand-back id the harness makes",
	"replay_conflict.target_branch":                                                          "a local branch name",
	"conflict_wait.entry_id":                                                                 "a merge queue entry id the record validates",
	"conflict_wait.rejoined":                                                                 "a merge queue entry id",
	"conflict_wait.ahead[].entry_id":                                                         "a merge queue entry id the record validates",
	"conflict_wait.ahead[].work_item_id":                                                     "a work item identifier",
	"conflict_wait.ahead[].paths[]":                                                          "repository paths that conflict, bounded in number",
	"conflict_wait.waits_to_hold.entry_id":                                                   "a merge queue entry id the record validates",
	"conflict_wait.waits_to_hold.work_item_id":                                               "a work item identifier",
	"conflict_wait.waits_to_hold.paths[]":                                                    "repository paths both changes hold, bounded in number",
	"merge_queue.entry_id":                                                                   "a merge queue entry id the record validates",
	"merge_queue.repository":                                                                 "a queue key the record validates",
	"merge_queue.target_branch":                                                              "a local branch name",
	"merge_queue.mode":                                                                       "one of the merge queue's two modes",
	"merge_queue.resolved_head":                                                              "a full commit id",
	"conflict_resolution.handback":                                                           "a hand-back id the harness makes",
	"conflict_resolution.approved.base_commit":                                               "matched against the commit pattern",
	"conflict_resolution.approved.head_commit":                                               "matched against the commit pattern",
	"conflict_resolution.approved.review_session_id":                                         "a provider session id",
	"conflict_resolution.approved.approves":                                                  "an enumeration",
	"conflict_resolution.target_commit":                                                      "matched against the commit pattern",
	"conflict_resolution.resolved_head":                                                      "matched against the commit pattern",
	"conflict_resolution.comparison.merged_tree":                                             "matched against the commit pattern",
	"conflict_resolution.comparison.conflicting[]":                                           "repository paths Git listed, bounded in number",
	"conflict_resolution.comparison.outside[]":                                               "repository paths Git listed, bounded in number",
	"merge_queue.approved_head":                                                              "a full commit id",
	"replay_conflict.phase":                                                                  "an enumeration",
	"replay_conflict.target_commit":                                                          "matched against the commit pattern",
	"replay_conflict.paths[]":                                                                "repository paths the replay stopped on, bounded in number",
	"lost_landings[].target_branch":                                                          "a local branch name",
	"lost_landings[].from_commit":                                                            "matched against the commit pattern",
	"lost_landings[].onto_commit":                                                            "matched against the commit pattern",
	"lost_landings[].replay":                                                                 "an enumeration",
	"queue_check_catch_up.target_branch":                                                     "a local branch name",
	"queue_check_catch_up.target_commit":                                                     "matched against the commit pattern",
	"queue_check_catch_up.moved_onto":                                                        "matched against the commit pattern",
	"queue_check_catch_up.conflicts[]":                                                       "repository paths Git listed, bounded in number",
	"reconciliation.target_branch":                                                           "a local branch name",
	"reconciliation.target_commit":                                                           "matched against the commit pattern",
	"reconciliation.paths[]":                                                                 "repository paths the replay stopped on, bounded in number",
	"reconciliation.hold_missed":                                                             "one of the known reasons",
	"earlier_reconciliations[].handback":                                                     "a hand-back id the harness makes",
	"earlier_reconciliations[].target_branch":                                                "a local branch name",
	"earlier_reconciliations[].target_commit":                                                "matched against the commit pattern",
	"earlier_reconciliations[].paths[]":                                                      "repository paths the replay stopped on, bounded in number",
	"earlier_reconciliations[].hold_missed":                                                  "one of the known reasons",
	"document_conflict.path":                                                                 "a repository-relative path, checked as one",
	"document_conflict.target_branch":                                                        "a local branch name",
	"document_conflict.target_commit":                                                        "matched against the commit pattern",
	"document_conflict.written_against":                                                      "matched against the commit pattern",
	"integration_resumptions[].cause":                                                        "an enumeration",
	"integration_resumptions[].superseded_refusal.cause":                                     "an enumeration",
	"integration_resumptions[].superseded_refusal.provider_stop":                             "an enumeration",
	"integration_resumptions[].superseded_refusal.round_charged_by":                          "a run id",
	"sweep_continuations[].cause":                                                            "the pause cause, an enumeration",
	"git_locks[].path":                                                                       "a lock file path the harness found in the run's checkout",
	"retries[].boundary":                                                                     "a boundary from the harness's fixed vocabulary",
	"usage_limit_model":                                                                      "a model selector",
	"pause_cause":                                                                            "an enumeration",
	"provider_outage_channel":                                                                "an enumeration",
	"provider_stop":                                                                          "an enumeration",
	"after_reply.outcome":                                                                    "an enumeration",
	"directive_pause.directive_id":                                                           "a directive identifier",
	"directive_pause.kind":                                                                   "the directive's kind, from a fixed vocabulary",
	"dependency_pause.blockers[]":                                                            "work item identifiers",
	"ci_wait.commit":                                                                         "a full commit identifier the forge named",
	"push_refusal.commit":                                                                    "a full commit identifier the harness made",
	"push_refusal.branch":                                                                    "the run's own branch name",
	"push_refusal.onto":                                                                      "a full commit identifier the harness recorded",
	"push_refusal.rebuilt":                                                                   "a full commit identifier the harness made",
	"ci_wait.branch":                                                                         "the run's own branch name",
	"ci_wait.required[]":                                                                     "forge check names the configuration names",
	"ci_wait_end.commit":                                                                     "a full commit identifier the forge named",
	"ci_wait_end.checks[].name":                                                              "the name of a check the project requires, from its configuration",
	"ci_wait_end.checks[].result":                                                            "one of the fixed results the harness reads a check as",
	"ci_wait_end.checks[].commit":                                                            "a full commit identifier the forge named",
	"ci_wait_end.workflow_digest":                                                            "a sha256 digest the harness computed",
	"tracker_pause.boundary":                                                                 "a boundary from the harness's fixed vocabulary",
	"redeploy_stop.phase":                                                                    "an enumeration",
	"readopted.phase":                                                                        "an enumeration",
	"redeploy_stop.session_id":                                                               "a watch session identifier, validated as one",
	"readopted.session_id":                                                                   "a watch session identifier, validated as one",
	"redeploy_stop.checks.waited_for":                                                        "a command the configuration declares",
	"readopted.checks.waited_for":                                                            "a command the configuration declares",
	"redeploy_stop.checks.cut_short":                                                         "a command the configuration declares",
	"readopted.checks.cut_short":                                                             "a command the configuration declares",
	"redeploy_stop.checks.could_not_run[]":                                                   "commands the configuration declares",
	"readopted.checks.could_not_run[]":                                                       "commands the configuration declares",
	"landed_before_restart.phase":                                                            "an enumeration",
	"landed_before_restart.session_id":                                                       "a watch session identifier, validated as one",
	"landed_before_restart.checks.waited_for":                                                "a command the configuration declares",
	"landed_before_restart.checks.cut_short":                                                 "a command the configuration declares",
	"landed_before_restart.checks.could_not_run[]":                                           "commands the configuration declares",
	"integration.target_branch":                                                              "a local branch name",
	"integration.source_commit":                                                              "a commit",
	"integration.target_commit":                                                              "a commit",
	"integration.previous_target_commit":                                                     "a commit",
	"integration.landed_with[].entry_id":                                                     "a merge queue entry id, checked by IntegrationRecorded",
	"integration.landed_with[].run_id":                                                       "a run id, checked by IntegrationRecorded",
	"integration.landed_with[].work_item_id":                                                 "a work item id, bounded and checked by IntegrationRecorded",
	"check_failure.local_promotion.landed_with[].entry_id":                                   "a merge queue entry id, checked by IntegrationRecorded",
	"check_failure.local_promotion.landed_with[].run_id":                                     "a run id, checked by IntegrationRecorded",
	"check_failure.local_promotion.landed_with[].work_item_id":                               "a work item id, bounded and checked by IntegrationRecorded",
	"repair_continuations[].superseded_check_failure.local_promotion.landed_with[].entry_id":     "a merge queue entry id, checked by IntegrationRecorded",
	"repair_continuations[].superseded_check_failure.local_promotion.landed_with[].run_id":       "a run id, checked by IntegrationRecorded",
	"repair_continuations[].superseded_check_failure.local_promotion.landed_with[].work_item_id": "a work item id, bounded and checked by IntegrationRecorded",
	"pull_request.remote":                                       "a remote name",
	"pull_request.branch":                                       "a local branch name",
	"pull_request.url":                                          "the forge's URL for the request",
	"pull_request.head_commit":                                  "matched against the commit pattern",
	"pull_request.feedback.through_ids[]":                       "matched against the feedback identifier pattern",
	"pull_request.feedback.read_through_ids[]":                  "matched against the feedback identifier pattern",
	"pull_request.feedback.acted[].id":                          "matched against the feedback identifier pattern",
	"pull_request.feedback.carried[].id":                        "matched against the feedback identifier pattern",
	"pull_request.wrote.ids[]":                                  "matched against the feedback identifier pattern",
	"pull_request.feedback.approvals[].id":                      "matched against the feedback identifier pattern",
	"pull_request.feedback.approvals[].kind":                    "an enumeration",
	"team_merge.pull_request.feedback.through_ids[]":            "matched against the feedback identifier pattern",
	"team_merge.pull_request.feedback.read_through_ids[]":       "matched against the feedback identifier pattern",
	"team_merge.pull_request.feedback.acted[].id":               "matched against the feedback identifier pattern",
	"team_merge.pull_request.feedback.carried[].id":             "matched against the feedback identifier pattern",
	"team_merge.repairs[].feedback_id":                          "matched against the feedback identifier pattern",
	"team_merge.repairs[].feedback.id":                          "matched against the feedback identifier pattern",
	"team_merge.repairs[].feedback.kind":                        "an enumeration",
	"team_merge.repairs[].work_item_id":                         "a tracker identifier the decision named for the run that landed it",
	"person_merge.repairs[].feedback_id":                        "matched against the feedback identifier pattern",
	"person_merge.repairs[].feedback.id":                        "matched against the feedback identifier pattern",
	"person_merge.repairs[].feedback.kind":                      "an enumeration",
	"person_merge.repairs[].work_item_id":                       "a tracker identifier the decision named for the run that published the change",
	"person_merge.repairs[].started_run":                        "validated against the run identifier pattern",
	"person_merge.superseded_by":                                "validated against the run identifier pattern",
	"selection.update_pull_request.run_id":                      "matched against the run id pattern",
	"selection.update_pull_request.branch":                      "a branch name the harness cut, bounded where the selection is validated",
	"selection.update_pull_request.head_commit":                 "matched against the commit pattern",
	"selection.environments.run_id":                             "matched against the run id pattern",
	"selection.environments.landed_commit":                      "matched against the commit pattern",
	"selection.environments.names[]":                            "an environment name the project declared, bounded where the selection is validated",
	"selection.start_decision":                                  "a start decision's key, checked and bounded where the selection is validated",
	"selection.rerun_of":                                        "matched against the run id pattern",
	"decided_stop.decision":                                     "an enumeration, refused by AskedStop.Validate unless it is the stop decision",
	"decided_stop.superseded_by":                                "a work item identifier, bounded by AskedStop.Validate",
	"stops[].requested.decision":                                "an enumeration, refused by AskedStop.Validate unless it is the stop decision",
	"stops[].requested.superseded_by":                           "a work item identifier, bounded by AskedStop.Validate",
	"stop_decisions[].id":                                       "matched against the decision identifier pattern",
	"stop_decisions[].stop.status":                              "an enumeration, copied from the stop it binds",
	"stop_decisions[].stop.step":                                "an enumeration, copied from the stop it binds",
	"stop_decisions[].decision":                                 "an enumeration, refused by RecordedStopDecision.Validate unless it answers a stop, or on the harness's closure the harness's own word, bounded there",
	"stop_decisions[].reason":                                   "the development manager's reasoning, refused past its bound by RecordedStopDecision.Validate, as on the item's triage record",
	"stop_decisions[].decided_by":                               "a role, bounded by RecordedStopDecision.Validate",
	"stop_decisions[].conversation":                             "a conversation identifier, bounded by RecordedStopDecision.Validate",
	"stop_decisions[].waits_on":                                 "a work item identifier, bounded by RecordedStopDecision.Validate",
	"stop_decisions[].escalated_to":                             "a role, refused by RecordedStopDecision.Validate unless triage escalates to it",
	"stop_decisions[].operator_reason":                          "an enumeration, refused by RecordedStopDecision.Validate off the operator's closed list",
	"stop_decisions[].credential.needs":                         "an enumeration, refused by ownership.CheckCredential",
	"stop_decisions[].credential.what":                          "the secret or account named, bounded by ownership.CheckCredential",
	"stop_decisions[].hand":                                     "an enumeration, refused by RecordedStopDecision.Validate off its closed set",
	"stop_decisions[].replaces.decision":                        "an enumeration, refused by TriageReplacement.validate unless it is a re-run",
	"stop_decisions[].replaces.decided_by":                      "who decided the replaced re-run, bounded by RecordedStopDecision.Validate",
	"stop_decisions[].replaces.allowance":                       "an enumeration, refused by TriageReplacement.validate",
	"stop_decisions[].superseded_by":                            "a work item identifier, bounded by RecordedStopDecision.Validate",
	"stop_decisions[].landed":                                   "a work item identifier, bounded by RecordedStopDecision.Validate",
	"team_merge.repairs[].started_run":                          "validated against the run identifier pattern",
	"team_merge.pull_request.feedback.approvals[].id":           "matched against the feedback identifier pattern",
	"team_merge.pull_request.feedback.approvals[].kind":         "an enumeration",
	"forge_feedback.head_commit":                                "matched against the commit pattern",
	"forge_feedback.items[].id":                                 "matched against the feedback identifier pattern",
	"forge_feedback.items[].kind":                               "an enumeration",
	"pull_request.state":                                        "the forge's state name",
	"pull_request.merge_method":                                 "an enumeration",
	"pull_request.merge_commit":                                 "a commit",
	"pull_request.forge_merge_commit":                           "matched against the commit pattern",
	"person_merge.merge_commit":                                 "matched against the commit pattern",
	"upstream_branch":                                           "a local branch name, validated",
	"team_merge.target_branch":                                  "a local branch name, matched against the recorded target branch",
	"team_merge.upstream_branch":                                "a local branch name",
	"team_conflict.target_branch":                               "a local branch name",
	"team_conflict.upstream_branch":                             "a local branch name",
	"team_conflict.team_commit":                                 "matched against the commit pattern",
	"team_conflict.merge":                                       "matched against the commit pattern",
	"team_merge.landing_commit":                                 "matched against the commit pattern",
	"team_merge.found_on":                                       "matched against the commit pattern",
	"merge_disagreement.target_branch":                          "a local branch name, validated",
	"merge_disagreement.commit":                                 "matched against the commit pattern",
	"merge_disagreement.merge_commit":                           "matched against the commit pattern",
	"merge_disagreement.target_tip":                             "matched against the commit pattern",
	"merge_disagreement.cause":                                  "an enumeration of one value",
	"merge_replacement.target_branch":                           "a local branch name, validated",
	"merge_replacement.run_id":                                  "the validated run whose change carried this run's work",
	"merge_replacement.work_item_id":                            "a work item identifier, checked as the merge queue checks one",
	"merge_replacement.commit":                                  "matched against the commit pattern",
	"pull_request.checks.head_commit":                           "matched against the commit pattern",
	"merge_drop.queued_checks.commit":                           "matched against the commit pattern",
	"pull_request.checks.untouched_rerun.head_commit":           "matched against the commit pattern",
	"pull_request.queue_rerun.head_commit":                      "matched against the commit pattern",
	"pull_request.checks.failing[].paths[]":                     "repository paths a check annotated, bounded in number",
	"pull_request.checks.failing[].on_change[]":                 "repository paths the change touched, bounded in number",
	"pull_request.target_red.target_branch":                     "a local branch name",
	"pull_request.target_red.head_commit":                       "matched against the commit pattern",
	"pull_request.target_red.checks[].work_item":                "a work item identifier",
	"routing.slot.origin":                                       "an enumeration",
	"routing.developer.role":                                    "an enumeration",
	"routing.developer.primary.provider":                        "a validated provider identifier",
	"reading_guard_wait.provider":                               "a validated provider identifier",
	"routing.developer.primary.adapter_version":                 "the compiled adapter's version",
	"routing.developer.primary.account_alias":                   "matched against the account alias pattern",
	"routing.developer.primary.model":                           "a model selector from the configuration",
	"routing.developer.primary.model_version":                   "a model version pin from the configuration",
	"routing.developer.primary.effort":                          "an effort level validated against the provider's levels",
	"routing.developer.primary.origins[].field":                 "the name of an endpoint field",
	"routing.developer.primary.origins[].origin":                "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.developer.alternate.provider":                      "a validated provider identifier",
	"routing.developer.alternate.adapter_version":               "the compiled adapter's version",
	"routing.developer.alternate.account_alias":                 "matched against the account alias pattern",
	"routing.developer.alternate.model":                         "a model selector from the configuration",
	"routing.developer.alternate.model_version":                 "a model version pin from the configuration",
	"routing.developer.alternate.effort":                        "an effort level validated against the provider's levels",
	"routing.developer.alternate.origins[].field":               "the name of an endpoint field",
	"routing.developer.alternate.origins[].origin":              "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.developer.fallback_origin":                         "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.developer.config_revision":                         "matched against the configuration revision pattern",
	"routing.developer.source":                                  "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.developer.origin":                                  "an enumeration",
	"routing.developer.digest":                                  "a digest checked against the snapshot's contents",
	"routing.reviewer.role":                                     "an enumeration",
	"routing.reviewer.primary.provider":                         "a validated provider identifier",
	"routing.reviewer.primary.adapter_version":                  "the compiled adapter's version",
	"routing.reviewer.primary.account_alias":                    "matched against the account alias pattern",
	"routing.reviewer.primary.model":                            "a model selector from the configuration",
	"routing.reviewer.primary.model_version":                    "a model version pin from the configuration",
	"routing.reviewer.primary.effort":                           "an effort level validated against the provider's levels",
	"routing.reviewer.primary.origins[].field":                  "the name of an endpoint field",
	"routing.reviewer.primary.origins[].origin":                 "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.reviewer.alternate.provider":                       "a validated provider identifier",
	"routing.reviewer.alternate.adapter_version":                "the compiled adapter's version",
	"routing.reviewer.alternate.account_alias":                  "matched against the account alias pattern",
	"routing.reviewer.alternate.model":                          "a model selector from the configuration",
	"routing.reviewer.alternate.model_version":                  "a model version pin from the configuration",
	"routing.reviewer.alternate.effort":                         "an effort level validated against the provider's levels",
	"routing.reviewer.alternate.origins[].field":                "the name of an endpoint field",
	"routing.reviewer.alternate.origins[].origin":               "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.reviewer.fallback_origin":                          "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.reviewer.config_revision":                          "matched against the configuration revision pattern",
	"routing.reviewer.source":                                   "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.reviewer.origin":                                   "an enumeration",
	"routing.reviewer.digest":                                   "a digest checked against the snapshot's contents",
	"routing.reconfigurations[].role":                           "an enumeration",
	"routing.reconfigurations[].from_digest":                    "a snapshot digest",
	"routing.reconfigurations[].to_digest":                      "a snapshot digest",
	"routing.reconfigurations[].from_config_revision":           "matched against the configuration revision pattern",
	"routing.reconfigurations[].to_config_revision":             "matched against the configuration revision pattern",
	"routing.operations[].id":                                   "matched against the routing identity pattern",
	"routing.operations[].kind":                                 "an enumeration",
	"routing.operations[].role":                                 "an enumeration",
	"routing.operations[].snapshot_digest":                      "a snapshot digest",
	"routing.operations[].candidate":                            "matched against the commit pattern",
	"routing.operations[].selected":                             "an enumeration",
	"routing.operations[].waiting.endpoint":                     "an enumeration",
	"routing.operations[].switch.id":                            "matched against the routing identity pattern",
	"routing.operations[].switch.source_attempt":                "matched against the routing identity pattern",
	"routing.operations[].switch.destination_attempt":           "matched against the routing identity pattern",
	"routing.operations[].switch.from":                          "an enumeration",
	"routing.operations[].switch.to":                            "an enumeration",
	"routing.operations[].switch.trigger":                       "an enumeration",
	"routing.operations[].switch.progress":                      "an enumeration",
	"routing.operations[].switch.config_revision":               "matched against the configuration revision pattern",
	"routing.operations[].switch.steps[].progress":              "an enumeration",
	"routing.operations[].attempts[].id":                        "matched against the routing identity pattern",
	"routing.operations[].attempts[].predecessor":               "matched against the routing identity pattern",
	"routing.operations[].attempts[].choice":                    "an enumeration",
	"routing.operations[].attempts[].mode":                      "an enumeration",
	"routing.operations[].attempts[].state":                     "an enumeration",
	"routing.operations[].attempts[].ended.termination":         "an enumeration",
	"routing.operations[].attempts[].endpoint.provider":         "a validated provider identifier",
	"routing.operations[].attempts[].endpoint.adapter_version":  "the compiled adapter's version",
	"routing.operations[].attempts[].endpoint.account_alias":    "matched against the account alias pattern",
	"routing.operations[].attempts[].endpoint.model":            "a model selector from the configuration",
	"routing.operations[].attempts[].endpoint.model_version":    "a model version pin from the configuration",
	"routing.operations[].attempts[].endpoint.effort":           "an effort level validated against the provider's levels",
	"routing.operations[].attempts[].endpoint.origins[].field":  "the name of an endpoint field",
	"routing.operations[].attempts[].endpoint.origins[].origin": "a configuration key and the file it was read from, bounded where the snapshot is validated",
	"routing.operations[].attempts[].session.session_id":        "the provider's session identifier",
	"routing.operations[].attempts[].session.provider":          "a validated provider identifier",
	"routing.operations[].attempts[].session.account_alias":     "an account alias the adapter reported",
	"routing.operations[].attempts[].session.model":             "a model selector",
	"routing.operations[].reconciling.attempt":                  "matched against the routing identity pattern",
	"routing.operations[].effects[].key":                        "matched against the routing reference pattern",
	"routing.operations[].effects[].kind":                       "matched against the routing reference pattern",
	"routing.operations[].effects[].attempt":                    "an attempt of the operation, checked when the effect is recorded",
	"routing.operations[].effects[].state":                      "an enumeration",
	"routing.operations[].attempts[].usage[]":                   "matched against the routing reference pattern",
	"routing.operations[].attempts[].execution.machine":         "matched against the machine identifier pattern",
	"routing.operations[].attempts[].unreleased[].machine":      "matched against the machine identifier pattern",
	"routing.operations[].attempts[].execution.host":            "the host name, bounded where the execution is validated",
	"routing.operations[].attempts[].execution.boot":            "the operating system's boot identifier, bounded where the execution is validated",
	"routing.operations[].attempts[].execution.launcher":        "the launcher generation, bounded where the execution is validated",
	"routing.operations[].attempts[].execution.hold":            "checked against the attempt's hold name",
	"routing.operations[].attempts[].execution.hold_file":       "a random mark, bounded where the execution is validated",
	"routing.operations[].attempts[].unreleased[].host":         "the host name, bounded where the execution is validated",
	"routing.operations[].attempts[].unreleased[].boot":         "the operating system's boot identifier, bounded where the execution is validated",
	"routing.operations[].attempts[].unreleased[].launcher":     "the launcher generation, bounded where the execution is validated",
	"routing.operations[].attempts[].unreleased[].hold":         "checked against the attempt's hold name",
	"routing.operations[].attempts[].unreleased[].hold_file":    "a random mark, bounded where the execution is validated",

	// A document review made a second time on the cheaper model.
	"review_comparisons[].head_commit":       "a commit hash",
	"review_comparisons[].deciding_model":    "a model selector from the configuration",
	"review_comparisons[].deciding_decision": "a review decision from the fixed vocabulary",
	"review_comparisons[].cheaper_model":     "a model selector from the configuration",
	"review_comparisons[].cheaper_decision":  "a review decision from the fixed vocabulary",
	"review_comparisons[].sessions[]":        "a provider session id",
}

var timeType = reflect.TypeOf(time.Time{})

// walkRecord calls visit with every string in value and its place in the
// record, descending through every nested record, pointer, and list. It reports
// through t any field of a kind it cannot see strings inside — a map, an
// interface, an array, an unexported field — because a string there would be one
// this test could not classify, which is the omission it exists to rule out.
func walkRecord(t *testing.T, value reflect.Value, key string, visit func(key string, text *string)) {
	t.Helper()
	switch value.Kind() {
	case reflect.String:
		visit(key, (*string)(value.Addr().UnsafePointer()))
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
	case reflect.Pointer:
		if !value.IsNil() {
			walkRecord(t, value.Elem(), key, visit)
		}
	case reflect.Slice:
		for index := 0; index < value.Len(); index++ {
			walkRecord(t, value.Index(index), key+"[]", visit)
		}
	case reflect.Struct:
		if value.Type() == timeType {
			return
		}
		for index := 0; index < value.NumField(); index++ {
			field := value.Type().Field(index)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			// A field the record never carries holds nothing written to it, so there
			// is no recorded string in it to bound. State.UnknownValues is the one.
			if name == "-" && key == "" && field.Name == "UnknownValues" {
				continue
			}
			if name == "" || name == "-" {
				t.Errorf("%s.%s carries no JSON name, so this test cannot say where it is in the record", key, field.Name)
				continue
			}
			if !field.IsExported() {
				t.Errorf("%s.%s is unexported, so this test cannot see strings inside it", key, field.Name)
				continue
			}
			place := name
			if key != "" {
				place = key + "." + name
			}
			walkRecord(t, value.Field(index), place, visit)
		}
	default:
		t.Errorf("%s is a %s, a kind of field this test cannot see strings inside; teach walkRecord it or make it a kind it knows", key, value.Kind())
	}
}

// populated fills value so that every nested record is present and every list
// holds one element, and every string holds a short piece of text: the record
// with every string it can carry actually there, which is what the walk and the
// bound are both asked about. A record that holds one of its own kind — the
// license a pinned file is brought in with — is filled one level down and left
// empty below that, which is as deep as Validate lets one go.
func populated(value reflect.Value) {
	populatedWithin(value, map[reflect.Type]int{})
}

func populatedWithin(value reflect.Value, within map[reflect.Type]int) {
	switch value.Kind() {
	case reflect.String:
		value.SetString("x")
	case reflect.Pointer:
		if within[value.Type().Elem()] >= 2 {
			return
		}
		value.Set(reflect.New(value.Type().Elem()))
		populatedWithin(value.Elem(), within)
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		populatedWithin(value.Index(0), within)
	case reflect.Struct:
		if value.Type() == timeType {
			return
		}
		within[value.Type()]++
		defer func() { within[value.Type()]-- }()
		for index := 0; index < value.NumField(); index++ {
			if value.Type().Field(index).IsExported() {
				populatedWithin(value.Field(index), within)
			}
		}
	}
}

func populatedState() *State {
	var state State
	populated(reflect.ValueOf(&state).Elem())
	return &state
}

// Every string in the run record is either free text held to a bound or a
// structured value, and the test says which by walking the record rather than
// by naming the fields somebody remembered — through every nested record and
// list, so a string inside a refused amendment or a retry is asked about exactly
// as one on the record itself. Three work items bounded three fields one at a
// time, and each moved the unbounded case onto the next field nobody had
// listed; a string added to the record now fails here, at whatever depth, until
// it is bounded in State.recordedTexts or listed above as structured, and a kind
// of field the walk cannot see into fails here too.
func TestEveryStringInTheRunRecordIsBoundedOrStructured(t *testing.T) {
	t.Parallel()

	state := populatedState()
	bounded := make(map[*string]recordedText)
	boundedKeys := make(map[string]bool)
	for _, field := range state.recordedTexts() {
		if _, repeated := bounded[field.text]; repeated {
			t.Errorf("%s is bounded twice", field.path)
		}
		bounded[field.text] = field
		boundedKeys[field.key] = true
		if field.limit <= len(field.cutNote) {
			t.Errorf("%s is bounded to %d bytes, which its own cut note does not fit in", field.key, field.limit)
		}
	}

	seen := make(map[string]bool)
	walkRecord(t, reflect.ValueOf(state).Elem(), "", func(key string, text *string) {
		seen[key] = true
		recorded, isBounded := bounded[text]
		_, isStructured := structuredStrings[key]
		switch {
		case isBounded && recorded.key != key:
			// The entry has to bound the string it names, or the list is bounding
			// one string under another's name.
			t.Errorf("recordedTexts names %s but bounds %s", recorded.key, key)
		case isBounded && isStructured:
			t.Errorf("%s is both bounded and listed as structured; it is one or the other", key)
		case !isBounded && !isStructured:
			t.Errorf("%s is a string in the run record that is neither bounded in State.recordedTexts nor listed as structured", key)
		}
	})
	for key := range boundedKeys {
		if !seen[key] {
			t.Errorf("recordedTexts names %s, which is not a string in the run record", key)
		}
	}
	for key := range structuredStrings {
		if !seen[key] {
			t.Errorf("structuredStrings names %s, which is not a string in the run record", key)
		}
	}
}

// Each bounded string, nested ones included, is bounded where the rule has to
// hold: over its bound the record fails validation, and cut the record is
// exactly as valid as it was before, with the string still saying what it began
// with and that it was cut. It is asked of a record with every nested record
// present, so a bound that does not fit the nested record's own Validate —
// which would leave the store refusing what it had just cut — fails here.
func TestEveryBoundedStringIsRefusedOverItsBoundAndValidOnceCut(t *testing.T) {
	t.Parallel()

	baseline := errorText(populatedState().Validate())
	for index, field := range populatedState().recordedTexts() {
		t.Run(field.path, func(t *testing.T) {
			t.Parallel()

			state := populatedState()
			text := state.recordedTexts()[index].text
			const head = "what the record has to keep: "
			*text = head + strings.Repeat("x", field.limit)
			if errorText(state.Validate()) == baseline {
				t.Fatalf("an over-long %s does not fail validation", field.path)
			}
			state.boundRecordedTexts()
			if got := errorText(state.Validate()); got != baseline {
				t.Fatalf("a cut %s still fails validation: %s", field.path, strings.TrimPrefix(got, baseline))
			}
			assertCut(t, "cut", *text, field, head)
		})
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// A record handed to the store is not the store's to rewrite: cutting a nested
// string in place would rewrite the caller's copy through the pointer the two
// share.
func TestSavingAnOverlongNestedStringLeavesTheCallersRecordAlone(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	state := testState(t, StatusRunning)
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	long := "the connection was reset: " + strings.Repeat("x", MaxRetryFailureBytes)
	state.Retries = []Retry{{Boundary: "developer", Attempt: 1, At: time.Now().UTC(), Failure: long}}
	if err := store.Save(state); err != nil {
		t.Fatalf("Save() over-long retry failure error = %v, want it cut rather than refused", err)
	}
	if state.Retries[0].Failure != long {
		t.Fatalf("Save() rewrote the caller's retry failure to %d bytes", len(state.Retries[0].Failure))
	}
	loaded, err := store.Load(state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got := loaded.Retries[0].Failure; len(got) > MaxRetryFailureBytes || !strings.HasPrefix(got, "the connection was reset: ") {
		t.Fatalf("the saved retry failure was not cut to its bound: %d bytes", len(got))
	}
}

// And each bounded string on the record itself is bounded through the store in
// both directions: it is cut on the way in rather than the record refused, and a
// record written before the bound existed still loads, with the string cut and
// saying so.
func TestEveryBoundedFieldIsCutOnWriteAndToleratedOnRead(t *testing.T) {
	t.Parallel()

	var probe State
	for _, field := range probe.recordedTexts() {
		t.Run(field.key, func(t *testing.T) {
			t.Parallel()

			store := newTestStore(t)
			state := validStateCarrying(t, field.key)
			if err := store.Create(state); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			const head = "what the record has to keep: "
			long := head + strings.Repeat("x", field.limit)
			text := func(s *State) *string {
				for _, candidate := range s.recordedTexts() {
					if candidate.key == field.key {
						return candidate.text
					}
				}
				t.Fatalf("%s is not among the recorded texts", field.key)
				return nil
			}

			*text(&state) = long
			if err := state.Validate(); err == nil || !strings.Contains(err.Error(), field.key+" is ") {
				t.Fatalf("Validate() over-long %s error = %v, want it named", field.key, err)
			}

			if err := store.Save(state); err != nil {
				t.Fatalf("Save() over-long %s error = %v, want it cut rather than refused", field.key, err)
			}
			saved, err := store.Load(state.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			assertCut(t, "saved", *text(&saved), field, head)

			// What a harness writing before the bound left on disk. It goes to the
			// file directly because every write the store offers cuts it.
			path, err := store.statePath(state.RunID)
			if err != nil {
				t.Fatalf("statePath() error = %v", err)
			}
			encoded, err := json.Marshal(state)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			if err := os.WriteFile(path, encoded, 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
			historical, err := store.Load(state.RunID)
			if err != nil {
				t.Fatalf("Load() pre-bound record error = %v", err)
			}
			assertCut(t, "historical", *text(&historical), field, head)
		})
	}
}

func assertCut(t *testing.T, which, got string, field recordedText, head string) {
	t.Helper()
	if len(got) > field.limit {
		t.Fatalf("%s %s is %d bytes, over its %d byte bound", which, field.path, len(got), field.limit)
	}
	if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, field.cutNote) {
		t.Fatalf("%s %s lost its head or did not say it was cut: %q", which, field.path, got)
	}
}

// validStateCarrying is a record on which the named field may be set at all,
// since a few of them are only coherent beside another.
func validStateCarrying(t *testing.T, key string) State {
	t.Helper()
	state := testState(t, StatusRunning)
	switch key {
	case "workflow_divergence":
		state.WorkflowInstanceID = "instance-1"
	case "landing_impediment_problem", "landing_left_open":
		state.LandingOutcome = LandingEvidence
		state.LandingReason = "the work is not doable yet"
	case "preserved_work_note_undeliverable":
		swept := state.UpdatedAt
		state.Integration = nil
		state.WorktreeRemoved = true
		state.WorktreeSweptAt = &swept
		state.PreservedWorkRef = "refs/yoyodyne/preserved-work/" + state.RunID
	}
	return state
}
