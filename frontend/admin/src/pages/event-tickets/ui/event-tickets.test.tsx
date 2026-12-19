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

function control(id: string) {
  const element = document.getElementById(id);
  if (!element) throw new Error(`Missing #${id}`);
  return element;
}

function expectFieldError(id: string, message: string) {
  expect(control(id).getAttribute("aria-invalid")).toBe("true");
  const description = document.getElementById(control(id).getAttribute("aria-describedby") ?? "");
  expect(description?.textContent).toBe(message);
}

function expectNoFieldError(id: string) {
  expect(control(id).getAttribute("aria-invalid")).toBe("false");
}

function formAlertIn(formControlId: string) {
  return control(formControlId).closest("form")?.querySelector('[data-slot="alert"]') ?? null;
}

function saveButtonOf(formControlId: string) {
  const button = control(formControlId)
    .closest("form")
    ?.querySelector("button[type=submit], button:not([type])");
  if (!(button instanceof HTMLButtonElement)) throw new Error("Missing save button");
  return button;
}

async function openTickets() {
  await renderEventPage("/events/42/tickets");
  await screen.findByLabelText("種別名", { selector: "#ticket-name-9" });
}

describe("チケット設定のエラー表示", () => {
  const general = {
    id: 9,
    name: "一般",
    capacity: 100,
    reserved: 3,
    registration_starts_at: null,
    registration_ends_at: null,
  };
  const student = { ...general, id: 10, name: "学生", reserved: 0 };
  const eventWithTickets = { ...event, ticket_types: [general, student] };

  function stubSave(respond: (input: RequestInfo | URL) => Response) {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      if (input === "/api/admin/events/42") return Response.json(eventWithTickets);
      return respond(input);
    });
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
  }

  it("送信前に申込済み数を下回る定員と逆転した受付期間を項目の下へ出し、送信しない", async () => {
    const fetchMock = stubSave(() => Response.json({}));
    await openTickets();
    fireEvent.change(control("ticket-capacity-9"), { target: { value: "2" } });
    fireEvent.change(control("ticket-starts-9"), { target: { value: "2027-05-02T10:00" } });
    fireEvent.change(control("ticket-ends-9"), { target: { value: "2027-05-01T10:00" } });
    fireEvent.click(saveButtonOf("ticket-name-9"));

    expectFieldError("ticket-capacity-9", "申込済み数（3件）を下回る定員には変更できません");
    expectFieldError("ticket-ends-9", "受付終了日時は受付開始日時より後にしてください");
    expectNoFieldError("ticket-starts-9");
    expect(fetchMock.mock.calls.every(([input]) => input === "/api/admin/events/42")).toBe(true);
  });

  it("新規作成フォームで空の名前と空の定員を項目の下へ出す", async () => {
    stubSave(() => Response.json({}));
    await openTickets();
    fireEvent.change(control("new-ticket-capacity"), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "種別を作成" }));

    expectFieldError("new-ticket-name", "種別名を入力してください");
    expectFieldError("new-ticket-capacity", "定員は0以上の整数で入力してください");
    expectNoFieldError("ticket-name-9");
  });

  it("券種のエラーはその券種のフォームにだけ出し、編集でその項目のエラーを消す", async () => {
    stubSave(() => Response.json({ error: "invalid_capacity" }, { status: 400 }));
    await openTickets();
    fireEvent.click(saveButtonOf("ticket-name-9"));

    await waitFor(() => expectFieldError("ticket-capacity-9", "定員は0以上で入力してください"));
    expectNoFieldError("ticket-capacity-10");
    expectNoFieldError("new-ticket-capacity");
    expect(formAlertIn("ticket-name-9")).toBeNull();

    fireEvent.change(control("ticket-capacity-9"), { target: { value: "120" } });
    expectNoFieldError("ticket-capacity-9");
  });

  it.each([
    ["invalid_ticket_name", ["ticket-name-9"], "種別名を1〜200文字で入力してください"],
    [
      "capacity_below_reserved_or_invalid_event",
      ["ticket-capacity-9"],
      "申込済み数を下回る定員には変更できません",
    ],
    [
      "invalid_registration_period",
      ["ticket-ends-9"],
      "受付終了日時は受付開始日時より後にしてください",
    ],
    [
      "invalid_registration_datetime",
      ["ticket-starts-9", "ticket-ends-9"],
      "受付開始・終了日時を正しく入力してください",
    ],
  ])("サーバーの %s を対応する項目の下へ出す", async (code, ids, message) => {
    stubSave(() => Response.json({ error: code }, { status: 400 }));
    await openTickets();
    fireEvent.click(saveButtonOf("ticket-name-9"));

    await waitFor(() => {
      for (const id of ids) expectFieldError(id, message);
    });
    expect(formAlertIn("ticket-name-9")).toBeNull();
  });

  it.each([
    [
      "権限がない",
      () => Response.json({ error: "forbidden" }, { status: 403 }),
      "管理者権限がありません",
    ],
    ["サーバーの障害", () => new Response(null, { status: 500 }), "保存できませんでした"],
  ])("%s場合はそのフォームの上に出す", async (_, respond, message) => {
    stubSave(respond);
    await openTickets();
    fireEvent.click(saveButtonOf("ticket-name-10"));

    await waitFor(() => expect(formAlertIn("ticket-name-10")?.textContent).toBe(message));
    expect(formAlertIn("ticket-name-9")).toBeNull();
    expect(formAlertIn("new-ticket-name")).toBeNull();
    expectNoFieldError("ticket-capacity-10");
  });

  it("通信に失敗した場合は新規作成フォームの上に出す", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        if (input === "/api/admin/events/42") return Response.json(eventWithTickets);
        throw new TypeError("Failed to fetch");
      }),
    );
    await openTickets();
    fireEvent.change(control("new-ticket-name"), { target: { value: "招待" } });
    fireEvent.click(screen.getByRole("button", { name: "種別を作成" }));

    await waitFor(() =>
      expect(formAlertIn("new-ticket-name")?.textContent).toBe(
        "通信に失敗しました。接続を確かめて、もう一度お試しください",
      ),
    );
    expect(formAlertIn("ticket-name-9")).toBeNull();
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

  it.each([
    [
      "申込がある種別",
      { ...event, ticket_types: [{ ...ticket, registration_count: 2 }] },
      "申込（取消済みを含む）があるため削除できません",
    ],
    [
      "公開中のイベントの最後の種別",
      { ...event, publication_status: "published", ticket_types: [ticket] },
      "公開中のイベントの最後のチケット種別は削除できません。下書きに戻してから削除してください",
    ],
  ])("%sは削除ボタンを押せなくし、理由をボタンの下に出す", async (_, detail, reason) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json(detail)),
    );
    await renderEventPage("/events/42/tickets");
    const button = await screen.findByRole("button", { name: "削除" });

    expect(button.hasAttribute("disabled")).toBe(true);
    const description = document.getElementById(button.getAttribute("aria-describedby") ?? "");
    expect(description?.textContent).toBe(reason);
    expect(description?.tagName).toBe("P");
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

describe("チケット種別の追加", () => {
  it("受付期間つきで作成し、フォームを空に戻す。再取得に失敗したら警告を出す", async () => {
    let eventRequests = 0;
    const fetchMock = vi.fn(async (input: RequestInfo | URL, _init?: RequestInit) => {
      if (input === "/api/admin/events/42") {
        eventRequests += 1;
        // 作成後の再取得だけを失敗させる。
        return eventRequests === 1 ? Response.json(event) : new Response(null, { status: 500 });
      }
      if (input === "/api/events/42/ticket-types")
        return Response.json({ id: 10 }, { status: 201 });
      throw new Error(`Unexpected request: ${input}`);
    });
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage("/events/42/tickets");

    fireEvent.change(await screen.findByLabelText("種別名", { selector: "#new-ticket-name" }), {
      target: { value: "一般" },
    });
    fireEvent.change(control("new-ticket-capacity"), { target: { value: "30" } });
    fireEvent.change(control("new-ticket-starts"), { target: { value: "2026-11-01T09:00" } });
    fireEvent.change(control("new-ticket-ends"), { target: { value: "2026-11-02T09:00" } });
    fireEvent.click(screen.getByRole("button", { name: "種別を作成" }));

    expect((await screen.findByRole("alert")).textContent).toContain(
      "変更は保存されましたが、最新情報を再取得できませんでした。",
    );
    expect(screen.getByRole("status").textContent).toContain("変更を保存しました。");
    const post = fetchMock.mock.calls.find(([input]) => input === "/api/events/42/ticket-types");
    expect(post?.[1]?.method).toBe("POST");
    const body = JSON.parse(String(post?.[1]?.body));
    expect(body).toMatchObject({ name: "一般", capacity: 30 });
    // 入力は JST として読み、UTC で送る。
    expect(new Date(body.registration_starts_at).toISOString()).toBe("2026-11-01T00:00:00.000Z");
    expect(new Date(body.registration_ends_at).toISOString()).toBe("2026-11-02T00:00:00.000Z");
    expect(inputValue(control("new-ticket-name"))).toBe("");
    expect(inputValue(control("new-ticket-capacity"))).toBe("0");
    expect(inputValue(control("new-ticket-starts"))).toBe("");
    expect(inputValue(control("new-ticket-ends"))).toBe("");
  });
});
