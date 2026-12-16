// The check that the page is ready (docs/designs/dashboard-design.md, under
// "Browser tests"). It is also the readiness check of the environment that
// provides a browser, which `make dashboard-browser-ready` runs alone by its
// @ready tag. It runs on the quiet sample, and on the long sample, whose lists
// are as long as real ones (internal/dashboard/fixtureserver/long.go), so the
// page is ready on both.
"use strict";

const { test, expect } = require("@playwright/test");
const { openSample } = require("../samples");

for (const sample of ["quiet", "long"]) {
  test(`the page loads with its token and reads the harness's state on the ${sample} sample @ready`, async ({ page }) => {
    await openSample(page, sample);

    await expect(page).toHaveTitle("yoyodyne — yoyo dashboard");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("yoyodyne");
    await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
    await expect(page.locator("#yours")).not.toHaveAttribute("data-state", "loading");
    await expect(page.getByText("The read model could not be read")).toBeHidden();
    await expect(page.locator('.panel[data-state="error"]')).toHaveCount(0);
  });
}
