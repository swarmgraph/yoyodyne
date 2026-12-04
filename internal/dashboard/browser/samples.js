// How a test opens the dashboard on one of the samples setup.js serves.
"use strict";

// The key the page keeps its token under in local storage
// (internal/dashboard/assets/dashboard.js).
const tokenKey = "yoyo-dashboard-token";

// openSample stores the sample's token in the page's local storage before the
// page loads, as a person who entered it once would have it, and opens the
// page at path. So no test goes through the token form except one about the
// form.
async function openSample(page, name, path) {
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

module.exports = { openSample, tokenKey };
