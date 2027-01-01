// The Workflow page: who hands work to whom, drawn from a configuration file
// (docs/designs/workflow-diagrams.md). Each test starts the sample server of
// its own on a configuration file of its own, which it may change and read
// again, in both windows: the picture is wide in one and one column in the
// other.
"use strict";

const { spawn } = require("child_process");
const fs = require("fs");
const path = require("path");
const readline = require("readline");
const { expect } = require("@playwright/test");
const { test: base, openLoaded, tokenKey } = require("../samples");

const checkout = path.resolve(__dirname, "..", "..", "..", "..");
const fixtures = path.join(checkout, "internal", "dashboard", "testdata", "fixtures");

const shipped = "version: 1\nextends: builtin:v1\nproduct:\n  id: example\n  repository: .\nchecks: [make test]\n";
const lands = (integration, queue) => `approvals:\n  integration: ${integration}\n` + (queue === undefined ? "" : `execution:\n  merge_queue: ${queue}\n`);
const nightWatch = "agents:\n  night-watch: {role: program-manager, backend: claude-code, model: sonnet, lane: night-lane, triggers: {every: 90m, on: [landings]}}\n";

const test = base.extend({
  workflow: async ({ page }, use, testInfo) => {
    testInfo.annotations.push({ type: "sample", description: "quiet" });
    const file = testInfo.outputPath("config.yaml");
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, shipped);
    // It stops when its standard input closes, so it ends with this process
    // however the test does.
    const server = spawn(path.join(process.env.DASHBOARD_BROWSER_OUTPUT, "fixtureserver"), ["-json", "-scenario", "quiet", "-workflow", file, fixtures], {
      stdio: ["pipe", "pipe", "inherit"],
    });
    const ended = new Promise((resolve) => server.once("exit", resolve));
    const served = await new Promise((resolve, reject) => {
      server.once("error", reject);
      server.once("exit", () => reject(new Error("the sample server ended before it said where it is served")));
      readline.createInterface({ input: server.stdout }).once("line", (line) => resolve(JSON.parse(line)));
    });
    const address = new URL("/workflow", served.url).toString();
    await use({
      // open draws the page from a configuration, as a person who entered the
      // token once sees it.
      open: async (configuration) => {
        fs.writeFileSync(file, configuration);
        await page.goto(address);
        await page.evaluate(([key, token]) => window.localStorage.setItem(key, token), [tokenKey, served.token]);
        await page.reload();
      },
      // change is a new configuration, and the page read again.
      change: async (configuration) => {
        fs.writeFileSync(file, configuration);
        await page.reload();
      },
      // own is the project's own copy of a definition, beside its configuration.
      own: (name, definition) => {
        fs.mkdirSync(path.join(path.dirname(file), "workflows"), { recursive: true });
        fs.writeFileSync(path.join(path.dirname(file), "workflows", name), definition);
      },
      reading: async () => (await page.request.get(new URL("/api/workflow", served.url).toString(), { headers: { Authorization: "Bearer " + served.token } })).json(),
    });
    server.stdin.end();
    await ended;
  },
});

const ready = (page) => expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
const picture = (page) => page.locator("#workflow-picture");
const box = (page, id) => picture(page).locator(`[data-box="${id}"]`);
const label = (page, from, to) => picture(page).locator(`[data-arrow="${from}>${to}"]`);
const row = (page, from, to) => page.locator(`#workflow-list [data-arrow="${from}>${to}"]`);
const says = (page) => page.locator("#workflow-says");
const button = (page, name) => page.locator("#workflow-follow").getByRole("button", { name, exact: true });
const chosen = (page) => picture(page).locator('[data-arrow][aria-pressed="true"]');
const choice = (page, words) => page.locator("#workflow-choices button", { hasText: words });
const panel = (page) => page.locator("#workflow-panel");
const opened = (page) => picture(page).locator('[data-box][aria-expanded="true"]');
const press = (locator) => (test.info().project.use.hasTouch ? locator.tap() : locator.click());
const wide = () => test.info().project.name === "desktop";
// squeeze leaves out the spaces, since a name or a sentence may take two lines.
const squeeze = (words) => words.replace(/\s+/g, "");
const all = (page) => page.locator("#page").innerText().then(squeeze);

const manager = "agent:product-manager";
const developer = "agent:developer";
const reviewer = "agent:reviewer";

test("the page is reached from the dashboard's menu and leads back to it", async ({ page }) => {
  await openLoaded(page, "quiet");
  await page.locator("header").getByRole("link", { name: "Workflow", exact: true }).click();
  await ready(page);
  await expect(page).toHaveURL(/\/workflow$/);
  await page.getByRole("link", { name: "Back to the dashboard" }).click();
  await ready(page);
  await expect(page).not.toHaveURL(/workflow/);
});

test("a merge queue is shown only where the configuration lands changes through one", async ({ page, workflow }) => {
  await workflow.open(shipped + lands("automatic", false));
  for (const [configuration, queue] of [
    [lands("automatic", false), false], [lands("automatic"), false], [lands("human", true), false], [lands("automatic", true), true],
  ]) {
    await workflow.change(shipped + configuration);
    await ready(page);
    await page.locator("#workflow-path").selectOption("All handoffs");
    expect((await all(page)).toLowerCase().includes("queue"), configuration).toBe(queue);
    await expect(box(page, "landing")).toContainText("How a change lands");
  }
});

test("a program manager's box and arrows come and go with the configuration", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  await page.locator("#workflow-path").selectOption("All handoffs");
  expect((await all(page)).toLowerCase()).not.toMatch(/programmanager|lane/);
  const watch = "agent:night-watch";
  await workflow.change(shipped + nightWatch);
  await expect(box(page, watch)).toBeVisible();
  expect(squeeze(await box(page, watch).textContent())).toContain("lanenight-lane");
  expect(squeeze(await box(page, watch).textContent())).toContain("every1hour30minutes");
  for (const [from, to] of [[manager, watch], [watch, manager]]) {
    await expect(label(page, from, to)).toHaveCount(1);
    await expect(row(page, from, to)).toHaveCount(1);
  }
  await workflow.change(shipped);
  await expect(box(page, manager)).toBeVisible();
  await expect(box(page, watch)).toHaveCount(0);
  expect((await all(page)).toLowerCase()).not.toMatch(/programmanager|lane/);
});

test("every agent's box shows the model configured now and not the one before", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  const agents = await picture(page).locator('[data-box^="agent:"]').evaluateAll((every) => every.map((each) => each.getAttribute("data-box").slice(6)));
  expect(agents.length).toBeGreaterThan(4);
  const on = (model) => shipped + "agents:\n" + agents.map((name) => `  ${name}: {model: ${model}, model_version: ${model}-7}\n`).join("");
  for (const [now, before] of [["first-model", "opus"], ["second-model", "first-model"]]) {
    await workflow.change(on(now));
    for (const name of agents) {
      await expect(box(page, "agent:" + name)).toContainText(now);
      await expect(box(page, "agent:" + name)).not.toContainText(before);
    }
    expect(await page.locator("#workflow-outline").innerText()).not.toContain(before);
  }
});

test("another project's configuration shows only what it configures", async ({ page, workflow }) => {
  await workflow.open(`version: 1
product: {id: lending-library, repository: .}
checks: [make test]
approvals: {brief: human, goals: human, designs: automatic, integration: human}
agents:
  drafter: {role: architect, backend: claude-code, model: model-a, instances: 1}
  builder: {role: developer, backend: claude-code, model: model-c, instances: 1}
  judge: {role: reviewer, backend: claude-code, model: model-d, instances: 1}
`);
  await ready(page);
  const boxes = await picture(page).locator("[data-box]").evaluateAll((every) => every.map((each) => each.getAttribute("data-box")));
  expect(boxes).toEqual(["operator", "agent:drafter", "agent:builder", "agent:judge", "landing"]);
  await page.locator("#workflow-path").selectOption("All handoffs");
  const words = (await page.locator("#workflow").innerText()).toLowerCase();
  for (const other of ["opus", "product-manager", "yoyodyne", "factory-flow", "program manager"]) {
    expect(words).not.toContain(other);
  }
});

test("one agent that cannot be read says so in its own box, and the rest is whole", async ({ page, workflow }) => {
  const unread = async () => (await picture(page).locator("[data-box]").allTextContents()).filter((words) => squeeze(words).includes("couldnotberead")).length;
  await workflow.open(shipped + "agents:\n  developer: {model: \"\"}\n");
  await ready(page);
  expect(squeeze(await box(page, developer).textContent())).toContain(squeeze("could not be read"));
  expect(await unread()).toBe(1);
  await expect(box(page, reviewer)).toContainText("opus");
  await expect(label(page, reviewer, "landing")).toHaveCount(1);
  // A value of the wrong kind, and half an entry, are said the same way.
  for (const entry of ["{instances: many}", "{persona: {version: mine}}"]) {
    await workflow.change(shipped + `agents:\n  developer: ${entry}\n`);
    await ready(page);
    expect(squeeze(await box(page, developer).textContent()), entry).toContain("couldnotberead");
    expect(await unread(), entry).toBe(1);
    await expect(box(page, reviewer)).toContainText("opus");
  }
  // The same for a setting, in the box it belongs to.
  for (const setting of ["approvals: {integration: sometimes}\n", "execution: {merge_queue: maybe}\n"]) {
    await workflow.change(shipped + setting);
    await ready(page);
    expect(squeeze(await box(page, "landing").textContent()), setting).toContain("couldnotberead");
    expect(await unread(), setting).toBe(1);
  }
  await expect(box(page, developer)).toContainText("opus");
  // A file with nothing to read says why instead of drawing part of it.
  await workflow.change("version: [\n");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "error");
  await expect(page.locator("#problem")).not.toBeEmpty();
});

test("the page opens on the delivery path with every box, and keeps the path chosen", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  const reading = await workflow.reading();
  const named = page.locator("#workflow-path option:checked");
  const boxes = reading.paths[0].wide.boxes.length;
  const arrows = (name) => reading.paths.find((each) => each.name === name).wide.arrows.length;
  await expect(named).toHaveText("Delivery");
  await expect(page.locator("#workflow-from")).toContainText("Drawn from the configuration file as it is now.");
  await expect(page.locator("#workflow-outline")).toHaveText(reading.outline, { useInnerText: false });
  await expect(page.locator("#workflow-path option")).toHaveText(["Delivery", "Design", "Repair", "Stopped work", "Documents", "What reaches the operator", "All handoffs"]);
  const shows = async (name) => {
    await expect(picture(page).locator("[data-box]")).toHaveCount(boxes);
    await expect(picture(page).locator("[data-arrow]")).toHaveCount(arrows(name));
    await expect(page.locator("#workflow-list button")).toHaveCount(arrows(name));
  };
  await shows("Delivery");
  await expect(page.locator("#workflow-left")).toHaveText(`${arrows("All handoffs") - arrows("Delivery")} arrows are not on this path and are left out.`);

  // Another path replaces the first, and the arrow chosen along it.
  await press(row(page, developer, reviewer));
  await expect(chosen(page)).toHaveCount(1);
  await page.locator("#workflow-path").selectOption("Repair");
  await shows("Repair");
  await expect(chosen(page)).toHaveCount(0);
  await page.reload();
  await expect(named).toHaveText("Repair");
  await shows("Repair");
  await page.getByRole("link", { name: "Back to the dashboard" }).click();
  await page.goBack();
  await expect(named).toHaveText("Repair");
  await page.locator("#workflow-path").focus();
  await page.keyboard.press("End");
  if ((await named.textContent()) !== "All handoffs") {
    // macOS opens the list of a select on a key rather than moving in it.
    await page.locator("#workflow-path").selectOption("All handoffs");
  }
  await shows("All handoffs");
  await expect(page.locator("#workflow-left")).toHaveText("Every arrow is drawn.");
});

test("a path with nothing in the configuration is not offered, and the page then opens on the first", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  await page.locator("#workflow-path").selectOption("Design");
  // With nobody to design, nothing waits for a design.
  await workflow.change(`version: 1
product: {id: small, repository: .}
checks: [make test]
approvals: {brief: human, goals: human, designs: automatic, integration: human}
agents:
  builder: {role: developer, backend: claude-code, model: model-c, instances: 1}
  judge: {role: reviewer, backend: claude-code, model: model-d, instances: 1}
`);
  await ready(page);
  await expect(page.locator("#workflow-path option", { hasText: /^Design$/ })).toHaveCount(0);
  await expect(page.locator("#workflow-path option:checked")).toHaveText("Delivery");
});

test("a path is followed with Next, Back and Reset, and says when it comes round or ends", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  await expect(button(page, "Back")).toHaveAttribute("aria-disabled", "true");
  await expect(button(page, "Reset")).toHaveAttribute("aria-disabled", "true");
  await press(button(page, "Next"));
  await expect(says(page)).toHaveText("Chosen: The operator hands to the Lead Product Manager: what they want.");
  // Several arrows leave that box, so the reader says which.
  await press(button(page, "Next"));
  await expect(page.locator("#workflow-choices")).toContainText("More than one arrow leaves the Lead Product Manager.");
  await press(choice(page, "to the developer"));
  await expect(says(page)).toContainText("Chosen: The Lead Product Manager hands to the developer:");
  await press(button(page, "Next"));
  await expect(says(page)).toHaveText("Chosen: The developer hands to the reviewer: a change to judge.");
  await expect(label(page, developer, reviewer)).toBeInViewport();
  await press(button(page, "Next"));
  await press(choice(page, "to the developer"));
  await expect(says(page)).toHaveText("Chosen: The reviewer hands to the developer: what to fix. This comes back to the developer, where you have already been.");
  await press(button(page, "Back"));
  await expect(says(page)).toHaveText("Chosen: The developer hands to the reviewer: a change to judge.");
  await press(button(page, "Reset"));
  await expect(says(page)).toContainText("No arrow is chosen.");
  await expect(chosen(page)).toHaveCount(0);

  // An arrow chosen elsewhere replaces the one before, in both places.
  await press(label(page, developer, reviewer));
  await expect(row(page, developer, reviewer)).toHaveAttribute("aria-pressed", "true");
  await press(row(page, manager, developer));
  await expect(chosen(page)).toHaveCount(1);
  await expect(label(page, manager, developer)).toHaveAttribute("aria-pressed", "true");

  // An arrow with nothing after it says so, and Next is off.
  await page.locator("#workflow-path").selectOption("What reaches the operator");
  await press(row(page, manager, "operator"));
  await expect(says(page)).toContainText("No further arrow on this path leaves the operator.");
  await expect(button(page, "Next")).toHaveAttribute("aria-disabled", "true");
});

test("a path is followed by the keyboard, which stays where it is", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  await label(page, developer, reviewer).focus();
  await page.keyboard.press("Enter");
  await expect(says(page)).toContainText("The developer hands to the reviewer");
  await expect(label(page, developer, reviewer)).toBeFocused();
  await label(page, reviewer, "landing").focus();
  await page.keyboard.press("Space");
  await expect(says(page)).toContainText("The reviewer hands to");
  await button(page, "Back").focus();
  await page.keyboard.press("Enter");
  await expect(says(page)).toContainText("The developer hands to the reviewer");
  await button(page, "Next").focus();
  await page.keyboard.press("Enter");
  await expect(choice(page, "to the developer")).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(says(page)).toContainText("what to fix");
  await expect(button(page, "Next")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(says(page)).toContainText("No arrow is chosen.");
});

test("Tab reaches every box and arrow in the order they are drawn", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  const { paths } = await workflow.reading();
  const sheet = paths[0][wide() ? "wide" : "narrow"];
  const drawn = sheet.boxes.flatMap((each) => [each.id, ...sheet.arrows.filter((arrow) => arrow.from === each.id).map((arrow) => arrow.id)]);
  expect(drawn.length).toBe(sheet.boxes.length + sheet.arrows.length);
  await button(page, "Next").focus();
  // Reset is off and still takes the focus, and then comes the picture, which
  // takes it itself where it scrolls.
  const reached = [];
  for (let at = 0; at < drawn.length + 2; at++) {
    await page.keyboard.press("Tab");
    const id = await page.evaluate(() => document.activeElement.getAttribute("data-box") || (document.activeElement.closest("#workflow-picture") && document.activeElement.getAttribute("data-arrow")));
    if (id) {
      reached.push(id);
    }
  }
  expect(reached).toEqual(drawn);
  // Going back up, each stands clear of the bar at the top.
  for (let at = 1; at < drawn.length; at++) {
    await page.keyboard.press("Shift+Tab");
    const behind = await page.evaluate(() => document.activeElement.querySelector("rect").getBoundingClientRect().top < document.getElementById("workflow-follow").getBoundingClientRect().bottom - 1);
    expect(behind, drawn[drawn.length - 1 - at] + " stands behind the bar").toBe(false);
  }
  for (const each of await picture(page).locator("[data-box]").all()) {
    await expect(each).toHaveAttribute("aria-label", /\S/);
  }
});

test("choosing a box opens what it says, another replaces it, and closing returns to the box", async ({ page, workflow }) => {
  await workflow.open(shipped + "execution: {reviewer_models: {documents: cheaper}}\n");
  await ready(page);
  await expect(panel(page)).toBeHidden();
  await press(box(page, reviewer));
  await expect(page.locator("#workflow-panel-heading")).toHaveText("Reviewer reviewer");
  for (const words of ["it judges one change inside a run.", "opus, served by claude-code, for all work not named below", "sonnet, served by claude-code, on reviews of documents",
    "Approve a change or send it back.", "to the developer: what to fix", "from the developer: a change to judge", "agents.reviewer.model", "execution.reviewer_models.documents"]) {
    await expect(panel(page)).toContainText(words);
  }
  // It changes nothing: its one control is the one that closes it.
  await expect(panel(page).locator("button, input, select, textarea, a")).toHaveText(["Close"]);

  await press(box(page, developer));
  await expect(page.locator("#workflow-panel-heading")).toHaveText("Developer developer");
  await expect(panel(page)).not.toContainText("Approve a change or send it back.");
  await expect(opened(page)).toHaveCount(1);
  await expect(box(page, developer)).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
  await expect(opened(page)).toHaveCount(0);
  await expect(box(page, developer)).toBeFocused();
  await expect(box(page, developer)).toBeInViewport();

  await press(box(page, manager));
  await press(panel(page).getByRole("button", { name: "Close" }));
  await expect(panel(page)).toBeHidden();
  await expect(box(page, manager)).toBeFocused();
  // Choosing the box that is open closes it too.
  await press(box(page, manager));
  await expect(panel(page)).toBeVisible();
  await press(box(page, manager));
  await expect(panel(page)).toBeHidden();
});

test("a box is opened and closed by the keyboard, which is where the reader left it", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  await press(row(page, developer, reviewer));
  for (const [id, key, heading] of [[developer, "Enter", "Developer developer"], [reviewer, "Space", "Reviewer reviewer"]]) {
    await box(page, id).focus();
    await page.keyboard.press(key);
    await expect(page.locator("#workflow-panel-heading")).toHaveText(heading);
    await expect(panel(page)).toBeFocused();
    await expect(panel(page)).toBeInViewport();
  }
  // The path goes on beside an open panel, which Escape closes before the path.
  await expect(chosen(page)).toHaveCount(1);
  await page.locator("#workflow-path").selectOption("Repair");
  await expect(panel(page)).toBeVisible();
  await expect(box(page, reviewer)).toHaveAttribute("aria-expanded", "true");
  await press(row(page, developer, reviewer));
  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
  await expect(box(page, reviewer)).toBeFocused();
  await expect(chosen(page)).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(chosen(page)).toHaveCount(0);
  // From the box the next Tab is the first arrow that leaves it, as before.
  await page.keyboard.press("Tab");
  expect(await page.evaluate(() => document.activeElement.getAttribute("data-arrow"))).toMatch(/^agent:reviewer>/);
});

test("the panel stands beside the wide picture and under the box in one column, and every box has one", async ({ page, workflow }, info) => {
  await workflow.open(fs.readFileSync(path.join(fixtures, "workflow.yaml"), "utf8"));
  await ready(page);
  const ids = await picture(page).locator("[data-box]").evaluateAll((every) => every.map((each) => each.getAttribute("data-box")));
  const arrows = await picture(page).locator(".arrow").count();
  for (const id of ids) {
    await press(box(page, id));
    await expect(panel(page)).toBeVisible();
    await expect(panel(page)).toBeInViewport();
    await expect(box(page, id)).toBeInViewport();
    const top = await panel(page).getByRole("button").boundingBox();
    const bar = await page.locator("#workflow-follow").boundingBox();
    expect(top.y, id + ": the head of the panel stands below the bar").toBeGreaterThanOrEqual(bar.y + bar.height);
    expect(top.y + top.height, id).toBeLessThanOrEqual(page.viewportSize().height);
    const [its, edge] = [await box(page, id).locator("rect").boundingBox(), await panel(page).boundingBox()];
    if (wide()) {
      const beside = await picture(page).boundingBox();
      expect(edge.x, id).toBeGreaterThanOrEqual(beside.x + beside.width);
    } else {
      // Under its own box, and above the arrows that leave it.
      expect(Math.abs(edge.y - its.y - its.height), id).toBeLessThan(8);
      const next = picture(page).locator(`.arrow[data-arrow^="${id}>"]`);
      if (await next.count()) {
        expect((await next.first().boundingBox()).y, id).toBeGreaterThanOrEqual(edge.y + edge.height);
      }
    }
    await expect(picture(page).locator(".arrow")).toHaveCount(arrows);
    for (const selector of ["html", "#workflow-panel", ...(wide() ? [] : ["#workflow-picture"])]) {
      expect(await page.locator(selector).evaluate((element) => element.scrollWidth - element.clientWidth), id + " in " + selector).toBeLessThanOrEqual(0);
    }
    expect((await panel(page).getByRole("button").boundingBox()).height).toBeGreaterThanOrEqual(24);
    if (process.env.WORKFLOW_SHOTS && [developer, "landing"].includes(id)) {
      await page.screenshot({ path: path.join(process.env.WORKFLOW_SHOTS, `${info.project.name}-opened-${id.replace(/\W/g, "-")}.png`) });
    }
  }
});

test("only the program manager permitted to read runs says it may", async ({ page, workflow }) => {
  const named = (name, lane) => `  ${name}: {role: program-manager, backend: claude-code, model: sonnet, lane: ${lane}}\n`;
  await workflow.open(shipped + "agents:\n" + named("flow-watch", "factory-flow") + named("night-watch", "night-lane"));
  await ready(page);
  await press(box(page, "agent:flow-watch"));
  await expect(panel(page)).toContainText("See how one run stands.");
  await press(box(page, "agent:night-watch"));
  await expect(page.locator("#workflow-panel-heading")).toContainText("night-watch");
  await expect(panel(page)).toContainText("Write the report on its own lane.");
  await expect(panel(page)).not.toContainText("See how one run stands.");
});

// ---- the steps of a run, below the roles ------------------------------------

const stepsPicture = (page) => page.locator("#steps-picture");
const step = (page, id) => stepsPicture(page).locator(`[data-box="${id}"]`);

test("the steps of a run stand below the roles, under a heading that can be linked to", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  const { steps } = await workflow.reading();
  const heading = page.getByRole("heading", { name: "The steps of a run", exact: true });
  await expect(heading).toHaveAttribute("id", "steps");
  const roles = await page.locator("#workflow").boundingBox();
  expect((await heading.boundingBox()).y).toBeGreaterThan(roles.y + roles.height - 1);
  await expect(heading).not.toBeInViewport();
  await press(page.getByRole("link", { name: "The steps of a run" }));
  await expect(heading).toBeInViewport();
  await expect(page).toHaveURL(/#steps$/);
  // The same address opened anew goes there once the page has been read.
  await page.reload();
  await ready(page);
  await expect(heading).toBeInViewport();
  await expect(heading).toBeFocused();

  const sheet = steps[wide() ? "wide" : "narrow"];
  await expect(stepsPicture(page).locator("[data-box]")).toHaveCount(sheet.boxes.length);
  await expect(stepsPicture(page).locator("[data-arrow]")).toHaveCount(sheet.arrows.length);
  await expect(page.locator("#steps-outline")).toHaveText(steps.outline, { useInnerText: false });
  await expect(page.locator("#steps-notes p")).toHaveText(steps.notes);
  await expect(page.locator("#steps-under p")).toHaveText(steps.under);
  await expect(page.locator("#steps-under")).toContainText("the harness decides from the run's record whether the development manager has to decide what happens next.");
  expect(await page.locator("html").evaluate((element) => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(0);
  if (!wide()) {
    expect(await stepsPicture(page).evaluate((element) => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(0);
  }
  if (process.env.WORKFLOW_SHOTS) {
    await page.locator("#run-steps").screenshot({ path: path.join(process.env.WORKFLOW_SHOTS, `${test.info().project.name}-steps.png`) });
  }
});

test("the keyboard reaches every step and where each outcome goes, in the order they are drawn", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  const { steps } = await workflow.reading();
  const sheet = steps[wide() ? "wide" : "narrow"];
  const drawn = sheet.boxes.flatMap((each) => [each.id, ...sheet.arrows.filter((arrow) => arrow.from === each.id).map((arrow) => arrow.id)]);
  await page.getByRole("link", { name: "The steps of a run" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#steps")).toBeFocused();
  const reached = [];
  // The picture takes the focus itself where it scrolls.
  for (let tab = 0; tab < drawn.length + 1 && reached.length < drawn.length; tab++) {
    await page.keyboard.press("Tab");
    const at = await page.evaluate(() => [document.activeElement.getAttribute("data-box") || document.activeElement.getAttribute("data-arrow"), document.activeElement.getAttribute("aria-label")]);
    if (at[0]) {
      reached.push(at[0]);
      expect(at[1]).toMatch(/\S/);
    }
  }
  expect(reached).toEqual(drawn);
  await expect(stepsPicture(page).locator('[data-arrow="step:review>step:develop"]')).toHaveAttribute("aria-label", "review goes back to develop: the reviewer asks for something to be fixed");
  await expect(stepsPicture(page).getByRole("button")).toHaveCount(0);
});

test("the steps follow the configuration as it is now", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  // Nothing here opens a pull request.
  expect(squeeze(await step(page, "step:publish").textContent())).toContain(squeeze("This project opens no pull requests, so the change stays on its branch."));
  const watched = await page.locator("#run-steps").innerText();
  await workflow.change(shipped + nightWatch);
  await ready(page);
  expect(await page.locator("#run-steps").innerText()).toBe(watched);
  for (const [settings, queue] of [[lands("automatic", false), false], [lands("automatic"), false], [lands("human", true), false], [lands("automatic", true), true]]) {
    await workflow.change(shipped + settings);
    await ready(page);
    expect((await page.locator("#run-steps").innerText()).toLowerCase().includes("queue"), settings).toBe(queue);
  }
  await expect(step(page, "step:integrate")).toBeVisible();
  await expect(step(page, "end:delivered")).toHaveCount(0);
  await workflow.change(shipped + "agents:\n  developer: {model: first-model, model_version: first-model-7}\n");
  await expect(step(page, "step:develop")).toContainText("first-model");
  await expect(step(page, "step:develop")).not.toContainText("opus");
  await workflow.change(`version: 1
product: {id: small, repository: .}
checks: [make test]
approvals: {brief: human, goals: human, designs: automatic, integration: human}
agents:
  builder: {role: developer, backend: claude-code, model: model-c, instances: 1}
  judge: {role: reviewer, backend: claude-code, model: model-d, instances: 1}
`);
  await ready(page);
  expect(squeeze(await step(page, "step:develop").textContent())).toContain("donebythedeveloper(builder)");
  const words = (await page.locator("#run-steps").innerText()).toLowerCase();
  for (const other of ["opus", "product-manager", "yoyodyne", "make test"]) {
    expect(words).not.toContain(other);
  }
  // With steps of its own, the project is drawn with exactly those.
  const drawn = () => stepsPicture(page).locator("[data-box]").evaluateAll((every) => every.map((each) => each.getAttribute("data-box")));
  expect(await drawn()).toContain("step:claim");
  let own = fs.readFileSync(path.join(checkout, "internal", "orchestrator", "delivery-human-approval.yaml"), "utf8");
  for (const [old, name] of [["claim", "fetch"], ["develop", "craft"], ["check", "prove"], ["review", "judge"], ["publish", "offer"], ["complete", "note"], ["preserved", "ready"]]) {
    own = own.replace(new RegExp(`^  ${old}:$`, "gm"), `  ${name}:`).replace(new RegExp(`: ${old}$`, "gm"), `: ${name}`);
  }
  workflow.own("delivery-human-approval.yaml", own);
  await page.reload();
  await ready(page);
  expect(await drawn()).toEqual(["step:fetch", "step:craft", "step:prove", "step:judge", "step:offer", "step:note", "end:abandoned", "end:blocked", "end:ready"]);
  await expect(page.locator("#steps-notes")).toContainText("Only the copy has the step fetch.");
  await expect(page.locator("#steps-notes")).toContainText("The copy leaves out the step claim.");
  // Where the steps could not be read, the page says so and the roles stay.
  await workflow.change(shipped + "execution: {merge_queue: maybe}\n");
  await ready(page);
  await expect(page.locator("#steps-notes")).toContainText("Which steps a run follows is not known");
  await expect(stepsPicture(page)).toBeHidden();
  await expect(box(page, reviewer)).toBeVisible();
});

// The arrows to and from checked boxes, on the sample with two program managers
// and the merge queue.
const sample = fs.readFileSync(path.join(fixtures, "workflow.yaml"), "utf8");
const desk = "agent:lending-desk";
const check = (page, id) => page.locator(`#workflow-roles input[value="${id}"]`);
const checked = (page) => page.locator("#workflow-roles input:checked").evaluateAll((every) => every.map((each) => each.value));
const left = (page) => page.locator("#workflow-left");
const widen = (page) => page.getByRole("button", { name: "Show all handoffs for the same roles" });
const clear = (page) => page.getByRole("button", { name: "Clear", exact: true });
const choosePath = (page, name) => page.locator("#workflow-path").selectOption(name);
const identifiers = (within) => within.locator("[data-arrow]").evaluateAll((every) => every.map((each) => each.getAttribute("data-arrow")).sort());

// drawnFor holds the picture, its lines and the list to exactly the arrows of a
// path that touch one of these boxes, with every box still there, and answers
// how many there are.
async function drawnFor(page, reading, name, ids) {
  const touches = (arrow) => ids.length === 0 || ids.includes(arrow.from) || ids.includes(arrow.to);
  const sheet = reading.paths.find((each) => each.name === name).wide;
  const wanted = sheet.arrows.filter(touches).map((arrow) => arrow.id).sort();
  expect(await identifiers(picture(page)), `${name}, ${ids}`).toEqual(wanted);
  expect(await identifiers(page.locator("#workflow-list")), `${name}, ${ids}, in the list`).toEqual(wanted);
  await expect(picture(page).locator("[data-line]")).toHaveCount(wanted.length);
  await expect(picture(page).locator("[data-box]")).toHaveCount(sheet.boxes.length);
  const ticked = await picture(page).locator("[data-box]:has(.tick)").evaluateAll((every) => every.map((each) => each.getAttribute("data-box")));
  expect(ticked.sort(), "the boxes marked as checked").toEqual([...ids].sort());
  await expect(page.locator("#steps-picture .tick"), "the steps of a run are not checked").toHaveCount(0);
  return wanted.length;
}

test("checking roles draws only their arrows on the path, in the picture and in the list", async ({ page, workflow }) => {
  await workflow.open(sample);
  await ready(page);
  const reading = await workflow.reading();
  // One box to check for each in the picture, by the names the reading gives.
  const offered = await page.locator("#workflow-roles label").allTextContents();
  expect(offered.map((each) => each.trim().toLowerCase())).toEqual(reading.paths[0].wide.boxes.map((each) => each.called.toLowerCase()));
  expect(offered.join()).toContain("lending-desk");
  expect(offered.join()).toContain("returns-and-repairs-of-every-borrowed-tool-in-the-library");
  const whole = await drawnFor(page, reading, "Delivery", []);
  await expect(clear(page)).toHaveAttribute("aria-disabled", "true");

  await press(check(page, reviewer));
  const one = await drawnFor(page, reading, "Delivery", [reviewer]);
  expect(one).toBeGreaterThan(0);
  expect(one).toBeLessThan(whole);
  await expect(box(page, reviewer)).toHaveAttribute("aria-label", /^Checked\. /);
  await press(check(page, manager));
  const two = await drawnFor(page, reading, "Delivery", [manager, reviewer]);
  expect(two).toBeGreaterThan(one);
  const more = reading.paths[reading.paths.length - 1].wide.arrows.filter((arrow) => [arrow.from, arrow.to].some((id) => [manager, reviewer].includes(id))).length - two;
  expect(more).toBeGreaterThan(1);
  await expect(left(page)).toHaveText(`${two} arrows are drawn: every one on this path that leaves or reaches the Lead Product Manager or the reviewer. ${more} more are on other paths.`);
  await expect(page.locator("#workflow-outline")).toHaveText(reading.outline, { useInnerText: false });
  expect(await page.locator("html").evaluate((element) => element.scrollWidth - element.clientWidth), "nothing goes off the side").toBeLessThanOrEqual(0);

  // By the keyboard, which stays on the box it checks, and Enter loads nothing.
  await press(clear(page));
  await drawnFor(page, reading, "Delivery", []);
  await check(page, developer).focus();
  await page.keyboard.press("Space");
  await expect(check(page, developer)).toBeFocused();
  await drawnFor(page, reading, "Delivery", [developer]);
  await page.keyboard.press("Enter");
  await page.keyboard.press("Tab");
  await expect(check(page, reviewer)).toBeFocused();
  await page.keyboard.press("Space");
  await drawnFor(page, reading, "Delivery", [developer, reviewer]);
  await page.keyboard.press("Space");
  await drawnFor(page, reading, "Delivery", [developer]);
});

test("with all handoffs, each box checked draws what the outline lists in and out of it", async ({ page, workflow }) => {
  await workflow.open(sample);
  await ready(page);
  await choosePath(page, "All handoffs");
  const { boxes } = (await workflow.reading()).paths[0].wide;
  const sections = (await page.locator("#workflow-outline").textContent()).split("\n\n");
  for (const each of boxes) {
    await check(page, each.id).check();
    const section = sections.find((words) => words.split("\n")[0] === each.heading);
    const listed = section.split("\n").map((line) => line.match(/^ {2}(hands to|takes from) (.+?): (.*)$/)).filter(Boolean)
      .map(([, way, called, words]) => ({ other: boxes.find((one) => one.called === called).id, way, words }));
    const wanted = listed.map(({ way, other }) => (way === "hands to" ? `${each.id}>${other}` : `${other}>${each.id}`));
    expect(await identifiers(picture(page)), each.id).toEqual([...new Set(wanted)].sort());
    for (const [at, { words }] of listed.entries()) {
      await expect(picture(page).locator(`[data-arrow="${wanted[at]}"]`)).toHaveAttribute("aria-label", new RegExp(words.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")));
    }
    await check(page, each.id).uncheck();
  }
});

test("the path and the checked roles are each kept when the other changes, and over a reload", async ({ page, workflow }) => {
  await workflow.open(sample);
  await ready(page);
  const reading = await workflow.reading();
  await press(check(page, reviewer));
  await press(check(page, developer));
  await choosePath(page, "Repair");
  await drawnFor(page, reading, "Repair", [developer, reviewer]);
  await press(check(page, developer));
  await expect(page.locator("#workflow-path option:checked")).toHaveText("Repair");
  await page.reload();
  await ready(page);
  await expect(page.locator("#workflow-path option:checked")).toHaveText("Repair");
  expect(await checked(page)).toEqual([reviewer]);
  await drawnFor(page, reading, "Repair", [reviewer]);
  await press(clear(page));
  expect(await checked(page)).toEqual([]);
  await drawnFor(page, reading, "Repair", []);
  await expect(left(page)).toHaveText(reading.paths.find((each) => each.name === "Repair").says);
  await expect(widen(page)).toBeHidden();
  await page.reload();
  await ready(page);
  await drawnFor(page, reading, "Repair", []);
});

test("a role with no arrow on the path says so, and all its handoffs are one press away", async ({ page, workflow }) => {
  await workflow.open(sample);
  await ready(page);
  const reading = await workflow.reading();
  await choosePath(page, "Repair");
  await press(check(page, desk));
  expect(await drawnFor(page, reading, "Repair", [desk])).toBe(0);
  await expect(left(page)).toContainText("No arrow on this path leaves or reaches the program manager lending-desk.");
  await expect(says(page)).toHaveText("No arrow is drawn, so there is none to follow.");
  await expect(button(page, "Next")).toHaveAttribute("aria-disabled", "true");
  await press(widen(page));
  await expect(page.locator("#workflow-path")).toBeFocused();
  await expect(page.locator("#workflow-path option:checked")).toHaveText("All handoffs");
  const every = await drawnFor(page, reading, "All handoffs", [desk]);
  expect(every).toBeGreaterThan(1);
  await expect(left(page)).toHaveText(`${every} arrows are drawn: every one that leaves or reaches the program manager lending-desk.`);
  await expect(widen(page)).toBeHidden();
});

test("following goes only along drawn arrows, and ends when the filter takes the chosen one away", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  const { arrows } = (await workflow.reading()).paths[0].wide;
  const from = (id) => arrows.filter((arrow) => arrow.from === id);
  await press(check(page, developer));
  await press(row(page, developer, reviewer));
  const hidden = from(reviewer).filter((arrow) => arrow.to !== developer).length;
  expect([from(reviewer).length - hidden, hidden > 0]).toEqual([1, true]);
  await expect(says(page)).toContainText(`${hidden === 1 ? "1 arrow on this path from the reviewer is" : hidden + " arrows on this path from the reviewer are"} left out`);
  // One drawn arrow leaves the reviewer, so Next takes it and offers no other.
  await press(button(page, "Next"));
  await expect(page.locator("#workflow-choices")).toBeHidden();
  await expect(says(page)).toContainText("Chosen: The reviewer hands to the developer");
  // Every arrow of the developer's is drawn, so none is said to be left out.
  await expect(says(page)).not.toContainText("left out");
  await press(row(page, developer, reviewer));

  // A change that leaves the chosen arrow drawn leaves it chosen.
  await press(check(page, reviewer));
  await expect(label(page, developer, reviewer)).toHaveAttribute("aria-pressed", "true");
  await press(check(page, "operator"));
  await press(check(page, developer));
  await expect(label(page, developer, reviewer)).toHaveAttribute("aria-pressed", "true");
  await press(check(page, reviewer));
  await expect(chosen(page)).toHaveCount(0);
  await expect(says(page)).toContainText("Following has ended, because the arrow chosen is no longer drawn: The developer hands to the reviewer");
  await expect(button(page, "Back")).toHaveAttribute("aria-disabled", "true");

  // Next then starts at a drawn arrow, and Reset leaves the roles checked.
  await press(button(page, "Next"));
  await expect(says(page)).toContainText("Chosen: The operator hands to");
  await expect(says(page)).not.toContainText("Following has ended");
  await press(button(page, "Reset"));
  await expect(chosen(page)).toHaveCount(0);
  expect(await checked(page)).toEqual(["operator"]);
});

test("Back goes no further than the last arrow the filter still draws", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  await press(row(page, "operator", manager));
  await press(row(page, manager, developer));
  await press(row(page, developer, reviewer));
  await press(check(page, reviewer));
  await expect(says(page)).toContainText("Chosen: The developer hands to the reviewer");
  await press(button(page, "Back"));
  await expect(says(page)).toContainText("No arrow is chosen.");
  await expect(button(page, "Back")).toHaveAttribute("aria-disabled", "true");
});

test("a checked program manager taken out of the configuration is dropped, and the page says so", async ({ page, workflow }) => {
  await workflow.open(shipped + nightWatch);
  await ready(page);
  await press(check(page, "agent:night-watch"));
  await press(check(page, reviewer));
  await workflow.change(shipped);
  await ready(page);
  const dropped = page.locator("#workflow-dropped");
  await expect(dropped).toHaveText("The program manager night-watch is no longer in the configuration, so it is no longer checked.");
  expect(await checked(page)).toEqual([reviewer]);
  await drawnFor(page, await workflow.reading(), "Delivery", [reviewer]);
  // It does not come back by itself, and it is said once.
  await workflow.change(shipped + nightWatch);
  await ready(page);
  await expect(dropped).toBeHidden();
  expect(await checked(page)).toEqual([reviewer]);
});

test("a box stays open while roles are checked, and still says every arrow it has", async ({ page, workflow }) => {
  await workflow.open(shipped);
  await ready(page);
  const reading = await workflow.reading();
  await press(box(page, developer));
  const said = await page.locator("#workflow-panel-parts").textContent();
  await press(check(page, manager));
  await drawnFor(page, reading, "Delivery", [manager]);
  await expect(box(page, developer)).toHaveAttribute("aria-expanded", "true");
  await expect(check(page, manager)).toBeChecked();
  await expect(page.locator("#workflow-panel-parts")).toHaveText(said, { useInnerText: false });
  // The open box can be checked as well, and opening a box checks nothing.
  await press(check(page, developer));
  await drawnFor(page, reading, "Delivery", [manager, developer]);
  await expect(box(page, developer)).toHaveAttribute("aria-label", /^Checked\. /);
  await expect(opened(page)).toHaveCount(1);
  await press(box(page, reviewer));
  await expect(box(page, reviewer)).toHaveAttribute("aria-expanded", "true");
  await drawnFor(page, reading, "Delivery", [manager, developer]);
  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
  await expect(box(page, reviewer)).toBeFocused();
  expect(await checked(page)).toEqual([manager, developer]);
});

test("a new reading closes the panel, since the box may no longer be there", async ({ page, workflow }, info) => {
  await workflow.open(shipped + nightWatch);
  await ready(page);
  await press(box(page, "agent:night-watch"));
  const token = await page.evaluate((key) => window.localStorage.getItem(key), tokenKey);
  fs.writeFileSync(info.outputPath("config.yaml"), shipped);
  await press(page.locator("#switch-token"));
  await page.locator("#token").fill(token);
  await page.keyboard.press("Enter");
  await ready(page);
  await expect(box(page, "agent:night-watch")).toHaveCount(0);
  await expect(panel(page)).toBeHidden();
  await expect(opened(page)).toHaveCount(0);
});

for (const colorScheme of ["light", "dark"]) {
  test(`the picture reads in the ${colorScheme} colours, and the chosen arrow is told apart by more than colour`, async ({ page, workflow }, info) => {
    await page.emulateMedia({ colorScheme });
    await workflow.open(fs.readFileSync(path.join(fixtures, "workflow.yaml"), "utf8"));
    await ready(page);
    const width = await picture(page).locator("svg").evaluate((svg) => svg.getBoundingClientRect().width);
    expect(width > 639, "wide in one window and a column in the other").toBe(wide());
    // Nothing goes off the side, and the column does not scroll either.
    const over = (selector) => page.locator(selector).evaluate((element) => element.scrollWidth - element.clientWidth);
    for (const name of ["All handoffs", "Delivery"]) {
      await page.locator("#workflow-path").selectOption(name);
      expect(await over("html"), name).toBeLessThanOrEqual(0);
      if (!wide()) {
        expect(await over("#workflow-picture"), name).toBeLessThanOrEqual(0);
        const small = await picture(page).locator("[data-box], .arrow").evaluateAll((every) => every.filter((each) => each.querySelector("rect").getBoundingClientRect().height < 24).length);
        expect(small, "places to press under 24 pixels high").toBe(0);
      }
    }
    const before = await label(page, developer, reviewer).evaluate((each) => getComputedStyle(each.querySelector("rect")).stroke);
    expect(before).toBe("none");
    await press(row(page, developer, reviewer));
    // The words against what is behind them, and the line against the panel.
    const read = await picture(page).evaluate((element) => {
      const light = (value) => {
        const [r, g, b] = value.match(/[\d.]+/g).map(Number).map((v) => (v / 255 <= 0.03928 ? v / 255 / 12.92 : Math.pow((v / 255 + 0.055) / 1.055, 2.4)));
        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
      };
      const ratio = (a, b) => {
        const [high, low] = [light(a), light(b)].sort((x, y) => y - x);
        return (high + 0.05) / (low + 0.05);
      };
      const panel = getComputedStyle(element.closest(".panel")).backgroundColor;
      const line = element.querySelector(".line.chosen path:not(.wide-line)");
      return {
        words: Math.min(...[...element.querySelectorAll("text")].map((text) => ratio(getComputedStyle(text).fill, getComputedStyle(text.parentNode.querySelector("rect")).fill))),
        line: ratio(getComputedStyle(line).stroke, panel),
        thick: parseFloat(getComputedStyle(line).strokeWidth) > parseFloat(getComputedStyle(element.querySelector(".line:not(.chosen) path:not(.wide-line)")).strokeWidth),
        underlined: getComputedStyle(element.querySelector('[aria-pressed="true"] text')).textDecorationLine,
        boxed: getComputedStyle(element.querySelector('[aria-pressed="true"] rect')).stroke,
      };
    });
    expect(read.words).toBeGreaterThanOrEqual(4.5);
    expect(read.line).toBeGreaterThanOrEqual(3);
    expect(read).toMatchObject({ thick: true, underlined: "underline" });
    expect(read.boxed).not.toBe("none");
    await check(page, developer).check();
    const tick = await picture(page).locator(".tick").evaluate((each) => getComputedStyle(each).stroke);
    expect(tick).toBe(await picture(page).locator(".line:not(.chosen) path:not(.wide-line)").first().evaluate((each) => getComputedStyle(each).stroke));
    await info.attach("picture", { body: await page.screenshot({ fullPage: true }), contentType: "image/png" });
    if (process.env.WORKFLOW_SHOTS) {
      await page.screenshot({ path: path.join(process.env.WORKFLOW_SHOTS, `${info.project.name}-${colorScheme}.png`) });
      await label(page, developer, reviewer).scrollIntoViewIfNeeded();
      await page.screenshot({ path: path.join(process.env.WORKFLOW_SHOTS, `${info.project.name}-${colorScheme}-chosen.png`) });
    }
  });
}
