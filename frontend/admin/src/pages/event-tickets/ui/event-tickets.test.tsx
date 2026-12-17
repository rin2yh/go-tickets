// @vitest-environment jsdom
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { event, renderEventPage } from "../../../test/event-page";

function inputValue(element: HTMLElement) {
  if (!(element instanceof HTMLInputElement)) throw new Error("Expected an input element");
  return element.value;
}

describe("チケット設定の保存", () => {
  it("保存後にイベントを一度再取得し、編集中の値を維持する", async () => {
    const eventWithTicket = {
      ...event,
      ticket_types: [
        {
          id: 9,
          name: "一般",
          capacity: 100,
          reserved: 3,
          registration_starts_at: null,
          registration_ends_at: null,
        },
      ],
    };
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      if (input === "/api/admin/events/42") return Response.json(eventWithTicket);
      if (input === "/api/ticket-types/9") return Response.json({});
      throw new Error(`Unexpected request: ${input}`);
    });
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage("/events/42/tickets");
    const name = await screen.findByLabelText("種別名", { selector: "#ticket-name-9" });
    fireEvent.change(name, { target: { value: "編集中のチケット名" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    expect((await screen.findByRole("status")).textContent).toContain("変更を保存しました。");
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.filter(([input]) => input === "/api/admin/events/42"),
      ).toHaveLength(2),
    );
    expect(inputValue(name)).toBe("編集中のチケット名");
  });
});

describe("チケット種別の削除", () => {
  const ticket = {
    id: 9,
    name: "一般",
    capacity: 100,
    reserved: 0,
    registration_starts_at: null,
    registration_ends_at: null,
    registration_count: 0,
  };

  it("確認後に削除し、イベントを再取得する", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (input === "/api/admin/events/42")
        return Response.json({ ...event, ticket_types: [ticket] });
      if (input === "/api/ticket-types/9" && init?.method === "DELETE")
        return new Response(null, { status: 204 });
      throw new Error(`Unexpected request: ${input}`);
    });
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage("/events/42/tickets");
    fireEvent.click(await screen.findByRole("button", { name: "削除" }));
    const dialog = await screen.findByRole("alertdialog", { name: "「一般」を削除しますか？" });
    expect(dialog.textContent).toContain("0 件");
    fireEvent.click(screen.getByRole("button", { name: "削除する" }));
    expect((await screen.findByRole("status")).textContent).toContain(
      "チケット種別を削除しました。",
    );
  });

  it("申込がある種別は削除ボタンを無効にして理由を表示する", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json({ ...event, ticket_types: [{ ...ticket, registration_count: 2 }] }),
      ),
    );
    await renderEventPage("/events/42/tickets");
    fireEvent.click(await screen.findByRole("button", { name: "削除" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog.textContent).toContain("申込（取消済みを含む）があるため削除できません");
    expect(screen.getByRole("button", { name: "削除する" }).hasAttribute("disabled")).toBe(true);
  });

  it("サーバーが拒否した理由を表示する", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (init?.method === "DELETE")
          return Response.json({ error: "last_ticket_of_published_event" }, { status: 409 });
        return Response.json({ ...event, ticket_types: [ticket] });
      }),
    );
    await renderEventPage("/events/42/tickets");
    fireEvent.click(await screen.findByRole("button", { name: "削除" }));
    fireEvent.click(await screen.findByRole("button", { name: "削除する" }));
    await waitFor(() =>
      expect(document.body.textContent).toContain(
        "公開中のイベントの最後のチケット種別は削除できません",
      ),
    );
  });
});
