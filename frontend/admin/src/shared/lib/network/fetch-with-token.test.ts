import { afterEach, describe, expect, it, vi } from "vitest";
import { Result } from "@praha/byethrow";
import { fetchWithToken } from "./fetch-with-token";
import { NetworkError } from "./network-error";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("fetchWithToken", () => {
  it("Clerk のトークンを Authorization に付け、ほかのヘッダと設定はそのまま渡す", async () => {
    const response = new Response(null, { status: 204 });
    const fetchMock = vi.fn().mockResolvedValue(response);
    vi.stubGlobal("fetch", fetchMock);

    const result = await fetchWithToken(async () => "token", "保存できません", "/api/profile", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });

    expect(result).toEqual(Result.succeed(response));
    expect(fetchMock).toHaveBeenCalledWith("/api/profile", {
      method: "PUT",
      headers: { "Content-Type": "application/json", Authorization: "Bearer token" },
      body: "{}",
    });
  });

  it("トークンが無いときは要求を送らず、再読み込みを促す", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);

    const result = await fetchWithToken(async () => null, "保存できません", "/api/profile");

    expect(result).toEqual(
      Result.fail(new Error("保存できません。ページを再読み込みしてください。")),
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("トークンを取れないときは操作の文言で失敗し、元のエラーを cause に残す", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const tokenError = new Error("token unavailable");

    const result = await fetchWithToken(
      async () => {
        throw tokenError;
      },
      "保存できません",
      "/api/profile",
    );

    expect(Result.isFailure(result) && result.error.message).toBe("保存できません");
    expect(Result.isFailure(result) && result.error.cause).toBe(tokenError);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("応答が得られないときは NetworkError にする", async () => {
    const fetchError = new TypeError("Failed to fetch");
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(fetchError));

    const result = await fetchWithToken(async () => "token", "保存できません", "/api/profile");

    expect(Result.isFailure(result) && result.error).toBeInstanceOf(NetworkError);
    expect(Result.isFailure(result) && result.error.cause).toBe(fetchError);
  });
});
