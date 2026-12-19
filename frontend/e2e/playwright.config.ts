import { defineConfig, devices } from "@playwright/test";
import { config as loadEnv } from "dotenv";
import { setDefaultResultOrder } from "node:dns";
import { fileURLToPath } from "node:url";

const repositoryRoot = fileURLToPath(new URL("../../", import.meta.url));

loadEnv({ path: `${repositoryRoot}.dev.vars`, quiet: true });

if (!process.env.CLERK_SECRET_KEY) {
  throw new Error(
    "Set CLERK_SECRET_KEY in .dev.vars or the process environment before running E2E.",
  );
}

// @clerk/testing は FAPI へのリクエストを route.fetch で中継する。Playwright の接続は IPv6 を先に試し、
// 届かないと IPv4 へ切り替えるまで 5 秒待つため、IPv6 が外へ出られない環境では Clerk の読込が止まって見える。
setDefaultResultOrder("ipv4first");

export default defineConfig({
  testDir: "./tests",
  globalSetup: "./fixtures/global-setup.ts",
  fullyParallel: false,
  // global-setup の残骸の掃除は、これより長い 1 時間を過ぎたユーザーだけを消す。並行した実行のユーザーを消さないための上限。
  globalTimeout: 30 * 60_000,
  retries: 0,
  reporter: [["list"], ["html", { outputFolder: "playwright-report", open: "never" }]],
  outputDir: "./test-results",
  use: {
    baseURL: "http://localhost:8787",
    trace: "retain-on-failure",
  },
  projects: [
    {
      name: "chromium",
      testMatch: /registration-flow\.spec\.ts/,
      use: { ...devices["Desktop Chrome"] },
    },
    {
      // Runs after "chromium" because both sign in as this run's Clerk user and share its participant name.
      name: "check-in",
      testMatch: /check-in-flow\.spec\.ts/,
      dependencies: ["chromium"],
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "admin",
      testMatch: /admin-event-form\.spec\.ts/,
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "mobile-chromium",
      testMatch: /public-event-mobile\.spec\.ts/,
      use: { ...devices["Pixel 7"] },
    },
  ],
  webServer: [
    {
      command:
        "wrangler dev --config wrangler.public.jsonc --local --port 8787 --var CLERK_AUTHORIZED_PARTIES:http://localhost:8787 --persist-to .wrangler/e2e",
      cwd: repositoryRoot,
      url: "http://localhost:8787/health",
      reuseExistingServer: false,
      gracefulShutdown: { signal: "SIGINT", timeout: 5_000 },
      timeout: 180_000,
    },
    {
      command:
        "wrangler dev --config wrangler.admin.jsonc --local --port 8788 --inspector-port 9230 --var CLERK_AUTHORIZED_PARTIES:http://localhost:8788 --persist-to .wrangler/e2e",
      cwd: repositoryRoot,
      url: "http://localhost:8788/health",
      reuseExistingServer: false,
      gracefulShutdown: { signal: "SIGINT", timeout: 5_000 },
      timeout: 180_000,
    },
  ],
});
