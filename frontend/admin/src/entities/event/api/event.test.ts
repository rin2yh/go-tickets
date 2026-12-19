import { afterEach, describe, expect, it, vi } from "vitest";
import { Result } from "@praha/byethrow";
import {
  createEvent,
  deleteEvent,
  deleteTicketType,
  fetchEvents,
  fetchEvent,
  EventRequestError,
  saveEventChange,
} from "./event";
import { EventInputError } from "../model/event";
import { TicketInputError } from "../model/ticket";
import { NetworkError } from "../../../shared/lib/network";

afterEach(() => {
  vi.restoreAllMocks();
});

function expectFailureMessage<T>(result: Result.Result<T, Error>, message: string) {
  expect(Result.isFailure(result)).toBe(true);
  if (Result.isFailure(result)) expect(result.error.message).toBe(message);
}

describe("event API results", () => {
  it("returns the created event id on success", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ id: 42 })));

    const result = await createEvent(async () => "token", {
      name: "Event",
      description: "Description",
      starts_at: null,
      ends_at: null,
      venue_name: null,
      venue_address: null,
      publication_status: "draft",
    });

    expect(result).toEqual(Result.succeed(42));
  });

  it.each([
    ["invalid_name", "イベント名を1〜200文字で入力してください"],
    ["unknown", "イベントを作成できません"],
  ])("maps create error %s to its user-facing message", async (code, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(Response.json({ error: code }, { status: 400 })),
    );

    const result = await createEvent(async () => "token", {
      name: "Event",
      description: "",
      starts_at: null,
      ends_at: null,
      venue_name: null,
      venue_address: null,
      publication_status: "draft",
    });

    expectFailureMessage(result, message);
  });

  it("maps create HTTP errors when the response body is invalid JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response("invalid json", { status: 400 })),
    );

    const result = await createEvent(async () => "token", {
      name: "Event",
      description: "",
      starts_at: null,
      ends_at: null,
      venue_name: null,
      venue_address: null,
      publication_status: "draft",
    });

    expectFailureMessage(result, "イベントを作成できません");
  });

  it("requires an id in a successful create response", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({})));

    const result = await createEvent(async () => "token", {
      name: "Event",
      description: "",
      starts_at: null,
      ends_at: null,
      venue_name: null,
      venue_address: null,
      publication_status: "draft",
    });

    expectFailureMessage(result, "イベントを作成できません");
  });

  it("returns network failures as Result failures", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network unavailable")));

    const result = await fetchEvents(async () => "token");

    expectFailureMessage(result, "通信に失敗しました。接続を確かめて、もう一度お試しください");
    if (Result.isFailure(result)) expect(result.error).toBeInstanceOf(NetworkError);
  });

  it("returns an HTTP failure when loading the event list", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 503 })));

    const result = await fetchEvents(async () => "token");

    expectFailureMessage(result, "イベントを読み込めません");
  });

  it("preserves HTTP status for event query errors", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 404 })));

    const result = await fetchEvent("42", async () => "token");

    expect(Result.isFailure(result)).toBe(true);
    if (Result.isFailure(result)) expect(result.error).toBeInstanceOf(EventRequestError);
    if (Result.isFailure(result) && result.error instanceof EventRequestError) {
      expect(result.error.status).toBe(404);
    }
  });

  it.each([
    ["invalid_event_period", "開催終了日時は開始日時より後にしてください"],
    ["unknown", "保存できませんでした"],
  ])("maps update error %s to its user-facing message", async (code, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(Response.json({ error: code }, { status: 400 })),
    );

    const result = await saveEventChange(async () => "token", "/api/events/42", "PUT", {});

    expectFailureMessage(result, message);
  });

  it("maps update HTTP errors when the response body is invalid JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response("invalid json", { status: 400 })),
    );

    const result = await saveEventChange(async () => "token", "/api/events/42", "PUT", {});

    expectFailureMessage(result, "保存できませんでした");
  });

  it("returns a failure when a successful event update has invalid JSON", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("invalid json")));

    const result = await saveEventChange(async () => "token", "/api/events/42", "PUT", {});

    expectFailureMessage(result, "保存できませんでした");
    if (Result.isFailure(result)) expect(result.error.cause).toBeInstanceOf(SyntaxError);
  });
});

function expectFieldError<T>(
  result: Result.Result<T, Error>,
  fields: readonly string[] | undefined,
  message: string,
) {
  expect(Result.isFailure(result)).toBe(true);
  if (!Result.isFailure(result)) return;
  expect(result.error.message).toBe(message);
  if (fields) {
    expect(result.error).toBeInstanceOf(EventInputError);
    if (result.error instanceof EventInputError) expect(result.error.fields).toEqual(fields);
  } else {
    expect(result.error).not.toBeInstanceOf(EventInputError);
  }
}

describe("event API field errors", () => {
  const draft = {
    name: "Event",
    description: "",
    starts_at: null,
    ends_at: null,
    venue_name: null,
    venue_address: null,
    publication_status: "draft" as const,
  };
  const start = "2027-05-01T01:00:00.000Z";
  const end = "2027-05-01T09:00:00.000Z";

  it.each([
    ["invalid_name", {}, ["name"], "イベント名を1〜200文字で入力してください"],
    ["description_required", {}, ["description"], "公開するイベントには説明が必要です"],
    [
      "event_datetime_required",
      {},
      ["startsAt", "endsAt"],
      "公開するイベントには開催開始・終了日時が必要です",
    ],
    [
      "event_datetime_required",
      { ends_at: end },
      ["startsAt"],
      "公開するイベントには開催開始日時が必要です",
    ],
    [
      "event_datetime_required",
      { starts_at: start },
      ["endsAt"],
      "公開するイベントには開催終了日時が必要です",
    ],
    ["invalid_starts_at", {}, ["startsAt"], "開催開始日時を正しく入力してください"],
    ["invalid_ends_at", {}, ["endsAt"], "開催終了日時を正しく入力してください"],
    ["invalid_event_period", {}, ["endsAt"], "開催終了日時は開始日時より後にしてください"],
    ["invalid_publication_status", {}, ["publicationStatus"], "公開状態を選択してください"],
    ["forbidden", {}, undefined, "管理者権限がありません"],
    ["event_incomplete", {}, undefined, "イベントを作成できません"],
    ["invalid_datetime", {}, undefined, "イベントを作成できません"],
  ])("routes create error %s with %j to %j", async (code, override, fields, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(Response.json({ error: code }, { status: 400 })),
    );

    expectFieldError(
      await createEvent(async () => "token", { ...draft, ...override }),
      fields,
      message,
    );
  });

  it.each([
    [
      "event_datetime_required",
      { ends_at: end },
      ["startsAt"],
      "公開するイベントには開催開始日時が必要です",
    ],
    ["invalid_ends_at", {}, ["endsAt"], "開催終了日時を正しく入力してください"],
    ["invalid_publication_status", {}, ["publicationStatus"], "公開状態を選択してください"],
    ["invalid_description", {}, ["description"], "イベント説明は10,000文字以内で入力してください"],
    ["invalid_venue_name", {}, ["venueName"], "会場名は200文字以内で入力してください"],
    ["invalid_venue_address", {}, ["venueAddress"], "会場住所は200文字以内で入力してください"],
    [
      "ticket_registration_period_required",
      {},
      undefined,
      "公開前に各チケットの受付開始・終了日時を設定してください",
    ],
    ["ticket_types_required", {}, undefined, "公開するには券種を1つ以上追加してください"],
    ["invalid_ticket_name", {}, undefined, "種別名を1〜200文字で入力してください"],
    ["invalid_ticket_type_id", {}, undefined, "保存できませんでした"],
    ["invalid_request", {}, undefined, "保存できませんでした"],
  ])("routes update error %s with %j to %j", async (code, body, fields, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(Response.json({ error: code }, { status: 400 })),
    );

    expectFieldError(
      await saveEventChange(async () => "token", "/api/events/42", "PUT", body),
      fields,
      message,
    );
  });

  it("keeps network failures as form-level errors", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue("offline"));

    expectFieldError(
      await createEvent(async () => "token", draft),
      undefined,
      "通信に失敗しました。接続を確かめて、もう一度お試しください",
    );
  });
});

describe("ticket API field errors", () => {
  it.each([
    ["invalid_ticket_name", ["name"]],
    ["invalid_capacity", ["capacity"]],
    ["capacity_below_reserved_or_invalid_event", ["capacity"]],
    ["invalid_registration_period", ["registrationEndsAt"]],
    ["invalid_registration_datetime", ["registrationStartsAt", "registrationEndsAt"]],
  ])("routes %s to the ticket fields %j", async (code, fields) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(Response.json({ error: code }, { status: 400 })),
    );

    const result = await saveEventChange(async () => "token", "/api/ticket-types/9", "PUT", {});

    expect(Result.isFailure(result)).toBe(true);
    if (Result.isFailure(result)) {
      expect(result.error).toBeInstanceOf(TicketInputError);
      if (result.error instanceof TicketInputError) expect(result.error.fields).toEqual(fields);
    }
  });
});

describe("delete API results", () => {
  it.each([
    ["event", () => deleteEvent(async () => "token", 42), "/api/events/42"],
    ["ticket type", () => deleteTicketType(async () => "token", 7), "/api/ticket-types/7"],
  ])("sends an authorized DELETE for the %s", async (_, run, path) => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);

    const result = await run();

    expect(result).toEqual(Result.succeed(undefined));
    expect(fetchMock).toHaveBeenCalledWith(path, {
      method: "DELETE",
      headers: { Authorization: "Bearer token" },
    });
  });

  it.each([
    ["has_registrations", "申込（取消済みを含む）があるため削除できません"],
    ["event_published", "公開中のイベントは削除できません。下書きに戻してから削除してください"],
    [
      "last_ticket_of_published_event",
      "公開中のイベントの最後のチケット種別は削除できません。下書きに戻してから削除してください",
    ],
    ["not_found", "すでに削除されています。画面を更新してください"],
    ["forbidden", "管理者権限がありません"],
    ["unknown", "削除できませんでした"],
  ])("maps delete error %s to its user-facing message", async (code, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(Response.json({ error: code }, { status: 409 })),
    );

    expectFailureMessage(await deleteEvent(async () => "token", 42), message);
  });

  it("maps delete HTTP errors when the response body is invalid JSON", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("oops", { status: 500 })));

    expectFailureMessage(await deleteTicketType(async () => "token", 7), "削除できませんでした");
  });

  it("returns delete network failures as Result failures", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue("offline"));

    expectFailureMessage(
      await deleteEvent(async () => "token", 42),
      "通信に失敗しました。接続を確かめて、もう一度お試しください",
    );
  });
});
