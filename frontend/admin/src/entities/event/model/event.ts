export interface TicketType {
  id: number;
  name: string;
  capacity: number;
  reserved: number;
  registration_starts_at: string | null;
  registration_ends_at: string | null;
  /** 取消済みを含む申込数。管理 API のみが返す。 */
  registration_count?: number;
}

export interface Event {
  id: number;
  name: string;
  description: string;
  starts_at: string | null;
  ends_at: string | null;
  venue_name: string | null;
  venue_address: string | null;
  publication_status: "draft" | "published";
  ticket_types: TicketType[];
}

export type EventSummary = Pick<Event, "id" | "name" | "starts_at" | "publication_status">;
export type EventInput = Omit<Event, "id" | "ticket_types">;

/** 項目の下にエラーを出せる、イベントの入力項目。 */
export type EventField = "name" | "description" | "startsAt" | "endsAt" | "publicationStatus";

export type EventFieldErrors = Partial<Record<EventField, string>>;

/** 特定の入力項目に結び付くエラー。画面は全体の欄ではなく、その項目の下に出す。1 つのコードが複数の項目を指すことがある。 */
export class EventInputError extends Error {
  constructor(
    readonly fields: readonly EventField[],
    message: string,
  ) {
    super(message);
  }
}

export const EVENT_NAME_MAX_LENGTH = 200;

/** 送信前に backend と同じ規則を確かめる。公開時だけ説明と開催日時を必須にする。 */
export function validateEventInput(input: EventInput): EventFieldErrors {
  const errors: EventFieldErrors = {};
  const name = input.name.trim();
  if (name === "") errors.name = "イベント名を入力してください";
  // backend と同じく、UTF-16 の長さではなく文字（コードポイント）の数で数える。
  else if ([...name].length > EVENT_NAME_MAX_LENGTH)
    errors.name = `イベント名は${EVENT_NAME_MAX_LENGTH}文字以内で入力してください`;
  if (input.publication_status === "published") {
    if (input.description.trim() === "") errors.description = "公開するイベントには説明が必要です";
    if (!input.starts_at) errors.startsAt = "公開するイベントには開催開始日時が必要です";
    if (!input.ends_at) errors.endsAt = "公開するイベントには開催終了日時が必要です";
  }
  if (
    input.starts_at &&
    input.ends_at &&
    new Date(input.ends_at).getTime() <= new Date(input.starts_at).getTime()
  )
    errors.endsAt = "開催終了日時は開始日時より後にしてください";
  return errors;
}
