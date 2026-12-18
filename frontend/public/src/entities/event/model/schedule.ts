import type { PublicEvent } from "../api/public-event";

const timeZone = "Asia/Tokyo";
const dateFormat = new Intl.DateTimeFormat("ja-JP", {
  timeZone,
  year: "numeric",
  month: "long",
  day: "numeric",
  weekday: "short",
});
const timeFormat = new Intl.DateTimeFormat("ja-JP", {
  timeZone,
  hour: "2-digit",
  minute: "2-digit",
});

function formatDateTime(value: Date) {
  return `${dateFormat.format(value)} ${timeFormat.format(value)}`;
}

// 開催日時が未登録なら null を返し、表示側で項目ごと省略する。
export function formatEventSchedule(event: Pick<PublicEvent, "starts_at" | "ends_at">) {
  if (!event.starts_at) return null;
  const startsAt = new Date(event.starts_at);
  if (!event.ends_at) return formatDateTime(startsAt);
  const endsAt = new Date(event.ends_at);
  if (dateFormat.format(startsAt) === dateFormat.format(endsAt))
    return `${formatDateTime(startsAt)}〜${timeFormat.format(endsAt)}`;
  return `${formatDateTime(startsAt)} 〜 ${formatDateTime(endsAt)}`;
}
