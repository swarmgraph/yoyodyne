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
  await expect(page.locator("#workflow-path option")).toHaveText(["Delivery", "Design", "Repair", "Stopped work", "Documents", "Requests between the roles", "What reaches the operator", "All handoffs"]);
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

test("with two program managers and the merge queue it opens on Delivery, and the requests between the roles are a path of their own", async ({ page, workflow }) => {
  await workflow.open(fs.readFileSync(path.join(fixtures, "workflow.yaml"), "utf8"));
  await ready(page);
  const { paths } = await workflow.reading();
  const named = page.locator("#workflow-path option:checked");
  const requests = "Requests between the roles";
  const desk = "agent:lending-desk";
  const shows = async (name) => {
    await expect(named).toHaveText(name);
    await expect(picture(page).locator("[data-arrow]")).toHaveCount(paths.find((each) => each.name === name).wide.arrows.length);
  };
  await shows("Delivery");
  await expect(label(page, manager, desk)).toHaveCount(0);
  await page.locator("#workflow-path").selectOption(requests);
  await shows(requests);
  await expect(label(page, developer, reviewer)).toHaveCount(0);
  await press(row(page, "operator", desk));
  await expect(says(page)).toContainText("Chosen: The operator hands to");
  await expect(says(page)).toContainText("a request to look at something now");
  await press(button(page, "Next"));
  await press(choice(page, "to the Lead Product Manager"));
  await expect(says(page)).toContainText("hands to the Lead Product Manager:");
  await expect(says(page)).toContainText("requests, and a summary of each pass");
  await expect(label(page, desk, manager)).toHaveAttribute("aria-pressed", "true");
  await page.reload();
  await ready(page);
  await shows(requests);
  await expect(chosen(page)).toHaveCount(0);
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
    await info.attach("picture", { body: await page.screenshot({ fullPage: true }), contentType: "image/png" });
    if (process.env.WORKFLOW_SHOTS) {
      await page.screenshot({ path: path.join(process.env.WORKFLOW_SHOTS, `${info.project.name}-${colorScheme}.png`) });
      await label(page, developer, reviewer).scrollIntoViewIfNeeded();
      await page.screenshot({ path: path.join(process.env.WORKFLOW_SHOTS, `${info.project.name}-${colorScheme}-chosen.png`) });
    }
  });
}
