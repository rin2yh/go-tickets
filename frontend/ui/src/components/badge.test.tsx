// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Badge } from "./badge";

afterEach(cleanup);

describe("Badge", () => {
  it("uses the default variant", () => {
    render(<Badge>公開中</Badge>);

    const badge = screen.getByText("公開中");
    expect(badge.tagName).toBe("SPAN");
    expect(badge.getAttribute("data-slot")).toBe("badge");
    expect(badge.getAttribute("data-variant")).toBe("default");
    expect(badge.className).toContain("bg-primary");
  });

  it("applies the requested variant and class", () => {
    render(
      <Badge variant="secondary" className="custom-badge">
        下書き
      </Badge>,
    );

    const badge = screen.getByText("下書き");
    expect(badge.getAttribute("data-variant")).toBe("secondary");
    expect(badge.className).toContain("bg-secondary");
    expect(badge.className).not.toContain("bg-primary");
    expect(badge.className).toContain("custom-badge");
  });

  it("renders as its child when asChild is set", () => {
    render(
      <Badge asChild variant="outline">
        <a href="/events/1">詳細</a>
      </Badge>,
    );

    const link = screen.getByRole("link", { name: "詳細" });
    expect(link.getAttribute("href")).toBe("/events/1");
    expect(link.getAttribute("data-slot")).toBe("badge");
    expect(link.getAttribute("data-variant")).toBe("outline");
  });
});
