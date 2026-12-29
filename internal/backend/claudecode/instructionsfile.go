package claudecode

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// Giving a session its instructions in a file rather than as an argument.
//
// Linux refuses to start a program given a single argument of 131,072 bytes or
// more, and a role's instructions grow with its tools and with the project's
// product documents, so no size they are held to would fit every project. The
// rule is build piece 3 of docs/designs/provider-adapters-and-endpoints.md: a
// session that has instructions is given them in a file, whatever their size
// and whatever the system, and never as an argument.

// instructionsFileFlag names the file whose text Claude Code adds to the end of
// its own system prompt.
const instructionsFileFlag = "--append-system-prompt-file"

// instructionsFileName is the file inside the folder made for one session.
const instructionsFileName = "instructions.md"

// writeInstructionsFile writes a session's instructions, byte for byte, to a
// file only its owner can read, in a new folder only its owner can open, in the
// system's temporary folder. remove takes the folder away again, and is called
// once the session has ended. One that could not be removed is in the same
// place as one a killed harness left: nothing reads it again, and the system
// clears it with its other temporary files.
func writeInstructionsFile(request backend.RunRequest, instructions string) (path string, remove func(), err error) {
	refused := func(err error) (string, func(), error) {
		session := string(request.Role) + " session"
		if request.MessageReader {
			session = "session that reads a message"
		}
		return "", nil, fmt.Errorf("the %s was not started, because the file that gives Claude Code its instructions could not be written in the temporary folder %s: %w", session, os.TempDir(), err)
	}
	temporary, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return refused(err)
	}
	root, err := repowrite.OpenPinnedRoot(temporary)
	if err != nil {
		return refused(err)
	}
	defer root.Close()
	name := "yoyodyne-claude-instructions-" + rand.Text()
	folder, err := root.CreateDirectory(name)
	if err != nil {
		return refused(err)
	}
	defer folder.Close()
	remove = func() {
		root, err := repowrite.OpenPinnedRoot(temporary)
		if err != nil {
			return
		}
		defer root.Close()
		_ = root.RemoveAll(name)
	}
	if err := folder.WriteFile(instructionsFileName, []byte(instructions), 0o600, true); err != nil {
		remove()
		return refused(err)
	}
	// The path is what Claude Code is given, so it has to still name the folder
	// that was written.
	if err := folder.Unchanged(); err != nil {
		remove()
		return refused(err)
	}
	return filepath.Join(folder.Path(), instructionsFileName), remove, nil
}
