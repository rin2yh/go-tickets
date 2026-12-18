import { queryOptions } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import type {
  CheckInAction,
  CheckInMethod,
  CheckInPage,
  CheckInState,
  ResolvedCheckInToken,
} from "../model/check-in";

export const CHECK_IN_PAGE_SIZE = 50;
const REFETCH_INTERVAL_MS = 15_000;

export function checkInsQueryKey(eventId: string) {
  return ["admin", "events", eventId, "check-ins"] as const;
}

export function buildCheckInsQueryOptions(
  eventId: string,
  q: string,
  page: number,
  getToken: () => Promise<string | null>,
) {
  function load() {
    return Result.pipe(
      Result.try({
        try: async () => {
          const token = await getToken();
          const search = new URLSearchParams({ q, page: String(page) });
          return fetch(`/api/admin/events/${eventId}/check-ins?${search}`, {
            headers: { Authorization: `Bearer ${token ?? ""}` },
          });
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("受付状況を読み込めません", { cause: error }),
      }),
      Result.andThen((response) => {
        if (!response.ok) return Result.fail(new Error("受付状況を読み込めません"));

        return Result.try({
          try: async () => {
            const checkInPage: CheckInPage = await response.json();
            return checkInPage;
          },
          catch: (error) =>
            error instanceof Error
              ? error
              : new Error("受付状況を読み込めません", { cause: error }),
        });
      }),
    );
  }

  return queryOptions({
    queryKey: [...checkInsQueryKey(eventId), q, page] as const,
    queryFn: async () => Result.unwrap(await load()),
    retry: false,
    refetchInterval: REFETCH_INTERVAL_MS,
  });
}

export function updateCheckIn(
  getToken: () => Promise<string | null>,
  eventId: string,
  registrationId: number,
  action: CheckInAction,
  method: CheckInMethod = "name",
) {
  const fallback = action === "check-in" ? "受付できませんでした" : "受付を取り消せませんでした";
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        const authorization = { Authorization: `Bearer ${token ?? ""}` };
        return fetch(
          `/api/admin/events/${eventId}/registrations/${registrationId}/check-in`,
          action === "check-in" && method === "qr"
            ? {
                method: "PUT",
                headers: { ...authorization, "Content-Type": "application/json" },
                body: JSON.stringify({ method }),
              }
            : { method: action === "check-in" ? "PUT" : "DELETE", headers: authorization },
        );
      },
      catch: (error) => (error instanceof Error ? error : new Error(fallback, { cause: error })),
    }),
    Result.andThen((response) => {
      const payload = Result.try({
        try: async () => {
          const result: Partial<CheckInState> & { error?: string } = await response.json();
          return result;
        },
        catch: (error) => (error instanceof Error ? error : new Error(fallback, { cause: error })),
      });

      if (!response.ok) {
        return Result.pipe(
          payload,
          Result.orElse(() => Result.succeed({ error: undefined })),
          Result.andThen((result) =>
            Result.fail(new Error(checkInErrorMessage(result.error, fallback))),
          ),
        );
      }

      return Result.pipe(
        payload,
        Result.map((result): CheckInState => ({
          registration_id: registrationId,
          checked_in_at: result.checked_in_at ?? null,
        })),
      );
    }),
  );
}

function checkInErrorMessage(code: string | undefined, fallback: string) {
  const messages: Record<string, string> = {
    forbidden: "管理者権限がありません",
    registration_not_found: "このイベントの申込が見つかりません",
    registration_not_active: "キャンセル済みの申込は受付できません",
    event_ended: "終了したイベントは受付できません",
  };
  return (code && messages[code]) || fallback;
}

const RESOLVE_FALLBACK = "QRコードを照会できませんでした";

export function resolveCheckInToken(
  getToken: () => Promise<string | null>,
  eventId: string,
  checkInToken: string,
) {
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        return fetch(`/api/admin/events/${eventId}/check-in-tokens/resolve`, {
          method: "POST",
          headers: { Authorization: `Bearer ${token ?? ""}`, "Content-Type": "application/json" },
          body: JSON.stringify({ token: checkInToken }),
        });
      },
      catch: (error) =>
        error instanceof Error ? error : new Error(RESOLVE_FALLBACK, { cause: error }),
    }),
    Result.andThen((response) => {
      const payload = Result.try({
        try: async () => {
          const result: Partial<ResolvedCheckInToken> & { error?: string } = await response.json();
          return result;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error(RESOLVE_FALLBACK, { cause: error }),
      });

      if (!response.ok) {
        return Result.pipe(
          payload,
          Result.orElse(() => Result.succeed({ error: undefined })),
          Result.andThen((result) => Result.fail(new Error(resolveErrorMessage(result.error)))),
        );
      }

      return Result.pipe(
        payload,
        Result.andThen((result) => {
          const registrationId = result.registration_id;
          if (typeof registrationId !== "number") return Result.fail(new Error(RESOLVE_FALLBACK));
          return Result.succeed<ResolvedCheckInToken>({
            registration_id: registrationId,
            name: result.name ?? "",
            ticket_name: result.ticket_name ?? "",
            checked_in_at: result.checked_in_at ?? null,
          });
        }),
      );
    }),
  );
}

function resolveErrorMessage(code: string | undefined) {
  const messages: Record<string, string> = {
    forbidden: "管理者権限がありません",
    token_not_found: "QRコードが見つかりません。内容を確かめて読み取り直してください",
    token_other_event: "別のイベントのQRコードです",
    registration_not_active: "キャンセル済みの申込は受付できません",
    event_ended: "終了したイベントは受付できません",
  };
  return (code && messages[code]) || RESOLVE_FALLBACK;
}
