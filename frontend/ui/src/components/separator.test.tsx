// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Separator } from "./separator";

afterEach(cleanup);

describe("Separator", () => {
  it("is decorative and horizontal by default", () => {
    const { container } = render(<Separator className="custom-separator" />);

    const separator = container.querySelector('[data-slot="separator"]');
    expect(screen.queryByRole("separator")).toBeNull();
    expect(separator?.getAttribute("data-orientation")).toBe("horizontal");
    expect(separator?.className).toContain("custom-separator");
  });

  it("is announced with its orientation when not decorative", () => {
    render(<Separator decorative={false} orientation="vertical" />);

    expect(screen.getByRole("separator").getAttribute("aria-orientation")).toBe("vertical");
  });
});
