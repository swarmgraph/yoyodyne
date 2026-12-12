package composition

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// listedGuideFolders are the guide folders whose every Markdown file this
// project's product.shipped_documentation names, as the comment above that list
// in .yoyodyne/config.yaml says. The briefing skips a listed path that does not
// exist without a word, and nothing else compares the list with the folders, so
// a guide added or moved without editing the list is one the Lead Product
// Manager silently stops being shown.
var listedGuideFolders = []string{
	"docs/guides/work",
	"docs/guides/providers",
	"docs/guides/configuration",
	"docs/guides/documents",
}

func TestShippedDocumentationNamesEveryGuideInTheListedFolders(t *testing.T) {
	t.Parallel()

	declared, err := config.Load(repositoryConfigPath)
	if err != nil {
		t.Fatalf("Load(%s) error = %v", repositoryConfigPath, err)
	}
	guides, err := markdownUnder(repositoryRoot, listedGuideFolders)
	if err != nil {
		t.Fatal(err)
	}
	if len(guides) == 0 {
		t.Fatalf("found no Markdown under %s; the list is being held against nothing", strings.Join(listedGuideFolders, ", "))
	}
	for _, problem := range shippedDocumentationProblems(repositoryRoot, declared.Product.ShippedDocumentation, guides) {
		t.Error(problem)
	}
}

// The check above passes on this repository, so these cases are what show it
// fails naming the file in each of the two ways the list can go wrong.
func TestShippedDocumentationProblemsNameTheFile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for _, name := range []string{"docs/guides/work/a.md", "docs/guides/work/b.md", "docs/guides/work/notes.txt"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte("# guide\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	guides, err := markdownUnder(root, []string{"docs/guides/work"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(guides, []string{"docs/guides/work/a.md", "docs/guides/work/b.md"}) {
		t.Fatalf("markdownUnder() = %v, want the two Markdown files only", guides)
	}

	if problems := shippedDocumentationProblems(root, []string{"docs/guides/work/a.md", "./docs/guides/work/b.md"}, guides); len(problems) != 0 {
		t.Errorf("a list naming every guide reported %v", problems)
	}

	problems := shippedDocumentationProblems(root, []string{"docs/guides/work/a.md", "docs/guides/work/gone.md"}, guides)
	if len(problems) != 2 {
		t.Fatalf("problems = %v, want one missing guide and one missing path", problems)
	}
	if !strings.Contains(problems[0], "docs/guides/work/b.md") || !strings.Contains(problems[0], "does not name") {
		t.Errorf("first problem = %q, want it to name the unlisted guide", problems[0])
	}
	if !strings.Contains(problems[1], "docs/guides/work/gone.md") || !strings.Contains(problems[1], "does not exist") {
		t.Errorf("second problem = %q, want it to name the listed path that does not exist", problems[1])
	}
}

// markdownUnder returns every Markdown file under the folders, as
// slash-separated paths relative to root, sorted.
func markdownUnder(root string, folders []string) ([]string, error) {
	var found []string
	for _, folder := range folders {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(folder)), func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(name, ".md") {
				return nil
			}
			relative, err := filepath.Rel(root, name)
			if err != nil {
				return err
			}
			found = append(found, filepath.ToSlash(relative))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(found)
	return found, nil
}

// shippedDocumentationProblems says, one sentence per file, which guide the
// list leaves out and which listed path does not exist under root.
func shippedDocumentationProblems(root string, listed, guides []string) []string {
	named := make(map[string]bool, len(listed))
	for _, entry := range listed {
		named[path.Clean(filepath.ToSlash(entry))] = true
	}
	var problems []string
	for _, guide := range guides {
		if !named[guide] {
			problems = append(problems, "product.shipped_documentation in .yoyodyne/config.yaml does not name "+guide+
				"; every Markdown guide under "+strings.Join(listedGuideFolders, ", ")+" is listed there, or the Lead Product Manager is not shown it")
		}
	}
	for _, entry := range listed {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(entry))); err != nil {
			problems = append(problems, "product.shipped_documentation in .yoyodyne/config.yaml names "+entry+
				", which does not exist; the briefing skips it without a word, so repoint or remove it")
		}
	}
	return problems
}
