import { createClerkClient } from "@clerk/backend";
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
    { cwd: repositoryRoot, stdio: ["ignore", "ignore", "inherit"] },
  );
}

// ワーカーごとに D1 へ書き込むとロックで衝突するため、テスト開始前に一度だけ準備する。
export default async function globalSetup() {
  registerAdministrator(await ensureE2eUser());
}
