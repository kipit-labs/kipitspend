import type { Page } from "@playwright/test";

import { expect, navTo, test } from "./fixtures";

/** Opens the add sheet: the header button on desktop, the floating one on phones. */
async function add(page: Page, phone: boolean) {
  await page.getByRole("button", { name: phone ? "Add to Lisbon" : "Add", exact: true }).click();
}

// A person makes a trip with a guest, puts money in, spends some of it for both, then evens up and closes it from
// the Members tab: every step's sentence and the pot's balance follow.
test("groups: a trip's pot, evened up and closed", async ({ page, account: _, phone }) => {
  await navTo(page, "Groups");
  await page.getByRole("button", { name: "New group" }).first().click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("radio", { name: "Trip" }).click();
  await dialog.getByLabel("Name", { exact: true }).fill("Lisbon");
  await dialog.getByLabel("A guest's name").fill("Ben");
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await expect(dialog.getByLabel("Part of Ben")).toHaveValue("1");
  await dialog.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("heading", { name: "Lisbon", level: 1 })).toBeVisible();
  await expect(page.getByText("Nothing yet")).toBeVisible();

  await add(page, phone);
  await dialog.getByRole("radio", { name: "Put in" }).click();
  await dialog.getByLabel("Amount (EUR)").fill("100");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();

  await add(page, phone);
  await dialog.getByLabel("Amount (EUR)").fill("60");
  await dialog.getByLabel("Note").fill("Dinner");
  await expect(dialog.getByRole("radio", { name: "From the pot" })).toBeChecked();
  await expect(dialog.getByRole("switch", { name: "For Ben" })).toBeChecked();
  await expect(dialog.getByText("€30.00")).toHaveCount(2);
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("list", { name: "Activity" }).getByText("Dinner")).toBeVisible();
  await expect(page.getByText("You are €70.00 ahead")).toBeVisible();

  await page.getByRole("radio", { name: "Members" }).click();
  const evenUp = page.getByRole("list", { name: "Even up" }).getByRole("listitem");
  await expect(evenUp).toHaveText(/Ben puts in €30\.00/);
  await evenUp.getByRole("button", { name: "Record" }).click();
  await expect(dialog.getByLabel("Amount (EUR)")).toHaveValue("30.00");
  await expect(dialog.getByRole("radio", { name: "Ben" })).toBeChecked();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Everyone is at their part.")).toBeVisible();

  const closing = page.getByRole("list", { name: "Closing" }).getByRole("listitem");
  await expect(closing).toHaveText(/The pot gives Ana €70\.00/);
  await closing.getByRole("button", { name: "Record" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Nothing to pay.")).toBeVisible();
  await expect(page.getByText("You are even")).toBeVisible();

  await page.getByRole("link", { name: "Groups" }).first().click();
  await expect(page.getByRole("list", { name: "Groups" }).getByText("Lisbon")).toBeVisible();
});

// What a person pays for a group shows in their own activity and leads to the group; there they change parts and
// members, rename it, then leave it.
test("groups: settings, and own entries lead to the group", async ({ page, account: _ }) => {
  const res = await page.request.post("/api/groups", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Ben", weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const g: { id: string; members: { id: string; name: string }[] } = await res.json();
  const ana = g.members.find((m) => m.name === "Ana")!.id;
  const [cat]: { id: string }[] = await (await page.request.get(`/api/groups/${g.id}/categories`)).json();
  const spent = await page.request.post(`/api/groups/${g.id}/entries`, {
    data: { kind: "spent", date: new Date().toLocaleDateString("sv"), amount: 4000, memberId: ana, categoryId: cat.id, note: "Rent" },
  });
  expect(spent.ok(), "entry").toBeTruthy();

  await navTo(page, "Activity");
  await page.getByRole("button", { name: /Flat · Rent/ }).filter({ visible: true }).click();
  await expect(page.getByRole("heading", { name: "Flat", level: 1 })).toBeVisible();

  await page.getByRole("button", { name: "Group settings" }).click();
  const dialog = page.getByRole("dialog");
  const part = dialog.getByLabel("Part of Ben");
  await part.fill("3");
  const saved = page.waitForResponse((r) => r.url().includes("/members/") && r.request().method() === "PATCH");
  await part.blur();
  expect((await saved).ok()).toBeTruthy();
  await dialog.getByLabel("A guest's name").fill("Cleo");
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await dialog.getByRole("button", { name: "Remove Cleo" }).click();
  await expect(dialog.getByText("Cleo")).toBeHidden();
  await dialog.getByLabel("Name", { exact: true }).fill("Our flat");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("heading", { name: "Our flat", level: 1 })).toBeVisible();
  await page.getByRole("radio", { name: "Members" }).click();
  await expect(page.getByText("Ben · 75%")).toBeVisible();

  await page.getByRole("button", { name: "Group settings" }).click();
  await dialog.getByRole("button", { name: "Leave" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Leave" }).click();
  await expect(page.getByText("No group yet")).toBeVisible();
});
