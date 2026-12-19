import type { Event, TicketType } from "../../../entities/event";

export interface PublishBlocker {
  id: number;
  label: string;
}

/** 公開を選んでいるとき、券種がないことか、受付期間が未設定の券種ごとの不足を返す。下書きなら何も返さない。 */
export function findPublishBlockers(
  tickets: readonly TicketType[],
  status: Event["publication_status"],
): PublishBlocker[] {
  if (status !== "published") return [];
  if (tickets.length === 0)
    return [{ id: 0, label: "券種がありません（チケットタブで券種を追加してください）" }];
  return tickets
    .filter((ticket) => !ticket.registration_starts_at || !ticket.registration_ends_at)
    .map((ticket) => ({ id: ticket.id, label: `「${ticket.name}」の受付開始・終了日時` }));
}
