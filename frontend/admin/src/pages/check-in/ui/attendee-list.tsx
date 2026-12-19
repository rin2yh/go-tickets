import { useAuth } from "@clerk/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Result } from "@praha/byethrow";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import {
  type Attendee,
  type CheckInAction,
  checkInsKey,
  updateCheckIn,
} from "../../../entities/check-in";
import { formatCheckedInAt } from "../model/checked-in-at";

export function AttendeeList({ eventId, items }: { eventId: string; items: Attendee[] }) {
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
    onSettled: () => queryClient.invalidateQueries({ queryKey: checkInsKey(eventId) }),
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
