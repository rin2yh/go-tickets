import { queryOptions } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import { fetchWithToken, type TokenGetter } from "../../../shared/lib/network";

const LOAD_FAILURE_MESSAGE = "参加者を読み込めません";

interface RegistrationPage {
  items: { name: string; ticket_type_id: number; ticket_name: string; created_at: string }[];
  total: number;
  active: number;
  cancelled: number;
  capacity: number;
}

export function registrationsQueryOptions(
  eventId: string,
  status: "active" | "cancelled",
  ticket: string,
  page: number,
  getToken: TokenGetter,
) {
  function load() {
    return Result.pipe(
      fetchWithToken(
        getToken,
        LOAD_FAILURE_MESSAGE,
        `/api/admin/events/${eventId}/registrations?status=${status}&ticket=${ticket}&page=${page}`,
      ),
      Result.andThen((response) => {
        if (!response.ok) return Result.fail(new Error(LOAD_FAILURE_MESSAGE));

        return Result.try({
          try: async () => {
            const registrationPage: RegistrationPage = await response.json();
            return registrationPage;
          },
          catch: (error) => new Error(LOAD_FAILURE_MESSAGE, { cause: error }),
        });
      }),
    );
  }

  return queryOptions({
    queryKey: ["admin", "events", eventId, "registrations", status, ticket, page] as const,
    queryFn: async () => Result.unwrap(await load()),
    retry: false,
  });
}
