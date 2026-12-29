package trackertest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const repositoryRoot = "../../.."

// No test outside this package makes a scratch tracker for itself, which would
// put it outside the limit on how many are held at once and make one more
// tracker on the disk. It reads every Go test file, and the test helper
// packages that import testing, for a call or a list whose arguments hold the
// word bd followed directly by init.
//
// It does not see a program name held in a variable, or a shell line that runs
// `bd init`. The product's own code is not read: the tracker client's rebuild
// of a store runs bd init inside a test that already holds a place.
func TestEveryScratchTrackerComesFromThisPackage(t *testing.T) {
	t.Parallel()

	var refused []string
	files := token.NewFileSet()
	err := filepath.WalkDir(repositoryRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(repositoryRoot, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if entry.IsDir() {
			name := entry.Name()
			if relative == "internal/beads/trackertest" || relative != "." && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "_test.go") || importsTesting(parsed) {
			for _, line := range initialisations(files, parsed) {
				refused = append(refused, fmt.Sprintf("%s:%d", relative, line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(refused) > 0 {
		t.Errorf("these make a scratch tracker with a bd init of their own; use trackertest.New, or trackertest.Init where the test needs its own arguments:\n%s", strings.Join(refused, "\n"))
	}
}

func importsTesting(file *ast.File) bool {
	return slices.ContainsFunc(file.Imports, func(imported *ast.ImportSpec) bool { return imported.Path.Value == `"testing"` })
}

// initialisations is the line of each call or list in a file that holds the
// word bd followed directly by init.
func initialisations(files *token.FileSet, file *ast.File) []int {
	var lines []int
	ast.Inspect(file, func(node ast.Node) bool {
		var words []ast.Expr
		switch value := node.(type) {
		case *ast.CallExpr:
			words = value.Args
		case *ast.CompositeLit:
			words = value.Elts
		}
		for index := 1; index < len(words); index++ {
			if isWord(words[index-1], "bd") && isWord(words[index], "init") {
				lines = append(lines, files.Position(words[index].Pos()).Line)
			}
		}
		return true
	})
	return lines
}

func isWord(expression ast.Expr, word string) bool {
	literal, ok := expression.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return false
	}
	value, err := strconv.Unquote(literal.Value)
	return err == nil && value == word
}

// The check has to recognise the shapes a test makes a tracker in, and pass
// what is not one, or it would pass everything.
func TestInitialisationsFindsEachShape(t *testing.T) {
	t.Parallel()

	const source = `package sample

func calls() {
	run(t, project, "bd", "init")                        // line 4
	exec.Command("bd", "init", "--prefix", "calc")       // line 5
	_ = [][]string{{"git", "init"}, {"bd", "init"}}      // line 6

	run(t, project, "bd", "list")
	run(t, project, "git", "init")
	trackertest.Init(t, project)
	c.run(ctx, "init", "bd")
}
`
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "sample_test.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if lines := initialisations(files, parsed); !slices.Equal(lines, []int{4, 5, 6}) {
		t.Fatalf("initialisations found lines %v, want 4, 5 and 6", lines)
	}
}
