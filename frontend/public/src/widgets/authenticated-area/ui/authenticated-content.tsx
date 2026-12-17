import { SignIn, SignInButton, useAuth, useUser } from "@clerk/react";
import { Button } from "@go-tickets/ui/components/button";
import { Card, CardContent } from "@go-tickets/ui/components/card";
import { type AuthenticatedRoute } from "./clerk-island";
import { SignedInContent } from "./signed-in-content";

export function AuthenticatedContent({ route }: { route: AuthenticatedRoute }) {
  const { isLoaded, isSignedIn } = useAuth();
  const { user } = useUser();

  if (route === null) return null;
  if (!isLoaded)
    return (
      <Card className="mt-8">
        <CardContent>
          <p aria-live="polite">ログイン状態を確認しています…</p>
        </CardContent>
      </Card>
    );
  if (isSignedIn)
    return <SignedInContent route={route} defaultName={user?.fullName || user?.firstName || ""} />;
  if (route.mode === "event") return <EventSignInGuide />;

  return (
    <SignIn routing="hash" appearance={{ elements: { rootBox: "!w-full", cardBox: "!w-full" } }} />
  );
}

// イベント詳細は未ログインでも閲覧でき、申込にはログインが要ることだけを案内する。
function EventSignInGuide() {
  return (
    <Card className="mt-8">
      <CardContent className="flex flex-wrap items-center justify-between gap-3">
        <p className="m-0 text-sm text-muted-foreground">
          チケットの申し込みにはログインが必要です。
        </p>
        <SignInButton mode="modal">
          <Button variant="outline" size="sm">
            ログイン
          </Button>
        </SignInButton>
      </CardContent>
    </Card>
  );
}
