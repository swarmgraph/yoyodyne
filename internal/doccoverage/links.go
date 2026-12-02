package doccoverage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// ReadingCopyDirectory is the folder, under the harness's state folder, that
// holds a copy of the documents as the target branch holds them, for the
// dashboard's Open links. It is never the project's own checkout, so a person
// who opens a document there cannot change the checkout by accident; and it
// is refreshed from Git whenever the target branch moves.
const ReadingCopyDirectory = "document-reading-copy"

// RefreshReadingCopy makes sure the documents at paths are copied, as head
// holds them, into a folder for head under stateRoot, and removes the folders
// kept for any earlier head. It returns the folder for head. Each file is
// written once and never changed in place: a new head gets a new folder.
func RefreshReadingCopy(ctx context.Context, git Git, stateRoot, head string, paths []string) (string, error) {
	if !fullCommit.MatchString(head) {
		return "", fmt.Errorf("the reading copy is kept for a full commit id, and %q is not one", head)
	}
	// The state folder itself is resolved once, as every writer under it
	// resolves it; nothing below it is followed through a link.
	stateRoot, err := filepath.EvalSymlinks(stateRoot)
	if err != nil {
		return "", fmt.Errorf("resolve the state folder for the reading copy: %w", err)
	}
	root, err := repowrite.OpenPinnedRoot(stateRoot)
	if err != nil {
		return "", fmt.Errorf("open the state folder for the reading copy: %w", err)
	}
	defer root.Close()
	if err := root.MakeDirectory(ReadingCopyDirectory, 0o700); err != nil {
		return "", fmt.Errorf("make the reading copy folder: %w", err)
	}
	copies, err := root.OpenDirectory(ReadingCopyDirectory)
	if err != nil {
		return "", fmt.Errorf("open the reading copy folder: %w", err)
	}
	defer copies.Close()
	entries, err := copies.ReadDirectory(".")
	if err != nil {
		return "", fmt.Errorf("read the reading copy folder: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() != head {
			if err := copies.RemoveAll(entry.Name()); err != nil {
				return "", fmt.Errorf("remove the reading copy of an earlier commit: %w", err)
			}
		}
	}
	for _, relative := range paths {
		target := path.Join(head, relative)
		if _, err := repowrite.Relative(target); err != nil {
			return "", err
		}
		exists, err := copies.Exists(target)
		if err != nil {
			return "", err
		}
		if exists {
			continue
		}
		content, err := git.Show(ctx, head, relative)
		if err != nil {
			return "", fmt.Errorf("read %s at %s: %w", relative, short(head), err)
		}
		if err := copies.MakeDirectory(path.Dir(target), 0o700); err != nil {
			return "", fmt.Errorf("make the folder for %s: %w", relative, err)
		}
		// A dashboard reading the same head at the same moment may have written
		// it first, which leaves exactly the copy wanted.
		if err := copies.CreateFile(target, content, 0o400); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("copy %s: %w", relative, err)
		}
	}
	return filepath.Join(stateRoot, ReadingCopyDirectory, head), nil
}

var fullCommit = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// editors are the editor kinds an Open link may be made for, each by the
// address its editor answers to for a file on this machine. The configuration
// accepts exactly these (config.DashboardEditors).
var editors = map[string]string{
	"vscode": "vscode://file",
	"cursor": "cursor://file",
}

// DefaultEditor is the editor an Open link is made for when none is named.
const DefaultEditor = "vscode"

// OpenURL is the address that opens the file at absolute in the named editor,
// empty for an editor this package does not know.
func OpenURL(editor, absolute string) string {
	if strings.TrimSpace(editor) == "" {
		editor = DefaultEditor
	}
	prefix, known := editors[editor]
	if !known {
		return ""
	}
	return prefix + (&url.URL{Path: filepath.ToSlash(absolute)}).EscapedPath()
}

// sshRemote is a remote written the way SSH takes it, such as
// git@github.com:owner/repository.git.
var sshRemote = regexp.MustCompile(`^[A-Za-z0-9._-]+@([A-Za-z0-9.-]+):([^/]+/[^/]+?)(?:\.git)?/?$`)

// WebRepository is the forge's web address for a GitHub remote's URL, such as
// https://github.com/owner/repository, and empty for any remote whose web
// pages this package cannot name.
func WebRepository(remote string) string {
	remote = strings.TrimSpace(remote)
	if match := sshRemote.FindStringSubmatch(remote); match != nil {
		if match[1] != "github.com" {
			return ""
		}
		return "https://github.com/" + match[2]
	}
	parsed, err := url.Parse(remote)
	if err != nil || parsed.Host != "github.com" || (parsed.Scheme != "https" && parsed.Scheme != "ssh") {
		return ""
	}
	repository := strings.TrimSuffix(strings.Trim(parsed.Path, "/"), ".git")
	if strings.Count(repository, "/") != 1 {
		return ""
	}
	return "https://github.com/" + repository
}

// CompareURL is the forge's page comparing from with to, empty where the
// repository has no web address.
func CompareURL(web, from, to string) string {
	if web == "" || from == "" || to == "" {
		return ""
	}
	return web + "/compare/" + from + "..." + to
}
