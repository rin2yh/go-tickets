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

export type ParticipantNameState = "pending" | "error" | "missing" | "ready";

const startFormat = new Intl.DateTimeFormat("ja-JP", {
  timeZone: "Asia/Tokyo",
  month: "long",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

// 「12月20日 10:00」の形にする。
export function formatRegistrationStart(value: string) {
  return startFormat.format(new Date(value));
}

const participantNameReasons: Record<ParticipantNameState, string | null> = {
  pending: null,
  ready: null,
  missing:
    "申し込むには参加者名の設定が必要です。ページ下部の「参加者名を設定」から登録してください。",
  error:
    "参加者情報を取得できないため申し込めません。ページ下部の「もう一度試す」から再取得してください。",
};

// 申込ボタンを押せない理由。重なったときは
// 申込済み/キャンセル済み > 受付終了 > 満席 > 受付前 > 参加者名未設定 の順で1つだけ返す。
export function registerBlockReason({
  ticket,
  eventEndsAt,
  now,
  registration,
  participantName,
}: {
  ticket: PublicTicketType;
  eventEndsAt: string | null;
  now: number;
  registration?: MyRegistration;
  participantName: ParticipantNameState;
}): string | null {
  return (
    registrationReason(registration) ??
    periodReason(ticket, eventEndsAt, now) ??
    participantNameReasons[participantName]
  );
}

function registrationReason(registration: MyRegistration | undefined) {
  if (registration?.status === "active") return "申込済みです";
  if (registration?.status === "cancelled") return "キャンセル済みのため再申込はできません";
  return null;
}

// 受付終了 > 満席 > 受付前 の順。
function periodReason(ticket: PublicTicketType, eventEndsAt: string | null, now: number) {
  const ends = ticket.registration_ends_at;
  const ended = [eventEndsAt, ends].some((value) => value && now >= Date.parse(value));
  if (ended) return "受付は終了しました";
  if (remainingSeats(ticket) === 0) return "満席のため申し込めません";
  const starts = ticket.registration_starts_at;
  if (!starts) return "受付開始日時は未定です";
  if (now < Date.parse(starts)) return `受付開始は ${formatRegistrationStart(starts)} から`;
  if (!ends) return "受付終了日時は未定です";
  return null;
}

// キャンセルボタンを押せない理由。受付済みの申込はサーバーもキャンセルを拒む。
export function cancelBlockReason(registration: Pick<MyRegistration, "checked_in_at">) {
  return registration.checked_in_at ? "受付済みのためキャンセルできません" : null;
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
