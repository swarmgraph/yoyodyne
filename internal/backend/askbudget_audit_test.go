package backend

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every provider request the harness builds asks the budget (RunRequest's
// AskBudget), because the process runner refuses a provider call that never
// asked. A request built without it would be refused when it ran, so this
// fails the build's tests instead of a conversation or a run in production.
// It reads every request written as a literal outside the tests; a request
// copied from another and changed keeps the field it was copied with.
func TestEveryProviderRequestTheHarnessBuildsAsksTheBudget(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	found := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "testdata", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(content)
		for _, opening := range []string{"backend.RunRequest{", "backendapi.RunRequest{"} {
			for offset := 0; ; {
				index := strings.Index(text[offset:], opening)
				if index < 0 {
					break
				}
				start := offset + index + len(opening)
				literal := closingBrace(text[start:])
				offset = start
				if strings.TrimSpace(literal) == "" {
					continue
				}
				found++
				if !strings.Contains(literal, "AskBudget:") {
					t.Errorf("%s: a provider request is built without AskBudget, so the process runner would refuse it", path)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read the module: %v", err)
	}
	if found == 0 {
		t.Fatal("found no provider request to check, so this test checks nothing")
	}
}

// closingBrace is the text of a composite literal up to its closing brace.
func closingBrace(text string) string {
	depth := 1
	for index, char := range text {
		switch char {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[:index]
			}
		}
	}
	return text
}
