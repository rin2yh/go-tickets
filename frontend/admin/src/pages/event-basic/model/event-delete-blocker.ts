import { deleteErrorMessage, type Event } from "../../../entities/event";

/** 削除できないイベントなら理由を返す。削除できるなら空文字。 */
export function eventDeleteBlocker(event: Event): string {
  if (event.publication_status === "published") return deleteErrorMessage("event_published");
  const hasRegistrations = event.ticket_types.some(
    (ticket) => (ticket.registration_count ?? 0) > 0,
  );
  return hasRegistrations ? deleteErrorMessage("has_registrations") : "";
}
