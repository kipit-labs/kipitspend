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
