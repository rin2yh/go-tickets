import { clerk } from "@clerk/testing/playwright";
import { expect } from "@playwright/test";
import { afterApiResponses, type ApiCall } from "../fixtures/api-response";
import { e2eUserEmail, expectSignedIn, test } from "../fixtures/clerk-fixtures";
import { AdminCheckInPage } from "../pages/admin-check-in-page";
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
// Admin の照会と受付の確定。
const resolveCheckInToken: ApiCall[] = [
  { method: "POST", path: /^\/api\/admin\/events\/\d+\/check-in-tokens\/resolve$/ },
];
const confirmCheckIn: ApiCall[] = [
  { method: "PUT", path: /^\/api\/admin\/events\/\d+\/registrations\/\d+\/check-in$/ },
];

// カメラ読み取りは vitest で確かめ、E2E では QR の下の手入力用コードを Admin に入力する。
test("participant shows a check-in QR and staff checks them in on Admin", async ({
  page,
  context,
}) => {
  test.setTimeout(90_000);
  const eventName = "Go Conference Local Test";
  const checkInTicket = "QR Check-in Local Test";
  const cancelTicket = "QR Cancel Local Test";
  const participantName = `QR E2E Participant ${Date.now()}`;
  const eventList = new EventListPage(page);
  const eventDetail = new EventDetailPage(page);
  const myTickets = new MyTicketsPage(page);
  let manualCode = "";

  await test.step("Register two tickets on Public", async () => {
    await eventList.goto();
    await eventList.openEvent(eventName);
    await expect(eventDetail.heading(eventName)).toBeVisible();
    await clerk.loaded({ page });
    await clerk.signIn({ page, emailAddress: e2eUserEmail() });
    await expectSignedIn(page);

    const main = page.getByRole("main");
    await main.getByRole("button", { name: "参加者名を変更" }).click();
    await main.getByLabel("参加者名").fill(participantName);
    await afterApiResponses(page, saveProfile, () =>
      main.getByRole("button", { name: "保存して続ける" }).click(),
    );
    await expect(main.getByText(participantName)).toBeVisible();

    for (const ticketName of [checkInTicket, cancelTicket]) {
      await afterApiResponses(page, register, () => eventDetail.registerButton(ticketName).click());
      await expect(eventDetail.status(ticketName, "申込済み")).toBeVisible();
    }
  });

  await test.step("Show the QR and manual code on My tickets", async () => {
    await myTickets.goto();
    await expectSignedIn(page);
    const tokenResponse = page.waitForResponse(
      (response) => response.url().endsWith("/api/check-in-token") && response.ok(),
    );
    await myTickets.showQrButton(eventName, checkInTicket).click();
    const body: { token: string } = await (await tokenResponse).json();
    manualCode = body.token;
    await expect(myTickets.qrCode(eventName, checkInTicket)).toBeVisible();
    // QR の下に、読み取れないとき受付で伝える手入力用コードが出る。
    await expect(page.getByText(manualCode, { exact: true })).toBeVisible();
  });

  await test.step("Cancelling a registration hides its QR", async () => {
    await myTickets.showQrButton(eventName, cancelTicket).click();
    await expect(myTickets.qrCode(eventName, cancelTicket)).toBeVisible();
    await afterApiResponses(page, cancelRegistration, () =>
      myTickets.cancelButton(eventName, cancelTicket).click(),
    );
    await expect(myTickets.registration(eventName, cancelTicket, "cancelled")).toBeVisible();
    await expect(myTickets.qrCode(eventName, cancelTicket)).toHaveCount(0);
    await expect(myTickets.showQrButton(eventName, cancelTicket)).toHaveCount(0);
  });

  await test.step("Check in with the manual code on Admin", async () => {
    const adminPage = await context.newPage();
    const checkIn = new AdminCheckInPage(adminPage);
    // Cookie はポートで分かれないため、Public でのログインが Admin にも効いている。
    await checkIn.goto(1);
    await expect(adminPage.getByRole("heading", { name: "チェックイン" })).toBeVisible({
      timeout: 15_000,
    });

    await checkIn.qrModeButton.click();
    // エラー文言は Alert に文字を直接入れて表示するため、1文字ずつ折り返して縦書きにならないことも確かめる。
    await afterApiResponses(adminPage, resolveCheckInToken, () =>
      checkIn.lookUp("not-a-registered-check-in-code"),
    );
    const notFound = adminPage
      .getByRole("alert")
      .filter({ hasText: "QRコードが見つかりません。内容を確かめて読み取り直してください" });
    await expect(notFound).toBeVisible();
    const notFoundBox = await notFound.boundingBox();
    expect(notFoundBox?.width).toBeGreaterThan(200);
    // text-sm の行の高さ 20px の 3 行分。縦書きになると文字数ぶんの高さになる。
    expect(notFoundBox?.height).toBeLessThan(60);

    await afterApiResponses(adminPage, resolveCheckInToken, () => checkIn.lookUp(manualCode));
    await expect(checkIn.confirmPanel.getByText(participantName)).toBeVisible();
    await expect(checkIn.confirmPanel.getByText(checkInTicket)).toBeVisible();
    await afterApiResponses(adminPage, confirmCheckIn, () =>
      checkIn.confirmPanel.getByRole("button", { name: "受付を確定" }).click(),
    );
    await expect(checkIn.confirmPanel.getByRole("status")).toContainText("受付しました");

    await checkIn.confirmPanel.getByRole("button", { name: "次を読み取る" }).click();
    await afterApiResponses(adminPage, resolveCheckInToken, () => checkIn.lookUp(manualCode));
    await expect(checkIn.confirmPanel.getByText(/^受付済み（/)).toBeVisible();
    await expect(checkIn.confirmPanel.getByRole("button", { name: "受付を確定" })).toHaveCount(0);
    await adminPage.close();
  });

  await test.step("A checked-in registration cannot be cancelled on Public", async () => {
    await page.reload();
    await expectSignedIn(page);
    // 押してから断るのではなく、最初から押せず、理由がボタンに結ばれて見えている。
    const cancel = myTickets.cancelButton(eventName, checkInTicket);
    await expect(cancel).toBeDisabled();
    await expect(cancel).toHaveAccessibleDescription("受付済みのためキャンセルできません");
    await expect(
      page.getByText("受付済みのためキャンセルできません", { exact: true }),
    ).toBeVisible();
    await expect(myTickets.registration(eventName, checkInTicket, "active")).toBeVisible();
  });
});
