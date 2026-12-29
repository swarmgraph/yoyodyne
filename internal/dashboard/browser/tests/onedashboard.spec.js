// The one dashboard's sign-in (internal/machinedash/assets): what the page
// says on a first visit with no token, when a token just typed in is refused,
// and when a token this browser kept stops working because the one dashboard
// restarted and made a new shared token; and a factory's work items page opened
// through it. For the sign-in, the page, its script and its
// stylesheet are the files the one dashboard embeds, read from the checkout;
// the dashboard's answers to /api/view are stood in for here, holding one
// accepted token that a test replaces as a restart would. The work items page is
// opened through a real one dashboard, the one-dashboard sample.
"use strict";

const fs = require("fs");
const path = require("path");
const { test, expect } = require("@playwright/test");
const { openSample } = require("../samples");

const assets = path.resolve(__dirname, "..", "..", "..", "machinedash", "assets");
const origin = "http://127.0.0.1:7999";
// The key the page keeps its token under (internal/machinedash/assets/machinedash.js).
const tokenKey = "yoyo-dashboard-token";

// The words a first visit shows, which neither refusal may stand in for.
const firstVisit = "This dashboard needs its token.";
const typedRefused = "That token was not accepted.";
const keptRefused = "The token this browser kept from your last sign-in is no longer accepted.";

const view = {
  title: "All factories",
  this_page: "All factories",
  menu: [{ says: "All factories", href: "/", current: true }],
  notes: [],
  blocks: [{ id: "alpha", state: "working", state_says: "working", link: "/factories/alpha/", why: "", waiting: "Nothing waits on you.", read_at: "" }],
  refresh_seconds: 0,
};

// serve answers every request the page makes, and returns the dashboard it
// stands in for, whose token a test may change as a restart would.
async function serve(page, token) {
  test.info().annotations.push({ type: "sample", description: "one dashboard" });
  const dashboard = { token };
  const file = (name, type) => ({ status: 200, contentType: type, body: fs.readFileSync(path.join(assets, name)) });
  await page.route(origin + "/**", (route) => {
    const request = route.request();
    const address = new URL(request.url());
    if (address.pathname === "/assets/machinedash.js") {
      return route.fulfill(file("machinedash.js", "text/javascript; charset=utf-8"));
    }
    if (address.pathname === "/assets/machinedash.css") {
      return route.fulfill(file("machinedash.css", "text/css; charset=utf-8"));
    }
    if (address.pathname === "/api/view") {
      if (request.headers()["authorization"] !== "Bearer " + dashboard.token) {
        return route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "the one dashboard requires its token, as a bearer token" }) });
      }
      return route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(view) });
    }
    return route.fulfill(file("page.html", "text/html; charset=utf-8"));
  });
  return dashboard;
}

async function signIn(page, token) {
  await page.getByLabel("Token:").fill(token);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("a first visit with no token asks for it and says nothing was refused", async ({ page }) => {
  await serve(page, "right");
  await page.goto(origin + "/");

  await expect(page.locator("#sign-in")).toBeVisible();
  await expect(page.locator("#sign-in")).toContainText(firstVisit);
  await expect(page.locator("#sign-in-note")).toBeHidden();
  await expect(page.getByText(typedRefused)).toHaveCount(0);
  await expect(page.getByText(keptRefused)).toHaveCount(0);

  await signIn(page, "right");
  await expect(page.locator("#sign-in")).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("All factories");
});

test("a token typed in and refused says so, and what to do next", async ({ page }) => {
  await serve(page, "right");
  await page.goto(origin + "/");

  await signIn(page, "wrong");
  const note = page.locator("#sign-in-note");
  await expect(note).toBeVisible();
  await expect(note).toContainText(typedRefused);
  await expect(note).toContainText("Run yoyo director dashboard token and paste the whole line it prints below");
  await expect(note).not.toContainText(keptRefused);
  await expect(page.locator("#sign-in")).toBeVisible();
  await expect(page.getByLabel("Token:")).toBeFocused();
  expect(await page.evaluate((key) => window.localStorage.getItem(key), tokenKey)).toBeNull();

  // The right token then signs in and the refusal goes.
  await signIn(page, "right");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("All factories");
  await expect(note).toBeHidden();
});

test("a kept token gone stale after a restart says the dashboard restarted, and what to do next", async ({ page }) => {
  const dashboard = await serve(page, "before");
  await page.addInitScript(([key, token]) => {
    if (!window.sessionStorage.getItem("seeded")) {
      window.sessionStorage.setItem("seeded", "1");
      window.localStorage.setItem(key, token);
    }
  }, [tokenKey, "before"]);
  await page.goto(origin + "/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("All factories");

  // The one dashboard restarts and makes a new shared token.
  dashboard.token = "after";
  await page.reload();

  const note = page.locator("#sign-in-note");
  await expect(note).toBeVisible();
  await expect(note).toContainText(keptRefused);
  await expect(note).toContainText("The dashboard makes a new token each time it starts, so it has most likely restarted since then.");
  await expect(note).toContainText("Run yoyo director dashboard token to print the new one, and paste it below.");
  await expect(note).not.toContainText(typedRefused);
  // Nothing from the reading before the restart is left on the page.
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("");
  await expect(page.locator("#content")).toBeEmpty();

  await signIn(page, "after");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("All factories");
  await expect(note).toBeHidden();
});

test("the front page's link opens every work item through the one dashboard", async ({ page }) => {
  await openSample(page, "one-dashboard", "/factories/yoyodyne/");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  // A browser opening a page sends no token; only the page's readings do.
  const opened = page.waitForRequest((request) => request.isNavigationRequest() && new URL(request.url()).pathname === "/factories/yoyodyne/work-items");
  await page.getByRole("link", { name: "Every work item", exact: true }).click();
  const request = await opened;
  expect(request.headers()["authorization"]).toBeUndefined();
  expect((await request.response()).status()).toBe(200);

  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#work-items-rows > tr")).toHaveCount(17);
  await expect(page.locator("#work-items-says")).toContainText("17 items of 191.");
  await expect(page.getByRole("navigation", { name: "Factories" })).toContainText("This page: yoyodyne");
});
