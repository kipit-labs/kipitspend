import { expect, navTo, test } from "./fixtures";

// A person adds their rent as a monthly entry from Add: today's is made at once, marked recurring. On the Recurring
// page they pause it, open it to its entries and change it, add their salary every two weeks and delete the rent.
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
  await expect(page.getByText("Every month", { exact: true })).toBeVisible();
  await expect(page.getByText(/^Next /)).toBeVisible();
  await page.getByRole("switch", { name: "Rent active" }).click();
  await expect(page.getByText("Paused", { exact: true })).toBeVisible();
  await page.getByRole("switch", { name: "Rent active" }).click();
  await expect(page.getByText(/^Next /)).toBeVisible();

  await page.getByRole("link", { name: /^Rent/ }).click();
  await expect(page.getByRole("heading", { name: "Rent", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Entries made" })).toBeVisible();
  await expect(page.getByText("Total so far -€950.00")).toBeVisible();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(dialog.getByRole("heading", { name: "Edit recurring entry" })).toBeVisible();
  await expect(dialog.getByRole("checkbox", { name: "Repeat" })).toBeHidden();
  await dialog.getByLabel("Amount").fill("1000");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("−€1,000.00")).toBeVisible();

  await navTo(page, "Recurring");
  await page.getByRole("button", { name: "New recurring entry" }).click();
  await dialog.getByRole("radio", { name: "Income" }).click();
  await dialog.getByLabel("Amount").fill("1400");
  await dialog.getByRole("radio", { name: "Salary" }).click();
  await dialog.getByLabel("Every").fill("2");
  await dialog.getByRole("combobox", { name: "Period" }).click();
  await page.getByRole("option", { name: "weeks" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "Every 2 weeks" }).getByText(/^Next /)).toBeVisible();
  // −1000 a month, +1400 × 52 / 24.
  await expect(page.getByText("+€2,033.33")).toBeVisible();
  // The overview lists what comes next.
  await navTo(page, "Overview");
  await expect(page.getByRole("heading", { name: "Coming up" })).toBeVisible();
  await navTo(page, "Recurring");

  await page.getByRole("link", { name: /^Rent/ }).click();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await dialog.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("Recurring entry deleted")).toBeVisible();
  // Back on the list, without it.
  await expect(page.getByRole("link", { name: /^Salary/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /^Rent/ })).toBeHidden();
  // Its entries stay.
  await navTo(page, "Activity");
  await expect(page.getByRole("button", { name: /^Rent/ })).toBeVisible();
});

// From an entry to the recurring one that made it and back; its entry deleted there and put back with Undo is still
// its.
test("recurring: an entry and its schedule lead to each other", async ({ page, account: _ }) => {
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog.getByLabel("Amount").fill("12");
  await dialog.getByLabel("Note").fill("Music");
  await dialog.getByRole("checkbox", { name: "Repeat" }).check();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();

  await navTo(page, "Activity");
  await page.getByRole("button", { name: /^Music/ }).click();
  await dialog.getByRole("link", { name: "Made by a recurring entry" }).click();
  await expect(dialog).toBeHidden();
  await expect(page).toHaveURL(/\/recurring\/[^/]+$/);
  await expect(page.getByRole("heading", { name: "Music", level: 1 })).toBeVisible();

  const made = page.getByRole("button", { name: /−€12\.00$/ });
  await made.click();
  await expect(dialog.getByRole("heading", { name: "Edit entry" })).toBeVisible();
  await dialog.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("None yet.")).toBeVisible();
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(made).toBeVisible();
  await expect(page.getByText("Total so far -€12.00")).toBeVisible();
});
