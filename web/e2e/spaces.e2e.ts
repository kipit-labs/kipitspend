import { expect, home, join, navTo, openSwitcher, test } from "./fixtures";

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
  await expect(page.getByText("Every month", { exact: true })).toBeVisible();
  await expect(page.getByText(/^Next /)).toBeVisible();
  await page.getByRole("link", { name: /^Rent/ }).click();
  // The entry it made opens as the ledger has it, and leads back.
  await page.getByRole("button", { name: /−€900\.00$/ }).click();
  await expect(dialog.getByRole("switch", { name: "For Ben" })).toBeChecked();
  await dialog.getByRole("link", { name: "Made by a recurring entry" }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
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

// Someone who isn't a member opens a space's pages by their address: they land on their own overview, see none of
// its money, and the API answers 404.
test("spaces: a non-member gets none of it", async ({ page, account: _, stranger, baseURL }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Private", kind: "other", currency: "EUR", budget: 0, weight: 1, members: [] },
  });
  expect(res.ok(), "space").toBeTruthy();
  const { id }: { id: string } = await res.json();
  await join(stranger, baseURL, "Cy");
  for (const at of [`/spaces/${id}`, `/spaces/${id}/overview`, `/spaces/${id}/recurring`]) {
    await stranger.goto(at);
    await expect(home(stranger)).toBeVisible();
    await expect(stranger).toHaveURL(/\/$/);
  }
  await expect(stranger.getByText("Private")).toHaveCount(0);
  expect((await stranger.request.get(`/api/spaces/${id}/ledger`)).status()).toBe(404);
});

// A viewer of a flat can't open its entries, but goes from one to the recurring entry that made it, and reads that.
test("spaces: a viewer reads a recurring entry's page", async ({ page, account: _, stranger, baseURL }) => {
  const name = `Vi ${crypto.randomUUID()}`;
  await join(stranger, baseURL, name);
  const people: { id: string; name: string }[] = await (await page.request.get("/api/people")).json();
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ userId: people.find((p) => p.name === name)!.id, role: "viewer", weight: 1 }] },
  });
  expect(res.ok(), "space").toBeTruthy();
  const { id }: { id: string } = await res.json();
  const categories: { id: string; kind: string }[] = await (await page.request.get(`/api/spaces/${id}/categories`)).json();
  const date = new Date().toISOString().slice(0, 10);
  const made = await page.request.post(`/api/spaces/${id}/recurring`, {
    data: { kind: "expense", date, amount: 90000, currency: "EUR", categoryId: categories.find((c) => c.kind === "expense")!.id, note: "Rent", every: 1, unit: "month" },
  });
  expect(made.ok(), "recurring").toBeTruthy();
  expect((await page.request.post(`/api/spaces/${id}/recurring/run`)).ok(), "run").toBeTruthy();

  await stranger.goto(`/spaces/${id}`);
  await stranger.getByRole("link", { name: "Made by a recurring entry" }).click();
  await expect(stranger.getByRole("heading", { name: "Rent", level: 1 })).toBeVisible();
  await expect(stranger.getByText("Total so far -€900.00")).toBeVisible();
  await expect(stranger.getByRole("button", { name: "Edit", exact: true })).toHaveCount(0);
});
