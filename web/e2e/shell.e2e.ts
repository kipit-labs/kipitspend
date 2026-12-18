import { expect, home, mainNav, navTo, test } from "./fixtures";

// From 768px a sidebar (icons only until 1024px); on phones a tab bar with Overview, Activity, Budgets and Groups, the other
// pages under More. Each page names the tab and takes the focus to its heading.
test("the shell leads to every page in both layouts", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveTitle("Overview · kipitspend");
  const tabs = mainNav(page).getByRole("link");
  if (phone) {
    await expect(tabs).toHaveText(["Overview", "Activity", "Budgets", "Groups"]);
    await expect(mainNav(page).getByRole("button", { name: "More" })).toBeVisible();
  } else {
    await expect(tabs).toHaveText(["Overview", "Activity", "Budgets", "Groups", "Recurring", "Categories", "Import and export", "Settings"]);
  }

  for (const name of ["Activity", "Budgets", "Groups", "Recurring", "Categories", "Import and export"]) {
    await navTo(page, name);
    await expect(page.getByRole("heading", { name, level: 1 })).toBeFocused();
    await expect(page).toHaveTitle(`${name} · kipitspend`);
    if (!phone) await expect(mainNav(page).getByRole("link", { name, exact: true })).toHaveAttribute("aria-current", "page");
  }
  await navTo(page, "Settings");
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await navTo(page, "Overview");
  await expect(home(page)).toBeFocused();
});

// Nothing pushes a page wider than the screen: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  for (const path of ["/", "/activity", "/budgets", "/groups", "/recurring", "/categories", "/import", "/settings"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `${path} is ${scroll}px wide on a ${inner}px screen`).toBeLessThanOrEqual(inner);
  }
});

// The UI speaks the account's language: French, picked on the account page, follows it.
test("the app speaks French", async ({ page, account: _ }) => {
  await page.goto("/settings");
  await page.getByRole("group", { name: "Language" }).getByRole("radio", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Compte", level: 1 })).toBeVisible();
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Aperçu", level: 1 })).toBeVisible();
});
