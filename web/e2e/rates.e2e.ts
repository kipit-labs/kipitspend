import type { Page } from "@playwright/test";

import { expect, navTo, test } from "./fixtures";

const dialog = (page: Page) => page.getByRole("dialog");

/** Opens Add entry with an amount in złoty. */
async function zloty(page: Page, amount: string, note: string, add = "Add entry") {
  await page.getByRole("button", { name: add }).click();
  await dialog(page).getByLabel("Amount").fill(amount);
  await dialog(page).getByLabel("Note").fill(note);
  await dialog(page).getByRole("combobox", { name: "Currency" }).click();
  await page.getByRole("option", { name: "PLN" }).click();
}

const row = (page: Page, name: RegExp) =>
  page.getByRole("listitem").or(page.getByRole("row")).filter({ has: page.getByRole("button", { name }) }).filter({ visible: true });

// In Poland: the day's rate is there, she takes it for lunch and types her bank's for the hotel. Changed later, the
// hotel keeps the rate it was saved with.
test("rates: the day's rate is filled in, a typed one wins and stays", async ({ page, account: _ }) => {
  const rate = dialog(page).getByLabel("1 PLN in EUR");
  await zloty(page, "40", "Lunch");
  await expect(rate).toHaveValue("0.25");
  await expect(dialog(page).getByText(/^That is €10\.00, at the rate of /)).toBeVisible();
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(dialog(page)).toBeHidden();
  await zloty(page, "400", "Hotel");
  await rate.fill("0.26");
  await expect(dialog(page).getByText("That is €104.00", { exact: true })).toBeVisible();
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(dialog(page)).toBeHidden();

  await navTo(page, "Activity");
  await expect(row(page, /^Lunch/)).toContainText("€10.00");
  await page.getByRole("button", { name: /^Hotel/ }).click();
  await expect(rate).toHaveValue("0.26");
  await dialog(page).getByLabel("Amount").fill("500");
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(row(page, /^Hotel/)).toContainText("€130.00");
});

// No signal: the entry waits without its rate and takes its date's once sent.
test("rates: an entry added offline takes its date's rate when it is sent", async ({ page, context, account: _ }) => {
  await navTo(page, "Activity");
  await page.getByRole("button", { name: "Add entry" }).click(); // what the form needs is loaded
  await expect(dialog(page).getByRole("radio", { name: "Food" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toBeHidden();
  await context.setOffline(true);
  await zloty(page, "40", "Tram");
  await expect(dialog(page).getByText("Leave it empty if you don't know it", { exact: false })).toBeVisible();
  await dialog(page).getByRole("button", { name: "Save" }).click();
  const waiting = page.getByRole("region", { name: /not sent yet$/ });
  await expect(waiting).toContainText("The date's rate will apply, or else the last one you used.");
  await context.setOffline(false);
  await expect(waiting).toBeHidden();
  await expect(row(page, /^Tram/)).toContainText("€10.00");
});

// A subscription in złoty: each entry takes its date's rate, until she types one for all.
test("rates: a recurring entry takes each date's rate, or the one typed", async ({ page, account: _ }) => {
  await navTo(page, "Recurring");
  await zloty(page, "60", "Club", "New recurring entry");
  await expect(dialog(page).getByText("Now €15.00. Each entry takes its date's rate, unless you type one for all.")).toBeVisible();
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(page.getByText("A month, about -€15.00")).toBeVisible();
  await page.getByRole("link", { name: /^Club/ }).click();
  await expect(page.getByText("Total so far -€15.00")).toBeVisible();

  await page.getByRole("button", { name: "Edit", exact: true }).click();
  const rate = dialog(page).getByLabel("1 PLN in EUR");
  await expect(rate).toHaveValue("0.25"); // the date's, there before she types over it
  await rate.fill("0.3");
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(dialog(page)).toBeHidden();
  await navTo(page, "Recurring");
  await expect(page.getByText("A month, about -€18.00")).toBeVisible();
  await page.getByRole("link", { name: /^Club/ }).click();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(rate).toHaveValue("0.3");
  await rate.fill("");
  await expect(dialog(page).getByText("Each entry takes its date's rate, unless you type one for all.", { exact: true })).toBeVisible();
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(dialog(page)).toBeHidden();
  await navTo(page, "Recurring");
  await expect(page.getByText("A month, about -€15.00")).toBeVisible();
});

// A file with a currency column, in French: the rate of each line's date, the file's own, and one nobody knows, typed.
test("rates: an import's lines in another currency", async ({ page, account: _ }) => {
  await page.request.patch("/api/me", { data: { language: "fr" } });
  await page.goto("/import");
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Choisir un fichier" }).click();
  const body = "date,note,amount,currency,rate\n2025-12-08,Train,-40,PLN,\n2026-11-02,Musée,-40,PLN,\n2026-11-03,Thé,-10,USD,0.9\n2026-11-04,Bus,-20,USD,\n";
  await (await chooser).setFiles({ name: "trip.csv", mimeType: "text/csv", buffer: Buffer.from(body) });
  await expect(page.getByRole("combobox", { name: "currency" })).toHaveText("Devise");
  await page.getByRole("button", { name: "Suivant" }).click();
  await expect(page.getByLabel("1 PLN en EUR, ligne 2")).toHaveValue("0.2");
  await expect(page.getByLabel("1 PLN en EUR, ligne 3")).toHaveValue("0.25");
  await expect(page.getByLabel("1 USD en EUR, ligne 4")).toHaveValue("0.9");
  await expect(page.getByLabel("1 USD en EUR, ligne 5")).toHaveValue("");
  await page.getByRole("button", { name: "Importer 4 opérations" }).click();
  await expect(page.getByRole("alert")).toContainText("Ligne 5");
  await page.getByLabel("1 USD en EUR, ligne 5").fill("0,8");
  await expect(page.getByText("Soit 16,00 €")).toBeVisible();
  await page.getByRole("button", { name: "Importer 4 opérations" }).click();
  await expect(page.getByText("4 opérations importées")).toBeVisible();

  const [mine]: { id: string }[] = await (await page.request.get("/api/spaces")).json();
  const { entries }: { entries: { note: string; homeAmount: number }[] } = await (await page.request.get(`/api/spaces/${mine.id}/entries`)).json();
  expect(entries.map((e) => `${e.note} ${e.homeAmount}`)).toEqual(["Bus 1600", "Thé 900", "Musée 1000", "Train 800"]);
});
