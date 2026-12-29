import type { Page } from "@playwright/test";

import { expect, home, join, mainNav, navTo, openSettings, PASSWORD, test } from "./fixtures";

const dialog = (page: Page) => page.getByRole("dialog");
const waiting = (page: Page) => page.getByRole("region", { name: /not sent yet$/ });
const kept = (page: Page) => page.getByText("Kept on this device: it's sent when the connection is back.").first();

/** Types an entry in the open form's fields and saves it. */
async function save(page: Page, amount: string, note: string) {
  await dialog(page).getByLabel(/^Amount/).fill(amount);
  await dialog(page).getByLabel("Note").fill(note);
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(dialog(page)).toBeHidden();
}

/** Adds an expense from the page's Add entry button. */
async function add(page: Page, amount: string, note: string) {
  await page.getByRole("button", { name: "Add entry" }).click();
  await save(page, amount, note);
}

/** The service worker controls the page: what it keeps opens the app with no signal. */
async function controlled(page: Page) {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
}

/** What the server has, oldest first. */
async function stored(page: Page) {
  const [mine]: { id: string }[] = await (await page.request.get("/api/spaces")).json();
  const { entries }: { entries: { id: string; note: string; homeAmount: number }[] } = await (await page.request.get(`/api/spaces/${mine.id}/entries`)).json();
  return entries.map((e) => `${e.note} ${e.homeAmount}`).sort();
}

// In a shop with no signal, the app open: the entries wait in sight, one is removed before it goes, the others are in
// Activity once the signal is back.
test("entries added offline wait, then go when the connection is back", async ({ page, context, account: _ }) => {
  await expect(home(page)).toBeVisible();
  await navTo(page, "Activity");
  await expect(page.getByText("No entries", { exact: true })).toBeVisible();
  await context.setOffline(true);
  await add(page, "12.50", "Market");
  await expect(kept(page)).toBeVisible();
  await add(page, "3", "Mistake");
  await expect(waiting(page).getByRole("listitem")).toHaveCount(2);
  await expect(waiting(page).getByRole("listitem").filter({ hasText: "Market" })).toContainText(/Waiting.*−€12\.50/);
  await waiting(page).getByRole("button", { name: "Remove Mistake" }).click();
  await expect(waiting(page).getByRole("listitem")).toHaveCount(1);

  await context.setOffline(false);
  await expect(page.getByText("1 waiting entry sent")).toBeVisible();
  await expect(waiting(page)).toBeHidden();
  await expect(page.getByRole("button", { name: /^Market/ })).toBeVisible();
  expect(await stored(page)).toEqual(["Market 1250"]);
});

// Opened with no signal, the app still adds: an income, and an expense in a currency whose rate it doesn't know. With
// the signal back it opens and sends them; the one no rate is known for says so and is put right.
test("opened offline, the app adds entries and sends them later", async ({ page, context, account: _ }) => {
  await controlled(page);
  await expect(home(page)).toBeVisible();
  // Everything the form needs is kept.
  await expect.poll(() => page.evaluate(() => localStorage.getItem("kipitspend.kept") ?? "")).toMatch(/"payment-methods"/);
  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole("status").getByText("You're offline. kipitspend opens when the connection is back.")).toBeVisible();

  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog(page).getByRole("radio", { name: "Income" }).click();
  await dialog(page).getByRole("radio", { name: "Salary" }).click();
  await save(page, "2000", "December");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog(page).getByRole("combobox", { name: "Currency" }).click();
  await page.getByRole("option", { name: "GBP" }).click();
  await expect(dialog(page).getByRole("combobox", { name: "Currency" })).toBeFocused();
  await expect(dialog(page).getByText("Leave it empty if you don't know it", { exact: false })).toBeVisible();
  await save(page, "10", "Taxi");
  await expect(waiting(page).getByRole("listitem").filter({ hasText: "Taxi" })).toContainText("The date's rate will apply, or else the last one you used.");
  await page.reload(); // kept across openings
  await expect(waiting(page).getByRole("listitem")).toHaveCount(2);

  await context.setOffline(false);
  await expect(home(page)).toBeVisible();
  const taxi = waiting(page).getByRole("listitem");
  await expect(taxi).toHaveCount(1);
  await expect(taxi).toContainText("Not sent: Enter a rate above zero, with 6 decimals at most.");
  expect(await stored(page)).toEqual(["December 200000"]);
  await taxi.getByRole("button", { name: "Correct Taxi" }).click();
  await expect(dialog(page).getByLabel("Amount")).toHaveValue("10.00");
  await dialog(page).getByLabel("1 GBP in EUR").fill("1.2");
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(waiting(page)).toBeHidden();
  expect(await stored(page)).toEqual(["December 200000", "Taxi 1200"]);
});

// The signal comes back while an entry is being typed on the offline screen: the form stays until it is saved.
test("the connection back doesn't take the form away", async ({ page, context, account: _ }) => {
  await controlled(page);
  await expect(home(page)).toBeVisible();
  await context.setOffline(true);
  await page.reload();
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog(page).getByLabel("Amount").fill("4");
  const back = page.waitForResponse((r) => r.url().endsWith("/api/auth/state") && r.ok());
  await context.setOffline(false);
  await back;
  await expect(dialog(page).getByLabel("Amount")).toHaveValue("4");
  await save(page, "4", "Coffee");
  await expect(home(page)).toBeVisible();
  await expect.poll(() => stored(page)).toEqual(["Coffee 400"]);
});

// A shared space opened on the device takes entries offline too.
test("an entry of a shared space waits and goes too", async ({ page, context, account: _ }) => {
  const res = await page.request.post("/api/spaces", { data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [] } });
  expect(res.ok(), "space").toBeTruthy();
  const flat = `/spaces/${(await res.json()).id}`;
  await page.goto(flat);
  await controlled(page);
  await expect(page.getByRole("heading", { name: "Flat", level: 1 })).toBeVisible();
  await expect.poll(() => page.evaluate(() => localStorage.getItem("kipitspend.kept") ?? "")).toMatch(/"rules"/);
  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole("combobox", { name: "Space" })).toHaveText("Flat");
  await add(page, "60", "Dinner");
  await expect(waiting(page).getByRole("listitem")).toContainText("Flat");
  await context.setOffline(false);
  await expect(waiting(page)).toBeHidden();
  await expect(page.getByRole("list", { name: "Activity" }).getByText("Dinner")).toHaveCount(1);
});

test.describe("the server out of reach", () => {
  // Playwright can't route what goes through a service worker in WebKit.
  test.use({ serviceWorkers: "block" });

  // Bars but no signal: the browser says it's online and the server never answers. The app offers adding meanwhile, and
  // opens when the answer comes.
  test("a connection that doesn't answer still lets one add an entry", async ({ page, account: _ }) => {
    await expect(home(page)).toBeVisible();
    await expect.poll(() => page.evaluate(() => localStorage.getItem("kipitspend.kept") ?? "")).toMatch(/"payment-methods"/);
    let back = () => {};
    const signal = new Promise<void>((resolve) => (back = resolve));
    await page.route("**/api/auth/state", async (route) => {
      await signal;
      await route.fallback();
    });
    await page.route("**/api/spaces/*/entries", (route) => (route.request().method() === "POST" ? route.abort() : route.fallback()), { times: 1 });
    await page.reload();
    await expect(page.getByText("Can't reach the server. Check your connection.")).toBeVisible();
    await add(page, "5", "Tea");
    await expect(waiting(page)).toBeVisible();
    back();
    await expect(home(page)).toBeVisible();
    await expect(waiting(page)).toBeHidden();
    expect(await stored(page)).toEqual(["Tea 500"]);
  });

  // The server has the entry but its answer never came: sent again, it is there once.
  test("an entry whose answer was lost is not added twice", async ({ page, account: _ }) => {
    await expect(home(page)).toBeVisible();
    let sends = 0;
    await page.route("**/api/spaces/*/entries", async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      if (sends++) return route.fallback();
      await route.fetch();
      await route.abort();
    });
    await add(page, "7", "Bread");
    await expect(page.getByText("1 waiting entry sent")).toBeVisible();
    await expect(waiting(page)).toBeHidden();
    expect(sends).toBe(2);
    expect(await stored(page)).toEqual(["Bread 700"]);
  });

  // A shared phone: Ana signs out with an entry waiting, warned; Bo signs in and neither sees nor sends it; it goes once
  // Ana is back.
  test("a waiting entry stays its account's own", async ({ page, account, baseURL, phone }) => {
    await expect(home(page)).toBeVisible();
    await page.route("**/api/spaces/*/entries", (route) => (route.request().method() === "POST" ? route.abort() : route.fallback()));
    await add(page, "7", "Secret");
    await expect(waiting(page)).toBeVisible();

    if (phone) await mainNav(page).getByRole("button", { name: "More" }).click();
    await page.getByRole("button", { name: /, account menu$/ }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    const warning = page.getByRole("alertdialog", { name: "Sign out with 1 entry not sent?" });
    await warning.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
    expect(await page.evaluate(() => localStorage.getItem("kipitspend.kept"))).toBeNull();
    await page.unrouteAll();

    await join(page, baseURL, "Bo");
    await expect(waiting(page)).toBeHidden();
    await openSettings(page);
    expect(await stored(page)).toEqual([]);
    await page.getByRole("button", { name: "Sign out", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();

    await page.getByLabel("Email").fill(account.email);
    await page.getByLabel("Password").fill(PASSWORD);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page.getByText("1 waiting entry sent")).toBeVisible();
    expect(await stored(page)).toEqual(["Secret 700"]);
  });
});
