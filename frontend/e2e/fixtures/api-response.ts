import type { Page } from "@playwright/test";

/** 待つ API の呼び出し。path は URL のパス部分に対する正規表現。 */
export interface ApiCall {
  method: "GET" | "POST" | "PUT" | "DELETE";
  path: RegExp;
}

/**
 * 画面の操作が起こす API の往復が終わるまで待つ。
 *
 * 高負荷では API の応答に数秒かかり、その後の画面の変化を expect の既定（5 秒）で待つと間に合わない。
 * 応答そのものを完了の合図として待ち、画面の確かめはそのあとに行う。待ち受けは操作の前に始めるので、
 * 速い応答も取り逃さない。
 */
export async function afterApiResponses(page: Page, calls: ApiCall[], action: () => Promise<void>) {
  const responses = calls.map(({ method, path }) =>
    page.waitForResponse(
      (response) =>
        response.request().method() === method && path.test(new URL(response.url()).pathname),
    ),
  );
  await action();
  await Promise.all(responses);
}
