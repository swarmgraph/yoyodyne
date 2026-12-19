package backend

// The message reader's launch (docs/designs/scheduled-message-intake.md,
// section 3).
//
// The message reader is a session the harness starts, not one of the six
// roles. It reads one message a scheduled intake query returned, beside the
// rules the query names, and answers with one block. It is given no tools, no
// MCP servers, no resumed session, no memory, no persona and none of the
// skills or instruction files a project names for its roles, and it is
// started in an empty folder the caller made for that one reading.
//
// So a request for it carries nothing a role's request could widen it with:
// MessageReaderProblem refuses one naming a role, a narrower tool access, a tool list,
// sub-agents, a session to resume, a checkout to read, a scratch folder or a
// repository. An adapter that can make the launch says so on its descriptor
// (Descriptor.MessageReader); one that cannot refuses every such request, and
// a query naming its provider is refused when the configuration loads.

import (
	"errors"
	"strings"
)

// MessageReaderMarker is what a message reader's process carries in place of a
// role, in the variable a role's process carries its role in
// (execution.AgentRoleVariable), so the verbs that only a person may run
// refuse it as they refuse any agent's.
const MessageReaderMarker = "message-reader"

// MessageReaderProblem says what a message reader's request carries that the
// reader may not be given, and is nil for one that carries none of it.
func MessageReaderProblem(request RunRequest) error {
	if !request.MessageReader {
		return errors.New("the request is not for the message reader")
	}
	var problems []string
	if request.Role != "" {
		problems = append(problems, "a role ("+string(request.Role)+")")
	}
	if request.Posture != "" {
		problems = append(problems, "a narrower tool access")
	}
	if request.AllowedTools != nil {
		problems = append(problems, "a tool list")
	}
	if request.Subagents != nil {
		problems = append(problems, "sub-agents")
	}
	if strings.TrimSpace(request.SessionID) != "" {
		problems = append(problems, "a session to resume")
	}
	if strings.TrimSpace(request.ReadCheckout) != "" {
		problems = append(problems, "a checkout to read")
	}
	if strings.TrimSpace(request.ScratchDirectory) != "" {
		problems = append(problems, "a scratch folder")
	}
	if strings.TrimSpace(request.RepositoryRoot) != "" {
		problems = append(problems, "a repository")
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New("the message reader is started with nothing but its instructions and one message, and this request also names " + strings.Join(problems, ", "))
}
