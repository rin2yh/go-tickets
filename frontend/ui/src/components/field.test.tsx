// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSeparator,
  FieldSet,
  FieldTitle,
} from "./field";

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

describe("FieldSet", () => {
  it("names the group with its legend and keeps the legend variant", () => {
    render(
      <FieldSet className="custom-set">
        <FieldLegend variant="label">受付期間</FieldLegend>
        <FieldGroup>
          <Field orientation="horizontal" className="custom-field">
            <FieldContent>
              <FieldTitle>開始</FieldTitle>
            </FieldContent>
          </Field>
        </FieldGroup>
      </FieldSet>,
    );

    const set = screen.getByRole("group", { name: "受付期間" });
    expect(set.getAttribute("data-slot")).toBe("field-set");
    expect(set.className).toContain("custom-set");
    expect(screen.getByText("受付期間").getAttribute("data-variant")).toBe("label");
    const field = set.querySelector('[data-slot="field"]');
    expect(field?.getAttribute("data-orientation")).toBe("horizontal");
    expect(field?.className).toContain("flex-row");
    expect(field?.className).toContain("custom-field");
    expect(
      set.querySelector('[data-slot="field-group"] [data-slot="field-content"]')?.textContent,
    ).toBe("開始");
  });

  it("uses the legend variant and vertical orientation by default", () => {
    render(
      <FieldSet>
        <FieldLegend>会場</FieldLegend>
        <Field />
      </FieldSet>,
    );

    expect(screen.getByText("会場").getAttribute("data-variant")).toBe("legend");
    expect(
      screen
        .getByRole("group", { name: "会場" })
        .querySelector('[data-slot="field"]')
        ?.getAttribute("data-orientation"),
    ).toBe("vertical");
  });
});

describe("Field descriptions", () => {
  it("describes the control with its description and error", () => {
    render(
      <Field>
        <FieldLabel htmlFor="capacity">定員</FieldLabel>
        <input id="capacity" aria-describedby="capacity-description capacity-error" />
        <FieldDescription id="capacity-description">0 以上で入力します。</FieldDescription>
        <FieldError id="capacity-error">申込済みの数を下回れません。</FieldError>
      </Field>,
    );

    const input = screen.getByLabelText("定員");
    const description = (input.getAttribute("aria-describedby") ?? "")
      .split(" ")
      .map((id) => document.getElementById(id)?.textContent);
    expect(description).toEqual(["0 以上で入力します。", "申込済みの数を下回れません。"]);
  });

  it("skips errors without a message", () => {
    render(<FieldError errors={[undefined, { message: "必須です。" }, {}]} />);

    expect(screen.getAllByRole("listitem").map((item) => item.textContent)).toEqual(["必須です。"]);
  });
});

describe("FieldSeparator", () => {
  it("shows its label between the lines", () => {
    render(<FieldSeparator>または</FieldSeparator>);

    const separator = screen.getByText("または").closest('[data-slot="field-separator"]');
    expect(separator?.getAttribute("data-content")).toBe("true");
  });

  it("draws only the line without a label", () => {
    const { container } = render(<FieldSeparator />);

    const separator = container.querySelector('[data-slot="field-separator"]');
    expect(separator?.getAttribute("data-content")).toBe("false");
    expect(separator?.querySelector('[data-slot="field-separator-content"]')).toBeNull();
    expect(separator?.querySelector('[data-slot="separator"]')).toBeTruthy();
  });
});
