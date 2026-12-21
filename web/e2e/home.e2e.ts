import type { Page } from "@playwright/test";

import { expect, home, openSettings, PASSWORD, test } from "./fixtures";

const headline = (page: Page) => page.getByRole("heading", { name: "Where the money went, and who owes whom.", level: 1 });

/** The page the service worker keeps for opening offline: the app, never the home page. */
const kept = (page: Page) =>
  page.evaluate(async () => (await (await caches.match("/", { cacheName: "shell" }))?.text())?.includes('<div id="root">') ?? null);

// Signed out, / is the home page: its links lead to the sign-in, which leads to the app at the same address.
test("the home page leads to the sign-in, then / is the app", async ({ page, account, stranger }) => {
  const refused: string[] = [];
  stranger.on("console", (m) => m.type() === "error" && refused.push(m.text())); // what the CSP blocks, say
  await stranger.goto("/");
  await expect(headline(stranger)).toBeVisible();
  // Registration is off here: nothing leads to a form that would refuse.
  await expect(stranger.getByRole("link", { name: "Create an account" })).toHaveCount(0);
  const [scroll, inner] = await stranger.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
  expect(scroll).toBeLessThanOrEqual(inner);
  expect(refused).toEqual([]);

  await stranger.getByRole("navigation", { name: "Language and account" }).getByRole("link", { name: "Sign in" }).click();
  await expect(stranger).toHaveURL(/\/login$/);
  await stranger.reload(); // the sign-in keeps its address
  await stranger.getByLabel("Email").fill(account.email);
  await stranger.getByLabel("Password").fill(PASSWORD);
  await stranger.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(home(stranger)).toBeVisible();
  await expect(stranger).toHaveURL(/:\d+\/$/);
  await stranger.reload();
  await expect(home(stranger)).toBeVisible();
  await stranger.goto("/login"); // signed in, not a page
  await expect(home(stranger)).toBeVisible();

  // The session gone, / is the home page again.
  await page.context().clearCookies();
  await page.goto("/");
  await expect(headline(page)).toBeVisible();
});

test("the language picked on the home page is the app's too", async ({ stranger }) => {
  await stranger.goto("/");
  await stranger.getByRole("link", { name: "Français" }).click();
  await expect(stranger.getByRole("heading", { name: "Où passe l'argent, et qui doit combien à qui.", level: 1 })).toBeVisible();
  await expect(stranger).toHaveURL(/:\d+\/$/);
  await stranger.getByRole("banner").getByRole("link", { name: "Se connecter" }).click();
  await expect(stranger.getByRole("button", { name: "Se connecter", exact: true })).toBeVisible();
});

// Read signed out, the home page doesn't take the app's place among what opens offline.
test("the home page never becomes the offline app", async ({ page, context, account: _ }) => {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await openSettings(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.goto("/");
  await expect(headline(page)).toBeVisible();
  await page.reload(); // through the service worker for sure
  await expect(headline(page)).toBeVisible();
  // The workers of releases before the home page keep a page once everything it names under /assets is fetched: here
  // that must fail, or it would replace the app until the new worker takes over.
  const oldWorkerKeeps = await page.evaluate(async () => {
    const html = await (await fetch("/")).text();
    const assets = [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]);
    return (await caches.open("probe")).addAll(assets).then(
      () => true,
      () => false,
    );
  });
  expect(oldWorkerKeeps).toBe(false);
  expect(await kept(page)).toBe(true);

  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole("status").getByText("You're offline. kipitspend opens when the connection is back.")).toBeVisible();
});

// Installed by someone signed out, from the sign-in page, the worker keeps the app all the same.
test("the worker installed signed out keeps the app", async ({ stranger }) => {
  await stranger.goto("/login");
  await stranger.evaluate(() => navigator.serviceWorker.ready);
  await expect.poll(() => kept(stranger)).toBe(true);
});
