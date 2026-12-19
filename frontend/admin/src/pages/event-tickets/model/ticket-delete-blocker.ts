import { deleteErrorMessage, type Event, type TicketType } from "../../../entities/event";

/** 削除できない券種なら理由を返す。削除できるなら空文字。 */
export function ticketDeleteBlocker(event: Event, ticket: TicketType): string {
  if ((ticket.registration_count ?? 0) > 0) return deleteErrorMessage("has_registrations");
  if (event.publication_status === "published" && event.ticket_types.length === 1)
    return deleteErrorMessage("last_ticket_of_published_event");
  return "";
}
