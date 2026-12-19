import { clerk } from "@clerk/testing/playwright";
import { expect } from "@playwright/test";
import { e2eUserEmail, test } from "../fixtures/clerk-fixtures";
import { AdminEventCreatePage } from "../pages/admin-event-create-page";

test("admin creates events as drafts and sees field errors under each field", async ({ page }) => {
  const createPage = new AdminEventCreatePage(page);

  await createPage.goto();
  await clerk.loaded({ page });
  await clerk.signIn({ page, emailAddress: e2eUserEmail() });
  await expect(createPage.heading).toBeVisible({ timeout: 15_000 });

  // 作成したばかりのイベントには券種がないので、公開は選べず、理由が選択欄に結ばれている。
  await expect(createPage.publishedOption).toBeDisabled();
  await expect(createPage.publicationStatus).toHaveAccessibleDescription(
    "公開は、作成後にチケットタブで券種を追加してから基本情報で行えます。",
  );

  await createPage.name.fill("E2E 項目エラーの確認");
  await createPage.startsAt.fill("2027-05-01T18:00");
  await createPage.endsAt.fill("2027-05-01T10:00");
  await createPage.submitButton.click();

  const endsAtError = "開催終了日時は開始日時より後にしてください";
  await expect(createPage.endsAt).toHaveAttribute("aria-invalid", "true");
  await expect(createPage.endsAt).toHaveAccessibleDescription(endsAtError);
  await expect(createPage.startsAt).toHaveAttribute("aria-invalid", "false");
  await expect(createPage.name).toHaveAttribute("aria-invalid", "false");
  // 項目の下のエラーだけが出て、フォーム全体の Alert は出ない。
  await expect(page.getByRole("alert")).toHaveText([endsAtError]);
  await expect(page).toHaveURL(/\/events\/create$/);
});
