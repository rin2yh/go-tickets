import { Result } from "@praha/byethrow";
import { fetchWithToken, type TokenGetter } from "../../../shared/lib/network";

export interface MyRegistration {
  ticket_type_id: number;
  event_name: string;
  ticket_name: string;
  status: "active" | "cancelled";
  // 受付済みの時刻。未受付は null。
  checked_in_at: string | null;
}

const loadFailureMessage = "申込状態を取得できません";

const submitFailureMessages = {
  register: "チケットを申し込めません",
  cancel: "申込をキャンセルできません",
};

export function loadRegistrations(getToken: TokenGetter) {
  return Result.pipe(
    fetchWithToken(getToken, loadFailureMessage, "/api/registrations"),
    Result.andThen((response) => {
      if (!response.ok) {
        return Result.fail(new Error(`申込を取得できません (${response.status})`));
      }

      return Result.try({
        try: async () => {
          const registrations: MyRegistration[] = await response.json();
          return registrations;
        },
        catch: (error) => new Error(loadFailureMessage, { cause: error }),
      });
    }),
  );
}

export function submitRegistration(
  getToken: TokenGetter,
  action: "register" | "cancel",
  ticketTypeId: number,
) {
  const failureMessage = submitFailureMessages[action];
  return Result.pipe(
    fetchWithToken(
      getToken,
      failureMessage,
      action === "register" ? "/api/registrations" : "/api/registrations/cancel",
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ticket_type_id: ticketTypeId }),
      },
    ),
    Result.andThen((response) => {
      const payload = Result.try({
        try: async () => {
          const result: { error?: string; status?: string } = await response.json();
          return result;
        },
        catch: (error) => new Error(failureMessage, { cause: error }),
      });

      if (!response.ok) {
        return Result.pipe(
          payload,
          Result.orElse(() => Result.succeed(undefined)),
          Result.andThen((result) =>
            Result.fail(new Error(registrationError(response.status, result?.error))),
          ),
        );
      }

      return Result.pipe(
        payload,
        Result.map((result) => ({ status: result.status })),
      );
    }),
  );
}

function registrationError(status: number, code?: string) {
  const messages: Record<string, string> = {
    participant_name_required: "チケットを申し込む前に参加者名を設定してください。",
    registration_not_started: "受付前です。受付開始日時をご確認ください。",
    registration_ended: "受付は終了しました。",
    event_ended: "イベント終了後はお申し込みできません。",
    sold_out: "このチケットは満席です。",
    duplicate_registration: "このチケットにはすでにお申し込み済みです。",
    event_unpublished: "このイベントは現在公開されていません。",
    checked_in: "受付済みのためキャンセルできません。",
    ticket_type_not_found: "このチケットは見つかりません。受付を終了した可能性があります。",
  };
  return (code && messages[code]) || `${status}: ${code ?? "request_failed"}`;
}
