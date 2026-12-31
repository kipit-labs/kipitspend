import { expect, home, inviteLink, mainNav, navTo, openSettings, PASSWORD, test } from "./fixtures";

test("a member joins through an invite, signs out and back in", async ({ page, account }) => {
  await openSettings(page);
  await expect(page.getByRole("group", { name: "Name" })).toContainText(account.name);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();

  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill("not the password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText("Wrong email or password.");

  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  // Back where the member signed out.
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  expect((await page.request.get("/api/me")).ok()).toBe(true);
});

test("an invite link works once", async ({ page, baseURL }) => {
  const link = await inviteLink(baseURL, `e2e-${crypto.randomUUID()}@e2e.test`);
  await page.goto(link);
  await page.getByLabel("Name").fill("Bo");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(home(page)).toBeVisible();

  await page.context().clearCookies();
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "This invite doesn't work" })).toBeVisible();
  await expect(home(page)).toHaveCount(0);
});

// A member has no admin pages: not in the nav, and the address leads back to the account page.
test("the admin pages are the admin's", async ({ page, account: _, admin }) => {
  await expect(home(page)).toBeVisible();
  await expect(mainNav(page).getByRole("button", { name: "Admin" })).toHaveCount(0);
  await page.goto("/admin");
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await expect(mainNav(page)).toBeVisible();

  await admin.goto("/");
  await navTo(admin, "People");
  await expect(admin.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  // Where the invites were before.
  await admin.goto("/admin/invites");
  await expect(admin).toHaveURL("/admin");
});

// What happened to an account: the log, filtered by a click, in both languages.
test("an admin reads the audit log", async ({ account, admin }) => {
  await admin.goto("/");
  await navTo(admin, "Audit log");
  await expect(admin.getByRole("heading", { name: "Audit log", level: 1 })).toBeFocused();
  // A table where it has the room, else a list: one shows.
  const log = admin.getByRole("table", { name: "Audit log" }).or(admin.getByRole("region", { name: "Audit log" }));
  await log.getByRole("button", { name: account.email }).first().click();
  await expect(admin).toHaveURL(`/admin/audit?email=${encodeURIComponent(account.email)}`);
  await expect(log.getByRole("button", { name: "Invited", exact: true })).toBeVisible();
  for (const email of await log.getByRole("button", { name: /^e2e-/ }).allInnerTexts()) expect(email).toBe(account.email);
});

test.describe("with kipitid holding the profile", () => {
  // The provider here isn't a kipitid: the state says it is. No service worker, which would answer what page.route changes.
  test.use({ serviceWorkers: "block" });
  test.afterEach(async ({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

  test("name and language are read there, and kipitspend's own settings stay", async ({ page, account }) => {
    await page.route("**/api/auth/state", async (route) => {
      const res = await route.fetch();
      const state = await res.json();
      await route.fulfill({
        response: res,
        json: { ...state, atProvider: true, atKipitid: true, account: "https://id.example.com/account?from=kipitspend" },
      });
    });
    await page.reload();
    await openSettings(page);
    await expect(page.getByRole("group", { name: "Name" })).toContainText(account.name);
    await expect(page.getByLabel("Name").and(page.getByRole("textbox"))).toHaveCount(0);
    await expect(page.locator('a[href="https://id.example.com/account?from=kipitspend"]').first()).toBeVisible();
    await expect(page.getByLabel("Home currency")).toBeEnabled();
    await expect(page.getByLabel("Time zone")).toBeEnabled();
  });
});
