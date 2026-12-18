import type { Locator, Page } from "@playwright/test";

const adminBaseURL = "http://localhost:8788";

export class AdminCheckInPage {
  constructor(private readonly page: Page) {}

  get qrModeButton(): Locator {
    return this.page.getByRole("button", { name: "QRで受付" });
  }

  get confirmPanel(): Locator {
    return this.page.getByRole("region", { name: "照合" });
  }

  async goto(eventId: number) {
    await this.page.goto(`${adminBaseURL}/check-in?event=${eventId}`);
  }

  async lookUp(code: string) {
    await this.page.getByLabel("QRコードの内容").fill(code);
    await this.page.getByRole("button", { name: "照会" }).click();
  }
}
