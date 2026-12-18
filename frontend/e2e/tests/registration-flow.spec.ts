import { clerk } from "@clerk/testing/playwright";
import { expect } from "@playwright/test";
import { afterApiResponses, type ApiCall } from "../fixtures/api-response";
import { e2eUserEmail, expectSignedIn, test } from "../fixtures/clerk-fixtures";
import { EventDetailPage } from "../pages/event-detail-page";
import { EventListPage } from "../pages/event-list-page";
import { MyTicketsPage } from "../pages/my-tickets-page";

// 操作ごとに、画面が結果を出す前に終わる API の往復。
const saveProfile: ApiCall[] = [{ method: "PUT", path: /^\/api\/profile$/ }];
// 申込・キャンセルのあと、画面は自分の申込（とイベントの残席）を取り直してから結果を出す。
const register: ApiCall[] = [
  { method: "POST", path: /^\/api\/registrations$/ },
  { method: "GET", path: /^\/api\/registrations$/ },
  { method: "GET", path: /^\/api\/events\/\d+$/ },
];
const cancelRegistration: ApiCall[] = [
  { method: "POST", path: /^\/api\/registrations\/cancel$/ },
  { method: "GET", path: /^\/api\/registrations$/ },
];
const loadRegistrations: ApiCall[] = [{ method: "GET", path: /^\/api\/registrations$/ }];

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
    await clerk.signIn({ page, emailAddress: e2eUserEmail });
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
    await afterApiResponses(page, saveProfile, () =>
      main.getByRole("button", { name: "保存して続ける" }).click(),
    );
    await expect(main.getByText(updatedName)).toBeVisible();
  });

  await test.step("Register and cancel a ticket", async () => {
    await afterApiResponses(page, register, () => eventDetail.registerButton(ticketName).click());
    await expect(eventDetail.ticketRow(ticketName).getByText("申し込みました")).toBeVisible();
    await expect(eventDetail.status(ticketName, "申込済み")).toBeVisible();
    await expect(eventDetail.cancelButton(ticketName)).toBeEnabled();
    await expect(eventDetail.registerButton(ticketName)).toHaveCount(0);

    await afterApiResponses(page, loadRegistrations, () => myTickets.goto());
    await expectSignedIn(page);
    await expect(myTickets.registration(eventName, ticketName, "active")).toBeVisible();
    await afterApiResponses(page, cancelRegistration, () =>
      myTickets.cancelButton(eventName, ticketName).click(),
    );
    await expect(myTickets.registration(eventName, ticketName, "cancelled")).toBeVisible();

    await page.goBack();
    await expect(eventDetail.heading(eventName)).toBeVisible();
    await expect(eventDetail.status(ticketName, "キャンセル済み")).toBeVisible();
    await expect(eventDetail.registerButton(ticketName)).toBeDisabled();
    await expect(eventDetail.registerButton(ticketName)).toHaveAccessibleDescription(
      "キャンセル済みのため再申込はできません",
    );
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

    await clerk.signIn({ page, emailAddress: e2eUserEmail });
    await expectSignedIn(page);
  });
});
