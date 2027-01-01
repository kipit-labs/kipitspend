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
  // Spent on from the 1st of the month: the rent is the 2nd's.
  await expect(page.getByText("Restaurants").first()).toBeVisible();
});

test("shows how far it is while it downloads, and says when it can't start", async ({ page, browserName }) => {
  test.skip(browserName === "webkit", "Playwright can't hold a worker's request in WebKit");
  await page.route("**/server-*.bin", (route) => route.abort());
  await page.goto("?lang=en");
  await expect(page.getByText("The demo couldn't start")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeHidden();
  await page.unroute("**/server-*.bin");
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/server-*.bin", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto("?lang=en");
  await expect(page.getByText("Getting the demo ready…")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeVisible();
  release();
  await expect(page.getByRole("heading", { name: "Latest entries" })).toBeVisible({ timeout: 30_000 });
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
  await page.goto("settings");
  await expect(page.getByText("Not in the demo: a passkey would stay")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("button", { name: "Add a passkey" })).toBeDisabled();
});
