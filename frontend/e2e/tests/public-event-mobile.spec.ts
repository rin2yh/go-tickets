import { clerk } from "@clerk/testing/playwright";
import { expect } from "@playwright/test";
import { test } from "../fixtures/clerk-fixtures";
import { EventDetailPage } from "../pages/event-detail-page";
import { EventListPage } from "../pages/event-list-page";

test("guest browses events on a narrow screen without horizontal overflow", async ({ page }) => {
  const eventName = "Go Conference Local Test";
  // registration-flow が定員 1 の "Free Local Test" を埋める間も「受付中」のままの、この spec 専用の券種。
  const ticketName = "Mobile Browse Local Test";
  const eventList = new EventListPage(page);
  const eventDetail = new EventDetailPage(page);
  const viewport = page.viewportSize();
  if (!viewport) throw new Error("viewport is required");

  await eventList.goto();
  await expect(eventList.heading).toBeVisible();
  await eventList.openEvent(eventName);
  await expect(eventDetail.heading(eventName)).toBeVisible();
  // 申込の操作は、Clerk が未ログインと確かめるまで押せない「処理中…」のボタンで出る。
  // Clerk の読み込みは CI で数秒かかることがあるので、読み込みの完了を待ってから操作を見る。
  await clerk.loaded({ page });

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
