import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { EventRegistrationsPage } from "../pages/event-registrations";

// status・ticket・page は親のルート（/events/$eventId）の validateSearch で解釈したものを使う。
export const Route = createFileRoute("/events/$eventId/registrations")({
  component: EventRegistrationsRoute,
});

function EventRegistrationsRoute() {
  const { eventId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  return (
    <EventRegistrationsPage
      eventId={eventId}
      status={search.status}
      ticket={search.ticket}
      page={search.page}
      onSearchChange={(next) => void navigate({ search: (old) => ({ ...old, ...next }) })}
    />
  );
}
