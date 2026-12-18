import { expect, navTo, test } from "./fixtures";

// A person names how they pay in Settings, picks Card on an entry from Add and sees it in Activity; then renames Cash
// and archives it.
test("payment methods: add, use on an entry, rename, archive", async ({ page, account: _ }) => {
  await navTo(page, "Settings");
  await expect(page.getByRole("heading", { name: "Payment methods" })).toBeVisible();
  for (const name of ["Card", "Cash"]) {
    await page.getByLabel("New payment method").fill(name);
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect(page.getByRole("button", { name: `Archive ${name}` })).toBeVisible();
  }

  await navTo(page, "Activity");
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog.getByLabel("Amount").fill("12");
  await dialog.getByRole("radio", { name: "Food" }).click();
  await dialog.getByLabel("Note").fill("Lunch");
  await expect(dialog.getByRole("combobox", { name: "Payment method" })).toHaveText("None");
  await dialog.getByRole("combobox", { name: "Payment method" }).click();
  await page.getByRole("option", { name: "Card" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  // A cell on desktop, after the category on phones.
  await expect(page.getByText(/^(Food · )?Card$/).filter({ visible: true })).toHaveCount(1);

  await navTo(page, "Settings");
  await page.getByRole("button", { name: "Rename Cash" }).click();
  await page.getByLabel("New name for Cash").fill("Coins");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("button", { name: "Archive Coins" }).click();
  await expect(page.getByText("1 archived")).toBeVisible();
  await expect(page.getByRole("button", { name: "Archive Coins" })).toBeHidden();
  await expect(page.getByRole("button", { name: "Archive Card" })).toBeVisible();
});
