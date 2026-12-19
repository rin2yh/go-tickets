import {
  TicketInputError,
  type TicketFieldErrors,
  type TicketTypeInput,
} from "../../../entities/event";
import { toUTC } from "../../../shared/lib/datetime";

export interface TicketForm {
  name: string;
  capacity: string;
  starts: string;
  ends: string;
}

export interface FormErrors {
  fields: TicketFieldErrors;
  form: string;
}

export function toInput(value: TicketForm): TicketTypeInput {
  return {
    name: value.name,
    capacity: value.capacity.trim() === "" ? Number.NaN : Number(value.capacity),
    registration_starts_at: toUTC(value.starts),
    registration_ends_at: toUTC(value.ends),
  };
}

export function errorsOf(error: Error): FormErrors {
  if (!(error instanceof TicketInputError)) return { fields: {}, form: error.message };
  return {
    fields: Object.fromEntries(error.fields.map((field) => [field, error.message])),
    form: "",
  };
}
