package claudecodetest

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// InstructionsFile is the file a launch gives Claude Code its instructions in,
// as it was found while the launch was running.
type InstructionsFile struct {
	Path string
	Text string
	// Mode and FolderMode are the permissions of the file and of the folder it
	// is in.
	Mode       fs.FileMode
	FolderMode fs.FileMode
}

// ReadInstructions reads the instructions file a launch names, for a fake CLI
// to call from its Run: the file is removed when the invocation ends. found is
// false for a launch given no instructions.
func ReadInstructions(command execution.Command) (given InstructionsFile, found bool, err error) {
	index := slices.Index(command.Args, "--append-system-prompt-file")
	if index < 0 {
		return InstructionsFile{}, false, nil
	}
	if index+1 >= len(command.Args) {
		return InstructionsFile{}, false, fmt.Errorf("--append-system-prompt-file names no file")
	}
	path := command.Args[index+1]
	text, err := os.ReadFile(path)
	if err != nil {
		return InstructionsFile{}, false, err
	}
	file, err := os.Lstat(path)
	if err != nil {
		return InstructionsFile{}, false, err
	}
	folder, err := os.Lstat(filepath.Dir(path))
	if err != nil {
		return InstructionsFile{}, false, err
	}
	return InstructionsFile{Path: path, Text: string(text), Mode: file.Mode(), FolderMode: folder.Mode()}, true, nil
}
