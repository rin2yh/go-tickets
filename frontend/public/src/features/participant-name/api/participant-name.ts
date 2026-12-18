import { Result } from "@praha/byethrow";

type TokenGetter = () => Promise<string | null>;

export const participantNameMaxLength = 100;

// 参加者名の項目に出すエラー。これ以外の Error はフォーム全体に出す。
export class ParticipantNameInputError extends Error {}

const tooLongMessage = `参加者名は${participantNameMaxLength}文字以内で入力してください`;

const fieldErrorMessages: Record<string, string> = {
  invalid_name: "参加者名を1〜100文字で入力してください",
};

const formErrorMessages: Record<string, string> = {
  profile_unavailable: "参加者名を保存できません。しばらくしてから再度お試しください",
};

const defaultFormError = "参加者名を保存できません";
const networkFormError = "保存に失敗しました。通信環境を確認して再度お試しください";

// 送信前にクライアント側で確かめる。問題がなければ undefined を返す。
export function validateParticipantName(name: string): string | undefined {
  const normalized = name.trim();
  if (!normalized) return "参加者名を入力してください";
  // backend と同じく、コードポイント単位で数える。
  if ([...normalized].length > participantNameMaxLength) return tooLongMessage;
  return undefined;
}

function errorFromCode(code?: string) {
  const fieldError = code && fieldErrorMessages[code];
  if (fieldError) return new ParticipantNameInputError(fieldError);
  return new Error((code && formErrorMessages[code]) || defaultFormError);
}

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
        error instanceof Error ? error : new Error(networkFormError, { cause: error }),
    }),
    Result.andThen((response) => {
      if (!response.ok) {
        return Result.pipe(
          Result.try({
            try: async () => {
              const payload: { error?: string } = await response.json();
              return payload.error;
            },
            catch: (error) =>
              error instanceof Error ? error : new Error(defaultFormError, { cause: error }),
          }),
          Result.orElse(() => Result.succeed(undefined)),
          Result.andThen((code) => Result.fail(errorFromCode(code))),
        );
      }

      return Result.try({
        try: async () => {
          const payload: { name: string } = await response.json();
          return payload.name;
        },
        catch: (error) =>
          error instanceof Error ? error : new Error(networkFormError, { cause: error }),
      });
    }),
  );
}
