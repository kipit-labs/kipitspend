import type { Locator, Page } from "@playwright/test";

import { expect, home, navTo, test } from "./fixtures";

/** Opens a form with button and closes it with Escape: button has the focus again. */
async function closes(page: Page, button: Locator) {
  const shown = button.filter({ visible: true });
  await shown.click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(shown).toBeFocused();
}

/** Posts data and returns what was made. */
async function make<T>(page: Page, url: string, data: object): Promise<T> {
  const res = await page.request.post(url, { data });
  expect(res.ok(), url).toBeTruthy();
  return res.json();
}

const date = new Date().toISOString().slice(0, 10);

// One form serves all the rows of a list: each row's button gets the focus back, not the first one's.
test("closing a form gives the focus back to the button that opened it", async ({ page, account: _ }) => {
  const [{ id }]: { id: string }[] = await (await page.request.get("/api/spaces")).json();
  const categories: { id: string; name: string }[] = await (await page.request.get(`/api/spaces/${id}/categories`)).json();
  const categoryId = categories.find((c) => c.name === "Food")!.id;
  for (const note of ["Lunch", "Dinner"])
    await make(page, `/api/spaces/${id}/entries`, { kind: "expense", date, amount: 1200, currency: "EUR", categoryId, note });
  await page.reload();
  await expect(home(page)).toBeVisible();
  const lunch = page.getByRole("button", { name: /^Lunch/ });
  await closes(page, lunch);
  await navTo(page, "Activity");
  await closes(page, page.getByRole("button", { name: /^Dinner/ }));
  await closes(page, lunch);

  // Saved, too, and opened from the keyboard.
  await lunch.filter({ visible: true }).press("Enter");
  await page.getByRole("dialog").getByLabel("Amount").fill("15");
  await page.getByRole("dialog").getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("−€15.00").filter({ visible: true })).toBeVisible();
  await expect(lunch.filter({ visible: true })).toBeFocused();

  await navTo(page, "Recurring");
  await closes(page, page.getByRole("button", { name: "New recurring entry" }));
  await navTo(page, "Budgets");
  await closes(page, page.getByRole("button", { name: "Set a limit Food" }));
  await navTo(page, "Categories");
  await closes(page, page.getByRole("button", { name: "Edit Food" }));
});

test("closing a shared space's forms gives the focus back too", async ({ page, account: _ }) => {
  const { id } = await make<{ id: string }>(page, "/api/spaces", {
    name: "Flat",
    kind: "trip",
    currency: "EUR",
    budget: 0,
    weight: 1,
    members: [{ name: "Ben", weight: 1 }],
  });
  const { members } = await (await page.request.get(`/api/spaces/${id}`)).json();
  await make(page, `/api/spaces/${id}/ledger`, { kind: "put_in", date, amount: 10000, note: "", memberId: members[0].id });
  await page.goto(`/spaces/${id}`);
  await closes(page, page.getByRole("list", { name: "Activity" }).getByRole("button"));
  await page.getByRole("radio", { name: "Balances" }).click();
  await closes(page, page.getByRole("list", { name: "Closing" }).getByRole("button", { name: "Record" }));
  await navTo(page, "Members");
  await closes(page, page.getByRole("button", { name: "Add someone" }));
  // Opened from a row's menu, a form gives it back to the menu's button.
  const actions = page.getByRole("button", { name: "Actions for Ben" });
  await actions.click();
  await page.getByRole("menuitem", { name: "Change their part" }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(actions).toBeFocused();
  await navTo(page, "Settings");
  await closes(page, page.getByRole("button", { name: "Change: Budget" }));
  await closes(page, page.getByRole("button", { name: "Add a rule" }));
  await page.goto(`/spaces/${id}/recurring`);
  await closes(page, page.getByRole("button", { name: "New recurring entry" }));
});
