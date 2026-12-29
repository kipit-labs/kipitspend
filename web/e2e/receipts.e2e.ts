import { readFileSync } from "node:fs";
import type { Locator, Page } from "@playwright/test";

import { expect, join, navTo, test } from "./fixtures";

const dialog = (page: Page) => page.getByRole("dialog").first();
const icon = { name: "receipt.png", mimeType: "image/png", buffer: readFileSync("public/icon-192.png") };

/** The size of the photo img shows, once it came. */
async function sizeOf(img: Locator) {
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBeTruthy();
  return img.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight]);
}

/** A JPEG of w × h, drawn by the browser. */
async function photo(page: Page, w: number, h: number) {
  const data = await page.evaluate(
    ([w, h]) => {
      const c = document.createElement("canvas");
      [c.width, c.height] = [w!, h!];
      c.getContext("2d")!.fillRect(0, 0, w! / 2, h!);
      return c.toDataURL("image/jpeg").split(",")[1]!;
    },
    [w, h],
  );
  return { name: "receipt.jpg", mimeType: "image/jpeg", buffer: Buffer.from(data, "base64") };
}

/** A made-up ticket, photographed askew: 99.54, on 1 September 2026. */
const ticket = { name: "ticket.jpg", mimeType: "image/jpeg", buffer: readFileSync("e2e/receipt.jpg") };

async function pick(page: Page, file: typeof icon, button = "Add a photo") {
  const chooser = page.waitForEvent("filechooser");
  await dialog(page).getByRole("button", { name: button }).click();
  await (await chooser).setFiles(file);
}

/** The entry's row, or its line on phones. */
const row = (page: Page, note: string) =>
  page.getByRole("listitem").or(page.getByRole("row")).filter({ has: page.getByRole("button", { name: new RegExp(`^${note}`) }) }).filter({ visible: true });
const mark = (page: Page, note: string) => row(page, note).getByRole("img", { name: "Has a receipt" });
const save = async (page: Page) => {
  await dialog(page).getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
};

// Ana photographs a receipt with her phone: it is sent smaller, opens from its entry, comes back with it after Undo,
// gives way to another and is taken away.
test("receipts: a photo added, seen, replaced and removed", async ({ page, account: _ }) => {
  await navTo(page, "Activity");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog(page).getByLabel("Amount").fill("12.50");
  await dialog(page).getByLabel("Note").fill("Market");
  await pick(page, { name: "page.svg", mimeType: "image/svg+xml", buffer: Buffer.from("<svg xmlns='http://www.w3.org/2000/svg'/>") });
  await expect(dialog(page).getByText("Pick a JPEG, PNG, WebP or GIF photo.")).toBeVisible();
  await pick(page, await photo(page, 4000, 1000));
  await expect(dialog(page).getByRole("img", { name: "Photo of the receipt" })).toBeVisible();
  await save(page);
  await expect(mark(page, "Market")).toBeVisible();

  await page.getByRole("button", { name: /^Market/ }).click();
  await dialog(page).getByRole("button", { name: "See the receipt" }).click();
  const large = page.getByRole("dialog", { name: "Photo of the receipt" });
  expect(await sizeOf(large.getByRole("img"))).toEqual([2560, 640]);
  await large.getByRole("button", { name: "Close" }).click();
  await expect(large).toBeHidden();
  await dialog(page).getByRole("button", { name: "Delete" }).click();
  await expect(row(page, "Market")).toBeHidden();
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(mark(page, "Market")).toBeVisible();

  await page.getByRole("button", { name: /^Market/ }).click();
  await dialog(page).getByRole("button", { name: "Remove the photo" }).click();
  await pick(page, icon);
  await save(page);
  await page.getByRole("button", { name: /^Market/ }).click();
  expect(await sizeOf(dialog(page).getByRole("img", { name: "Photo of the receipt" }))).toEqual([192, 192]);
  await dialog(page).getByRole("button", { name: "Remove the photo" }).click();
  await save(page);
  await expect(row(page, "Market")).toBeVisible();
  await expect(mark(page, "Market")).toBeHidden();
});

// In a shop with no signal: the photo waits with its entry, even once the app is closed, and goes with it.
test("receipts: a photo taken offline goes with its entry", async ({ page, context, account: _ }) => {
  await navTo(page, "Activity");
  await page.getByRole("button", { name: "Add entry" }).click(); // what the form needs is loaded
  await expect(dialog(page).getByRole("radio", { name: "Food" })).toBeVisible();
  await context.setOffline(true);
  await dialog(page).getByLabel("Amount").fill("8");
  await dialog(page).getByLabel("Note").fill("Bakery");
  await pick(page, icon);
  await save(page);
  const waiting = page.getByRole("region", { name: /not sent yet$/ });
  await waiting.getByRole("button", { name: "Remove Bakery" }).click();
  await expect(waiting).toBeHidden();
  await page.getByRole("button", { name: "Undo" }).click(); // with its photo
  await expect(waiting).toContainText("Bakery");

  await context.setOffline(false);
  await expect(waiting).toBeHidden();
  await expect(mark(page, "Bakery")).toBeVisible();
  await page.getByRole("button", { name: /^Bakery/ }).click();
  expect(await sizeOf(dialog(page).getByRole("img", { name: "Photo of the receipt" }))).toEqual([192, 192]);
});

// Ana adds a receipt to the flat's groceries, in French. Bo, who only reads, opens it from the list.
test("receipts: in a shared space, a viewer sees the photo", async ({ page, account: _, stranger, baseURL, phone }) => {
  const { name } = await join(stranger, baseURL, `Bo ${crypto.randomUUID()}`);
  const people: { id: string; name: string }[] = await (await page.request.get("/api/people")).json();
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ userId: people.find((p) => p.name === name)!.id, role: "viewer", weight: 1 }] },
  });
  expect(res.ok(), "space").toBeTruthy();
  const { id }: { id: string } = await res.json();
  await page.request.patch("/api/me", { data: { language: "fr" } });
  await page.goto(`/spaces/${id}`);
  await page.getByRole("button", { name: phone ? "Ajouter à Flat" : "Ajouter", exact: true }).click();
  await dialog(page).getByLabel("Montant (EUR)").fill("40");
  await dialog(page).getByLabel("Note").fill("Courses");
  await pick(page, icon, "Ajouter une photo");
  await dialog(page).getByRole("button", { name: "Enregistrer" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("img", { name: "Avec un ticket" })).toBeVisible();

  await stranger.goto(`/spaces/${id}`);
  await stranger.getByRole("listitem").getByRole("button", { name: "See the receipt" }).click();
  const large = stranger.getByRole("dialog", { name: "Photo of the receipt" });
  expect(await sizeOf(large.getByRole("img"))).toEqual([192, 192]);
  await large.getByRole("button", { name: "Close" }).click();
  await expect(large).toBeHidden();
});

// Ana lets the app read her ticket: it fills what she left empty, on her device alone, and never changes what she typed
// unless she says so.
test("receipts: the total and date are read from the photo", async ({ page, account: _ }) => {
  await navTo(page, "Activity");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog(page).getByLabel("Note").fill("Fuel");
  await pick(page, ticket);
  const sent: string[] = [];
  page.on("request", (r) => r.method() !== "GET" && sent.push(r.url()));
  await dialog(page).getByRole("button", { name: "Read it" }).click();
  const said = dialog(page).getByRole("group", { name: "Receipt" }).getByRole("status");
  await expect(said).toContainText("Filled in from the receipt", { timeout: 30_000 });
  expect(sent, "the photo stays on the device").toEqual([]);
  await expect(dialog(page).getByLabel("Amount")).toHaveValue("99.54");
  await expect(said).toContainText("€99.54 · Sep 1, 2026");

  await dialog(page).getByLabel("Amount").fill("90");
  await expect(said).toContainText("On the receipt, not in the form");
  await dialog(page).getByRole("button", { name: "Use", exact: true }).click();
  await expect(dialog(page).getByLabel("Amount")).toHaveValue("99.54");
  await save(page);
  // In its own month, not the one shown.
  const [space] = await (await page.request.get("/api/spaces")).json();
  const { entries } = await (await page.request.get(`/api/spaces/${space.id}/entries?month=2026-09`)).json();
  expect(entries).toMatchObject([{ note: "Fuel", amount: 9954, date: "2026-09-01", receipt: { type: "image/jpeg" } }]);

  // One with nothing on it to read says so.
  await page.getByRole("button", { name: "Add entry" }).click();
  await pick(page, icon);
  await dialog(page).getByRole("button", { name: "Read it" }).click();
  await expect(said).toContainText("No total or date found", { timeout: 30_000 });
});

// Read once, the reader works with no signal; what was typed first stays.
test("receipts: read offline, over an amount typed", async ({ page, context, account: _ }) => {
  await page.request.patch("/api/me", { data: { language: "fr" } });
  await page.goto("/activity");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload(); // its files now go through the service worker, which keeps them
  await page.getByRole("button", { name: "Ajouter une opération" }).click();
  await pick(page, ticket, "Ajouter une photo");
  const read = dialog(page).getByRole("button", { name: "Lire" });
  const said = dialog(page).getByRole("group", { name: "Ticket" }).getByRole("status");
  await read.click();
  await expect(said).toContainText("Remplis depuis le ticket", { timeout: 30_000 });
  await dialog(page).getByRole("button", { name: "Retirer la photo" }).click();
  await context.setOffline(true);
  await dialog(page).getByLabel("Montant").fill("12");
  await pick(page, ticket, "Ajouter une photo");
  await read.click();
  await expect(said).toContainText("Sur le ticket, pas dans le formulaire", { timeout: 30_000 });
  await expect(dialog(page).getByLabel("Montant")).toHaveValue("12");
});

// Ana reads a ticket added some time ago: its text is kept beside its photo, and finds its entry.
test("receipts: the text read is kept, seen and searched", async ({ page, account: _ }) => {
  await navTo(page, "Activity");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog(page).getByLabel("Amount").fill("99.54");
  await dialog(page).getByLabel("Note").fill("Fuel");
  await pick(page, ticket);
  await save(page);
  const search = page.getByRole("searchbox", { name: "Search notes and receipts" });
  await search.fill("chocolat");
  await expect(row(page, "Fuel")).toBeHidden();
  await search.fill("");

  await page.getByRole("button", { name: /^Fuel/ }).click();
  await expect(dialog(page).getByText("Read its text, to find it by")).toBeVisible();
  await dialog(page).getByRole("button", { name: "Read it" }).click();
  await expect(dialog(page).getByRole("group", { name: "Receipt" }).getByRole("status")).toContainText("On the receipt, not in the form", { timeout: 30_000 }); // its date
  await save(page);
  await search.fill("chocolat");
  await expect(row(page, "Fuel")).toBeVisible();

  await page.getByRole("button", { name: /^Fuel/ }).click();
  await dialog(page).getByRole("button", { name: "See the receipt" }).click();
  await expect(page.getByRole("region", { name: "Text of the receipt" })).toContainText(/chocolat/i);
  await page.getByRole("dialog", { name: "Photo of the receipt" }).getByRole("button", { name: "Close" }).click();
  await expect(dialog(page).getByRole("button", { name: "Read it" })).toBeHidden(); // done already
});
