import { Result } from "@praha/byethrow";
import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { publicEventKeys } from "../../../entities/event";
import { loadRegistrations, submitRegistration } from "../api/registration";
import { checkInTokenKey } from "./check-in-token-query";

type TokenGetter = () => Promise<string | null>;
export type RegistrationAction = "register" | "cancel";

export const registrationsKey = (userId: string | null | undefined) =>
  ["registrations", userId] as const;

export const registrationsQueryOptions = (userId: string, getToken: TokenGetter) =>
  queryOptions({
    queryKey: registrationsKey(userId),
    queryFn: async () => {
      const result = await loadRegistrations(getToken);
      if (Result.isFailure(result)) throw result.error;
      return result.value;
    },
  });

const actionMessages: Record<string, string> = {
  registered: "申し込みました",
  cancelled: "キャンセルしました",
};

export function registrationActionMessage(status: string | undefined) {
  if (!status) return "";
  return actionMessages[status] ?? status;
}

export class RegistrationSyncError extends Error {
  constructor(status: string | undefined, cause: Error) {
    const done = registrationActionMessage(status) || "操作は完了しました";
    super(`${done}。状態を更新できませんでした。再試行してください。`, { cause });
  }
}

// 申込・キャンセル後に申込履歴と（イベント詳細なら）残席を取り直す。
export function useRegistrationMutation({
  userId,
  getToken,
  eventId,
}: {
  userId: string;
  getToken: TokenGetter;
  eventId: number | null;
}) {
  const queryClient = useQueryClient();
  const syncQueries = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: registrationsKey(userId) }, { throwOnError: true }),
      ...(eventId === null
        ? []
        : [
            queryClient.invalidateQueries(
              { queryKey: publicEventKeys.detail(eventId) },
              { throwOnError: true },
            ),
          ]),
    ]);
  const registrationMutation = useMutation({
    mutationFn: async ({
      action,
      ticketTypeId,
    }: {
      action: RegistrationAction;
      ticketTypeId: number;
    }) => {
      const result = await submitRegistration(getToken, action, ticketTypeId);
      if (Result.isFailure(result)) throw result.error;
      // キャンセルした申込の受付トークンは無効になるため、キャッシュに残さない。
      if (action === "cancel")
        queryClient.removeQueries({ queryKey: checkInTokenKey(userId, ticketTypeId) });
      const syncResult = await Result.try({
        try: syncQueries,
        catch: (error) =>
          error instanceof Error
            ? error
            : new Error("申込状態を更新できませんでした", { cause: error }),
      });
      if (Result.isFailure(syncResult)) {
        throw new RegistrationSyncError(result.value.status, syncResult.error);
      }
      return result.value;
    },
  });
  const retryMutation = useMutation({
    mutationFn: syncQueries,
    onSuccess: () => registrationMutation.reset(),
  });
  const run = (action: RegistrationAction, ticketTypeId: number) =>
    registrationMutation.mutate({ action, ticketTypeId });

  return { registrationMutation, retryMutation, run };
}
