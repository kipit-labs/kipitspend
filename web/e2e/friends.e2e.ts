import type { Page, Route } from "@playwright/test";

import { expect, home, mainNav, navTo, openSwitcher, test } from "./fixtures";

// Connected to kipitid, only friends can be added to a space. The provider here (e2e/oidc.mjs) keeps no friends: the
// API's answers stand in for a kipitid's; cmd/kipitspend's journeys test the server's side.
type People = { id: string; name: string; avatarId?: string }[] | "loading";

test.use({ serviceWorkers: "block" }); // it would answer the requests page.route changes
test.afterEach(async ({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

/** The friendships and blocks the signed-in person has with Bo and Cy, as kipitspend's API keeps them at kipitid. */
type Relation = "none" | "friends" | "incoming" | "outgoing" | "blocked";
const relations = new WeakMap<Page, Record<string, Relation>>();
const names = { "01MAHPKVZ384EG2CVQAXPHH5WB": "Bo", "01MAHPKVZ384EG2CVQAXPHH5WC": "Cy" } as const;
const [BO, CY] = Object.keys(names) as (keyof typeof names)[];

async function social(page: Page, route: Route) {
  const all = relations.get(page) ?? {};
  relations.set(page, all);
  const method = route.request().method();
  const [, what, id] = new URL(route.request().url()).pathname.match(/\/social\/(\w+)\/?(\w*)/)!;
  const person = (id: string) => ({ id, name: names[id as keyof typeof names] });
  const those = (r: Relation) => Object.keys(all).filter((id) => all[id] === r).map(person);
  if (what === "connections") return route.fulfill({ json: { friends: those("friends"), incoming: those("incoming"), outgoing: those("outgoing") } });
  if (what === "blocks" && !id) return route.fulfill({ json: those("blocked") });
  if (!(id in names)) return route.fulfill({ status: 404, json: { code: "not_found", error: "" } });
  if (what === "people") return route.fulfill({ json: { user: person(id), visibility: "private", relation: all[id] ?? "none", canView: false } });
  if (method === "DELETE") all[id] = "none";
  else if (what === "blocks") all[id] = "blocked";
  else all[id] = all[id] === "incoming" ? "friends" : "outgoing";
  return what === "friends" && method === "PUT" ? route.fulfill({ json: { relation: all[id] } }) : route.fulfill({ status: 204 });
}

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
  await page.route(/\/api\/social\/(connections|friends|blocks|people\/\w+$)/, (route) => social(page, route));
  await page.reload();
  await expect(home(page)).toBeVisible();
}

async function newSpace(page: Page) {
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: "New space" }).click();
  return page.getByRole("dialog");
}

test("friends: with none, the form still takes a guest, and leads to the Friends page", async ({ page, account: _ }) => {
  await connected(page, () => []);
  const dialog = await newSpace(page);
  await expect(dialog.getByRole("status")).toHaveText(
    "No friend to add. You can add a guest without being friends. Add friends",
  );
  await dialog.getByLabel("Name", { exact: true }).fill("Lisbon");
  await dialog.getByLabel("A guest's name").fill("Ben");
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await dialog.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("heading", { name: "Lisbon", level: 1 })).toBeVisible();
  await navTo(page, "Members");
  await page.getByRole("button", { name: "Add someone" }).click();
  await page.getByRole("dialog").getByRole("link", { name: "Add friends" }).click();
  await expect(page.getByRole("heading", { name: "Friends", level: 1 })).toBeFocused();
  await expect(page.getByRole("dialog")).toBeHidden();
  await newSpace(page);
  await page.getByRole("dialog").getByRole("link", { name: "Add friends" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
});

// Ana sees a request wait without opening the page, says yes, and can add Bo; she finds Cy by a link, asks, changes her
// mind, blocks and unblocks.
test("friends: requests, by link, remove, block", async ({ page, account: _ }) => {
  relations.set(page, { [BO]: "incoming" });
  await connected(page, () => (relations.get(page)![BO] === "friends" ? [{ id: BO, name: "Bo" }] : []));
  await expect(mainNav(page).getByRole("link", { name: "Friends (1 request)" })).toBeVisible();
  await mainNav(page).getByRole("link", { name: /^Friends/ }).click();
  await expect(page).toHaveTitle("Friends");
  await page.getByRole("list", { name: "Friend requests" }).getByRole("button", { name: "Accept" }).click();
  await expect(page.getByRole("list", { name: "1 friend" }).getByRole("paragraph")).toHaveText("Bo");
  await expect(mainNav(page).getByRole("link", { name: "Friends", exact: true })).toBeVisible();
  let dialog = await newSpace(page);
  await dialog.getByLabel("Add a friend").click();
  await page.getByRole("option", { name: "Bo" }).click();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();

  const find = page.getByLabel("Their link");
  await find.fill("hello");
  await expect(page.getByText("This isn't a friend link.")).toBeVisible();
  await find.fill("01MAHPKVZ384EG2CVQAXPHH5WZ");
  await expect(page.getByText("Nobody has this link.")).toBeVisible();
  await find.fill(`https://spend.example.com/friends/${CY}`);
  await page.getByRole("button", { name: "Add friend", exact: true }).click();
  const sent = page.getByRole("list", { name: "Sent requests" });
  await sent.getByRole("button", { name: "Cancel request" }).click();
  await expect(sent).toBeHidden();
  await page.getByRole("button", { name: "Block", exact: true }).click();
  dialog = page.getByRole("alertdialog", { name: "Block Cy?" });
  await expect(dialog).toContainText("You can't add each other to a shared space anymore");
  await dialog.getByRole("button", { name: "Block" }).click();
  const blocked = page.getByRole("list", { name: "Blocked people" });
  await blocked.getByRole("button", { name: "Unblock" }).click();
  await expect(blocked).toBeHidden();

  await page.getByRole("list", { name: "1 friend" }).getByRole("link").click();
  await expect(page).toHaveURL(new RegExp(`/friends/${BO}$`));
  await page.getByRole("button", { name: "Unfriend" }).first().click();
  dialog = page.getByRole("alertdialog", { name: "Unfriend Bo?" });
  await expect(dialog).toContainText("The ones you already share don't change.");
  await dialog.getByRole("button", { name: "Unfriend" }).click();
  await expect(page.getByText("No friends yet.")).toBeVisible();
});

// Someone's own link says so; without kipitid there is no page.
test("friends: my own link, and none without kipitid", async ({ page, account: _ }) => {
  await expect(mainNav(page).getByRole("link", { name: "Friends" })).toHaveCount(0);
  await page.goto("/friends");
  await expect(home(page)).toBeVisible();
  await connected(page, () => []);
  await navTo(page, "Friends");
  const link = await page.getByText(/\/friends\/\w{26}$/).innerText();
  await page.getByLabel("Their link").fill(link);
  await expect(page.getByText("This is your own link: send it to a friend.")).toBeVisible();
  // on a phone it would sit over the link's copy button
  await expect(page.getByRole("button", { name: "Add entry" })).toHaveCount(0);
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

test("friends: a generated avatar is drawn from the person's id at kipitid, the same in every app", async ({ page, account: _ }) => {
  await connected(page, () => [
    { id: "bo", name: "Bo", avatarId: "sub-1" },
    { id: "cy", name: "Cy", avatarId: "sub-1" },
    { id: "di", name: "Di" },
  ]);
  const dialog = await newSpace(page);
  await dialog.getByLabel("Add a friend").click();
  const face = (name: string) => page.getByRole("option", { name, exact: true }).locator("svg").first().innerHTML();
  const bo = await face("Bo");
  expect(await face("Cy")).toBe(bo);
  expect(await face("Di")).not.toBe(bo);
  await page.getByRole("option", { name: "Bo", exact: true }).click();
  expect(await dialog.getByRole("listitem").filter({ hasText: "Bo" }).locator("svg").first().innerHTML()).toBe(bo);
});
