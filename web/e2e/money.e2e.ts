import { expect, home, navTo, test } from "./fixtures";

// A new person adds an expense, one in another currency and an income, finds them in Activity, edits one, deletes it
// and undoes the delete. The overview adds them up.
test("entries: add, find, edit, delete and undo", async ({ page, account: _ }) => {
  await expect(page.getByText("No entries yet")).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Home currency" })).toHaveText("€EUREuro");

  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog.getByLabel("Amount").fill("12,50");
  await dialog.getByRole("radio", { name: "Groceries" }).click();
  await dialog.getByLabel("Note").fill("Market");
  // Shift+Enter saves and keeps the form for another, on the same category.
  await dialog.getByLabel("Note").press("Shift+Enter");
  await expect(page.getByText("Entry added")).toBeVisible();
  await expect(dialog.getByLabel("Amount")).toHaveValue("");
  await expect(dialog.getByRole("radio", { name: "Groceries" })).toBeChecked();
  await dialog.getByLabel("Amount").fill("10");
  await dialog.getByRole("combobox", { name: "Currency" }).click();
  await page.getByRole("option", { name: "USD" }).click();
  // The closed select hands focus back to its trigger a tick after the page stops being aria-hidden: typing before
  // that would land on the trigger.
  await expect(dialog.getByRole("combobox", { name: "Currency" })).toBeFocused();
  await dialog.getByLabel("1 USD in EUR").fill("0.9");
  await expect(dialog.getByText("That is €9.00")).toBeVisible();
  await dialog.getByLabel("Note").fill("Diner");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();

  await page.getByRole("button", { name: "Add entry" }).click();
  await dialog.getByRole("radio", { name: "Income" }).click();
  await dialog.getByLabel("Amount").fill("2000");
  await dialog.getByRole("radio", { name: "Salary" }).click();
  await dialog.getByLabel("Amount").press("Enter");
  await expect(dialog).toBeHidden();

  // The overview: €21.50 spent, all on groceries.
  await expect(page.getByText("€2,000.00").first()).toBeVisible();
  await expect(page.getByText("€21.50").first()).toBeVisible();
  await expect(page.getByRole("button", { name: /Market/ })).toBeVisible();

  await navTo(page, "Activity");
  await expect(page.getByRole("button", { name: /^Diner/ })).toBeVisible();
  await page.getByRole("searchbox", { name: "Search notes" }).fill("mark");
  await expect(page.getByRole("button", { name: /^Diner/ })).toBeHidden();
  await page.getByRole("button", { name: /^Market/ }).click();
  await expect(dialog.getByRole("heading", { name: "Edit entry" })).toBeVisible();
  await dialog.getByLabel("Amount").fill("13");
  await dialog.getByRole("button", { name: "Save" }).click();
  // The table from md, the days on phones: one of them shows.
  await expect(page.getByText("−€13.00").filter({ visible: true })).toBeVisible();

  await page.getByRole("button", { name: /^Market/ }).click();
  await dialog.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("No entries", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(page.getByRole("button", { name: /^Market/ })).toBeVisible();

  await page.getByRole("searchbox", { name: "Search notes" }).fill("");
  await page.getByRole("radiogroup", { name: "Show" }).getByRole("radio", { name: "In" }).click();
  await expect(page.getByRole("button", { name: /^Salary/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Market/ })).toBeHidden();

  // With an entry, the home currency is set for good: the overview no longer offers it.
  await navTo(page, "Overview");
  await expect(home(page)).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Home currency" })).toBeHidden();
});

// A person adds a category, moves it, archives it: Add no longer offers it, the Categories page folds it away.
test("categories: add, reorder, archive", async ({ page, account: _ }) => {
  await navTo(page, "Categories");
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "New category" }).click();
  await dialog.getByLabel("Name").fill("Pets");
  await dialog.getByRole("radio", { name: "Pets" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();

  const list = page.getByRole("tabpanel").getByRole("list").first();
  await expect(list.getByRole("listitem").last()).toHaveText("Pets");
  // From the keyboard: Space picks it up, the arrow moves it, Space drops it.
  const handle = page.getByRole("button", { name: "Move Pets" });
  await handle.focus();
  // What a screen reader hears says when each step has landed.
  const heard = page.getByRole("status").filter({ hasText: /Pets/ });
  await page.keyboard.press("Space");
  await expect(heard).toHaveText(/position 11 of 11/);
  // dnd-kit listens for the arrows a moment after the pick-up: a press before that is lost, so press again.
  await expect(async () => {
    await page.keyboard.press("ArrowUp");
    await expect(heard).toHaveText("Pets moved to position 10 of 11.", { timeout: 500 });
  }).toPass();
  const keyed = page.waitForResponse((r) => r.url().endsWith("/categories/order") && r.ok());
  await page.keyboard.press("Space");
  await expect(heard).toHaveText("Pets dropped at position 10 of 11.");
  await keyed;
  await expect(list.getByRole("listitem").nth(-2)).toHaveText("Pets");
  // Dragged by its handle two rows up (rows near each other: on a phone the top one can be scrolled away), its middle
  // on that row's middle so no other row is as near, it stays there once saved.
  const top = (await list.getByRole("listitem").nth(7).boundingBox())!;
  const from = (await handle.boundingBox())!;
  const [x, y0, y1] = [from.x + from.width / 2, from.y + from.height / 2, top.y + top.height / 2];
  await page.mouse.move(x, y0);
  await page.mouse.down();
  for (const step of [0.25, 0.5, 0.75, 1]) await page.mouse.move(x, y0 + (y1 - y0) * step);
  await expect(heard).toHaveText("Pets moved to position 8 of 11."); // let go sooner, it drops where it last was
  const saved = page.waitForResponse((r) => r.url().endsWith("/categories/order") && r.ok());
  await page.mouse.up();
  await expect(list.getByRole("listitem").nth(7)).toHaveText("Pets");
  await saved;
  await page.reload();
  await expect(list.getByRole("listitem").nth(7)).toHaveText("Pets");

  await page.getByRole("button", { name: "Edit Pets" }).click();
  await dialog.getByRole("button", { name: "Archive" }).click();
  await expect(page.getByText("1 archived")).toBeVisible();
  await expect(list.getByRole("listitem").filter({ hasText: "Pets" })).toHaveCount(0);
  await page.getByRole("button", { name: "Edit Other" }).click();
  await expect(dialog.getByRole("button", { name: "Archive" })).toBeHidden();
  await page.keyboard.press("Escape");

  await navTo(page, "Overview");
  await page.getByRole("button", { name: "Add entry" }).click();
  await expect(dialog.getByRole("radio", { name: "Food" })).toBeVisible();
  await expect(dialog.getByRole("radio", { name: "Pets" })).toBeHidden();
});
