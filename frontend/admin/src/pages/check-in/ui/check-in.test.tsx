// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderEventPage } from "../../../test/event-page";

const events = [
  { id: 42, name: "Go Conference", starts_at: null, publication_status: "published" },
  { id: 43, name: "Go Meetup", starts_at: null, publication_status: "draft" },
];

function attendees(checkedInAt: string | null) {
  return {
    items: [
      {
        registration_id: 7,
        name: "Ada Lovelace",
        ticket_type_id: 1,
        ticket_name: "General",
        checked_in_at: checkedInAt,
      },
    ],
    total: 1,
    active: 2,
    checked_in: checkedInAt ? 1 : 0,
  };
}

function stubApi(handler: (url: string, init?: RequestInit) => Response | Promise<Response>) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url === "/api/admin/events") return Response.json(events);
    return handler(url, init);
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

describe("チェックイン", () => {
  it("イベントを選ぶと受付状況を表示する", async () => {
    stubApi(() => Response.json(attendees(null)));

    const router = await renderEventPage("/check-in");
    // 選択肢はイベント欄の中だけを探す。ページ全体を role で探すと 1 回の照会が重く、
    // 高負荷のときに findBy の待ち時間を使い切る。
    const select = screen.getByRole("combobox", { name: "イベント" });
    await within(select).findByRole("option", { name: "Go Conference" });
    fireEvent.change(select, { target: { value: "42" } });

    expect(await screen.findByText("受付済み 0 / 2名")).toBeTruthy();
    expect(router.state.location.search).toEqual({ event: "42" });
    const list = screen.getByRole("list", { name: "参加者" });
    expect(within(list).getByText("Ada Lovelace")).toBeTruthy();
    expect(within(list).getByText("未受付")).toBeTruthy();
  });

  it("参加者名で検索する", async () => {
    const fetchMock = stubApi(() => Response.json(attendees(null)));

    const router = await renderEventPage("/check-in?event=42");
    fireEvent.change(await screen.findByRole("searchbox", { name: "参加者名" }), {
      target: { value: " Ada " },
    });
    fireEvent.click(screen.getByRole("button", { name: "検索" }));

    await waitFor(() => expect(router.state.location.search).toEqual({ event: "42", q: "Ada" }));
    await waitFor(() =>
      expect(fetchMock.mock.calls.map(([input]) => String(input))).toContain(
        "/api/admin/events/42/check-ins?q=Ada&page=1",
      ),
    );
  });

  it("受付して最新の状態を再取得する", async () => {
    let checkedInAt: string | null = null;
    const fetchMock = stubApi((url, init) => {
      if (init?.method === "PUT") {
        checkedInAt = "2026-12-17 00:30:00";
        return Response.json({ registration_id: 7, checked_in_at: checkedInAt });
      }
      return Response.json(attendees(checkedInAt));
    });

    await renderEventPage("/check-in?event=42");
    fireEvent.click(await screen.findByRole("button", { name: "Ada Lovelaceを受付" }));

    expect(await screen.findByText("受付済み 1 / 2名")).toBeTruthy();
    expect(screen.getByText("2026/12/17 9:30")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Ada Lovelaceを受付取消" })).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledWith("/api/admin/events/42/registrations/7/check-in", {
      method: "PUT",
      headers: { Authorization: "Bearer token" },
    });
  });

  it("受付を取り消す", async () => {
    let checkedInAt: string | null = "2026-12-17 00:30:00";
    const fetchMock = stubApi((url, init) => {
      if (init?.method === "DELETE") {
        checkedInAt = null;
        return Response.json({ registration_id: 7, checked_in_at: null });
      }
      return Response.json(attendees(checkedInAt));
    });

    await renderEventPage("/check-in?event=42");
    fireEvent.click(await screen.findByRole("button", { name: "Ada Lovelaceを受付取消" }));

    expect(await screen.findByText("受付済み 0 / 2名")).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/admin/events/42/registrations/7/check-in",
      expect.objectContaining({ method: "DELETE" }),
    );
  });

  it("受付に失敗した理由を表示する", async () => {
    stubApi((url, init) =>
      init?.method === "PUT"
        ? Response.json({ error: "registration_not_active" }, { status: 409 })
        : Response.json(attendees(null)),
    );

    await renderEventPage("/check-in?event=42");
    fireEvent.click(await screen.findByRole("button", { name: "Ada Lovelaceを受付" }));

    expect((await screen.findByRole("alert")).textContent).toBe(
      "キャンセル済みの申込は受付できません",
    );
  });

  it("通信に失敗したら再試行できる", async () => {
    let online = false;
    stubApi(() => {
      if (!online) throw new TypeError("Failed to fetch");
      return Response.json(attendees(null));
    });

    await renderEventPage("/check-in?event=42");
    expect(
      await screen.findByText("通信に失敗しました。接続を確かめて、もう一度お試しください"),
    ).toBeTruthy();
    expect(screen.queryByText("Failed to fetch")).toBeNull();

    online = true;
    fireEvent.click(screen.getByRole("button", { name: "再試行" }));

    expect(await screen.findByText("受付済み 0 / 2名")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "再試行" })).toBeNull();
  });
});
