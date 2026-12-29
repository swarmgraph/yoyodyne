// What the main page's decisions window says when an act's answer is lost, so
// that it is not known whether the act was taken (docs/designs/one-dashboard.md,
// "When a request is sent to a factory again"): never that nothing was done,
// with what was written kept, and the list of what waits read again after a
// decision. The document page's own places are held to the same in
// document-page.spec.js.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { lostAnswers } = require("../lost-answers");

for (const lost of lostAnswers) {
  test(`a decision and a question met by ${lost.name} are said not to be known taken, and what was written is kept`, async ({ page }) => {
    let standing = null;
    await page.route("**/api/standing", async (route) => {
      const response = await route.fetch();
      const body = await response.json();
      await route.fulfill({ response, json: standing ? standing(body) : body });
    });
    await openLoaded(page, "documents-waiting");
    await page.getByRole("button", { name: "Read each decision whole and decide, one at a time" }).click();
    const decide = page.locator("#decide");
    const outcome = page.locator("#decide-outcome");
    const shown = decide.locator("#decide-fields");
    await expect(decide.getByRole("button", { name: "Decline", exact: true })).toBeVisible();
    const id = (await page.request.get(page.url() + "api/standing", { headers: { Authorization: "Bearer " + await page.evaluate(() => localStorage.getItem("yoyo-dashboard-token")) } }).then((answer) => answer.json())).operator_decisions[0].id;
    await expect(shown).toContainText(id);
    await page.route("**/api/acts/*", lost.answer);

    await decide.getByRole("button", { name: "Ask first", exact: true }).click();
    await page.locator("#decide-question").fill("Why a day ahead?");
    await decide.getByRole("button", { name: "Send the question" }).click();
    await expect(outcome).toContainText("It is not known whether your question was sent. `yoyo ");
    await expect(outcome).toContainText(lost.why);
    await expect(outcome).not.toContainText(/nothing was|refused/i);
    await expect(page.locator("#decide-question")).toHaveValue("Why a day ahead?");

    await decide.getByRole("button", { name: "Decline", exact: true }).click();
    await page.locator("#decide-reason").fill("Not yet.");
    await decide.getByRole("button", { name: "Decline it" }).click();
    await expect(outcome).toContainText("It is not known whether your decision on " + id + " was recorded.");
    await expect(outcome).toContainText(lost.why);
    await expect(outcome).not.toContainText(/nothing was|refused/i);
    await expect(page.locator("#decide-reason")).toHaveValue("Not yet.");
    await expect(shown).toContainText(id);

    // Where the decision was taken, the list read again no longer holds it.
    standing = (body) => Object.assign(body, { operator_decisions: body.operator_decisions.filter((each) => each.id !== id) });
    await decide.getByRole("button", { name: "Decline it" }).click();
    await expect(shown).not.toContainText(id);
    await expect(outcome).toContainText("your decision on " + id);
  });
}
