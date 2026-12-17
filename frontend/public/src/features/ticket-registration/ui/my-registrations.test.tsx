import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MyRegistrations } from "./my-registrations";

vi.mock("@clerk/react", () => ({
  useAuth: () => ({ getToken: async () => "token", userId: "user_1" }),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderList() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={queryClient}>
      <MyRegistrations />
    </QueryClientProvider>,
  );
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

    fireEvent.click(await screen.findByRole("button", { name: "キャンセル" }));

    expect(await screen.findByText("refresh unavailable")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "キャンセル" })).toBeNull();
    expect(screen.queryByText("Event / General")).toBeNull();
    expect(
      screen.getByText("キャンセルしました。状態を更新できませんでした。再試行してください。"),
    ).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "再試行" }));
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

    expect(await screen.findByText("history unavailable")).toBeTruthy();
    expect(screen.queryByText("申込済みのチケットはありません。")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "再試行" }));
    expect(await screen.findByText("申込済みのチケットはありません。")).toBeTruthy();
    expect(historyRequests).toBe(2);
  });
});
