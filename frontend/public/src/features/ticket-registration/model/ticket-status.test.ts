import { describe, expect, it } from "vitest";
import type { PublicTicketType } from "../../../entities/event";
import { availabilityStatus, remainingSeats, ticketStatus } from "./ticket-status";

const now = Date.parse("2028-01-01T00:00:00Z");
const ticket: PublicTicketType = {
  id: 7,
  name: "General",
  capacity: 10,
  reserved: 6,
  registration_starts_at: "2027-12-31T00:00:00Z",
  registration_ends_at: "2028-01-02T00:00:00Z",
};
const eventEndsAt = "2028-01-03T00:00:00Z";

describe("券種の受付状態", () => {
  it.each([
    { name: "時刻未確定", input: ticket, at: null, ends: eventEndsAt, want: "確認中" },
    { name: "受付中", input: ticket, at: now, ends: eventEndsAt, want: "受付中" },
    {
      name: "受付開始前",
      input: { ...ticket, registration_starts_at: "2028-01-01T00:00:01Z" },
      at: now,
      ends: eventEndsAt,
      want: "受付前",
    },
    {
      name: "受付期間が未登録",
      input: { ...ticket, registration_starts_at: null },
      at: now,
      ends: eventEndsAt,
      want: "受付前",
    },
    {
      name: "受付期間の終了後",
      input: { ...ticket, registration_ends_at: "2028-01-01T00:00:00Z" },
      at: now,
      ends: eventEndsAt,
      want: "受付終了",
    },
    {
      name: "イベント終了後",
      input: ticket,
      at: now,
      ends: "2027-12-31T12:00:00Z",
      want: "受付終了",
    },
    { name: "満席", input: { ...ticket, reserved: 10 }, at: now, ends: null, want: "満席" },
  ])("$name なら $want", ({ input, at, ends, want }) => {
    expect(availabilityStatus(input, ends, at)).toBe(want);
  });

  it("本人の申込履歴を受付状態より優先する", () => {
    const soldOut = { ...ticket, reserved: 10 };
    const registration = { ticket_type_id: 7, event_name: "Event", ticket_name: "General" };
    expect(ticketStatus(soldOut, eventEndsAt, now, [{ ...registration, status: "active" }])).toBe(
      "申込済み",
    );
    expect(ticketStatus(ticket, eventEndsAt, now, [{ ...registration, status: "cancelled" }])).toBe(
      "キャンセル済み",
    );
    expect(
      ticketStatus(ticket, eventEndsAt, now, [
        { ...registration, ticket_type_id: 8, status: "active" },
      ]),
    ).toBe("受付中");
  });

  it("残席は超過予約でも負数にしない", () => {
    expect(remainingSeats({ capacity: 3, reserved: 5 })).toBe(0);
  });
});
