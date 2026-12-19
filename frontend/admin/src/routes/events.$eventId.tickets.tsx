import { createFileRoute } from "@tanstack/react-router";
import { EventTicketsPage } from "../pages/event-tickets";

export const Route = createFileRoute("/events/$eventId/tickets")({ component: EventTicketsRoute });
function EventTicketsRoute() {
  return <EventTicketsPage eventId={Route.useParams().eventId} />;
}
