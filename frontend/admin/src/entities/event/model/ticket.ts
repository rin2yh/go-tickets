/** 項目の近くにエラーを出せる、チケット種別の入力項目。 */
export type TicketField = "name" | "capacity" | "registrationStartsAt" | "registrationEndsAt";

export type TicketFieldErrors = Partial<Record<TicketField, string>>;

export interface TicketTypeInput {
  name: string;
  capacity: number;
  registration_starts_at: string | null;
  registration_ends_at: string | null;
}

/** 特定の入力項目に結び付くチケット種別のエラー。1 つのコードが複数の項目を指すことがある。 */
export class TicketInputError extends Error {
  constructor(
    readonly fields: readonly TicketField[],
    message: string,
  ) {
    super(message);
  }
}

export const TICKET_NAME_MAX_LENGTH = 200;

/** 送信前に backend と同じ規則を確かめる。既存の種別では申込済み数を下回る定員も弾く。 */
export function validateTicketInput(input: TicketTypeInput, reserved = 0): TicketFieldErrors {
  const errors: TicketFieldErrors = {};
  const name = input.name.trim();
  if (name === "") errors.name = "種別名を入力してください";
  // backend と同じく、UTF-16 の長さではなく文字（コードポイント）の数で数える。
  else if ([...name].length > TICKET_NAME_MAX_LENGTH)
    errors.name = `種別名は${TICKET_NAME_MAX_LENGTH}文字以内で入力してください`;
  if (!Number.isInteger(input.capacity) || input.capacity < 0)
    errors.capacity = "定員は0以上の整数で入力してください";
  else if (input.capacity < reserved)
    errors.capacity = `申込済み数（${reserved}件）を下回る定員には変更できません`;
  if (
    input.registration_starts_at &&
    input.registration_ends_at &&
    new Date(input.registration_ends_at).getTime() <=
      new Date(input.registration_starts_at).getTime()
  )
    errors.registrationEndsAt = "受付終了日時は受付開始日時より後にしてください";
  return errors;
}
