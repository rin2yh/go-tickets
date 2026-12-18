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
    ["invalid_name", "イベント名は200文字以内で入力してください"],
    ["unknown", "イベントを作成できません"],
  ])("maps create error %s to its user-facing message", async (code, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(Response.json({ error: code }, { status: 400 })),
    );

    const result = await createEvent(async () => null, {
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

    const result = await createEvent(async () => null, {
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

    const result = await createEvent(async () => null, {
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

    expectFailureMessage(result, "network unavailable");
  });

  it("returns an HTTP failure when loading the event list", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 503 })));

    const result = await fetchEvents(async () => null);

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

    const result = await saveEventChange(async () => null, "/api/events/42", "PUT", {});

    expectFailureMessage(result, message);
  });

  it("maps update HTTP errors when the response body is invalid JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response("invalid json", { status: 400 })),
    );

    const result = await saveEventChange(async () => null, "/api/events/42", "PUT", {});

    expectFailureMessage(result, "保存できませんでした");
  });

  it("returns a failure when a successful event update has invalid JSON", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("invalid json")));

    const result = await saveEventChange(async () => "token", "/api/events/42", "PUT", {});

    expect(Result.isFailure(result)).toBe(true);
    if (Result.isFailure(result)) expect(result.error).toBeInstanceOf(SyntaxError);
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

    expectFailureMessage(await deleteEvent(async () => null, 42), message);
  });

  it("maps delete HTTP errors when the response body is invalid JSON", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("oops", { status: 500 })));

    expectFailureMessage(await deleteTicketType(async () => null, 7), "削除できませんでした");
  });

  it("returns delete network failures as Result failures", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue("offline"));

    expectFailureMessage(await deleteEvent(async () => null, 42), "削除できませんでした");
  });
});
