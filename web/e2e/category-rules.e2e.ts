import type { Page } from "@playwright/test";

import { expect, navTo, test } from "./fixtures";

const dialog = (page: Page) => page.getByRole("dialog");

/** Adds a rule from the Rules tab: entries whose note contains note go to category. */
async function rule(page: Page, note: string, category: string) {
  await page.getByLabel("The note contains").fill(note);
  await page.getByRole("combobox", { name: "Category" }).click();
  await page.getByRole("option", { name: category }).click();
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByRole("button", { name: `Remove the rule ${note}` })).toBeVisible();
}

/** The personal space's path in the API, and its spending categories' ids by name. */
async function mine(page: Page) {
  const [{ id }]: { id: string }[] = await (await page.request.get("/api/spaces")).json();
  const cs: { id: string; kind: string; name: string }[] = await (await page.request.get(`/api/spaces/${id}/categories`)).json();
  return { path: `/api/spaces/${id}`, category: Object.fromEntries(cs.filter((c) => c.kind === "expense").map((c) => [c.name, c.id])) };
}

// Two rules, the first that fits wins: the form follows the note as it is typed, offline too, until she picks a
// category herself; an imported line follows them as well.
test("category rules: adding and importing", async ({ page, context, account: _ }) => {
  await navTo(page, "Categories");
  await page.getByRole("tab", { name: "Rules" }).click();
  await rule(page, "market", "Groceries");
  await rule(page, "night market", "Leisure");

  await navTo(page, "Activity");
  const form = dialog(page);
  const radio = (name: string) => form.getByRole("radio", { name });
  await page.getByRole("button", { name: "Add entry" }).click();
  await form.getByLabel("Amount").fill("12");
  await expect(radio("Food")).toBeChecked();
  await form.getByLabel("Note").fill("Night  MARKET");
  await expect(radio("Groceries")).toBeChecked();
  await expect(form.getByText("Category picked by the rule “market”")).toBeVisible();
  await radio("Travel").click();
  await form.getByLabel("Note").fill("Night market, Hanoi");
  await expect(radio("Travel")).toBeChecked();
  await expect(form.getByText(/^Category picked by/)).toBeHidden();
  // The next one starts from what was used last, and follows its own note.
  await form.getByRole("button", { name: "Add another" }).click();
  await expect(page.getByText("Entry added")).toBeVisible();
  await expect(radio("Travel")).toBeChecked();
  await context.setOffline(true);
  await form.getByLabel("Amount").fill("8");
  await form.getByLabel("Note").fill("Market");
  await expect(radio("Groceries")).toBeChecked();
  await form.getByRole("button", { name: "Save" }).click();
  await expect(form).toBeHidden();
  await context.setOffline(false);
  await expect(page.getByText("1 waiting entry sent")).toBeVisible();
  const { path, category } = await mine(page);
  const { entries }: { entries: { note: string; categoryId: string }[] } = await (await page.request.get(`${path}/entries`)).json();
  expect(entries.map((e) => [e.note, e.categoryId]).sort()).toEqual([
    ["Market", category.Groceries],
    ["Night market, Hanoi", category.Travel],
  ]);

  // The narrower rule first: from the keyboard, Space picks it up, the arrow moves it, Space drops it.
  await navTo(page, "Categories");
  await page.getByRole("tab", { name: "Rules" }).click();
  const rules = page.getByRole("list", { name: "Rules" }).getByRole("listitem");
  await expect(rules).toHaveText([/^market/, /^night market/]);
  await page.getByRole("button", { name: "Move night market" }).focus();
  await page.keyboard.press("Space");
  const heard = page.getByRole("status").filter({ hasText: /night market/ });
  await expect(heard).toHaveText(/position 2 of 2/);
  await expect(async () => {
    await page.keyboard.press("ArrowUp");
    await expect(heard).toHaveText("night market moved to position 1 of 2.", { timeout: 500 });
  }).toPass();
  const saved = page.waitForResponse((r) => r.url().endsWith("/category-rules/order"));
  await page.keyboard.press("Space");
  expect((await saved).ok()).toBeTruthy();
  await expect(rules).toHaveText([/^night market/, /^market/]);

  await navTo(page, "Import and export");
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Choose a file" }).click();
  const body = "date,note,amount\n2026-11-02,CB 12 NIGHT MARKET,-4\n2026-11-03,Super market,-5\n2026-11-04,Books,-6\n";
  await (await chooser).setFiles({ name: "bank.csv", mimeType: "text/csv", buffer: Buffer.from(body) });
  await page.getByRole("button", { name: "Next" }).click();
  await expect(page.getByRole("combobox", { name: "Category, line 2" })).toHaveText("Leisure");
  await expect(page.getByRole("combobox", { name: "Category, line 3" })).toHaveText("Groceries");
  await expect(page.getByRole("combobox", { name: "Category, line 4" })).toHaveText("Other");
});

// In French: a rule tried on past entries shows which ones it would move. The one in Other is ticked, the one put in
// a category isn't, and stays.
test("category rules: past entries, only those ticked", async ({ page, account: _ }) => {
  const { path, category } = await mine(page);
  for (const [note, c] of [["Ciné Rex", category.Other], ["Ciné-club", category.Travel], ["Pain", category.Other]])
    expect(
      (await page.request.post(`${path}/entries`, { data: { kind: "expense", date: "2026-11-02", amount: 900, currency: "EUR", categoryId: c, note } })).ok(),
    ).toBeTruthy();
  await page.request.patch("/api/me", { data: { language: "fr" } });
  await page.goto("/categories");
  await page.getByRole("tab", { name: "Règles" }).click();
  await page.getByLabel("La note contient").fill("ciné");
  await page.getByRole("combobox", { name: "Catégorie" }).click();
  await page.getByRole("option", { name: "Leisure" }).click();
  await page.getByRole("button", { name: "Ajouter", exact: true }).click();
  await page.getByRole("button", { name: "Essayer sur les opérations passées" }).click();

  const past = page.getByRole("list", { name: "Opérations passées" });
  await expect(past.getByRole("listitem")).toHaveCount(2);
  await expect(past.getByRole("checkbox", { name: "Ciné Rex" })).toBeChecked();
  await expect(past.getByRole("checkbox", { name: "Ciné-club" })).not.toBeChecked();
  await expect(past.getByText(/Other → Leisure$/)).toBeVisible();
  await page.getByRole("button", { name: "Déplacer 1 opération" }).click();
  await expect(page.getByText("1 opération déplacée")).toBeVisible();
  await expect(past.getByRole("listitem")).toHaveCount(1);
  await expect(past.getByRole("checkbox", { name: "Ciné-club" })).not.toBeChecked();

  const { entries }: { entries: { note: string; categoryId: string }[] } = await (await page.request.get(`${path}/entries`)).json();
  expect(entries.map((e) => [e.note, e.categoryId]).sort()).toEqual([
    ["Ciné Rex", category.Leisure],
    ["Ciné-club", category.Travel],
    ["Pain", category.Other],
  ]);
  await page.getByRole("button", { name: "Supprimer la règle ciné" }).click();
  await expect(page.getByRole("list", { name: "Règles" })).toBeHidden();
});

// A shared space has rules of its own: its ledger's form follows them.
test("category rules: a shared space's own", async ({ page, account: _, phone }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Ben", weight: 1 }] },
  });
  const { id }: { id: string } = await res.json();
  await page.goto(`/spaces/${id}/categories`);
  await page.getByRole("tab", { name: "Rules" }).click();
  await rule(page, "rent", "Housing");
  await navTo(page, "Activity");
  await page.getByRole("button", { name: phone ? "Add to Flat" : "Add", exact: true }).click();
  await dialog(page).getByLabel("Note").fill("November rent");
  await expect(dialog(page).getByRole("radio", { name: "Housing" })).toBeChecked();
  await expect(dialog(page).getByText("Category picked by the rule “rent”")).toBeVisible();
});
