package beads

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// batchedShowAllowed lists the files that may still pass several work-item ids
// to one `bd show`, each with the reason it may. It is empty, and an entry is a
// file that has to say why it cannot read through ShowMany. The check below
// fails on an entry whose file no longer does it, so the list never names a
// file it no longer needs to.
var batchedShowAllowed = map[string]string{}

// batchedShowRemedy is what a failure tells the author to use instead.
const batchedShowRemedy = "read several items with Client.ShowMany, which asks the tracker once with `bd list --id=<first>,<second>,...`; a `bd show` holds the store about half a second for each item it names (docs/history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md)"

// No code outside the allowed list asks the tracker's show command for more
// than one work item. bd serves one command at a time, and a `bd show` naming
// twenty items held the store about eleven seconds where `bd list --id` of the
// same items took under half a second, so every listing queued behind it ran out
// its time limit. Test files are left out: their arguments are fixtures handed
// to a stub, never a call on the store.
func TestNoCodeShowsSeveralWorkItemsInOneCall(t *testing.T) {
	t.Parallel()
	root := batchedShowModuleRoot(t)
	found := map[string][]string{}
	files := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		relative = filepath.ToSlash(relative)
		for _, line := range batchedShows(files, parsed) {
			found[relative] = append(found[relative], relative+":"+line)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var refused []string
	for file, lines := range found {
		if _, allowed := batchedShowAllowed[file]; !allowed {
			refused = append(refused, lines...)
		}
	}
	slices.Sort(refused)
	if len(refused) > 0 {
		t.Errorf("these pass several work-item ids to the tracker's show command; %s:\n%s", batchedShowRemedy, strings.Join(refused, "\n"))
	}
	for file := range batchedShowAllowed {
		if len(found[file]) == 0 {
			t.Errorf("%s is allowed to pass several ids to `bd show` but no longer does; take it off batchedShowAllowed", file)
		}
	}
}

// The check has to recognise the shapes a batched show is written in and pass
// the ones that are not one, or it would pass everything.
func TestBatchedShowsFindsEachShape(t *testing.T) {
	t.Parallel()
	const source = `package sample

func calls(c client, m git, ids []string, first, second, id, commit, path string) {
	c.run(ctx, "show", first, second, "--json")                     // line 4: two ids
	c.run(ctx, append([]string{"show", "--json"}, ids...)...)       // line 5: ids spread
	_ = []string{"show", first, "--json", second}                   // line 6: two ids around a flag
	c.run(ctx, "show", ids[0], ids[1])                              // line 7: two ids by index
	c.run(ctx, "show", ids...)                                      // line 8: ids spread

	c.run(ctx, "show", id, "--json")                                // one id
	_ = []string{"show"}                                            // none
	m.run(ctx, "-C", root, "show", "-s", "--format=%ct", commit)    // git, one commit
	m.run(ctx, "show", commit+":"+path)                             // git, one file
	_ = []string{"log", "show", "ls-files", "rev-parse"}            // a list of git verbs
	c.run(ctx, "list", "--json", "--id="+strings.Join(ids, ","))    // the listing form
}
`
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "sample.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, found := range batchedShows(files, parsed) {
		line, err := strconv.Atoi(strings.SplitN(found, ":", 2)[0])
		if err != nil {
			t.Fatalf("finding %q does not start with its line", found)
		}
		lines = append(lines, line)
	}
	if want := []int{4, 5, 6, 7, 8}; !slices.Equal(lines, want) {
		t.Fatalf("batchedShows found lines %v, want %v: %v", lines, want, batchedShows(files, parsed))
	}
}

// batchedShows names, by line, each place in a file whose argument list for a
// command starts its tracker part with "show" and goes on to name more than one
// item. An argument list is a call's arguments or a string slice written out,
// and an append onto a written-out slice continues it. After "show", a string
// written in full is a flag or another verb rather than an item -- code reads
// the items it was handed, and a list of Git's verbs (ls-files, rev-parse) has
// the shape of ids -- so it is not counted; any other expression is one item,
// and one spread with "..." may be any number.
func batchedShows(files *token.FileSet, parsed *ast.File) []string {
	var found []string
	seen := map[token.Pos]bool{}
	note := func(at token.Pos, args []ast.Expr, spread bool) {
		if seen[at] {
			return
		}
		ids, many := showIDs(args, spread)
		if ids > 1 || many {
			seen[at] = true
			found = append(found, strconv.Itoa(files.Position(at).Line)+": `bd show` naming "+describeShowIDs(ids, many))
		}
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.CallExpr:
			if name, ok := node.Fun.(*ast.Ident); ok && name.Name == "append" && len(node.Args) > 0 {
				if written, ok := node.Args[0].(*ast.CompositeLit); ok {
					args := append(slices.Clone(written.Elts), node.Args[1:]...)
					note(node.Pos(), args, node.Ellipsis.IsValid())
					seen[written.Pos()] = true
					return true
				}
			}
			note(node.Pos(), node.Args, node.Ellipsis.IsValid())
		case *ast.CompositeLit:
			note(node.Pos(), node.Elts, false)
		}
		return true
	})
	return found
}

// showIDs counts the items an argument list names after its "show", and
// reports whether its last argument is spread and so may name any number.
func showIDs(args []ast.Expr, spread bool) (int, bool) {
	start := slices.IndexFunc(args, func(arg ast.Expr) bool {
		word, ok := writtenString(arg)
		return ok && word == "show"
	})
	if start < 0 {
		return 0, false
	}
	ids := 0
	for index, arg := range args[start+1:] {
		if spread && start+1+index == len(args)-1 {
			return ids, true
		}
		if _, ok := writtenString(arg); !ok {
			ids++
		}
	}
	return ids, false
}

func describeShowIDs(ids int, many bool) string {
	if many {
		return "a spread list of ids"
	}
	return strconv.Itoa(ids) + " ids"
}

// writtenString is the value of a string written in full in the source.
func writtenString(expression ast.Expr) (string, bool) {
	literal, ok := expression.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	return value, err == nil
}

// batchedShowModuleRoot is the directory holding go.mod, above this package.
func batchedShowModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the tracker package")
		}
		dir = parent
	}
}
