import { Alert } from "@go-tickets/ui/components/alert";
import { Button } from "@go-tickets/ui/components/button";
import { RegistrationSyncError, registrationActionMessage } from "../model/registration-query";

// 申込履歴の取得失敗・操作後の同期失敗は再試行でき、申込 API のエラーや結果は文言だけを示す。
export function RegistrationFeedback({
  queryError,
  actionError,
  actionStatus,
  retrying,
  onRetry,
}: {
  queryError: Error | null;
  actionError: Error | null;
  actionStatus: string | undefined;
  retrying: boolean;
  onRetry: () => void;
}) {
  const syncError = actionError instanceof RegistrationSyncError ? actionError : null;
  const retryMessages = [queryError, syncError].flatMap((error) => (error ? [error.message] : []));
  const actionFailure = syncError ? null : actionError;
  const message = registrationActionMessage(actionStatus);

  return (
    <>
      {retryMessages.length > 0 && (
        <Alert variant="destructive" className="mt-3">
          {retryMessages.map((text) => (
            <p key={text}>{text}</p>
          ))}
          <Button variant="outline" size="sm" disabled={retrying} onClick={onRetry}>
            再試行
          </Button>
        </Alert>
      )}
      <ActionResult failure={actionFailure} message={message} />
    </>
  );
}

function ActionResult({ failure, message }: { failure: Error | null; message: string }) {
  if (failure)
    return (
      <Alert variant="destructive" className="mt-3">
        {failure.message}
      </Alert>
    );
  if (!message) return null;
  return (
    <p role="status" className="mt-3 mb-0 text-sm text-muted-foreground">
      {message}
    </p>
  );
}
