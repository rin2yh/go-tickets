import { useState } from "react";
import { UserButton, useAuth } from "@clerk/react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert } from "@go-tickets/ui/components/alert";
import { Badge } from "@go-tickets/ui/components/badge";
import { Button } from "@go-tickets/ui/components/button";
import { Card, CardContent } from "@go-tickets/ui/components/card";
import { participantNameKey, participantNameQueryOptions } from "../../../entities/participant";
import { ParticipantNameForm } from "../../../features/participant-name";
import { MyRegistrations } from "../../../features/ticket-registration";
import type { AuthenticatedRoute } from "./clerk-island";

export function SignedInContent({
  route,
  defaultName,
}: {
  route: Exclude<AuthenticatedRoute, null>;
  defaultName: string;
}) {
  const { getToken, userId } = useAuth();
  const queryClient = useQueryClient();
  const profileQuery = useQuery({
    ...participantNameQueryOptions(userId ?? "", getToken),
    enabled: Boolean(userId),
  });
  const [editingName, setEditingName] = useState(false);

  if (!userId)
    return (
      <Alert variant="destructive">
        ログイン情報を取得できません。ページを再読み込みしてください。
      </Alert>
    );
  if (profileQuery.isPending)
    return (
      <Card className="mt-8">
        <CardContent>
          <p aria-live="polite">参加者情報を確認しています…</p>
        </CardContent>
      </Card>
    );
  // 取得エラーは未設定と区別し、名前の入力を求めずに再試行を促す。
  if (profileQuery.isError)
    return (
      <div className="mt-8 grid justify-items-start gap-3">
        <Alert variant="destructive">{profileQuery.error.message}</Alert>
        <Button variant="outline" onClick={() => void profileQuery.refetch()}>
          もう一度試す
        </Button>
      </div>
    );
  if (!profileQuery.data || editingName)
    return (
      <div className="mt-8">
        <ParticipantNameForm
          initialName={profileQuery.data || defaultName}
          onSaved={(name) => {
            queryClient.setQueryData(participantNameKey(userId), name);
            setEditingName(false);
          }}
        />
      </div>
    );

  return (
    <section className="mt-8">
      <Card>
        <CardContent>
          <div className="flex flex-wrap items-center gap-3">
            <Badge>ログイン中</Badge>
            <span className="min-w-0 break-words">{profileQuery.data}</span>
            <Button variant="ghost" size="sm" onClick={() => setEditingName(true)}>
              参加者名を変更
            </Button>
            <UserButton />
          </div>
          {route.mode === "tickets" && (
            <div className="mt-4">
              <MyRegistrations />
            </div>
          )}
        </CardContent>
      </Card>
    </section>
  );
}
