import type { Locator, Page } from "@playwright/test";

const adminBaseURL = "http://localhost:8788";

export class AdminEventCreatePage {
  constructor(private readonly page: Page) {}

  get heading(): Locator {
    return this.page.getByRole("heading", { name: "イベントを作成" });
  }

  get name(): Locator {
    return this.page.getByLabel("イベント名");
  }

  get description(): Locator {
    return this.page.getByLabel("イベント説明（Markdown）");
  }

  get startsAt(): Locator {
    return this.page.getByLabel("開催開始日時（JST）");
  }

  get endsAt(): Locator {
    return this.page.getByLabel("開催終了日時（JST）");
  }

  get publicationStatus(): Locator {
    return this.page.getByLabel("公開状態");
  }

  get publishedOption(): Locator {
    return this.publicationStatus.getByRole("option", { name: "公開" });
  }

  get submitButton(): Locator {
    return this.page.getByRole("button", { name: "イベントを作成" });
  }

  async goto() {
    await this.page.goto(`${adminBaseURL}/events/create`);
  }
}
