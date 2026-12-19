import { afterEach, describe, expect, it, vi } from "vitest";
import { Result } from "@praha/byethrow";
import { fetchCheckInToken } from "./check-in-token";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("fetchCheckInToken", () => {
  it("券種を送って受付トークンを返す", async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({ token: "check-in-token" }));
    vi.stubGlobal("fetch", fetchMock);

    const result = await fetchCheckInToken(async () => "token", 7);

    expect(result).toEqual(Result.succeed("check-in-token"));
    expect(fetchMock).toHaveBeenCalledWith("/api/check-in-token", {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer token" },
      body: JSON.stringify({ ticket_type_id: 7 }),
    });
  });

  it.each([
    {
      name: "トークンを取れない",
      getToken: async () => {
        throw new Error("token unavailable");
      },
      response: Response.json({}),
      message: "QRコードを表示できません",
    },
    {
      name: "サインインが切れている",
      getToken: async () => null,
      response: Response.json({}),
      message: "QRコードを表示できません。ページを再読み込みしてください。",
    },
    {
      name: "応答の JSON を読めない",
      getToken: async () => "token",
      response: new Response("invalid JSON"),
      message: "QRコードを表示できません",
    },
    {
      name: "応答にトークンが無い",
      getToken: async () => "token",
      response: Response.json({}),
      message: "QRコードを表示できません。もう一度お試しください。",
    },
    {
      name: "申込が無い",
      getToken: async () => "token",
      response: Response.json({ error: "registration_not_found" }, { status: 404 }),
      message: "有効な申込が見つからないため、QRコードを表示できません。",
    },
    {
      name: "受付トークンを発行できない",
      getToken: async () => "token",
      response: new Response("invalid JSON", { status: 503 }),
      message: "現在QRコードを発行できません。しばらくしてから再度お試しください。",
    },
  ])("$name ときは「$message」を返す", async ({ getToken, response, message }) => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(response));

    const result = await fetchCheckInToken(getToken, 7);

    expect(Result.isFailure(result) && result.error.message).toBe(message);
  });
});
