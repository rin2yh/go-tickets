import { Button } from "@go-tickets/ui/components/button";

export interface PublishBlocker {
  id: number;
  label: string;
}

/** 公開に足りないものがあれば保存を押せなくし、不足をすべてボタンの下に出す。 */
export function SaveButton({
  pending,
  blockers,
}: {
  pending: boolean;
  blockers: readonly PublishBlocker[];
}) {
  const blocked = !pending && blockers.length > 0;
  return (
    <div className="grid gap-2">
      <Button
        className="justify-self-start"
        disabled={pending || blocked}
        aria-busy={pending}
        aria-describedby={blocked ? "event-publish-blockers" : undefined}
      >
        イベントを保存
      </Button>
      {blocked && (
        <div id="event-publish-blockers" className="text-sm text-muted-foreground">
          <p>公開するには、チケット設定で次を設定してください。</p>
          <ul className="mt-1 list-disc pl-5">
            {blockers.map((blocker) => (
              <li key={blocker.id}>{blocker.label}</li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
