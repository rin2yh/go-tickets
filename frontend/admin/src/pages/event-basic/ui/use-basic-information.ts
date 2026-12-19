import { useAuth } from "@clerk/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Result } from "@praha/byethrow";
import {
  eventKey,
  EventInputError,
  saveEventChange,
  useEvent,
  validateEventInput,
  type EventFieldErrors,
  type EventInput,
  type TicketType,
} from "../../../entities/event";
import { toLocal, toUTC } from "../../../shared/lib/datetime";
import type { PublishBlocker } from "./save-button";

export interface BasicForm {
  name: string;
  description: string;
  startsAt: string;
  endsAt: string;
  venueName: string;
  venueAddress: string;
  publicationStatus: "draft" | "published";
}

/** 公開を選んでいるとき、券種がないことか、受付期間が未設定の券種ごとの不足を返す。下書きなら何も返さない。 */
function findPublishBlockers(
  tickets: readonly TicketType[],
  status: BasicForm["publicationStatus"],
): PublishBlocker[] {
  if (status !== "published") return [];
  if (tickets.length === 0)
    return [{ id: 0, label: "券種がありません（チケットタブで券種を追加してください）" }];
  return tickets
    .filter((ticket) => !ticket.registration_starts_at || !ticket.registration_ends_at)
    .map((ticket) => ({ id: ticket.id, label: `「${ticket.name}」の受付開始・終了日時` }));
}

export function useBasicInformation(eventId: string) {
  const event = useEvent();
  const { getToken } = useAuth();
  const queryClient = useQueryClient();
  const [form, setForm] = useState<BasicForm>(() => ({
    name: event.name,
    description: event.description,
    startsAt: toLocal(event.starts_at),
    endsAt: toLocal(event.ends_at),
    venueName: event.venue_name ?? "",
    venueAddress: event.venue_address ?? "",
    publicationStatus: event.publication_status,
  }));
  const [fieldErrors, setFieldErrors] = useState<EventFieldErrors>({});
  const [formError, setFormError] = useState("");
  const [notice, setNotice] = useState("");
  const [refreshWarning, setRefreshWarning] = useState("");
  const mutation = useMutation({
    mutationFn: async (body: EventInput) =>
      Result.unwrap(await saveEventChange(getToken, `/api/events/${event.id}`, "PUT", body)),
    onError: (error) => {
      if (error instanceof EventInputError)
        setFieldErrors(Object.fromEntries(error.fields.map((field) => [field, error.message])));
      else setFormError(error.message);
    },
    onSuccess: async () => {
      setNotice("変更を保存しました。");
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
    },
  });
  const update = <K extends keyof BasicForm>(key: K, value: BasicForm[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
    setFieldErrors((current) => ({ ...current, [key]: undefined }));
  };

  const submit = (e: React.SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    setNotice("");
    setRefreshWarning("");
    setFormError("");
    const input: EventInput = {
      name: form.name,
      description: form.description,
      starts_at: toUTC(form.startsAt),
      ends_at: toUTC(form.endsAt),
      venue_name: form.venueName,
      venue_address: form.venueAddress,
      publication_status: form.publicationStatus,
    };
    const errors = validateEventInput(input);
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) return;
    mutation.mutate(input);
  };
  const publishBlockers = findPublishBlockers(event.ticket_types, form.publicationStatus);
  return {
    form,
    update,
    fieldErrors,
    formError,
    mutation,
    notice,
    refreshWarning,
    submit,
    publishBlockers,
  };
}
