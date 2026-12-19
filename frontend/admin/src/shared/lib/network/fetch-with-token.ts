// public の shared/lib/network/fetch-with-token.ts と同じ内容。直すときは両方を直す。
import { Result } from "@praha/byethrow";
import { NetworkError } from "./network-error";

// Clerk の useAuth().getToken。
export type TokenGetter = () => Promise<string | null>;

type RequestInitWithHeaders = Omit<RequestInit, "headers"> & { headers?: Record<string, string> };

/**
 * Clerk のトークンを Authorization に付けて fetch する。
 * トークンを取れないとき（getToken の失敗・サインインが切れて null）は要求を送らず、操作の文言（failureMessage）で失敗にする。
 * 応答が得られなかったときは NetworkError にする。
 */
export function fetchWithToken(
  getToken: TokenGetter,
  failureMessage: string,
  input: string,
  init: RequestInitWithHeaders = {},
) {
  return Result.pipe(
    Result.try({
      try: () => getToken(),
      catch: (error) => new Error(failureMessage, { cause: error }),
    }),
    Result.andThen((token) => {
      if (!token) {
        return Result.fail(new Error(`${failureMessage}。ページを再読み込みしてください。`));
      }

      return Result.try({
        try: () =>
          fetch(input, { ...init, headers: { ...init.headers, Authorization: `Bearer ${token}` } }),
        catch: (error) => new NetworkError(error),
      });
    }),
  );
}
