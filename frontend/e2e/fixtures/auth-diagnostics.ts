import { writeFile } from "node:fs/promises";
import type { BrowserContext, Response, TestInfo } from "@playwright/test";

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
  /** 通信を出したページ（origin と path）。同じ context で開いた Admin などのページを区別する。 */
  page?: string;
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

/**
 * Clerk の FAPI がブラウザへ渡したセッショントークン。セッションの切り替わりや更新の遅れを追う。
 * トークンは POST /v1/client/sessions/<sid>/tokens（期限の少し前の更新）だけでなく、サインイン・touch・
 * GET /v1/client の応答の last_active_token でも届く。寿命が 60 秒なので、短いテストでは後者しか出ない。
 */
interface IssuedToken {
  at: string;
  page?: string;
  method: string;
  /** FAPI の path。セッション ID を含むことがある。 */
  path: string;
  status: number;
  /** 応答の JSON の中でトークンがあった場所（例: client.sessions.0.last_active_token.jwt）。 */
  location: string;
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

// Service Worker が出した通信はページに結び付かず、frame() が例外を投げるので先に除く。
function pageOf(response: Response) {
  if (response.request().serviceWorker()) return undefined;
  const url = new URL(response.frame().page().url());
  return `${url.origin}${url.pathname}`;
}

async function describeUnauthorized(response: Response): Promise<UnauthorizedResponse> {
  const request = response.request();
  const authorization = (await request.headerValue("authorization")) ?? "";
  const token = authorization.replace(/^Bearer\s*/i, "");
  const claims = decodeJwtClaims(token);
  const body = await readJson<{ error?: string }>(response);
  return {
    at: new Date().toISOString(),
    page: pageOf(response),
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

type JsonValue = string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue };

// FAPI の応答の中で、キーが jwt の文字列をすべて探す。値は返さず、場所と claim だけを使う。
function findJwts(
  value: JsonValue | undefined,
  location: string[] = [],
): { location: string; jwt: string }[] {
  if (value === null || typeof value !== "object") return [];
  return Object.entries(value).flatMap(([key, child]) => {
    const childLocation = [...location, key];
    if (key === "jwt" && typeof child === "string")
      return [{ location: childLocation.join("."), jwt: child }];
    return findJwts(child, childLocation);
  });
}

async function describeIssuedTokens(response: Response): Promise<IssuedToken[]> {
  const at = new Date().toISOString();
  const page = pageOf(response);
  const body = await readJson<JsonValue>(response);
  return findJwts(body).map(({ location, jwt }) => ({
    at,
    page,
    method: response.request().method(),
    path: new URL(response.url()).pathname,
    status: response.status(),
    location,
    claims: decodeJwtClaims(jwt),
  }));
}

/**
 * /api/ への 401 と Clerk のトークン発行を記録し、失敗したか 401 があったときに auth-diagnostics.json を残す。
 * context 単位で聞くので、テストの途中で context.newPage() で開いたページ（Admin など）の通信も拾う。
 */
export async function recordAuthDiagnostics(
  context: BrowserContext,
  testInfo: TestInfo,
  run: () => Promise<void>,
) {
  const unauthorized: Promise<UnauthorizedResponse>[] = [];
  const issuedTokens: Promise<IssuedToken[]>[] = [];
  const onResponse = (response: Response) => {
    const { pathname } = new URL(response.url());
    if (response.status() === 401 && pathname.startsWith("/api/"))
      unauthorized.push(describeUnauthorized(response));
    if (pathname.startsWith("/v1/")) issuedTokens.push(describeIssuedTokens(response));
  };
  context.on("response", onResponse);
  // use() はテストが失敗しても戻るので、ここで結果を見て記録する。
  await run();
  context.off("response", onResponse);

  const report = {
    test: testInfo.titlePath.join(" › "),
    status: testInfo.status,
    recordedAt: new Date().toISOString(),
    unauthorized: await Promise.all(unauthorized),
    issuedTokens: (await Promise.all(issuedTokens)).flat().slice(-maxIssuedTokens),
  };
  if (testInfo.status === testInfo.expectedStatus && report.unauthorized.length === 0) return;
  const path = testInfo.outputPath("auth-diagnostics.json");
  await writeFile(path, JSON.stringify(report, null, 2));
  await testInfo.attach("auth-diagnostics", { path, contentType: "application/json" });
}
