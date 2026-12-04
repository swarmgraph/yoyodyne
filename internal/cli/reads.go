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
		fmt.Fprintln(stderr, "Usage: yoyo reads guard <checkout>   (run by a reading session's hook, with the tool call on stdin)")
		return 2
	}
	return claudecode.GuardReadingTool(args[1], stdin, stderr)
}
