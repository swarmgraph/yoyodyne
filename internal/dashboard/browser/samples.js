// How a test opens the dashboard on one of the samples setup.js serves, and the
// `test` a file uses where it answers the page's requests with route.fetch.
"use strict";

const { expect, test: base } = require("@playwright/test");

// The page asks for its readings again on a timer, so a request can still be
// on its way through route.fetch when a test ends. Closing the page under it
// fails a test that had passed, so this test's page stops answering requests
// first and lets go of any still on its way.
const test = base.extend({
  page: async ({ page }, use) => {
    await use(page);
    await page.unrouteAll({ behavior: "ignoreErrors" });
  },
});

// The key the page keeps its token under in local storage
// (internal/dashboard/assets/dashboard.js).
const tokenKey = "yoyo-dashboard-token";

// openSample stores the sample's token in the page's local storage before the
// page loads, as a person who entered it once would have it, and opens the
// page at path. So no test goes through the token form except one about the
// form. The test is marked with the sample it opened, so count.js can say how
// many tests ran on each sample.
async function openSample(page, name, path) {
  const annotations = test.info().annotations;
  if (!annotations.some((annotation) => annotation.type === "sample" && annotation.description === name)) {
    annotations.push({ type: "sample", description: name });
  }
  const served = JSON.parse(process.env.YOYO_DASHBOARD_SAMPLES || "{}");
  const sample = served[name];
  if (!sample) {
    throw new Error("the sample data server is not serving the sample " + JSON.stringify(name) + "; add it to the samples setup.js starts");
  }
  await page.addInitScript(([key, token]) => {
    window.localStorage.setItem(key, token);
  }, [tokenKey, sample.token]);
  await page.goto(new URL(path || "/", sample.url).toString());
  return sample;
}

// openLoaded opens the main page on a sample, as openSample does, and waits
// until the page is ready and every section it shows has drawn its reading, so
// a check measures the page a person reads rather than one still loading.
async function openLoaded(page, name) {
  const sample = await openSample(page, name);
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#page > .state-ready > section[data-state=loading]:visible")).toHaveCount(0);
  return sample;
}

module.exports = { test, openSample, openLoaded, tokenKey };
