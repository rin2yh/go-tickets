import { Alert } from "@go-tickets/ui/components/alert";
import { Badge } from "@go-tickets/ui/components/badge";
import { Card, CardContent } from "@go-tickets/ui/components/card";
import { useTicketSettings } from "./use-ticket-settings";
import { TicketEditor } from "./ticket-editor";
import { NewTicketForm } from "./new-ticket-form";

export function EventTicketsPage({ eventId }: { eventId: string }) {
  const { ticketSettings, newTicket, saveState } = useTicketSettings(eventId);

  return (
    <>
      <div className="mb-4 flex items-center justify-between gap-4">
        <h2 className="text-xl font-semibold tracking-tight">チケット種別</h2>
        <Badge variant="secondary">{ticketSettings.event.ticket_types.length} 件</Badge>
      </div>
      {ticketSettings.event.ticket_types.length === 0 && (
        <Card className="mb-4">
          <CardContent>
            <p className="text-sm text-muted-foreground">チケット種別はありません。</p>
          </CardContent>
        </Card>
      )}
      <div className="space-y-4">
        {ticketSettings.items.map(({ ticket, value }) => (
          <TicketEditor
            key={ticket.id}
            ticket={ticket}
            value={value}
            busy={ticketSettings.busy}
            errors={ticketSettings.errorsOf(ticket.id)}
            onChange={(next, changed) => ticketSettings.update(ticket.id, next, changed)}
            onSave={(next) => ticketSettings.save(ticket, next)}
            deleteBlocker={ticketSettings.deleteBlocker(ticket)}
            onDelete={() => ticketSettings.remove(ticket.id)}
          />
        ))}
      </div>
      <NewTicketForm
        value={newTicket.value}
        errors={ticketSettings.errorsOf("new")}
        onChange={newTicket.update}
        onSubmit={newTicket.submit}
        busy={ticketSettings.busy}
      />
      {saveState.notice && (
        <p className="mt-4 text-sm font-medium text-primary" role="status">
          {saveState.notice}
        </p>
      )}
      {saveState.refreshWarning && (
        <Alert className="mt-4" variant="destructive" role="alert">
          {saveState.refreshWarning}
        </Alert>
      )}
    </>
  );
}
