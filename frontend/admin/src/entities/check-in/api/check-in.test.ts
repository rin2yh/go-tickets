import { afterEach, describe, expect, it, vi } from "vitest";
import { QueryClient } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import { checkInsQueryOptions, resolveCheckInToken, updateCheckIn } from "./check-in";
import { NetworkError } from "../../../shared/lib/network";

const token = async () => "token";

const execute = (q = "") =>
  new QueryClient({ defaultOptions: { queries: { retry: false } } }).fetchQuery(
    checkInsQueryOptions("42", q, 2, token),
  );

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("check-in query", () => {
  it("requests the event attendees with the encoded search", async () => {
    const page = { items: [], total: 0, active: 3, checked_in: 1 };
    const fetchMock = vi.fn(async () => Response.json(page));
    vi.stubGlobal("fetch", fetchMock);

    await expect(execute("Ada & Bob")).resolves.toEqual(page);
    expect(fetchMock).toHaveBeenCalledWith("/api/admin/events/42/check-ins?q=Ada+%26+Bob&page=2", {
      headers: { Authorization: "Bearer token" },
    });
  });

  it("refetches periodically for other devices", () => {
    expect(checkInsQueryOptions("42", "", 1, token).refetchInterval).toBe(15_000);
  });

  it("returns a failure for an unsuccessful response", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 503 })),
    );

    await expect(execute()).rejects.toThrow("受付状況を読み込めません");
  });

  it("surfaces network failures", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network unavailable")));

    await expect(execute()).rejects.toThrow(
      "通信に失敗しました。接続を確かめて、もう一度お試しください",
    );
  });
});

describe("check-in update", () => {
  it.each([
    ["check-in", "PUT", { registration_id: 7, checked_in_at: "2026-12-17 09:00:00" }],
    ["undo", "DELETE", { registration_id: 7, checked_in_at: null }],
  ] as const)("sends %s as %s", async (action, method, body) => {
    const fetchMock = vi.fn(async () => Response.json(body));
    vi.stubGlobal("fetch", fetchMock);

    const result = await updateCheckIn(token, "42", 7, action);

    expect(Result.unwrap(result)).toEqual(body);
    expect(fetchMock).toHaveBeenCalledWith("/api/admin/events/42/registrations/7/check-in", {
      method,
      headers: { Authorization: "Bearer token" },
    });
  });

  it.each([
    [409, { error: "registration_not_active" }, "キャンセル済みの申込は受付できません"],
    [404, { error: "registration_not_found" }, "このイベントの申込が見つかりません"],
    [500, { error: "database_error" }, "受付できませんでした"],
  ])("maps status %i to a message", async (status, body, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json(body, { status })),
    );

    const result = await updateCheckIn(token, "42", 7, "check-in");

    expect(Result.isFailure(result) && result.error.message).toBe(message);
  });

  it("surfaces network failures", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network unavailable")));

    const result = await updateCheckIn(token, "42", 7, "undo");

    expect(Result.isFailure(result) && result.error.message).toBe(
      "通信に失敗しました。接続を確かめて、もう一度お試しください",
    );
  });
});

describe("check-in update by QR", () => {
  it("sends the QR method in the body", async () => {
    const fetchMock = vi.fn(async () =>
      Response.json({ registration_id: 7, checked_in_at: "2026-12-17 09:00:00" }),
    );
    vi.stubGlobal("fetch", fetchMock);

    const result = await updateCheckIn(token, "42", 7, "check-in", "qr");

    expect(Result.unwrap(result)).toEqual({
      registration_id: 7,
      checked_in_at: "2026-12-17 09:00:00",
    });
    expect(fetchMock).toHaveBeenCalledWith("/api/admin/events/42/registrations/7/check-in", {
      method: "PUT",
      headers: { Authorization: "Bearer token", "Content-Type": "application/json" },
      body: JSON.stringify({ method: "qr" }),
    });
  });
});

describe("check-in token resolve", () => {
  it("posts the scanned token and returns the registration", async () => {
    const body = {
      registration_id: 7,
      name: "Ada Lovelace",
      ticket_name: "General",
      checked_in_at: null,
    };
    const fetchMock = vi.fn(async () => Response.json(body));
    vi.stubGlobal("fetch", fetchMock);

    const result = await resolveCheckInToken(token, "42", "GTCI1:abc");

    expect(Result.unwrap(result)).toEqual(body);
    expect(fetchMock).toHaveBeenCalledWith("/api/admin/events/42/check-in-tokens/resolve", {
      method: "POST",
      headers: { Authorization: "Bearer token", "Content-Type": "application/json" },
      body: JSON.stringify({ token: "GTCI1:abc" }),
    });
  });

  it.each([
    [
      404,
      { error: "token_not_found" },
      "QRコードが見つかりません。内容を確かめて読み取り直してください",
    ],
    [409, { error: "token_other_event" }, "別のイベントのQRコードです"],
    [409, { error: "registration_not_active" }, "キャンセル済みの申込は受付できません"],
    [409, { error: "event_ended" }, "終了したイベントは受付できません"],
    [500, { error: "database_error" }, "QRコードを照会できませんでした"],
  ])("maps status %i (%o) to a message", async (status, body, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json(body, { status })),
    );

    const result = await resolveCheckInToken(token, "42", "abc");

    expect(Result.isFailure(result) && result.error.message).toBe(message);
  });

  it("fails when the registration id is missing", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ name: "Ada Lovelace", ticket_name: "General" })),
    );

    const result = await resolveCheckInToken(token, "42", "abc");

    expect(Result.isFailure(result) && result.error.message).toBe("QRコードを照会できませんでした");
  });

  it("wraps network failures so the screen can offer name search, keeping the cause", async () => {
    const failure = new TypeError("Failed to fetch");
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(failure));

    const result = await resolveCheckInToken(token, "42", "abc");

    expect(Result.isFailure(result) && result.error).toBeInstanceOf(NetworkError);
    expect(Result.isFailure(result) && result.error.cause).toBe(failure);
  });
});

const notJson = (status: number) => async () => new Response("<html>", { status });

describe("check-in responses that are not JSON", () => {
  it("fails to load attendees with the load message", async () => {
    vi.stubGlobal("fetch", vi.fn(notJson(200)));

    await expect(execute()).rejects.toThrow("受付状況を読み込めません");
  });

  it.each([
    [200, "check-in", "受付できませんでした"],
    [500, "check-in", "受付できませんでした"],
    [500, "undo", "受付を取り消せませんでした"],
  ] as const)("fails a %i %s update with the action message", async (status, action, message) => {
    vi.stubGlobal("fetch", vi.fn(notJson(status)));

    const result = await updateCheckIn(token, "42", 7, action);

    expect(Result.isFailure(result) && result.error.message).toBe(message);
  });

  it.each([200, 500])("fails a %i resolve with the resolve message", async (status) => {
    vi.stubGlobal("fetch", vi.fn(notJson(status)));

    const result = await resolveCheckInToken(token, "42", "abc");

    expect(Result.isFailure(result) && result.error.message).toBe("QRコードを照会できませんでした");
  });
});
