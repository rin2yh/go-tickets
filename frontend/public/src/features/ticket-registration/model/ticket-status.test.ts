import { describe, expect, it } from "vitest";
import type { PublicTicketType } from "../../../entities/event";
import type { MyRegistration } from "../api/registration";
import {
  availabilityStatus,
  cancelBlockReason,
  type ParticipantNameState,
  registerBlockReason,
  remainingSeats,
  ticketStatus,
} from "./ticket-status";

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
    const registration = {
      ticket_type_id: 7,
      event_name: "Event",
      ticket_name: "General",
      checked_in_at: null,
    };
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

function myRegistration(status: MyRegistration["status"], checkedInAt: string | null = null) {
  return {
    ticket_type_id: 7,
    event_name: "Event",
    ticket_name: "General",
    status,
    checked_in_at: checkedInAt,
  } satisfies MyRegistration;
}

describe("申込を押せない理由", () => {
  const notStarted = { ...ticket, registration_starts_at: "2028-01-20T01:00:00Z" };
  const soldOut = { ...ticket, reserved: 10 };
  it.each<{
    name: string;
    input: PublicTicketType;
    ends?: string | null;
    mine?: MyRegistration;
    participantName?: ParticipantNameState;
    want: string | null;
  }>([
    { name: "押せる", input: ticket, want: null },
    { name: "申込済み", input: soldOut, mine: myRegistration("active"), want: "申込済みです" },
    {
      name: "キャンセル済みは受付終了より優先",
      input: ticket,
      ends: "2027-12-31T00:00:00Z",
      mine: myRegistration("cancelled"),
      want: "キャンセル済みのため再申込はできません",
    },
    {
      name: "イベント終了",
      input: ticket,
      ends: "2027-12-31T00:00:00Z",
      want: "受付は終了しました",
    },
    {
      name: "受付終了は満席より優先",
      input: { ...soldOut, registration_ends_at: "2027-12-31T12:00:00Z" },
      want: "受付は終了しました",
    },
    {
      name: "満席は受付前より優先",
      input: { ...notStarted, reserved: 10 },
      want: "満席のため申し込めません",
    },
    { name: "受付前は開始日時を示す", input: notStarted, want: "受付開始は 1月20日 10:00 から" },
    {
      name: "受付前は参加者名未設定より優先",
      input: notStarted,
      participantName: "missing",
      want: "受付開始は 1月20日 10:00 から",
    },
    {
      name: "受付開始日時が未定",
      input: { ...ticket, registration_starts_at: null },
      want: "受付開始日時は未定です",
    },
    {
      name: "参加者名未設定",
      input: ticket,
      participantName: "missing",
      want: expect.stringContaining("参加者名の設定が必要です"),
    },
    {
      name: "参加者情報の取得失敗",
      input: ticket,
      participantName: "error",
      want: expect.stringContaining("参加者情報を取得できない"),
    },
    {
      name: "参加者名の取得中は理由にしない",
      input: ticket,
      participantName: "pending",
      want: null,
    },
  ])("$name", ({ input, ends = eventEndsAt, mine, participantName = "ready", want }) => {
    expect(
      registerBlockReason({
        ticket: input,
        eventEndsAt: ends,
        now,
        registration: mine,
        participantName,
      }),
    ).toEqual(want);
  });

  it("時刻が受付開始を過ぎると理由がなくなる", () => {
    const startsAt = Date.parse("2028-01-01T00:00:30Z");
    const input = { ...ticket, registration_starts_at: new Date(startsAt).toISOString() };
    const reason = (at: number) =>
      registerBlockReason({ ticket: input, eventEndsAt, now: at, participantName: "ready" });
    expect(reason(now)).toBe("受付開始は 1月1日 09:00 から");
    expect(reason(startsAt)).toBeNull();
  });
});

describe("キャンセルを押せない理由", () => {
  it.each([
    { name: "未受付", input: myRegistration("active"), want: null },
    {
      name: "受付済み",
      input: myRegistration("active", "2028-01-01 00:00:00"),
      want: "受付済みのためキャンセルできません",
    },
  ])("$name", ({ input, want }) => {
    expect(cancelBlockReason(input)).toBe(want);
  });
});
