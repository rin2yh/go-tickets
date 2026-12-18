// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Field, FieldDescription, FieldError, FieldLabel } from "./field";

afterEach(cleanup);

describe("FieldError", () => {
  it("renders nothing when there is no error", () => {
    render(<FieldError errors={[]} />);

    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("announces a single error message", () => {
    render(<FieldError errors={[{ message: "名前を入力してください。" }]} />);

    expect(screen.getByRole("alert").textContent).toBe("名前を入力してください。");
  });

  it("lists distinct error messages once each", () => {
    render(
      <FieldError
        errors={[
          { message: "必須です。" },
          { message: "100文字以内で入力してください。" },
          { message: "必須です。" },
        ]}
      />,
    );

    const items = screen.getAllByRole("listitem").map((item) => item.textContent);
    expect(items).toEqual(["必須です。", "100文字以内で入力してください。"]);
  });

  it("prefers children over errors", () => {
    render(<FieldError errors={[{ message: "使われない" }]}>日付を確認してください。</FieldError>);

    expect(screen.getByRole("alert").textContent).toBe("日付を確認してください。");
  });
});

describe("Field", () => {
  it("associates a label and description with its control", () => {
    render(
      <Field data-invalid>
        <FieldLabel htmlFor="event-name">イベント名</FieldLabel>
        <input id="event-name" />
        <FieldDescription>一覧に表示されます。</FieldDescription>
      </Field>,
    );

    expect(screen.getByRole("group")).toBeTruthy();
    expect(screen.getByLabelText("イベント名")).toBeTruthy();
    expect(screen.getByText("一覧に表示されます。")).toBeTruthy();
  });
});
