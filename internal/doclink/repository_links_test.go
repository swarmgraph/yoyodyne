package doclink_test

// The link check run over this repository, reporting each broken link to the
// role that owns the document it is written in (internal/governeddoc). It is in
// a package of its own because the governed-document report reaches the
// artifact store, which uses this package to find the files linking to a
// document it retires; the tests beside it that read this package's own
// helpers stay inside it (repository_test.go).

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
	"github.com/mason-bryant/yoyodyne/internal/governeddoc"
)

// repositoryRoot is the checkout these tests run in, reached from the package
// directory.
const repositoryRoot = "../.."

func TestThisRepositoryOwnDocumentationLinksResolve(t *testing.T) {
	t.Parallel()

	documents, err := doclink.Documents(repositoryRoot)
	if err != nil {
		t.Fatalf("Documents() error = %v", err)
	}
	// A walk that found nothing would report no broken links, which is the one
	// way this gate can pass while checking nothing at all.
	if len(documents) == 0 {
		t.Fatal("no Markdown documents were found in this repository; the walk is looking in the wrong place")
	}
	problems, err := doclink.Check(repositoryRoot)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	cfg, err := configurationAt(repositoryRoot, config.Discover)
	if err != nil {
		t.Logf("this repository's configuration could not be read (%v); the default artifact homes decide which broken links are escalated rather than failed", err)
	}
	governeddoc.Report(cfg, linkDefects(problems), t.Errorf, governeddoc.Escalate)
}

// A broken link in a document no developer may edit is escalated, and one in a
// document a developer may edit fails, whether or not the project's
// configuration can be read: every checkout of one commit has to give the same
// answer (docs/designs/documents-pass.md, decision 2), and the forge's checkout
// is one where it may not read.
func TestABrokenLinkIsRoutedTheSameWhetherOrNotTheConfigurationReads(t *testing.T) {
	t.Parallel()

	type outcome struct{ failed, escalated []string }
	run := func(t *testing.T, readable bool) outcome {
		t.Helper()
		root := t.TempDir()
		writeFile(t, root, "docs/designs/a-design.md", "# A design\n\nSee [the gone one](gone.md).\n")
		writeFile(t, root, "docs/guides/a-guide.md", "# A guide\n\nSee [the gone one](gone.md).\n")
		if readable {
			writeFile(t, root, filepath.Join(config.DirectoryName, config.FileName),
				"version: 1\nproduct:\n  id: calc\n  repository: "+root+"\napprovals:\n  brief: human\n  goals: human\n  designs: automatic\n  integration: human\nchecks:\n  - go test ./...\n"+
					"agents:\n  developer:\n    role: developer\n    backend: claude-code\n    model: opus\n")
		}
		// Discovered with no environment and an empty home, so nothing on the
		// machine running the test decides whether a configuration is found.
		home := t.TempDir()
		discover := func(start string) (string, error) {
			return config.DiscoverIn(func(string) string { return "" }, func() (string, error) { return home, nil }, start)
		}
		cfg, err := configurationAt(root, discover)
		if readable && err != nil {
			t.Fatalf("the fixture's configuration did not read: %v", err)
		}
		if !readable && err == nil {
			t.Fatal("a configuration was read where none was written")
		}

		problems, err := doclink.Check(root)
		if err != nil {
			t.Fatalf("Check() error = %v", err)
		}
		var result outcome
		governeddoc.Report(cfg, linkDefects(problems),
			func(format string, args ...any) { result.failed = append(result.failed, fmt.Sprintf(format, args...)) },
			func(format string, args ...any) {
				result.escalated = append(result.escalated, fmt.Sprintf(format, args...))
			})
		return result
	}

	readable := run(t, true)
	unreadable := run(t, false)
	for _, each := range []struct {
		name string
		got  outcome
	}{{"readable", readable}, {"unreadable", unreadable}} {
		if len(each.got.escalated) != 1 || !strings.HasPrefix(each.got.escalated[0], "docs/designs/a-design.md:") {
			t.Errorf("with the configuration %s, escalated = %q, want the design's broken link alone", each.name, each.got.escalated)
		}
		if len(each.got.failed) != 1 || !strings.HasPrefix(each.got.failed[0], "docs/guides/a-guide.md:") {
			t.Errorf("with the configuration %s, failed = %q, want the guide's broken link alone", each.name, each.got.failed)
		}
	}
	if !reflect.DeepEqual(readable, unreadable) {
		t.Errorf("the two checkouts answered differently:\nreadable:   %+v\nunreadable: %+v", readable, unreadable)
	}
}

// linkDefects is each broken link as a defect in the document it is written in,
// one at a time rather than as a count: what a reader needs is the file, the
// line, and the target, and a tally sends them looking.
func linkDefects(problems []doclink.Problem) []governeddoc.Defect {
	defects := make([]governeddoc.Defect, 0, len(problems))
	for _, problem := range problems {
		detail := fmt.Sprintf("line %d: %s", problem.Line, problem.Reason)
		defects = append(defects, governeddoc.Defect{Path: problem.Path, Detail: detail})
	}
	return defects
}

// configurationAt is the configuration governing root, discovered the way the
// commands discover it, or why it could not be read. It is read rather than
// assumed because which directories are artifact homes is the project's to say,
// and a hardcoded list would route a moved home to nobody.
//
// Where it cannot be read, as in a checkout that lacks something loading it
// needs, it is the default artifact homes rather than none. With no homes
// nothing is protected and every broken link fails, so the same commit would
// fail in one checkout and pass in another over a document no developer's
// change may mend. The configuration is itself a protected path, so why it did
// not read is not this check's to diagnose.
func configurationAt(root string, discover func(string) (string, error)) (config.Config, error) {
	fallback := config.Config{Product: config.DefaultArtifactHomes()}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return fallback, err
	}
	discovered, err := discover(absolute)
	if err != nil {
		return fallback, err
	}
	if discovered == "" {
		return fallback, fmt.Errorf("no configuration governs %s", absolute)
	}
	loaded, err := config.Load(discovered)
	if err != nil {
		return fallback, err
	}
	return loaded, nil
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
