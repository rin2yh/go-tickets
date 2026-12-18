import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { encode } from "uqr";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { MyRegistrations } from "./my-registrations";

vi.mock("@clerk/react", () => ({
  useAuth: () => ({ getToken: async () => "token", userId: "user_1" }),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// jsdom での role の照会は、ファイルで最初の 1 回だけが重い（要素の見え方を getComputedStyle で初めて
// 調べるため、高負荷では 1 回で 1〜2 秒かかる）。どのテストが最初になってもその時間を負わないよう、
// テストの外で先に一度払っておく。テストの timeout を延ばす代わりではなく、各テストの時間は変えない。
beforeAll(() => {
  render(<button type="button">準備</button>);
  screen.getByRole("button", { name: "準備" });
  cleanup();
});

function renderList() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={queryClient}>
      <MyRegistrations />
    </QueryClientProvider>,
  );
  return { ...view, queryClient };
}

describe("自分の申込一覧", () => {
  it("キャンセル後の履歴再取得に失敗しても古い申込を操作できず、再試行で同期する", async () => {
    let historyRequests = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (input === "/api/registrations" && !init?.method) {
          historyRequests += 1;
          if (historyRequests === 2) throw new TypeError("refresh unavailable");
          return Response.json([
            {
              ticket_type_id: 7,
              event_name: "Event",
              ticket_name: "General",
              status: historyRequests === 1 ? "active" : "cancelled",
            },
          ]);
        }
        if (input === "/api/registrations/cancel" && init?.method === "POST")
          return Response.json({ status: "cancelled" });
        throw new Error(`Unexpected request: ${input}`);
      }),
    );

    renderList();

    // このテストでは要素を文字とタグで探し、role では探さない。ファイルで最初の role の照会は、
    // 各要素の見え方（getComputedStyle）を初めて調べるため、高負荷では 1 回で 1〜2 秒かかり、
    // 一連の流れが 5 秒の時間切れに近づく。ボタンの role での確かめは、同じファイルのほかのテストに残す。
    await screen.findByText("Event / General");
    fireEvent.click(screen.getByText("キャンセル", { selector: "button" }));

    expect(
      await screen.findByText("通信に失敗しました。接続を確かめて、もう一度お試しください"),
    ).toBeTruthy();
    expect(screen.queryByText("キャンセル", { selector: "button" })).toBeNull();
    expect(screen.queryByText("Event / General")).toBeNull();
    expect(
      screen.getByText("キャンセルしました。状態を更新できませんでした。再試行してください。"),
    ).toBeTruthy();

    fireEvent.click(screen.getByText("再試行", { selector: "button" }));
    expect(await screen.findByText("キャンセル済み")).toBeTruthy();
    expect(screen.queryByText(/状態を更新できませんでした/)).toBeNull();
    expect(historyRequests).toBe(3);
  });

  it("履歴の初回取得に失敗したとき空一覧を出さず、再試行後に空状態を表示する", async () => {
    let historyRequests = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        historyRequests += 1;
        if (historyRequests === 1) throw new TypeError("history unavailable");
        return Response.json([]);
      }),
    );

    renderList();

    expect(
      await screen.findByText("通信に失敗しました。接続を確かめて、もう一度お試しください"),
    ).toBeTruthy();
    expect(screen.queryByText("history unavailable")).toBeNull();
    expect(screen.queryByText("申込済みのチケットはありません。")).toBeNull();
    // 前のテストと同じく、ボタンは文字とタグで探す（role の照会の立ち上がりの重さを避ける）。
    fireEvent.click(screen.getByText("再試行", { selector: "button" }));
    expect(await screen.findByText("申込済みのチケットはありません。")).toBeTruthy();
    expect(historyRequests).toBe(2);
  });
});

interface Registration {
  ticket_type_id: number;
  status: "active" | "cancelled";
}

const qrImage = () => screen.findByRole("img", { name: "Event / Ticket 7の受付用QRコード" });

function stubApi({
  registrations,
  checkIn,
}: {
  registrations: () => Registration[];
  checkIn: (ticketTypeId: number) => Response;
}) {
  const checkInRequests: number[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (input === "/api/registrations" && !init?.method)
        return Response.json(
          registrations().map((item) => ({
            ...item,
            event_name: "Event",
            ticket_name: `Ticket ${item.ticket_type_id}`,
          })),
        );
      if (input === "/api/registrations/cancel" && init?.method === "POST")
        return Response.json({ status: "cancelled" });
      if (input === "/api/check-in-token" && init?.method === "POST") {
        const body: { ticket_type_id: number } = JSON.parse(String(init.body));
        checkInRequests.push(body.ticket_type_id);
        return checkIn(body.ticket_type_id);
      }
      throw new Error(`Unexpected request: ${input}`);
    }),
  );
  return checkInRequests;
}

describe("受付用QR", () => {
  it("有効な申込の行だけに表示ボタンを置き、QRと手入力用コードを展開する", async () => {
    const checkInRequests = stubApi({
      registrations: () => [
        { ticket_type_id: 7, status: "active" },
        { ticket_type_id: 8, status: "cancelled" },
      ],
      checkIn: () => Response.json({ token: "tok-abc" }),
    });

    renderList();

    const open = await screen.findByRole("button", { name: "Event / Ticket 7の受付用QRを表示" });
    expect(screen.getAllByRole("button", { name: /受付用QR/ })).toHaveLength(1);
    expect(open.getAttribute("aria-expanded")).toBe("false");

    fireEvent.click(open);

    const svg = await qrImage();
    const { size, data } = encode("GTCI1:tok-abc", { ecc: "M", border: 2 });
    expect(svg.getAttribute("viewBox")).toBe(`0 0 ${size} ${size}`);
    expect(svg.querySelectorAll("rect")).toHaveLength(1 + data.flat().filter(Boolean).length);
    expect(screen.getByText("tok-abc").tagName).toBe("CODE");
    expect(checkInRequests).toEqual([7]);

    const close = screen.getByRole("button", { name: "Event / Ticket 7の受付用QRを閉じる" });
    expect(close.getAttribute("aria-expanded")).toBe("true");
    expect(close.getAttribute("aria-controls")).toBe(svg.closest("[id]")?.id);
    fireEvent.click(close);
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("キャンセルすると行のQRが消え、表示ボタンもなくなる", async () => {
    let cancelled = false;
    const checkInRequests = stubApi({
      registrations: () => [{ ticket_type_id: 7, status: cancelled ? "cancelled" : "active" }],
      checkIn: () => Response.json({ token: "tok-abc" }),
    });

    const { queryClient } = renderList();
    fireEvent.click(
      await screen.findByRole("button", { name: "Event / Ticket 7の受付用QRを表示" }),
    );
    await qrImage();

    cancelled = true;
    fireEvent.click(screen.getByRole("button", { name: "キャンセル" }));

    expect(await screen.findByText("キャンセル済み")).toBeTruthy();
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.queryByText("tok-abc")).toBeNull();
    expect(screen.queryByRole("button", { name: /受付用QR/ })).toBeNull();
    expect(queryClient.getQueryData(["check-in-token", "user_1", 7])).toBeUndefined();
    expect(checkInRequests).toEqual([7]);
  });

  it.each([
    [
      "終了済み",
      () => Response.json({ error: "event_ended" }, { status: 409 }),
      "イベントは終了したため、QRコードを表示できません。",
    ],
    [
      "申込なし",
      () => Response.json({ error: "registration_not_found" }, { status: 404 }),
      "有効な申込が見つからないため、QRコードを表示できません。",
    ],
    [
      "発行停止中",
      () => new Response("unavailable", { status: 503 }),
      "現在QRコードを発行できません。しばらくしてから再度お試しください。",
    ],
  ])("取得に失敗したら理由を示し、QRは出さない（%s）", async (_, checkIn, message) => {
    stubApi({ registrations: () => [{ ticket_type_id: 7, status: "active" }], checkIn });

    renderList();
    fireEvent.click(
      await screen.findByRole("button", { name: "Event / Ticket 7の受付用QRを表示" }),
    );

    expect(await screen.findByText(message)).toBeTruthy();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("開き直したとき別のトークンが返れば新しい方を表示する", async () => {
    let issued = 0;
    const checkInRequests = stubApi({
      registrations: () => [{ ticket_type_id: 7, status: "active" }],
      checkIn: () => {
        issued += 1;
        return Response.json({ token: `tok-${issued}` });
      },
    });

    renderList();
    fireEvent.click(
      await screen.findByRole("button", { name: "Event / Ticket 7の受付用QRを表示" }),
    );
    expect(await screen.findByText("tok-1")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Event / Ticket 7の受付用QRを閉じる" }));
    fireEvent.click(screen.getByRole("button", { name: "Event / Ticket 7の受付用QRを表示" }));

    expect(await screen.findByText("tok-2")).toBeTruthy();
    expect(screen.queryByText("tok-1")).toBeNull();
    expect(checkInRequests).toEqual([7, 7]);
  });

  it("受付済みの申込はキャンセルボタンを無効にし、理由を示す", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json([
          {
            ticket_type_id: 7,
            event_name: "Event",
            ticket_name: "General",
            status: "active",
            checked_in_at: "2026-12-18 10:00:00",
          },
        ]),
      ),
    );

    renderList();

    const cancel = await screen.findByRole("button", { name: "キャンセル" });
    expect(cancel.hasAttribute("disabled")).toBe(true);
    const describedBy = cancel.getAttribute("aria-describedby");
    expect(describedBy && document.getElementById(describedBy)?.textContent).toBe(
      "受付済みのためキャンセルできません",
    );
  });

  it("キャンセルの競合で返ったエラーは一覧全体に向けて示す", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (input === "/api/registrations" && !init?.method)
          return Response.json([
            {
              ticket_type_id: 7,
              event_name: "Event",
              ticket_name: "General",
              status: "active",
              checked_in_at: null,
            },
          ]);
        if (input === "/api/registrations/cancel")
          return Response.json({ error: "checked_in" }, { status: 409 });
        throw new Error(`Unexpected request: ${input}`);
      }),
    );

    renderList();

    const cancel = await screen.findByRole("button", { name: "キャンセル" });
    expect(cancel.getAttribute("aria-describedby")).toBeNull();
    fireEvent.click(cancel);

    expect((await screen.findByRole("alert")).textContent).toContain(
      "受付済みのためキャンセルできません。",
    );
  });
});
