import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { CheckInPage } from "../pages/check-in";

export const Route = createFileRoute("/check-in")({
  // oxlint-disable-next-line no-restricted-types
  validateSearch: (search: Record<string, unknown>): CheckInSearch => ({
    event: /^[1-9]\d*$/.test(String(search.event ?? "")) ? String(search.event) : undefined,
    q: typeof search.q === "string" && search.q !== "" ? search.q.slice(0, 100) : undefined,
    page: Math.floor(Number(search.page)) > 1 ? Math.floor(Number(search.page)) : undefined,
  }),
  component: CheckInRoute,
});

interface CheckInSearch {
  event?: string;
  q?: string;
  page?: number;
}

function CheckInRoute() {
  const search = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  return (
    <CheckInPage
      eventId={search.event ?? ""}
      q={search.q ?? ""}
      page={search.page ?? 1}
      onSearchChange={(next) => void navigate({ search: (old) => ({ ...old, ...next }) })}
    />
  );
}
