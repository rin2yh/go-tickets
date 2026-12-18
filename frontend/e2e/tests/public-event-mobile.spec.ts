import { expect } from "@playwright/test";
import { test } from "../fixtures/clerk-fixtures";
import { EventDetailPage } from "../pages/event-detail-page";
import { EventListPage } from "../pages/event-list-page";

test("guest browses events on a narrow screen without horizontal overflow", async ({ page }) => {
  const eventName = "Go Conference Local Test";
  const ticketName = "Free Local Test";
  const eventList = new EventListPage(page);
  const eventDetail = new EventDetailPage(page);
  const viewport = page.viewportSize();
  if (!viewport) throw new Error("viewport is required");

  await eventList.goto();
  await expect(eventList.heading).toBeVisible();
  await eventList.openEvent(eventName);
  await expect(eventDetail.heading(eventName)).toBeVisible();

  const signInButton = eventDetail.signInToRegisterButton(ticketName);
  await expect(eventDetail.status(ticketName, "受付中")).toBeVisible();
  await expect(eventDetail.remainingSeats(ticketName)).toBeVisible();
  await expect(signInButton).toBeVisible();
  await expect(page.getByText("チケットの申し込みにはログインが必要です。")).toBeVisible();

  for (const target of [
    page.getByRole("main"),
    eventDetail.ticketRow(ticketName),
    signInButton,
    eventDetail.heading(eventName),
  ]) {
    const box = await target.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.x).toBeGreaterThanOrEqual(0);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width);
  }

  // 横スクロールの有無はページ全体の幅でしか判定できないため、ここだけ DOM の値を読む。
  // oxlint-disable-next-line eslint-js/no-restricted-properties
  const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(scrollWidth).toBeLessThanOrEqual(viewport.width);

  const buttonBox = await signInButton.boundingBox();
  expect(buttonBox!.width).toBeLessThan(viewport.width / 2);
});
