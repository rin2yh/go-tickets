import { useEffect, useState } from "react";
import type { PublicTicketType } from "../../../entities/event";
import type { MyRegistration } from "../api/registration";

export type TicketStatus =
  | "確認中"
  | "受付前"
  | "受付中"
  | "受付終了"
  | "満席"
  | "申込済み"
  | "キャンセル済み";

export function remainingSeats(ticket: Pick<PublicTicketType, "capacity" | "reserved">) {
  return Math.max(0, ticket.capacity - ticket.reserved);
}

// 受付期間と残席だけで決まる状態。now が null の間は時刻未確定として扱う。
export function availabilityStatus(
  ticket: PublicTicketType,
  eventEndsAt: string | null,
  now: number | null,
): TicketStatus {
  if (now === null) return "確認中";
  if (eventEndsAt && now >= Date.parse(eventEndsAt)) return "受付終了";
  const starts = ticket.registration_starts_at;
  const ends = ticket.registration_ends_at;
  if (!starts || !ends || now < Date.parse(starts)) return "受付前";
  if (now >= Date.parse(ends)) return "受付終了";
  if (remainingSeats(ticket) === 0) return "満席";
  return "受付中";
}

// 本人の申込履歴があれば、受付状態より優先して表示する。
export function ticketStatus(
  ticket: PublicTicketType,
  eventEndsAt: string | null,
  now: number | null,
  registrations: MyRegistration[],
): TicketStatus {
  const registration = registrations.find((item) => item.ticket_type_id === ticket.id);
  if (registration?.status === "active") return "申込済み";
  if (registration?.status === "cancelled") return "キャンセル済み";
  return availabilityStatus(ticket, eventEndsAt, now);
}

export function useCurrentTime() {
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    const update = () => setNow(Date.now());
    update();
    const timer = window.setInterval(update, 30_000);
    return () => window.clearInterval(timer);
  }, []);
  return now;
}
