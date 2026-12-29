import type { Page } from "@playwright/test";

import { expect, navTo, test } from "./fixtures";

type Line = [kind: "expense" | "income", date: string, amount: number, category: string];

/** Adds entries to the personal space through the API. */
async function add(page: Page, lines: Line[]) {
  const [{ id }]: { id: string }[] = await (await page.request.get("/api/spaces")).json();
  const cs: { id: string; kind: string; name: string }[] = await (await page.request.get(`/api/spaces/${id}/categories`)).json();
  for (const [kind, date, amount, category] of lines) {
    const categoryId = cs.find((c) => c.kind === kind && c.name === category)!.id;
    const res = await page.request.post(`/api/spaces/${id}/entries`, { data: { kind, date, amount, currency: "EUR", categoryId, note: "" } });
    expect(res.ok(), `${kind} ${date}`).toBeTruthy();
  }
}

/** A table's row by its first cell. */
const row = (page: Page, region: string, name: RegExp) => page.getByRole("region", { name: region }).getByRole("row", { name });

const year = new Date().getFullYear();

// From the month to the year, then back a year: every figure is in a table, the year before's beside it.
test("year: a past year against the one before", async ({ page, account: _ }) => {
  await add(page, [
    ["income", `${year - 1}-01-31`, 200000, "Salary"],
    ["expense", `${year - 1}-01-05`, 15000, "Food"],
    ["expense", `${year - 1}-12-31`, 230000, "Travel"],
    ["expense", `${year - 2}-01-05`, 10000, "Food"],
    ["expense", `${year - 2}-06-05`, 2500, "Leisure"],
  ]);
  await navTo(page, "Budgets");
  await navTo(page, "Overview");
  await page.getByRole("radio", { name: "Year" }).click();
  await expect(page).toHaveURL(/\/year$/);
  await expect(page.getByRole("button", { name: "Next year" })).toBeDisabled();
  await page.getByRole("button", { name: "Previous year" }).click();

  await expect(page.getByText(`€125.00 in ${year - 2} (+1,860 %)`)).toBeVisible();
  await expect(page.getByText("-€450.00", { exact: true }).first()).toBeVisible();
  await expect(page.getByText(/counts up to/)).toBeHidden();
  await expect(row(page, "Month by month", /^January/)).toHaveText(`January${year - 2}€2,000.00–€150.00€100.00€1,850.00-€100.00`);
  await expect(row(page, "Month by month", /^December/)).toHaveText(`December${year - 2}––€2,300.00–-€2,300.00–`);
  await expect(row(page, "Spending by category", /^Food/)).toHaveText("Food€150.00+50 %€100.00");
  await expect(row(page, "Spending by category", /^Leisure/)).toHaveText("Leisure–-100 %€25.00");
  await expect(row(page, "Income by category", /^Salary/)).toHaveText("Salary€2,000.00–");
  // The table never makes the page scroll sideways.
  const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
  expect(scroll).toBeLessThanOrEqual(inner);

  await page.getByRole("radio", { name: "Month" }).click();
  await expect(page.getByRole("button", { name: "Previous month" })).toBeVisible();
});

// In French, a shared space's: the year still running is compared to the same day, and an entry added shows at once.
test("year: a shared space's, still running", async ({ page, account: _, phone }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Appart", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Ben", weight: 1 }] },
  });
  const { id }: { id: string } = await res.json();
  await page.request.patch("/api/me", { data: { language: "fr" } });
  await page.goto(`/spaces/${id}/overview`);
  await page.getByRole("radio", { name: "Année" }).click();
  await expect(page.getByText(`Rien en ${year} ni en ${year - 1}.`)).toBeVisible();

  await page.goto(`/spaces/${id}`);
  await page.getByRole("button", { name: phone ? "Ajouter à Appart" : "Ajouter", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(/^Montant/).fill("80");
  await dialog.getByRole("button", { name: "Enregistrer" }).click();
  await expect(dialog).toBeHidden();
  await page.goto(`/spaces/${id}/year`);
  const today = new Date();
  if (today.getMonth() !== 11 || today.getDate() !== 31)
    await expect(page.getByText(new RegExp(`^${year - 1} compte jusqu'au \\d+ .+ seulement, pour comparer les mêmes jours\\.$`))).toBeVisible();
  await expect(page.getByText(`0,00 € en ${year - 1}`).first()).toBeVisible();
  await expect(page.getByRole("region", { name: "Dépenses par catégorie" }).getByRole("row")).toHaveCount(2);
});
