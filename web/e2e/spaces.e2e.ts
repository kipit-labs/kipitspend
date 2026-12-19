import { expect, home, navTo, openSwitcher, test } from "./fixtures";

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
  await expect(page.getByText(/^Every month · next /)).toBeVisible();
  await page.getByRole("button", { name: /^Rent/ }).click();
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
