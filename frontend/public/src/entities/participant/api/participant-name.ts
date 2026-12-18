import { Result } from "@praha/byethrow";
import { NetworkError } from "../../../shared/lib/network";

type TokenGetter = () => Promise<string | null>;

export function fetchParticipantName(getToken: TokenGetter) {
  return Result.pipe(
    Result.try({
      try: () => getToken(),
      catch: (error) => new Error("参加者情報を取得できません", { cause: error }),
    }),
    Result.andThen((token) =>
      Result.try({
        try: () =>
          fetch("/api/profile", {
            headers: { Authorization: `Bearer ${token ?? ""}` },
          }),
        catch: (error) => new NetworkError(error),
      }),
    ),
    Result.andThen((response) => {
      if (!response.ok) {
        return Result.fail(new Error(`参加者情報を取得できません (${response.status})`));
      }

      return Result.try({
        try: async () => {
          const payload: { name?: string } = await response.json();
          return payload.name || "";
        },
        catch: (error) => new Error("参加者情報を取得できません", { cause: error }),
      });
    }),
  );
}
