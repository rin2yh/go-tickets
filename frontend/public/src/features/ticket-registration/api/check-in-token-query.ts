import { Result } from "@praha/byethrow";
import { queryOptions } from "@tanstack/react-query";
import type { TokenGetter } from "../../../shared/lib/network";
import { fetchCheckInToken } from "./check-in-token";

export const checkInTokenKey = (userId: string, ticketTypeId: number) =>
  ["check-in-token", userId, ticketTypeId] as const;

// 同じ申込には同じトークンが返るため、開き直したときはキャッシュを先に見せて裏で取り直す。
export const checkInTokenQueryOptions = (
  userId: string,
  ticketTypeId: number,
  getToken: TokenGetter,
) =>
  queryOptions({
    queryKey: checkInTokenKey(userId, ticketTypeId),
    queryFn: async () => {
      const result = await fetchCheckInToken(getToken, ticketTypeId);
      if (Result.isFailure(result)) throw result.error;
      return result.value;
    },
    retry: false,
  });
