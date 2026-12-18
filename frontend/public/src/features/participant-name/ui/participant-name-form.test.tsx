import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ParticipantNameForm } from "./participant-name-form";

vi.mock("@clerk/react", () => ({ useAuth: () => ({ getToken: async () => "token" }) }));

const onSaved = vi.fn();

function renderForm(initialName = "") {
  render(<ParticipantNameForm initialName={initialName} onSaved={onSaved} />);
  return {
    input: screen.getByRole("textbox", { name: "参加者名" }),
    submit: screen.getByRole("button", { name: "保存して続ける" }),
  };
}

function stubFetch(response: () => Promise<Response>) {
  const fetchMock = vi.fn<typeof fetch>(() => response());
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function expectFieldError(input: HTMLElement, message: string) {
  const error = screen.getByText(message);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(input.getAttribute("aria-describedby")).toBe(error.id);
  expect(error.id).not.toBe("");
}

beforeEach(() => onSaved.mockReset());

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("ParticipantNameForm", () => {
  it.each([
    { name: "empty", value: "", message: "参加者名を入力してください" },
    { name: "whitespace only", value: "   ", message: "参加者名を入力してください" },
    {
      name: "too long",
      value: "あ".repeat(101),
      message: "参加者名は100文字以内で入力してください",
    },
    {
      name: "101 emoji",
      value: "😀".repeat(101),
      message: "参加者名は100文字以内で入力してください",
    },
  ])("shows a field error for $name input without calling the API", ({ value, message }) => {
    const fetchMock = stubFetch(async () => Response.json({ name: "unused" }));
    const { input, submit } = renderForm();

    fireEvent.change(input, { target: { value } });
    fireEvent.click(submit);

    expectFieldError(input, message);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("keeps the submit button enabled while the name is empty", () => {
    const { input, submit } = renderForm();

    expect(submit.hasAttribute("disabled")).toBe(false);
    // ブラウザの maxLength は UTF-16 で数えるので付けず、送信前の検証で上限を見る。
    expect(input.hasAttribute("maxlength")).toBe(false);
  });

  it("shows invalid_name under the field and not as a form alert", async () => {
    stubFetch(async () => Response.json({ error: "invalid_name" }, { status: 400 }));
    const { input, submit } = renderForm("参加者");

    fireEvent.click(submit);

    await waitFor(() => expectFieldError(input, "参加者名を1〜100文字で入力してください"));
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    expect(screen.getByRole("alert").getAttribute("data-slot")).toBe("field-error");
    expect(onSaved).not.toHaveBeenCalled();
  });

  it.each([
    {
      name: "network failure",
      response: async (): Promise<Response> => {
        // oxlint-disable-next-line no-throw-literal
        throw "offline";
      },
      message: "保存に失敗しました。通信環境を確認して再度お試しください",
    },
    {
      name: "forbidden",
      response: async () => Response.json({ error: "forbidden" }, { status: 403 }),
      message: "参加者名を保存できません",
    },
    {
      name: "server error",
      response: async () => new Response("oops", { status: 500 }),
      message: "参加者名を保存できません",
    },
    {
      name: "profile unavailable",
      response: async () => Response.json({ error: "profile_unavailable" }, { status: 502 }),
      message: "参加者名を保存できません。しばらくしてから再度お試しください",
    },
  ])("shows $name as a form alert", async ({ response, message }) => {
    stubFetch(response);
    const { input, submit } = renderForm("参加者");

    fireEvent.click(submit);

    const alert = await screen.findByText(message);
    expect(alert.closest("[data-slot=field-error]")).toBeNull();
    // 全体向けの Alert は項目より上に出す。
    expect(alert.compareDocumentPosition(input) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(input.getAttribute("aria-invalid")).toBeNull();
    expect(input.getAttribute("aria-describedby")).toBeNull();
  });

  it("clears the field error when the name is edited", () => {
    const { input, submit } = renderForm();

    fireEvent.click(submit);
    expectFieldError(input, "参加者名を入力してください");

    fireEvent.change(input, { target: { value: "参" } });

    expect(screen.queryByText("参加者名を入力してください")).toBeNull();
    expect(input.getAttribute("aria-invalid")).toBeNull();
    expect(input.getAttribute("aria-describedby")).toBeNull();
  });

  it("saves the trimmed name", async () => {
    const fetchMock = stubFetch(async () => Response.json({ name: "参加者" }));
    const { input, submit } = renderForm();

    fireEvent.change(input, { target: { value: "  参加者  " } });
    fireEvent.click(submit);

    await waitFor(() => expect(onSaved).toHaveBeenCalledWith("参加者"));
    expect(JSON.parse(String(fetchMock.mock.calls[0]?.[1]?.body))).toEqual({ name: "参加者" });
  });
});
