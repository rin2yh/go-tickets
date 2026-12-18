import type { Locator, Page } from "@playwright/test";

export class EventDetailPage {
  constructor(private readonly page: Page) {}

  heading(eventName: string): Locator {
    return this.page.getByRole("heading", { level: 1, name: eventName });
  }

  ticketRow(ticketName: string): Locator {
    return this.page
      .getByRole("listitem")
      .filter({ has: this.page.getByText(ticketName, { exact: true }) });
  }

  remainingSeats(ticketName: string): Locator {
    return this.ticketRow(ticketName).getByText(/^残席 \d+$/);
  }

  status(ticketName: string, status: string): Locator {
    return this.ticketRow(ticketName).getByText(status, { exact: true });
  }

  signInToRegisterButton(ticketName: string): Locator {
    return this.page.getByRole("button", { name: `${ticketName}をログインして申し込む` });
  }

  registerButton(ticketName: string): Locator {
    return this.page.getByRole("button", { name: `${ticketName}を申し込む`, exact: true });
  }

  cancelButton(ticketName: string): Locator {
    return this.page.getByRole("button", { name: `${ticketName}の申込をキャンセル` });
  }
}
