// @vitest-environment jsdom
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { event, renderEventPage } from "../../../test/event-page";

function expectFieldError(label: string, message: string) {
  const control = screen.getByLabelText(label);
  expect(control.getAttribute("aria-invalid")).toBe("true");
  const description = document.getElementById(control.getAttribute("aria-describedby") ?? "");
  expect(description?.textContent).toBe(message);
}

function formAlert() {
  return document.querySelector('[data-slot="alert"]');
}

function inputValue(element: HTMLElement) {
  if (!(element instanceof HTMLInputElement)) throw new Error("Expected an input element");
  return element.value;
}

describe("イベント基本情報の保存", () => {
  it("保存後にイベントを再取得し、編集中の値を維持する", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      if (input === "/api/admin/events/42") return Response.json(event);
      if (input === "/api/events/42") return Response.json({});
      throw new Error(`Unexpected request: ${input}`);
    });
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage();
    const name = await screen.findByLabelText("イベント名");
    fireEvent.change(name, { target: { value: "編集中のイベント名" } });
    fireEvent.click(screen.getByRole("button", { name: "イベントを保存" }));
    expect((await screen.findByRole("status")).textContent).toContain("変更を保存しました。");
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.filter(([input]) => input === "/api/admin/events/42"),
      ).toHaveLength(2),
    );
    expect(inputValue(name)).toBe("編集中のイベント名");
  });

  it("再取得失敗時も保存通知と警告を表示し、入力値を維持する", async () => {
    let detailRequests = 0;
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      if (input === "/api/admin/events/42") {
        detailRequests += 1;
        return detailRequests === 1 ? Response.json(event) : new Response(null, { status: 500 });
      }
      if (input === "/api/events/42") return Response.json({});
      throw new Error(`Unexpected request: ${input}`);
    });
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage();
    const name = await screen.findByLabelText("イベント名");
    fireEvent.change(name, { target: { value: "保存後の入力値" } });
    fireEvent.click(screen.getByRole("button", { name: "イベントを保存" }));
    expect((await screen.findByRole("status")).textContent).toContain("変更を保存しました。");
    expect((await screen.findByRole("alert")).textContent).toContain(
      "変更は保存されましたが、最新情報を再取得できませんでした。",
    );
    expect(screen.queryByText("保存できませんでした")).toBeNull();
    expect(inputValue(name)).toBe("保存後の入力値");
    expect(detailRequests).toBe(2);
  });
});

const readyTicket = {
  id: 1,
  name: "一般",
  capacity: 10,
  reserved: 0,
  registration_starts_at: "2027-04-01T00:00:00Z",
  registration_ends_at: "2027-04-30T00:00:00Z",
};

describe("イベント基本情報のエラー表示", () => {
  it("公開に切り替えて空の説明と日時を、送信せずに各項目の下へ出す", async () => {
    const fetchMock = vi.fn(async (_input: RequestInfo | URL) =>
      Response.json({ ...event, description: "", ticket_types: [readyTicket] }),
    );
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage();
    fireEvent.change(await screen.findByLabelText("公開状態"), { target: { value: "published" } });
    fireEvent.click(screen.getByRole("button", { name: "イベントを保存" }));

    expectFieldError("イベント説明（Markdown）", "公開するイベントには説明が必要です");
    expectFieldError("開催開始日時（JST）", "公開するイベントには開催開始日時が必要です");
    expectFieldError("開催終了日時（JST）", "公開するイベントには開催終了日時が必要です");
    expect(formAlert()).toBeNull();
    expect(fetchMock.mock.calls.every(([input]) => input === "/api/admin/events/42")).toBe(true);

    fireEvent.change(screen.getByLabelText("開催開始日時（JST）"), {
      target: { value: "2027-05-01T10:00" },
    });
    expect(screen.getByLabelText("開催開始日時（JST）").getAttribute("aria-invalid")).toBe("false");
    expect(screen.getByLabelText("開催終了日時（JST）").getAttribute("aria-invalid")).toBe("true");
  });

  it("会場住所が上限を超えたら、送信せずに会場住所の項目の下へ出す", async () => {
    const fetchMock = vi.fn(async (_input: RequestInfo | URL) => Response.json(event));
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage();
    fireEvent.change(await screen.findByLabelText("会場住所"), {
      target: { value: "東京😀".repeat(67) },
    });
    fireEvent.click(screen.getByRole("button", { name: "イベントを保存" }));

    expectFieldError("会場住所", "会場住所は200文字以内で入力してください");
    expect(formAlert()).toBeNull();
    expect(fetchMock.mock.calls.every(([input]) => input === "/api/admin/events/42")).toBe(true);
  });

  it.each([
    ["invalid_event_period", "開催終了日時（JST）", "開催終了日時は開始日時より後にしてください"],
    ["invalid_publication_status", "公開状態", "公開状態を選択してください"],
  ])("サーバーの %s をその項目の下へ出す", async (code, label, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        if (input === "/api/admin/events/42") return Response.json(event);
        return Response.json({ error: code }, { status: 400 });
      }),
    );
    await renderEventPage();
    fireEvent.click(await screen.findByRole("button", { name: "イベントを保存" }));

    await waitFor(() => expectFieldError(label, message));
    expect(formAlert()).toBeNull();
  });

  it.each([
    ["forbidden", 403, "管理者権限がありません"],
    [
      "ticket_registration_period_required",
      400,
      "公開前に各チケットの受付開始・終了日時を設定してください",
    ],
    ["ticket_types_required", 400, "公開するには券種を1つ以上追加してください"],
    ["database_error", 500, "保存できませんでした"],
  ])("サーバーの %s はフォームの上の全体の欄へ出す", async (code, status, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        if (input === "/api/admin/events/42") return Response.json(event);
        return Response.json({ error: code }, { status });
      }),
    );
    await renderEventPage();
    fireEvent.click(await screen.findByRole("button", { name: "イベントを保存" }));

    await waitFor(() => expect(formAlert()?.textContent).toBe(message));
    expect(screen.getByLabelText("イベント名").getAttribute("aria-invalid")).toBe("false");
  });
});

describe("イベントの公開に足りないもの", () => {
  const tickets = [
    {
      id: 1,
      name: "一般",
      capacity: 10,
      reserved: 0,
      registration_starts_at: "2027-04-01T00:00:00Z",
      registration_ends_at: "2027-04-30T00:00:00Z",
    },
    {
      id: 2,
      name: "学生",
      capacity: 10,
      reserved: 0,
      registration_starts_at: null,
      registration_ends_at: null,
    },
    {
      id: 3,
      name: "招待",
      capacity: 10,
      reserved: 0,
      registration_starts_at: "2027-04-01T00:00:00Z",
      registration_ends_at: null,
    },
  ];
  const publishable = {
    ...event,
    starts_at: "2027-05-01T01:00:00Z",
    ends_at: "2027-05-01T09:00:00Z",
    ticket_types: tickets,
  };

  it("公開を選ぶと、受付期間がない券種をすべて挙げて保存を押せなくする", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json(publishable)),
    );
    await renderEventPage();
    fireEvent.change(await screen.findByLabelText("公開状態"), { target: { value: "published" } });
    const save = screen.getByRole("button", { name: "イベントを保存" });

    expect(save.hasAttribute("disabled")).toBe(true);
    const description = document.getElementById(save.getAttribute("aria-describedby") ?? "");
    expect(
      [...(description?.querySelectorAll("li") ?? [])].map((item) => item.textContent),
    ).toEqual(["「学生」の受付開始・終了日時", "「招待」の受付開始・終了日時"]);
  });

  it("券種がないまま公開を選ぶと、券種の追加を挙げて保存を押せなくする", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ ...publishable, ticket_types: [] })),
    );
    await renderEventPage();
    fireEvent.change(await screen.findByLabelText("公開状態"), { target: { value: "published" } });
    const save = screen.getByRole("button", { name: "イベントを保存" });

    expect(save.hasAttribute("disabled")).toBe(true);
    const description = document.getElementById(save.getAttribute("aria-describedby") ?? "");
    expect(
      [...(description?.querySelectorAll("li") ?? [])].map((item) => item.textContent),
    ).toEqual(["券種がありません（チケットタブで券種を追加してください）"]);
  });

  it("下書きなら券種がなくても保存できる", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      if (input === "/api/events/42") return Response.json({});
      return Response.json({ ...publishable, ticket_types: [] });
    });
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage();
    const save = await screen.findByRole("button", { name: "イベントを保存" });

    expect(save.hasAttribute("disabled")).toBe(false);
    expect(save.getAttribute("aria-describedby")).toBeNull();
  });

  it("下書きなら受付期間がない券種があっても保存できる", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      if (input === "/api/events/42") return Response.json({});
      return Response.json(publishable);
    });
    vi.stubGlobal("fetch", fetchMock);
    await renderEventPage();
    const save = await screen.findByRole("button", { name: "イベントを保存" });

    expect(save.hasAttribute("disabled")).toBe(false);
    expect(save.getAttribute("aria-describedby")).toBeNull();
    fireEvent.click(save);
    expect((await screen.findByRole("status")).textContent).toContain("変更を保存しました。");
  });
});

describe("イベントの削除", () => {
  it("確認ダイアログに対象・券種数・申込数を表示し、削除後に一覧へ戻る", async () => {
    const draft = {
      ...event,
      ticket_types: [
        {
          id: 1,
          name: "一般",
          capacity: 1,
          reserved: 0,
          registration_starts_at: null,
          registration_ends_at: null,
          registration_count: 0,
        },
      ],
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (input === "/api/events/42" && init?.method === "DELETE")
          return new Response(null, { status: 204 });
        if (input === "/api/admin/events/42") return Response.json(draft);
        if (input === "/api/admin/events") return Response.json([]);
        throw new Error(`Unexpected request: ${input}`);
      }),
    );
    const router = await renderEventPage();
    fireEvent.click(await screen.findByRole("button", { name: "イベントを削除" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "「Go Conference」を削除しますか？",
    });
    expect(dialog.textContent).toContain("チケット種別 1 件も一緒に削除されます");
    fireEvent.click(screen.getByRole("button", { name: "削除する" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/events"));
  });

  it.each([
    [
      "公開中のイベント",
      { ...event, publication_status: "published" },
      "公開中のイベントは削除できません。下書きに戻してから削除してください",
    ],
    [
      "申込がある下書きのイベント",
      {
        ...event,
        ticket_types: [
          {
            id: 1,
            name: "一般",
            capacity: 1,
            reserved: 1,
            registration_starts_at: null,
            registration_ends_at: null,
            registration_count: 1,
          },
        ],
      },
      "申込（取消済みを含む）があるため削除できません",
    ],
  ])("%sは削除ボタンを押せなくし、理由をボタンの下に出す", async (_, detail, reason) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json(detail)),
    );
    await renderEventPage();
    const button = await screen.findByRole("button", { name: "イベントを削除" });

    expect(button.hasAttribute("disabled")).toBe(true);
    const description = document.getElementById(button.getAttribute("aria-describedby") ?? "");
    expect(description?.textContent).toBe(reason);
  });

  it("確認後にサーバーが競合で拒んだ理由を全体向けに出す", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (init?.method === "DELETE")
          return Response.json({ error: "has_registrations" }, { status: 409 });
        return Response.json(event);
      }),
    );
    await renderEventPage();
    fireEvent.click(await screen.findByRole("button", { name: "イベントを削除" }));
    fireEvent.click(await screen.findByRole("button", { name: "削除する" }));

    await waitFor(() =>
      expect(formAlert()?.textContent).toBe("申込（取消済みを含む）があるため削除できません"),
    );
  });
});
