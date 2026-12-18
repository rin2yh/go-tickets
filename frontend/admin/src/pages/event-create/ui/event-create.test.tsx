// @vitest-environment jsdom
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderEventPage } from "../../../test/event-page";

function expectFieldError(label: string, message: string) {
  const control = screen.getByLabelText(label);
  expect(control.getAttribute("aria-invalid")).toBe("true");
  const description = document.getElementById(control.getAttribute("aria-describedby") ?? "");
  expect(description?.textContent).toBe(message);
}

function expectNoFieldError(label: string) {
  const control = screen.getByLabelText(label);
  expect(control.getAttribute("aria-invalid")).toBe("false");
  expect(document.getElementById(control.getAttribute("aria-describedby") ?? "")).toBeNull();
}

function formAlert() {
  return document.querySelector('[data-slot="alert"]');
}

async function openCreatePage() {
  await renderEventPage("/events/create");
  await screen.findByRole("heading", { name: "イベントを作成" });
}

function fill(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

function submit() {
  fireEvent.click(screen.getByRole("button", { name: "イベントを作成" }));
}

function fillPublishableEvent() {
  fill("イベント名", "Go Conference");
  fill("イベント説明（Markdown）", "説明");
  fill("開催開始日時（JST）", "2027-05-01T10:00");
  fill("開催終了日時（JST）", "2027-05-01T18:00");
}

describe("イベント作成の送信前の検証", () => {
  it("公開は選べず、理由を常に示して下書きで作る", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    await openCreatePage();
    const status = screen.getByLabelText("公開状態");

    expect(screen.getByRole("option", { name: "公開" }).hasAttribute("disabled")).toBe(true);
    expect(status.getAttribute("aria-describedby")).toContain("event-publication-status-note");
    expect(document.getElementById("event-publication-status-note")?.textContent).toBe(
      "公開は、作成後にチケットタブで券種を追加してから基本情報で行えます。",
    );
    submit();

    expectFieldError("イベント名", "イベント名を入力してください");
    expectNoFieldError("イベント説明（Markdown）");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("絵文字を含む201文字の名前は、入力欄で切られずに項目のエラーになる", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    await openCreatePage();
    // ブラウザの maxLength は UTF-16 で数えるので付けない。絵文字の名前も200文字まで入れられる。
    expect(screen.getByLabelText("イベント名").hasAttribute("maxlength")).toBe(false);
    fill("イベント名", "😀".repeat(201));
    submit();

    expectFieldError("イベント名", "イベント名は200文字以内で入力してください");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("会場名が上限を超えたら、送信せずに会場名の項目の下へ出す", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    await openCreatePage();
    // maxLength は付けないので、上限を超える文字列も入力欄に入る。
    expect(screen.getByLabelText("会場名").hasAttribute("maxlength")).toBe(false);
    fill("イベント名", "Go Conference");
    fill("会場名", "😀".repeat(201));
    submit();

    expectFieldError("会場名", "会場名は200文字以内で入力してください");
    expectNoFieldError("会場住所");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("終了が開始以前なら終了の項目の下へ出す", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    await openCreatePage();
    fill("イベント名", "Go Conference");
    fill("開催開始日時（JST）", "2027-05-01T18:00");
    fill("開催終了日時（JST）", "2027-05-01T10:00");
    submit();

    expectFieldError("開催終了日時（JST）", "開催終了日時は開始日時より後にしてください");
    expectNoFieldError("開催開始日時（JST）");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("その項目を編集すると、その項目のエラーだけを消す", async () => {
    vi.stubGlobal("fetch", vi.fn());
    await openCreatePage();
    fill("開催開始日時（JST）", "2027-05-01T18:00");
    fill("開催終了日時（JST）", "2027-05-01T10:00");
    submit();
    fill("イベント名", "Go Conference");

    expectNoFieldError("イベント名");
    expectFieldError("開催終了日時（JST）", "開催終了日時は開始日時より後にしてください");
  });
});

describe("イベント作成のサーバーエラー", () => {
  it("項目に結び付くコードは、全体の欄ではなくその項目の下へ出す", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ error: "invalid_name" }, { status: 400 })),
    );
    await openCreatePage();
    fillPublishableEvent();
    submit();

    await waitFor(() => expectFieldError("イベント名", "イベント名を1〜200文字で入力してください"));
    expect(formAlert()).toBeNull();
  });

  it.each([
    [
      "権限がない",
      () => Response.json({ error: "forbidden" }, { status: 403 }),
      "管理者権限がありません",
    ],
    ["サーバーの障害", () => new Response(null, { status: 500 }), "イベントを作成できません"],
  ])("%s場合は全体の欄に出す", async (_, respond, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => respond()),
    );
    await openCreatePage();
    fillPublishableEvent();
    submit();

    await waitFor(() => expect(formAlert()?.textContent).toBe(message));
    expectNoFieldError("イベント名");
  });

  it("通信に失敗した場合は全体の欄に出す", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    await openCreatePage();
    fillPublishableEvent();
    submit();

    await waitFor(() =>
      expect(formAlert()?.textContent).toBe(
        "通信に失敗しました。接続を確かめて、もう一度お試しください",
      ),
    );
  });
});
