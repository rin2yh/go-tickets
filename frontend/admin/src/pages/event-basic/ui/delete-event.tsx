import { useAuth } from "@clerk/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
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
import { Button } from "@go-tickets/ui/components/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@go-tickets/ui/components/card";
import {
  eventKey,
  eventListKey,
  deleteErrorMessage,
  deleteEvent,
  useEvent,
  type Event,
} from "../../../entities/event";

/** 削除できないイベントなら理由を返す。削除できるなら空文字。 */
function eventDeleteBlocker(event: Event): string {
  if (event.publication_status === "published") return deleteErrorMessage("event_published");
  const hasRegistrations = event.ticket_types.some(
    (ticket) => (ticket.registration_count ?? 0) > 0,
  );
  return hasRegistrations ? deleteErrorMessage("has_registrations") : "";
}

export function DeleteEvent({ eventId }: { eventId: string }) {
  const event = useEvent();
  const { getToken } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const ticketCount = event.ticket_types.length;
  const registrationCount = event.ticket_types.reduce(
    (total, ticket) => total + (ticket.registration_count ?? 0),
    0,
  );
  const blocker = eventDeleteBlocker(event);
  const mutation = useMutation({
    mutationFn: async () => Result.unwrap(await deleteEvent(getToken, event.id)),
    onSuccess: async () => {
      queryClient.removeQueries({
        queryKey: eventKey(eventId),
        exact: true,
      });
      await queryClient.invalidateQueries({
        queryKey: eventListKey(),
        exact: true,
      });
      await navigate({ to: "/events" });
    },
  });

  return (
    <Card className="mx-auto mt-6 w-full max-w-3xl border-destructive/40">
      <CardHeader>
        <CardTitle>イベントを削除</CardTitle>
        <CardDescription>
          申込が一度もない下書きのイベントだけを削除できます。削除すると元に戻せません。
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        <AlertDialog>
          <AlertDialogTrigger asChild>
            <Button
              variant="destructive"
              className="justify-self-start"
              disabled={mutation.isPending || blocker !== ""}
              aria-busy={mutation.isPending}
              aria-describedby={blocker ? "event-delete-reason" : undefined}
            >
              イベントを削除
            </Button>
          </AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>「{event.name}」を削除しますか？</AlertDialogTitle>
              <AlertDialogDescription>
                チケット種別 {ticketCount} 件も一緒に削除されます。この操作は元に戻せません。
              </AlertDialogDescription>
            </AlertDialogHeader>
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
              <dt className="text-muted-foreground">対象</dt>
              <dd>{event.name}</dd>
              <dt className="text-muted-foreground">チケット種別</dt>
              <dd>{ticketCount} 件</dd>
              <dt className="text-muted-foreground">申込（取消済みを含む）</dt>
              <dd>{registrationCount} 件</dd>
            </dl>
            <AlertDialogFooter>
              <AlertDialogCancel>キャンセル</AlertDialogCancel>
              <AlertDialogAction
                className="bg-destructive text-white hover:bg-destructive/90"
                onClick={() => mutation.mutate()}
              >
                削除する
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
        {blocker && !mutation.isPending && (
          <p id="event-delete-reason" className="text-sm text-muted-foreground">
            {blocker}
          </p>
        )}
        {mutation.isError && <Alert variant="destructive">{mutation.error.message}</Alert>}
      </CardContent>
    </Card>
  );
}
