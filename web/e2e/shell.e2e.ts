import { readFileSync } from "node:fs";

import { expect, home, mainNav, navTo, openSettings, test } from "./fixtures";

// From 768px a sidebar (icons only until 1024px); on phones a tab bar with Overview, Activity and Budgets, the other
// pages and the space switcher under More. Each page names the tab and takes the focus to its heading.
test("the shell leads to every page in both layouts", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveTitle("Overview");
  const tabs = mainNav(page).getByRole("link");
  if (phone) {
    await expect(tabs).toHaveText(["Overview", "Activity", "Budgets"]);
    await expect(mainNav(page).getByRole("button", { name: "More" })).toBeVisible();
  } else {
    await expect(tabs).toHaveText(["Overview", "Activity", "Budgets", "Recurring", "Categories", "Import and export"]);
  }

  for (const name of ["Activity", "Budgets", "Recurring", "Categories", "Import and export"]) {
    await navTo(page, name);
    await expect(page.getByRole("heading", { name, level: 1 })).toBeFocused();
    await expect(page).toHaveTitle(`${name}`);
    if (!phone) await expect(mainNav(page).getByRole("link", { name, exact: true })).toHaveAttribute("aria-current", "page");
  }
  await openSettings(page);
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Account");
  await navTo(page, "Overview");
  await expect(home(page)).toBeFocused();
});

// The sidebar, on phones the More sheet, says which release runs and who is signed in, whose menu opens the account and
// signs out.
test("the sidebar shows the version and the user's menu", async ({ page, account, phone }) => {
  const more = async () => {
    if (phone) await mainNav(page).getByRole("button", { name: "More" }).click();
  };
  const user = page.getByRole("button", { name: /, account menu$/ });
  await expect(home(page)).toBeVisible();
  await more();
  await expect(page.getByText(`v${readFileSync("../VERSION", "utf8").trim()}`, { exact: true })).toBeVisible();
  await expect(user).toContainText(account.email);
  await user.click();
  await page.getByRole("menuitem", { name: "Account" }).click();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await expect(page.getByRole("dialog")).toBeHidden();
  await more();
  await user.click();
  await page.getByRole("menuitem", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
});

// Nothing pushes a page wider than the screen: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  const res = await page.request.post("/api/spaces", { data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [] } });
  expect(res.ok(), "space").toBeTruthy();
  const flat = `/spaces/${(await res.json()).id}`;
  for (const path of ["/", "/activity", "/budgets", flat, `${flat}/members`, `${flat}/settings`, "/recurring", "/categories", "/import", "/settings"]) {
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
  await expect(page).toHaveTitle("Aperçu");
  await page.getByRole("navigation", { name: "Principal", exact: true }).getByRole("link", { name: "Activité", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Activité", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Activité");
});

// The theme kipitid's admin has kipitspend take reaches every page, in both themes; the tests' provider isn't a kipitid
// with one, so the state says it here.
test.describe("with kipitid's theme", () => {
  // No service worker: it would answer the request page.route changes.
  test.use({ serviceWorkers: "block" });

  test("the app wears it, signed out too", async ({ page }) => {
    const button = page.getByRole("button", { name: "Sign in", exact: true });
    await page.emulateMedia({ colorScheme: "light" });
    await page.goto("/login");
    await expect(button).toHaveCSS("background-color", "rgb(63, 98, 18)"); // kipitspend's own lime
    await page.route("**/api/auth/state", async (route) => {
      const res = await route.fetch();
      await route.fulfill({ response: res, json: { ...(await res.json()), theme: { accent: "#4c6a92", accentDark: "#88c0d0", radius: "none" } } });
    });
    await page.reload();
    await expect(button).toHaveCSS("background-color", "rgb(76, 106, 146)");
    await expect(button).toHaveCSS("border-radius", "0px");
    await page.emulateMedia({ colorScheme: "dark" });
    await expect(button).toHaveCSS("background-color", "rgb(136, 192, 208)");
    await expect(button).toHaveCSS("color", "rgb(22, 22, 26)");
    await page.unrouteAll({ behavior: "ignoreErrors" });
  });
});
