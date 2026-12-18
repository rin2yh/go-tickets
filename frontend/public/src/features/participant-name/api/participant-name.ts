import { Result } from "@praha/byethrow";

type TokenGetter = () => Promise<string | null>;

export function saveParticipantName(getToken: TokenGetter, name: string) {
  return Result.pipe(
    Result.try({
      try: async () => {
        const token = await getToken();
        return fetch("/api/profile", {
          method: "PUT",
          headers: {
            Authorization: `Bearer ${token ?? ""}`,
            "Content-Type": "application/json",
          },
          body: JSON.stringify({ name }),
        });
      },
      catch: (error) =>
        error instanceof Error ? error : new Error("保存に失敗しました", { cause: error }),
    }),
    Result.andThen((response) => {
      if (!response.ok) return Result.fail(new Error("参加者名を保存できません"));

      return Result.try({
        try: async () => {
          const payload: { name: string } = await response.json();
          return payload.name;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("保存に失敗しました", { cause: error }),
      });
    }),
  );
}
