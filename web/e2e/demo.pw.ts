import { expect, test } from "@playwright/test";

let errors: string[];
test.beforeEach(({ page }) => {
  errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
});
test.afterEach(() => expect(errors, "uncaught errors in the page").toEqual([]));

test("opens signed in with money in it, in the language asked for", async ({ page }) => {
  await page.goto("?lang=fr");
  await expect(page.getByRole("heading", { name: "Les six derniers mois" })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Démo avec de l'argent inventé.")).toBeVisible();
  await expect(page.getByText("Logement").first()).toBeVisible();
});

test("shows what is added", async ({ page }) => {
  await page.goto("?lang=en");
  await page.getByRole("button", { name: "Add entry" }).first().click({ timeout: 30_000 });
  const form = page.getByRole("dialog");
  await form.getByLabel("Amount").fill("12.30");
  await form.getByRole("radio", { name: "Groceries" }).click();
  await form.getByLabel("Note").fill("Strawberries");
  await form.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Strawberries").first()).toBeVisible();
});

test("an address of the app opens after a first visit, and the export downloads", async ({ page }) => {
  await page.goto("?lang=en");
  await expect(page.getByRole("heading", { name: "Latest entries" })).toBeVisible({ timeout: 30_000 });
  await page.goto("import");
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Export CSV" }).click({ timeout: 30_000 });
  expect(await (await download).failure()).toBeNull();
});
