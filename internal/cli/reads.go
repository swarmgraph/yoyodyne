package cli

import (
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode"
)

// runReads is `yoyo reads guard <checkout>`, the guard a reviewer's session,
// and an architect's reading its clean checkout, run before every Read, Glob,
// Grep and Bash call. It reads the call from stdin as Claude Code's PreToolUse
// hook hands it over and exits 2, with the reason on stderr, to refuse it
// (claudecode.GuardReadingTool). Nothing but the hook is meant to run it.
func runReads(args []string, stdin io.Reader, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "guard" {
		printReadsUsage(stderr)
		return 2
	}
	return claudecode.GuardReadingTool(args[1], stdin, stderr)
}

func printReadsUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo reads guard <checkout>

Decide one tool call a reviewer's session, or an architect's reading its clean
checkout, is about to make. The call is read from stdin as Claude Code hands it
to the session's hook. It is let through, with exit status 0, only if it is one
of Git's read-only commands, or a file read or search, that reaches nothing
outside <checkout>; anything else exits 2 with the reason. The harness puts this
in front of every such session; nothing else is meant to run it.`)
}
