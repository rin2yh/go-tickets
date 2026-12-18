// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderEventPage } from "../../../test/event-page";

const jsqr = vi.hoisted(() => ({ decode: vi.fn() }));
vi.mock("jsqr", () => ({ default: jsqr.decode }));

const events = [
  { id: 42, name: "Go Conference", starts_at: null, publication_status: "published" },
];
const attendees = { items: [], total: 0, active: 0, checked_in: 0 };

function resolved(checkedInAt: string | null = null) {
  return {
    registration_id: 7,
    name: "Ada Lovelace",
    ticket_name: "General",
    checked_in_at: checkedInAt,
  };
}

function stubApi(handler: (url: string, init?: RequestInit) => Response | Promise<Response>) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url === "/api/admin/events") return Response.json(events);
    if (url.startsWith("/api/admin/events/42/check-ins")) return Response.json(attendees);
    return handler(url, init);
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function stubCamera(getUserMedia: () => Promise<EventTarget>) {
  Object.defineProperty(navigator, "mediaDevices", {
    configurable: true,
    value: { getUserMedia: vi.fn(getUserMedia) },
  });
  vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
}

function fakeStream() {
  const track = { stop: vi.fn() };
  const stream = new EventTarget();
  return { track, stream: Object.assign(stream, { getTracks: () => [track] }) };
}

function stubBarcodeDetector(rawValue: string) {
  const detect = vi.fn(async () => [{ rawValue }]);
  vi.stubGlobal(
    "BarcodeDetector",
    class {
      detect = detect;
    },
  );
  return detect;
}

function stubJsqrFrame(data: string) {
  Object.defineProperty(HTMLVideoElement.prototype, "videoWidth", {
    configurable: true,
    get: () => 2,
  });
  Object.defineProperty(HTMLVideoElement.prototype, "videoHeight", {
    configurable: true,
    get: () => 2,
  });
  const pixels = new Uint8ClampedArray(16);
  const context = { drawImage: vi.fn(), getImageData: vi.fn(() => ({ data: pixels })) };
  Object.defineProperty(HTMLCanvasElement.prototype, "getContext", {
    configurable: true,
    value: () => context,
  });
  jsqr.decode.mockReturnValue({ data });
  return pixels;
}

const getContext = Object.getOwnPropertyDescriptor(HTMLCanvasElement.prototype, "getContext");

afterEach(() => {
  if (getContext) Object.defineProperty(HTMLCanvasElement.prototype, "getContext", getContext);
  Reflect.deleteProperty(navigator, "mediaDevices");
  Reflect.deleteProperty(HTMLVideoElement.prototype, "videoWidth");
  Reflect.deleteProperty(HTMLVideoElement.prototype, "videoHeight");
});

async function openQrMode() {
  await renderEventPage("/check-in?event=42");
  fireEvent.click(await screen.findByRole("button", { name: "QRで受付" }));
}

function enterToken(value: string) {
  fireEvent.change(screen.getByRole("textbox", { name: "QRコードの内容" }), {
    target: { value },
  });
  fireEvent.click(screen.getByRole("button", { name: "照会" }));
}

function resolveCalls(fetchMock: ReturnType<typeof stubApi>) {
  return fetchMock.mock.calls.filter(([input]) => String(input).endsWith("/resolve"));
}

describe("QRで受付", () => {
  // 描画・カメラの読み取り間隔（実時間 250ms）・照会・確定まで通す流れで、ファイルの最初のテストでもある。
  // 単独なら 1 秒もかからないが、全件を並列に流すと高負荷で 5 秒を超えることがあるため、この1件だけ延ばす。
  it("BarcodeDetector で読み取り、確認してから受付を確定する", { timeout: 15_000 }, async () => {
    const { track, stream } = fakeStream();
    stubCamera(async () => stream);
    const detect = stubBarcodeDetector("GTCI1:xxx");
    const fetchMock = stubApi((url, init) =>
      init?.method === "PUT"
        ? Response.json({ registration_id: 7, checked_in_at: "2026-12-17 00:30:00" })
        : Response.json(resolved()),
    );

    await openQrMode();
    expect(screen.getByRole("button", { name: "QRで受付" }).getAttribute("aria-pressed")).toBe(
      "true",
    );
    fireEvent.click(screen.getByRole("button", { name: "カメラで読み取る" }));

    const panel = await screen.findByRole("region", { name: "照合" });
    expect(within(panel).getByText("Ada Lovelace")).toBeTruthy();
    expect(within(panel).getByText("General")).toBeTruthy();
    expect(detect).toHaveBeenCalled();
    expect(track.stop).toHaveBeenCalled();
    expect(resolveCalls(fetchMock)[0]).toEqual([
      "/api/admin/events/42/check-in-tokens/resolve",
      {
        method: "POST",
        headers: { Authorization: "Bearer token", "Content-Type": "application/json" },
        body: JSON.stringify({ token: "GTCI1:xxx" }),
      },
    ]);
    expect(fetchMock.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);

    fireEvent.click(within(panel).getByRole("button", { name: "受付を確定" }));

    expect((await screen.findByRole("status")).textContent).toContain(
      "受付しました（2026/12/17 9:30）",
    );
    expect(fetchMock).toHaveBeenCalledWith("/api/admin/events/42/registrations/7/check-in", {
      method: "PUT",
      headers: { Authorization: "Bearer token", "Content-Type": "application/json" },
      body: JSON.stringify({ method: "qr" }),
    });
    expect(within(panel).queryByRole("button", { name: "受付を確定" })).toBeNull();
  });

  it("BarcodeDetector がなければ jsQR で読み取る", async () => {
    const { stream } = fakeStream();
    stubCamera(async () => stream);
    const pixels = stubJsqrFrame("GTCI1:yyy");
    const fetchMock = stubApi(() => Response.json(resolved()));

    await openQrMode();
    expect("BarcodeDetector" in window).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "カメラで読み取る" }));

    expect(await screen.findByRole("region", { name: "照合" })).toBeTruthy();
    expect(jsqr.decode).toHaveBeenCalledWith(pixels, 2, 2);
    expect(resolveCalls(fetchMock)[0]?.[1]?.body).toBe(JSON.stringify({ token: "GTCI1:yyy" }));
  });

  it("BarcodeDetector が QR に対応していなければ jsQR で読み取る", async () => {
    const { stream } = fakeStream();
    stubCamera(async () => stream);
    const detect = vi.fn(async () => []);
    vi.stubGlobal(
      "BarcodeDetector",
      class {
        static getSupportedFormats = async () => ["ean_13"];
        detect = detect;
      },
    );
    const pixels = stubJsqrFrame("GTCI1:yyy");
    stubApi(() => Response.json(resolved()));

    await openQrMode();
    fireEvent.click(screen.getByRole("button", { name: "カメラで読み取る" }));

    expect(await screen.findByRole("region", { name: "照合" })).toBeTruthy();
    expect(jsqr.decode).toHaveBeenCalledWith(pixels, 2, 2);
    expect(detect).not.toHaveBeenCalled();
  });

  it("Detector の生成が throw したら手入力の案内が出て track.stop が呼ばれる", async () => {
    const { track, stream } = fakeStream();
    stubCamera(async () => stream);
    vi.stubGlobal(
      "BarcodeDetector",
      vi.fn(function BarcodeDetector() {
        throw new TypeError("unsupported");
      }),
    );
    stubApi(() => Response.json(resolved()));

    await openQrMode();
    fireEvent.click(screen.getByRole("button", { name: "カメラで読み取る" }));

    expect((await screen.findByRole("alert")).textContent).toBe(
      "QRコードの読み取りを開始できません。QRコードの内容を下の欄に手入力するか、外付けリーダーで読み取ってください。",
    );
    expect(track.stop).toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "カメラで読み取る" })).toBeTruthy();
    expect(screen.queryByText("カメラを起動しています。")).toBeNull();
  });

  it("カメラの権限が拒否されたら手入力へ誘導する", async () => {
    stubCamera(async () => {
      throw new DOMException("denied", "NotAllowedError");
    });
    const fetchMock = stubApi(() => Response.json(resolved()));

    await openQrMode();
    fireEvent.click(screen.getByRole("button", { name: "カメラで読み取る" }));

    expect((await screen.findByRole("alert")).textContent).toBe(
      "カメラの使用が許可されていません。QRコードの内容を下の欄に手入力するか、外付けリーダーで読み取ってください。",
    );
    expect(screen.getByRole("button", { name: "カメラで読み取る" })).toBeTruthy();

    enterToken(" GTCI1:manual ");

    expect(await screen.findByRole("region", { name: "照合" })).toBeTruthy();
    expect(resolveCalls(fetchMock)[0]?.[1]?.body).toBe(JSON.stringify({ token: "GTCI1:manual" }));
  });

  it("カメラに対応していなければ手入力へ誘導する", async () => {
    stubApi(() => Response.json(resolved()));

    await openQrMode();
    fireEvent.click(screen.getByRole("button", { name: "カメラで読み取る" }));

    expect((await screen.findByRole("alert")).textContent).toContain(
      "このブラウザではカメラを使えません。",
    );
  });

  it.each([
    [404, "token_not_found", "QRコードが見つかりません。内容を確かめて読み取り直してください"],
    [409, "token_other_event", "別のイベントのQRコードです"],
    [409, "registration_not_active", "キャンセル済みの申込は受付できません"],
    [409, "event_ended", "終了したイベントは受付できません"],
  ])("照会が %i %s なら理由を表示する", async (status, error, message) => {
    stubApi(() => Response.json({ error }, { status }));

    await openQrMode();
    enterToken("GTCI1:bad");

    expect((await screen.findByRole("alert")).textContent).toBe(message);
    expect(screen.queryByRole("region", { name: "照合" })).toBeNull();
  });

  it("受付済みの QR を読み直すと受付時刻を表示し、確定させない", async () => {
    stubApi(() => Response.json(resolved("2026-12-17 00:30:00")));

    await openQrMode();
    enterToken("GTCI1:xxx");

    const panel = await screen.findByRole("region", { name: "照合" });
    expect(within(panel).getByText("受付済み（2026/12/17 9:30）")).toBeTruthy();
    expect(within(panel).queryByRole("button", { name: "受付を確定" })).toBeNull();

    fireEvent.click(within(panel).getByRole("button", { name: "次を読み取る" }));

    await waitFor(() => expect(screen.queryByRole("region", { name: "照合" })).toBeNull());
    expect(document.activeElement).toBe(screen.getByRole("textbox", { name: "QRコードの内容" }));
  });

  it("受付の確定に失敗したら理由を表示する", async () => {
    stubApi((url, init) =>
      init?.method === "PUT"
        ? Response.json({ error: "registration_not_active" }, { status: 409 })
        : Response.json(resolved()),
    );

    await openQrMode();
    enterToken("GTCI1:xxx");
    fireEvent.click(await screen.findByRole("button", { name: "受付を確定" }));

    expect((await screen.findByRole("alert")).textContent).toBe(
      "キャンセル済みの申込は受付できません",
    );
  });

  it("通信できなければ名前検索への切り替えを案内する", async () => {
    stubApi(() => {
      throw new TypeError("Failed to fetch");
    });

    await openQrMode();
    enterToken("GTCI1:xxx");

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("通信できません。名前検索に切り替えて受付してください。");
    fireEvent.click(within(alert).getByRole("button", { name: "名前検索に切り替える" }));

    await waitFor(() =>
      expect(screen.getByRole("button", { name: "名前で検索" }).getAttribute("aria-pressed")).toBe(
        "true",
      ),
    );
    expect(screen.getByRole("searchbox", { name: "参加者名" })).toBeTruthy();
  });
});
