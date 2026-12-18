import { cleanup, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Markdown, PublicEventDetail } from "./public-event-detail";
import { queryClient } from "../../../shared/lib/query";

vi.mock("@clerk/react", () => ({
  ClerkProvider: ({ children }: { children: ReactNode }) => children,
  SignInButton: ({ children }: { children: ReactNode }) => children,
  useAuth: () => ({ isLoaded: true, isSignedIn: false, userId: null, getToken: vi.fn() }),
}));

const baseEvent = {
  id: 381,
  name: "Go Conference",
  description:
    "## 概要\n\nWelcome **everyone**\n\n- 発表\n- 懇親会\n\n[公式サイト](https://example.com)",
  starts_at: "2026-11-01T01:00:00Z",
  ends_at: "2026-11-01T03:00:00Z",
  venue_name: "Hall A",
  venue_address: "Tokyo & Japan",
  publication_status: "published",
  ticket_types: [
    {
      id: 1,
      name: "一般",
      capacity: 100,
      reserved: 3,
      registration_starts_at: "2000-01-01T00:00:00Z",
      registration_ends_at: "2999-01-01T00:00:00Z",
    },
    {
      id: 2,
      name: "学生",
      capacity: 5,
      reserved: 5,
      registration_starts_at: "2000-01-01T00:00:00Z",
      registration_ends_at: "2999-01-01T00:00:00Z",
    },
  ],
};

function stubEvent(event: object) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    if (input === "/api/auth/config") return Response.json({ publishableKey: "pk_test" });
    return Response.json(event);
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

beforeEach(() => {
  window.history.replaceState({}, "", "/events/381");
});

afterEach(() => {
  cleanup();
  queryClient.clear();
  vi.unstubAllGlobals();
});

describe("イベント詳細", () => {
  it("生の HTML や危険なリンクを描画しない", () => {
    const markup = '<img src=x onerror="alert(1)">';
    render(<Markdown text={`${markup}\n\n[unsafe](javascript:alert(1))`} />);

    expect(screen.getByText(markup)).toBeTruthy();
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.getByText("unsafe").closest("a")?.getAttribute("href")).not.toMatch(
      /^javascript:/i,
    );
  });

  it("タイトル、開催日時・会場、チケット、説明の順に表示する", async () => {
    stubEvent(baseEvent);

    render(<PublicEventDetail />);

    // このテストは並び順を確かめるもので、要素は軽い照会（タグと文字）で探す。ページ全体を role で探すと
    // 1 回の照会が重く（高負荷で 400ms ほど）、ファイルの最初のテストでは 5 秒の時間切れになることがある。
    const title = await screen.findByText("Go Conference", { selector: "h1" });
    const schedule = screen.getByText("2026年11月1日(日) 10:00〜12:00");
    const venue = screen.getByText("Hall A");
    const tickets = screen.getByText("チケット", { selector: "h2" });
    const description = screen.getByText("イベント説明", { selector: "h2" });
    const order = [title, schedule, venue, tickets, description];
    for (let i = 1; i < order.length; i++) {
      expect(
        order[i - 1]!.compareDocumentPosition(order[i]!) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    expect(
      screen.getByText("Google マップで見る", { selector: "a" }).getAttribute("href"),
    ).toContain("Tokyo%20%26%20Japan");
    expect(screen.getAllByText("Hall A")).toHaveLength(1);
  });

  it("Markdown の見出し・強調・リスト・リンクを描画する", async () => {
    stubEvent(baseEvent);

    render(<PublicEventDetail />);

    expect(await screen.findByRole("heading", { level: 2, name: "概要" })).toBeTruthy();
    expect(screen.getByText("everyone").tagName).toBe("STRONG");
    expect(screen.getAllByRole("listitem").map((item) => item.textContent)).toContain("懇親会");
    expect(screen.getByRole("link", { name: "公式サイト" }).getAttribute("href")).toBe(
      "https://example.com",
    );
  });

  it("券種ごとに受付状態・残席・申込導線を一行にまとめる", async () => {
    stubEvent({ ...baseEvent, starts_at: "2999-11-01T01:00:00Z", ends_at: "2999-11-01T03:00:00Z" });

    render(<PublicEventDetail />);

    await screen.findByText("受付中");
    const general = screen.getByText("一般").closest("li");
    const student = screen.getByText("学生").closest("li");
    expect(general && student).toBeTruthy();
    expect(within(general!).getByText("受付中")).toBeTruthy();
    expect(within(general!).getByText("残席 97")).toBeTruthy();
    expect(
      within(general!).getByRole("button", { name: "一般をログインして申し込む" }),
    ).toBeTruthy();
    expect(within(student!).getByText("満席")).toBeTruthy();
    expect(within(student!).getByText("残席 0")).toBeTruthy();
    // 満席でもボタンは消さずに無効にし、理由の文を添える。
    const studentButton = within(student!).getByRole("button", { name: "学生を申し込む" });
    expect(studentButton.hasAttribute("disabled")).toBe(true);
    expect(within(student!).getByText("満席のため申し込めません")).toBeTruthy();
  });

  it("開催日時・会場・説明が未登録なら項目ごと省略する", async () => {
    stubEvent({
      ...baseEvent,
      description: "",
      starts_at: null,
      ends_at: null,
      venue_name: null,
      venue_address: null,
      ticket_types: [],
    });

    render(<PublicEventDetail />);

    expect(await screen.findByRole("heading", { name: "Go Conference" })).toBeTruthy();
    expect(screen.queryByText("開催日時")).toBeNull();
    expect(screen.queryByText("会場")).toBeNull();
    expect(screen.queryByRole("heading", { name: "イベント説明" })).toBeNull();
    expect(screen.getByText("申込可能なチケットはありません。")).toBeTruthy();
  });

  it("URL にイベント ID がなければ取得せずに案内する", () => {
    window.history.replaceState({}, "", "/events/invalid");
    const fetchMock = stubEvent(baseEvent);

    render(<PublicEventDetail />);

    expect(screen.getByText("イベントが見つかりません。")).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalledWith("/api/events/0", expect.anything());
  });

  it("イベントが 404 なら見つからない旨と再試行を表示する", async () => {
    window.history.replaceState({}, "", "/events/382");
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 404 })),
    );

    render(<PublicEventDetail />);

    expect(await screen.findByText("イベントが見つかりません。")).toBeTruthy();
    expect(screen.getByRole("button", { name: "再試行" })).toBeTruthy();
  });
});
