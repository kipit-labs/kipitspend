import { expect, navTo, test } from "./fixtures";

// A person adds their rent as a monthly entry from Add: today's is made at once, marked recurring. On the Recurring
// page they pause it, change it, add their salary every two weeks and delete the rent.
test("recurring: repeat from Add, pause, edit, delete", async ({ page, account: _ }) => {
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog.getByLabel("Amount").fill("950");
  await dialog.getByRole("radio", { name: "Housing" }).click();
  await dialog.getByLabel("Note").fill("Rent");
  await dialog.getByRole("checkbox", { name: "Repeat" }).check();
  await expect(dialog.getByLabel("First date")).toBeVisible();
  await expect(dialog.getByRole("combobox", { name: "Period" })).toHaveText("month");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();

  await navTo(page, "Activity");
  const rent = page.getByRole("button", { name: /^Rent/ });
  await expect(rent).toBeVisible();
  await expect(page.getByRole("img", { name: "Recurring" }).filter({ visible: true })).toHaveCount(1);

  await navTo(page, "Recurring");
  await expect(page.getByText(/^Every month · next /)).toBeVisible();
  await page.getByRole("switch", { name: "Rent active" }).click();
  await expect(page.getByText("Every month · Paused")).toBeVisible();
  await page.getByRole("switch", { name: "Rent active" }).click();
  await expect(page.getByText(/^Every month · next /)).toBeVisible();

  await page.getByRole("button", { name: /^Rent/ }).click();
  await expect(dialog.getByRole("heading", { name: "Edit recurring entry" })).toBeVisible();
  await expect(dialog.getByRole("checkbox", { name: "Repeat" })).toBeHidden();
  await dialog.getByLabel("Amount").fill("1000");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("−€1,000.00")).toBeVisible();

  await page.getByRole("button", { name: "New recurring entry" }).click();
  await dialog.getByRole("radio", { name: "Income" }).click();
  await dialog.getByLabel("Amount").fill("1400");
  await dialog.getByRole("radio", { name: "Salary" }).click();
  await dialog.getByLabel("Every").fill("2");
  await dialog.getByRole("combobox", { name: "Period" }).click();
  await page.getByRole("option", { name: "weeks" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText(/^Every 2 weeks · next /)).toBeVisible();
  // −1000 a month, +1400 × 52 / 24.
  await expect(page.getByText("+€2,033.33")).toBeVisible();
  // The overview lists what comes next.
  await navTo(page, "Overview");
  await expect(page.getByRole("heading", { name: "Coming up" })).toBeVisible();
  await navTo(page, "Recurring");

  await page.getByRole("button", { name: /^Rent/ }).click();
  await dialog.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("Recurring entry deleted")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Rent/ })).toBeHidden();
  // Its entries stay.
  await navTo(page, "Activity");
  await expect(page.getByRole("button", { name: /^Rent/ })).toBeVisible();
});
