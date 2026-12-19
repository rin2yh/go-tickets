import { useAuth } from "@clerk/react";
import { useQuery } from "@tanstack/react-query";
import { Alert } from "@go-tickets/ui/components/alert";
import { Button } from "@go-tickets/ui/components/button";
import { Label } from "@go-tickets/ui/components/label";
import { NativeSelect, NativeSelectOption } from "@go-tickets/ui/components/native-select";
import { eventsQueryOptions } from "../../../entities/event";

export function EventPicker({
  eventId,
  onChange,
}: {
  eventId: string;
  onChange: (id: string) => void;
}) {
  const { getToken } = useAuth();
  const events = useQuery(eventsQueryOptions(getToken));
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
