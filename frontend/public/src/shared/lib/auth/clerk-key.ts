import { Result } from "@praha/byethrow";
import { queryOptions } from "@tanstack/react-query";

export function fetchClerkKey() {
  return Result.pipe(
    Result.try({
      try: () => fetch("/api/auth/config"),
      catch: (error) =>
        error instanceof Error ? error : new Error("認証設定を取得できません", { cause: error }),
    }),
    Result.andThen((response) => {
      if (!response.ok) {
        return Result.fail(new Error(`認証設定を取得できません (${response.status})`));
      }

      return Result.try({
        try: async () => {
          const config: { publishableKey: string } = await response.json();
          return config.publishableKey;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error("認証設定を取得できません", { cause: error }),
      });
    }),
  );
}

export const clerkKeyQueryOptions = () =>
  queryOptions({
    queryKey: ["auth-config", "clerk-key"] as const,
    staleTime: Number.POSITIVE_INFINITY,
    queryFn: async () => {
      const result = await fetchClerkKey();
      if (Result.isFailure(result)) throw result.error;
      return result.value;
    },
  });
