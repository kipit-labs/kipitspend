import type { Page } from "@playwright/test";

import { expect, home, openSwitcher, test } from "./fixtures";

// Connected to kipitid, only friends can be added to a space. The provider here (e2e/oidc.mjs) keeps no friends: the
// API's answers stand in for a kipitid's; cmd/kipitspend's journeys test the server's side.
type People = { id: string; name: string }[] | "loading";

test.use({ serviceWorkers: "block" }); // it would answer the requests page.route changes
test.afterEach(async ({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

/** Answers as a kipitspend connected to kipitid, with the friends people gives. */
async function connected(page: Page, people: () => People) {
  await page.route("**/api/auth/state", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), account: "https://id.example.com/account" } });
  });
  await page.route("**/api/people", async (route) => {
    const list = people();
    await route.fulfill(list === "loading" ? { status: 503, json: { code: "friends_loading", error: "" } } : { json: list });
  });
  await page.reload();
  await expect(home(page)).toBeVisible();
}

async function newSpace(page: Page) {
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: "New space" }).click();
  return page.getByRole("dialog");
}

test("friends: with none, the form says where friends are made and still takes a guest", async ({ page, account: _ }) => {
  await connected(page, () => []);
  const dialog = await newSpace(page);
  await expect(dialog.getByRole("status")).toHaveText(
    "No friend to add. Friends are made in the other kipit apps, such as kipitchat, kipitfit or kipitrek. You can add a guest without being friends.",
  );
  await dialog.getByLabel("Name", { exact: true }).fill("Lisbon");
  await dialog.getByLabel("A guest's name").fill("Ben");
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await dialog.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("heading", { name: "Lisbon", level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "Space settings" }).click();
  await expect(page.getByRole("dialog").getByRole("status")).toContainText("No friend to add.");
});

test("friends: loading until kipitid's are here, then picked by name", async ({ page, account: _ }) => {
  let people: People = "loading";
  await connected(page, () => people);
  const dialog = await newSpace(page);
  await expect(dialog.getByRole("status")).toHaveText("Your friends are still loading. You can add guests meanwhile.");
  people = [{ id: "bo", name: "Bo" }];
  await dialog.getByLabel("Add a friend").click();
  await page.getByRole("option", { name: "Bo" }).click();
  await expect(dialog.getByLabel("Part of Bo")).toHaveValue("1");
  await expect(dialog.getByRole("status")).toContainText("No friend to add.");
  await dialog.getByRole("button", { name: "Remove Bo" }).click();
  await expect(dialog.getByLabel("Add a friend")).toBeVisible();
});

test("friends: a member's picture shows beside their name, the generated avatar when it doesn't load", async ({ page, account: _ }) => {
  const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPj/HwADBwIAMCbHYQAAAABJRU5ErkJggg==", "base64");
  await page.route("**/api/social/people/bo/picture?v=p1", (route) => route.fulfill({ contentType: "image/png", body: png }));
  await page.route("**/api/social/people/cy/picture?v=p1", (route) => route.fulfill({ status: 404, json: { code: "not_found", error: "" } }));
  await connected(page, () => ["Bo", "Cy", "Di"].map((name) => ({ id: name.toLowerCase(), name, picture: name === "Di" ? undefined : "p1" })));
  const dialog = await newSpace(page);
  await dialog.getByLabel("Add a friend").click();
  await expect(page.getByRole("option", { name: "Bo", exact: true }).locator("img")).toBeVisible();
  for (const name of ["Cy", "Di"]) {
    const option = page.getByRole("option", { name, exact: true });
    await expect(option.locator("svg").first()).toBeVisible();
    await expect(option.locator("img")).toHaveCount(0);
  }
  await page.getByRole("option", { name: "Bo", exact: true }).click();
  await expect(dialog.getByRole("listitem").filter({ hasText: "Bo" }).locator("img")).toBeVisible();
});
