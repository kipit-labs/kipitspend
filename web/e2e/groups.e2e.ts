import type { Page } from "@playwright/test";

import { expect, home, join, navTo, openSwitcher, test } from "./fixtures";

/** Opens the add sheet: the header button on desktop, the floating one on phones. */
async function add(page: Page, phone: boolean) {
  await page.getByRole("button", { name: phone ? "Add to Lisbon" : "Add", exact: true }).click();
}

/** A shared space's spending category, for entries made through the API. */
async function food(page: Page, space: string): Promise<string> {
  const cs: { id: string; kind: string }[] = await (await page.request.get(`/api/spaces/${space}/categories`)).json();
  return cs.find((c) => c.kind === "expense")!.id;
}

// A person makes a trip with a guest from the switcher, puts money in, spends some of it for both, then evens up and
// closes it from the Balances tab: every step's sentence and the pot's balance follow. The switcher then lists it.
test("groups: a trip's pot, evened up and closed", async ({ page, account: _, phone }) => {
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: "New space" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("radio", { name: "Trip" }).click();
  await dialog.getByLabel("Name", { exact: true }).fill("Lisbon");
  await dialog.getByLabel("A guest's name").fill("Ben");
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await expect(dialog.getByLabel("Part of Ben")).toHaveValue("1");
  await dialog.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("heading", { name: "Lisbon", level: 1 })).toBeVisible();
  await expect(page.getByText("Nothing yet")).toBeVisible();

  await add(page, phone);
  await dialog.getByRole("radio", { name: "Put in" }).click();
  await dialog.getByLabel("Amount (EUR)").fill("100");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();

  await add(page, phone);
  await dialog.getByLabel("Amount (EUR)").fill("60");
  await dialog.getByLabel("Note").fill("Dinner");
  await expect(dialog.getByRole("radio", { name: "From the pot" })).toBeChecked();
  await expect(dialog.getByRole("switch", { name: "For Ben" })).toBeChecked();
  await expect(dialog.getByText("€30.00")).toHaveCount(2);
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("list", { name: "Activity" }).getByText("Dinner")).toBeVisible();
  await expect(page.getByText("You are €70.00 ahead")).toBeVisible();

  await page.getByRole("radio", { name: "Balances" }).click();
  const evenUp = page.getByRole("list", { name: "Even up" }).getByRole("listitem");
  await expect(evenUp).toHaveText(/Ben puts in €30\.00/);
  await evenUp.getByRole("button", { name: "Record" }).click();
  await expect(dialog.getByLabel("Amount (EUR)")).toHaveValue("30.00");
  await expect(dialog.getByRole("radio", { name: "Ben" })).toBeChecked();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Everyone is at their part.")).toBeVisible();

  const closing = page.getByRole("list", { name: "Closing" }).getByRole("listitem");
  await expect(closing).toHaveText(/The pot gives Ana €70\.00/);
  await closing.getByRole("button", { name: "Record" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Nothing to pay.")).toBeVisible();
  await expect(page.getByText("You are even")).toBeVisible();

  await openSwitcher(page);
  await page.getByRole("menuitem", { name: "Personal" }).click();
  await expect(home(page)).toBeVisible();
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: /^Lisbon/ }).click();
  await expect(page.getByRole("heading", { name: "Lisbon", level: 1 })).toBeVisible();
});

// An owner changes parts and members, renames the space, then leaves it: they're back in their personal space.
test("groups: settings, then leaving", async ({ page, account: _ }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Ben", weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const g: { id: string; members: { id: string; name: string }[] } = await res.json();
  const ana = g.members.find((m) => m.name === "Ana")!.id;
  const spent = await page.request.post(`/api/spaces/${g.id}/ledger`, {
    data: { kind: "spent", date: new Date().toLocaleDateString("sv"), amount: 4000, memberId: ana, categoryId: await food(page, g.id), note: "Rent" },
  });
  expect(spent.ok(), "entry").toBeTruthy();
  // What Ana paid for the flat is the flat's alone: her personal activity has no copy of it.
  await page.goto("/activity");
  await expect(page.getByRole("heading", { name: "Activity", level: 1 })).toBeVisible();
  await expect(page.getByText("Rent")).toHaveCount(0);

  await page.goto(`/spaces/${g.id}`);
  await expect(page.getByRole("heading", { name: "Flat", level: 1 })).toBeVisible();

  await navTo(page, "Members");
  const dialog = page.getByRole("dialog");
  const member = (name: string) => page.getByRole("list", { name: "Members" }).getByRole("listitem").filter({ hasText: name });
  await expect(member("Ana (you)")).toContainText("1 part of 2");
  await page.getByRole("button", { name: "Actions for Ben" }).click();
  await page.getByRole("menuitem", { name: "Change their part" }).click();
  await dialog.getByLabel("Part of Ben").fill("3");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(member("Ben")).toContainText("Guest, 3 parts of 4");
  await page.getByRole("button", { name: "Add someone" }).click();
  await dialog.getByLabel("A guest's name").fill("Cleo");
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await expect(member("Cleo")).toContainText("Guest, 1 part of 5");
  await page.getByRole("button", { name: "Actions for Cleo" }).click();
  await page.getByRole("menuitem", { name: "Remove" }).click();
  await expect(member("Cleo")).toHaveCount(0);

  await navTo(page, "Settings");
  await page.getByRole("button", { name: "Change: Name" }).click();
  await dialog.getByLabel("Name", { exact: true }).fill("Our flat");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: "Change: Budget" }).click();
  await dialog.getByLabel("Budget (optional)").fill("600");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("group", { name: "Budget" })).toContainText("€600.00");
  const closed = page.getByRole("switch", { name: "Closed" });
  await closed.click();
  await expect(closed).toBeChecked();
  await navTo(page, "Activity");
  await expect(page.getByRole("heading", { name: "Our flat", level: 1 })).toBeVisible();
  await expect(page.getByText("Closed", { exact: true })).toBeVisible();
  await expect(page.getByText("of €600.00")).toBeVisible();
  await page.getByRole("radio", { name: "Balances" }).click();
  await expect(page.getByText("Ben 75%")).toBeVisible();

  await navTo(page, "Settings");
  await page.getByRole("button", { name: "Leave" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Leave" }).click();
  await expect(home(page)).toBeVisible();
});

// A person pays the family's meals with meal vouchers: a rule says the family owes half up to €25, all above. A €40
// dinner for Mum, preselected by the rule, shares €27.50 to her and €12.50 to the payer.
test("groups: a rule shares an expense by brackets", async ({ page, account: _, phone }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Family", kind: "other", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Mum", weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const g: { id: string } = await res.json();
  await page.goto(`/spaces/${g.id}`);

  await navTo(page, "Settings");
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add a rule" }).click();
  await dialog.getByLabel("Rule name").fill("Meals");
  await dialog.getByRole("button", { name: "Add a bracket" }).click();
  await dialog.getByLabel("Bracket 1: up to (EUR)").fill("25");
  await dialog.getByLabel("Bracket 1: %").fill("50");
  await dialog.getByLabel("Bracket 2: %").fill("100");
  await dialog.getByRole("checkbox", { name: "Preselected for new expenses" }).click();
  await dialog.getByRole("button", { name: "Save the rule" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("list", { name: "Rules" })).toContainText("50% up to €25.00, 100% above");
  await navTo(page, "Activity");

  await page.getByRole("button", { name: phone ? "Add to Family" : "Add", exact: true }).click();
  await dialog.getByLabel("Amount (EUR)").fill("40");
  await dialog.getByLabel("Note").fill("Dinner");
  await expect(dialog.getByRole("radio", { name: "Meals" })).toBeChecked();
  await expect(dialog.getByRole("radio", { name: "You" })).toBeChecked();
  await dialog.getByRole("switch", { name: "For You" }).click();
  await expect(dialog.getByText("€27.50")).toBeVisible();
  await expect(dialog.getByText("€12.50")).toBeVisible();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("You are €27.50 ahead")).toBeVisible();

  // Changed, then deleted, from its row's menu.
  await navTo(page, "Settings");
  const rules = page.getByRole("list", { name: "Rules" });
  await page.getByRole("button", { name: "Actions for Meals" }).click();
  await page.getByRole("menuitem", { name: "Edit the rule" }).click();
  await expect(dialog.getByLabel("Bracket 1: up to (EUR)")).toHaveValue("25.00");
  await dialog.getByLabel("Bracket 1: %").fill("40");
  await dialog.getByRole("button", { name: "Save the rule" }).click();
  await expect(rules).toContainText("40% up to €25.00, 100% above");
  await page.getByRole("button", { name: "Actions for Meals" }).click();
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await expect(page.getByText("No rule yet", { exact: false })).toBeVisible();
});

// A person shares their family group with a link for a week: their family, with no account, reads what Mum owes,
// read-only; once the link is revoked, it no longer works.
test("groups: a share link, read signed out, then revoked", async ({ page, account: _, stranger }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Family", kind: "other", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Mum", weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const g: { id: string; members: { id: string; name: string }[] } = await res.json();
  const [ana, mum] = g.members.map((m) => m.id);
  const spent = await page.request.post(`/api/spaces/${g.id}/ledger`, {
    data: { kind: "spent", date: new Date().toLocaleDateString("sv"), amount: 4000, memberId: ana, categoryId: await food(page, g.id), note: "Dinner", for: [mum] },
  });
  expect(spent.ok(), "entry").toBeTruthy();
  await page.goto(`/spaces/${g.id}`);

  await navTo(page, "Members");
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Make a link" }).click();
  await dialog.getByRole("button", { name: "Make a link" }).click();
  const link = dialog.getByText(/\/s\//);
  await expect(link).toBeVisible();
  const url = (await link.textContent())!;
  await page.keyboard.press("Escape");
  await expect(page.getByRole("list", { name: "Share links" }).getByRole("listitem")).toHaveCount(1);

  await stranger.goto(url);
  await expect(stranger.getByRole("heading", { name: "Family", level: 1 })).toBeVisible();
  await expect(stranger.getByText(/Shared read-only until/)).toBeVisible();
  await expect(stranger.getByText("Dinner")).toBeVisible();
  await expect(stranger.getByRole("button", { name: /Dinner/ })).toHaveCount(0);
  await stranger.getByRole("radio", { name: "Balances" }).click();
  await expect(stranger.getByText("Mum: €40.00 behind")).toBeVisible();
  await expect(stranger.getByText("guest", { exact: true })).toHaveCount(0); // no account ids here: nobody is told apart
  await expect(stranger.getByRole("button", { name: "Record" })).toHaveCount(0);

  await page.getByRole("button", { name: /Revoke the link/ }).click();
  await expect(page.getByText("No link yet.")).toBeVisible();
  await stranger.reload();
  await expect(stranger.getByText("This link no longer works")).toBeVisible();
});

// A family group month by month: last month's meal shows there, not in this month; settling last month leaves
// nothing carried over into this one, where only this month's meal is owed.
test("groups: month by month, last month settled", async ({ page, account: _, stranger }) => {
  const res = await page.request.post("/api/spaces", {
    data: { name: "Family", kind: "other", currency: "EUR", budget: 0, weight: 1, members: [{ name: "Mum", weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const g: { id: string; members: { id: string }[] } = await res.json();
  const [ana, mum] = g.members.map((m) => m.id);
  const cat = await food(page, g.id);
  const now = new Date();
  const lastMonth = new Date(now.getFullYear(), now.getMonth() - 1, 15).toLocaleDateString("sv");
  for (const [date, amount, note] of [
    [lastMonth, 3000, "Old dinner"],
    [now.toLocaleDateString("sv"), 2000, "New lunch"],
  ] as const) {
    const r = await page.request.post(`/api/spaces/${g.id}/ledger`, { data: { kind: "spent", date, amount, memberId: ana, categoryId: cat, note, for: [mum] } });
    expect(r.ok(), note).toBeTruthy();
  }
  await page.goto(`/spaces/${g.id}`);
  const activity = page.getByRole("list", { name: "Activity" });
  await expect(activity.getByText("New lunch")).toBeVisible();
  await expect(activity.getByText("Old dinner")).toBeHidden();
  await page.getByRole("radio", { name: "Balances" }).click();
  await expect(page.getByText("€30.00 behind from before")).toBeVisible();

  await page.getByRole("button", { name: "Previous month" }).click();
  await expect(page.getByText("Mum: €30.00 behind")).toBeVisible();
  await page.getByRole("button", { name: /^Settle / }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: /^Settle / }).click();
  await expect(page.getByText(/is settled/)).toBeVisible();

  await page.getByRole("button", { name: "Next month" }).click();
  await expect(page.getByText("Mum: €20.00 behind")).toBeVisible();
  await expect(page.getByText(/from before/)).toBeHidden();

  // Turned off, the group is one list again, from its start.
  await navTo(page, "Settings");
  const monthly = page.getByRole("switch", { name: "Month by month" });
  await monthly.click();
  await expect(monthly).not.toBeChecked();
  await navTo(page, "Activity");
  await expect(activity.getByText("Old dinner")).toBeVisible();
  await expect(page.getByRole("button", { name: "Previous month" })).toBeHidden();
  await expect(activity.getByText("Old dinner")).toBeVisible();
  await expect(activity.getByText("New lunch")).toBeVisible();

  // Its share link reads the same way.
  const link = await page.request.post(`/api/spaces/${g.id}/links`, { data: { days: 1 } });
  expect(link.ok(), "link").toBeTruthy();
  await stranger.goto(`/s/${(await link.json()).token}`);
  await expect(stranger.getByText("Old dinner")).toBeVisible();
  await expect(stranger.getByText("New lunch")).toBeVisible();
  await expect(stranger.getByRole("button", { name: "Previous month" })).toBeHidden();
});

// Ana shares the flat with Bo as a viewer: he reads it but adds nothing, opens no entry and only may leave. Made an
// editor on Ana's Members page, he adds.
test("groups: a viewer reads, an editor adds", async ({ page, account: _, stranger, baseURL, phone }) => {
  await join(stranger, baseURL, "Bo");
  // Other tests' accounts are named Bo too: his id is his session's.
  const bo: { id: string } = (await (await stranger.request.get("/api/auth/state")).json()).user;
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ userId: bo.id, role: "viewer", weight: 1 }] },
  });
  expect(res.ok(), "space").toBeTruthy();
  const g: { id: string; members: { id: string }[] } = await res.json();
  const r = await page.request.post(`/api/spaces/${g.id}/ledger`, {
    data: { kind: "spent", date: new Date().toLocaleDateString("sv"), amount: 4000, memberId: g.members[0].id, categoryId: await food(page, g.id), note: "Rent" },
  });
  expect(r.ok(), "entry").toBeTruthy();

  await openSwitcher(stranger);
  await stranger.getByRole("menuitem", { name: /^Flat/ }).click();
  await expect(stranger.getByRole("heading", { name: "Flat", level: 1 })).toBeVisible();
  await expect(stranger.getByText("Rent")).toBeVisible();
  await expect(stranger.getByRole("button", { name: /Add/ })).toHaveCount(0);
  await expect(stranger.getByRole("button", { name: /Rent/ })).toHaveCount(0);
  await navTo(stranger, "Members");
  await expect(stranger.getByRole("list", { name: "Members" }).getByRole("listitem")).toHaveText([/Ana.*Owner/, /Bo \(you\).*Viewer/]);
  await expect(stranger.getByRole("button", { name: /Add someone|Actions for|Make a link/ })).toHaveCount(0);
  await navTo(stranger, "Settings");
  await expect(stranger.getByText("Only the space's owners change its settings, members and rules.")).toBeVisible();
  await expect(stranger.getByRole("button", { name: "Leave" })).toBeVisible();
  await expect(stranger.getByRole("button", { name: /Delete|Change|Add a rule/ })).toHaveCount(0);
  await expect(stranger.getByRole("switch", { name: "Closed" })).toBeDisabled();
  await navTo(stranger, "Activity");

  await page.goto(`/spaces/${g.id}/members`);
  await page.getByRole("combobox", { name: "Role of Bo" }).click();
  const saved = page.waitForResponse((r) => r.url().includes("/members/") && r.request().method() === "PATCH");
  await page.getByRole("option", { name: "Editor" }).click();
  expect((await saved).ok()).toBeTruthy();

  await stranger.reload();
  await stranger.getByRole("button", { name: phone ? "Add to Flat" : "Add", exact: true }).click();
  await expect(stranger.getByRole("dialog").getByLabel("Amount (EUR)")).toBeVisible();
});

// A long name is cut short, not the controls beside it pushed out of the screen.
test("groups: a member's long name leaves room for their menu", async ({ page, account: _ }) => {
  const name = "Maximiliana-Alexandrina-Konstantinopolitanskaya-Featherstone";
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name, weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const { id }: { id: string } = await res.json();
  await page.goto(`/spaces/${id}/members`);
  const [row, menu] = [page.getByRole("listitem").filter({ hasText: name }), page.getByRole("button", { name: `Actions for ${name}` })];
  await expect(menu).toBeVisible();
  const [r, m] = [(await row.boundingBox())!, (await menu.boundingBox())!];
  expect(m.x + m.width).toBeLessThanOrEqual(r.x + r.width);
  expect(r.x + r.width).toBeLessThanOrEqual(page.viewportSize()!.width);
});

// The same in the entry form, on a phone, with a name that has nowhere to break.
test("groups: a member's long name leaves room for their share of an expense", async ({ page, account: _ }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const name = "Maximilianaalexandrinakonstantinopolitanskayafeatherstone";
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name, weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const { id }: { id: string } = await res.json();
  await page.goto(`/spaces/${id}`);
  await page.getByRole("button", { name: "Add to Flat" }).click();
  const dialog = page.getByRole("dialog");
  for (const control of [dialog.getByRole("switch", { name: `For ${name}` }), dialog.getByRole("radio", { name })]) {
    await expect(control).toBeVisible();
    await expect
      .poll(async () => {
        const [form, box] = [await dialog.boundingBox(), await control.boundingBox()];
        return !!form && !!box && box.x + box.width <= form.x + form.width;
      })
      .toBe(true);
  }
});

// And on the Balances tab, whose sentences name everyone.
test("groups: a member's long name keeps the Balances tab in the screen", async ({ page, account: _ }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const name = "Maximilianaalexandrinakonstantinopolitanskayafeatherstone";
  const res = await page.request.post("/api/spaces", {
    data: { name: "Flat", kind: "flat", currency: "EUR", budget: 0, weight: 1, members: [{ name, weight: 1 }] },
  });
  expect(res.ok(), "group").toBeTruthy();
  const g: { id: string; members: { id: string; name: string }[] } = await res.json();
  const put = await page.request.post(`/api/spaces/${g.id}/ledger`, {
    data: { kind: "put_in", date: new Date().toLocaleDateString("sv"), amount: 5000, memberId: g.members.find((m) => m.name === name)!.id },
  });
  expect(put.ok(), "entry").toBeTruthy();
  await page.goto(`/spaces/${g.id}`);
  await page.getByRole("radio", { name: "Balances" }).click();
  const card = page.getByRole("region", { name: "Who put in how much" });
  await expect(card.getByText("ahead")).toBeVisible();
  for (const region of ["Who put in how much", "Even up", "Closing"]) {
    const box = await page.getByRole("region", { name: region }).boundingBox();
    expect(box!.x + box!.width, region).toBeLessThanOrEqual(390);
  }
});
