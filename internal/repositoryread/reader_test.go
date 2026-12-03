package repositoryread

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The reader is checked against a real repository, because what is claimed is
// about Git rather than about how the harness spells a command: a path is read
// out of the commit HEAD names, the working tree is never consulted, and a path
// that names nothing at that commit is refused with the commit named.
func TestReaderReadsTheRecordedCommitAndNeverTheWorkingTree(t *testing.T) {
	t.Parallel()

	repository := newRepository(t, map[string]string{
		"CLAUDE.md":             "# Project Instructions\n\n## The tracker is not a developer-run tool\n",
		"docs/work.md":          "how work flows\n",
		"docs/decisions/one.md": "a decision\n",
	})
	head := revParse(t, repository)
	// An edit in the working tree that nothing committed is exactly what a read
	// must not see: the tree at HEAD is the record, and the working tree is
	// whatever an operator is in the middle of.
	if err := os.WriteFile(filepath.Join(repository, "CLAUDE.md"), []byte("uncommitted edit\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repository, "untracked.md"), []byte("never committed\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	reader := Reader{
		Process:      execution.OSProcessRunner{},
		Directory:    repository,
		Clock:        fixedClock{},
		RedactValues: []string{"developer-run"},
	}
	results, err := reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "CLAUDE.md", Why: "before advising"},
		{Action: ActionList, Path: "docs"},
		{Action: ActionList},
		{Action: ActionRead, Path: "untracked.md"},
		{Action: ActionRead, Path: "docs"},
		{Action: ActionList, Path: "docs/work.md"},
	})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if len(results) != 6 {
		t.Fatalf("Read() returned %d result(s) for 6 requests", len(results))
	}
	// A path that climbs out, an absolute one, and the root on a read are each
	// refused as a result of their own, against the commit, beside the paths that
	// were read — never by losing the block. They are a block of their own here
	// only so the six above keep their positions.
	refused, err := reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "../secret"},
		{Action: ActionRead, Path: "/etc/passwd"},
		{Action: ActionRead, Path: "."},
		{Action: ActionRead, Path: "docs/work.md"},
	})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	for i, want := range map[int]string{0: "climbs out of the repository", 1: "path is absolute", 2: "path is required on a read"} {
		if !strings.Contains(refused[i].Problem, want) || refused[i].Commit != head || refused[i].Content != "" {
			t.Errorf("refused[%d] = %#v, want a refusal saying %q at HEAD", i, refused[i], want)
		}
	}
	if refused[3].Problem != "" || !strings.Contains(refused[3].Content, "how work flows") {
		t.Fatalf("a good path beside refused ones = %#v", refused[3])
	}
	for i, result := range results {
		if result.Commit != head {
			t.Errorf("results[%d].Commit = %q, want HEAD %q", i, result.Commit, head)
		}
		if result.ReadAt != (fixedClock{}).Now() {
			t.Errorf("results[%d].ReadAt = %v, want the harness's clock", i, result.ReadAt)
		}
	}

	read := results[0]
	if read.Problem != "" || read.Truncated {
		t.Fatalf("read CLAUDE.md = %#v", read)
	}
	if strings.Contains(read.Content, "uncommitted") || !strings.Contains(read.Content, "# Project Instructions") {
		t.Fatalf("the read saw the working tree rather than the commit: %q", read.Content)
	}
	// The content is redacted like every other provider-facing path.
	if strings.Contains(read.Content, "developer-run") || !strings.Contains(read.Content, "not a ") {
		t.Fatalf("the content was not redacted: %q", read.Content)
	}
	if read.Size != len("# Project Instructions\n\n## The tracker is not a developer-run tool\n") || read.Why != "before advising" || read.Path != "CLAUDE.md" {
		t.Fatalf("read = %#v", read)
	}

	listed := results[1]
	if listed.Problem != "" || strings.Join(listed.Entries, ",") != "decisions/,work.md" || listed.Size != 2 {
		t.Fatalf("list docs = %#v", listed)
	}
	root := results[2]
	if root.Problem != "" || root.Path != "" || strings.Join(root.Entries, ",") != "CLAUDE.md,docs/" {
		t.Fatalf("list root = %#v", root)
	}
	for i, want := range map[int]string{
		3: "there is no untracked.md in the tree at " + head[:12],
		4: "docs is a directory at " + head[:12],
		5: "docs/work.md is a file at " + head[:12] + ", not a directory",
	} {
		if !strings.Contains(results[i].Problem, want) {
			t.Errorf("results[%d].Problem = %q, want it to say %q", i, results[i].Problem, want)
		}
		if results[i].Content != "" || results[i].Entries != nil {
			t.Errorf("results[%d] refused and still returned something: %#v", i, results[i])
		}
	}
}

// A file larger than one read may return is cut with the cut declared and its
// whole size named, and a reply's reads together are bounded again: the second
// long file in one block is cut by what the first left.
func TestReaderBoundsWhatOneReadAndOneReplyReturn(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("0123456789abcdef\n", (MaxContentBytes/17)+64)
	repository := newRepository(t, map[string]string{
		"long-1.md":  long,
		"long-2.md":  long,
		"long-3.md":  long,
		"short.md":   "short\n",
		"binary.bin": string([]byte{0x89, 'P', 'N', 'G', 0, 1, 2}),
	})

	reader := Reader{Process: execution.OSProcessRunner{}, Directory: repository}
	results, err := reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "long-1.md"},
		{Action: ActionRead, Path: "long-2.md"},
		{Action: ActionRead, Path: "long-3.md"},
		{Action: ActionRead, Path: "short.md"},
	})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	first, second, third, short := results[0], results[1], results[2], results[3]
	if !first.Truncated || len(first.Content) > MaxContentBytes || first.Size != len(long) || !strings.Contains(first.TruncatedBy, "one read may return") {
		t.Fatalf("the first long read = size %d, %d bytes returned, truncated %t by %q", first.Size, len(first.Content), first.Truncated, first.TruncatedBy)
	}
	if !second.Truncated || len(second.Content) > MaxContentBytes {
		t.Fatalf("the second long read = %d bytes returned, truncated %t", len(second.Content), second.Truncated)
	}
	// Two reads at the per-read bound spend the reply's budget between them, so
	// the third is refused for want of budget rather than cut to nothing.
	if third.Problem == "" || !strings.Contains(third.Problem, "all one reply may return") || third.Content != "" {
		t.Fatalf("the third long read = %#v, want it refused for the reply's budget", third)
	}
	if len(first.Content)+len(second.Content) > MaxBytesPerReply {
		t.Fatalf("the reply returned %d bytes, over the %d one reply may", len(first.Content)+len(second.Content), MaxBytesPerReply)
	}
	if short.Problem == "" || !strings.Contains(short.Problem, "all one reply may return") {
		t.Fatalf("a read after the budget was spent = %#v", short)
	}
	// The budget is per reply, so the next block starts with it whole; and a
	// file that is not text is refused as such rather than handed over as bytes.
	results, err = reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "short.md"},
		{Action: ActionRead, Path: "binary.bin"},
	})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if results[0].Problem != "" || results[0].Content != "short" {
		t.Fatalf("a short read in a fresh block = %#v", results[0])
	}
	if results[1].Problem == "" || !strings.Contains(results[1].Problem, "is not text") {
		t.Fatalf("a binary read = %#v, want it refused as not text", results[1])
	}
}

// A reader with nothing to run Git with, and a directory that is not a
// repository, are the capability failing rather than a path failing: nothing was
// read, and the error says so instead of a result saying the path was missing.
func TestReaderFailsAsACapabilityWhereNothingCanBeRead(t *testing.T) {
	t.Parallel()

	if _, err := (Reader{}).Read(context.Background(), []Request{{Action: ActionRead, Path: "x"}}); err == nil {
		t.Fatal("a reader with no process runner read something")
	}
	notARepository := Reader{Process: execution.OSProcessRunner{}, Directory: t.TempDir()}
	if _, err := notARepository.Read(context.Background(), []Request{{Action: ActionRead, Path: "x"}}); err == nil || !strings.Contains(err.Error(), "resolve the commit") {
		t.Fatalf("a reader outside a repository error = %v, want the commit it could not resolve", err)
	}
	if results, err := notARepository.Read(context.Background(), nil); err != nil || results != nil {
		t.Fatalf("Read() of nothing = %#v, %v", results, err)
	}
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC) }

// newRepository is a repository holding the given files in one commit. One
// commit rather than one per file, because a commit costs the better part of a
// second on some machines and nothing here is about history.
func newRepository(t *testing.T, files map[string]string) string {
	t.Helper()

	repository := filepath.Join(t.TempDir(), "repository")
	if err := os.MkdirAll(repository, 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	git(t, repository, "init", "-q", "-b", "main")
	git(t, repository, "config", "user.name", "Yoyodyne Test")
	git(t, repository, "config", "user.email", "yoyodyne@example.invalid")
	for name, content := range files {
		target := filepath.Join(repository, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
	}
	git(t, repository, "add", "-A")
	git(t, repository, "commit", "-q", "-m", "fixture")
	return repository
}

func revParse(t *testing.T, repository string) string {
	t.Helper()

	output, err := exec.Command("git", "-C", repository, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("git rev-parse error = %v", err)
	}
	return strings.TrimSpace(string(output))
}

func git(t *testing.T, repository string, args ...string) {
	t.Helper()

	command := exec.Command("git", append([]string{"-C", repository}, args...)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v error = %v: %s", args, err, output)
	}
}

// The companion intent repository is read at the commit its target branch
// names: an edit in its working tree and a file nobody committed are never what
// a role is shown, and the result and its rendering say which repository and
// branch answered.
func TestReaderReadsTheCompanionIntentRepositoryAtItsTargetBranch(t *testing.T) {
	t.Parallel()

	project := newRepository(t, map[string]string{"README.md": "the project\n"})
	intent := newRepository(t, map[string]string{"docs/product/brief.md": "committed brief\n"})
	intentHead := revParse(t, intent)
	if err := os.WriteFile(filepath.Join(intent, "docs/product/brief.md"), []byte("uncommitted edit\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(intent, "docs/product/draft.md"), []byte("never committed\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	branchOutput, err := exec.Command("git", "-C", intent, "symbolic-ref", "--short", "HEAD").Output()
	if err != nil {
		t.Fatalf("git symbolic-ref error = %v", err)
	}
	branch := strings.TrimSpace(string(branchOutput))

	reader := Reader{Process: execution.OSProcessRunner{}, Directory: project, IntentDirectory: intent, Clock: fixedClock{}}
	results, err := reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "docs/product/brief.md", Repository: RepositoryIntent},
		{Action: ActionList, Path: "docs/product", Repository: RepositoryIntent},
		{Action: ActionRead, Path: "README.md"},
		{Action: ActionRead, Path: "docs/product/brief.md"},
	})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	read, list, projectRead, missing := results[0], results[1], results[2], results[3]
	if read.Problem != "" || strings.TrimSpace(read.Content) != "committed brief" {
		t.Fatalf("intent read = %#v, want the committed text", read)
	}
	if read.Commit != intentHead || read.Repository != RepositoryIntent || read.Branch != branch {
		t.Fatalf("intent read = %#v, want commit %s of the intent repository on %s", read, intentHead, branch)
	}
	if list.Problem != "" || len(list.Entries) != 1 || list.Entries[0] != "brief.md" {
		t.Fatalf("intent list = %#v, want brief.md and not the untracked draft", list)
	}
	if projectRead.Problem != "" || projectRead.Commit != revParse(t, project) || projectRead.Repository != "" || projectRead.Branch != "" {
		t.Fatalf("project read = %#v", projectRead)
	}
	if missing.Problem == "" || !strings.Contains(missing.Problem, "no docs/product/brief.md in the tree") {
		t.Fatalf("project read of an intent path = %#v, want it refused", missing)
	}
	rendered := Render(results, AsEvidence)
	if want := "in the intent repository at " + intentHead[:12] + " on " + branch; !strings.Contains(rendered, want) {
		t.Fatalf("Render() = %q, want it to contain %q", rendered, want)
	}
	if !strings.Contains(read.Describe(), "in the intent repository at "+intentHead[:12]+" on "+branch) {
		t.Fatalf("Describe() = %q", read.Describe())
	}
	if strings.Contains(projectRead.Describe(), "intent") {
		t.Fatalf("a project read describes itself as %q", projectRead.Describe())
	}
}

// A project that keeps its intent in its own repository refuses a request naming
// the intent repository, as a result, and the project read beside it succeeds.
func TestReaderRefusesTheIntentRepositoryWhereThereIsNone(t *testing.T) {
	t.Parallel()

	project := newRepository(t, map[string]string{"README.md": "the project\n"})
	reader := Reader{Process: execution.OSProcessRunner{}, Directory: project, Clock: fixedClock{}}
	results, err := reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "README.md", Repository: RepositoryIntent},
		{Action: ActionRead, Path: "README.md"},
	})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if !strings.Contains(results[0].Problem, "keeps its intent in its own repository") || results[0].Content != "" || results[0].Repository != RepositoryIntent {
		t.Fatalf("intent read = %#v, want a refusal", results[0])
	}
	if results[1].Problem != "" || results[1].Content == "" || results[1].Commit != revParse(t, project) {
		t.Fatalf("project read = %#v", results[1])
	}
}

// An intent repository with no branch checked out names no target branch, so
// nothing is read from it, and the project's reads are unaffected.
func TestReaderReadsNothingFromADetachedIntentRepository(t *testing.T) {
	t.Parallel()

	project := newRepository(t, map[string]string{"README.md": "the project\n"})
	intent := newRepository(t, map[string]string{"docs/product/brief.md": "committed brief\n"})
	git(t, intent, "checkout", "-q", "--detach")

	reader := Reader{Process: execution.OSProcessRunner{}, Directory: project, IntentDirectory: intent, Clock: fixedClock{}}
	results, err := reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "docs/product/brief.md", Repository: RepositoryIntent},
		{Action: ActionRead, Path: "README.md"},
	})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if !strings.Contains(results[0].Problem, "detached") || results[0].Content != "" {
		t.Fatalf("intent read = %#v, want a refusal saying the HEAD is detached", results[0])
	}
	if results[1].Problem != "" || results[1].Content == "" {
		t.Fatalf("project read = %#v", results[1])
	}
}

// A file longer than one read is read in parts: each part says where it starts
// and how many bytes remain, and the parts joined are the file.
func TestReaderReadsALongFileInPartsByOffset(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("0123456789abcdé\n", (2*MaxContentBytes/17)+500)
	repository := newRepository(t, map[string]string{"long.md": long, "short.md": "short\n"})
	reader := Reader{Process: execution.OSProcessRunner{}, Directory: repository}

	var assembled strings.Builder
	offset := 0
	for parts := 0; parts < 10; parts++ {
		results, err := reader.Read(context.Background(), []Request{{Action: ActionRead, Path: "long.md", Offset: offset}})
		if err != nil {
			t.Fatal(err)
		}
		part := results[0]
		if part.Problem != "" {
			t.Fatalf("part at %d refused: %s", offset, part.Problem)
		}
		if part.Offset != offset && !(offset == 0 && part.Offset == 0) {
			// a start inside a character moves forward, never back
			if part.Offset < offset {
				t.Fatalf("part started at %d, asked for %d", part.Offset, offset)
			}
		}
		if part.Truncated {
			if part.Remaining != len(long)-part.Offset-part.Returned || part.Remaining <= 0 {
				t.Fatalf("remaining = %d, want %d", part.Remaining, len(long)-part.Offset-part.Returned)
			}
			if rendered := Render(results, AsEvidence); !strings.Contains(rendered, fmt.Sprintf(`"offset":%d`, part.Offset+part.Returned)) {
				t.Fatalf("the rendering does not say where to read next: %q", rendered[:300])
			}
		}
		assembled.WriteString(part.Content)
		offset = part.Offset + part.Returned
		if !part.Truncated {
			break
		}
	}
	if strings.TrimRight(assembled.String(), "\n") != strings.TrimRight(long, "\n") {
		t.Fatalf("the parts joined are %d bytes, not the file's %d", assembled.Len(), len(long))
	}

	results, err := reader.Read(context.Background(), []Request{
		{Action: ActionRead, Path: "short.md", Offset: 1000},
		{Action: ActionRead, Path: "short.md", Offset: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(results[0].Problem, "past the end") {
		t.Fatalf("an offset past the end = %#v", results[0])
	}
	if results[1].Content != "ort" || results[1].Offset != 2 {
		t.Fatalf("a read from offset 2 = %#v", results[1])
	}
	if err := (Request{Action: ActionRead, Path: "x", Offset: -1}).Validate(); err == nil {
		t.Fatal("a negative offset was accepted")
	}
	if err := (Request{Action: ActionSearch, Pattern: "x", Offset: 1}).Validate(); err == nil {
		t.Fatal("an offset on a search was accepted")
	}
}

// A directory holding more names than one list returns is listed in parts: a
// cut part says how many names remain and the request that lists on, and
// following those requests returns every name exactly once.
func TestReaderListsALargeDirectoryInPartsByOffset(t *testing.T) {
	t.Parallel()

	const files = 2*MaxEntries + 59
	contents := map[string]string{"big/sub/inner.md": "inner\n"}
	for i := 0; i < files; i++ {
		contents[fmt.Sprintf("big/file-%04d.md", i)] = "x\n"
	}
	repository := newRepository(t, contents)
	reader := Reader{Process: execution.OSProcessRunner{}, Directory: repository}
	whole := files + 1 // the files and the one subdirectory

	seen := map[string]int{}
	var order []string
	offset := 0
	for parts := 0; ; parts++ {
		if parts > 5 {
			t.Fatal("listing on never reached the end of the directory")
		}
		results, err := reader.Read(context.Background(), []Request{{Action: ActionList, Path: "big", Offset: offset}})
		if err != nil {
			t.Fatal(err)
		}
		part := results[0]
		if part.Problem != "" {
			t.Fatalf("part at %d refused: %s", offset, part.Problem)
		}
		if part.Size != whole || part.Offset != offset || part.Returned != len(part.Entries) || len(part.Entries) > MaxEntries {
			t.Fatalf("part at %d = size %d, offset %d, returned %d, %d entries", offset, part.Size, part.Offset, part.Returned, len(part.Entries))
		}
		if want := whole - offset - len(part.Entries); part.Remaining != want {
			t.Fatalf("part at %d says %d names remain, want %d", offset, part.Remaining, want)
		}
		for _, entry := range part.Entries {
			seen[entry]++
			order = append(order, entry)
		}
		rendered := Render(results, AsEvidence)
		next := offset + len(part.Entries)
		if part.Truncated {
			for _, want := range []string{fmt.Sprintf("%d name(s) remain after these", part.Remaining), fmt.Sprintf(`"offset":%d`, next)} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("a cut part does not say %q: %q", want, rendered[len(rendered)-400:])
				}
			}
			if !strings.Contains(part.Describe(), fmt.Sprintf("%d remain", part.Remaining)) {
				t.Fatalf("Describe() = %q, want the names remaining", part.Describe())
			}
		} else if part.Remaining != 0 || strings.Contains(rendered, `"offset"`) {
			t.Fatalf("the last part offers a further part: %#v", part)
		}
		offset = next
		if !part.Truncated {
			break
		}
	}
	if len(order) != whole || len(seen) != whole {
		t.Fatalf("the parts returned %d names, %d distinct, want %d each", len(order), len(seen), whole)
	}
	for name, count := range seen {
		if count != 1 {
			t.Fatalf("%s was returned %d times", name, count)
		}
	}
	if seen["sub/"] != 1 || seen["file-0000.md"] != 1 || seen[fmt.Sprintf("file-%04d.md", files-1)] != 1 {
		t.Fatalf("expected names are missing from the parts")
	}

	// An unbounded listing in one go, as Git gives it, is the same names in the
	// same order the parts gave them.
	listing, err := exec.Command("git", "-C", repository, "ls-tree", "--name-only", "HEAD", "--", "big/").Output()
	if err != nil {
		t.Fatalf("git ls-tree error = %v", err)
	}
	var gitOrder []string
	for _, line := range strings.Split(strings.TrimSpace(string(listing)), "\n") {
		gitOrder = append(gitOrder, strings.TrimPrefix(line, "big/"))
	}
	for i := range gitOrder {
		if strings.TrimSuffix(order[i], "/") != gitOrder[i] {
			t.Fatalf("name %d is %q in the parts and %q in Git's order", i, order[i], gitOrder[i])
		}
	}

	results, err := reader.Read(context.Background(), []Request{
		{Action: ActionList, Path: "big", Offset: whole + 1},
		{Action: ActionList, Path: "big", Offset: whole},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(results[0].Problem, "past the end of the listing of big") {
		t.Fatalf("an offset past the end = %#v", results[0])
	}
	if results[1].Problem != "" || len(results[1].Entries) != 0 || results[1].Truncated || results[1].Remaining != 0 {
		t.Fatalf("an offset at the end = %#v", results[1])
	}
}

// Secrets are removed from what a part returns, which changes its length, so
// the next offset is counted in the file's bytes and not in the returned text:
// reading on from it reaches every byte once.
func TestReaderOffsetsAreCountedInTheFilesBytesWhenSecretsAreRemoved(t *testing.T) {
	t.Parallel()

	const secret = "s3cr3t-value-abcdef-0123456789"
	line := "token=" + secret + " and some ordinary words\n"
	long := strings.Repeat(line, (2*MaxContentBytes/len(line))+50)
	repository := newRepository(t, map[string]string{"long.md": long})
	reader := Reader{Process: execution.OSProcessRunner{}, Directory: repository, RedactValues: []string{secret}}

	offset, covered := 0, 0
	for parts := 0; parts < 10; parts++ {
		results, err := reader.Read(context.Background(), []Request{{Action: ActionRead, Path: "long.md", Offset: offset}})
		if err != nil {
			t.Fatal(err)
		}
		part := results[0]
		if part.Problem != "" {
			t.Fatalf("part at %d refused: %s", offset, part.Problem)
		}
		if strings.Contains(part.Content, secret) {
			t.Fatal("a secret reached the role")
		}
		if part.Offset != covered {
			t.Fatalf("part starts at %d, the bytes before it are %d", part.Offset, covered)
		}
		if part.Returned == len(part.Content) {
			t.Fatalf("the redaction did not change the length, so this test proves nothing")
		}
		if !part.Truncated {
			covered += part.Returned
			break
		}
		if want := len(long) - part.Offset - part.Returned; part.Remaining != want {
			t.Fatalf("remaining = %d, want %d", part.Remaining, want)
		}
		if rendered := Render(results, AsEvidence); !strings.Contains(rendered, fmt.Sprintf(`"offset":%d`, part.Offset+part.Returned)) {
			t.Fatalf("the rendering names the wrong next offset: %q", rendered)
		}
		covered += part.Returned
		offset = covered
	}
	if covered != len(strings.TrimRight(long, "\n")) {
		t.Fatalf("the parts covered %d bytes of the file's %d", covered, len(strings.TrimRight(long, "\n")))
	}
}

// A secret is never returned in pieces: a part that would end inside one ends
// before it, a part asked to start inside one starts after it, and neither the
// parts nor any two of them joined hold a piece of it longer than a few bytes.
func TestReaderNeverReturnsAPieceOfASecretAcrossPartsOrFromAnOffset(t *testing.T) {
	t.Parallel()

	const secret = "s3cr3t-value-QWERTYUIOP-zxcvbnmklj"
	// A line length that puts a secret over the end of the first part.
	filler := strings.Repeat("a", MaxContentBytes-10)
	long := filler + secret + "\nordinary words\n" + strings.Repeat("0123456789abcdef\n", 4000)
	repository := newRepository(t, map[string]string{"long.md": long})
	reader := Reader{Process: execution.OSProcessRunner{}, Directory: repository, RedactValues: []string{secret}}

	holdsPiece := func(text string) bool {
		for size := 8; size <= len(secret); size++ {
			for from := 0; from+size <= len(secret); from++ {
				if strings.Contains(text, secret[from:from+size]) {
					return true
				}
			}
		}
		return false
	}
	read := func(offset int) Result {
		results, err := reader.Read(context.Background(), []Request{{Action: ActionRead, Path: "long.md", Offset: offset}})
		if err != nil {
			t.Fatal(err)
		}
		if results[0].Problem != "" {
			t.Fatalf("read at %d refused: %s", offset, results[0].Problem)
		}
		return results[0]
	}

	first := read(0)
	if !first.Truncated || holdsPiece(first.Content) {
		t.Fatalf("the first part is cut %v and holds a piece of the secret %v", first.Truncated, holdsPiece(first.Content))
	}
	if first.Returned != len(filler) {
		t.Fatalf("the first part covers %d bytes, want it to end where the secret starts at %d", first.Returned, len(filler))
	}
	second := read(first.Returned)
	if second.Offset != first.Returned || holdsPiece(second.Content) || holdsPiece(first.Content+second.Content) {
		t.Fatalf("the second part starts at %d and holds a piece of the secret", second.Offset)
	}
	// An offset chosen inside the secret starts after it.
	for _, inside := range []int{len(filler) + 1, len(filler) + len(secret)/2, len(filler) + len(secret) - 1} {
		part := read(inside)
		if part.Offset != len(filler)+len(secret) || holdsPiece(part.Content) {
			t.Fatalf("a read from inside the secret at %d starts at %d and holds a piece of it: %v", inside, part.Offset, holdsPiece(part.Content))
		}
	}
}
