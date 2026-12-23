import type { Locator, Page } from "@playwright/test";

import { expect, home, navTo, test } from "./fixtures";

const heading = (page: Page, name: string) => page.getByRole("heading", { name, level: 1 });
const scrollY = (page: Page) => page.evaluate(() => Math.round(window.scrollY));

/** Scrolls the page down to y, checked: the page must be tall enough. */
async function scrollTo(page: Page, y: number) {
  await page.evaluate((y) => window.scrollTo(0, y), y);
  expect(await scrollY(page)).toBe(y);
}

/** The page is scrolled to y, give or take the few pixels its first layout may shrink by, which WebKit follows. */
const near = (page: Page, y: number) => expect.poll(async () => Math.abs((await scrollY(page)) - y)).toBeLessThan(10);

/** The entry called note, shown: Activity has a table and a list by day, one of them hidden. */
const entry = (page: Page, note: string) => page.getByText(note, { exact: true }).filter({ visible: true });

/** Adds enough entries, this month and the last, for Overview and Activity to be taller than the screen. */
async function fill(page: Page) {
  const space = `/api/spaces/${(await (await page.request.get("/api/spaces")).json())[0].id}`;
  const categories: { id: string; kind: string }[] = await (await page.request.get(`${space}/categories`)).json();
  const categoryId = categories.find((c) => c.kind === "expense")!.id;
  const now = new Date();
  for (const [name, back] of [["Lunch", 0], ["Dinner", 1]] as const) {
    const date = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - back, 1)).toISOString().slice(0, 10);
    for (let i = 1; i <= 20; i++) {
      const res = await page.request.post(`${space}/entries`, { data: { kind: "expense", date, amount: 100 * i, currency: "EUR", categoryId, note: `${name} ${i}` } });
      expect(res.ok(), "entry").toBeTruthy();
    }
  }
  await page.reload();
  await expect(home(page)).toBeVisible();
}

test("a link opens its page at the top, back and forward where it was left", async ({ page, account: _ }) => {
  await fill(page);
  await navTo(page, "Activity");
  await expect(entry(page, "Lunch 1")).toBeVisible();
  await scrollTo(page, 400);

  await navTo(page, "Overview");
  await expect(home(page)).toBeFocused();
  expect(await scrollY(page)).toBe(0);
  await expect(entry(page, "Lunch 20")).toBeVisible();
  await scrollTo(page, 150);

  await page.goBack();
  await expect(heading(page, "Activity")).toBeFocused();
  await near(page, 400);
  await page.goForward();
  await expect(home(page)).toBeFocused();
  await near(page, 150);
});

test("changing the month or a filter stays where the page is", async ({ page, account: _ }) => {
  await fill(page);
  const press = (l: Locator) => l.evaluate((e: HTMLElement) => e.click()); // Playwright's own click may scroll
  await expect(entry(page, "Lunch 20")).toBeVisible();
  await scrollTo(page, 120);
  await press(page.getByRole("button", { name: "Previous month" }));
  await expect(entry(page, "Dinner 20")).toBeVisible();
  expect(await scrollY(page)).toBe(120);

  await navTo(page, "Activity");
  await expect(entry(page, "Lunch 1")).toBeVisible();
  await scrollTo(page, 300);
  const filtered = page.waitForResponse(/\/entries\?.*kind=expense/);
  await press(page.getByRole("radio", { name: "Out" }));
  await filtered;
  await expect(entry(page, "Lunch 1")).toBeVisible();
  expect(await scrollY(page)).toBe(300);
  await press(page.getByRole("button", { name: "Previous month" }));
  await expect(entry(page, "Dinner 1")).toBeVisible();
  expect(await scrollY(page)).toBe(300);
});

test("closing the Add form gives the focus back to its button", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  const closes = async (add: Locator) => {
    await add.click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toBeHidden();
    await expect(add).toBeFocused();
  };
  const add = page.getByRole("button", { name: "Add entry" }).filter({ visible: true });
  await closes(add);

  // Saved, too.
  await add.click();
  await page.getByRole("dialog").getByLabel("Amount").fill("12");
  await page.getByRole("dialog").getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(add).toBeFocused();

  // A shared space adds to itself, with buttons of its own.
  const res = await page.request.post("/api/spaces", { data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [] } });
  await page.goto(`/spaces/${(await res.json()).id}`);
  await closes(page.getByRole("button", { name: phone ? "Add to Flat" : "Add", exact: true }).filter({ visible: true }));
});
