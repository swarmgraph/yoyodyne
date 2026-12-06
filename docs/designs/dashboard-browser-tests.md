---
id: dashboard-browser-tests
kind: design
title: 'Browser tests for the dashboard: Playwright and Chromium, run by the harness, against long sample data'
supports:
    - v1-goals
covers:
    - internal/dashboard/fixtureserver
    - internal/dashboard/testdata
checked_at: d33343df3300f12daa38f5f54d44bffddabfdbe0
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-04T03:08:18.569118Z
      reason: 'yoyodyne-9515.1: the browser test design the operator asked for on December 3, 2026: Playwright 1.56.1 and its Chromium, packages through an install step, tests run outside the developer sandbox as a path check and an environment, a long sample built by the existing sample data server, the first five checks, the exact configuration the operator''s assistant adds, and four build pieces in order. Resent with four hyphenated words reworded after the word check refused the first copy.'
    - action: amended
      by: architect
      at: 2026-12-04T06:53:59.859183Z
      reason: 'yoyodyne-9515: rules on the developer''s report from the first browser checks piece (yoyodyne-le39) that Chromium starts inside the developer sandbox as one process. A developer may run the tests that way before submitting, as its own evidence; the harness''s normal run outside the sandbox stays the only check that decides a change. Resent after the word check refused one hyphenated compound.'
    - action: amended
      by: architect
      at: 2026-12-05T04:38:35.497724Z
      reason: 'yoyodyne-edwk, from the developer''s report d802c696: the one-process run now keeps one page per worker through Playwright''s undocumented option _optionContextReuseMode, so this section no longer says nothing else in the configuration changes; it records the option, why it is accepted for the developer''s own run only, and that a Playwright upgrade reruns the one-process target.'
    - action: amended
      by: architect
      at: 2026-12-05T04:59:26.103455Z
      reason: 'Approves amendment-4ea38d39 from the fix for the browser check that could pass without running a browser (yoyodyne-6bvw): a run where no test ran or Chromium did not start fails with its own line, and every run ends with counts in total and for each sample. It governs the harness''s run only; the developer''s one-process run keeps its rule that Chromium not starting says nothing against the change.'
    - action: amended
      by: architect
      at: 2026-12-06T12:37:10.597653Z
      reason: 'yoyodyne-9515.4, from reviewer report 1e56b0d9: the dashboard check piece adds a Go test that fails make test while any browser test is marked as expected to fail. This section still described marking a check today''s page fails as the normal way to add one. It now rules that no mark may stay on main: a new check the page fails lands with the fix that makes it pass, or its problem is admitted as work of its own. It also says why a mark tied to an open item was rejected. Resent after the word check refused one hyphenated compound.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-04T03:08:18.569118Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5053, for document-5053.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-04T06:53:59.859183Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5083, for document-5083.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-12-05T04:38:35.497724Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5168, for document-5168.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-12-05T04:59:26.103455Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5172, for document-5172.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-12-06T12:37:10.597653Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5201, for document-5201.1 under the automatic approval policy
---
# Browser tests for the dashboard

The dashboard is tested today by running its script under Node against an imitation of a browser written for these tests, and comparing what it draws with saved copies under `internal/dashboard/testdata/renders`. Nothing in that path loads the stylesheet or lays the page out, so it cannot see the problems the operator reported on December 3, 2026: lists that fold in four different ways, lists that never shorten, columns too narrow to read, and text running off the page. The saved copies even show closed lists as open.

This design adds tests that open the real page in a real browser. It serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md) (the harness's surfaces read clearly) and is the first piece of the dashboard epic (yoyodyne-9515). The page itself is described in [the observability and dashboard design](observability-and-dashboard.md); this design changes nothing the page does.

The existing Node render tests stay. They are fast, run in `make test`, and check what the script draws for every state. The browser tests check what a person sees: order, folding, length and fit.

## Decisions

### The tool: Playwright Test, pinned exactly, driving Chromium

The tests use Playwright Test (`@playwright/test`) at exactly version 1.56.1, driving the Chromium build that version installs. Chromium runs with no window.

Rejected:

- **chromedp, driving Chrome from Go tests.** It keeps the tests in the project's main language, but it needs a Chrome installed for the whole machine at a version nobody pins, and it has no built-in way to start a server before the tests, wait for the page, or run the same tests at two screen sizes. Each of those would be written here and kept here.
- **Saved screenshots compared pixel by pixel.** Font drawing differs between machines and macOS releases, so such tests fail on changes nobody made. The checks below measure the page instead. A screenshot is taken only when a check fails, to help whoever repairs it.
- **Safari and Firefox as well.** Each is another install for the whole machine and another run of every check. Chromium alone finds every problem in the operator's list. Another browser can be added later as another Playwright project.

The browser version needs no choice of its own: `npx playwright install chromium`, run beside the pinned package, installs the one Chromium build that Playwright release was made for. Moving to a newer Playwright is an ordinary change to `package.json` followed by the same one-time install.

### How the packages reach a run: an install step, with no lock file

A developer run cannot reach the package registry, so the packages come from an install step the project declares, which the harness runs with the network before anything uses them ([the configuration guide for runs](../configuration/runs.md), under installing a project's dependencies).

The packages live in their own folder, `internal/dashboard/browser`, with their own `package.json` and their own `node_modules`, so nothing about Node touches the rest of the repository. `package.json` names `@playwright/test` at an exact version and nothing else.

There is no lock file. A lock file has to be written by a program that reads the registry, and no role can run one. Without it, the packages are still fixed: `@playwright/test` names an exact `playwright`, which names an exact `playwright-core`, and its one optional package is pinned exactly too. The install runs with `--no-package-lock`, so npm writes no lock file into the checkout, and with `--ignore-scripts`, so nothing the packages carry runs on install. If a later version adds a dependency that is not pinned exactly, the change moving to it adds a lock file, written by the operator's assistant, which can reach the registry.

**Cost to every run.** The install step runs once in every new worktree, including runs that never touch the dashboard, because the harness cannot tell in advance which runs will. From the project's package cache it takes seconds. One risk comes with it: the first time the step runs on this machine, a failure holds every item for the development manager rather than only dashboard items, because the harness has no record of a successful install yet to tell the machine's fault from the change's. The operator's assistant runs the same command once by hand before the configuration lands (below), so a broken command is found then.

### Where the tests run: outside the developer's sandbox, in two ways

The check that decides whether a change passes runs where the harness runs its own checks, outside the developer's sandbox, with Chromium working normally. Chromium as it normally starts will not start inside the developer's sandbox: it cannot create the socket file it makes on start.

They run in two ways, and both are needed:

1. **As a check for every change that touches the dashboard.** A path check runs `make dashboard-browser` for any change touching a path in `scripts/dashboard-browser.paths`, which lists `/internal/dashboard/` and the paths file itself. Without this, a dashboard change whose item names no environment would never be tested in a browser.
2. **As an environment named by the epic's own items.** An environment called `dashboard browser` makes the machine install visible. Before the developer's first turn, its check finds out whether Chromium is there. If it is not, the item is held with the install command quoted, instead of the developer working on something nobody can test. The development manager writes `Environments: dashboard browser (criteria ...)` on each fix piece of the dashboard epic.

An item that names the environment and touches the dashboard runs the suite twice, once as its environment test and once as the path check. That costs about a minute and is accepted rather than adding a rule to skip one.

When Chromium or the packages are missing, `make dashboard-browser` prints a line starting `yoyo check could not run:` that names what is missing and the install command, and exits non-zero. Following the harness's rule for checks that could not run, that spends no repair attempt and does not stop the change. Only a check that ran and failed fails the change.

**When nothing ran.** Added December 4, 2026, from the developer's proposal on the fix for the browser check that could pass without running a browser (yoyodyne-6bvw). A run that finds the packages and Chromium present but in which Chromium did not start, or no test ran at all, is a failed check, never a pass: `make dashboard-browser` prints a line starting `the dashboard browser check failed:` that names the cause, such as Chromium not starting, the sample data server not starting, or no test found, and exits non-zero. The packages and Chromium being present is what separates this from the line above: with the tools there, a run that tested nothing has been broken by something in the repository, so it fails the change like any failed test. Every run ends with a count of the tests that ran and how they ended (passed, failed, expected to fail, skipped), in total and for each sample (`quiet`, `busy`, `long`), so a run that tested less than it should is visible from its last lines. The fix for the browser check that could pass without running a browser (yoyodyne-6bvw) builds this in the Makefile and the test reporter.

Not covered, and said here so nobody assumes otherwise: the merge queue runs its own list of checks (`merge_queue_checks`), which does not include path checks, so the browser tests do not run on the combined merge candidate. GitHub's checks do not run them either. A dashboard break that appears only when two changes are combined is found by the next dashboard change's check.

#### A developer's own run, with Chromium as one process

Added December 4, 2026, from the developer's report on the first checks piece (yoyodyne-le39): Chromium does start inside the developer's sandbox when it is launched with its `--single-process` option, which runs the whole browser as one process. The rest of this section is the ruling on that.

**Decided.** A developer may run the same tests inside its own run, with Chromium as one process, to see their result before it submits:

- `playwright.config.js` adds `--single-process` to Chromium's launch arguments when the environment variable `DASHBOARD_BROWSER_ONE_PROCESS` is `1`, and only then. With the same variable, and only then, it also keeps one page for each test worker, as the next paragraph says. Nothing else in the configuration changes with it.
- A Makefile target `dashboard-browser-one-process` runs every test in both windows with that variable set, after the same check of the packages and Chromium that `dashboard-browser` makes, printing the same `yoyo check could not run:` line when either is missing.
- A developer whose change touches `internal/dashboard` runs `make dashboard-browser-one-process` before it submits and records the result as its own evidence, as it records any other check it ran.

**One page for each worker.** Added December 4, 2026, from the developer's report on the fix for the false failures of this run (yoyodyne-edwk). Chromium run as one process closes whenever a second page opens in the same browser, which failed about half the tests whatever the change did. In this mode the configuration sets Playwright's option `_optionContextReuseMode`, so each worker keeps one page and reuses it from test to test. The option is not in Playwright's documentation; it works on the pinned 1.56.1. It is accepted because it touches only the developer's own run, which decides nothing: the harness's run never sets the variable, so it never uses the option. The run's summary says how many tests ran, and lists apart any test that failed because Chromium closed, so such a failure is never read as the change's.

**When nothing ran in this run.** The counts in total and for each sample, described under When nothing ran above, end this run too, with the tests failed by Chromium closing counted apart. If Chromium did not start as one process, this run prints a line starting `the dashboard browser run could not start Chromium as one process:` with what Chromium reported, not the failed line the harness's run prints, because here that says nothing against the change, as When it breaks below says. If Chromium started and still no test ran, it prints `the dashboard browser check failed:` like the harness's run, because that is not Chromium's doing.

**Moving to a newer Playwright.** The change that moves `package.json` to a newer Playwright also runs `make dashboard-browser-one-process` and records the result. If the newer release has dropped the option, the failures from Chromium closing come back, listed apart as above; that is not a failure of that change, and mending the developer's run is ordinary dashboard work admitted on its own.

**What that result is not.** It is the developer's evidence, never the check. Chromium describes running as one process as unsupported and meant for debugging: memory is shared between what are normally separate processes, and parts of the browser's own security work differently. A change passes or fails the browser tests only on `make dashboard-browser` run by the harness outside the sandbox, as above. Neither the path check nor the environment ever sets `DASHBOARD_BROWSER_ONE_PROCESS`. A reviewer reads the developer's result as a sign the change was tried, and judges the browser tests by the harness's run.

**When it breaks.** If Chromium crashes or will not start as one process, that says nothing against the change. The developer records what happened and submits; the harness's run decides. Neither the developer nor the reviewer treats such a crash as a failed check, and no repair attempt is spent on it.

**Rejected.**

- **Leaving it unsupported.** Every fix piece of the dashboard epic would learn its browser result only after it submits, and each miss would cost a repair round. The one-process run costs nothing to the harness and catches most layout mistakes earlier.
- **Running the harness's check as one process too.** That would make the check that decides a change run in a mode Chromium itself does not support, to save nothing: the harness's own checks already run outside the sandbox, where Chromium starts normally.
- **Keeping one page for each worker through a test fixture of our own instead of the undocumented option.** It would rely only on documented Playwright, but every test file would have to use the project's own fixture rather than Playwright's, for both runs, to serve a run that decides nothing. If the option goes away in a later release, that fixture is the way to mend it.
- **One failed line for every run, as first proposed.** In the developer's run, Chromium not starting as one process would then read as a failed check, which is exactly what When it breaks says it is not.
- **Treating a run that tested nothing as a pass.** That is how a browser check could pass without running a browser at all.

**Build.** About 100 changed lines: the variable in `playwright.config.js`, the Makefile target, a paragraph in `docs/developing-yoyo.md` replacing its statement that a developer run cannot run the tests, the Makefile comment above the browser targets corrected the same way, and a test in `internal/composition` holding the new target, like the other two, to printing the line saying the check could not run when the packages or Chromium are missing. Under the work-item size rule it is too small to stand alone, so it is combined with the next piece that changes `internal/dashboard/browser`, not with the first checks piece already being worked. Keeping one page for each worker is built by the fix for the false failures (yoyodyne-edwk). The failed line for a run that tested nothing, and the counts in total and for each sample, are built by the fix for the browser check that could pass without running a browser (yoyodyne-6bvw).

### How a test reaches the page: the sample data server

`internal/dashboard/fixtureserver` already serves the real dashboard, with the same server code and access rules as `yoyo dashboard`, over saved sample data, one dashboard per sample on a port of its own. The tests use it unchanged except for two new options:

- `-json` prints one line per sample, `{"scenario":"...","url":"...","token":"..."}`, instead of the lines meant for a person.
- `-scenario name`, which may be given more than once, serves only the samples named.

Playwright's setup builds the server with `go build` into the test's own folder, starts it with `-json`, reads one line per sample, and stops it when the tests end. Each test stores the sample's token in the page's local storage under `yoyo-dashboard-token` before the page loads, exactly as a person who entered it once would have it, so no test goes through the token form except a test about the form.

Nothing the tests write lands in the checkout: Playwright's output folder is `$YOYODYNE_TEST_SCRATCH` where the harness sets it, and a new temporary folder anywhere else.

### Long sample data

The existing samples are short, and short samples hide the problems that matter: a list that never shortens looks fine with three rows. A new sample, `long`, is built by the server in Go when it starts, not saved as a file, by repeating the busy sample's entries with new identifiers. It is the same on every start. It holds:

- at least 50 entries in every list the page shows, and at least 60 in the merge queue, a third of them handed back;
- titles up to 240 characters, and at least one unbroken run of 80 characters with no space (an identifier or a path), in every list;
- times on at least two different days;
- several items waiting on the owner, held items, and unhandled reports.

A Go test in the server's folder requires every list in the `long` sample to hold at least 50 entries. A list added to the page's data later without long sample data fails that test, so the long sample cannot quietly fall behind the page.

### Screen sizes

Every check runs twice, as two Playwright projects: a desktop window 1440 by 900 pixels, and a phone window 390 by 844 pixels with a touch screen.

## The first checks

Each check is one Playwright test per section, or per list, so a failure names the list it found.

1. **The page is ready.** On the `quiet` sample, the page loads with the token, shows the dashboard's title, and shows no message saying it could not read the harness's state. This is also the environment's readiness check, `make dashboard-browser-ready`, which runs this test alone.
2. **Section order.** On the `busy` sample, the main page's section headings appear in the order listed in `internal/dashboard/browser/sections.json`. That file records today's order when the check is written; the design pass over the whole page (yoyodyne-9515.2) sets the order it should be, and the change that reorders the page changes the file with it.
3. **Every list folds the same way.** On the `long` sample, every list has exactly one control to fold it, a button in its heading carrying `aria-expanded`. Pressing it hides the list's rows and sets `aria-expanded` to false; pressing it again shows them and sets it to true. No dialog or pop-up opens.
4. **How much each list shows on load.** On the `long` sample, no list shows more than 10 rows when the page loads. Where a list holds more, it shows a control saying how many there are in all, and pressing it shows the rest. The limit is one constant in the test, so the design pass can change it in one place.
5. **Nothing runs off the page.** On the `long` sample, the page does not scroll sideways, and no visible element's right edge is more than one pixel past the window's right edge.

The phone window runs checks 2 to 5 as well, so the phone check is those four checks at that size.

**Checks the page failed when they were written.** When the first checks were written, several failed on the page as it then was. Each such test was marked as expected to fail, using Playwright's `test.fail`, with a reason naming the problem and the dashboard design pass (yoyodyne-9515.2). A marked test passed while the page still had the problem and failed as soon as the page no longer did, which forced the fix that cured it to remove the mark. The fixes the design pass named have removed every mark.

**No mark stays on main.** Ruled December 5, 2026, from the reviewer's report on the dashboard check piece (yoyodyne-9515.4). A Go test, `internal/dashboard/browsermarks_test.go`, runs in `make test` and fails, naming the file and line, on any mark saying a test under `internal/dashboard/browser/tests` is expected to fail: an entry in a spec's `marks` object, or a direct call to `test.fail` on a test or a group. So a browser test is never marked as expected to fail on main. A developer who writes a new check that today's page fails does one of two things:

- lands the check in the same change as the fix that makes the page pass it; or
- if the fix is more than that change should carry, leaves the check out and reports the problem, with the check it would add, so it is admitted as work of its own that adds both together.

A check is still never skipped or deleted to make the suite pass. The `marks` object and the helper that applies it may stay in each spec, empty, so a mark can be used on a developer's own branch while it works, as long as none is left when the change is submitted.

Rejected:

- **Allowing a mark while an open work item names the problem.** A mark on main hides a known fault from every later run, and the Go test would have to read the tracker to tell a covered mark from a forgotten one, which no test in `make test` does.
- **Marking the check as skipped instead.** A skipped check records nothing about the page at all, which is worse than a mark, and this design already forbids it.

## What the operator does, once

These two steps are the operator's, because only a person writes `install` and `environments`, and only a person installs software for the whole machine. His assistant does them on his word.

**First**, once the first build piece below has landed on main, and not before: the configuration is refused while an install step names an input Git does not track, so adding it before `package.json` is on main would stop the whole factory. In his own checkout, he runs:

```sh
cd internal/dashboard/browser
npm install --no-package-lock --ignore-scripts
npx playwright install chromium
```

**Then** he adds this to `.yoyodyne/config.yaml`, merging `heavy_checks` and `path_checks` into the lists already there:

```yaml
install:
  - name: dashboard browser packages
    run: cd internal/dashboard/browser && npm install --no-package-lock --ignore-scripts --no-audit --no-fund --cache "$YOYODYNE_INSTALL_CACHE" --prefer-offline
    inputs: [internal/dashboard/browser/package.json]
    outputs: [internal/dashboard/browser/node_modules]
    time_limit: 10m

environments:
  - name: dashboard browser
    needs: [dashboard browser packages]
    machine: true
    how_to_install: "In internal/dashboard/browser in your own checkout, run: npm install --no-package-lock --ignore-scripts && npx playwright install chromium"
    where: harness
    check: make dashboard-browser-ready
    test: make dashboard-browser
    time_limit: 15m

path_checks:
  - command: make dashboard-browser
    paths: scripts/dashboard-browser.paths

execution:
  heavy_checks:
    make dashboard-browser: 1
```

One browser suite at a time is the starting number; Chromium uses several processor cores, and with two developer slots a second suite would mostly wait anyway.

## Build pieces

In this order. Each is sized to the work-item size rule, about 300 to 600 changed lines.

1. **The browser test frame (about 450 lines).** `internal/dashboard/browser/` with `package.json` pinning `@playwright/test` at exactly 1.56.1, `playwright.config.js` with the two window sizes and the output folder, the setup that builds and starts the sample data server, and the readiness test (check 1). The server's `-json` and `-scenario` options, with a Go test of the `-json` output. Makefile targets `dashboard-browser-ready` and `dashboard-browser`, each printing the line saying the check could not run when the packages or Chromium are missing. `internal/dashboard/browser/node_modules/` added to `.gitignore`. `scripts/dashboard-browser.paths`. A section in `docs/developing-yoyo.md` saying how to run the tests by hand and why a developer run cannot. Its own run cannot use a browser yet, because the configuration that provides one waits for it to land; its reviewer judges it on its Go tests and the files.
2. **Then the operator's two steps above.** No piece after this one is useful without them.
3. **The long sample (about 400 lines).** The `long` sample built in the server, and the Go test requiring every list in it to hold at least 50 entries. Its item names `Environments: dashboard browser` for the criterion that the readiness check passes on it.
4. **The first checks (about 500 lines).** Checks 2 to 5 at both window sizes, `sections.json` with today's order, and on each test today's page fails, a mark saying it is expected to fail, with its reason. Its item names `Environments: dashboard browser` for every criterion.

Pieces 3 and 4 may be worked in either order once piece 1 and the operator's steps are done; 4 is listed last because its checks read best against the long sample.

## How to tell the work is done

- `make dashboard-browser` on this machine opens Chromium with no window, runs every check at both sizes against the sample data server, and exits zero, listing in its output the tests marked as expected to fail.
- With Chromium removed, it prints `yoyo check could not run:` naming the install command, and a dashboard change's run records the check as could not run rather than failed.
- A change that makes a list stop folding, or makes text run off the phone window, fails the path check with the name of the list.
- Nothing the tests write appears in `git status` afterwards.
