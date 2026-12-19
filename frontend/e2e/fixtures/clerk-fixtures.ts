import { clerkSetup as initializeClerk } from "@clerk/testing/playwright";
import { expect, test as base } from "@playwright/test";
import type { Page } from "@playwright/test";

import { recordAuthDiagnostics } from "./auth-diagnostics";
import { e2eUserEmailVariable } from "./global-setup";

// e2eUserEmail は、global-setup がこの実行のために作った使い捨ての Clerk ユーザーのメールを返す。
export function e2eUserEmail() {
  const emailAddress = process.env[e2eUserEmailVariable];
  if (!emailAddress)
    throw new Error(`${e2eUserEmailVariable} is not set; run E2E through playwright test.`);
  return emailAddress;
}

export const test = base.extend<{ authDiagnostics: void }, { clerkSetup: void }>({
  authDiagnostics: [
    async ({ context }, use, testInfo) => {
      await recordAuthDiagnostics(context, testInfo, () => use());
    },
    { auto: true },
  ],
  clerkSetup: [
    async ({ browserName: _browserName }, use) => {
      await initializeClerk({
        publishableKey: "pk_test_cGxlYXNpbmctc3F1aWQtNzE4OS5jbGVyay5hY2NvdW50cy5kZXYk",
      });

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
