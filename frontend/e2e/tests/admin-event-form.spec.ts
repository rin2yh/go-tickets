import { clerk } from "@clerk/testing/playwright";
import { expect } from "@playwright/test";
import { e2eUserEmail, test } from "../fixtures/clerk-fixtures";
import { AdminEventCreatePage } from "../pages/admin-event-create-page";

test("admin sees missing event datetimes under each field before creating a published event", async ({
  page,
}) => {
  const createPage = new AdminEventCreatePage(page);

  await createPage.goto();
  await clerk.loaded({ page });
  await clerk.signIn({ page, emailAddress: e2eUserEmail });
  await expect(createPage.heading).toBeVisible({ timeout: 15_000 });

  await createPage.name.fill("E2E 項目エラーの確認");
  await createPage.description.fill("公開時の必須項目を確かめるイベント");
  await createPage.publicationStatus.selectOption("published");
  await createPage.submitButton.click();

  const startsAtError = "公開するイベントには開催開始日時が必要です";
  const endsAtError = "公開するイベントには開催終了日時が必要です";
  await expect(createPage.startsAt).toHaveAttribute("aria-invalid", "true");
  await expect(createPage.startsAt).toHaveAccessibleDescription(startsAtError);
  await expect(createPage.endsAt).toHaveAttribute("aria-invalid", "true");
  await expect(createPage.endsAt).toHaveAccessibleDescription(endsAtError);
  await expect(createPage.name).toHaveAttribute("aria-invalid", "false");
  // 項目の下のエラー 2 件だけが出て、フォーム全体の Alert は出ない。
  await expect(page.getByRole("alert")).toHaveText([startsAtError, endsAtError]);
  await expect(page).toHaveURL(/\/events\/create$/);
});
