import { queryOptions } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import { fetchPublicEvent, fetchPublicEvents } from "./public-event";

// 一覧と詳細は "public-events" の下に分ける。詳細だけを取り直せるよう、詳細のキーに eventId を含める。
export const publicEventListKey = () => ["public-events", "list"] as const;

export const publicEventKey = (eventId: number) => ["public-events", "detail", eventId] as const;

export const publicEventsQueryOptions = () =>
  queryOptions({
    queryKey: publicEventListKey(),
    queryFn: async () => {
      const result = await fetchPublicEvents();
      if (Result.isFailure(result)) throw result.error;
      return result.value;
    },
  });

export const publicEventQueryOptions = (eventId: number) =>
  queryOptions({
    queryKey: publicEventKey(eventId),
    queryFn: async () => {
      const result = await fetchPublicEvent(eventId);
      if (Result.isFailure(result)) throw result.error;
      return result.value;
    },
  });
