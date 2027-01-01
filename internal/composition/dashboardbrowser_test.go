package composition

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The dashboard browser tests' list chooses them for a change touching the
// dashboard, its sample data server, its sample data or the tests, the one
// dashboard's page, what the Workflow page's picture and words are made from,
// and for a change to the list itself, and for nothing else.
func TestTheDashboardBrowserCheckRunsOnlyForTheDashboard(t *testing.T) {
	t.Parallel()

	patterns, err := checks.ReadPathPatterns(repositoryRoot, "scripts/dashboard-browser.paths")
	if err != nil {
		t.Fatalf("ReadPathPatterns() error = %v", err)
	}
	for _, test := range []struct {
		changed string
		runs    bool
	}{
		{changed: "internal/dashboard/assets/dashboard.js", runs: true},
		{changed: "internal/dashboard/assets/dashboard.css", runs: true},
		{changed: "internal/dashboard/server.go", runs: true},
		{changed: "internal/dashboard/fixtureserver/main.go", runs: true},
		{changed: "internal/dashboard/testdata/fixtures/standing-busy.json", runs: true},
		{changed: "internal/dashboard/browser/tests/ready.spec.js", runs: true},
		{changed: "scripts/dashboard-browser.paths", runs: true},
		{changed: "internal/machinedash/assets/machinedash.js", runs: true},
		{changed: "internal/machinedash/assets/page.html", runs: true},
		{changed: "internal/machinedash/server.go", runs: false},
		{changed: "internal/machinedash/view.go", runs: false},
		{changed: "internal/workflow/drawing/layout.go", runs: true},
		{changed: "internal/workflow/drawing/picture.css", runs: true},
		{changed: "internal/workflow/handoffs/list.go", runs: true},
		{changed: "internal/readmodel/workflowpicture.go", runs: true},
		{changed: "internal/readmodel/workflowpicturemodels.go", runs: true},
		{changed: "internal/readmodel/workflowpicturemay.go", runs: true},
		{changed: "internal/readmodel/runsteps.go", runs: true},
		{changed: "internal/orchestrator/runsteps.go", runs: true},
		{changed: "internal/orchestrator/delivery.yaml", runs: true},
		{changed: "internal/orchestrator/delivery-human-approval.yaml", runs: true},
		{changed: "internal/orchestrator/declarative.go", runs: false},
		{changed: "internal/rolecapability/bundles.go", runs: true},
		{changed: "internal/config/changelanding.go", runs: true},
		{changed: "internal/config/drawable.go", runs: true},
		{changed: "internal/config/drawablekeys.go", runs: true},
		{changed: "internal/config/cheaperfirst.go", runs: true},
		{changed: "internal/config/cichecks.go", runs: true},
		{changed: "internal/config/slotrouting.go", runs: true},
		{changed: "internal/config/subagents.go", runs: true},
		{changed: "internal/config/reviewermodels.go", runs: true},
		{changed: "internal/config/builtin/v1/bundle.yaml", runs: true},
		{changed: "internal/config/builtin/v1/personas/developer.md", runs: false},
		{changed: "internal/config/config.go", runs: false},
		{changed: "internal/config/mcp.go", runs: false},
		{changed: "internal/workflow/compile.go", runs: false},
		{changed: "internal/readmodel/standing.go", runs: false},
		{changed: "internal/cli/status.go", runs: false},
		{changed: "docs/developing-yoyo.md", runs: false},
	} {
		if _, runs := checks.Touching(patterns, []string{test.changed}); runs != test.runs {
			t.Errorf("a change to %s runs make dashboard-browser = %v, want %v", test.changed, runs, test.runs)
		}
	}
}

// Run the repository's three dashboard browser targets through the harness's own
// check runner over a stand-in node and go, in a folder of the test's own, so
// the recipes and the runner's reading of them are what these cases hold to
// account. Node, the packages, or Chromium missing is a check that could not
// run, naming what to install; with all three there, the tests are run, and
// their result is the check's, except that tests which exit zero having run
// none, or without saying how many ran, fail with a line naming why. The
// one-process target alone starts them with DASHBOARD_BROWSER_ONE_PROCESS set
// to 1.
func TestTheDashboardBrowserTargetsSayWhenTheyCouldNotRun(t *testing.T) {
	t.Parallel()

	requireTool(t, "make")
	makefile, err := filepath.Abs(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	const install = "npm install --no-package-lock --ignore-scripts && npx playwright install chromium"
	for _, scenario := range []struct {
		name      string
		noNode    bool
		packages  bool
		chromium  bool
		testsExit string
		// ran is what the stand-in for the tests writes to the file the
		// Makefile names in DASHBOARD_BROWSER_COUNT; "-" writes nothing.
		ran         string
		passed      bool
		couldNotRun string
		// failed is a line the check's output must hold, naming why it failed.
		failed string
	}{
		{
			name:        "no node",
			noNode:      true,
			couldNotRun: "node is not on the PATH, so the dashboard's browser tests cannot start; install Node, then in browser run: " + install,
		},
		{
			name:        "no packages",
			couldNotRun: "the Playwright packages are not installed in browser; there, run: " + install,
		},
		{
			name:        "no Chromium",
			packages:    true,
			couldNotRun: "the Chromium that Playwright drives is not installed (it looked for /nowhere/chromium); in browser, run: npx playwright install chromium",
		},
		{
			name:      "the tests pass",
			packages:  true,
			chromium:  true,
			testsExit: "0",
			ran:       "2",
			passed:    true,
		},
		{
			name:      "a test fails",
			packages:  true,
			chromium:  true,
			testsExit: "1",
			ran:       "2",
		},
		{
			name:      "no test ran",
			packages:  true,
			chromium:  true,
			testsExit: "0",
			ran:       "0",
			failed:    "the dashboard browser check failed: no browser test ran, so nothing was checked",
		},
		{
			name:      "the tests never said how many ran",
			packages:  true,
			chromium:  true,
			testsExit: "0",
			ran:       "-",
			failed:    "the dashboard browser check failed: the browser tests ended without saying how many of them ran, so nothing shows a browser test ran",
		},
	} {
		for _, target := range []struct {
			name       string
			args       string
			oneProcess string
		}{
			{name: "dashboard-browser", args: "test"},
			{name: "dashboard-browser-ready", args: "test --project desktop --grep @ready"},
			{name: "dashboard-browser-one-process", args: "test", oneProcess: "1"},
		} {
			t.Run(scenario.name+"/"+target.name, func(t *testing.T) {
				t.Parallel()

				root := t.TempDir()
				browser := filepath.Join(root, "browser")
				if err := os.MkdirAll(browser, 0o700); err != nil {
					t.Fatal(err)
				}
				if scenario.packages {
					pkg := filepath.Join(browser, "node_modules", "@playwright", "test")
					if err := os.MkdirAll(pkg, 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"@playwright/test","version":"1.56.1"}`), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				ran := filepath.Join(root, "ran.txt")
				oneProcess := filepath.Join(root, "one-process.txt")
				chromium := "echo /nowhere/chromium; exit 1"
				if scenario.chromium {
					chromium = "exit 0"
				}
				node := filepath.Join(root, "node")
				count := ""
				if scenario.ran != "-" {
					count = "printf '%s\\n' '" + scenario.ran + "' > \"$DASHBOARD_BROWSER_COUNT\"\n"
				}
				stand := "#!/bin/sh\n" +
					"if [ \"$1\" = -e ]; then " + chromium + "; fi\n" +
					"printf '%s\\n' \"$*\" > '" + ran + "'\n" +
					"printf '%s' \"$DASHBOARD_BROWSER_ONE_PROCESS\" > '" + oneProcess + "'\n" +
					count +
					"if [ '" + scenario.testsExit + "' != 0 ]; then echo '  1 failed'; echo '    [desktop] › tests/ready.spec.js:9:1 › the page loads with its token'; fi\n" +
					"exit " + scenario.testsExit + "\n"
				if err := os.WriteFile(node, []byte(stand), 0o700); err != nil {
					t.Fatal(err)
				}
				if scenario.noNode {
					node = filepath.Join(root, "no-node-here")
				}
				cache := filepath.Join(root, "cache")
				goCommand := filepath.Join(root, "go")
				if err := os.WriteFile(goCommand, []byte("#!/bin/sh\nif [ \"$1\" = env ]; then echo '"+cache+"'; exit 0; fi\nexit 1\n"), 0o700); err != nil {
					t.Fatal(err)
				}
				results, _, err := (checks.Runner{Process: execution.OSProcessRunner{}}).Run(
					context.Background(),
					checks.Request{
						RunID:     "run-0123456789abcdef0123456789abcdef",
						Directory: root,
						Commands:  []string{"make --no-print-directory -f '" + makefile + "' " + target.name + " DASHBOARD_BROWSER=browser NODE='" + node + "' GO='" + goCommand + "' VERSION=dashboard-browser-test"},
						Env:       []string{"MAKEFLAGS=", "MFLAGS=", "MAKELEVEL=0", "DASHBOARD_BROWSER_ONE_PROCESS="},
					},
					func(execution.Event) error { return nil },
				)
				if err != nil {
					t.Fatalf("Run() error = %v", err)
				}
				if len(results) != 1 {
					t.Fatalf("results = %#v, want one", results)
				}
				result := results[0]
				if result.Passed != scenario.passed || result.CouldNotRun != scenario.couldNotRun {
					t.Fatalf("result passed = %v, could not run = %q; want %v, %q\noutput:\n%s", result.Passed, result.CouldNotRun, scenario.passed, scenario.couldNotRun, checks.FailureOutput(result))
				}
				if scenario.failed != "" && !strings.Contains(checks.FailureOutput(result), scenario.failed) {
					t.Fatalf("the check's output does not say %q:\n%s", scenario.failed, checks.FailureOutput(result))
				}
				said, err := os.ReadFile(ran)
				switch {
				case scenario.couldNotRun != "":
					if err == nil {
						t.Fatalf("the tests were started (%q) although the check could not run", said)
					}
				case err != nil:
					t.Fatalf("the tests were never started: %v", err)
				case strings.TrimSpace(string(said)) != "node_modules/@playwright/test/cli.js "+target.args:
					t.Fatalf("the tests were started as %q, want Playwright's own command with %q", said, target.args)
				}
				if scenario.couldNotRun == "" {
					set, err := os.ReadFile(oneProcess)
					if err != nil {
						t.Fatal(err)
					}
					if string(set) != target.oneProcess {
						t.Fatalf("the tests were started with DASHBOARD_BROWSER_ONE_PROCESS=%q, want %q", set, target.oneProcess)
					}
				}
			})
		}
	}
}
