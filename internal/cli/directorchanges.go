package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// directorChangesLock is the lock every writer of the change records holds
// while it reads what each factory made of a request and records it, so two
// readers at once never file the same further report twice.
const directorChangesLock = director.DirectoryName + "/" + director.ChangesDirectory + ".lock"

// directorChanges lists every open change that spans products, with each
// part's state read live from its factory, and records on the change what
// each factory's Lead Product Manager made of the request for its part
// (docs/designs/director.md, sections 6 and 7).
func directorChanges(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director changes", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director changes does not accept positional arguments")
		return 2
	}
	reader, err := directorReaderFor("yoyo director changes")
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	listing, err := reader.Projects(ctx)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	shown, err := followChanges(ctx, reader, listing.Home)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, shown)
	}
	fmt.Fprint(stdout, shown.Render(time.Local))
	return 0
}

// followChanges reads every open change under the lock, follows each, and
// saves each one whose record changed.
func followChanges(ctx context.Context, reader director.Reader, home string) (director.ChangesReport, error) {
	root, err := repowrite.NewRoot(home)
	if err != nil {
		return director.ChangesReport{}, err
	}
	file, err := root.OpenAppend(directorChangesLock, 0o600, 0o700)
	if err != nil {
		return director.ChangesReport{}, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, runstate.StateLockWait)
	release, err := runstate.LockFile(waitCtx, file)
	cancel()
	if err != nil {
		return director.ChangesReport{}, fmt.Errorf("the director's change records are being written by another command: %w", err)
	}
	defer release()
	changes, err := director.LoadChanges(home)
	if err != nil {
		return director.ChangesReport{}, err
	}
	shown := director.ChangesReport{Changes: []director.ShownChange{}}
	for _, change := range changes {
		if !change.Open() {
			continue
		}
		states, changed := reader.Follow(ctx, &change)
		entry := director.ShownChange{Change: change, Parts: states}
		if changed {
			if err := director.SaveChange(home, change); err != nil {
				entry.Unsaved = err.Error()
			}
		}
		shown.Changes = append(shown.Changes, entry)
	}
	return shown, nil
}
