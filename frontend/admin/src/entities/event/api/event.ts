import { queryOptions } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import type { Event, EventField, EventInput, EventSummary } from "../model/event";
import { EventInputError } from "../model/event";
import { TicketInputError, type TicketField } from "../model/ticket";

export function fetchEvents(getToken: () => Promise<string | null>) {
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        return fetch("/api/admin/events", {
          headers: { Authorization: `Bearer ${token ?? ""}` },
        });
      },
      catch: (error) =>
        error instanceof Error ? error : new Error("イベントを読み込めません", { cause: error }),
    }),
    Result.andThen((response) => {
      if (!response.ok) return Result.fail(new Error("イベントを読み込めません"));

      return Result.try({
        try: async () => {
          const events: EventSummary[] = await response.json();
          return events;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("イベントを読み込めません", { cause: error }),
      });
    }),
  );
}

export function buildEventsQueryOptions(getToken: () => Promise<string | null>) {
  return queryOptions({
    queryKey: ["admin", "events"] as const,
    queryFn: async () => Result.unwrap(await fetchEvents(getToken)),
    retry: false,
  });
}

export function createEvent(getToken: () => Promise<string | null>, input: EventInput) {
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        return fetch("/api/events", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Authorization: `Bearer ${token ?? ""}`,
          },
          body: JSON.stringify(input),
        });
      },
      catch: (error) =>
        error instanceof Error ? error : new Error("イベントを作成できません", { cause: error }),
    }),
    Result.andThen((response) => {
      const body = Result.try({
        try: async () => {
          const payload: { error?: string; id?: number } = await response.json();
          return payload;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("イベントを作成できません", { cause: error }),
      });

      if (!response.ok) {
        return Result.pipe(
          body,
          Result.orElse(() => Result.succeed({ error: undefined })),
          Result.andThen((payload) =>
            Result.fail(inputError(createErrorMessage(payload.error, input))),
          ),
        );
      }

      return Result.pipe(
        body,
        Result.andThen((payload) => {
          if (!payload.id) return Result.fail(new Error("イベントを作成できません"));
          return Result.succeed(payload.id);
        }),
      );
    }),
  );
}

interface ErrorDetail {
  fields?: readonly EventField[];
  ticketFields?: readonly TicketField[];
  message: string;
}

function inputError({ fields, ticketFields, message }: ErrorDetail) {
  if (fields) return new EventInputError(fields, message);
  if (ticketFields) return new TicketInputError(ticketFields, message);
  return new Error(message);
}

type EventBody = Record<string, string | number | null | undefined>;

/** 項目に結び付くエラーコード。それ以外のコードは全体向けに出す。 */
function fieldErrorDetail(code: string | undefined, body: EventBody): ErrorDetail | undefined {
  switch (code) {
    case "invalid_name":
      return { fields: ["name"], message: "イベント名を1〜200文字で入力してください" };
    case "description_required":
      return { fields: ["description"], message: "公開するイベントには説明が必要です" };
    case "event_datetime_required":
      return missingEventDatetime(body);
    case "invalid_starts_at":
      return { fields: ["startsAt"], message: "開催開始日時を正しく入力してください" };
    case "invalid_ends_at":
      return { fields: ["endsAt"], message: "開催終了日時を正しく入力してください" };
    case "invalid_event_period":
      return { fields: ["endsAt"], message: "開催終了日時は開始日時より後にしてください" };
    case "invalid_publication_status":
      return { fields: ["publicationStatus"], message: "公開状態を選択してください" };
    default:
      return textLengthErrorDetail(code) ?? ticketFieldErrorDetail(code);
  }
}

function textLengthErrorDetail(code: string | undefined): ErrorDetail | undefined {
  switch (code) {
    case "invalid_description":
      return { fields: ["description"], message: "イベント説明は10,000文字以内で入力してください" };
    case "invalid_venue_name":
      return { fields: ["venueName"], message: "会場名は200文字以内で入力してください" };
    case "invalid_venue_address":
      return { fields: ["venueAddress"], message: "会場住所は200文字以内で入力してください" };
    default:
      return undefined;
  }
}

function ticketFieldErrorDetail(code: string | undefined): ErrorDetail | undefined {
  switch (code) {
    case "invalid_ticket_name":
      return { ticketFields: ["name"], message: "種別名を1〜200文字で入力してください" };
    case "invalid_capacity":
      return { ticketFields: ["capacity"], message: "定員は0以上で入力してください" };
    case "capacity_below_reserved_or_invalid_event":
      return { ticketFields: ["capacity"], message: "申込済み数を下回る定員には変更できません" };
    case "invalid_registration_period":
      return {
        ticketFields: ["registrationEndsAt"],
        message: "受付終了日時は受付開始日時より後にしてください",
      };
    case "invalid_registration_datetime":
      return {
        ticketFields: ["registrationStartsAt", "registrationEndsAt"],
        message: "受付開始・終了日時を正しく入力してください",
      };
    default:
      return undefined;
  }
}

/** 開始と終了のうち空のほうに出す。両方空なら両方に出す。 */
function missingEventDatetime(body: EventBody): ErrorDetail {
  if (!body.starts_at && !body.ends_at)
    return {
      fields: ["startsAt", "endsAt"],
      message: "公開するイベントには開催開始・終了日時が必要です",
    };
  if (!body.starts_at)
    return { fields: ["startsAt"], message: "公開するイベントには開催開始日時が必要です" };
  return { fields: ["endsAt"], message: "公開するイベントには開催終了日時が必要です" };
}

function createErrorMessage(code: string | undefined, input: EventInput): ErrorDetail {
  const messages: Record<string, string> = {
    forbidden: "管理者権限がありません",
  };
  return (
    fieldErrorDetail(code, input) ?? {
      message: (code && messages[code]) || "イベントを作成できません",
    }
  );
}

export class EventRequestError extends Error {
  constructor(readonly status: number) {
    super(`Event request failed with status ${status}`);
  }
}

export function fetchEvent(eventId: string, getToken: () => Promise<string | null>) {
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        return fetch(`/api/admin/events/${eventId}`, {
          headers: { Authorization: `Bearer ${token ?? ""}` },
        });
      },
      catch: (error) =>
        error instanceof Error ? error : new Error("イベントを読み込めません", { cause: error }),
    }),
    Result.andThen((response) => {
      if (!response.ok) return Result.fail(new EventRequestError(response.status));

      return Result.try({
        try: async () => {
          const event: Event = await response.json();
          return event;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("イベントを読み込めません", { cause: error }),
      });
    }),
  );
}

export function buildEventQueryOptions(eventId: string, getToken: () => Promise<string | null>) {
  return queryOptions({
    queryKey: ["admin", "events", eventId] as const,
    queryFn: async () => Result.unwrap(await fetchEvent(eventId, getToken)),
    retry: false,
  });
}

export function saveEventChange(
  getToken: () => Promise<string | null>,
  path: string,
  method: string,
  body: Record<string, string | number | null>,
) {
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        return fetch(path, {
          method,
          headers: {
            "Content-Type": "application/json",
            Authorization: `Bearer ${token ?? ""}`,
          },
          body: JSON.stringify(body),
        });
      },
      catch: (error) =>
        error instanceof Error ? error : new Error("保存できませんでした", { cause: error }),
    }),
    Result.andThen((response) => {
      const payload = Result.try({
        try: async () => {
          const result: { error?: string } = await response.json();
          return result;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("保存できませんでした", { cause: error }),
      });

      if (!response.ok) {
        return Result.pipe(
          payload,
          Result.orElse(() => Result.succeed({ error: undefined })),
          Result.andThen((result) => Result.fail(inputError(saveErrorMessage(result.error, body)))),
        );
      }

      return Result.pipe(
        payload,
        Result.map(() => undefined),
      );
    }),
  );
}

export function saveErrorMessage(code: string | undefined, body: EventBody = {}): ErrorDetail {
  const messages: Record<string, string> = {
    forbidden: "管理者権限がありません",
    ticket_registration_period_required: "公開前に各チケットの受付開始・終了日時を設定してください",
    ticket_types_required: "公開するには券種を1つ以上追加してください",
  };
  return (
    fieldErrorDetail(code, body) ?? {
      message: (code && messages[code]) || "保存できませんでした",
    }
  );
}

export function deleteEvent(getToken: () => Promise<string | null>, eventId: number) {
  return deleteResource(getToken, `/api/events/${eventId}`);
}

export function deleteTicketType(getToken: () => Promise<string | null>, ticketTypeId: number) {
  return deleteResource(getToken, `/api/ticket-types/${ticketTypeId}`);
}

function deleteResource(getToken: () => Promise<string | null>, path: string) {
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        return fetch(path, {
          method: "DELETE",
          headers: { Authorization: `Bearer ${token ?? ""}` },
        });
      },
      catch: (error) =>
        error instanceof Error ? error : new Error("削除できませんでした", { cause: error }),
    }),
    Result.andThen((response) => {
      if (response.ok) return Result.succeed(undefined);

      return Result.pipe(
        Result.try({
          try: async () => {
            const payload: { error?: string } = await response.json();
            return payload;
          },
          catch: (error) =>
            error instanceof Error ? error : new Error("削除できませんでした", { cause: error }),
        }),
        Result.orElse(() => Result.succeed({ error: undefined })),
        Result.andThen((payload) => Result.fail(new Error(deleteErrorMessage(payload.error)))),
      );
    }),
  );
}

export function deleteErrorMessage(code?: string) {
  const messages: Record<string, string> = {
    forbidden: "管理者権限がありません",
    not_found: "すでに削除されています。画面を更新してください",
    has_registrations: "申込（取消済みを含む）があるため削除できません",
    event_published: "公開中のイベントは削除できません。下書きに戻してから削除してください",
    last_ticket_of_published_event:
      "公開中のイベントの最後のチケット種別は削除できません。下書きに戻してから削除してください",
  };
  return (code && messages[code]) || "削除できませんでした";
}
