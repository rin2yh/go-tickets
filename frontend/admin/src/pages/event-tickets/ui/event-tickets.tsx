import { useAuth } from "@clerk/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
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
import { Badge } from "@go-tickets/ui/components/badge";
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
import {
  type Event,
  type TicketField,
  type TicketFieldErrors,
  type TicketType,
  type TicketTypeInput,
  TICKET_NAME_MAX_LENGTH,
  TicketInputError,
  buildEventQueryOptions,
  deleteErrorMessage,
  deleteTicketType,
  saveEventChange,
  useEvent,
  validateTicketInput,
} from "../../../entities/event";
import { toLocal, toUTC } from "../../../shared/lib/datetime";

interface TicketForm {
  name: string;
  capacity: string;
  starts: string;
  ends: string;
}

/** 既存の券種は id、新規作成フォームは "new" で、エラーをフォームごとに分けて持つ。 */
type FormKey = number | "new";

interface FormErrors {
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

export function Tickets({ eventId }: { eventId: string }) {
  const { ticketSettings, newTicket, saveState } = useTicketSettings(eventId);

  return (
    <>
      <div className="mb-4 flex items-center justify-between gap-4">
        <h2 className="text-xl font-semibold tracking-tight">チケット種別</h2>
        <Badge variant="secondary">{ticketSettings.event.ticket_types.length} 件</Badge>
      </div>
      {ticketSettings.event.ticket_types.length === 0 && (
        <Card className="mb-4">
          <CardContent>
            <p className="text-sm text-muted-foreground">チケット種別はありません。</p>
          </CardContent>
        </Card>
      )}
      <div className="space-y-4">
        {ticketSettings.items.map(({ ticket, value }) => (
          <TicketEditor
            key={ticket.id}
            ticket={ticket}
            value={value}
            busy={ticketSettings.busy}
            errors={ticketSettings.errorsOf(ticket.id)}
            onChange={(next, changed) => ticketSettings.update(ticket.id, next, changed)}
            onSave={(next) => ticketSettings.save(ticket, next)}
            deleteBlocker={ticketSettings.deleteBlocker(ticket)}
            onDelete={() => ticketSettings.remove(ticket.id)}
          />
        ))}
      </div>
      <NewTicketForm
        value={newTicket.value}
        errors={ticketSettings.errorsOf("new")}
        onChange={newTicket.update}
        onSubmit={newTicket.submit}
        busy={ticketSettings.busy}
      />
      {saveState.notice && (
        <p className="mt-4 text-sm font-medium text-primary" role="status">
          {saveState.notice}
        </p>
      )}
      {saveState.refreshWarning && (
        <Alert className="mt-4" variant="destructive" role="alert">
          {saveState.refreshWarning}
        </Alert>
      )}
    </>
  );
}

function useTicketSettings(eventId: string) {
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
      setEditing(({ [id]: _removed, ...rest }) => rest);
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

function TicketEditor({
  ticket,
  value,
  busy,
  errors,
  onChange,
  onSave,
  deleteBlocker,
  onDelete,
}: {
  ticket: TicketType;
  value: TicketForm;
  busy: boolean;
  errors: FormErrors;
  onChange: (value: TicketForm, changed: keyof TicketForm) => void;
  onSave: (value: TicketForm) => void;
  deleteBlocker: string;
  onDelete: () => void;
}) {
  const id = (field: string) => `ticket-${field}-${ticket.id}`;
  return (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        onSave(value);
      }}
    >
      <Card>
        <CardHeader>
          <CardTitle>{ticket.name}</CardTitle>
          <CardDescription>
            申込済み {ticket.reserved} 件 / 定員 {ticket.capacity} 件
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="mx-auto grid w-full max-w-[720px] gap-5">
            <FormAlert message={errors.form} />
            <div className="grid gap-2">
              <Label htmlFor={id("name")}>種別名</Label>
              <Input
                id={id("name")}
                aria-invalid={Boolean(errors.fields.name)}
                aria-describedby={`${id("name")}-error`}
                value={value.name}
                maxLength={TICKET_NAME_MAX_LENGTH}
                required
                onChange={(e) => onChange({ ...value, name: e.target.value }, "name")}
              />
              <FieldError id={`${id("name")}-error`}>{errors.fields.name}</FieldError>
            </div>
            <div className="grid gap-2">
              <Label htmlFor={id("capacity")}>定員</Label>
              <Input
                id={id("capacity")}
                aria-invalid={Boolean(errors.fields.capacity)}
                aria-describedby={`${id("capacity")}-error`}
                type="number"
                min={ticket.reserved}
                step="1"
                value={value.capacity}
                required
                onChange={(e) => onChange({ ...value, capacity: e.target.value }, "capacity")}
              />
              <FieldError id={`${id("capacity")}-error`}>{errors.fields.capacity}</FieldError>
            </div>
            <div className="grid gap-5 md:grid-cols-2">
              <div className="grid min-w-0 gap-2">
                <Label htmlFor={id("starts")}>受付開始日時（JST）</Label>
                <Input
                  id={id("starts")}
                  aria-invalid={Boolean(errors.fields.registrationStartsAt)}
                  aria-describedby={`${id("starts")}-error`}
                  type="datetime-local"
                  value={value.starts}
                  onChange={(e) => onChange({ ...value, starts: e.target.value }, "starts")}
                />
                <FieldError id={`${id("starts")}-error`}>
                  {errors.fields.registrationStartsAt}
                </FieldError>
              </div>
              <div className="grid min-w-0 gap-2">
                <Label htmlFor={id("ends")}>受付終了日時（JST）</Label>
                <Input
                  id={id("ends")}
                  aria-invalid={Boolean(errors.fields.registrationEndsAt)}
                  aria-describedby={`${id("ends")}-error`}
                  type="datetime-local"
                  value={value.ends}
                  onChange={(e) => onChange({ ...value, ends: e.target.value }, "ends")}
                />
                <FieldError id={`${id("ends")}-error`}>
                  {errors.fields.registrationEndsAt}
                </FieldError>
              </div>
            </div>
            <div className="flex gap-2 pt-1">
              <Button disabled={busy}>保存</Button>
              <DeleteTicketType
                ticket={ticket}
                busy={busy}
                blocker={deleteBlocker}
                onConfirm={onDelete}
              />
            </div>
            {deleteBlocker && !busy && (
              <p id={`ticket-delete-reason-${ticket.id}`} className="text-sm text-muted-foreground">
                {deleteBlocker}
              </p>
            )}
          </div>
        </CardContent>
      </Card>
    </form>
  );
}

/** 項目に結び付かないエラーを、そのフォームの上に出す。 */
function FormAlert({ message }: { message: string }) {
  if (!message) return null;
  return <Alert variant="destructive">{message}</Alert>;
}

function DeleteTicketType({
  ticket,
  busy,
  blocker,
  onConfirm,
}: {
  ticket: TicketType;
  busy: boolean;
  blocker: string;
  onConfirm: () => void;
}) {
  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button
          type="button"
          variant="outline"
          className="text-destructive"
          disabled={busy || blocker !== ""}
          aria-busy={busy}
          aria-describedby={blocker ? `ticket-delete-reason-${ticket.id}` : undefined}
        >
          削除
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>「{ticket.name}」を削除しますか？</AlertDialogTitle>
          <AlertDialogDescription>この操作は元に戻せません。</AlertDialogDescription>
        </AlertDialogHeader>
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          <dt className="text-muted-foreground">対象</dt>
          <dd>{ticket.name}</dd>
          <dt className="text-muted-foreground">申込（取消済みを含む）</dt>
          <dd>{ticket.registration_count ?? 0} 件</dd>
        </dl>
        <AlertDialogFooter>
          <AlertDialogCancel>キャンセル</AlertDialogCancel>
          <AlertDialogAction
            className="bg-destructive text-white hover:bg-destructive/90"
            onClick={onConfirm}
          >
            削除する
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function NewTicketForm({
  value,
  errors,
  onChange,
  onSubmit,
  busy,
}: {
  value: TicketForm;
  errors: FormErrors;
  onChange: (value: TicketForm, changed: keyof TicketForm) => void;
  onSubmit: (e: React.SubmitEvent<HTMLFormElement>) => void;
  busy: boolean;
}) {
  return (
    <Card className="mt-6">
      <CardHeader>
        <CardTitle>チケット種別を追加</CardTitle>
        <CardDescription>販売するチケットの名前と定員を設定します。</CardDescription>
      </CardHeader>
      <CardContent>
        <form className="mx-auto grid w-full max-w-[720px] gap-5" onSubmit={onSubmit} noValidate>
          <FormAlert message={errors.form} />
          <div className="grid gap-2">
            <Label htmlFor="new-ticket-name">種別名</Label>
            <Input
              id="new-ticket-name"
              aria-invalid={Boolean(errors.fields.name)}
              aria-describedby="new-ticket-name-error"
              value={value.name}
              maxLength={TICKET_NAME_MAX_LENGTH}
              required
              onChange={(e) => onChange({ ...value, name: e.target.value }, "name")}
            />
            <FieldError id="new-ticket-name-error">{errors.fields.name}</FieldError>
          </div>
          <div className="grid gap-5 md:grid-cols-2">
            <div className="grid min-w-0 gap-2">
              <Label htmlFor="new-ticket-starts">受付開始日時（JST）</Label>
              <Input
                id="new-ticket-starts"
                aria-invalid={Boolean(errors.fields.registrationStartsAt)}
                aria-describedby="new-ticket-starts-error"
                type="datetime-local"
                value={value.starts}
                onChange={(e) => onChange({ ...value, starts: e.target.value }, "starts")}
              />
              <FieldError id="new-ticket-starts-error">
                {errors.fields.registrationStartsAt}
              </FieldError>
            </div>
            <div className="grid min-w-0 gap-2">
              <Label htmlFor="new-ticket-ends">受付終了日時（JST）</Label>
              <Input
                id="new-ticket-ends"
                aria-invalid={Boolean(errors.fields.registrationEndsAt)}
                aria-describedby="new-ticket-ends-error"
                type="datetime-local"
                value={value.ends}
                onChange={(e) => onChange({ ...value, ends: e.target.value }, "ends")}
              />
              <FieldError id="new-ticket-ends-error">{errors.fields.registrationEndsAt}</FieldError>
            </div>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="new-ticket-capacity">定員</Label>
            <Input
              id="new-ticket-capacity"
              aria-invalid={Boolean(errors.fields.capacity)}
              aria-describedby="new-ticket-capacity-error"
              type="number"
              min="0"
              step="1"
              value={value.capacity}
              required
              onChange={(e) => onChange({ ...value, capacity: e.target.value }, "capacity")}
            />
            <FieldError id="new-ticket-capacity-error">{errors.fields.capacity}</FieldError>
          </div>
          <div className="pt-1">
            <Button disabled={busy}>種別を作成</Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
