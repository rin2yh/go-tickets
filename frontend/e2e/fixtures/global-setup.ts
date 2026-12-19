import { createClerkClient } from "@clerk/backend";
import { randomUUID } from "node:crypto";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

// 実行ごとに使い捨ての Clerk ユーザーを作り、テストへは環境変数で渡す（globalSetup で入れた process.env はワーカーに引き継がれる）。
// 共用のユーザーだと、並行した実行どうしが参加者名を書き換え合い、GET /api/profile が D1 の写しを上書きする。
export const e2eUserEmailVariable = "E2E_USER_EMAIL";

// メールの印: go-tickets-e2e-run-<作成時刻のミリ秒>-<乱数>+clerk_test@example.com。
// +clerk_test は Clerk の試験用のメールで、実際には送られない。
const emailPattern = /^go-tickets-e2e-run-(\d+)-[0-9a-f]{8}\+clerk_test@example\.com$/;
const emailSearch = "go-tickets-e2e-run-";

// 残骸の掃除は、この時間より前に作られたユーザーだけを消す。並行して走っている別の実行のユーザーを消さないよう、
// 1 回の実行の上限（playwright.config.ts の globalTimeout の 30 分）より長くとる。
const staleAfterMs = 60 * 60 * 1000;

const repositoryRoot = fileURLToPath(new URL("../../../", import.meta.url));

type ClerkClient = ReturnType<typeof createClerkClient>;

// teardown が走らなかった実行（中断・job の打ち切り）の使い捨てユーザーを消す。
async function deleteStaleE2eUsers(clerkClient: ClerkClient, now: number) {
  // 開発インスタンスのユーザーは既定で 100 人までなので、1 ページで足りる。
  const { data } = await clerkClient.users.getUserList({ query: emailSearch, limit: 500 });
  for (const user of data) {
    const createdAt = user.emailAddresses
      .map((address) => emailPattern.exec(address.emailAddress)?.[1])
      .find((value) => value !== undefined);
    if (createdAt !== undefined && now - Number(createdAt) > staleAfterMs) {
      await clerkClient.users.deleteUser(user.id);
    }
  }
}

// Admin API は administrators にある Clerk ユーザーだけを通すため、E2E 用の D1 に登録する。失敗すれば理由を返す。
function registerAdministrator(clerkUserId: string): Error | undefined {
  if (!/^user_[A-Za-z0-9]+$/.test(clerkUserId)) return new Error("unexpected Clerk user ID");
  const result = spawnSync(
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
    { cwd: repositoryRoot, stdio: ["ignore", "ignore", "inherit"] },
  );
  if (result.error) return result.error;
  if (result.status !== 0) return new Error(`wrangler d1 execute exited with ${result.status}`);
  return undefined;
}

// ワーカーごとに D1 へ書き込むとロックで衝突するため、テスト開始前に一度だけ準備する。返す関数が teardown。
export default async function globalSetup() {
  const clerkClient = createClerkClient({ secretKey: process.env.CLERK_SECRET_KEY! });
  const now = Date.now();
  await deleteStaleE2eUsers(clerkClient, now);

  const emailAddress = `go-tickets-e2e-run-${now}-${randomUUID().slice(0, 8)}+clerk_test@example.com`;
  const user = await clerkClient.users.createUser({
    emailAddress: [emailAddress],
    firstName: "Go Tickets",
    lastName: "E2E",
    skipPasswordRequirement: true,
  });
  const deleteUser = async () => {
    await clerkClient.users.deleteUser(user.id);
  };
  const registerError = registerAdministrator(user.id);
  if (registerError) {
    await deleteUser();
    throw registerError;
  }
  process.env[e2eUserEmailVariable] = emailAddress;
  return deleteUser;
}
