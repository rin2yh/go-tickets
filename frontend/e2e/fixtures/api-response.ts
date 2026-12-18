import { errors, type Page, type Response } from "@playwright/test";

/** 待つ API の呼び出し。path は URL のパス部分に対する正規表現。 */
export interface ApiCall {
  method: "GET" | "POST" | "PUT" | "DELETE";
  path: RegExp;
}

/**
 * 1 つの応答を待つ上限。
 *
 * 高負荷（load 110〜220）の試行で測った API の応答は最長でおよそ 7 秒（GET /api/registrations の 6.9 秒、
 * Admin の照会の 5.4 秒など）。その 3 倍弱の 20 秒あれば正しく待てているときに切れることはなく、
 * テスト全体の timeout（60〜90 秒）より十分に短いので、応答が来ないときはどの呼び出しかを示して早く落ちる。
 */
const responseTimeoutMs = 20_000;

interface Waited {
  response?: Response;
  error?: Error;
}

// 待ち受けは操作の前に始めるが、結果を受け取るのは操作のあと。それまでに失敗しても未処理の reject にならないよう、
// 失敗も値として受け取る。上限に達したときと、ページや context が閉じたときなどそれ以外の失敗とは文言を分ける。
async function waitForCall(page: Page, { method, path }: ApiCall): Promise<Waited> {
  const startedAt = Date.now();
  try {
    const response = await page.waitForResponse(
      (candidate) =>
        candidate.request().method() === method && path.test(new URL(candidate.url()).pathname),
      { timeout: responseTimeoutMs },
    );
    return { response };
  } catch (cause) {
    if (cause instanceof errors.TimeoutError) {
      const seconds = ((Date.now() - startedAt) / 1000).toFixed(1);
      return {
        error: new Error(`${method} ${path} の応答が ${seconds} 秒待っても来なかった`, { cause }),
      };
    }
    const reason = cause instanceof Error ? `${cause.name}: ${cause.message}` : String(cause);
    return { error: new Error(`${method} ${path} の応答を待つ間に失敗した: ${reason}`, { cause }) };
  }
}

/**
 * 画面の操作が起こす API の往復が終わるまで待つ。
 *
 * 高負荷では API の応答に数秒かかり、その後の画面の変化を expect の既定（5 秒）で待つと間に合わない。
 * 応答そのものを完了の合図として待ち、画面の確かめはそのあとに行う。待ち受けは操作の前に始めるので、
 * 速い応答も取り逃さない。
 */
export async function afterApiResponses(page: Page, calls: ApiCall[], action: () => Promise<void>) {
  const waits = calls.map((call) => waitForCall(page, call));
  await action();
  for (const { error } of await Promise.all(waits)) {
    if (error) throw error;
  }
}
