import type { Page } from "@playwright/test";

import { expect, navTo, test } from "./fixtures";

const header = "Date;Libellé;Montant\n";

/** Picks a CSV through the file chooser, as a person does. */
async function pick(page: Page, name: string, body: string) {
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Choose a file" }).click();
  await (await chooser).setFiles({ name, mimeType: "text/csv", buffer: Buffer.from(body) });
}

// A person imports their bank's file (day-first dates, decimal comma), fixes a category, imports it again (nothing
// added, the columns remembered), imports a newer one (the category guessed from the note) and exports it all.
test("import: columns, check, duplicates, guesses, export", async ({ page, account: _ }) => {
  await navTo(page, "Import and export");
  await pick(page, "bank.csv", header + "02/11/2026;CB 1234 BAKERY;-3,50\n05/11/2026;SALARY;1 800,00\n");

  await expect(page.getByRole("heading", { name: "Columns" })).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Libellé" })).toHaveText("Note");
  await expect(page.getByRole("combobox", { name: "Decimal mark" })).toHaveText("Comma (12,50)");
  await page.getByRole("combobox", { name: "Dates are" }).click();
  await page.getByRole("option", { name: "Day first (02/11/2026)" }).click();
  await page.getByRole("button", { name: "Next" }).click();

  await expect(page.getByRole("heading", { name: "Check" })).toBeVisible();
  await expect(page.getByText("2 new · 0 already there")).toBeVisible();
  await expect(page.getByText("+€1,800.00")).toBeVisible();
  await page.getByRole("combobox", { name: "Category, line 2" }).click();
  await page.getByRole("option", { name: "Food" }).click();
  await page.getByRole("button", { name: "Import 2 entries" }).click();
  await expect(page.getByText("2 entries imported")).toBeVisible();

  await page.getByRole("button", { name: "Import another file" }).click();
  await pick(page, "bank.csv", header + "02/11/2026;CB 1234 BAKERY;-3,50\n05/11/2026;SALARY;1 800,00\n");
  await expect(page.getByText("0 new · 2 already there")).toBeVisible();
  await page.getByRole("button", { name: "Back" }).click();
  await expect(page.getByRole("combobox", { name: "Dates are" })).toHaveText("Day first (02/11/2026)");
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("button", { name: "Back" }).click();
  await page.getByRole("button", { name: "Back" }).click();

  await pick(page, "later.csv", header + "12/11/2026;CB 9876 BAKERY;-4,00\n");
  await expect(page.getByRole("combobox", { name: "Category, line 2" })).toHaveText("Food");
  await page.getByRole("button", { name: "Import 1 entry" }).click();
  await expect(page.getByText("1 entry imported")).toBeVisible();

  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Export CSV" }).click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/^kipitspend-\d{4}-\d{2}-\d{2}\.csv$/);
  const chunks: Buffer[] = [];
  for await (const c of await file.createReadStream()) chunks.push(c as Buffer);
  const csv = Buffer.concat(chunks).toString();
  expect(csv).toContain("2026-11-02,expense,3.50,EUR,3.50,,Food,CB 1234 BAKERY,\n");
  expect(csv).toContain("2026-11-12,expense,4.00,EUR,4.00,,Food,CB 9876 BAKERY,\n");
  expect(csv).toMatch(/2026-11-05,income,1800\.00,EUR,1800\.00,,[^,]+,SALARY,\n/);
});

test("import: a line that can't be read is named", async ({ page, account: _ }) => {
  await navTo(page, "Import and export");
  await pick(page, "bad.csv", "date,amount\n2026-11-02,4\n2026-11-31,5\n");
  await page.getByRole("button", { name: "Next" }).click();
  await expect(page.getByRole("alert")).toHaveText("Line 3: the Date column can't be read. Check the columns and formats.");
  await page.getByRole("combobox", { name: "date" }).click();
  await page.getByRole("option", { name: "Ignore" }).click();
  await page.getByRole("button", { name: "Next" }).click();
  await expect(page.getByRole("alert")).toHaveText("Pick the column with the dates.");
});
