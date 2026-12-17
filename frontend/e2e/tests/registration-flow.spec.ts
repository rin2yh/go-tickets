import { clerk } from "@clerk/testing/playwright";
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { test } from "../fixtures/clerk-fixtures";
import { EventDetailPage } from "../pages/event-detail-page";
import { EventListPage } from "../pages/event-list-page";
import { MyTicketsPage } from "../pages/my-tickets-page";

async function expectSignedIn(page: Page) {
  const main = page.getByRole("main");
  const nameForm = main.getByRole("heading", { name: "参加者名を設定" });
  // Clerk reloads its session over the network after a full page navigation.
  await expect(nameForm.or(main.getByText("ログイン中"))).toBeVisible({ timeout: 15_000 });
  if (await nameForm.isVisible()) {
    await main.getByLabel("参加者名").fill("E2E Participant");
    await main.getByRole("button", { name: "保存して続ける" }).click();
  }
  await expect(main.getByText("ログイン中")).toBeVisible();
  await expect(main.getByText(/認証を読み込んでいます…|ログイン状態を確認しています…/)).toHaveCount(
    0,
  );
  await expect(page.getByRole("heading", { name: /sign in/i })).toHaveCount(0);
}

test("participant uses tickets across authenticated page transitions", async ({ page }) => {
  test.setTimeout(60_000);
  const eventName = "Go Conference Local Test";
  const ticketName = "Free Local Test";
  const eventList = new EventListPage(page);
  const eventDetail = new EventDetailPage(page);
  const myTickets = new MyTicketsPage(page);

  await test.step("Open the event and sign in", async () => {
    await eventList.goto();
    await expect(eventList.heading).toBeVisible();
    await eventList.openEvent(eventName);
    await expect(eventDetail.heading(eventName)).toBeVisible();
    await expect(eventDetail.status(ticketName, "受付中")).toBeVisible();
    await expect(eventDetail.remainingSeats(ticketName)).toBeVisible();
    await expect(eventDetail.signInToRegisterButton(ticketName)).toBeVisible();
    await clerk.loaded({ page });
    await clerk.signIn({ page, emailAddress: "go-tickets-e2e+clerk_test@example.com" });
    await expectSignedIn(page);
  });

  await test.step("Keep the signed-in experience across navigation and history", async () => {
    await myTickets.goto();
    await expect(page.getByRole("heading", { name: "自分のチケット" })).toBeVisible();
    await expectSignedIn(page);

    await page.goBack();
    await expect(eventDetail.heading(eventName)).toBeVisible();
    await expectSignedIn(page);

    await page.goForward();
    await expect(page.getByRole("heading", { name: "自分のチケット" })).toBeVisible();
    await expectSignedIn(page);

    await page.getByRole("link", { name: "Go Tickets" }).click();
    await expect(eventList.heading).toBeVisible();
    await eventList.openEvent(eventName);
    await expect(eventDetail.heading(eventName)).toBeVisible();
    await expectSignedIn(page);
  });

  await test.step("Change participant name", async () => {
    const main = page.getByRole("main");
    const updatedName = `Updated E2E Participant ${Date.now()}`;
    await main.getByRole("button", { name: "参加者名を変更" }).click();
    await main.getByLabel("参加者名").fill(updatedName);
    await main.getByRole("button", { name: "保存して続ける" }).click();
    await expect(main.getByText(updatedName)).toBeVisible();
  });

  await test.step("Register and cancel a ticket", async () => {
    await eventDetail.registerButton(ticketName).click();
    await expect(eventDetail.ticketRow(ticketName).getByText("申し込みました")).toBeVisible();
    await expect(eventDetail.status(ticketName, "申込済み")).toBeVisible();
    await expect(eventDetail.cancelButton(ticketName)).toBeEnabled();
    await expect(eventDetail.registerButton(ticketName)).toHaveCount(0);

    await myTickets.goto();
    await expectSignedIn(page);
    await expect(myTickets.registration(eventName, ticketName, "active")).toBeVisible();
    await myTickets.cancelButton(eventName, ticketName).click();
    await expect(myTickets.registration(eventName, ticketName, "cancelled")).toBeVisible();

    await page.goBack();
    await expect(eventDetail.heading(eventName)).toBeVisible();
    await expect(eventDetail.status(ticketName, "キャンセル済み")).toBeVisible();
    await expect(eventDetail.ticketRow(ticketName).getByText("再申込はできません")).toBeVisible();
    await page.goForward();
  });

  await test.step("Reload, then use browser history again", async () => {
    await page.reload();
    await expectSignedIn(page);
    await expect(myTickets.registration(eventName, ticketName, "cancelled")).toBeVisible();
    await page.goBack();
    await expect(eventDetail.heading(eventName)).toBeVisible();
    await expectSignedIn(page);
    await page.goForward();
    await expect(page.getByRole("heading", { name: "自分のチケット" })).toBeVisible();
    await expectSignedIn(page);
  });

  await test.step("Sign out and back in", async () => {
    await clerk.signOut({ page });
    await expect(page.getByRole("heading", { name: "イベント一覧" })).toBeVisible();
    await myTickets.goto();
    await expect(page.getByRole("heading", { name: /sign in/i })).toBeVisible();

    await clerk.signIn({ page, emailAddress: "go-tickets-e2e+clerk_test@example.com" });
    await expectSignedIn(page);
  });
});
