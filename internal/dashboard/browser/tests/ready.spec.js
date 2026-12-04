// Check 1 of docs/designs/dashboard-browser-tests.md: the page is ready. It is
// also the readiness check of the environment that provides a browser, which
// `make dashboard-browser-ready` runs alone by its @ready tag.
"use strict";

const { test, expect } = require("@playwright/test");
const { openSample } = require("../samples");

test("the page loads with its token and reads the harness's state @ready", async ({ page }) => {
  await openSample(page, "quiet");

  await expect(page).toHaveTitle("yoyodyne — yoyo dashboard");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("yoyodyne");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#band")).not.toHaveAttribute("data-state", "loading");
  await expect(page.getByText("The read model could not be read")).toBeHidden();
  await expect(page.locator('.panel[data-state="error"]')).toHaveCount(0);
});
