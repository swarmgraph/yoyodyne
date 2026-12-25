package ownership

import (
	"path"
	"strings"
)

// A section of the project's configuration as a protected file.
//
// A grant of the configuration file lets a developer run change the settings in
// it, so naming the file is not, on its own, naming something only a person may
// change. One section of it is the exception: every role's write to `intake` is
// refused whatever a work item grants (scheduled-message-intake, section 1, and
// internal/protectedpath/intake.go), so a step asking the operator to change
// that section is a step only he can take. The ownership design counts it under
// "protected-file" for that reason.
//
// These lists are kept here rather than read from the configuration package,
// which imports this one. Tests compare them with the configuration's own keys
// (internal/config) and with the protected-path check's (persononly_test.go),
// so neither can drift from what they name.

// ConfigurationFiles are the repository-relative files a project's
// configuration is read from, in slash form.
var ConfigurationFiles = []string{".yoyodyne/config.yaml", ".yoyodyne.yaml"}

// PersonOnlyConfigurationSections are the top-level configuration sections
// every role's write refuses, whatever a work item grants.
var PersonOnlyConfigurationSections = []string{"intake"}

// ConfigurationSections is every top-level key of the project's configuration,
// which is what a step can name as a section of it.
var ConfigurationSections = []string{
	"version", "extends", "product", "execution", "triage", "exchange", "conversation",
	"research", "outside_files", "review_limits", "work_items", "mcp", "intake", "documents", "release",
	"review_threads", "intent", "team", "approvals", "checks", "landing_checks",
	"document_checks", "main_checks", "main_forge_checks", "merge_queue_checks",
	"merge_queue_race_check", "path_checks", "install", "environments", "failing_tests",
	"agents", "accounts", "operators", "providers", "codex", "claude_code", "slack",
	"services", "recurring_tasks",
}

// isConfigurationFile reports whether a repository-relative path is the
// project's configuration file.
func isConfigurationFile(named string) bool {
	clean := path.Clean(strings.ReplaceAll(named, "\\", "/"))
	for _, file := range ConfigurationFiles {
		if clean == file {
			return true
		}
	}
	return false
}

// personOnlySection reports whether every role's write to a configuration
// section is refused.
func personOnlySection(section string) bool {
	for _, candidate := range PersonOnlyConfigurationSections {
		if section == candidate {
			return true
		}
	}
	return false
}

func knownSection(word string) bool {
	for _, candidate := range ConfigurationSections {
		if word == candidate {
			return true
		}
	}
	return false
}

// NamedSections is every top-level configuration section a step names, in the
// order named. A section is named by a dotted key that starts with it, such as
// intake.queries.slack-bugs.fields, or by its key followed by the word
// "section", such as "the intake section". A key standing alone is ordinary
// prose, because most keys are ordinary words ("checks", "install"), so it
// names nothing.
func NamedSections(step string) []string {
	var sections []string
	words := strings.Fields(step)
	for index, raw := range words {
		word := strings.TrimLeft(raw, "\"'`([{<")
		word = strings.TrimRight(word, "\"'`)]}>,;:.!?")
		if word == "" || strings.ContainsAny(word, "/\\") {
			continue
		}
		key, rest, dotted := strings.Cut(word, ".")
		switch {
		case dotted && rest != "" && knownSection(key):
		case !dotted && knownSection(key) && index+1 < len(words) &&
			strings.HasPrefix(strings.ToLower(strings.TrimLeft(words[index+1], "\"'`")), "section"):
		default:
			continue
		}
		if !containsString(sections, key) {
			sections = append(sections, key)
		}
	}
	return sections
}

func containsString(values []string, value string) bool {
	for _, existing := range values {
		if existing == value {
			return true
		}
	}
	return false
}
