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
import { type TicketType } from "../../../entities/event";

export function DeleteTicketType({
  ticket,
  busy,
  blocker,
  onConfirm,
}: {
  ticket: TicketType;
  busy: boolean;
  blocker: string;
  onConfirm: () => void;
}) {
  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button
          type="button"
          variant="outline"
          className="text-destructive"
          disabled={busy || blocker !== ""}
          aria-busy={busy}
          aria-describedby={blocker ? `ticket-delete-reason-${ticket.id}` : undefined}
        >
          削除
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>「{ticket.name}」を削除しますか？</AlertDialogTitle>
          <AlertDialogDescription>この操作は元に戻せません。</AlertDialogDescription>
        </AlertDialogHeader>
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          <dt className="text-muted-foreground">対象</dt>
          <dd>{ticket.name}</dd>
          <dt className="text-muted-foreground">申込（取消済みを含む）</dt>
          <dd>{ticket.registration_count ?? 0} 件</dd>
        </dl>
        <AlertDialogFooter>
          <AlertDialogCancel>キャンセル</AlertDialogCancel>
          <AlertDialogAction
            className="bg-destructive text-white hover:bg-destructive/90"
            onClick={onConfirm}
          >
            削除する
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
