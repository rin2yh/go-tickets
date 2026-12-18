import { writeFile } from "node:fs/promises";
import type { Page, Response, TestInfo } from "@playwright/test";

// 401 の原因を後から追うための記録。トークン本体やシークレットは残さず、検証に使う claim だけを残す。

interface TokenClaims {
  sid?: string;
  sub?: string;
  azp?: string;
  iat?: number;
  nbf?: number;
  exp?: number;
}

interface UnauthorizedResponse {
  at: string;
  method: string;
  path: string;
  status: number;
  errorCode?: string;
  serverDate?: string;
  hasAuthorization: boolean;
  claims?: TokenClaims;
  /** リクエストを送り始めた時点の、手元の時計で見たトークンの残り秒数。負なら期限切れ。 */
  secondsUntilExpiry?: number;
}

/** Clerk の FAPI がブラウザへ発行したセッショントークン。セッションの切り替わりや更新の遅れを追う。 */
interface IssuedToken {
  at: string;
  status: number;
  sessionIdInPath?: string;
  claims?: TokenClaims;
}

const maxIssuedTokens = 30;

function decodeJwtClaims(jwt: string | undefined): TokenClaims | undefined {
  const payload = jwt?.split(".")[1];
  if (!payload) return undefined;
  let claims: TokenClaims;
  try {
    claims = JSON.parse(Buffer.from(payload, "base64url").toString("utf8"));
  } catch {
    return undefined;
  }
  const { sid, sub, azp, iat, nbf, exp } = claims;
  return { sid, sub, azp, iat, nbf, exp };
}

// 応答の本文が JSON でなくても、記録は止めない。
async function readJson<T>(response: Response): Promise<T | undefined> {
  try {
    const body: T = await response.json();
    return body;
  } catch {
    return undefined;
  }
}

function secondsUntil(exp: number | undefined, nowMs: number) {
  return exp === undefined ? undefined : Math.round((exp * 1000 - nowMs) / 1000);
}

async function describeUnauthorized(response: Response): Promise<UnauthorizedResponse> {
  const request = response.request();
  const authorization = (await request.headerValue("authorization")) ?? "";
  const token = authorization.replace(/^Bearer\s*/i, "");
  const claims = decodeJwtClaims(token);
  const body = await readJson<{ error?: string }>(response);
  return {
    at: new Date().toISOString(),
    method: request.method(),
    path: new URL(response.url()).pathname,
    status: response.status(),
    errorCode: body?.error,
    serverDate: response.headers()["date"],
    hasAuthorization: token !== "",
    claims,
    // timing().startTime はリクエストを送り始めた時刻（エポックからのミリ秒）。
    secondsUntilExpiry: secondsUntil(claims?.exp, request.timing().startTime),
  };
}

// FAPI のトークン発行は POST /v1/client/sessions/<sid>/tokens。応答の jwt から claim だけを取り出す。
const tokenPath = /\/v1\/client\/sessions\/([^/]+)\/tokens/;

async function describeIssuedToken(response: Response): Promise<IssuedToken> {
  const match = tokenPath.exec(new URL(response.url()).pathname);
  const body = await readJson<{ jwt?: string }>(response);
  return {
    at: new Date().toISOString(),
    status: response.status(),
    sessionIdInPath: match?.[1],
    claims: decodeJwtClaims(body?.jwt),
  };
}

/** /api/ への 401 と Clerk のトークン発行を記録し、失敗したか 401 があったときに auth-diagnostics.json を残す。 */
export async function recordAuthDiagnostics(
  page: Page,
  testInfo: TestInfo,
  run: () => Promise<void>,
) {
  const unauthorized: Promise<UnauthorizedResponse>[] = [];
  const issuedTokens: Promise<IssuedToken>[] = [];
  const onResponse = (response: Response) => {
    const { pathname } = new URL(response.url());
    if (response.status() === 401 && pathname.startsWith("/api/"))
      unauthorized.push(describeUnauthorized(response));
    if (response.request().method() === "POST" && tokenPath.test(pathname)) {
      issuedTokens.push(describeIssuedToken(response));
      if (issuedTokens.length > maxIssuedTokens) issuedTokens.shift();
    }
  };
  page.on("response", onResponse);
  // use() はテストが失敗しても戻るので、ここで結果を見て記録する。
  await run();
  page.off("response", onResponse);

  const report = {
    test: testInfo.titlePath.join(" › "),
    status: testInfo.status,
    recordedAt: new Date().toISOString(),
    unauthorized: await Promise.all(unauthorized),
    issuedTokens: await Promise.all(issuedTokens),
  };
  if (testInfo.status === testInfo.expectedStatus && report.unauthorized.length === 0) return;
  const path = testInfo.outputPath("auth-diagnostics.json");
  await writeFile(path, JSON.stringify(report, null, 2));
  await testInfo.attach("auth-diagnostics", { path, contentType: "application/json" });
}
