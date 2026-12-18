import { useState } from "react";
import { Result } from "@praha/byethrow";
import { useAuth } from "@clerk/react";
import { Alert } from "@go-tickets/ui/components/alert";
import { Button } from "@go-tickets/ui/components/button";
import { Card, CardContent } from "@go-tickets/ui/components/card";
import { Field, FieldError, FieldLabel } from "@go-tickets/ui/components/field";
import { Input } from "@go-tickets/ui/components/input";
import {
  ParticipantNameInputError,
  participantNameMaxLength,
  saveParticipantName,
  validateParticipantName,
} from "../api/participant-name";

const inputId = "participant-name";
const fieldErrorId = "participant-name-error";

export function ParticipantNameForm({
  initialName,
  onSaved,
}: {
  initialName: string;
  onSaved: (name: string) => void;
}) {
  const { name, changeName, busy, fieldError, formError, save } = useParticipantNameForm({
    initialName,
    onSaved,
  });

  return (
    <Card>
      <CardContent>
        <form className="mx-auto grid w-full max-w-lg gap-4" noValidate onSubmit={save}>
          <h2 className="m-0 text-2xl font-semibold text-foreground">参加者名を設定</h2>
          <p className="m-0 leading-relaxed text-muted-foreground">
            イベントの参加者一覧などで使う名前です。実名・ハンドルネームのどちらでも構いません。あとから変更できます。
          </p>
          {formError && <Alert variant="destructive">{formError}</Alert>}
          <Field data-invalid={fieldError ? true : undefined} className="gap-2">
            <FieldLabel className="font-semibold" htmlFor={inputId}>
              参加者名
            </FieldLabel>
            <Input
              id={inputId}
              className="h-10.5 rounded-md border border-border px-3"
              value={name}
              maxLength={participantNameMaxLength}
              required
              aria-invalid={fieldError ? true : undefined}
              aria-describedby={fieldError ? fieldErrorId : undefined}
              onChange={(e) => changeName(e.target.value)}
            />
            <FieldError id={fieldErrorId}>{fieldError}</FieldError>
          </Field>
          <Button disabled={busy}>保存して続ける</Button>
        </form>
      </CardContent>
    </Card>
  );
}

function useParticipantNameForm({
  initialName,
  onSaved,
}: {
  initialName: string;
  onSaved: (name: string) => void;
}) {
  const { getToken } = useAuth();
  const [name, setName] = useState(initialName);
  const [busy, setBusy] = useState(false);
  const [fieldError, setFieldError] = useState("");
  const [formError, setFormError] = useState("");
  const changeName = (value: string) => {
    setName(value);
    setFieldError("");
  };
  const save = async (e: React.SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    setFormError("");
    const invalid = validateParticipantName(name);
    if (invalid) {
      setFieldError(invalid);
      return;
    }
    setBusy(true);
    setFieldError("");
    const result = await saveParticipantName(getToken, name.trim());
    if (Result.isFailure(result)) {
      if (result.error instanceof ParticipantNameInputError) setFieldError(result.error.message);
      else setFormError(result.error.message);
    } else onSaved(result.value);
    setBusy(false);
  };
  return { name, changeName, busy, fieldError, formError, save };
}
