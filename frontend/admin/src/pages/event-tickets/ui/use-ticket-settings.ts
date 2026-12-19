import { useAuth } from "@clerk/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Result } from "@praha/byethrow";
import {
  type Event,
  type TicketField,
  type TicketFieldErrors,
  type TicketType,
  type TicketTypeInput,
  TicketInputError,
  eventKey,
  deleteErrorMessage,
  deleteTicketType,
  saveEventChange,
  useEvent,
  validateTicketInput,
} from "../../../entities/event";
import { toLocal, toUTC } from "../../../shared/lib/datetime";

export interface TicketForm {
  name: string;
  capacity: string;
  starts: string;
  ends: string;
}

/** 既存の券種は id、新規作成フォームは "new" で、エラーをフォームごとに分けて持つ。 */
type FormKey = number | "new";

export interface FormErrors {
  fields: TicketFieldErrors;
  form: string;
}

const noErrors: FormErrors = { fields: {}, form: "" };

const fieldOf: Record<keyof TicketForm, TicketField> = {
  name: "name",
  capacity: "capacity",
  starts: "registrationStartsAt",
  ends: "registrationEndsAt",
};

interface Change {
  key: FormKey;
  path: string;
  method: "PUT" | "POST";
  body: TicketTypeInput;
}

/** 削除できない券種なら理由を返す。削除できるなら空文字。 */
function ticketDeleteBlocker(event: Event, ticket: TicketType): string {
  if ((ticket.registration_count ?? 0) > 0) return deleteErrorMessage("has_registrations");
  if (event.publication_status === "published" && event.ticket_types.length === 1)
    return deleteErrorMessage("last_ticket_of_published_event");
  return "";
}

function toInput(value: TicketForm): TicketTypeInput {
  return {
    name: value.name,
    capacity: value.capacity.trim() === "" ? Number.NaN : Number(value.capacity),
    registration_starts_at: toUTC(value.starts),
    registration_ends_at: toUTC(value.ends),
  };
}

function errorsOf(error: Error): FormErrors {
  if (!(error instanceof TicketInputError)) return { fields: {}, form: error.message };
  return {
    fields: Object.fromEntries(error.fields.map((field) => [field, error.message])),
    form: "",
  };
}

export function useTicketSettings(eventId: string) {
  const event = useEvent();
  const { getToken } = useAuth();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<Record<number, TicketForm>>({});
  const [newTicket, updateNewTicket] = useState<TicketForm>({
    name: "",
    capacity: "0",
    starts: "",
    ends: "",
  });
  const [errors, setErrors] = useState<Partial<Record<FormKey, FormErrors>>>({});
  const [notice, setNotice] = useState("");
  const [refreshWarning, setRefreshWarning] = useState("");
  const setFormErrors = (key: FormKey, next: FormErrors) =>
    setErrors((current) => ({ ...current, [key]: next }));
  const clearFieldError = (key: FormKey, changed: keyof TicketForm) =>
    setErrors((current) => {
      const formErrors = current[key] ?? noErrors;
      return {
        ...current,
        [key]: { ...formErrors, fields: { ...formErrors.fields, [fieldOf[changed]]: undefined } },
      };
    });
  const refreshEvent = async () => {
    const refresh = await Result.try({
      try: async () => {
        await queryClient.invalidateQueries(
          { queryKey: eventKey(eventId), exact: true },
          { throwOnError: true },
        );
      },
      catch: (error) =>
        error instanceof Error ? error : new Error("再取得できません", { cause: error }),
    });
    if (Result.isSuccess(refresh)) setRefreshWarning("");
    else {
      setRefreshWarning(
        "変更は保存されましたが、最新情報を再取得できませんでした。画面を更新して確認してください。",
      );
    }
  };
  const mutation = useMutation({
    mutationFn: async ({ path, method, body }: Change) =>
      Result.unwrap(await saveEventChange(getToken, path, method, { ...body })),
    onError: (error, change) => setFormErrors(change.key, errorsOf(error)),
    onSuccess: async (_, change) => {
      setNotice("変更を保存しました。");
      if (change.method === "POST") {
        updateNewTicket({ name: "", capacity: "0", starts: "", ends: "" });
        setFormErrors("new", noErrors);
      }
      await refreshEvent();
    },
  });
  const deleteMutation = useMutation({
    mutationFn: async (id: number) => Result.unwrap(await deleteTicketType(getToken, id)),
    onError: (error, id) => setFormErrors(id, { fields: {}, form: error.message }),
    onSuccess: async (_, id) => {
      setNotice("チケット種別を削除しました。");
      setEditing((current) => {
        const next = { ...current };
        delete next[id];
        return next;
      });
      await refreshEvent();
    },
  });
  const removeTicket = (id: number) => {
    setNotice("");
    setRefreshWarning("");
    setFormErrors(id, noErrors);
    deleteMutation.mutate(id);
  };
  const updateTicket = (id: number, value: TicketForm, changed: keyof TicketForm) => {
    setEditing((current) => ({ ...current, [id]: value }));
    clearFieldError(id, changed);
  };
  const updateNewTicketField = (value: TicketForm, changed: keyof TicketForm) => {
    updateNewTicket(value);
    clearFieldError("new", changed);
  };
  /** 送信前に確かめ、通れば保存する。エラーはそのフォームにだけ出す。 */
  const send = (change: Change, reserved: number) => {
    setNotice("");
    setRefreshWarning("");
    const fields = validateTicketInput(change.body, reserved);
    setFormErrors(change.key, { fields, form: "" });
    if (Object.keys(fields).length > 0) return;
    mutation.mutate(change);
  };
  const saveTicket = (ticket: TicketType, value: TicketForm) =>
    send(
      {
        key: ticket.id,
        path: `/api/ticket-types/${ticket.id}`,
        method: "PUT",
        body: toInput(value),
      },
      ticket.reserved,
    );
  const createTicket = (e: React.SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    send(
      {
        key: "new",
        path: `/api/events/${event.id}/ticket-types`,
        method: "POST",
        body: toInput(newTicket),
      },
      0,
    );
  };

  const tickets = event.ticket_types.map((ticket) => ({
    ticket,
    value: editing[ticket.id] ?? {
      name: ticket.name,
      capacity: String(ticket.capacity),
      starts: toLocal(ticket.registration_starts_at),
      ends: toLocal(ticket.registration_ends_at),
    },
  }));

  return {
    ticketSettings: {
      event,
      items: tickets,
      busy: mutation.isPending || deleteMutation.isPending,
      update: updateTicket,
      save: saveTicket,
      remove: removeTicket,
      deleteBlocker: (ticket: TicketType) => ticketDeleteBlocker(event, ticket),
      errorsOf: (key: FormKey) => errors[key] ?? noErrors,
    },
    newTicket: {
      value: newTicket,
      update: updateNewTicketField,
      submit: createTicket,
    },
    saveState: { notice, refreshWarning },
  };
}
