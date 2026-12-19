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
import { type TicketForm, type FormErrors } from "./use-ticket-settings";
import { FormAlert } from "./form-alert";

export function NewTicketForm({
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
