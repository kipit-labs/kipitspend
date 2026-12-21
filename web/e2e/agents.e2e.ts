import { createHash } from "node:crypto";

import { OIDC_PORT } from "../playwright.config";
import { expect, openSettings, PASSWORD, test } from "./fixtures";

const agent = `http://localhost:${OIDC_PORT}`;
const verifier = "a-verifier-of-at-least-forty-three-characters-0123";

// An AI agent sends its person to the app, signed out: they sign in, let it only read, and later disconnect it.
test("an AI agent connects by signing in, for what it was allowed, until disconnected", async ({ page, account, baseURL, request }) => {
  await openSettings(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();

  const ask = new URLSearchParams({
    response_type: "code",
    client_id: `${agent}/agent.json`,
    redirect_uri: `${agent}/agent`,
    state: "st",
    scope: "read write",
    resource: `${baseURL}/mcp`,
    code_challenge: createHash("sha256").update(verifier).digest("base64url"),
    code_challenge_method: "S256",
  });
  await page.goto(`/connect-agent?${ask}`);
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  await expect(page.getByText("Connect Test agent to kipitspend?")).toBeVisible();
  await expect(page.getByText(account.email)).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Read your spending, income, budgets and shared spaces" })).toBeChecked();
  await page.getByRole("checkbox", { name: "Add and change expenses, income, payments, recurring entries, budgets and categories" }).uncheck();
  await page.getByRole("button", { name: "Allow", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Back at the agent" })).toBeVisible();
  const back = new URL(page.url()).searchParams;
  expect(back.get("state")).toBe("st");

  // The agent's own requests, with no session.
  const res = await request.post("/api/auth/agents/token", {
    form: {
      grant_type: "authorization_code",
      client_id: `${agent}/agent.json`,
      code: back.get("code")!,
      redirect_uri: `${agent}/agent`,
      code_verifier: verifier,
      resource: `${baseURL}/mcp`,
    },
  });
  const { access_token } = await res.json();
  const tools = () =>
    request.post("/mcp", {
      headers: { Authorization: `Bearer ${access_token}`, Accept: "application/json, text/event-stream" },
      data: { jsonrpc: "2.0", id: 1, method: "tools/list" },
    });
  const names = (await (await tools()).json()).result.tools.map((t: { name: string }) => t.name);
  expect(names).toContain("search_entries");
  expect(names).not.toContain("add_entry");
  expect(names).not.toContain("add_recurring");
  expect(names).not.toContain("update_entry");

  await page.goto("/settings");
  await page.getByRole("button", { name: "Disconnect Test agent" }).click();
  await expect(page.getByRole("button", { name: "Disconnect Test agent" })).toBeHidden();
  expect((await tools()).status()).toBe(401);
});
