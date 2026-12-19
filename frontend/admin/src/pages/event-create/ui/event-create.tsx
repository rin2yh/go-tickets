import { useAuth } from "@clerk/react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { Result } from "@praha/byethrow";
import { Alert } from "@go-tickets/ui/components/alert";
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
import { toUTC } from "../../../shared/lib/datetime";
import {
  createEvent,
  EventInputError,
  validateEventInput,
  type EventFieldErrors,
  type EventInput,
} from "../../../entities/event";
interface EventForm {
  name: string;
  description: string;
  startsAt: string;
  endsAt: string;
  venueName: string;
  venueAddress: string;
  publicationStatus: "draft" | "published";
}

export function EventCreatePage() {
  const { form, update, fieldErrors, formError, busy, create } = useEventCreation();

  return (
    <main className="mx-auto w-full max-w-[1120px] px-4 py-8 sm:px-6">
      <div className="mb-6 flex items-center">
        <div>
          <p className="mb-2 text-sm">
            <Link className="text-muted-foreground hover:text-foreground" to="/events">
              ← イベント一覧
            </Link>
          </p>
          <h1 className="text-3xl font-semibold tracking-tight">イベントを作成</h1>
        </div>
      </div>
      <Card className="mx-auto w-full max-w-[800px]">
        <CardHeader>
          <CardTitle>イベント情報</CardTitle>
          <CardDescription>
            イベントは下書きで作成します。公開には説明・開催日時と券種が必要です。
          </CardDescription>
        </CardHeader>
        <CardContent className="px-4 pb-6 sm:px-6">
          {formError && (
            <Alert className="mx-auto mb-5 w-full max-w-[720px]" variant="destructive">
              {formError}
            </Alert>
          )}
          <form onSubmit={create} noValidate className="mx-auto grid w-full max-w-[720px] gap-5">
            <div className="grid gap-2">
              <Label htmlFor="event-name">イベント名</Label>
              <Input
                id="event-name"
                aria-invalid={Boolean(fieldErrors.name)}
                aria-describedby="event-name-error"
                value={form.name}
                onChange={(e) => update("name", e.target.value)}
                placeholder="例: 春のカンファレンス"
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
                rows={8}
                onChange={(e) => update("description", e.target.value)}
              />
              <FieldError id="event-description-error">{fieldErrors.description}</FieldError>
            </div>
            <div className="grid gap-5 md:grid-cols-2">
              <div className="grid gap-2">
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
              <div className="grid gap-2">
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
                aria-describedby="event-publication-status-note event-publication-status-error"
                value={form.publicationStatus}
                onChange={(e) =>
                  update(
                    "publicationStatus",
                    e.target.value === "published" ? "published" : "draft",
                  )
                }
              >
                <NativeSelectOption value="draft">下書き</NativeSelectOption>
                <NativeSelectOption value="published" disabled>
                  公開
                </NativeSelectOption>
              </NativeSelect>
              {/* 作成したばかりのイベントには券種がなく、券種が 0 件のイベントは公開できない。 */}
              <p id="event-publication-status-note" className="text-sm text-muted-foreground">
                公開は、作成後にチケットタブで券種を追加してから基本情報で行えます。
              </p>
              <FieldError id="event-publication-status-error">
                {fieldErrors.publicationStatus}
              </FieldError>
            </div>
            <div className="pt-1">
              <Button disabled={busy}>{busy ? "作成中…" : "イベントを作成"}</Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </main>
  );
}

function useEventCreation() {
  const { getToken } = useAuth();
  const navigate = useNavigate();
  const [form, setForm] = useState<EventForm>({
    name: "",
    description: "",
    startsAt: "",
    endsAt: "",
    venueName: "",
    venueAddress: "",
    publicationStatus: "draft",
  });
  const [fieldErrors, setFieldErrors] = useState<EventFieldErrors>({});
  const [formError, setFormError] = useState("");
  const [busy, setBusy] = useState(false);
  const update = <K extends keyof EventForm>(key: K, value: EventForm[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
    setFieldErrors((current) => ({ ...current, [key]: undefined }));
  };
  async function create(e: React.SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    const input: EventInput = {
      name: form.name,
      description: form.description,
      starts_at: toUTC(form.startsAt),
      ends_at: toUTC(form.endsAt),
      venue_name: form.venueName || null,
      venue_address: form.venueAddress || null,
      publication_status: form.publicationStatus,
    };
    const errors = validateEventInput(input);
    setFieldErrors(errors);
    setFormError("");
    if (Object.keys(errors).length > 0) return;
    setBusy(true);
    const created = await createEvent(getToken, input);
    if (Result.isFailure(created)) {
      if (created.error instanceof EventInputError)
        setFieldErrors(
          Object.fromEntries(created.error.fields.map((field) => [field, created.error.message])),
        );
      else setFormError(created.error.message);
      setBusy(false);
      return;
    }
    const navigation = await Result.try({
      try: () =>
        navigate({
          to: "/events/$eventId",
          params: { eventId: String(created.value) },
          search: { tab: "basic", status: "active", ticket: "all", page: 1 },
        }),
      catch: (cause) => (cause instanceof Error ? cause : new Error("画面を開けません", { cause })),
    });
    if (Result.isFailure(navigation)) setFormError(navigation.error.message);
    setBusy(false);
  }
  return { form, update, fieldErrors, formError, busy, create };
}
