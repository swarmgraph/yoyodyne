package doclink

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"strconv"
	"strings"
)

// CheckDocumentAtCommit reports the links one document makes that would resolve
// to nothing once it is filed at document in the repository as commit holds it,
// rather than as any checkout holds it now. It is CheckDocument read from Git's
// own copy of a branch: a document held until a work item closes is checked
// again here when its hold lifts, against the target branch the item's change
// landed on, because the checkout it was written from may not have caught up
// with that branch yet (docs/designs/document-landing-route.md, rule 8).
//
// What is there is what the commit's tree lists, files and the folders above
// them; the headings a fragment may name are read from the commit's Markdown
// documents, outside the trees the walk of a checkout skips, with content
// standing in for whatever document holds at the commit. Paths in code
// formatting are checked against the same tree.
func CheckDocumentAtCommit(ctx context.Context, root, commit, document, content string) ([]Problem, error) {
	commit = strings.TrimSpace(commit)
	if commit == "" || strings.HasPrefix(commit, "-") || strings.ContainsAny(commit, " \t\r\n\x00") {
		return nil, fmt.Errorf("%q is not a commit to check links against", commit)
	}
	tree, err := treeAt(ctx, root, commit)
	if err != nil {
		return nil, err
	}
	var wanted []treeBlob
	for _, blob := range tree.blobs {
		if blob.name == "go.mod" || (blob.document && blob.name != document) {
			wanted = append(wanted, blob)
		}
	}
	contents, err := readBlobs(ctx, root, wanted)
	if err != nil {
		return nil, err
	}
	headings := make(map[string]map[string]bool, len(wanted)+1)
	home := ""
	for _, blob := range wanted {
		if blob.name == "go.mod" {
			home = forgeHomeIn(contents[blob.object])
		}
		if blob.document && blob.name != document {
			headings[blob.name] = anchorsIn(contents[blob.object])
		}
	}
	headings[document] = anchorsIn(content)
	carried := &carriedFiles{root: root, files: tree.files, folders: tree.folders}
	return problemsWith(carried.has, home, document, content, headings, carried), nil
}

// commitTree is what one commit's tree lists.
type commitTree struct {
	files   map[string]bool
	folders map[string]bool
	// blobs are the regular files whose content the check may read: the
	// Markdown documents and go.mod.
	blobs []treeBlob
}

type treeBlob struct {
	name     string
	object   string
	size     int64
	document bool
}

// treeAt lists every entry of commit's tree. A submodule is listed as a folder,
// because on disk it is one.
func treeAt(ctx context.Context, root, commit string) (commitTree, error) {
	listed, err := exec.CommandContext(ctx, "git", "-C", root, "ls-tree", "-r", "-z", "--long", "--full-tree", commit+"^{tree}").Output()
	if err != nil {
		return commitTree{}, fmt.Errorf("list what %s holds: %w", commit, gitFailure(err))
	}
	tree := commitTree{files: map[string]bool{}, folders: map[string]bool{}}
	for _, entry := range strings.Split(string(listed), "\x00") {
		if entry == "" {
			continue
		}
		// The entry is "<mode> <type> <object> <size>\t<path>".
		meta, name, found := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) != 4 {
			return commitTree{}, fmt.Errorf("list what %s holds: unreadable entry %q", commit, entry)
		}
		for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
			tree.folders[folder] = true
		}
		if fields[1] == "commit" {
			tree.folders[name] = true
			continue
		}
		tree.files[name] = true
		if fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
			continue
		}
		document := strings.EqualFold(path.Ext(name), ".md") && !inSkippedDirectory(name)
		if !document && name != "go.mod" {
			continue
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			return commitTree{}, fmt.Errorf("list what %s holds: size of %s: %w", commit, name, err)
		}
		if size > MaxFileBytes {
			return commitTree{}, fmt.Errorf("read %s at %s: it is %d bytes, limit is %d", name, commit, size, MaxFileBytes)
		}
		tree.blobs = append(tree.blobs, treeBlob{name: name, object: fields[2], size: size, document: document})
	}
	return tree, nil
}

// inSkippedDirectory reports a path under one of the folders the walk of a
// checkout skips (skippedDirectories), at any depth, as walkFor does.
func inSkippedDirectory(name string) bool {
	segments := strings.Split(name, "/")
	for _, segment := range segments[:len(segments)-1] {
		if skippedDirectories[segment] {
			return true
		}
	}
	return false
}

// readBlobs reads every blob named in one Git process, keyed by object.
func readBlobs(ctx context.Context, root string, blobs []treeBlob) (map[string]string, error) {
	contents := make(map[string]string, len(blobs))
	if len(blobs) == 0 {
		return contents, nil
	}
	var request bytes.Buffer
	for _, blob := range blobs {
		request.WriteString(blob.object + "\n")
	}
	command := exec.CommandContext(ctx, "git", "-C", root, "cat-file", "--batch")
	command.Stdin = &request
	var stderr bytes.Buffer
	command.Stderr = &stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("read documents from Git: %w", err)
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("read documents from Git: %w", err)
	}
	reader := bufio.NewReader(stdout)
	var readErr error
	for _, blob := range blobs {
		header, err := reader.ReadString('\n')
		if err != nil {
			readErr = fmt.Errorf("read %s from Git: %w", blob.name, err)
			break
		}
		// The header is "<object> blob <size>", or "<object> missing".
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[1] != "blob" {
			readErr = fmt.Errorf("read %s from Git: it answered %q", blob.name, strings.TrimSpace(header))
			break
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || size != blob.size {
			readErr = fmt.Errorf("read %s from Git: it answered %q for a blob of %d bytes", blob.name, strings.TrimSpace(header), blob.size)
			break
		}
		content := make([]byte, size+1)
		if _, err := io.ReadFull(reader, content); err != nil {
			readErr = fmt.Errorf("read %s from Git: %w", blob.name, err)
			break
		}
		contents[blob.object] = string(content[:size])
	}
	if readErr != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		return nil, readErr
	}
	if err := command.Wait(); err != nil {
		return nil, fmt.Errorf("read documents from Git: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return contents, nil
}

// gitFailure is a Git command's failure with what it printed.
func gitFailure(err error) error {
	var exited *exec.ExitError
	if errors.As(err, &exited) && len(exited.Stderr) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exited.Stderr)))
	}
	return err
}
