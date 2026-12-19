import { createFileRoute } from "@tanstack/react-router";
import { EventBasicPage } from "../pages/event-basic";

export const Route = createFileRoute("/events/$eventId/")({ component: EventBasicRoute });
function EventBasicRoute() {
  return <EventBasicPage eventId={Route.useParams().eventId} />;
}
