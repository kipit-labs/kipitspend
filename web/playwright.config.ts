import { defineConfig, devices } from "@playwright/test";

// E2E_PORT moves the servers when 8099 is taken (another checkout running its tests); the sign-in, mail and exchange rates ones follow. Not
// kipitfit's (8092), kipitrek's (8091), kipitid's (8093) nor kipitchat's and kipitshare's (8097), whose suites may run
// at the same time.
const port = Number(process.env.E2E_PORT ?? 8099);
export const OIDC_PORT = port - 5400;
export const SETUP_TOKEN = "e2e-setup-token";
/** A second kipitspend, sending email (to e2e/mail.mjs, which keeps it in MAILBOX), for what goes by a mailed link. */
export const MAIL_APP = `http://localhost:${OIDC_PORT + 1}`;
const SMTP_PORT = OIDC_PORT + 2;
const RATES_PORT = OIDC_PORT + 3;
export const MAILBOX = "e2e-mailbox";

// UI tests drive the real app (Go binary, embedded build, SQLite) in a real browser: WebKit at phone size, as on the
// iPhone, and Chromium at desktop size. Run them with `make e2e`, which builds bin/kipitspend first. Each run starts the
// server on a fresh database; the setup project makes its admin through the setup page first.
export default defineConfig({
  testDir: "e2e",
  testMatch: "*.e2e.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  // Playwright takes half the cores: on 16, 8 workers took over 8 GB of RAM and were slower than 4.
  workers: process.env.CI ? undefined : 4,
  retries: 0, // a flaky test is a bug to fix, not to retry
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: `http://localhost:${port}`,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "setup", testMatch: "setup.e2e.ts", use: { ...devices["Desktop Chrome"] } },
    { name: "iphone", testIgnore: "setup.e2e.ts", dependencies: ["setup"], use: { ...devices["iPhone 13"] } },
    {
      name: "desktop",
      testIgnore: "setup.e2e.ts",
      dependencies: ["setup"],
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  webServer: [
    // A fake exchange rates source (e2e/rates.mjs): nothing leaves this machine.
    { command: `exec node e2e/rates.mjs ${RATES_PORT}`, port: RATES_PORT, reuseExistingServer: false },
    // A fake kipitid (e2e/oidc.mjs) to sign in at, next to passwords.
    { command: `exec node e2e/oidc.mjs ${OIDC_PORT} http://localhost:${port}`, port: OIDC_PORT, reuseExistingServer: false },
    {
      command: "rm -rf e2e-data && exec ../bin/kipitspend",
      url: `http://localhost:${port}/api/health`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        KIPITSPEND_ADDR: `:${port}`,
        KIPITSPEND_DATA_DIR: "e2e-data",
        KIPITSPEND_RATES_URL: `http://localhost:${RATES_PORT}/v2`,
        KIPITSPEND_APP_URL: `http://localhost:${port}`,
        KIPITSPEND_SETUP_TOKEN: SETUP_TOKEN,
        KIPITSPEND_OIDC_ISSUER: `http://localhost:${OIDC_PORT}`,
        KIPITSPEND_OIDC_CLIENT_ID: "kipitspend",
        KIPITSPEND_OIDC_CLIENT_SECRET: "e2e-oidc-secret-0123456789abcdef",
        // Turns on authenticator apps (TOTP), which admins need for the admin pages.
        KIPITSPEND_SECRET_KEY: "e2e-secret-key-0123456789abcdef0123456789",
        // Each test's browsers send an address of their own (e2e/fixtures.ts).
        KIPITSPEND_REAL_IP_HEADER: "X-Real-IP",
        KIPITSPEND_TRUSTED_PROXIES: "127.0.0.1,::1",
      },
    },
    { command: `exec node e2e/mail.mjs ${SMTP_PORT} ${MAILBOX}`, port: SMTP_PORT, reuseExistingServer: false },
    {
      command: "rm -rf e2e-mail-data && exec ../bin/kipitspend",
      url: `${MAIL_APP}/api/health`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        KIPITSPEND_ADDR: `:${OIDC_PORT + 1}`,
        KIPITSPEND_DATA_DIR: "e2e-mail-data",
        KIPITSPEND_RATES_URL: "off",
        KIPITSPEND_APP_URL: MAIL_APP,
        KIPITSPEND_SETUP_TOKEN: SETUP_TOKEN,
        KIPITSPEND_REGISTRATION_ENABLED: "true",
        KIPITSPEND_REAL_IP_HEADER: "X-Real-IP",
        KIPITSPEND_TRUSTED_PROXIES: "127.0.0.1,::1",
        KIPITSPEND_SMTP_HOST: "127.0.0.1",
        KIPITSPEND_SMTP_PORT: String(SMTP_PORT),
        KIPITSPEND_SMTP_SECURITY: "none",
        KIPITSPEND_SMTP_FROM: "kipitspend@e2e.test",
      },
    },
  ],
});
