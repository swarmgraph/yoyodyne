package doccoverage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// DefaultGitTimeout bounds each Git command the map runs. Every one is a read
// of the local repository, so anything slower than this is stuck.
const DefaultGitTimeout = 30 * time.Second

// maxGitOutput bounds what one command's answer may be: the list of every
// tracked file in a large repository fits well inside it.
const maxGitOutput = 32 << 20

// Git reads the repository the map is worked out from. Every command reads;
// nothing here changes the repository.
type Git struct {
	Process execution.ProcessRunner
	// Directory is the checkout whose HEAD is the target branch: the primary
	// checkout, or a candidate built on it when the header check runs there.
	Directory string
	// Timeout bounds each command; zero takes DefaultGitTimeout.
	Timeout time.Duration
	// SavedIn, where set, is the folder the answers a reading was told are
	// kept in between readings (savedanswers.go): the product's folder under
	// the harness's state folder.
	SavedIn string
	// answers, where set, is what one reading already asked of the
	// repository and was told (remembering).
	answers *gitAnswers
}

// gitAnswers is what one reading asked Git and was told. A commit never
// changes, so whether one descends from another, and which commits between
// two changed some paths, are the same answer however often a reading asks:
// the documents of one reading share a few last-checked commits, and asking
// each again started two processes a document.
type gitAnswers struct {
	mu       sync.Mutex
	onBranch map[[2]string]bool
	changes  map[string][]Commit
	// questions is what each key of changes asked, so the answers can be
	// saved, and asked counts the questions Git itself was asked, so a reading
	// answered wholly from saved answers writes nothing.
	questions map[string]changeQuestion
	asked     int
	// graph is the history of the first commit OnBranch was asked to descend
	// from, listed once with each commit's parents (historyGraph), and
	// ancestors each descendant's history worked out from it.
	graph     *historyGraph
	ancestors map[string]map[string]bool
}

// historyGraph is one commit's history as one `git rev-list --parents` lists
// it: every commit it holds, with its parents. Each document has a commit its
// review last read, and asking Git whether each of those is on the branch
// took two processes a document, several hundred on this repository; one
// listing answers all of them.
type historyGraph struct {
	tip     string
	parents map[string][]string
	err     error
}

// remembering is g keeping, for as long as it is used, what it is told, where
// it does not already. A reading that ends lets it go.
func (g Git) remembering() Git {
	if g.answers == nil {
		g.answers = &gitAnswers{onBranch: map[[2]string]bool{}, changes: map[string][]Commit{}, questions: map[string]changeQuestion{}, ancestors: map[string]map[string]bool{}}
	}
	return g
}

// Commit is one commit on the target branch that changed covered code.
type Commit struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// errNotFound is a Git answer meaning the object asked about is not there.
var errNotFound = errors.New("not found")

func (g Git) run(ctx context.Context, args ...string) (string, error) {
	return g.runWith(ctx, nil, nil, args...)
}

// exactOutput keeps what a command wrote, byte for byte, up to the bound every
// answer is held to.
type exactOutput struct{ bytes.Buffer }

func (o *exactOutput) Write(data []byte) (int, error) {
	if o.Len()+len(data) > maxGitOutput {
		return 0, fmt.Errorf("git answered with more than %d bytes", maxGitOutput)
	}
	return o.Buffer.Write(data)
}

// runWith is run with input on the command's standard input and, where exact is
// given, its output written there byte for byte and none returned. The output
// returned otherwise is read a line at a time, which drops the carriage return
// a file with Windows line endings ends each line with.
func (g Git) runWith(ctx context.Context, input io.Reader, exact io.Writer, args ...string) (string, error) {
	if g.Process == nil {
		return "", errors.New("the map has no way to run Git")
	}
	timeout := g.Timeout
	if timeout <= 0 {
		timeout = DefaultGitTimeout
	}
	result, err := g.Process.Run(ctx, execution.Command{
		Name:           "git",
		Args:           args,
		Dir:            g.Directory,
		Env:            execution.GitEnvironment(nil),
		Stdin:          input,
		RawStdout:      exact,
		Timeout:        timeout,
		MaxOutputBytes: maxGitOutput,
	}, nil)
	if err != nil {
		return "", fmt.Errorf("run git %s: %w", args[0], err)
	}
	switch result.Status {
	case execution.ProcessSucceeded:
		return result.Stdout, nil
	case execution.ProcessTimedOut, execution.ProcessStalled:
		return "", fmt.Errorf("git %s did not answer within %s", args[0], timeout)
	case execution.ProcessCancelled:
		return "", fmt.Errorf("git %s was stopped before it answered", args[0])
	}
	if result.ExitCode == 1 {
		return "", errNotFound
	}
	detail := strings.TrimSpace(result.Stderr)
	if detail == "" {
		detail = "it " + execution.DescribeEnding(result, nil, "")
	}
	return "", fmt.Errorf("git %s failed: %s", args[0], detail)
}

// Head is the full id of the commit HEAD names.
func (g Git) Head(ctx context.Context) (string, error) {
	out, err := g.run(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// CurrentBranch is the branch the checkout is on, which is the target branch
// of what the harness starts from the primary checkout. A checkout on no branch
// is an error rather than a guess.
func (g Git) CurrentBranch(ctx context.Context) (string, error) {
	out, err := g.run(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	if errors.Is(err, errNotFound) {
		return "", errors.New("the checkout is on no branch")
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// BranchCommit is the full id of the commit a local branch is at, whichever
// branch the checkout is on.
func (g Git) BranchCommit(ctx context.Context, branch string) (string, error) {
	out, err := g.run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}")
	if errors.Is(err, errNotFound) {
		return "", fmt.Errorf("this repository has no branch %s", branch)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// TrackedFiles lists every file the commit holds, by repository path.
func (g Git) TrackedFiles(ctx context.Context, commit string) ([]string, error) {
	out, err := g.run(ctx, "ls-tree", "-r", "--name-only", "-z", commit)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}

// Contains reports whether a text file the commit holds contains the words,
// exactly as they are written.
func (g Git) Contains(ctx context.Context, commit, words string) (bool, error) {
	_, err := g.run(ctx, "grep", "--quiet", "-I", "--fixed-strings", "-e", words, commit)
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Exists reports whether the commit holds a file or folder at path. For a
// covers pattern it reports whether the commit holds a file directly in the
// pattern's folder that the pattern matches (artifact.CoverSpecificity).
func (g Git) Exists(ctx context.Context, commit, path string) (bool, error) {
	if artifact.CoverIsPattern(path) {
		return g.patternExists(ctx, commit, path)
	}
	out, err := g.run(ctx, "ls-tree", commit, "--", path)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// patternExists lists what the commit holds directly in the pattern's folder
// and reports whether a file there matches the pattern.
func (g Git) patternExists(ctx context.Context, commit, pattern string) (bool, error) {
	slash := strings.LastIndex(pattern, "/")
	if slash <= 0 {
		return false, nil
	}
	out, err := g.run(ctx, "ls-tree", "-z", commit, "--", pattern[:slash+1])
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\x00") {
		meta, name, found := strings.Cut(line, "\t")
		if !found || len(strings.Fields(meta)) < 2 || strings.Fields(meta)[1] != "blob" {
			continue
		}
		if artifact.CoverSpecificity(pattern, name) >= 0 {
			return true, nil
		}
	}
	return false, nil
}

// OnBranch reports whether commit is a commit this repository holds that head
// descends from, which is what being on the target branch means here.
func (g Git) OnBranch(ctx context.Context, commit, head string) (bool, error) {
	key := [2]string{commit, head}
	if g.answers != nil {
		g.answers.mu.Lock()
		on, asked := g.answers.onBranch[key]
		g.answers.mu.Unlock()
		if asked {
			return on, nil
		}
	}
	if on, answered := g.fromGraph(ctx, commit, head); answered {
		g.answers.mu.Lock()
		g.answers.asked++
		g.answers.onBranch[key] = on
		g.answers.mu.Unlock()
		return on, nil
	}
	on, err := g.onBranch(ctx, commit, head)
	if err == nil && g.answers != nil {
		g.answers.mu.Lock()
		g.answers.asked++
		g.answers.onBranch[key] = on
		g.answers.mu.Unlock()
	}
	return on, err
}

// fromGraph answers OnBranch from the reading's one listing of history, made
// the first time it is asked, of the head it was first asked about. It does
// not answer, so the caller asks Git itself, where nothing remembers answers,
// where either commit is not a full id, where the listing failed, or where
// head is not in the listed history: the answer would not be the one Git
// gives for that pair.
func (g Git) fromGraph(ctx context.Context, commit, head string) (bool, bool) {
	if g.answers == nil || !fullCommitID(commit) || !fullCommitID(head) {
		return false, false
	}
	g.answers.mu.Lock()
	defer g.answers.mu.Unlock()
	if g.answers.graph == nil {
		g.answers.graph = g.listHistory(ctx, head)
	}
	graph := g.answers.graph
	if graph.err != nil {
		return false, false
	}
	if _, held := graph.parents[head]; !held {
		return false, false
	}
	ancestors, worked := g.answers.ancestors[head]
	if !worked {
		ancestors = graph.ancestorsOf(head)
		g.answers.ancestors[head] = ancestors
	}
	return ancestors[commit], true
}

// listHistory is tip's history, each commit with its parents, in one command.
func (g Git) listHistory(ctx context.Context, tip string) *historyGraph {
	out, err := g.run(ctx, "rev-list", "--parents", tip)
	if err != nil {
		return &historyGraph{tip: tip, err: err}
	}
	graph := &historyGraph{tip: tip, parents: map[string][]string{}}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if !fullCommitID(fields[0]) {
			// Not a commit Git listed, such as the note an output cut short
			// ends with: a listing missing commits would answer no for them.
			return &historyGraph{tip: tip, err: fmt.Errorf("git rev-list for %s printed %q, not a commit", tip, singleField(line))}
		}
		graph.parents[fields[0]] = fields[1:]
	}
	if len(graph.parents) == 0 {
		graph.err = fmt.Errorf("git rev-list listed no history for %s", tip)
	}
	return graph
}

// ancestorsOf is every commit in from's history, from itself included, as the
// graph holds it, which is what merge-base --is-ancestor answers yes for.
func (h *historyGraph) ancestorsOf(from string) map[string]bool {
	seen := map[string]bool{from: true}
	pending := []string{from}
	for len(pending) > 0 {
		commit := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, parent := range h.parents[commit] {
			if !seen[parent] {
				seen[parent] = true
				pending = append(pending, parent)
			}
		}
	}
	return seen
}

// singleField is the first 80 bytes of a line, for saying what was printed.
func singleField(line string) string {
	if len(line) > 80 {
		return line[:80]
	}
	return line
}

// fullCommitID reports a full SHA-1 or SHA-256 object id in lower case, the
// form rev-list prints. Anything else, such as an abbreviation or a branch
// name, is asked of Git.
func fullCommitID(id string) bool {
	if len(id) != 40 && len(id) != 64 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (g Git) onBranch(ctx context.Context, commit, head string) (bool, error) {
	if _, err := g.run(ctx, "cat-file", "-e", commit+"^{commit}"); err != nil {
		return false, nil
	}
	_, err := g.run(ctx, "merge-base", "--is-ancestor", commit, head)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, errNotFound):
		return false, nil
	}
	return false, err
}

// Shallow reports whether the checkout was made without its whole history, as
// a CI checkout is unless asked for more, so a commit it does not hold may
// still be on the target branch.
func (g Git) Shallow(ctx context.Context) (bool, error) {
	out, err := g.run(ctx, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "true", nil
}

// ChangesSince lists the commits after from, up to and including to, that
// changed any of paths, newest first. A path may be a covers pattern
// (pathspecs).
func (g Git) ChangesSince(ctx context.Context, from, to string, paths []string) ([]Commit, error) {
	key := changeKey(from, to, paths)
	if g.answers != nil {
		g.answers.mu.Lock()
		changes, asked := g.answers.changes[key]
		g.answers.mu.Unlock()
		if asked {
			return slices.Clone(changes), nil
		}
	}
	changes, err := g.changesSince(ctx, from, to, paths)
	if err == nil && g.answers != nil {
		g.answers.mu.Lock()
		g.answers.asked++
		g.answers.changes[key] = slices.Clone(changes)
		g.answers.questions[key] = changeQuestion{From: from, To: to, Paths: slices.Clone(paths)}
		g.answers.mu.Unlock()
	}
	return changes, err
}

func (g Git) changesSince(ctx context.Context, from, to string, paths []string) ([]Commit, error) {
	args := append([]string{"log", "--format=%H %ct", from + ".." + to, "--"}, pathspecs(paths)...)
	out, err := g.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return listedCommits(out)
}

// Landings lists the commits on to's first-parent line that changed path,
// newest first, at most limit of them: each is a change as it landed on the
// branch, at the time it landed.
func (g Git) Landings(ctx context.Context, to, path string, limit int) ([]Commit, error) {
	out, err := g.run(ctx, "log", "--first-parent", "--format=%H %ct", "--max-count="+strconv.Itoa(limit), to, "--", path)
	if err != nil {
		return nil, err
	}
	return listedCommits(out)
}

// Merge is one merge commit and the first line of its message.
type Merge struct {
	Commit
	Subject string
}

// Merges lists the merge commits to descends from, newest first and at most
// limit of them, and how many older ones there are.
func (g Git) Merges(ctx context.Context, to string, limit int) ([]Merge, int, error) {
	out, err := g.run(ctx, "log", "--merges", "--format=%H %ct %s", "--max-count="+strconv.Itoa(limit), to)
	if err != nil {
		return nil, 0, err
	}
	var merges []Merge
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.SplitN(strings.TrimSpace(line), " ", 3)
		if len(fields) < 2 {
			continue
		}
		commits, err := listedCommits(fields[0] + " " + fields[1])
		if err != nil {
			return nil, 0, err
		}
		merge := Merge{Commit: commits[0]}
		if len(fields) == 3 {
			merge.Subject = fields[2]
		}
		merges = append(merges, merge)
	}
	if len(merges) < limit {
		return merges, 0, nil
	}
	if out, err = g.run(ctx, "rev-list", "--merges", "--count", to); err != nil {
		return nil, 0, err
	}
	all, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return nil, 0, fmt.Errorf("read how many merge commits there are: %w", err)
	}
	return merges, max(0, all-len(merges)), nil
}

// listedCommits reads git log's lines of a commit and its time.
func listedCommits(out string) ([]Commit, error) {
	var commits []Commit
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		id, seconds, found := strings.Cut(strings.TrimSpace(line), " ")
		if !found {
			continue
		}
		unix, err := strconv.ParseInt(seconds, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("read the time of commit %s: %w", id, err)
		}
		commits = append(commits, Commit{ID: id, At: time.Unix(unix, 0).UTC()})
	}
	return commits, nil
}

// ChangedBetween lists the files that differ between from and to, by
// repository path: what a run's change touched, from the commit it started on
// to its last. ChangedFiles below is the one-commit form.
func (g Git) ChangedBetween(ctx context.Context, from, to string) ([]string, error) {
	out, err := g.run(ctx, "diff", "--name-only", "-z", from, to, "--")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}

// Show returns the content of path as commit holds it.
func (g Git) Show(ctx context.Context, commit, path string) ([]byte, error) {
	out, err := g.run(ctx, "show", commit+":"+path)
	if err != nil {
		return nil, err
	}
	return []byte(out), nil
}

// ShowAll is the files at paths as commit holds them, read by one Git process
// rather than one for each file. A path the commit does not hold is left out,
// and so is one that names a folder.
func (g Git) ShowAll(ctx context.Context, commit string, paths []string) (map[string][]byte, error) {
	specs := make([]string, 0, len(paths))
	for _, file := range paths {
		if file != "" {
			specs = append(specs, commit+":"+file)
		}
	}
	read, err := g.batch(ctx, specs)
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte, len(read))
	for spec, content := range read {
		files[strings.TrimPrefix(spec, commit+":")] = content
	}
	return files, nil
}

// batch is the content of each file specs names, a blob's id or a commit and a
// path, read by one Git process. One Git does not hold, or that is no file, is
// left out.
func (g Git) batch(ctx context.Context, specs []string) (map[string][]byte, error) {
	var input strings.Builder
	var asked []string
	for _, spec := range specs {
		if spec == "" || strings.ContainsAny(spec, "\n\r") {
			continue
		}
		asked = append(asked, spec)
		input.WriteString(spec + "\n")
	}
	files := map[string][]byte{}
	if len(asked) == 0 {
		return files, nil
	}
	// Git says how many bytes each file is, so the answer is read exactly.
	var answer exactOutput
	if _, err := g.runWith(ctx, strings.NewReader(input.String()), &answer, "cat-file", "--batch"); err != nil {
		return nil, err
	}
	out := answer.String()
	for _, spec := range asked {
		line, rest, found := strings.Cut(out, "\n")
		if !found {
			return nil, fmt.Errorf("git cat-file stopped answering before %s", spec)
		}
		if strings.HasSuffix(line, " missing") {
			out = rest
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("git cat-file answered %q for %s", line, spec)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || size+1 > len(rest) {
			return nil, fmt.Errorf("git cat-file answered %q for %s, and the content that follows does not match it", line, spec)
		}
		if fields[1] == "blob" {
			files[spec] = []byte(rest[:size])
		}
		out = rest[size+1:]
	}
	return files, nil
}

// RemoteURL is the URL configured for the named remote, empty where there is
// no such remote.
func (g Git) RemoteURL(ctx context.Context, remote string) string {
	out, err := g.run(ctx, "remote", "get-url", remote)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// FirstParents lists the commits after from, up to and including to, along
// the first-parent line of to, oldest first: one commit for each landing on
// the target branch, whatever the landing merged.
func (g Git) FirstParents(ctx context.Context, from, to string) ([]string, error) {
	out, err := g.run(ctx, "rev-list", "--first-parent", "--reverse", from+".."+to)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// ChangedFiles lists the files commit changed against its first parent. A
// commit with no parent changed nothing anybody could have described before
// it, so it lists none.
func (g Git) ChangedFiles(ctx context.Context, commit string) ([]string, error) {
	out, err := g.run(ctx, "diff-tree", "--no-commit-id", "--name-only", "-r", "-z", commit+"^1", commit)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}

// Diff is the change commit made to paths against its first parent, as Git
// shows a patch. A path may be a covers pattern (pathspecs).
func (g Git) Diff(ctx context.Context, commit string, paths []string) (string, error) {
	args := append([]string{"diff", "--no-color", "--no-ext-diff", commit + "^1", commit, "--"}, pathspecs(paths)...)
	return g.run(ctx, args...)
}

// DiffBetween is the change from from to to made to paths, as Git shows a
// patch. A path may be a covers pattern (pathspecs).
func (g Git) DiffBetween(ctx context.Context, from, to string, paths []string) (string, error) {
	args := append([]string{"diff", "--no-color", "--no-ext-diff", from, to, "--"}, pathspecs(paths)...)
	return g.run(ctx, args...)
}

// pathspecs is paths as Git reads them. A covers pattern is given Git's glob
// form, in which * stops at a slash, so it matches the files directly in its
// folder as path.Match does and nothing in the folders below; Git's ordinary
// form would let it reach into them.
func pathspecs(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, each := range paths {
		if artifact.CoverIsPattern(each) {
			each = ":(glob)" + each
		}
		out = append(out, each)
	}
	return out
}

// FolderEdit is one file under a folder that no longer holds what the commit
// that added it put there: a change of content or type, or a deletion. Commit
// is that adding commit; it is empty for a change waiting uncommitted in the
// checkout.
type FolderEdit struct {
	Commit string `json:"commit,omitempty"`
	// Change is Git's letter for it: M, T or D.
	Change string `json:"change"`
	Path   string `json:"path"`
}

// FolderAddition is the commit that first added a file under a folder, along
// the first-parent line of HEAD, and what it put there. Parented says whether
// this checkout holds a parent of that commit: a shallow checkout shows the
// oldest commit it holds with no parent and every file in it added, so an
// addition with no parent may be only where the checkout's history stops.
type FolderAddition struct {
	Commit   string
	Parented bool
	Path     string
	Mode     string
	Blob     string
}

// AdditionsUnder lists every file ever added under folder, each once, with the
// earliest commit on HEAD's first-parent line that added it. The first-parent
// line is the target branch's line of landings, so a file a merge landing's own
// commits added and then finished is added by the landing as a whole, with the
// content it landed with; a landing made by moving the target straight onto a
// run's commits is read with FirstParentRuns. Renames are read as a deletion
// and an addition.
func (g Git) AdditionsUnder(ctx context.Context, folder string) ([]FolderAddition, error) {
	out, err := g.run(ctx, "log", "--first-parent", "--reverse", "--no-renames", "--diff-filter=A",
		"--raw", "--no-abbrev", "--format=commit %H %P", "HEAD", "--", folder)
	if err != nil {
		return nil, err
	}
	var additions []FolderAddition
	seen := map[string]bool{}
	commit, parented := "", false
	for _, line := range strings.Split(out, "\n") {
		if header, found := strings.CutPrefix(line, "commit "); found {
			fields := strings.Fields(header)
			commit, parented = "", false
			if len(fields) > 0 {
				commit, parented = fields[0], len(fields) > 1
			}
			continue
		}
		// :000000 100644 0000... <blob> A<TAB>path
		meta, file, found := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if !found || commit == "" || len(fields) < 5 || !strings.HasPrefix(fields[0], ":") || seen[file] {
			continue
		}
		seen[file] = true
		additions = append(additions, FolderAddition{Commit: commit, Parented: parented, Path: file, Mode: fields[1], Blob: fields[3]})
	}
	return additions, nil
}

// CommitRun is one commit on HEAD's first-parent line and the run it names:
// the value of the first line of its message that reads "Run: <run>", which
// the harness writes into every commit it makes for a run. Run is empty for a
// commit naming none, such as one a person made.
type CommitRun struct {
	Commit string
	Run    string
}

// FirstParentRuns lists HEAD's first-parent line, oldest first, with the run
// each commit's message names, so a landing made by moving the target branch
// straight onto a run's own commits can be read as those commits together.
func (g Git) FirstParentRuns(ctx context.Context) ([]CommitRun, error) {
	out, err := g.run(ctx, "log", "--first-parent", "--reverse", "--format=%x1e%H%x1f%B", "HEAD")
	if err != nil {
		return nil, err
	}
	var line []CommitRun
	for _, record := range strings.Split(out, "\x1e") {
		commit, message, found := strings.Cut(record, "\x1f")
		commit = strings.TrimSpace(commit)
		if !found || commit == "" {
			continue
		}
		line = append(line, CommitRun{Commit: commit, Run: runNamed(message)})
	}
	return line, nil
}

// runNamed is the run the first "Run: " line of message names, or empty.
func runNamed(message string) string {
	for _, each := range strings.Split(message, "\n") {
		if run, found := strings.CutPrefix(strings.TrimRight(each, "\r"), "Run: "); found {
			if run = strings.TrimSpace(run); run != "" {
				return run
			}
		}
	}
	return ""
}

// TreeEntry is one file as a commit holds it.
type TreeEntry struct {
	Mode string
	Blob string
}

// FilesUnder is every file under folder as commit holds it, by repository path.
func (g Git) FilesUnder(ctx context.Context, commit, folder string) (map[string]TreeEntry, error) {
	out, err := g.run(ctx, "ls-tree", "-r", "--full-tree", commit, "--", folder)
	if err != nil {
		return nil, err
	}
	files := map[string]TreeEntry{}
	for _, line := range strings.Split(out, "\n") {
		// 100644 blob <id><TAB>path
		meta, file, found := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) < 3 {
			continue
		}
		files[file] = TreeEntry{Mode: fields[0], Blob: fields[2]}
	}
	return files, nil
}

// MergeBase is the best common ancestor of HEAD and other.
func (g Git) MergeBase(ctx context.Context, other string) (string, error) {
	out, err := g.run(ctx, "merge-base", "HEAD", other)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// FirstParentsSince is the set of commits on HEAD's first-parent line that
// base does not hold: the commits of the change in hand.
func (g Git) FirstParentsSince(ctx context.Context, base string) (map[string]bool, error) {
	out, err := g.run(ctx, "rev-list", "--first-parent", base+"..HEAD")
	if err != nil {
		return nil, err
	}
	commits := map[string]bool{}
	for _, id := range strings.Fields(out) {
		commits[id] = true
	}
	return commits, nil
}

// UncommittedEditsUnder lists the files under folder the checkout has changed
// or deleted and not committed, staged or not. A file only added is not one.
func (g Git) UncommittedEditsUnder(ctx context.Context, folder string) ([]FolderEdit, error) {
	out, err := g.run(ctx, "status", "--porcelain=v1", "--no-renames", "--untracked-files=no", "--", folder)
	if err != nil {
		return nil, err
	}
	var edits []FolderEdit
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 4 {
			continue
		}
		// A file added and not yet committed is new, whatever has happened to
		// it since, so editing it edits nothing the folder kept.
		codes := strings.TrimSpace(line[:2])
		if codes == "" || strings.Contains(line[:2], "A") {
			continue
		}
		edits = append(edits, FolderEdit{Change: codes[:1], Path: line[3:]})
	}
	return edits, nil
}
