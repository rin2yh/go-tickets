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
import { type TicketType } from "../../../entities/event";
import { type TicketForm, type FormErrors } from "./use-ticket-settings";
import { FormAlert } from "./form-alert";
import { DeleteTicketType } from "./delete-ticket-type";

export function TicketEditor({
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
