import { createClerkClient } from "@clerk/backend";
import { clerkSetup as initializeClerk } from "@clerk/testing/playwright";
import { expect, test as base } from "@playwright/test";
import type { Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

export const e2eUserEmail = "go-tickets-e2e+clerk_test@example.com";

const repositoryRoot = fileURLToPath(new URL("../../../", import.meta.url));

async function ensureE2eUser() {
  const clerkClient = createClerkClient({ secretKey: process.env.CLERK_SECRET_KEY! });
  const { data } = await clerkClient.users.getUserList({ emailAddress: [e2eUserEmail] });
  if (data[0]) return data[0].id;

  const user = await clerkClient.users.createUser({
    emailAddress: [e2eUserEmail],
    firstName: "Go Tickets",
    lastName: "E2E",
    skipPasswordRequirement: true,
  });
  return user.id;
}

// Admin API は administrators にある Clerk ユーザーだけを通すため、E2E 用の D1 に登録する。
function registerAdministrator(clerkUserId: string) {
  if (!/^user_[A-Za-z0-9]+$/.test(clerkUserId)) throw new Error("unexpected Clerk user ID");
  execFileSync(
    "wrangler",
    [
      "d1",
      "execute",
      "go-tickets",
      "--config",
      "wrangler.admin.jsonc",
      "--local",
      "--persist-to",
      ".wrangler/e2e",
      "--command",
      `INSERT OR IGNORE INTO administrators(clerk_user_id) VALUES ('${clerkUserId}')`,
    ],
    { cwd: repositoryRoot, stdio: "ignore" },
  );
}

export const test = base.extend<{}, { clerkSetup: void }>({
  clerkSetup: [
    async ({ browserName: _browserName }, use) => {
      await initializeClerk({
        publishableKey: "pk_test_cGxlYXNpbmctc3F1aWQtNzE4OS5jbGVyay5hY2NvdW50cy5kZXYk",
      });
      registerAdministrator(await ensureE2eUser());

      await use();
    },
    { scope: "worker", auto: true },
  ],
});

export async function expectSignedIn(page: Page) {
  const main = page.getByRole("main");
  const nameForm = main.getByRole("heading", { name: "参加者名を設定" });
  // Clerk reloads its session over the network after a full page navigation.
  await expect(nameForm.or(main.getByText("ログイン中"))).toBeVisible({ timeout: 15_000 });
  if (await nameForm.isVisible()) {
    await main.getByLabel("参加者名").fill("E2E Participant");
    await main.getByRole("button", { name: "保存して続ける" }).click();
  }
  await expect(main.getByText("ログイン中")).toBeVisible();
  await expect(main.getByText(/認証を読み込んでいます…|ログイン状態を確認しています…/)).toHaveCount(
    0,
  );
  await expect(page.getByRole("heading", { name: /sign in/i })).toHaveCount(0);
}
