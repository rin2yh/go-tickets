import { useState } from "react";
import { useAuth } from "@clerk/react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import { Alert } from "@go-tickets/ui/components/alert";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import { Input } from "@go-tickets/ui/components/input";
import { Label } from "@go-tickets/ui/components/label";
import { NativeSelect, NativeSelectOption } from "@go-tickets/ui/components/native-select";
import { Progress } from "@go-tickets/ui/components/progress";
import { buildEventsQueryOptions } from "../../../entities/event";
import {
  type Attendee,
  type CheckInAction,
  CHECK_IN_PAGE_SIZE,
  buildCheckInsQueryOptions,
  checkInsQueryKey,
  updateCheckIn,
} from "../../../entities/check-in";
import { formatCheckedInAt } from "./checked-in-at";
import { QrCheckIn } from "./qr-check-in";

export interface CheckInSearchChange {
  event?: string;
  q?: string;
  page?: number;
}

export interface CheckInProps {
  eventId: string;
  q: string;
  page: number;
  onSearchChange: (next: CheckInSearchChange) => void;
}

export function CheckIn({ eventId, q, page, onSearchChange }: CheckInProps) {
  return (
    <main className="mx-auto w-full max-w-[1120px] px-4 py-8 md:px-6 md:py-[34px] md:pb-[72px]">
      <h1 className="mb-6 text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
        チェックイン
      </h1>
      <div className="space-y-6">
        <EventPicker
          eventId={eventId}
          onChange={(event) =>
            onSearchChange({ event: event || undefined, q: undefined, page: undefined })
          }
        />
        {eventId ? (
          <CheckInBoard
            key={eventId}
            eventId={eventId}
            q={q}
            page={page}
            onSearchChange={onSearchChange}
          />
        ) : (
          <p className="text-sm text-muted-foreground">受付するイベントを選択してください。</p>
        )}
      </div>
    </main>
  );
}

function EventPicker({ eventId, onChange }: { eventId: string; onChange: (id: string) => void }) {
  const { getToken } = useAuth();
  const events = useQuery(buildEventsQueryOptions(getToken));
  if (events.isError)
    return (
      <Alert variant="destructive" className="flex flex-wrap items-center justify-between gap-3">
        <span>イベントを読み込めません</span>
        <Button variant="outline" onClick={() => void events.refetch()}>
          再試行
        </Button>
      </Alert>
    );
  return (
    <div className="grid w-full max-w-md gap-2">
      <Label htmlFor="check-in-event">イベント</Label>
      <NativeSelect
        id="check-in-event"
        className="h-11"
        value={eventId}
        disabled={events.isPending}
        onChange={(e) => onChange(e.target.value)}
      >
        <NativeSelectOption value="">
          {events.isPending ? "読み込み中…" : "イベントを選択"}
        </NativeSelectOption>
        {events.data?.map((event) => (
          <NativeSelectOption key={event.id} value={String(event.id)}>
            {event.name || "名称未設定"}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </div>
  );
}

type CheckInMode = "search" | "qr";

function CheckInBoard(props: CheckInProps) {
  const [mode, setMode] = useState<CheckInMode>("search");
  return (
    <div className="space-y-5">
      <ModeSwitch mode={mode} onChange={setMode} />
      {mode === "qr" ? (
        <QrCheckIn eventId={props.eventId} onSwitchToSearch={() => setMode("search")} />
      ) : (
        <SearchCheckIn {...props} />
      )}
    </div>
  );
}

function ModeSwitch({
  mode,
  onChange,
}: {
  mode: CheckInMode;
  onChange: (mode: CheckInMode) => void;
}) {
  const modes: [CheckInMode, string][] = [
    ["search", "名前で検索"],
    ["qr", "QRで受付"],
  ];
  return (
    <div role="group" aria-label="受付方法" className="flex gap-2">
      {modes.map(([value, label]) => (
        <Button
          key={value}
          variant={mode === value ? "default" : "outline"}
          className="h-11"
          aria-pressed={mode === value}
          onClick={() => onChange(value)}
        >
          {label}
        </Button>
      ))}
    </div>
  );
}

function SearchCheckIn({ eventId, q, page, onSearchChange }: CheckInProps) {
  const { getToken } = useAuth();
  const checkIns = useQuery({
    ...buildCheckInsQueryOptions(eventId, q, page, getToken),
    placeholderData: keepPreviousData,
  });
  const data = checkIns.data;
  return (
    <section className="space-y-5" aria-label="受付">
      <SearchForm
        key={q}
        initial={q}
        onSubmit={(next) => onSearchChange({ q: next || undefined, page: undefined })}
      />
      {checkIns.isError && (
        <Alert variant="destructive" className="flex flex-wrap items-center justify-between gap-3">
          <span>
            {data
              ? "最新の受付状況を取得できません。表示は最新でない可能性があります。"
              : checkIns.error.message}
          </span>
          <Button variant="outline" onClick={() => void checkIns.refetch()}>
            再試行
          </Button>
        </Alert>
      )}
      {checkIns.isPending && <p aria-live="polite">受付状況を読み込み中です。</p>}
      {data && (
        <>
          <div className="max-w-md space-y-2">
            <strong className="block text-sm font-semibold">
              受付済み {data.checked_in} / {data.active}名
            </strong>
            <Progress value={data.checked_in} max={data.active} aria-label="受付状況" />
          </div>
          <AttendeeList eventId={eventId} items={data.items} />
          <Pagination
            total={data.total}
            page={page}
            onPageChange={(next) => onSearchChange({ page: next > 1 ? next : undefined })}
          />
        </>
      )}
    </section>
  );
}

function SearchForm({ initial, onSubmit }: { initial: string; onSubmit: (q: string) => void }) {
  const [value, setValue] = useState(initial);
  return (
    <form
      role="search"
      className="flex w-full max-w-md items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(value.trim());
      }}
    >
      <div className="grid flex-1 gap-2">
        <Label htmlFor="check-in-search">参加者名</Label>
        <Input
          id="check-in-search"
          type="search"
          className="h-11"
          maxLength={100}
          value={value}
          onChange={(e) => setValue(e.target.value)}
        />
      </div>
      <Button type="submit" size="lg" className="h-11">
        検索
      </Button>
    </form>
  );
}

function AttendeeList({ eventId, items }: { eventId: string; items: Attendee[] }) {
  if (!items.length)
    return (
      <p className="rounded-lg border bg-card px-4 py-10 text-center text-muted-foreground">
        該当する参加者はいません
      </p>
    );
  return (
    <ul className="divide-y rounded-lg border bg-card" aria-label="参加者">
      {items.map((attendee) => (
        <AttendeeRow key={attendee.registration_id} eventId={eventId} attendee={attendee} />
      ))}
    </ul>
  );
}

function AttendeeRow({ eventId, attendee }: { eventId: string; attendee: Attendee }) {
  const { getToken } = useAuth();
  const queryClient = useQueryClient();
  const mutation = useMutation({
    mutationFn: async (action: CheckInAction) =>
      Result.unwrap(await updateCheckIn(getToken, eventId, attendee.registration_id, action)),
    onSettled: () => queryClient.invalidateQueries({ queryKey: checkInsQueryKey(eventId) }),
  });
  const name = attendee.name || "名前未設定";
  const checkedIn = attendee.checked_in_at !== null;
  const action: CheckInAction = checkedIn ? "undo" : "check-in";
  return (
    <li className="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0 space-y-1">
        <p className="break-words font-medium">{name}</p>
        <p className="text-sm text-muted-foreground">{attendee.ticket_name}</p>
        <CheckInStatus checkedInAt={attendee.checked_in_at} />
        {mutation.isError && (
          <p role="alert" className="text-sm text-destructive">
            {mutation.error.message}
          </p>
        )}
      </div>
      <Button
        size="lg"
        className="h-12 w-full sm:w-40"
        variant={checkedIn ? "outline" : "default"}
        disabled={mutation.isPending}
        aria-label={`${name}を${checkedIn ? "受付取消" : "受付"}`}
        onClick={() => mutation.mutate(action)}
      >
        {mutation.isPending ? "処理中…" : checkedIn ? "受付を取り消す" : "受付する"}
      </Button>
    </li>
  );
}

function CheckInStatus({ checkedInAt }: { checkedInAt: string | null }) {
  if (checkedInAt === null) return <Badge variant="secondary">未受付</Badge>;
  return (
    <span className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
      <Badge>受付済み</Badge>
      <span>{formatCheckedInAt(checkedInAt)}</span>
    </span>
  );
}

function Pagination({
  total,
  page,
  onPageChange,
}: {
  total: number;
  page: number;
  onPageChange: (page: number) => void;
}) {
  const pages = Math.max(1, Math.ceil(total / CHECK_IN_PAGE_SIZE));
  return (
    <footer className="flex items-center justify-between gap-3 text-sm text-muted-foreground">
      <span className="tabular-nums">{total}件</span>
      <div className="flex items-center gap-2">
        <Button
          variant="outline"
          className="h-10"
          disabled={page <= 1}
          onClick={() => onPageChange(page - 1)}
        >
          前へ
        </Button>
        <span className="tabular-nums">
          {page} / {pages}
        </span>
        <Button
          variant="outline"
          className="h-10"
          disabled={page >= pages}
          onClick={() => onPageChange(page + 1)}
        >
          次へ
        </Button>
      </div>
    </footer>
  );
}
