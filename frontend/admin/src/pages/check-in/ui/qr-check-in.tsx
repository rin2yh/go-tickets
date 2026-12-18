import { type RefObject, useEffect, useRef, useState } from "react";
import { useAuth } from "@clerk/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import { Alert } from "@go-tickets/ui/components/alert";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import { Input } from "@go-tickets/ui/components/input";
import { Label } from "@go-tickets/ui/components/label";
import {
  type ResolvedCheckInToken,
  checkInsQueryKey,
  resolveCheckInToken,
  updateCheckIn,
} from "../../../entities/check-in";
import { formatCheckedInAt } from "./checked-in-at";
import { QrScanner } from "./qr-scanner";
import { NetworkError } from "../../../shared/lib/network";

export function QrCheckIn({
  eventId,
  onSwitchToSearch,
}: {
  eventId: string;
  onSwitchToSearch: () => void;
}) {
  const { getToken } = useAuth();
  const queryClient = useQueryClient();
  const inputRef = useRef<HTMLInputElement>(null);
  const resolve = useMutation({
    mutationFn: async (token: string) =>
      Result.unwrap(await resolveCheckInToken(getToken, eventId, token)),
  });
  const confirm = useMutation({
    mutationFn: async (registrationId: number) =>
      Result.unwrap(await updateCheckIn(getToken, eventId, registrationId, "check-in", "qr")),
    onSettled: () => queryClient.invalidateQueries({ queryKey: checkInsQueryKey(eventId) }),
  });

  useEffect(() => inputRef.current?.focus(), []);

  function read(value: string) {
    const token = value.trim();
    if (!token) return;
    confirm.reset();
    resolve.mutate(token);
  }

  function next() {
    resolve.reset();
    confirm.reset();
    inputRef.current?.focus();
  }

  return (
    <section className="space-y-5" aria-label="QRで受付">
      <QrScanner onDetect={read} />
      <TokenForm inputRef={inputRef} disabled={resolve.isPending} onSubmit={read} />
      {resolve.isPending && <p aria-live="polite">照会しています。</p>}
      {resolve.isError && (
        <FailureAlert error={resolve.error} onSwitchToSearch={onSwitchToSearch} />
      )}
      {resolve.data && (
        <ConfirmPanel
          attendee={resolve.data}
          confirmedAt={confirm.data?.checked_in_at ?? null}
          pending={confirm.isPending}
          error={confirm.error}
          onConfirm={() => confirm.mutate(resolve.data.registration_id)}
          onNext={next}
          onSwitchToSearch={onSwitchToSearch}
        />
      )}
    </section>
  );
}

function TokenForm({
  inputRef,
  disabled,
  onSubmit,
}: {
  inputRef: RefObject<HTMLInputElement | null>;
  disabled: boolean;
  onSubmit: (value: string) => void;
}) {
  const [value, setValue] = useState("");
  return (
    <form
      className="flex w-full max-w-md items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(value);
        setValue("");
      }}
    >
      <div className="grid flex-1 gap-2">
        <Label htmlFor="check-in-token">QRコードの内容</Label>
        <Input
          ref={inputRef}
          id="check-in-token"
          className="h-11"
          autoComplete="off"
          maxLength={200}
          value={value}
          onChange={(e) => setValue(e.target.value)}
        />
      </div>
      <Button type="submit" size="lg" className="h-11" disabled={disabled}>
        照会
      </Button>
    </form>
  );
}

function ConfirmPanel({
  attendee,
  confirmedAt,
  pending,
  error,
  onConfirm,
  onNext,
  onSwitchToSearch,
}: {
  attendee: ResolvedCheckInToken;
  confirmedAt: string | null;
  pending: boolean;
  error: Error | null;
  onConfirm: () => void;
  onNext: () => void;
  onSwitchToSearch: () => void;
}) {
  const alreadyCheckedIn = confirmedAt === null && attendee.checked_in_at !== null;
  return (
    <section className="space-y-4 rounded-lg border bg-card p-6" aria-label="照合">
      <div className="space-y-2">
        <p className="break-words text-3xl font-bold tracking-tight">
          {attendee.name || "名前未設定"}
        </p>
        <p className="text-xl text-muted-foreground">{attendee.ticket_name}</p>
      </div>
      {alreadyCheckedIn && attendee.checked_in_at && (
        <p className="flex flex-wrap items-center gap-2 text-lg">
          <Badge variant="secondary">注意</Badge>
          <span>受付済み（{formatCheckedInAt(attendee.checked_in_at)}）</span>
        </p>
      )}
      {confirmedAt && (
        <p role="status" className="flex flex-wrap items-center gap-2 text-lg">
          <Badge>完了</Badge>
          <span>受付しました（{formatCheckedInAt(confirmedAt)}）</span>
        </p>
      )}
      {error && <FailureAlert error={error} onSwitchToSearch={onSwitchToSearch} />}
      <div className="flex flex-col gap-3 sm:flex-row">
        {!alreadyCheckedIn && !confirmedAt && (
          <Button size="lg" className="h-12 sm:w-48" disabled={pending} onClick={onConfirm}>
            {pending ? "処理中…" : "受付を確定"}
          </Button>
        )}
        <Button variant="outline" size="lg" className="h-12 sm:w-48" onClick={onNext}>
          次を読み取る
        </Button>
      </div>
    </section>
  );
}

function FailureAlert({ error, onSwitchToSearch }: { error: Error; onSwitchToSearch: () => void }) {
  if (!(error instanceof NetworkError)) return <Alert variant="destructive">{error.message}</Alert>;
  return (
    <Alert variant="destructive" className="flex flex-wrap items-center justify-between gap-3">
      <span>通信できません。名前検索に切り替えて受付してください。</span>
      <Button variant="outline" onClick={onSwitchToSearch}>
        名前検索に切り替える
      </Button>
    </Alert>
  );
}
