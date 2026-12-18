import { Result } from "@praha/byethrow";

type TokenGetter = () => Promise<string | null>;

// 受付用 QR に載せる値。Admin の読み取り側と同じ接頭辞を使う。
export function checkInQrPayload(token: string) {
  return `GTCI1:${token}`;
}

// 本人の有効な申込に対する受付トークンを取得する。同じ申込には同じトークンが返る。
export function fetchCheckInToken(getToken: TokenGetter, ticketTypeId: number) {
  return Result.pipe(
    Result.try({
      try: () => getToken(),
      catch: (error) =>
        error instanceof Error ? error : new Error("通信に失敗しました", { cause: error }),
    }),
    Result.andThen((token) => {
      if (!token) {
        return Result.fail(new Error("QRコードを表示できません。ページを再読み込みしてください。"));
      }

      return Result.try({
        try: () =>
          fetch("/api/check-in-token", {
            method: "POST",
            headers: {
              Authorization: `Bearer ${token}`,
              "Content-Type": "application/json",
            },
            body: JSON.stringify({ ticket_type_id: ticketTypeId }),
          }),
        catch: (error) =>
          error instanceof Error ? error : new Error("通信に失敗しました", { cause: error }),
      });
    }),
    Result.andThen((response) => {
      const payload = Result.try({
        try: async () => {
          const result: { token?: string; error?: string } = await response.json();
          return result;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("通信に失敗しました", { cause: error }),
      });

      if (!response.ok) {
        return Result.pipe(
          payload,
          Result.orElse(() => Result.succeed(undefined)),
          Result.andThen((result) =>
            Result.fail(new Error(checkInTokenError(response.status, result?.error))),
          ),
        );
      }

      return Result.pipe(
        payload,
        Result.andThen((result) =>
          result.token
            ? Result.succeed(result.token)
            : Result.fail(new Error("QRコードを表示できません。もう一度お試しください。")),
        ),
      );
    }),
  );
}

function checkInTokenError(status: number, code?: string) {
  if (status === 503) return "現在QRコードを発行できません。しばらくしてから再度お試しください。";
  const messages: Record<string, string> = {
    registration_not_found: "有効な申込が見つからないため、QRコードを表示できません。",
    event_ended: "イベントは終了したため、QRコードを表示できません。",
  };
  return (code && messages[code]) || `${status}: ${code ?? "request_failed"}`;
}
