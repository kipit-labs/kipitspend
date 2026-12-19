import { expect, navTo, test } from "./fixtures";

// A person limits all spending and one category, sees what is left and what is over, here and on the overview, then
// removes a limit.
test("budgets: set, measure, remove", async ({ page, account: _ }) => {
  const [personal]: { id: string }[] = await (await page.request.get("/api/spaces")).json();
  const mine = `/api/spaces/${personal.id}`;
  const cats: { id: string; name: string }[] = await (await page.request.get(`${mine}/categories`)).json();
  const food = cats.find((c) => c.name === "Food")!.id;
  const today = new Date();
  const date = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, "0")}-01`;
  const res = await page.request.post(`${mine}/entries`, { data: { kind: "expense", date, amount: 12000, currency: "EUR", categoryId: food } });
  expect(res.ok(), "entry").toBeTruthy();

  await navTo(page, "Budgets");
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Set a limit", exact: true }).click();
  await dialog.getByLabel("Limit a month (EUR)").fill("1000");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  const overall = page.getByRole("region", { name: "All spending" });
  await expect(overall.getByRole("meter")).toHaveAttribute("aria-valuetext", "€120.00 of €1,000.00");
  await expect(overall.getByText("€880.00 left")).toBeVisible();

  await page.getByRole("button", { name: "Set a limit Food" }).click();
  await dialog.getByLabel("Limit a month (EUR)").fill("100");
  await dialog.getByLabel("Limit a month (EUR)").press("Enter");
  await expect(page.getByText("€20.00 over")).toBeVisible();

  await navTo(page, "Overview");
  await expect(page.getByText("Budget left")).toBeVisible();
  await expect(page.getByText("€880.00", { exact: true })).toBeVisible();

  await navTo(page, "Budgets");
  await page.getByRole("button", { name: "Edit Food" }).click();
  await dialog.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByRole("button", { name: "Set a limit Food" })).toBeVisible();
  await expect(page.getByText("€20.00 over")).toBeHidden();
});
