import { useAuth } from "@clerk/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { Result } from "@praha/byethrow";
import { Alert } from "@go-tickets/ui/components/alert";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@go-tickets/ui/components/alert-dialog";
import { Button } from "@go-tickets/ui/components/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@go-tickets/ui/components/card";
import { FieldError } from "@go-tickets/ui/components/field";
import { Input } from "@go-tickets/ui/components/input";
import { Label } from "@go-tickets/ui/components/label";
import { NativeSelect, NativeSelectOption } from "@go-tickets/ui/components/native-select";
import { Textarea } from "@go-tickets/ui/components/textarea";
import {
  buildEventQueryOptions,
  buildEventsQueryOptions,
  deleteErrorMessage,
  deleteEvent,
  EventInputError,
  saveEventChange,
  useEvent,
  validateEventInput,
  type EventFieldErrors,
  type Event,
  type EventInput,
  type TicketType,
} from "../../../entities/event";
import { toLocal, toUTC } from "../../../shared/lib/datetime";

interface BasicForm {
  name: string;
  description: string;
  startsAt: string;
  endsAt: string;
  venueName: string;
  venueAddress: string;
  publicationStatus: "draft" | "published";
}

export function BasicInformation({ eventId }: { eventId: string }) {
  const {
    form,
    update,
    fieldErrors,
    formError,
    mutation,
    notice,
    refreshWarning,
    submit,
    publishBlockers,
  } = useBasicInformation(eventId);

  return (
    <>
      <Card className="mx-auto w-full max-w-3xl">
        <CardHeader>
          <CardTitle>基本情報</CardTitle>
          <CardDescription>
            下書きは未入力項目を保存できます。公開時には開催日時と説明が必要です。
          </CardDescription>
        </CardHeader>
        <CardContent>
          {formError && (
            <Alert className="mx-auto mb-5 w-full max-w-[720px]" variant="destructive">
              {formError}
            </Alert>
          )}
          <form className="mx-auto grid w-full max-w-[720px] gap-5" onSubmit={submit} noValidate>
            <div className="grid gap-2">
              <Label htmlFor="event-name">イベント名</Label>
              <Input
                id="event-name"
                aria-invalid={Boolean(fieldErrors.name)}
                aria-describedby="event-name-error"
                value={form.name}
                required
                onChange={(e) => update("name", e.target.value)}
              />
              <FieldError id="event-name-error">{fieldErrors.name}</FieldError>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="event-description">イベント説明（Markdown）</Label>
              <Textarea
                id="event-description"
                aria-invalid={Boolean(fieldErrors.description)}
                aria-describedby="event-description-error"
                value={form.description}
                className="min-h-[300px] resize-y leading-6"
                onChange={(e) => update("description", e.target.value)}
              />
              <FieldError id="event-description-error">{fieldErrors.description}</FieldError>
            </div>
            <div className="grid gap-5 md:grid-cols-2">
              <div className="grid min-w-0 gap-2">
                <Label htmlFor="event-starts-at">開催開始日時（JST）</Label>
                <Input
                  id="event-starts-at"
                  aria-invalid={Boolean(fieldErrors.startsAt)}
                  aria-describedby="event-starts-at-error"
                  type="datetime-local"
                  value={form.startsAt}
                  onChange={(e) => update("startsAt", e.target.value)}
                />
                <FieldError id="event-starts-at-error">{fieldErrors.startsAt}</FieldError>
              </div>
              <div className="grid min-w-0 gap-2">
                <Label htmlFor="event-ends-at">開催終了日時（JST）</Label>
                <Input
                  id="event-ends-at"
                  aria-invalid={Boolean(fieldErrors.endsAt)}
                  aria-describedby="event-ends-at-error"
                  type="datetime-local"
                  value={form.endsAt}
                  onChange={(e) => update("endsAt", e.target.value)}
                />
                <FieldError id="event-ends-at-error">{fieldErrors.endsAt}</FieldError>
              </div>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="event-venue-name">会場名</Label>
              <Input
                id="event-venue-name"
                aria-invalid={Boolean(fieldErrors.venueName)}
                aria-describedby="event-venue-name-error"
                value={form.venueName}
                onChange={(e) => update("venueName", e.target.value)}
              />
              <FieldError id="event-venue-name-error">{fieldErrors.venueName}</FieldError>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="event-venue-address">会場住所</Label>
              <Input
                id="event-venue-address"
                aria-invalid={Boolean(fieldErrors.venueAddress)}
                aria-describedby="event-venue-address-error"
                value={form.venueAddress}
                onChange={(e) => update("venueAddress", e.target.value)}
              />
              <FieldError id="event-venue-address-error">{fieldErrors.venueAddress}</FieldError>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="event-publication-status">公開状態</Label>
              <NativeSelect
                id="event-publication-status"
                aria-invalid={Boolean(fieldErrors.publicationStatus)}
                aria-describedby="event-publication-status-error"
                value={form.publicationStatus}
                onChange={(e) =>
                  update(
                    "publicationStatus",
                    e.target.value === "published" ? "published" : "draft",
                  )
                }
              >
                <NativeSelectOption value="draft">下書き</NativeSelectOption>
                <NativeSelectOption value="published">公開</NativeSelectOption>
              </NativeSelect>
              <FieldError id="event-publication-status-error">
                {fieldErrors.publicationStatus}
              </FieldError>
            </div>
            <div className="pt-1">
              <SaveButton pending={mutation.isPending} blockers={publishBlockers} />
            </div>
          </form>
        </CardContent>
      </Card>
      {notice && (
        <p className="mx-auto mt-4 max-w-3xl text-sm font-medium text-primary" role="status">
          {notice}
        </p>
      )}
      {refreshWarning && (
        <Alert className="mx-auto mt-4 max-w-3xl" variant="destructive" role="alert">
          {refreshWarning}
        </Alert>
      )}
      <DeleteEvent eventId={eventId} />
    </>
  );
}

interface PublishBlocker {
  id: number;
  label: string;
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

/** 削除できないイベントなら理由を返す。削除できるなら空文字。 */
function eventDeleteBlocker(event: Event): string {
  if (event.publication_status === "published") return deleteErrorMessage("event_published");
  const hasRegistrations = event.ticket_types.some(
    (ticket) => (ticket.registration_count ?? 0) > 0,
  );
  return hasRegistrations ? deleteErrorMessage("has_registrations") : "";
}

/** 公開に足りないものがあれば保存を押せなくし、不足をすべてボタンの下に出す。 */
function SaveButton({
  pending,
  blockers,
}: {
  pending: boolean;
  blockers: readonly PublishBlocker[];
}) {
  const blocked = !pending && blockers.length > 0;
  return (
    <div className="grid gap-2">
      <Button
        className="justify-self-start"
        disabled={pending || blocked}
        aria-busy={pending}
        aria-describedby={blocked ? "event-publish-blockers" : undefined}
      >
        イベントを保存
      </Button>
      {blocked && (
        <div id="event-publish-blockers" className="text-sm text-muted-foreground">
          <p>公開するには、チケット設定で次を設定してください。</p>
          <ul className="mt-1 list-disc pl-5">
            {blockers.map((blocker) => (
              <li key={blocker.id}>{blocker.label}</li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function DeleteEvent({ eventId }: { eventId: string }) {
  const event = useEvent();
  const { getToken } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const ticketCount = event.ticket_types.length;
  const registrationCount = event.ticket_types.reduce(
    (total, ticket) => total + (ticket.registration_count ?? 0),
    0,
  );
  const blocker = eventDeleteBlocker(event);
  const mutation = useMutation({
    mutationFn: async () => Result.unwrap(await deleteEvent(getToken, event.id)),
    onSuccess: async () => {
      queryClient.removeQueries({
        queryKey: buildEventQueryOptions(eventId, getToken).queryKey,
        exact: true,
      });
      await queryClient.invalidateQueries({
        queryKey: buildEventsQueryOptions(getToken).queryKey,
        exact: true,
      });
      await navigate({ to: "/events" });
    },
  });

  return (
    <Card className="mx-auto mt-6 w-full max-w-3xl border-destructive/40">
      <CardHeader>
        <CardTitle>イベントを削除</CardTitle>
        <CardDescription>
          申込が一度もない下書きのイベントだけを削除できます。削除すると元に戻せません。
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        <AlertDialog>
          <AlertDialogTrigger asChild>
            <Button
              variant="destructive"
              className="justify-self-start"
              disabled={mutation.isPending || blocker !== ""}
              aria-busy={mutation.isPending}
              aria-describedby={blocker ? "event-delete-reason" : undefined}
            >
              イベントを削除
            </Button>
          </AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>「{event.name}」を削除しますか？</AlertDialogTitle>
              <AlertDialogDescription>
                チケット種別 {ticketCount} 件も一緒に削除されます。この操作は元に戻せません。
              </AlertDialogDescription>
            </AlertDialogHeader>
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
              <dt className="text-muted-foreground">対象</dt>
              <dd>{event.name}</dd>
              <dt className="text-muted-foreground">チケット種別</dt>
              <dd>{ticketCount} 件</dd>
              <dt className="text-muted-foreground">申込（取消済みを含む）</dt>
              <dd>{registrationCount} 件</dd>
            </dl>
            <AlertDialogFooter>
              <AlertDialogCancel>キャンセル</AlertDialogCancel>
              <AlertDialogAction
                className="bg-destructive text-white hover:bg-destructive/90"
                onClick={() => mutation.mutate()}
              >
                削除する
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
        {blocker && !mutation.isPending && (
          <p id="event-delete-reason" className="text-sm text-muted-foreground">
            {blocker}
          </p>
        )}
        {mutation.isError && <Alert variant="destructive">{mutation.error.message}</Alert>}
      </CardContent>
    </Card>
  );
}

function useBasicInformation(eventId: string) {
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
            { queryKey: buildEventQueryOptions(eventId, getToken).queryKey, exact: true },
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
