import { Alert } from "@go-tickets/ui/components/alert";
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
import { DeleteEvent } from "./delete-event";
import { SaveButton } from "./save-button";
import { useBasicInformation } from "./use-basic-information";

export function EventBasicPage({ eventId }: { eventId: string }) {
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
