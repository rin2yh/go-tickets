// @vitest-environment jsdom
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "./card";

afterEach(cleanup);

describe("Card", () => {
  it("puts each part in its slot and passes attributes through", () => {
    render(
      <Card role="region" aria-labelledby="card-title" className="custom-card">
        <CardHeader>
          <CardTitle id="card-title">イベント管理</CardTitle>
          <CardDescription>開催情報を管理します。</CardDescription>
          <CardAction>
            <button type="button">編集</button>
          </CardAction>
        </CardHeader>
        <CardContent className="custom-content">本文</CardContent>
        <CardFooter>
          <button type="button">保存</button>
        </CardFooter>
      </Card>,
    );

    const card = screen.getByRole("region", { name: "イベント管理" });
    expect(card.getAttribute("data-slot")).toBe("card");
    expect(card.className).toContain("custom-card");
    expect(card.className).toContain("rounded-xl");
    const slot = (name: string) => {
      const element = card.querySelector(`[data-slot="${name}"]`);
      if (!(element instanceof HTMLElement)) throw new Error(`Missing ${name}`);
      return element;
    };
    expect(slot("card-header").textContent).toContain("開催情報を管理します。");
    expect(slot("card-description").textContent).toBe("開催情報を管理します。");
    expect(within(slot("card-action")).getByRole("button", { name: "編集" })).toBeTruthy();
    expect(slot("card-content").className).toContain("custom-content");
    expect(slot("card-content").className).toContain("px-6");
    expect(within(slot("card-footer")).getByRole("button", { name: "保存" })).toBeTruthy();
  });
});
