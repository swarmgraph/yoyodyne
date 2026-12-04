package claudecodetest

import (
	"encoding/json"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// ReadingCheckVersion is the version a fake CLI names when it answers the
// check made before a reviewer or an architect reading its checkout starts.
const ReadingCheckVersion = "2.1.332"

// IsReadingGuardCheck reports the check the adapter makes before a reading
// session starts: a launch in the reading sessions' permission mode that
// writes no session. No reading session's own launch passes
// --no-session-persistence, and a developer's checks run in another mode.
func IsReadingGuardCheck(command execution.Command) bool {
	mode := slices.Index(command.Args, "--permission-mode")
	return mode >= 0 && mode+1 < len(command.Args) && command.Args[mode+1] == "manual" &&
		slices.Contains(command.Args, "--no-session-persistence")
}

// AnswerReadingGuardCheck is what a CLI that runs the reading guard answers
// the check: its version, and the hook its --settings carry listed as one it
// will run. disabled lists that hook marked turned off instead, as a CLI
// started under --safe-mode does.
func AnswerReadingGuardCheck(command execution.Command, disabled bool) execution.ProcessResult {
	var settings struct {
		Hooks struct {
			PreToolUse []struct {
				Matcher string `json:"matcher"`
				Hooks   []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if index := slices.Index(command.Args, "--settings"); index >= 0 && index+1 < len(command.Args) {
		_ = json.Unmarshal([]byte(command.Args[index+1]), &settings)
	}
	var hooks []map[string]any
	for _, entry := range settings.Hooks.PreToolUse {
		for _, hook := range entry.Hooks {
			listed := map[string]any{"event": "PreToolUse", "matcher": entry.Matcher, "source": "flagSettings", "type": "command", "commandText": hook.Command}
			if disabled {
				listed["disabled"] = true
			}
			hooks = append(hooks, listed)
		}
	}
	line := func(id string, response any) string {
		encoded, _ := json.Marshal(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": id, "response": response}})
		return string(encoded) + "\n"
	}
	stdout := line("initialize", map[string]any{"claude_code_version": ReadingCheckVersion}) +
		line("hooks", map[string]any{"hooks": hooks, "policy": map[string]any{"allDisabled": false}})
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stdout}
}
