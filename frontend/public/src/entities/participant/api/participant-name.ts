import { Result } from "@praha/byethrow";
import { fetchWithToken, type TokenGetter } from "../../../shared/lib/network";

const failureMessage = "参加者情報を取得できません";

export function fetchParticipantName(getToken: TokenGetter) {
  return Result.pipe(
    fetchWithToken(getToken, failureMessage, "/api/profile"),
    Result.andThen((response) => {
      if (!response.ok) {
        return Result.fail(new Error(`${failureMessage} (${response.status})`));
      }

      return Result.try({
        try: async () => {
          const payload: { name?: string } = await response.json();
          return payload.name || "";
        },
        catch: (error) => new Error(failureMessage, { cause: error }),
      });
    }),
  );
}
