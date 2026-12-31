import type { Page } from "@playwright/test";

import { expect, home, join, navTo, openSwitcher, test } from "./fixtures";

// A flat's rent, added once from its ledger as a monthly entry: this month's is made at once, shared, and the space's
// Recurring, Overview and Budgets pages all count it, apart from the personal ones. The app reopens in the flat.
test("spaces: a shared space's recurring, overview and budgets", async ({ page, account: _, phone }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Ben", weight: 1 }] },
  });
  expect(res.ok(), "space").toBeTruthy();
  const { id }: { id: string } = await res.json();
  await page.goto(`/spaces/${id}`);
  await expect(page.getByRole("heading", { name: "Flat", level: 1 })).toBeVisible();

  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: phone ? "Add to Flat" : "Add", exact: true }).click();
  await dialog.getByLabel("Amount (EUR)").fill("900");
  await dialog.getByLabel("Note").fill("Rent");
  await dialog.getByRole("checkbox", { name: "Repeat" }).check();
  await expect(dialog.getByLabel("First date")).toBeVisible();
  await expect(dialog.getByRole("combobox", { name: "Period" })).toHaveText("month");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("list", { name: "Activity" }).getByText("Rent")).toBeVisible();

  await navTo(page, "Recurring");
  await expect(page.getByText("Every month", { exact: true })).toBeVisible();
  await expect(page.getByText(/^Next /)).toBeVisible();
  await page.getByRole("link", { name: /^Rent/ }).click();
  // The entry it made opens as the ledger has it, and leads back.
  await page.getByRole("button", { name: /−€900\.00$/ }).click();
  await expect(dialog.getByRole("switch", { name: "For Ben" })).toBeChecked();
  await dialog.getByRole("link", { name: "Made by a recurring entry" }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(dialog.getByRole("heading", { name: "Edit recurring entry" })).toBeVisible();
  await expect(dialog.getByRole("switch", { name: "For Ben" })).toBeChecked();
  await dialog.getByLabel("Amount (EUR)").fill("1000");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("−€1,000.00")).toBeVisible();

  await navTo(page, "Budgets");
  await page.getByRole("button", { name: "Set a limit", exact: true }).click();
  await dialog.getByLabel("Limit a month (EUR)").fill("1500");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("region", { name: "All spending" }).getByRole("meter")).toHaveAttribute("aria-valuetext", "€900.00 of €1,500.00");

  await navTo(page, "Overview");
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/spaces/${id}/overview$`));
  await expect(page.getByText("Budget left")).toBeVisible();
  await expect(page.getByText("€600.00", { exact: true })).toBeVisible();

  // The personal space has none of it.
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: "Personal" }).click();
  await expect(home(page)).toBeVisible();
  await navTo(page, "Recurring");
  await expect(page.getByText("No recurring entries")).toBeVisible();
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: /^Flat/ }).click();
  await expect(page.getByRole("heading", { name: "Flat", level: 1 })).toBeVisible();

  // Opened again, the app starts in the flat.
  await page.goto("/");
  await expect(page).toHaveURL(new RegExp(`/spaces/${id}/overview$`));
  await expect(home(page)).toBeVisible();
});

// Someone who isn't a member opens a space's pages by their address: they land on their own overview, see none of
// its money, and the API answers 404.
test("spaces: a non-member gets none of it", async ({ page, account: _, stranger, baseURL }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Private", kind: "other", currency: "EUR", budget: 0, weight: 1, members: [] },
  });
  expect(res.ok(), "space").toBeTruthy();
  const { id }: { id: string } = await res.json();
  await join(stranger, baseURL, "Cy");
  for (const at of [`/spaces/${id}`, `/spaces/${id}/overview`, `/spaces/${id}/recurring`]) {
    await stranger.goto(at);
    await expect(home(stranger)).toBeVisible();
    await expect(stranger).toHaveURL(/\/$/);
  }
  await expect(stranger.getByText("Private")).toHaveCount(0);
  expect((await stranger.request.get(`/api/spaces/${id}/ledger`)).status()).toBe(404);
});

// A viewer of a flat can't open its entries, but goes from one to the recurring entry that made it, and reads that.
test("spaces: a viewer reads a recurring entry's page", async ({ page, account: _, stranger, baseURL }) => {
  const name = `Vi ${crypto.randomUUID()}`;
  await join(stranger, baseURL, name);
  const people: { id: string; name: string }[] = await (await page.request.get("/api/people")).json();
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ userId: people.find((p) => p.name === name)!.id, role: "viewer", weight: 1 }] },
  });
  expect(res.ok(), "space").toBeTruthy();
  const { id }: { id: string } = await res.json();
  const categories: { id: string; kind: string }[] = await (await page.request.get(`/api/spaces/${id}/categories`)).json();
  const date = new Date().toISOString().slice(0, 10);
  const made = await page.request.post(`/api/spaces/${id}/recurring`, {
    data: { kind: "expense", date, amount: 90000, currency: "EUR", categoryId: categories.find((c) => c.kind === "expense")!.id, note: "Rent", every: 1, unit: "month" },
  });
  expect(made.ok(), "recurring").toBeTruthy();
  expect((await page.request.post(`/api/spaces/${id}/recurring/run`)).ok(), "run").toBeTruthy();

  await stranger.goto(`/spaces/${id}`);
  await stranger.getByRole("link", { name: "Made by a recurring entry" }).click();
  await expect(stranger.getByRole("heading", { name: "Rent", level: 1 })).toBeVisible();
  await expect(stranger.getByText("Total so far -€900.00")).toBeVisible();
  await expect(stranger.getByRole("button", { name: "Edit", exact: true })).toHaveCount(0);
});

/** Has the server's answers say that the space id is one kipitid holds. The provider here holds none:
 * cmd/kipitspend's journeys test the server's side. */
async function asKipitid(page: Page, id: string, is: { waiting: boolean; linked: boolean }) {
  await page.route("**/api/auth/state", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), account: "https://id.example.com/account" } });
  });
  await page.route("**/api/spaces", async (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    const res = await route.fetch();
    const all: { id: string }[] = await res.json();
    await route.fulfill({ response: res, json: all.map((s) => (s.id === id ? { ...s, waiting: is.waiting } : s)) });
  });
  await page.route(`**/api/spaces/${id}`, async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), linked: is.linked } });
  });
  await page.route(`**/api/spaces/${id}/start`, async (route) => {
    is.waiting = false;
    await route.fallback();
  });
  await page.route(`**/api/spaces/${id}/connect`, async (route) => {
    is.linked = true;
    await route.fulfill({ json: { ...(await (await page.request.get(`/api/spaces/${id}`)).json()), linked: true } });
  });
}

async function madeSpace(page: Page, kind: string, name: string) {
  const res = await page.request.post("/api/spaces", { data: { name, kind, currency: "EUR", budget: 0, weight: 1, members: [] } });
  expect(res.ok(), "space").toBeTruthy();
  return ((await res.json()) as { id: string }).id;
}

test.describe("with kipitid", () => {
  test.use({ serviceWorkers: "block" }); // it would answer the requests page.route changes
  test.afterEach(async ({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

  // A trip planned in another app is offered where one would make it a second time, and joins the switcher once used.
  test("spaces: one made in another kipit app is used here", async ({ page, account: _ }) => {
    const id = await madeSpace(page, "trip", "Vercors");
    await asKipitid(page, id, { waiting: true, linked: true });
    await page.reload();
    await openSwitcher(page);
    await expect(page.getByRole("menuitem", { name: "New space" })).toBeVisible();
    await expect(page.getByRole("menuitem", { name: /Vercors/ })).toBeHidden();
    await page.getByRole("menuitem", { name: "New space" }).click();
    await page.getByRole("list", { name: "Made in another kipit app" }).getByRole("button", { name: "Use Vercors" }).click();
    await expect(page.getByRole("heading", { name: "Vercors", level: 1 })).toBeVisible();
    await expect(page.getByRole("dialog")).toBeHidden();

    await navTo(page, "Settings");
    await expect(page.getByText("In every kipit app")).toBeVisible();
    await expect(page.getByRole("button", { name: "Connect" })).toBeHidden();
    await page.getByRole("button", { name: "Change: Currency" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Currency").click();
    await page.getByRole("option", { name: /CHF/ }).click();
    await dialog.getByRole("button", { name: "Save" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText("CHF", { exact: true })).toBeVisible();
    await openSwitcher(page);
    await expect(page.getByRole("menuitem", { name: /Vercors/ })).toBeVisible();
  });

  test("spaces: one from before is connected to the other apps", async ({ page, account: _ }) => {
    const id = await madeSpace(page, "flat", "Flat");
    await asKipitid(page, id, { waiting: false, linked: false });
    await page.goto(`/spaces/${id}/settings`);
    await page.getByRole("button", { name: "Connect" }).click();
    await page.getByRole("alertdialog", { name: "Connect Flat?" }).getByRole("button", { name: "Connect" }).click();
    await expect(page.getByText("Its name, dates and members are the same in all of them.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Connect" })).toBeHidden();
    await page.getByRole("button", { name: "Delete space" }).click();
    await expect(page.getByRole("alertdialog", { name: "Delete Flat?" })).toContainText("each keeps what it has in it");
  });
});
