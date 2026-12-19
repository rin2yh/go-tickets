// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Label } from "./label";
import { NativeSelect, NativeSelectOptGroup, NativeSelectOption } from "./native-select";

afterEach(cleanup);

describe("NativeSelect", () => {
  it("lets a user choose an option from an accessibly named field", () => {
    render(
      <>
        <Label htmlFor="ticket">チケット</Label>
        <NativeSelect id="ticket" defaultValue="regular">
          <NativeSelectOption value="regular">一般</NativeSelectOption>
          <NativeSelectOption value="student">学生</NativeSelectOption>
        </NativeSelect>
      </>,
    );
    const select = screen.getByRole<HTMLSelectElement>("combobox", { name: "チケット" });

    fireEvent.change(select, { target: { value: "student" } });

    expect(select.value).toBe("student");
  });
});

describe("NativeSelectOptGroup", () => {
  it("groups options under a label and keeps the given class", () => {
    render(
      <>
        <Label htmlFor="seat">席</Label>
        <NativeSelect id="seat" className="custom-select" defaultValue="b">
          <NativeSelectOptGroup label="1 階">
            <NativeSelectOption value="a">A</NativeSelectOption>
          </NativeSelectOptGroup>
          <NativeSelectOptGroup label="2 階">
            <NativeSelectOption value="b">B</NativeSelectOption>
          </NativeSelectOptGroup>
        </NativeSelect>
      </>,
    );
    const select = screen.getByRole<HTMLSelectElement>("combobox", { name: "席" });

    expect(select.className).toContain("custom-select");
    expect(screen.getByRole("group", { name: "2 階" }).textContent).toBe("B");
    expect(select.value).toBe("b");
  });
});
