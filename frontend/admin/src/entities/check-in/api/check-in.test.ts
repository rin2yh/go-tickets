import { afterEach, describe, expect, it, vi } from "vitest";
import { QueryClient } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import { buildCheckInsQueryOptions, updateCheckIn } from "./check-in";

const token = async () => "token";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("check-in query", () => {
  const execute = (q = "") =>
    new QueryClient({ defaultOptions: { queries: { retry: false } } }).fetchQuery(
      buildCheckInsQueryOptions("42", q, 2, token),
    );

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
    expect(buildCheckInsQueryOptions("42", "", 1, token).refetchInterval).toBe(15_000);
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

    await expect(execute()).rejects.toThrow("network unavailable");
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

    expect(Result.isFailure(result) && result.error.message).toBe("network unavailable");
  });
});
