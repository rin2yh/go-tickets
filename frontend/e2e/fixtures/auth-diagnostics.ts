import { writeFile } from "node:fs/promises";
import type { BrowserContext, Response, TestInfo } from "@playwright/test";

// 401 の原因を後から追うための記録。トークン本体やシークレットは残さず、検証に使う claim だけを残す。
// 記録はテストの合否に影響させない。どの段で失敗しても、その記録を諦めて理由を skipped に残し、テストは続ける。
// skipped には段の名前とエラーの name だけを残す。message は URL の query や Authorization の値、
// JWT を含みうるので残さない（伏せる方式は伏せ漏れがありうるため取らない）。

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
// ナビゲーション前の要求などでも frame() は投げうるので、呼び出し側は失敗を受け止める。
function pageOf(response: Response) {
  if (response.request().serviceWorker()) return undefined;
  const url = new URL(response.frame().page().url());
  return `${url.origin}${url.pathname}`;
}

type Attempt = <T>(what: string, task: () => T | Promise<T>) => Promise<T | undefined>;

async function describeUnauthorized(
  response: Response,
  attempt: Attempt,
): Promise<UnauthorizedResponse> {
  const request = response.request();
  const authorization = (await request.headerValue("authorization")) ?? "";
  const token = authorization.replace(/^Bearer\s*/i, "");
  const claims = decodeJwtClaims(token);
  const body = await readJson<{ error?: string }>(response);
  return {
    at: new Date().toISOString(),
    page: await attempt("401 page", () => pageOf(response)),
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

async function describeIssuedTokens(response: Response, attempt: Attempt): Promise<IssuedToken[]> {
  const at = new Date().toISOString();
  const page = await attempt("token page", () => pageOf(response));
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
  const skipped: string[] = [];
  // 記録とテストの境界。同期の throw も reject も受け止め、諦めた理由を残して undefined を返す。返す Promise は
  // reject しないので、後で Promise.all するまでの間に未処理の reject として扱われることもない。
  const attempt: Attempt = async (what, task) => {
    try {
      return await task();
    } catch (error) {
      skipped.push(`${what}: ${error instanceof Error ? error.name : typeof error}`);
      return undefined;
    }
  };
  const unauthorized: Promise<UnauthorizedResponse | undefined>[] = [];
  const issuedTokens: Promise<IssuedToken[] | undefined>[] = [];
  const onResponse = (response: Response) => {
    void attempt("response", () => {
      const { pathname } = new URL(response.url());
      if (response.status() === 401 && pathname.startsWith("/api/"))
        unauthorized.push(attempt("401", () => describeUnauthorized(response, attempt)));
      if (pathname.startsWith("/v1/"))
        issuedTokens.push(attempt("token", () => describeIssuedTokens(response, attempt)));
    });
  };
  context.on("response", onResponse);
  // use() はテストが失敗しても戻るので、ここで結果を見て記録する。
  await run();
  context.off("response", onResponse);

  const report = {
    test: testInfo.titlePath.join(" › "),
    status: testInfo.status,
    recordedAt: new Date().toISOString(),
    unauthorized: (await Promise.all(unauthorized)).filter((entry) => entry !== undefined),
    issuedTokens: (await Promise.all(issuedTokens))
      .flatMap((entries) => entries ?? [])
      .slice(-maxIssuedTokens),
    skipped,
  };
  // ファイルを残さないときや書けなかったときも、諦めた記録はテストの報告（annotation）に残す。
  const annotateSkipped = () => {
    if (skipped.length > 0)
      testInfo.annotations.push({
        type: "auth-diagnostics skipped",
        description: skipped.join("; "),
      });
  };
  if (testInfo.status === testInfo.expectedStatus && report.unauthorized.length === 0) {
    annotateSkipped();
    return;
  }
  const path = testInfo.outputPath("auth-diagnostics.json");
  const written = await attempt("write", async () => {
    await writeFile(path, JSON.stringify(report, null, 2));
    await testInfo.attach("auth-diagnostics", { path, contentType: "application/json" });
    return true;
  });
  if (!written) annotateSkipped();
}
